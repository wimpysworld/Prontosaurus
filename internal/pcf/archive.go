package pcf

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The largest real layout has 352 members and expands to 6 MB, with 5 MB of XML
// and 307 kB for one image. No real image is larger than the 240x320 screen.
const (
	maxMembers    = 2048
	maxXMLSize    = 16 << 20
	maxMemberSize = 4 << 20
	maxTotalSize  = 64 << 20
	maxImageSide  = 640

	xmlName = "configedit.xml"
)

// commentForm also accepts the line ends of Windows, and no line end after the
// version, as the samples of the vendor editors have them.
var commentForm = regexp.MustCompile(`^Type:(\d{3})\r?\nVersion:(\d{3}\.\d{3})(?:\r?\n)?$`)

// types are the TSU3000, RU950, TSU7000, RU980, TSU3500, RU960, TSU7500 and
// RU990, in this order.
var types = []string{"003", "005", "007", "008", "011", "012", "013", "014"}

// parseComment accepts the variants that real files have.
func parseComment(comment string) (Variant, error) {
	if comment == "" {
		return Variant{}, fmt.Errorf("%w: pcf: the archive has no comment, so its variant is unknown", ccf.ErrOtherFile)
	}
	match := commentForm.FindStringSubmatch(comment)
	if match == nil {
		return Variant{}, fmt.Errorf("%w: pcf: the archive comment %q is not a Pronto NG variant", ccf.ErrOtherFile, comment)
	}
	v := Variant{Type: match[1], Version: match[2]}
	switch v.Version {
	case "003.000", "003.001":
		if slices.Contains(types, v.Type) {
			return v, nil
		}
	case "001.000":
		if v.Type == "005" {
			return v, nil
		}
	}
	return Variant{}, fmt.Errorf("%w: pcf: the variant in the archive comment %q is not supported", ccf.ErrUnsupported, comment)
}

// memberKey ignores case because the vendor editors run on Windows.
func memberKey(name string) string { return strings.ToLower(name) }

// readArchive returns the archive comment and the members by memberKey.
func readArchive(data []byte) (string, map[string]*Member, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	// Real files have names with a leading slash. The loop checks each name.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return "", nil, fmt.Errorf("pcf: %w", err)
	}
	if len(r.File) > maxMembers {
		return "", nil, fmt.Errorf("pcf: the archive has %d members, and the limit is %d", len(r.File), maxMembers)
	}
	members := map[string]*Member{}
	total := 0
	for _, stored := range r.File {
		name := strings.TrimPrefix(stored.Name, "/")
		if path := strings.TrimSuffix(name, "/"); path == "." || !fs.ValidPath(path) || strings.ContainsAny(path, "\\:\x00") {
			return "", nil, fmt.Errorf("pcf: the member name %q is not safe", stored.Name)
		}
		key := memberKey(name)
		if members[key] != nil {
			return "", nil, fmt.Errorf("pcf: the archive has two members with the name %q", name)
		}
		if stored.Flags&1 != 0 {
			return "", nil, fmt.Errorf("%w: pcf: the member %q is encrypted", ccf.ErrUnsupported, name)
		}
		limit := maxMemberSize
		if key == xmlName {
			limit = maxXMLSize
		}
		m := &Member{Name: name}
		m.Data, m.err = readMember(stored, limit)
		if len(m.Data) > limit {
			return "", nil, fmt.Errorf("pcf: the member %q expands to more than %d bytes", name, limit)
		}
		if total += len(m.Data); total > maxTotalSize {
			return "", nil, fmt.Errorf("pcf: the archive expands to more than %d bytes", maxTotalSize)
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

var pngStart = []byte("\x89PNG")

// Image decodes the pixels as stored, without the transparency mode.
func (b *Bitmap) Image() (image.Image, error) {
	switch {
	case b.Member == nil && b.FileName.Value == "": // A new record has no name yet.
		return nil, errors.New("the image record has no file name")
	case b.Member == nil:
		return nil, fmt.Errorf("the image file %.100q is not in the archive", b.FileName.Value)
	case b.Member.err != nil:
		return nil, fmt.Errorf("the image file %.100q is damaged: %w", b.FileName.Value, b.Member.err)
	}
	data := b.Member.Data
	decodeConfig, decode := bmp.DecodeConfig, bmp.Decode
	if bytes.HasPrefix(data, pngStart) {
		decodeConfig, decode = png.DecodeConfig, png.Decode
	}
	config, err := decodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image file %.100q cannot be read: %w", b.FileName.Value, err)
	}
	if w, h := config.Width, config.Height; w < 1 || h < 1 || w > maxImageSide || h > maxImageSide {
		return nil, fmt.Errorf("the image file %.100q is %dx%d, and the limit is %dx%d", b.FileName.Value, w, h, maxImageSide, maxImageSide)
	}
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image file %.100q cannot be read: %w", b.FileName.Value, err)
	}
	return img, nil
}
