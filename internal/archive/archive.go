// Package archive reads and writes the file form that the Pronto formats share: a
// ZIP archive with one XML file, its images and a comment.
//
// Read and ParseXML limit what a file can expand to. Replace and Patcher change
// only the bytes that an edit needs.
package archive

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"math"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The largest real layout has 794 members and expands to 14 MB. The largest XML
// has 5 MB, and the largest image 0.9 MB.
const (
	MaxMembers    = 2048
	MaxXMLSize    = 16 << 20
	maxMemberSize = 4 << 20
	MaxTotalSize  = 64 << 20

	// XMLName is the Key of the XML file.
	XMLName = "configedit.xml"
)

// Member is a file in the archive.
type Member struct {
	Name string // Without the leading slash that some variants store.
	Data []byte
	Err  error // The reason that Data is not complete.
}

// Key ignores case because the vendor editors run on Windows.
func Key(name string) string { return strings.ToLower(name) }

// Read returns the archive comment and the members by Key.
func Read(data []byte) (string, map[string]*Member, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	// Real files have names with a leading slash. The loop checks each name.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return "", nil, fmt.Errorf("%w", err)
	}
	if len(r.File) > MaxMembers {
		return "", nil, fmt.Errorf("the archive has %d members, and the limit is %d", len(r.File), MaxMembers)
	}
	members := map[string]*Member{}
	total := 0
	for _, stored := range r.File {
		name := strings.TrimPrefix(stored.Name, "/")
		if path := strings.TrimSuffix(name, "/"); path == "." || !fs.ValidPath(path) || strings.ContainsAny(path, "\\:\x00") {
			return "", nil, fmt.Errorf("the member name %q is not safe", stored.Name)
		}
		key := Key(name)
		if members[key] != nil {
			return "", nil, fmt.Errorf("the archive has two members with the name %q", name)
		}
		if stored.Flags&1 != 0 {
			return "", nil, fmt.Errorf("%w: the member %q is encrypted", ccf.ErrUnsupported, name)
		}
		limit := maxMemberSize
		if key == XMLName {
			limit = MaxXMLSize
		}
		m := &Member{Name: name}
		m.Data, m.Err = readMember(stored, limit)
		if len(m.Data) > limit {
			return "", nil, fmt.Errorf("the member %q expands to more than %d bytes", name, limit)
		}
		if total += len(m.Data); total > MaxTotalSize {
			return "", nil, fmt.Errorf("the archive expands to more than %d bytes", MaxTotalSize)
		}
		members[key] = m
	}
	return r.Comment, members, nil
}

// readMember returns at most limit+1 bytes. It does not use the declared size.
func readMember(f *zip.File, limit int) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, int64(limit)+1))
}

// Replace returns the archive with another ConfigEdit.xml, or with the original
// one when text is nil. It leaves out the members with a Key in deleted, and puts
// the added ones at the end. It copies every other member as stored, and refuses
// an archive with data that belongs to no member.
func Replace(data, text []byte, deleted map[string]bool, added []*Member) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	stored, err := split(data, r.Comment)
	if err != nil {
		return nil, err
	}
	if len(stored) != len(r.File) {
		return nil, errForm
	}
	var records []record
	var header zip.FileHeader // Of ConfigEdit.xml.
	for i, m := range r.File {
		key := Key(strings.TrimPrefix(m.Name, "/"))
		if deleted[key] {
			continue
		}
		if key == XMLName {
			header = m.FileHeader
			if text != nil {
				if stored[i], err = newRecord(header, text); err != nil {
					return nil, err
				}
			}
		}
		records = append(records, stored[i])
	}
	slash := ""
	if strings.HasPrefix(header.Name, "/") { // Then every image has one too.
		slash = "/"
	}
	for _, m := range added {
		header.Name = slash + m.Name
		n, err := newRecord(header, m.Data)
		if err != nil {
			return nil, err
		}
		records = append(records, n)
	}
	return join(records, r.Comment)
}

// record is a member as stored. The ZIP writer of Go cannot copy each one, because
// it drops the internal attributes, and real files have headers that disagree.
type record struct {
	local []byte // From the local header to the next member.
	entry []byte // In the central directory.
}

var errForm = errors.New("the archive has a form that Prontosaurus cannot write")

const (
	entrySize = 46 // Without the name, the extra data and the comment.
	endSize   = 22 // Without the comment.
)

// split returns the records of an archive. Together they hold every byte before
// the end record.
func split(data []byte, comment string) ([]record, error) {
	end := len(data) - endSize - len(comment)
	if end < 0 || !bytes.HasPrefix(data[end:], []byte("PK\x05\x06")) {
		return nil, errForm
	}
	if !bytes.Equal(data[end+4:end+8], make([]byte, 4)) || !bytes.Equal(data[end+8:end+10], data[end+10:end+12]) {
		return nil, errForm // The archive has more than one disk.
	}
	size, directory := binary.LittleEndian.Uint32(data[end+12:]), binary.LittleEndian.Uint32(data[end+16:])
	if uint64(directory)+uint64(size) != uint64(end) {
		return nil, errForm
	}
	var records []record
	for rest := data[directory:end]; len(rest) > 0; {
		if len(rest) < entrySize {
			return nil, errForm
		}
		n := entrySize
		for _, at := range []int{28, 30, 32} { // The lengths of the three parts.
			n += int(binary.LittleEndian.Uint16(rest[at:]))
		}
		if len(rest) < n {
			return nil, errForm
		}
		records = append(records, record{entry: rest[:n]})
		rest = rest[n:]
	}
	next := directory
	for i := len(records) - 1; i >= 0; i-- {
		at := binary.LittleEndian.Uint32(records[i].entry[42:])
		if at >= next {
			return nil, errForm
		}
		records[i].local, next = data[at:next], at
	}
	if next != 0 {
		return nil, errForm
	}
	return records, nil
}

func join(records []record, comment string) ([]byte, error) {
	var out, directory []byte
	for _, r := range records {
		at := len(directory) + 42
		directory = append(directory, r.entry...)
		binary.LittleEndian.PutUint32(directory[at:], uint32(len(out))) //nolint:gosec // The check below covers it.
		out = append(out, r.local...)
	}
	if len(records) > math.MaxUint16 || uint64(len(out))+uint64(len(directory)) > math.MaxUint32 {
		return nil, errForm
	}
	end := make([]byte, endSize)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], uint16(len(records)))    //nolint:gosec // Checked above.
	binary.LittleEndian.PutUint16(end[10:], uint16(len(records)))   //nolint:gosec // Checked above.
	binary.LittleEndian.PutUint32(end[12:], uint32(len(directory))) //nolint:gosec // Checked above.
	binary.LittleEndian.PutUint32(end[16:], uint32(len(out)))       //nolint:gosec // Checked above.
	binary.LittleEndian.PutUint16(end[20:], uint16(len(comment)))   //nolint:gosec // It comes from an archive.
	out = append(append(out, directory...), end...)
	return append(out, comment...), nil
}

// newRecord returns the record that WriteMember writes.
func newRecord(h zip.FileHeader, data []byte) (record, error) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	if err := WriteMember(w, h, data); err != nil {
		return record{}, err
	}
	if err := w.Close(); err != nil {
		return record{}, err
	}
	records, err := split(out.Bytes(), "")
	if err != nil {
		return record{}, err
	}
	return records[0], nil
}

// WriteMember adds a member to an archive. The header has its name and date.
func WriteMember(w *zip.Writer, h zip.FileHeader, data []byte) error {
	var packed bytes.Buffer
	c, err := flate.NewWriter(&packed, flate.DefaultCompression)
	if err != nil {
		return err
	}
	if _, err := c.Write(data); err != nil {
		return err
	}
	if err := c.Close(); err != nil {
		return err
	}
	// Real files have no data descriptor, and CreateRaw adds none.
	h.Method, h.Flags, h.Extra = zip.Deflate, 0, nil
	h.CRC32 = crc32.ChecksumIEEE(data)
	h.CompressedSize64, h.UncompressedSize64 = uint64(packed.Len()), uint64(len(data)) //nolint:gosec // No length is negative.
	member, err := w.CreateRaw(&h)
	if err != nil {
		return err
	}
	_, err = member.Write(packed.Bytes())
	return err
}
