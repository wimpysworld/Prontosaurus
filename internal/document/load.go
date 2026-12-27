package document

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// A TSU6000 holds the most of a CCF file, 5952 KiB. So a larger file is not one,
// nor an image for its screen. A Pronto NG file can be larger, and package pcf
// limits what it expands to.
const (
	maxFile = 8 << 20
	maxNG   = 64 << 20
)

// Configuration is a file that loaded without a fault in its structure.
type Configuration struct {
	format      format
	path        string
	disk        []byte // The content of the file at path.
	diagnostics []ccf.Diagnostic
}

// Load reads a file of any kind. It can run on any goroutine.
func Load(path string) (Configuration, error) {
	data, err := read(path)
	if err != nil {
		return Configuration{}, err
	}
	c, err := decode(data, path)
	c.disk = data
	return c, err
}

// The kinds of Classic file. Any other kind in models is the type of a Pronto NG
// variant.
const (
	greyCCF    = "grey"
	tsu2000CCF = "tsu2000"
	colorCCF   = "colour"
)

var capabilities = map[string]uint32{
	greyCCF: ccf.CapabilityGrey, tsu2000CCF: ccf.CapabilityTSU2000, colorCCF: ccf.CapabilityColor,
}

// models holds the remotes that New makes a file for. Remotes that share a kind
// of Classic file have the same starting configuration.
var models = []struct{ name, kind string }{
	{"TS1000", greyCCF},
	{"RU890", greyCCF},
	{"TSU2000", tsu2000CCF},
	{"RU940", greyCCF},
	{"TSU6000", colorCCF},
	{"RU970", colorCCF},
	{"TSU3000", "003"},
	{"RU950", "005"},
	{"TSU3500", "011"},
	{"RU960", "012"},
	{"TSU7000", "007"},
	{"RU980", "008"},
	{"TSU7500", "013"},
	{"RU990", "014"},
}

// Models returns the names of the remotes that New makes a file for.
func Models() []string {
	names := make([]string, len(models))
	for i, m := range models {
		names[i] = m.name
	}
	return names
}

// New returns a starting configuration for a model, by its index in Models. It
// has no path.
func New(model int) (Configuration, error) {
	var data []byte
	var err error
	kind := models[model].kind
	if capability, ok := capabilities[kind]; ok {
		data, err = ccf.New(capability)
	} else {
		data, err = pcf.New(kind)
	}
	if err != nil {
		return Configuration{}, fmt.Errorf("%w: %w", errStart, err)
	}
	return start(data)
}

// start opens a configuration that Prontosaurus made.
func start(data []byte) (Configuration, error) {
	c, err := decode(data, "")
	if err != nil {
		return c, fmt.Errorf("%w: %w", errStart, err)
	}
	return c, nil
}

// Model names each remote that the file can be for, and tells when the file is
// read-only.
func (d *Document) Model() string {
	text := d.remotes()
	if d.ReadOnly() != "" {
		text += " · read-only"
	}
	return text
}

func (d *Document) remotes() string {
	var kinds []string
	switch f := d.format.(type) {
	case *classic:
		switch {
		case f.file.HasColor():
			kinds = []string{colorCCF}
		case f.file.IsEarly(): // ProntoEdit has the same early files for each grey remote.
			kinds = []string{greyCCF, tsu2000CCF}
		case f.file.Header.Capability == ccf.CapabilityTSU2000:
			kinds = []string{tsu2000CCF}
		default:
			kinds = []string{greyCCF}
		}
	case *ng:
		kinds = []string{f.file.Variant.Type}
	}
	text := ""
	for _, m := range models {
		if slices.Contains(kinds, m.kind) {
			text += ", " + m.name
		}
	}
	text = strings.TrimPrefix(text, ", ")
	if i := strings.LastIndex(text, ", "); i >= 0 {
		text = text[:i] + " or " + text[i+2:]
	}
	return text
}

// damaged marks an error of a decoder that has no other kind.
func damaged(err error) error {
	if errors.Is(err, ccf.ErrOtherFile) || errors.Is(err, ccf.ErrUnsupported) {
		return err
	}
	return fmt.Errorf("%w: %w", errDamaged, err)
}

func decode(data []byte, path string) (Configuration, error) {
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return Configuration{}, damaged(err)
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
	return Configuration{format: &classic{file, found}, path: path, diagnostics: file.Validate()}, nil
}

// Save writes the data from Encode to a file. It can run on any goroutine.
// When known is not nil, the file must still have that content, or be gone.
func Save(data []byte, path string, known []byte) error {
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

// isNG reports whether the data is a ZIP archive, as a Pronto NG file is.
func isNG(data []byte) bool { return bytes.HasPrefix(data, []byte("PK\x03\x04")) }

func read(path string) ([]byte, error) {
	data, err := ccf.ReadRegular(path, maxNG+1)
	if err != nil {
		return nil, reason(err)
	}
	limit := maxFile
	if isNG(data) {
		limit = maxNG
	}
	if len(data) > limit {
		return nil, tooLargeError(limit)
	}
	return data, nil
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
