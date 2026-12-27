// Package ccf reads, checks and writes Classic (CCF) Philips Pronto
// configurations for the RU940.
//
// Decode returns one Go object for each record in the file, so records that
// share a target share its pointer. Byte slices in the model refer to the
// decoder's copy of the file and must not be modified. To edit the
// configuration, change a field or replace a record with a new one. A new
// record has a zero Span.
package ccf

// Span is the position of a record in the file.
type Span struct {
	Offset int
	Length int
}

// File is a decoded configuration.
type File struct {
	Header Header
	// StoredCRC is the value in the file. Decode does not compare it with
	// ComputeCRC.
	StoredCRC uint16
	// Opaque lists, in file order, the bytes before the CRC that no record
	// covers.
	Opaque []Span

	data   []byte
	starts map[int]bool // The offset of each record, with the header.
}

// Header is the record at the start of the file.
type Header struct {
	Span
	Version      *String
	Reserved1    uint32
	CRCPos       uint32
	Year         uint16
	Month        uint8
	Day          uint8
	Reserved2    uint8
	Hour         uint8
	Minute       uint8
	Second       uint8
	Reserved3    uint32
	Capability   uint32
	FirstHome    *Device
	FirstDevice  *Device
	FirstMacro   *Device
	FirstTimer   *Timer
	Attributes   uint32
	MacroPanel   *Panel
	ReservedTail []byte // 2 bytes, or 4 when Tonto wrote the file.
}

// String is a length-prefixed string without its length byte.
type String struct {
	Span
	Raw []byte
}

// Text returns the string with each byte read as Latin-1.
func (s *String) Text() string {
	runes := make([]rune, len(s.Raw))
	for i, b := range s.Raw {
		runes[i] = rune(b)
	}
	return string(runes)
}

// Color is a stored grey colour byte.
type Color uint8

// Foreground returns the foreground level, from 0 (black) to 3 (white).
func (c Color) Foreground() uint8 { return uint8(c) & 3 }

// Background returns the background level, from 0 (black) to 3 (white). The
// byte holds the background three times, and this is the lowest pair.
func (c Color) Background() uint8 { return uint8(c) >> 2 & 3 }

// Hard keys, as indexes of Device.Keys and as P2 of an ActionKeyAlias.
const (
	KeyLeft = iota
	KeyRight
	KeyVolumeDown
	KeyVolumeUp
	KeyChannelDown
	KeyChannelUp
	KeyMute
	keyCount
)

// KeyNames holds the names of the hard keys.
var KeyNames = [keyCount]string{
	"left", "right", "volume down", "volume up", "channel down", "channel up", "mute",
}

// Device is a home, device or macro entry.
type Device struct {
	Span
	Next           *Device
	Name           *String
	IconUnselected *Icon
	IconSelected   *Icon
	Actions        *ActionList
	Keys           [keyCount]*ActionList
	Reserved       uint32
	LeftKeyName    *String
	RightKeyName   *String
	FirstPanel     *Panel
	Attributes     uint8
}

// Panel is one screen of a device.
type Panel struct {
	Span
	Next     *Panel
	Name     *String
	Hidden   bool
	Children []Child
}

// Child types.
const (
	ChildFrame  = 0
	ChildButton = 1
)

// Child places a frame or a button inside its container. Later children draw
// on top. Both pointers are nil when the stored pointer is null.
type Child struct {
	Span
	X, Y   int16
	Type   uint8
	Frame  *Frame
	Button *Button
}

// Frame is a container with an optional background image.
type Frame struct {
	Span
	Width, Height uint16
	Name          *String
	Icon          *Icon
	Reserved      uint32
	Font          uint8
	Colors        Color
	Children      []Child
}

// Button states, as indexes of Button.States. A button is active when it has
// actions, and selected while it is pressed.
const (
	InactiveUnselected = iota
	InactiveSelected
	ActiveUnselected
	ActiveSelected
	stateCount
)

// ButtonState is the appearance of a button in one state.
type ButtonState struct {
	Icon   *Icon
	Colors Color
}

// Button is a touch-screen button.
type Button struct {
	Span
	Width, Height uint16
	Actions       *ActionList
	Name          *String
	IDTag         *String
	Font          uint8
	Reserved      uint8
	States        [stateCount]ButtonState
}

// ActionList is an ordered list of actions.
type ActionList struct {
	Span
	Actions []Action
}

// Action types.
const (
	ActionIRCode      = 1
	ActionButtonAlias = 2
	ActionJump        = 3
	ActionDelay       = 4 // P2 is in milliseconds.
	ActionKeyAlias    = 5 // P2 is a hard key.
	ActionDeviceAlias = 6
	ActionTimer       = 7
	ActionBeep        = 8
	ActionMarantzJump = 9
)

// Special jumps, as P2 of a jump action.
const (
	JumpForward    = 0xbbbbbbbb
	JumpBack       = 0xcccccccc
	JumpScrollDown = 0xdddddddd
	JumpScrollUp   = 0xeeeeeeee
	JumpMouseMode  = 0xffffffff
)

// Action is one step of an action list or a timer. P1 and P2 are the stored
// values. The pointers are the targets that P1 and P2 select for this Type.
type Action struct {
	Span
	Type   uint8
	P1, P2 uint32
	Device *Device
	Button *Button
	Panel  *Panel
	IRCode *IRCode
	Timer  *Timer
}

// IsSpecialJump reports whether P2 is a jump command and not a panel.
func (a *Action) IsSpecialJump() bool {
	if a.Type != ActionJump && a.Type != ActionMarantzJump {
		return false
	}
	switch a.P2 {
	case JumpForward, JumpBack, JumpScrollDown, JumpScrollUp, JumpMouseMode:
		return true
	}
	return false
}

// Timer runs one action at a start time and one at an end time.
type Timer struct {
	Span
	Next        *Timer
	StartDays   uint8
	Reserved1   uint8
	StartTime   uint16 // Minutes after midnight.
	EndDays     uint8
	Reserved2   uint8
	EndTime     uint16 // Minutes after midnight.
	StartAction Action
	EndAction   Action
}

// IRCode is an infrared code. Data holds Pronto Hex as big-endian words.
type IRCode struct {
	Span
	Name *String
	Data []byte
}

// Icon is an image. Data holds the stored, possibly compressed, pixels.
type Icon struct {
	Span
	Width, Height uint16
	Type          uint16
	Data          []byte
}

// ComputeCRC returns the CRC-16/XMODEM of the bytes before the stored CRC.
func (f *File) ComputeCRC() uint16 { return crc16(f.data[:f.Header.CRCPos]) }

func crc16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b) << 8
		for range 8 {
			carry := crc&0x8000 != 0
			crc <<= 1
			if carry {
				crc ^= 0x1021
			}
		}
	}
	return crc
}
