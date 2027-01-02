package document

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// The kinds of Classic file. Any other kind in models is the type of a Pronto NG,
// a ProntoNEO or an iPronto variant, or the name of a Professional remote.
const (
	greyCCF    = "grey"
	tsu2000CCF = "tsu2000"
	colorCCF   = "colour"
	projectMCF = "project" // Not a Classic file, but it has no variant.
)

// model is a remote. Its limit is for the whole Classic file. For a Pronto NG
// remote, it is for the file that the vendor software sends, not for the PCF file.
type model struct {
	name, kind string
	limit      int  // In KiB, or 0 when no source gives one.
	sure       bool // Two sources give the limit, and no source gives another one.
}

// modelOf returns the name and the kind of a Professional remote from its type.
func modelOf(typ string) string {
	switch {
	case strings.HasPrefix(typ, "TSW"):
		return typ
	case typ == "9001":
		return "RC9001"
	}
	return "TSU" + typ
}

// models holds the remotes that New makes a file for. Remotes that share a kind
// of Classic file have the same starting configuration.
var models = []model{
	{"TS1000", greyCCF, 380, true},
	{"RU890", greyCCF, 380, true},
	{"TSU2000", tsu2000CCF, 940, false}, // Other sources give 960.
	{"RU940", greyCCF, ccf.RU940Memory / 1024, true},
	{"TSU6000", colorCCF, ccf.TSU6000Memory / 1024, true},
	{"RU970", colorCCF, ccf.RU970Memory / 1024, true},
	{"TSU3000", "003", 2304, false},
	{"RU950", "005", 2112, false},
	{"TSU3500", "011", 2304, false},
	{"RU960", "012", 2112, false},
	{"TSU7000", "007", 32000, false},
	{"RU980", "008", 32000, false},
	{"TSU7500", "013", 32000, false},
	{"RU990", "014", 32000, false},
	{"TSU500", "000", 0, false},
	{"RU930", "002", 0, false},
	{"RC3200", "001", 0, false},
	{"TSU501", "006", 0, false},
	{"TSi6400", "004", 0, false},
	// A version 4.1 file has a type such as "9400" too, so the kind is the name.
	{"TSU9300", "TSU9300", 0, false},
	{"TSU9400", "TSU9400", 0, false},
	{"TSU9600", "TSU9600", 0, false},
	{"TSU9800", "TSU9800", 0, false},
	{"TSW9500", "TSW9500", 0, false},
	{"RC9001", "RC9001", 0, false},
}

// otherModels holds the remotes whose files only open.
var otherModels = []model{
	{"TSU9200", projectMCF, 0, false},
}

// Models returns the names of the remotes that New makes a file for.
func Models() []string {
	names := make([]string, len(models))
	for i, m := range models {
		names[i] = m.name
	}
	return names
}

// ModelFacts returns the family of a remote of Models, and the size of its screen.
func ModelFacts(i int) (family, screen string) {
	switch kind := models[i].kind; kind {
	case greyCCF, tsu2000CCF:
		return "Pronto, grey screen", "240 × 220"
	case colorCCF:
		return "Pronto, colour screen", "240 × 220"
	case "000", "001", "002", "006":
		return "ProntoNEO", "100 × 129"
	case "004":
		return "iPronto", "582 × 468"
	case "TSU9300", "TSU9400":
		return "Pronto Professional", "240 × 320"
	case "TSU9600", "TSU9800", "RC9001":
		return "Pronto Professional", "640 × 480"
	case "TSW9500":
		return "Pronto Professional", "320 × 240"
	}
	return "Pronto NG", "240 × 320"
}

// Remote is a model that the open file can be for.
type Remote struct {
	Name  string
	Limit string // For example "380 KiB" "940 KiB, unconfirmed" or "limit unknown".
}

// Remotes returns the models that can use the open file, in the order of
// Models, and then those that Models does not have.
func (d *Document) Remotes() []Remote {
	var remotes []Remote
	for _, m := range d.possible() {
		limit := fmt.Sprintf("%d KiB", m.limit)
		switch {
		case m.limit == 0:
			limit = "limit unknown"
		case !m.sure:
			limit += ", unconfirmed"
		}
		remotes = append(remotes, Remote{m.name, limit})
	}
	return remotes
}

func (d *Document) possible() []model {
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
		if f.pro41() {
			kinds[0] = modelOf(kinds[0])
		}
	case *project:
		kinds = []string{projectMCF}
	case *professional:
		kinds = []string{modelOf(f.file.Type)}
	}
	var possible []model
	for _, m := range slices.Concat(models, otherModels) {
		if slices.Contains(kinds, m.kind) {
			possible = append(possible, m)
		}
	}
	return possible
}

// RemoteFacts returns the screen, the colours and the hard keys of the models in
// Remotes, or an empty string when no file is open.
func (d *Document) RemoteFacts() string {
	switch f := d.format.(type) {
	case *classic:
		if f.file.HasColor() {
			return "240 × 220 pixels, 256 colours, 9 hard keys"
		}
		return "240 × 220 pixels, 4 greys, 7 hard keys"
	case *ng:
		if f.pro41() {
			return f.pro41Facts()
		}
		if f.neo() {
			keys := map[int]bool{}
			for _, k := range f.file.Keys {
				keys[k.KeyID.Value] = true
			}
			size, colours := f.file.PageSize(), "4 greys"
			if f.ipronto() {
				colours = "24-bit colour"
			}
			return fmt.Sprintf("%d × %d pixels, %s, %s", size.Width, size.Height, colours, count(len(keys), "hard key"))
		}
		if f.file.Variant.Grey() {
			return "240 × 320 pixels, 16 greys, 17 hard keys"
		}
		return "240 × 320 pixels, colour, 17 hard keys"
	case *project:
		return "176 × 220 pixels, colour, 46 hard keys"
	case *professional:
		keys := 23 // 5 of them are firm keys. A file can also hold keys that its remote does not have.
		switch f.file.Type {
		case "9600":
			keys = 21
		case "TSW9500":
			keys = 5
		}
		return f.screenText() + ", " + count(keys, "hard key")
	}
	return ""
}

// Remote returns the model that the person chose, or an empty string. It is also
// empty when the file can be for one model only.
func (d *Document) Remote() string {
	if len(d.possible()) < 2 {
		return ""
	}
	return d.remote
}

// SetRemote chooses a model. A name that Remotes does not have clears the
// choice. It changes nothing in the file and adds no step to the history.
func (d *Document) SetRemote(name string) {
	if d.format == nil {
		return
	}
	d.remote = ""
	if slices.ContainsFunc(d.possible(), func(m model) bool { return m.name == name }) {
		d.remote = name
	}
	d.diagnostics = d.withSize(d.format.validate())
	d.Revision++
}

// Model names the chosen remote, or each remote that the file can be for. It
// also tells when the file is read-only.
func (d *Document) Model() string {
	text := cmp.Or(d.Remote(), d.remotes())
	if d.ReadOnly() != "" {
		text += " · read-only"
	}
	return text
}

func (d *Document) remotes() string {
	text := ""
	for _, m := range d.possible() {
		text += ", " + m.name
	}
	text = strings.TrimPrefix(text, ", ")
	if i := strings.LastIndex(text, ", "); i >= 0 {
		text = text[:i] + " or " + text[i+2:]
	}
	return text
}

// RemoteText returns the model and the used part of its limit for the status
// line. A Pronto NG file has the size of the file on the disk instead, because
// the limit is not for the PCF file.
func (d *Document) RemoteText() string {
	f, ok := d.format.(*classic)
	if !ok {
		text := d.remotes()
		if len(d.disk) > 0 {
			text = strings.TrimPrefix(fmt.Sprintf("%s · %d KiB", text, kibibytes(len(d.disk))), " · ")
		}
		return text
	}
	m, chosen := d.limiting()
	name, limit := m.name, m.limit*1024
	if !chosen {
		name = "Choose the remote"
	}
	// Rounded up, so that a file above the limit never shows 100%.
	text := fmt.Sprintf("%s · %d%% of the size limit", name, (f.file.Size()*100+limit-1)/limit)
	if !m.sure {
		text += ", unconfirmed"
	}
	return text
}

// limiting returns the model that limits the size of a Classic file: the chosen
// or the only one, or else the one with the smallest limit.
func (d *Document) limiting() (m model, chosen bool) {
	possible := d.possible()
	if i := slices.IndexFunc(possible, func(m model) bool { return m.name == d.remote }); i >= 0 {
		return possible[i], true
	}
	return slices.MinFunc(possible, func(a, b model) int { return a.limit - b.limit }), len(possible) == 1
}

// withSize adds a warning to what Validate found when the file is too large for
// its remote, or when the file holds a password. Neither is a fault, because a
// save must stay possible.
func (d *Document) withSize(diagnostics []ccf.Diagnostic) []ccf.Diagnostic {
	f, ok := d.format.(*classic)
	if !ok {
		if d.HasPassword() {
			diagnostics = append(diagnostics, ccf.Diagnostic{
				Path: "file", Message: "The file holds a Wi-Fi password in clear text.",
				Text: "This file holds a Wi-Fi password.", Fix: "Share the file only with people who can know it.",
				Place: ccf.WholeFile,
			})
		}
		return diagnostics
	}
	m, chosen := d.limiting()
	size, limit := f.file.Size(), m.limit*1024
	if size <= limit || limit == ccf.RU940Memory || limit == ccf.TSU6000Memory { // Validate has a fault for these two.
		return diagnostics
	}
	article, unconfirmed := "a", ""
	if strings.HasPrefix(m.name, "RU") {
		article = "an"
	}
	if !m.sure {
		unconfirmed = " (unconfirmed)"
	}
	fix := "Remove images or controls."
	switch {
	case !chosen:
		fix = "Choose your remote in the status line, or remove images or controls."
	case d.Remote() != "":
		fix = "Remove images or controls, or choose another remote in the status line."
	}
	return append(diagnostics, ccf.Diagnostic{
		Path:    "file",
		Message: fmt.Sprintf("The configuration needs %d bytes, and %s %s holds %d%s.", size, article, m.name, limit, unconfirmed),
		Text:    fmt.Sprintf("The file needs %d KiB, and %s %s holds %d KiB%s.", kibibytes(size), article, m.name, m.limit, unconfirmed),
		Fix:     fix,
		Place:   ccf.WholeFile,
	})
}

// kibibytes rounds a size up.
func kibibytes(size int) int { return (size + 1023) / 1024 }
