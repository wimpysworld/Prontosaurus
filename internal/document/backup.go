package document

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

var (
	errBackup     = errors.New("the backup cannot become a configuration")
	errKeepBackup = errors.New("the file is a backup of a remote")
)

// Backup is the raw data of a Pronto NG remote. Load returns it as an error,
// because the data does not name the model, and only the person knows it.
type Backup struct {
	Path string
	data []byte
}

func (b *Backup) Error() string { return "the file is a raw backup of a Pronto NG remote" }

// Models returns the names of the remotes that the backup can come from.
func (b *Backup) Models() []string {
	var names []string
	grey := bytes.HasPrefix(b.data, []byte("PCCF")) // The data of a colour remote has a header before this.
	for i, m := range models {
		if family, _ := ModelFacts(i); family == "Pronto NG" && (pcf.Variant{Type: m.kind}).Grey() == grey {
			names = append(names, m.name)
		}
	}
	return names
}

// Open converts the backup of the named model to a configuration without a path.
// The notes tell what the configuration does not have. It can run on any
// goroutine.
func (b *Backup) Open(model string) (c Configuration, notes []string, err error) {
	kind := ""
	for _, m := range models {
		if m.name == model {
			kind = m.kind
		}
	}
	data, notes, err := ngdata.Convert(b.data, kind)
	if err != nil {
		return Configuration{}, nil, fmt.Errorf("%w: %w", errBackup, err)
	}
	if c, err = decode(data, ""); err != nil {
		return Configuration{}, nil, fmt.Errorf("%w: %w", errBackup, err)
	}
	name := filepath.Base(b.Path)
	c.name = strings.TrimSuffix(name, filepath.Ext(name)) + ".pcf"
	return c, notes, nil
}

// keepBackup returns an error when the file at path is a raw backup, or when
// nobody can tell because it does not open.
func keepBackup(path string) error {
	start, err := ccf.ReadRegular(path, 1<<10)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return reason(err)
	case ngdata.Is(start):
		return errKeepBackup
	}
	return nil
}
