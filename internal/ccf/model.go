// Package ccf reads, checks and writes Classic (CCF) Philips Pronto
// configurations for the TS1000, the RU890, the TSU2000 and the RU940, and for
// the RU970 and the TSU6000 in colour.
//
// Decode returns one Go object for each record in the file, so records that
// share a target share its pointer. Byte slices in the model refer to the
// decoder's copy of the file and must not be modified. To edit the
// configuration, change a field or replace a record with a new one. A new
// record has a zero Span.
package ccf

import "slices"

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
	size   int
}

// Size returns the size of the file with its edits, as the last Validate or
// Encode found it. With a fault that prevents the encoding, it is the size that
// Decode read.
func (f *File) Size() int { return f.size }

// HasColor reports whether the file is for an RU970 or a TSU6000. Such a file
// has 256 colours, two more hard keys, and a radio setting for each device.
func (f *File) HasColor() bool { return f.Header.Capability == CapabilityColor }

// IsEarly reports whether the file has the form of the first remotes.
func (f *File) IsEarly() bool { return f.Header.Capability == earlyCapability && !f.HasTimers() }

// HasTimers reports whether the header has a place for timers.
func (f *File) HasTimers() bool { return f.Header.attrPos == timerHeaderAttrPos }

// HasPrefix reports whether each infrared code has a prefix, as in a TSU2000
// file and in a colour file.
func (f *File) HasPrefix() bool { return f.Header.Capability&udbCapability != 0 }

// KeyNames returns the names of the hard keys of the remote.
func (f *File) KeyNames() []string {
	if f.HasColor() {
		return keyNames[:]
	}
	return keyNames[:KeyFarLeft]
}

// RFChannel returns the stored radio channel of all devices, or false for a
// remote without radio. The value 0 is infrared, and 1 to 4 are the channels 0
// to 3.
func (f *File) RFChannel() (uint8, bool) {
	if !f.HasColor() {
		return 0, false
	}
	return f.Header.ReservedTail[len(f.Header.ReservedTail)-1], true
}

// SetRFChannel changes the value of RFChannel in a colour file. It replaces
// Header.ReservedTail, because the old bytes belong to the decoded file.
func (f *File) SetRFChannel(value uint8) {
	tail := slices.Clone(f.Header.ReservedTail)
	tail[len(tail)-1] = value
	f.Header.ReservedTail = tail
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
	ReservedTail []byte // 2 bytes, or 4 when Tonto wrote the file. In colour 8, and RFChannel reads the last.

	attrPos uint32 // It selects the form of the header.
	// noFirstCRCPos tells that the first of the two CRC positions is 0.
	noFirstCRCPos bool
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

// Color is a stored foreground and background. Both are levels from 0 (black)
// to 3 (white) in one byte, or indexes of the 256 colours in four bytes.
type Color struct {
	Raw     uint32
	Indexed bool // Raw has four bytes.
}

// Foreground returns the level or the index of the foreground.
func (c Color) Foreground() uint8 {
	if c.Indexed {
		return uint8(c.Raw >> 24)
	}
	return uint8(c.Raw & 3)
}

// Background returns the level or the index of the background. The file holds
// the background three times, and this is the lowest one.
func (c Color) Background() uint8 {
	if c.Indexed {
		return uint8(c.Raw & 0xff)
	}
	return uint8(c.Raw >> 2 & 3)
}

// Hard keys, as indexes of Device.Keys and as P2 of an ActionKeyAlias.
const (
	KeyLeft = iota
	KeyRight
	KeyVolumeDown
	KeyVolumeUp
	KeyChannelDown
	KeyChannelUp
	KeyMute
	KeyFarLeft // This and the next key are only on a colour remote.
	KeyFarRight
	keyCount
)

var keyNames = [keyCount]string{
	"left", "right", "volume down", "volume up", "channel down", "channel up", "mute", "far left", "far right",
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

	// Only a colour file has these fields.
	FarLeftKeyName  *String
	FarRightKeyName *String
	RFExtender      uint8 // 0 sends infrared, and 1 to 16 are the extender IDs 0 to F.
	Reserved2       uint32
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
// values. The pointers are the targets that P1 and P2 select for this Type. A
// special jump has a Device only when P1 names one.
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
	// Prefix holds the 6 bytes before Data in a TSU2000 or a colour file. Their
	// meaning is not known. A save writes zeros for nil, as Tonto does for a new code.
	Prefix []byte
	Data   []byte
}

// stored returns the bytes after the name.
func (i *IRCode) stored(prefixed bool) []byte {
	prefix := i.Prefix
	if prefixed && prefix == nil {
		prefix = make([]byte, prefixSize)
	}
	return slices.Concat(prefix, i.Data)
}

// Icon is an image. Data holds the stored, possibly compressed, pixels.
type Icon struct {
	Span
	Width, Height uint16
	Type          uint16
	Data          []byte
}

// ComputeCRC returns the CRC-16/XMODEM of the bytes before the stored CRC.
func (f *File) ComputeCRC() uint16 { return CRC16(f.data[:f.Header.CRCPos]) }

// CRC16 returns the CRC-16/XMODEM of data. The serial protocol uses it too.
func CRC16(data []byte) uint16 {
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
