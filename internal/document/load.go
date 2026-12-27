package document

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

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
	diagnostics []ccf.Diagnostic
}

// Load reads a file of any kind. It can run on any goroutine.
func Load(path string) (Configuration, error) {
	data, err := read(path)
	if err != nil {
		return Configuration{}, err
	}
	return decode(data, path)
}

// models holds the remotes that New makes a file for. Remotes that share a kind
// of Classic file have the same starting configuration.
var models = []struct {
	name  string
	start func() ([]byte, error)
}{
	{"TS1000", greyCCF},
	{"RU890", greyCCF},
	{"RU940", greyCCF},
	{"TSU6000", colorCCF},
	{"RU970", colorCCF},
	{"TSU3000", startNG("003")},
	{"RU950", startNG("005")},
	{"TSU3500", startNG("011")},
	{"RU960", startNG("012")},
	{"TSU7000", startNG("007")},
	{"RU980", startNG("008")},
	{"TSU7500", startNG("013")},
	{"RU990", startNG("014")},
}

func greyCCF() ([]byte, error)  { return ccf.New(false) }
func colorCCF() ([]byte, error) { return ccf.New(true) }

func startNG(typ string) func() ([]byte, error) {
	return func() ([]byte, error) { return pcf.New(typ) }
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
	data, err := models[model].start()
	if err != nil {
		return Configuration{}, err
	}
	return decode(data, "")
}

func decode(data []byte, path string) (Configuration, error) {
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return Configuration{}, err
		}
		return Configuration{format: &ng{file: file, locked: file.ReadOnly()}, path: path, diagnostics: file.Validate()}, nil
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return Configuration{}, err
	}
	found, err := survey(file)
	if err != nil {
		return Configuration{}, err
	}
	return Configuration{format: &classic{file, found}, path: path, diagnostics: file.Validate()}, nil
}

// Save writes the data from Encode to a file. It can run on any goroutine.
func Save(data []byte, path string) error {
	if isNG(data) {
		file, err := pcf.Decode(data)
		if err != nil {
			return err
		}
		return reason(file.Save(path))
	}
	file, err := ccf.Decode(data)
	if err != nil {
		return err
	}
	return reason(file.Save(path))
}

// isNG reports whether the data is a ZIP archive, as a Pronto NG file is.
func isNG(data []byte) bool { return bytes.HasPrefix(data, []byte("PK\x03\x04")) }

func read(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // The person chose the path.
	if err != nil {
		return nil, reason(err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxNG+1))
	if err != nil {
		return nil, reason(err)
	}
	limit := maxFile
	if isNG(data) {
		limit = maxNG
	}
	if len(data) > limit {
		return nil, fmt.Errorf("it is larger than %d MiB", limit>>20)
	}
	return data, nil
}

// reason drops the path, which the message already names.
func reason(err error) error {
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
