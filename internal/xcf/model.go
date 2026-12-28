// Package xcf reads and checks Pronto Professional configurations (XCF) and
// galleries (XGF).
//
// An XCF file is a ZIP archive with one XML file, its images and its script
// libraries. The archive comment selects the remote and the version. The XML
// holds nested records, and some of them refer to others by id.
//
// File keeps the original archive and XML, and each value has a Span in that XML.
// The tree of File.Root also has the elements that the model does not know.
//
// ControlPanelSettings can hold a Wi-Fi password in clear text. The model does not
// have its content, and no error or diagnostic quotes it. Do not print File.XML,
// File.Root or an Element.
package xcf

import "github.com/wimpysworld/Prontosaurus/internal/archive"

// These types belong to all formats with an archive.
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

// Record is the part that all records share. The ids of images, extenders,
// devices, functions and activities are unique in the file, and those of pages in
// an activity. The vendor editors drop a function whose id another device uses, so
// a new function needs an id that no device has. Other ids can repeat.
type Record struct {
	ID      string
	Element *Element
}

func (r *Record) base() *Record { return r }

type recorder[T any] interface {
	*T
	base() *Record
}

// Ref is a reference to a record. ID is empty when the file has no such
// reference. Target is nil when no record has the ID.
type Ref[T any] struct {
	ID      string
	Element *Element
	Target  *T
}

// target returns the id of the target, or the stored id without one.
func (r Ref[T]) target() (id string, found bool) {
	if r.Target == nil {
		return r.ID, false
	}
	return any(r.Target).(interface{ base() *Record }).base().ID, true
}

// File is a decoded configuration.
type File struct {
	Type    string // The remote, such as "9600" or "TSW9500".
	Version string // Such as "6.1".
	Comment string // The archive comment as stored.
	Archive []byte // The original archive.
	XML     []byte // The original ConfigEdit.xml.
	Root    *Element
	Members map[string]*Member // The members by archive.Key, with the edits.
	stored  map[string]*Member // The members of Archive.

	Images     []*Image
	Extenders  []*Extender
	Devices    []*Device
	Activities []*Activity

	source []byte         // The XML, and then the text that each new record starts from.
	last   map[string]int // The highest id of each kind of record, for a new one.
	joined []*File        // The files whose text MergeActivities put in source.
}

// Image is an image record.
type Image struct {
	Record
	FileName Value[string]
	Member   *Member // Nil when the archive does not have the file.
}

// Extender is a radio or network extender.
type Extender struct {
	Record
	Model      Value[string]
	ExtenderID Value[int] // The number set on the extender. No reference uses it.
	Name       Value[string]
}

// Device is a device with its codes.
type Device struct {
	Record
	ControlType Value[string] // "IR" or "RS".
	Brand       Value[string]
	DeviceType  Value[string]
	Model       Value[string]
	Extender    Ref[Extender]
	Port        int // The number of the port on the extender. Ports gives the limits.
	Functions   []*Function
}

// Function is an infrared code or a serial command.
type Function struct {
	Record
	Name        Value[string]
	Code        Value[string]
	Protected   bool // The vendor editors do not show the code.
	Command     Value[string]
	CommandType Value[string] // "Ascii" or "Hex".
}

// Library is a script file that an activity includes.
type Library struct {
	Record
	FileName Value[string]
	Member   *Member // Nil when the archive does not have the file.
}

// Script is the script of a record.
type Script struct {
	Name Value[string]
	Body Value[string] // With its original line ends.
	// Plain means that the body is not in CDATA sections, so the vendor editors
	// ignore it. Body is empty when it has more than text.
	Plain bool
	// Repeated means that the record has more scripts. Body holds the first.
	Repeated bool
}

// Activity is an activity with its pages and keys. The reusable macros are the
// pages of the activity of kind Macros.
type Activity struct {
	Record
	Kind       string // Such as "Normal", "Home" or "System".
	Name       Value[string]
	ProntoType Value[string] // The remote that the activity was designed for.
	Background Ref[Image]
	Extender   Ref[Extender] // Of an activity of kind LutronLighting.
	Script     Script
	Libraries  []*Library
	ListID     string    // The id of the action list. SetActions keeps it.
	Actions    []*Action // They run at the start.
	Pages      []*Page
	Keys       []*Key
}

// Page is one screen of an activity.
type Page struct {
	Record
	Kind           string // Such as "Normal" or "Overlay", or empty.
	Name           Value[string]
	Hidden         bool
	Script         Script
	RepeatInterval Value[int] // Of the script, in milliseconds.
	Items          []*Item
}

// Point is a position in pixels. It can be outside the screen.
type Point struct{ X, Y int }

// Size is a size in pixels.
type Size struct{ Width, Height int }

// Color is a colour.
type Color struct{ R, G, B uint8 }

// Look is the appearance of an item or a firm key.
type Look struct {
	Position          Value[Point]
	Size              Value[Size]
	Background        Value[Color]
	BackgroundPressed Value[Color] // Buttons and firm keys only.
	Transparent       bool
	Images            []Ref[Image] // A system item can have several.
	Pressed           Ref[Image]
	Label             Label
}

// Label is the text of an item or a firm key.
type Label struct {
	Text       Value[string]
	UsesSymbol Value[bool] // Symbol takes the place of Text.
	Symbol     Value[string]
	FontName   Value[string]
	FontSize   Value[int]
	FontStyle  Value[string] // "Bold", "Italic", both, or empty.
	Color      Value[Color]
	Alignment  Value[string] // Such as "Middle Center".
}

// Item kinds, which are the names of the elements.
const (
	ItemButton = "Button"
	ItemPanel  = "Panel"
	ItemSystem = "SystemItem"
	ItemGroup  = "Group"
)

// Item is a control on a page. Kind is empty for a kind that the model does not
// know.
type Item struct {
	Record
	Kind string
	Look
	Status       Value[string] // What a system item shows, such as "TimeStatus".
	DefaultImage Ref[Image]    // Of a system item.
	Script       Script
	ListID       string // Of the action list. A linked button can share it with its key.
	Actions      []*Action
	Linked       Value[bool]   // The button holds a copy of the actions of a hard key.
	LinkedKey    Value[string] // The name of that key. Without Linked it has no meaning.
	Items        []*Item       // The items of a group.

	from *Activity // Of a copy from CloneItems.
}

// Key kinds, which are the names of the elements.
const (
	KeyFirm = "FirmKey"
	KeyHard = "HardKey"
)

// Key is a physical key of one activity. Only a firm key has a Look.
type Key struct {
	Record
	KeyID          Value[int]
	Kind           string
	NoPunchThrough bool // The key does not use the one of the system activity.
	Look
	Script  Script
	ListID  string // Of the action list.
	Actions []*Action
}

// Action kinds, which are the names of the elements.
const (
	ActionFunction     = "Function"
	ActionJump         = "Jump"
	ActionChannelMacro = "ChannelMacro"
	ActionRelay        = "Relay"
	ActionDelay        = "Delay"
	ActionSound        = "Sound"
)

// Action is one step of an action list. Kind selects the fields that apply, and
// is empty for a kind that the model does not know.
type Action struct {
	Record
	Kind string

	Device       Ref[Device] // Of a function or a channel macro.
	Function     Ref[Function]
	LastFunction Value[string] // The last known name of the function.

	Jump           string // The element that selects the target, such as "PageJump".
	Activity       Ref[Activity]
	Page           Ref[Page]
	OverlayMode    Value[string] // Such as "Toggle".
	TransitionMode Value[string]

	Channel Value[string] // Digits, also with a zero at the start.
	Start   *Action       // A function, or nil. So is End.
	End     *Action

	Extender Ref[Extender] // Of a relay.
	Port     int           // The number of the relay.
	Command  Value[string] // "Open", "Close" or "Toggle".

	Delay   Value[int]    // In milliseconds. A channel macro has one too.
	delayID string        // Of the delay in a channel macro. It counts with the ids of the actions.
	Sound   Value[string] // The file name.
}
