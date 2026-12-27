package desktop

import (
	"fmt"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

var (
	greyNames  = [4]string{"black", "dark grey", "light grey", "white"}
	stateNames = [4]string{
		ccf.InactiveUnselected: "Without actions",
		ccf.InactiveSelected:   "Without actions, pressed",
		ccf.ActiveUnselected:   "With actions",
		ccf.ActiveSelected:     "With actions, pressed",
	}
)

// label returns a name for a list, on one line.
func label(name string) string {
	if name == "" {
		return "(no name)"
	}
	return strings.ReplaceAll(name, "\n", " ")
}

func quoted(s *ccf.String) string {
	if s == nil {
		return "none"
	}
	return fmt.Sprintf("%q", s.Text())
}

// describe returns the properties of the selected control, or of the selected
// device in a Pronto NG file. The form shows the name, the position, the stored
// size and the actions of a button.
func (d *document) describe() string {
	if d.ng != nil {
		return d.describePage()
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	c := d.controls[d.control]
	common := func(font uint8) {
		line("On the panel: %d, %d", c.Bounds.Min.X, c.Bounds.Min.Y)
		line("Size on the panel: %d x %d", c.Bounds.Dx(), c.Bounds.Dy())
		if points := panel.Points(font); points > 0 {
			line("Font: %d pt", points)
		} else {
			line("Font: none, so the name is hidden")
		}
	}
	if f := c.Child.Frame; f != nil {
		line("Kind: frame")
		line("Name: %s", quoted(f.Name))
		line("Position: %d, %d", c.Child.X, c.Child.Y)
		common(f.Font)
		line("Colours: %s", colours(f.Colors))
		line("Image: %s", d.image(f.Icon))
		line("Controls inside: %d", len(f.Children))
		return b.String()
	}
	button := c.Child.Button
	line("Kind: button")
	common(button.Font)
	line("ID tag: %s", quoted(button.IDTag))
	for i, s := range button.States {
		line("\n%s", stateNames[i])
		line("Colours: %s", colours(s.Colors))
		line("Image: %s", d.image(s.Icon))
	}
	return b.String()
}

func colours(c ccf.Color) string {
	if c.Indexed {
		return fmt.Sprintf("number %d for the text, on number %d", c.Foreground(), c.Background())
	}
	return greyNames[c.Foreground()] + " text on " + greyNames[c.Background()]
}

func (d *document) image(icon *ccf.Icon) string {
	if icon == nil {
		return "none"
	}
	text := fmt.Sprintf("%d x %d", icon.Width, icon.Height)
	switch others := d.uses.icons[icon] - 1; {
	case others == 1:
		text += ", shared with 1 other control"
	case others > 1:
		text += fmt.Sprintf(", shared with %d other controls", others)
	}
	if _, err := panel.Pixels(icon, d.file.HasColor()); err != nil {
		text += fmt.Sprintf(", not readable (%v)", err)
	}
	return text
}

// stepTexts returns the actions of a list from document.actions in words.
func (d *document) stepTexts(list any) []string {
	var texts []string
	switch list := list.(type) {
	case **ccf.ActionList:
		for _, a := range stepsIn(*list) {
			texts = append(texts, d.action(&a))
		}
	case *pageList:
		for _, r := range pageSteps(list) {
			texts = append(texts, d.pageActionText(r.Target))
		}
	}
	return texts
}

// action returns one action in words. Validate reports a missing target.
func (d *document) action(a *ccf.Action) string {
	device := "a missing device"
	if a.Device != nil {
		device = quoted(a.Device.Name)
	}
	switch a.Type {
	case ccf.ActionIRCode:
		if a.IRCode == nil {
			return "Send a missing IR code"
		}
		if textOf(a.IRCode.Name) == "" {
			return "Send an IR code without a name"
		}
		return "Send the IR code " + quoted(a.IRCode.Name)
	case ccf.ActionButtonAlias:
		if a.Button == nil {
			return "Press a missing button of " + device
		}
		if textOf(a.Button.Name) == "" {
			if p, ok := d.placeOf(a.Button, a.Device); ok {
				return fmt.Sprintf("Press the button at %d, %d on the panel %q of %s", p.at.X, p.at.Y, nameOf(p.panel), device)
			}
		}
		return fmt.Sprintf("Press the button %s of %s", quoted(a.Button.Name), device)
	case ccf.ActionJump, ccf.ActionMarantzJump:
		if a.IsSpecialJump() {
			return map[uint32]string{
				ccf.JumpForward: "Go forward", ccf.JumpBack: "Go back",
				ccf.JumpScrollDown: "Scroll down", ccf.JumpScrollUp: "Scroll up", ccf.JumpMouseMode: "Start mouse mode",
			}[a.P2]
		}
		if a.Panel == nil {
			return "Go to a missing panel of " + device
		}
		return fmt.Sprintf("Go to the panel %s of %s", quoted(a.Panel.Name), device)
	case ccf.ActionDelay:
		return fmt.Sprintf("Wait %d ms", a.P2)
	case ccf.ActionKeyAlias:
		keys := d.file.KeyNames()
		if int64(a.P2) >= int64(len(keys)) {
			return "Press a missing key of " + device
		}
		return fmt.Sprintf("Press the %s key of %s", keys[a.P2], device)
	case ccf.ActionDeviceAlias:
		return "Run the actions of " + device
	case ccf.ActionTimer:
		if a.Timer == nil {
			return "Use a missing timer"
		}
		start, end := a.Timer.StartTime, a.Timer.EndTime
		return fmt.Sprintf("Use the timer from %02d:%02d to %02d:%02d", start/60, start%60, end/60, end%60)
	case ccf.ActionBeep:
		return fmt.Sprintf("Beep at %d Hz for %d ms with a duty cycle of %d%%", a.P2>>8&0xffff, a.P2>>24*10, a.P2&0xff)
	}
	return fmt.Sprintf("Unknown action type %d", a.Type)
}

// problemsOf returns what Validate found in one control.
func (d *document) problemsOf(object any) (list string, worst ccf.Severity) {
	var lines []string
	for _, p := range d.diagnostics {
		if p.Object == object {
			lines = append(lines, p.Message)
			worst = max(worst, p.Severity)
		}
	}
	return strings.Join(lines, "\n"), worst
}

// problems returns a heading and a list of what Validate found.
func (d *document) problems() (heading, list string) {
	if len(d.diagnostics) == 0 {
		return "No problems found", ""
	}
	const shown = 100
	var b strings.Builder
	faults := 0
	for i, p := range d.diagnostics {
		kind := "Warning"
		if p.Severity == ccf.Fault {
			kind = "Fault"
			faults++
		}
		if i < shown {
			fmt.Fprintf(&b, "%s: %s\n\n", kind, p)
		}
	}
	if more := len(d.diagnostics) - shown; more > 0 {
		fmt.Fprintf(&b, "And %d more.", more)
	}
	return count(faults, "fault") + ", " + count(len(d.diagnostics)-faults, "warning"), b.String()
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
