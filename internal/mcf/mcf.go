// Package mcf reads the project of a TSU9200, which Pronto Configurator saves
// as a SQLite 3 database. It never writes one.
package mcf

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"

	"golang.org/x/image/bmp"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// ScreenWidth and ScreenHeight are the size of the screen in pixels. No image
// of a project is larger.
const (
	ScreenWidth  = 176
	ScreenHeight = 220
)

// Project holds each record in the order of its sequence, also a record that
// no other one refers to.
type Project struct {
	Info       []Setting
	Panel      []Setting
	Activities []*Activity
	Devices    []*Device
	Functions  []*Function
	Keys       []*Key
	Macros     []*Macro
	Favorites  []*Favorite

	diagnostics []ccf.Diagnostic
}

// Setting is a value of the project or of the control panel.
type Setting struct{ Name, Value string }

// Activity is something that a person does with several devices.
type Activity struct {
	ID        int64
	Name      string
	Media     string // 0 is non-media, 1 is media, 2 is PCX non-media and 3 is PCX media.
	Icon      Image
	Devices   []*Device
	Keys      []*Key
	Favorites []*Favorite

	place string
}

// Device is a set of codes. Extender, IRPort and Channel are empty when the
// project has no link to an extender for it.
type Device struct {
	ID                 int64
	Brand, Type, Model string
	Port               string
	Extender           string // 255 is none.
	IRPort, Channel    string
	Functions          []*Function

	place string
}

// Function is one command of a device. More than one of the kinds of code can
// be present.
type Function struct {
	ID                   int64
	Name                 string
	Device               *Device
	IR, Serial, Ethernet bool
	Protected            bool
}

// Key starts a macro in an activity.
type Key struct {
	ID       int64
	Activity *Activity
	// Number is 0 for the macro of the activity, 1 to 46 for a hard key, less
	// than 0 for a function on the screen, and 100 or more for a favorite.
	Number   int64
	Name     string    // The id of the favorite when the key belongs to one.
	Favorite *Favorite // Or nil.
	Macro    *Macro    // Nil when the key does nothing.
}

// Macro is a list of actions.
type Macro struct {
	ID      int64
	Actions []*Action
}

// Action is one step of a macro. Type and Value are the text of the file.
type Action struct {
	Type, Value string
	// Target is a *Function, *Macro, *Activity, *Key or *Favorite, or nil.
	Target any
}

// Favorite is a channel of an activity.
type Favorite struct {
	ID             int64
	Activity       *Activity
	Name           string
	Image          Image
	Channel, Delay string
	Start, Stop    *Function // Nil for none.
}

// Image is the text of a BMP file: hexadecimal pairs with hyphens. It is empty
// when there is no image.
type Image string

// Decode returns the picture. An error describes the damage.
func (i Image) Decode() (image.Image, error) {
	const longest = 3 * (ScreenWidth*ScreenHeight*4 + 2048) // 32 bits a pixel, and the headers.
	if len(i) > longest {
		return nil, errors.New("the image is too large")
	}
	data, err := hex.DecodeString(strings.ReplaceAll(string(i), "-", ""))
	if err != nil {
		return nil, fmt.Errorf("the image is not hexadecimal text: %w", err)
	}
	config, err := bmp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image cannot be read: %w", err)
	}
	if w, h := config.Width, config.Height; w < 1 || h < 1 || w > ScreenWidth || h > ScreenHeight {
		return nil, fmt.Errorf("the image is %dx%d, and the limit is %dx%d", w, h, ScreenWidth, ScreenHeight)
	}
	img, err := bmp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image cannot be read: %w", err)
	}
	return img, nil
}

// Validate reports the links to records that are not in the project.
func (p *Project) Validate() []ccf.Diagnostic { return p.diagnostics }

// missing reports a link from an object to a record that does not exist.
func (p *Project) missing(object any, place string, action int, kind, id string) {
	at := place
	if action > 0 {
		at = fmt.Sprintf("%s, action %d", place, action)
	}
	p.diagnostics = append(p.diagnostics, ccf.Diagnostic{
		Severity: ccf.Warning, Object: object, Path: at, Place: at, Action: action,
		Message: fmt.Sprintf("It refers to %s %.64q, which does not exist.", kind, id),
		Text:    fmt.Sprintf("The %s of this item is not in the file.", kind),
		Fix:     ccf.NoFix,
	})
}

// startOf returns enough of a name for a place. Many records can use one name, and
// a damaged file can have a very long one.
func startOf(name string) string { return name[:min(len(name), 1024)] }

func (k *Key) place() string {
	parent, name := "", k.Name
	if k.Activity != nil {
		parent = k.Activity.place
	}
	if k.Favorite != nil {
		name = k.Favorite.Name
	}
	return ccf.PlaceIn(parent, "key", int(k.Number), startOf(name))
}

// reader keeps the first error and ignores later ones.
type reader struct {
	db  *database
	err error
}

func (r *reader) rows(table string, columns ...string) [][]any {
	if r.err != nil {
		return nil
	}
	rows, err := r.db.rows(table, columns...)
	r.err = err
	return rows
}

// ordered sorts the rows by the sequence number in their first column.
func (r *reader) ordered(table string, columns ...string) [][]any {
	rows := r.rows(table, columns...)
	for _, row := range rows {
		row[0], _ = number(row[0])
	}
	slices.SortStableFunc(rows, func(a, b []any) int { return cmp.Compare(a[0].(int64), b[0].(int64)) })
	return rows
}

func (r *reader) settings(table string) []Setting {
	var out []Setting
	for _, row := range r.rows(table, "Keys", "Value") {
		out = append(out, Setting{text(row[0]), text(row[1])})
	}
	return out
}

// names reads a table of ids and names.
func (r *reader) names(table, id, name string) map[int64]string {
	out := map[int64]string{}
	for _, row := range r.rows(table, id, name) {
		put(out, row[0], text(row[1]))
	}
	return out
}

// put adds a record by its id. No link can find a record whose id is not a number.
func put[T any](records map[int64]T, id any, record T) {
	if n, ok := number(id); ok {
		records[n] = record
	}
}

// find returns the record that a link names. A link that is not a number names
// none.
func find[T any](records map[int64]T, link any) (record T, found bool) {
	if n, ok := number(link); ok {
		record, found = records[n]
	}
	return record, found
}

// Decode reads a project. It accepts a link to a record that is missing, and
// Project.Validate reports it.
func Decode(data []byte) (*Project, error) {
	db, err := open(data)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{
		"O_ProjectInfo", "O_Activity", "O_HardKeys_Map", "O_Macro", "O_SetOfCodes", "O_CodeLink", "O_Codes", "O_Favorites",
	} {
		if !db.has(name) {
			return nil, fmt.Errorf("%w: mcf: the database has no table %s", ccf.ErrOtherFile, name)
		}
	}
	r := &reader{db: db}
	p := &Project{Info: r.settings("O_ProjectInfo"), Panel: r.settings("O_ControlPanelSettings")}
	devices := p.readDevices(r)
	functions := p.readFunctions(r, devices)
	activities := p.readActivities(r, devices)
	favorites := p.readFavorites(r, activities, functions)
	p.readKeys(r, activities, functions, favorites)
	if r.err != nil {
		return nil, r.err
	}
	return p, nil
}

func (p *Project) readDevices(r *reader) map[int64]*Device {
	brands := r.names("O_Brands", "BrandID", "BrandName")
	types := r.names("O_DeviceTypes", "TypeID", "TypeName")
	devices := map[int64]*Device{}
	for _, row := range r.rows("O_SetOfCodes", "SetOfCodesID", "BrandID", "TypeID", "ModelName", "Port") {
		brand, hasBrand := find(brands, row[1])
		kind, hasType := find(types, row[2])
		d := &Device{Brand: brand, Type: kind, Model: text(row[3]), Port: text(row[4])}
		d.ID, _ = number(row[0])
		d.place = ccf.PlaceIn("", "device", int(d.ID), startOf(d.Brand)+" "+startOf(d.Model))
		if !hasBrand {
			p.missing(d, d.place, 0, "brand", text(row[1]))
		}
		if !hasType {
			p.missing(d, d.place, 0, "type", text(row[2]))
		}
		p.Devices = append(p.Devices, d)
		put(devices, row[0], d)
	}
	for _, row := range r.rows("O_LinkExtenderInfo", "SetOfCodesId", "Extender", "IRPort", "ChannelID") {
		d, _ := find(devices, row[0])
		if d == nil {
			p.missing(nil, "Extender", 0, "device", text(row[0]))
			continue
		}
		d.Extender, d.IRPort, d.Channel = text(row[1]), text(row[2]), text(row[3])
	}
	return devices
}

func (p *Project) readFunctions(r *reader, devices map[int64]*Device) map[int64]*Function {
	codes := map[int64]Function{}
	for _, row := range r.rows("O_Codes", "CodeID", "IRCode", "SerialCode", "EthernetCode", "IsRCSCode") {
		protected := text(row[4])
		put(codes, row[0], Function{
			IR: text(row[1]) != "", Serial: text(row[2]) != "", Ethernet: text(row[3]) != "",
			Protected: protected != "" && protected != "0",
		})
	}
	functions := map[int64]*Function{}
	for _, row := range r.rows("O_CodeLink", "CodeLinkID", "SetOfCodesID", "CodeID", "FunctionName") {
		f, hasCode := find(codes, row[2])
		f.Name = text(row[3])
		f.ID, _ = number(row[0])
		f.Device, _ = find(devices, row[1])
		parent := ""
		if f.Device != nil {
			parent = f.Device.place
			f.Device.Functions = append(f.Device.Functions, &f)
		}
		place := ccf.PlaceIn(parent, "function", int(f.ID), f.Name)
		if f.Device == nil {
			p.missing(&f, place, 0, "device", text(row[1]))
		}
		if !hasCode {
			p.missing(&f, place, 0, "code", text(row[2]))
		}
		p.Functions = append(p.Functions, &f)
		put(functions, row[0], &f)
	}
	return functions
}

func (p *Project) readActivities(r *reader, devices map[int64]*Device) map[int64]*Activity {
	activities := map[int64]*Activity{}
	for _, row := range r.ordered("O_Activity", "ActivitySequence", "ActivityID", "ActivityName", "IconImage", "IsMediaActivity") {
		a := &Activity{Name: text(row[2]), Icon: Image(text(row[3])), Media: text(row[4])}
		a.ID, _ = number(row[1])
		a.place = ccf.PlaceIn("", "activity", int(a.ID), a.Name)
		p.Activities = append(p.Activities, a)
		put(activities, row[1], a)
	}
	for _, row := range r.rows("O_Activity_Components_Map", "ActivityID", "SetOfCodesID") {
		a, _ := find(activities, row[0])
		d, _ := find(devices, row[1])
		switch {
		case a == nil && d == nil:
			p.missing(nil, "Activity", 0, "activity", text(row[0]))
		case a == nil:
			p.missing(d, d.place, 0, "activity", text(row[0]))
		case d == nil:
			p.missing(a, a.place, 0, "device", text(row[1]))
		default:
			a.Devices = append(a.Devices, d)
		}
	}
	return activities
}

func (p *Project) readFavorites(r *reader, activities map[int64]*Activity, functions map[int64]*Function) map[int64]*Favorite {
	favorites := map[int64]*Favorite{}
	for _, row := range r.ordered("O_Favorites", "FavoriteSequence", "FavoriteID", "ActivityID", "FavoriteName",
		"FavoriteImage", "Channel", "Delay", "StartAction", "StopAction") {
		f := &Favorite{Name: text(row[3]), Image: Image(text(row[4])), Channel: text(row[5]), Delay: text(row[6])}
		f.ID, _ = number(row[1])
		f.Activity, _ = find(activities, row[2])
		f.Start, _ = find(functions, row[7])
		f.Stop, _ = find(functions, row[8])
		parent := ""
		if f.Activity != nil {
			parent = f.Activity.place
			f.Activity.Favorites = append(f.Activity.Favorites, f)
		}
		place := ccf.PlaceIn(parent, "favourite", int(f.ID), f.Name)
		if f.Activity == nil {
			p.missing(f, place, 0, "activity", text(row[2]))
		}
		if id := text(row[7]); f.Start == nil && id != "" && id != "-1" {
			p.missing(f, place, 0, "start action", id)
		}
		if id := text(row[8]); f.Stop == nil && id != "" && id != "-1" {
			p.missing(f, place, 0, "stop action", id)
		}
		p.Favorites = append(p.Favorites, f)
		put(favorites, row[1], f)
	}
	return favorites
}

func (p *Project) readKeys(r *reader, activities map[int64]*Activity, functions map[int64]*Function, favorites map[int64]*Favorite) {
	macros := map[int64]*Macro{}
	for _, row := range r.ordered("O_Macro", "ActionSequence", "MacroID", "ActionType", "Action") {
		m, found := find(macros, row[1])
		if !found {
			m = &Macro{}
			m.ID, _ = number(row[1])
			put(macros, row[1], m)
			p.Macros = append(p.Macros, m)
		}
		m.Actions = append(m.Actions, &Action{Type: text(row[2]), Value: text(row[3])})
	}
	slices.SortFunc(p.Macros, func(a, b *Macro) int { return cmp.Compare(a.ID, b.ID) })

	keys := map[int64]*Key{}
	owners := map[*Macro]*Key{}
	for _, row := range r.ordered("O_HardKeys_Map", "KeySequence", "HardKeyID", "ActivityID", "KeyID", "KeyName", "MacroID") {
		// The vendor program writes a row for each hard key, also for a key
		// without actions. So an absent macro is not a problem.
		k := &Key{Name: text(row[4])}
		k.ID, _ = number(row[1])
		k.Activity, _ = find(activities, row[2])
		k.Number, _ = number(row[3])
		k.Macro, _ = find(macros, row[5])
		if k.Number >= 100 {
			k.Favorite, _ = find(favorites, row[4])
			if k.Favorite == nil {
				p.missing(k, k.place(), 0, "favourite", k.Name)
			}
		}
		if k.Activity == nil {
			p.missing(k, k.place(), 0, "activity", text(row[2]))
		} else {
			k.Activity.Keys = append(k.Activity.Keys, k)
		}
		if _, ok := number(row[5]); !ok && text(row[5]) != "" {
			p.missing(k, k.place(), 0, "macro", text(row[5]))
		}
		if k.Macro != nil && owners[k.Macro] == nil {
			owners[k.Macro] = k
		}
		p.Keys = append(p.Keys, k)
		put(keys, row[1], k)
	}

	used := map[*Macro]bool{}
	for _, m := range p.Macros {
		for i, a := range m.Actions {
			var kind string
			switch a.Type {
			case "IR", "PCX":
				kind = "function"
				a.Target = target(functions, a.Value)
			case "NM":
				kind = "macro"
				a.Target = target(macros, a.Value)
				if inner, ok := a.Target.(*Macro); ok {
					used[inner] = true
				}
			case "JumpToHome":
				kind = "activity"
				a.Target = target(activities, a.Value)
			case "JumpToMore":
				kind = "key"
				a.Target = target(keys, a.Value)
			case "JumpToFavorite":
				kind = "favourite"
				a.Target = target(favorites, a.Value)
			default:
				continue
			}
			if a.Target != nil {
				continue
			}
			if k := owners[m]; k != nil {
				p.missing(k, k.place(), i+1, kind, a.Value)
			} else {
				p.missing(m, ccf.PlaceIn("", "macro", int(m.ID), ""), i+1, kind, a.Value)
			}
		}
	}
	unused := 0
	for _, m := range p.Macros {
		if owners[m] == nil && !used[m] {
			unused++
		}
	}
	if unused > 0 { // The window shows a macro only at its key.
		text := "No key uses 1 list of actions in this file."
		if unused > 1 {
			text = fmt.Sprintf("No key uses %d lists of actions in this file.", unused)
		}
		p.diagnostics = append(p.diagnostics, ccf.Diagnostic{Severity: ccf.Warning, Message: text, Place: ccf.WholeFile, Text: text, Fix: ccf.NoFix})
	}
}

// target returns nil for an absent record, and not a nil pointer in an
// interface.
func target[T any](records map[int64]*T, link string) any {
	if record, found := find(records, link); found {
		return record
	}
	return nil
}
