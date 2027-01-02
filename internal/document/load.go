package document

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
	"github.com/wimpysworld/Prontosaurus/internal/xcf"
)

// A TSU6000 holds the most of a CCF file, 5952 KiB. So a larger file is not one,
// nor an image for its screen. Another kind of file can be larger, and package pcf
// limits what it expands to. A TSU9200 project can be larger too.
const (
	maxFile = 8 << 20
	maxNG   = 64 << 20
)

// Configuration is a file that loaded without a fault in its structure.
type Configuration struct {
	format      format
	path        string
	name        string // The proposed name of a converted backup, or empty.
	disk        []byte // The content of the file at path.
	diagnostics []ccf.Diagnostic
	remote      string // The model that New made the file for, or empty.
}

// Load reads a file of any kind. For a raw backup, the error is a *Backup. It can
// run on any goroutine.
func Load(path string) (Configuration, error) {
	data, err := read(path)
	if err != nil {
		return Configuration{}, err
	}
	return loadData(data, path)
}

// loadData is Load for the content of a file.
func loadData(data []byte, path string) (Configuration, error) {
	if ngdata.Is(data) {
		return Configuration{}, &Backup{path, data}
	}
	c, err := decode(data, path)
	c.disk = data
	return c, err
}

var capabilities = map[string]uint32{
	greyCCF: ccf.CapabilityGrey, tsu2000CCF: ccf.CapabilityTSU2000, colorCCF: ccf.CapabilityColor,
}

// New returns a starting configuration for a model, by its index in Models. It
// has no path.
func New(model int) (Configuration, error) {
	var data []byte
	var err error
	kind := models[model].kind
	if capability, ok := capabilities[kind]; ok {
		data, err = ccf.New(capability)
	} else if strings.HasPrefix(kind, "TS") {
		data, err = xcf.New(strings.TrimPrefix(kind, "TSU"))
	} else {
		data, err = pcf.New(strings.TrimPrefix(kind, "RC"))
	}
	if err != nil {
		return Configuration{}, fmt.Errorf("%w: %w", errStart, err)
	}
	c, err := start(data)
	c.remote = models[model].name
	return c, err
}

// start opens a configuration that Prontosaurus made.
func start(data []byte) (Configuration, error) {
	c, err := decode(data, "")
	if err != nil {
		return c, fmt.Errorf("%w: %w", errStart, err)
	}
	return c, nil
}

// damaged marks an error of a decoder that has no other kind.
func damaged(err error) error {
	if errors.Is(err, ccf.ErrOtherFile) || errors.Is(err, ccf.ErrUnsupported) {
		return err
	}
	return fmt.Errorf("%w: %w", errDamaged, err)
}

func decode(data []byte, path string) (Configuration, error) {
	if isProject(data) {
		f, err := newProject(data)
		if err != nil {
			return Configuration{}, damaged(err)
		}
		return Configuration{format: f, path: path, diagnostics: f.validate()}, nil
	}
	if isProfessional(data) {
		return openProfessional(data, path)
	}
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return Configuration{}, damaged(err)
		}
		if file.Variant.Family() == pcf.Pro41 {
			if err := needsXCF(path); err != nil {
				return Configuration{}, err
			}
		}
		return Configuration{format: &ng{file: file, locked: file.ReadOnly()}, path: path, diagnostics: file.Validate()}, nil
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return Configuration{}, damaged(err)
	}
	found, err := survey(file)
	if err != nil {
		return Configuration{}, fmt.Errorf("%w: %w", ccf.ErrUnsupported, err)
	}
	return Configuration{format: &classic{file: file, uses: found}, path: path, diagnostics: file.Validate()}, nil
}

// Save writes the data from Encode to a file. It can run on any goroutine.
// When known is not nil, the file must still have that content, or be gone. It
// never replaces a raw backup.
func Save(data []byte, path string, known []byte) error {
	if err := keepBackup(path); err != nil {
		return err
	}
	if isProject(data) {
		return reason(saveProject(data, path, known))
	}
	if isProfessional(data) {
		file, err := xcf.Decode(data)
		if err != nil {
			return err
		}
		return reason(file.Save(path, known))
	}
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return err
		}
		return reason(file.Save(path, known))
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return err
	}
	return reason(file.Save(path, known))
}

// saveProject writes the bytes of a TSU9200 project, which has no edits. The path
// can name the file that the project came from, and no code opens that one for
// writing.
func saveProject(data []byte, path string, known []byte) error {
	if now, err := ccf.ReadRegular(path, maxNG+1); err == nil {
		switch {
		case bytes.Equal(now, data):
			return nil
		case known != nil:
			return ccf.ErrChanged
		}
	}
	return ccf.WriteChecked(path, data, known, func([]byte) error { return nil }) // It compares the bytes itself.
}

// isNG reports whether the data is a ZIP archive, as a Pronto NG, a ProntoNEO,
// an iPronto or a Professional file is.
func isNG(data []byte) bool { return bytes.HasPrefix(data, []byte("PK\x03\x04")) }

func read(path string) ([]byte, error) {
	data, err := ccf.ReadRegular(path, maxNG+1)
	if err != nil {
		return nil, reason(err)
	}
	return data, checkSize(data)
}

// checkSize returns why a file is too large to open, or nil.
func checkSize(data []byte) error {
	limit := maxFile
	if isNG(data) || isProject(data) || ngdata.Is(data) {
		limit = maxNG
	}
	if len(data) > limit {
		return tooLargeError(limit)
	}
	return nil
}

// reason drops the path, which the message already names.
func reason(err error) error {
	if errors.Is(err, ccf.ErrCopy) { // It can contain an error with a path.
		return err
	}
	var p *fs.PathError
	if errors.As(err, &p) {
		return p.Err
	}
	var l *os.LinkError
	if errors.As(err, &l) {
		return l.Err
	}
	return err
}
