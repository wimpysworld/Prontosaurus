package ngdata

import (
	"fmt"

	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// The marks of an action. A timed action has a duration too.
const (
	delayMark  = 0x08
	actionMark = 0x0c
	timedMark  = 0x0e
)

func (c *converter) action(at uint32) string {
	r := c.record(at, 6)
	number, mark, value := r[0], r[1], r.u32(2)
	want := byte(actionMark)
	switch number {
	case 0x07:
		want = delayMark
	case 0x30:
		if mark == timedMark {
			want = timedMark
		}
	}
	switch {
	case mark != want && mark != delayMark && mark != actionMark && mark != timedMark:
		c.damaged("an action is not correct")
		return ""
	case mark != want:
		c.refuse("an action with an unknown setting")
		return ""
	}

	switch number {
	case 0x05, 0x0a:
		target := c.record(value, 8)
		if number == 0x05 {
			return "<BUTTONALIAS>\n" + c.ref("ModuleRef", devices, target.u32(0)) + c.ref("ButtonRef", items, target.u32(4)) + "</BUTTONALIAS>\n"
		}
		return "<JUMPALIAS>\n" + c.ref("ModuleRef", devices, target.u32(0)) + c.ref("PageRef", pages, target.u32(4)) + "</JUMPALIAS>\n"
	case 0x06:
		target := c.record(value, 6)
		return "<KEYALIAS>\n" + c.ref("ModuleRef", devices, target.u32(0)) + fmt.Sprintf("<KeyId>%d</KeyId>\n</KEYALIAS>\n", target.u16(4))
	case 0x07:
		return fmt.Sprintf("<Delay>%d</Delay>\n", value)
	case 0x09:
		c.refuse("a beep")
	case 0x30:
		code := c.record(value, 8)
		milliseconds := 0
		if mark == timedMark { // The meaning of the two bytes before it is not known.
			milliseconds = c.record(at, 10).u16(8)
		}
		return "<IRCODE>\n<BASICIRCODE>\n" + c.duration(uint32(code.u16(4)), mark, milliseconds) + //nolint:gosec // It has 16 bits.
			"<Code>" + pcf.CodeText(c.bytes(value+8, code.u16(6))) + "</Code>\n" +
			c.optional("Name", texts, code.u32(0)) + "</BASICIRCODE>\n</IRCODE>\n"
	case 0x31:
		return "<IRCODE>\n<DBCODE>\n" + c.duration(value, mark, 0) + "</DBCODE>\n</IRCODE>\n"
	case 0x32:
		c.refuse("an infrared code with its own code database")
	case 0x33:
		code := c.record(value, 8)
		return fmt.Sprintf("<IRCODE>\n<SPECIFICDBCODE>\n<UDP_FunctionID>%x</UDP_FunctionID>\n", code.u16(0)) +
			c.ref("ModuleExtData", settings, code.u32(4)) + c.duration(uint32(code.u16(2)), mark, 0) + "</SPECIFICDBCODE>\n</IRCODE>\n" //nolint:gosec // It has 16 bits.
	default:
		c.refuse("an action of an unknown kind")
	}
	return ""
}

// duration returns how long the remote sends a code.
func (c *converter) duration(repeat uint32, mark byte, milliseconds int) string {
	switch {
	case mark == actionMark && repeat == 0:
		return "<Duration>\n<WhilePressed/></Duration>\n"
	case mark == timedMark && repeat == 0x8000 && milliseconds > 0:
		return fmt.Sprintf("<Duration>\n<Duration>%d</Duration></Duration>\n", milliseconds)
	}
	c.refuse("an infrared code that the remote repeats in an unknown way")
	return ""
}
