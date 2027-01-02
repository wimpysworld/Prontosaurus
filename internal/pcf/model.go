// Package pcf reads, checks and writes Pronto NG (PCF) configurations, the
// ProntoNEO (NCF) ones, which have the same records in another XML dialect, and
// the Pronto Professional (XCF) ones of version 4.1.
//
// A PCF file is a ZIP archive with one XML file and its images. The archive
// comment selects the variant. The XML holds tables of records that refer to
// each other by id.
//
// Decode returns one Go object for each record, so records that share a target
// share its pointer. File keeps the original archive and XML, and each value
// has a Span in that XML. A change to one value therefore needs no other change
// to the text. Byte slices in the model must not be modified.
//
// To edit a configuration, change the value of the position, the size, the font,
// a colour or the alignment of an Item, or Hidden or a value of a Timer, or call
// SetText, SetActions, SetAction, SetCode, SetScript or an operation that adds,
// copies, moves or deletes a part. Encode writes no other change. A new record
// never has an Element or an ID.
//
// The ControlPanelSettings of version 4.1 can hold a Wi-Fi key in clear text. No
// error or diagnostic quotes them. Do not print File.XML, File.Root or an Element.
package pcf

import (
	"image"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// These types belong to all formats. In a new record, a Span is where the text
// that the record starts from has the value.
type (
	Span        = archive.Span
	Element     = archive.Element
	Member      = archive.Member
	FormatError = archive.FormatError
)

// Value is a value with the range of its text. An absent value has a zero Span.
type Value[T any] struct {
	Span
	Value T
}

// Record is the part that all records share. An id is unique in its table.
type Record struct {
	ID      int
	Element *Element

	from *Element // The text that a new record starts from, or nil.
}

func (r *Record) base() *Record { return r }

// recorder is a pointer to a type of record.
type recorder[T any] interface {
	*T
	base() *Record
}

// Ref is a reference to a record. Element is nil when the file has no such
// reference. Target is nil when no record has the ID. After an edit, only
// Target is correct.
type Ref[T any] struct {
	ID      int
	Element *Element
	Target  *T
}

// Variant is the content of the archive comment.
type Variant struct {
	Type    string // Such as "007".
	Version string // Such as "003.001".
}

// older reports whether the file has the element forms of version 001.000.
func (v Variant) older() bool { return v.Version == "001.000" && v.Family() == NG }

// beforeVersion3 reports whether the file has the element forms that the versions
// 001.000 and 002.000 share.
func (v Variant) beforeVersion3() bool { return v.older() || v.Version == "002.000" }

// File is a decoded configuration.
type File struct {
	Variant Variant
	Comment string // The archive comment as stored.
	Archive []byte // The original archive.
	XML     []byte // The original ConfigEdit.xml.
	Root    *Element

	SystemDevice   Ref[Device] // Pronto NG only.
	Home           Ref[Device]
	FirstDevice    Ref[Device]
	TemplateDevice Ref[Device]
	FirstTimer     Ref[Timer]
	CFReadOnly     Value[bool] // Its effect on a remote is not known.

	// The tables hold each record in file order, used or not.
	Bitmaps     []*Bitmap
	Settings    []*Settings
	Actions     []*Action
	ActionLists []*ActionList
	Strings     []*String
	Items       []*Item
	Keys        []*Key
	Pages       []*Page
	Devices     []*Device
	Timers      []*Timer

	lines   string             // The line end of the XML, or nothing.
	source  []byte             // XML, and after it the text of parts and of joined.
	joined  []*File            // The files that MergeDevices copied from.
	parts   *Element           // The records that an added part starts from.
	images  []*Bitmap          // The original Bitmaps.
	members map[string]*Member // The original members by archive.Key.
	damaged []*Member
	foreign []int // The ids in elements that the model does not know.

	extenders []Ref[String] // The names of the extenders of version 4.1.
}

// Bitmap is an image record.
type Bitmap struct {
	Record
	FileName Value[string]
	Member   *Member // Nil when the archive does not have the file.
	// Transparency is the name of the element that selects the mode, such as
	// AlphaTransparency, or empty. Image does not apply it.
	Transparency          string
	TransparentColorIndex Value[int]

	checked bool // Validate has decoded the image, and problem is the result.
	problem error
}

// Settings holds the database and RF settings of a device. The database values
// are hexadecimal. So are Channel, from 0 to 3, and Extender, from 0 to f. A
// device without the two sends infrared, and a device with 0 and 0 uses radio.
type Settings struct {
	Record
	DeviceType Value[string]
	CodeSet    Value[string]
	Brand      Value[string]
	Channel    Value[string]
	Extender   Value[string]
}

// String is a label or a name.
type String struct {
	Record
	// Raw is the text after the \xNN escapes are decoded. Bytes above 0x7f can
	// be symbols of the remote's font.
	Raw Value[[]byte]
}

// Text returns the string with each byte read as Latin-1.
func (s *String) Text() string {
	runes := make([]rune, len(s.Raw.Value))
	for i, b := range s.Raw.Value {
		runes[i] = rune(b)
	}
	return string(runes)
}

// Point is a position in pixels. It can be outside the screen.
type Point struct{ X, Y int }

// Size is a size in pixels.
type Size struct{ Width, Height int }

// Color is a colour. Grey remotes use equal parts.
type Color struct{ R, G, B uint8 }

// Font is a font name and size. Text without a font has the name NONE.
type Font struct {
	Name string
	Size int
}

// Item kinds, which are the names of the elements.
const (
	ItemButton = "BUTTON"
	ItemPanel  = "PANEL"
	ItemStatus = "STATUSFIELD"
	ItemFrame  = "FRAME"
)

// Item is a control on a page. Later items draw on top. One item can be on
// several pages. Kind is empty for a kind that the model does not know.
type Item struct {
	Record
	Kind             string
	Status           string // The status that a STATUSFIELD shows, such as TIMESTATUS.
	Position         Value[Point]
	Size             Value[Size]
	TextColor        Value[Color]
	BGColor          Value[Color]
	TextColorPressed Value[Color] // Buttons only, as is BGColorPressed.
	BGColorPressed   Value[Color]
	Font             Value[Font]
	TextAlignment    Value[string] // Such as "CENTER TOP".
	SystemObject     Value[string]
	BitmapNormal     Ref[Bitmap]
	BitmapPressed    Ref[Bitmap]
	Bitmaps          []Ref[Bitmap] // The images of a panel or a status field.
	Label            Ref[String]
	ActionList       Ref[ActionList]
	Items            []Ref[Item] // The items of a frame.
	NoFill           bool        // The page shows through a panel. Only version 4.1 has it.
	System           bool        // A system function (GID) takes the place of the actions.
	Script           string      // Buttons of version 4.1 only. It has its stored line ends.
}

// Bounds returns the space of the item on its page. A width or a height of -1,
// which real iPronto files have, covers nothing.
func (i *Item) Bounds() image.Rectangle {
	at := image.Point(i.Position.Value)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(max(0, i.Size.Value.Width), max(0, i.Size.Value.Height)))}
}

// Transparency returns the one transparency that a colour remote has for the two
// images of a button. The Philips editor chooses it in this way.
func (i *Item) Transparency() string {
	normal, pressed := i.BitmapNormal.Target, i.BitmapPressed.Target
	switch {
	case normal == nil:
		return "AlphaTransparency"
	case normal.Transparency == "NoTransparency" && pressed != nil:
		return pressed.Transparency
	}
	return normal.Transparency
}

// Key kinds, which are the names of the elements.
const (
	KeyFirm = "FIRMKEY"
	KeyHard = "HARDKEY"
)

// Key is a physical key of one device. A firm key has a label on the screen.
type Key struct {
	Record
	Kind       string
	KeyID      Value[int]
	Label      Ref[String]
	ActionList Ref[ActionList]
	System     bool // As for an item.
	// NoPunchThrough tells that the key does not use the actions of the system
	// device. Only version 4.1 has it.
	NoPunchThrough bool
}

// Page is one screen of a device.
type Page struct {
	Record
	Name   Ref[String]
	Hidden Value[bool]
	Items  []Ref[Item]
	Next   Ref[Page]
	Script string // As for an item.
}

// Device is a MODULE record.
type Device struct {
	Record
	Name       Ref[String]
	Hidden     Value[bool]
	FirstPage  Ref[Page]
	Next       Ref[Device]
	Settings   Ref[Settings]
	ActionList Ref[ActionList]
	Keys       []Ref[Key]
}

// ActionList is an ordered list of actions.
type ActionList struct {
	Record
	Actions []Ref[Action]
}

// Action kinds, which are the names of the elements.
const (
	ActionIRCode       = "BASICIRCODE"
	ActionDatabaseCode = "SPECIFICDBCODE"
	// ActionDeviceCode is a database code too, but its function is in the record of
	// the button or the key, and its database is that of the device.
	ActionDeviceCode  = "DBCODE"
	ActionButtonAlias = "BUTTONALIAS"
	ActionJump        = "JUMPALIAS"
	ActionKeyAlias    = "KEYALIAS"
	ActionDelay       = "Delay"
	ActionBeep        = "Beep"
)

// Action is one step of an action list. Kind selects the fields that apply, and
// is empty for a kind that the model does not know.
type Action struct {
	Record
	Kind       string
	Name       Ref[String]   // The name of an IR code.
	Code       Value[string] // An IR code in an undocumented Philips form.
	FunctionID Value[string] // The function of a database code or of a SPECIALACTION. A ProntoNEO control has it.
	Settings   Ref[Settings] // The database of a database code.
	Device     Ref[Device]   // The device of a jump or an alias.
	Page       Ref[Page]
	Button     Ref[Item]
	// KeyID is the KeyID of a key alias in Device. It has no Span in version
	// 001.000, which has it as the id of a KeyRef.
	KeyID Value[int]
	Delay Value[int] // In milliseconds. ProntoProEdit NG shows 700 as 0.70 sec.
	Beep  Value[string]

	// Kept is the element of a version 4.1 action that Prontosaurus can only copy,
	// move and delete, such as SOUNDACTION. Kind is then empty, except for an IR code.
	Kept string
	// Texts are the name, brand, device, model and function of a MYDBCODE.
	Texts [5]Ref[String]

	database *Settings // Of the device of a ProntoNEO database code.

	edited bool // SetAction changed the record in its place.
}

// Key returns the key that a key alias selects with KeyID, or nil.
func (a *Action) Key() *Key {
	if a.Device.Target == nil || a.Kind != ActionKeyAlias {
		return nil
	}
	return a.Device.Target.key(a.KeyID.Value)
}

func (d *Device) key(id int) *Key {
	for _, k := range d.Keys {
		if k.Target != nil && k.Target.KeyID.Span != (Span{}) && k.Target.KeyID.Value == id {
			return k.Target
		}
	}
	return nil
}

// Timer runs one action list at a start time and one at a stop time. Its values
// hold the stored text, because a file can have one that nobody knows.
type Timer struct {
	Record
	StartTime   Value[string] // Such as "19:30:00".
	StopTime    Value[string]
	StartDate   Value[string] // Such as "000;2004/11/15". The purpose of the prefix is not known.
	EndDate     Value[string] // The last date of a timer that repeats.
	EndDateUsed Value[string] // "true" or "false", as is Active.
	RepeatRate  Value[string] // "NONE", "DAILY" or "WEEKLY".
	RepeatDays  Value[string] // Such as "Mon Tue".
	Active      Value[string]
	Label       Ref[String]
	Start       Ref[ActionList]
	Stop        Ref[ActionList]
}

type timerValue struct {
	name  string // The name of the element.
	value *Value[string]
}

func (t *Timer) values() []timerValue {
	return []timerValue{
		{"StartTime", &t.StartTime},
		{"StopTime", &t.StopTime},
		{"StartDate", &t.StartDate},
		{"RepeatEndDate", &t.EndDate},
		{"RepeatEndDateUsed", &t.EndDateUsed},
		{"RepeatRate", &t.RepeatRate},
		{"RepeatDays", &t.RepeatDays},
		{"Active", &t.Active},
	}
}
