package pcf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

// Version 4.1 of the Pronto Professional has the tables of a Pronto NG file. It has
// no settings of devices, no timers, and some more kinds of action.

// pro41Types are the TSU9400, the TSU9600 and the Marantz RC9001.
var pro41Types = []string{"9400", "9600", "9001"}

const (
	pro41Delay    = "DELAY"
	pro41Database = "MYDBCODE"
)

// pro41Texts are the references of a database code to the Strings table.
var pro41Texts = [5]string{"Name", "Brand", "Device", "Model", "Function"}

func (f *File) pro41() bool { return f.Variant.Family() == Pro41 }

// parseXML returns no text of a version 4.1 file in an error. The errors of
// encoding/xml quote the text after a bad "&", which can be a Wi-Fi key.
func parseXML(data []byte, v Variant) (*Element, error) {
	root, err := archive.ParseXML(data)
	if err == nil || v.Family() != Pro41 {
		return root, err
	}
	var syntax *xml.SyntaxError
	var format *FormatError
	switch {
	case errors.As(err, &syntax):
		return nil, fmt.Errorf("ConfigEdit.xml is not correct XML at line %d", syntax.Line)
	case errors.As(err, &format):
		return nil, &FormatError{Offset: format.Offset, Element: "document", Reason: format.Reason}
	}
	return nil, errors.New("ConfigEdit.xml cannot be read as XML")
}

// HasPassword reports whether the file holds a Wi-Fi key in clear text.
func (f *File) HasPassword() bool {
	e := f.Root
	for _, name := range []string{"Roots", "ROOT", "ControlPanelSettings", "WiFi-Settings", "HexKey"} {
		if e = e.Child(name); e == nil {
			return false
		}
	}
	return strings.TrimSpace(f.text(e.Content)) != ""
}

// pro41Extenders reads the names of the extenders. No other record uses the id of
// an extender.
func (d *decoder) pro41Extenders(f *File) {
	table := f.Root.Child("Extenders")
	if table == nil || !f.pro41() {
		return
	}
	for _, e := range table.Children {
		d.id(e)
		for _, kind := range e.Children {
			f.extenders = append(f.extenders, ref(d, kind, "Name", d.strings))
		}
	}
}

// pro41Action reads the kinds that a Pronto NG file does not have. It returns
// false for any other one.
func (d *decoder) pro41Action(a *Action) bool {
	parent := a.Element
	if ir := parent.Child("IRCODE"); ir != nil {
		parent = ir
	}
	for _, e := range parent.Children {
		switch e.Name {
		case pro41Delay:
			a.Kind = ActionDelay
			a.Delay = value(d, parent, pro41Delay, strconv.Atoi)
			return true
		case ActionIRCode:
			a.Kept = e.Name
		case pro41Database, "UEICODE", "SOUNDACTION", "SPECIALACTION":
			a.Kept = e.Name
			if a.Kept == "SPECIALACTION" {
				a.FunctionID = value(d, parent, a.Kept, parseText)
			}
			if a.Kept == pro41Database {
				for n, name := range pro41Texts {
					a.Texts[n] = ref(d, e, name, d.strings)
				}
			}
			return true
		}
	}
	return false
}

// pro41ReadOnly is ReadOnly for the dialect.
func (f *File) pro41ReadOnly() string {
	for _, table := range []string{"Bitmaps", "Actions", "ActionLists", "Strings", "Items", "Keys", "Pages", "Modules"} {
		if f.Root.Child(table) == nil {
			return "it has no " + table + " table"
		}
	}
	// This also finds data that is outside the members.
	if data, err := archive.Replace(f.Archive, nil, nil, nil); err != nil || !bytes.Equal(data, f.Archive) {
		return "its archive has a form that Prontosaurus cannot write without a loss"
	}
	return ""
}

// pro41Refuse stops the writer for a part whose form in version 4.1 is not known.
func (w *writer) pro41Refuse(part string) {
	if w.file.pro41() {
		w.refuse("a file of version 4.1 cannot hold %s", part)
	}
}

// pro41NewAction refuses the kinds that no file shows, and the infrared codes,
// because CodeBytes cannot read their form. A copy keeps the old text.
func (w *writer) pro41NewAction(a *Action) {
	switch {
	case a.from != nil && !a.edited:
	case a.Kind == ActionIRCode:
		w.pro41Refuse("a new infrared code")
	case a.Kind == ActionKeyAlias:
		w.pro41Refuse("an action that presses a key")
	}
}

// texts gives a copied database code the ids of its own strings.
func (w *writer) texts(a *Action, e *Element) {
	if a.Kept != pro41Database {
		return
	}
	if code := e.Child("IRCODE"); code != nil {
		e = code
	}
	for n, r := range a.Texts {
		setRef(w, e.Child(pro41Database), pro41Texts[n], r, "Strings")
	}
}

func (w *writer) noPunchThrough(k *Key, e *Element) {
	const name = "NoPunchThrough"
	switch old := e.Child(name); {
	case old == nil && k.NoPunchThrough:
		w.add(e, name, "<"+name+"/>")
	case old != nil && !k.NoPunchThrough:
		w.Cut(old, e.Content.Offset)
	}
}

// pro41Parts returns the text that an added part starts from. A new device has the
// keys of the system device, because they depend on the remote.
func (f *File) pro41Parts(items string) string {
	var b strings.Builder
	b.WriteString("<Parts>" + items + `<PAGE id="0">
<Name id="0"/>
<ExecuteOnce/>
<Hidden>false</Hidden>
</PAGE><MODULE id="0">
<Type>
<Normal/>
</Type>
<Brand></Brand>
<Device></Device>
<Model></Model>
<Hidden>false</Hidden>
<Name id="0"/>
</MODULE>`)
	if system := f.SystemDevice.Target; system != nil {
		for _, r := range system.Keys {
			if r.Target == nil || r.Target.Kind == "" {
				continue
			}
			// A firm key of a real file without actions has no label.
			fmt.Fprintf(&b, "<KEY id=\"0\">\n<%s>\n</%[1]s>\n<KeyID>%[2]d</KeyID>\n</KEY>", r.Target.Kind, r.Target.KeyID.Value)
		}
	}
	b.WriteString("</Parts>")
	return strings.ReplaceAll(b.String(), "\n", f.lines)
}

// rc9001Settings has the most common value of each setting in the files of version
// 4.1, without a name, a network or a key, and the user area of an RC9001 file.
const rc9001Settings = `<ControlPanelSettings>
<ProjectName></ProjectName><TimeFormat>AM/PM</TimeFormat>
<TimeZone>13</TimeZone>
<DayLightSavingTime>On</DayLightSavingTime>
<WiFi-Settings>
<TimeOut>120</TimeOut>
<SSID></SSID>
<Channel>1</Channel>
<Mode>AdHoc</Mode>
<Encryption>Off</Encryption>
<HexKey></HexKey>
<IPConfiguration>
<DHCP/>
</IPConfiguration>
</WiFi-Settings>
<Language>English</Language>
<PickUpSensor>true</PickUpSensor>
<AnimationMode>None</AnimationMode>
<GeneralVolume>level1</GeneralVolume>
<ButtonVolume>level1</ButtonVolume>
<LCDTimeOut>20</LCDTimeOut>
<LCDBacklightBrightness>level3</LCDBacklightBrightness>
<KeyBacklightTimeOut>15</KeyBacklightTimeOut>
<FirmKeysBehaviour>TurnDisplayOnOnly</FirmKeysBehaviour>
<CursorKeysBehaviour>SendIROnly</CursorKeysBehaviour>
<UserAreaTop>0 59</UserAreaTop>
<UserAreaBottom>639 459</UserAreaBottom>
</ControlPanelSettings>`

// newRC9001 returns a configuration with a system device, a home device and one
// more device.
func newRC9001() ([]byte, error) {
	var actions, lists, texts, keys, module strings.Builder
	texts.WriteString("<STRING id=\"1\">\n<Value>System</Value>\n</STRING>\n")
	jumps := map[int]string{2: "Page Up", 3: "Page Down", 25: "Home"}
	for n, number := range []int{1, 2, 3, 4, 5, 6, 7, 30, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 25, 31, 32, 33, 34, 35} {
		id, kind, label, action := n+1, KeyHard, "", ""
		if number >= 4 && number <= 7 || number == 30 {
			kind, label = KeyFirm, fmt.Sprintf("<Label id=\"%d\"/>\n", id+1)
			fmt.Fprintf(&texts, "<STRING id=\"%d\">\n<Value></Value>\n</STRING>\n", id+1)
		}
		if jump := jumps[number]; jump != "" {
			fmt.Fprintf(&actions, "<ACTION id=\"%d\" >\n<SPECIALACTION>%s</SPECIALACTION>\n</ACTION>\n", id, jump)
			action = fmt.Sprintf("<Action id=\"%d\" />\n", id)
		}
		fmt.Fprintf(&lists, "<ACTIONLIST id=\"%d\">\n%s</ACTIONLIST>\n", id, action)
		fmt.Fprintf(&keys, "<KEY id=\"%d\">\n<%s>\n%s<KeyActionList id=\"%[1]d\"/>\n</%[2]s>\n<KeyID>%[4]d</KeyID>\n</KEY>\n", id, kind, label, number)
		fmt.Fprintf(&module, "<Key id=\"%d\"/>\n", id)
	}
	text := `<?xml version="1.0" encoding="UTF-8"?>
<ConfigurationFile Version = "4.1">
<Bitmaps>
</Bitmaps>
<Actions>
` + actions.String() + `</Actions>
<ActionLists>
` + lists.String() + `</ActionLists>
<Strings xml:space="preserve">
` + texts.String() + `</Strings>
<Items>
</Items>
<Keys>
` + keys.String() + `</Keys>
<Pages>
<PAGE id="1">
<Name id="1"/>
<ExecuteOnce/>
<Hidden>false</Hidden>
</PAGE>
</Pages>
<Modules>
<MODULE id="1">
<Type>
<Normal/>
</Type>
<Brand></Brand>
<Device></Device>
<Model></Model>
<Hidden>false</Hidden>
<Name id="1"/>
<FirstPage id="1"/>
` + module.String() + `</MODULE>
</Modules>
<Extenders>
</Extenders>
<Roots>
<ROOT>
<OEMID>MARANTZ</OEMID>
<ProductID></ProductID>
` + rc9001Settings + `
<UserCF>
<SystemModule id="1"/>
<Home id="0"/>
<Device id="0"/>
<UserComments></UserComments>
</UserCF>
</ROOT>
</Roots>
</ConfigurationFile>
`
	f, err := decodeNew("/ConfigEdit.xml", text, "Type:9001\nVersion:004.001\n")
	if err != nil {
		return nil, err
	}
	home, _ := f.AddDevice([]byte("Home"))
	device, _ := f.AddDevice([]byte("New device"))
	home.FirstPage.Target.Name.Target = newText([]byte("Home"))
	home.Next = Ref[Device]{} // It is in no chain.
	f.Home.Target, f.FirstDevice.Target = home, device
	return f.Encode()
}
