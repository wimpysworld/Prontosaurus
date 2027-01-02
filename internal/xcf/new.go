package xcf

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
	"github.com/wimpysworld/Prontosaurus/internal/ccf"
)

// newKeys has the KeyID of each hard key and firm key of the remotes.
var newKeys = []int{2, 3, 4, 5, 6, 7, 30, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 25, 31, 32, 33, 34, 35, 998, 999}

// newSettings has the most common value of each setting in real files, with the
// Wi-Fi off and without a name, a key or an address. The two values are the scroll
// area.
const newSettings = `<System>
  <ControlPanelSettings>
    <TimeFormat>AM/PM</TimeFormat>
    <TimeZone>29</TimeZone>
    <DayLightSavingTime>On</DayLightSavingTime>
    <WiFiSettings>
      <Enabled>false</Enabled>
      <TimeOut>3</TimeOut>
      <SSID />
      <Channel>1</Channel>
      <Mode>Managed</Mode>
      <Roaming>
        <Strategy>Default</Strategy>
      </Roaming>
      <RescanInterval>0</RescanInterval>
      <Encryption>Off</Encryption>
      <PassPhrase />
      <IPConfiguration>
        <DHCP />
      </IPConfiguration>
    </WiFiSettings>
    <EthernetSettings>
      <Enabled>false</Enabled>
      <IPConfiguration>
        <DHCP />
      </IPConfiguration>
    </EthernetSettings>
    <Language>English</Language>
    <PickUpSensor>On</PickUpSensor>
    <AnimationMode>None</AnimationMode>
    <GeneralVolume>Level1</GeneralVolume>
    <ButtonVolume>Level1</ButtonVolume>
    <LCDTimeOut>20</LCDTimeOut>
    <LCDBacklightBrightness>Level3</LCDBacklightBrightness>
    <KeyBacklightTimeOut>15</KeyBacklightTimeOut>
    <FirmkeysBehaviour>TurnDisplayOnOnly</FirmkeysBehaviour>
    <CursorkeysBehaviour>SendIROnly</CursorkeysBehaviour>
    <ScrollAreaTop>%s</ScrollAreaTop>
    <ScrollAreaBottom>%s</ScrollAreaBottom>
    <ProjectName />
  </ControlPanelSettings>
  <FontName>ProntoMaestro</FontName>
</System>`

// New returns a configuration of version 6.1 with a system activity and a home
// activity. The type is "9300", "9400", "9600", "9800" or "TSW9500".
func New(typ string) ([]byte, error) {
	top, bottom := "0 60", "639 459"
	switch typ {
	case "9300", "9400":
		top, bottom = "0 23", "239 308"
	case "TSW9500":
		top, bottom = "0 21", "319 239"
	case "9600", "9800":
	default:
		return nil, fmt.Errorf("%w: a new file for the type %s", ccf.ErrUnsupported, typ)
	}
	data, err := newArchive("Type:" + typ + "\nVersion:006.001\nMyDb:1\nComments:")
	if err != nil {
		return nil, err
	}
	f, err := Decode(data)
	if err != nil {
		return nil, err
	}

	var own, shared []string
	for _, number := range newKeys {
		if typ == "9600" && (number == 34 || number == 35) { // It has no Info and Back.
			continue
		}
		own, shared = append(own, keyText(number, true)), append(shared, keyText(number, false))
	}
	system := f.newActivity(fmt.Sprintf(newSettings, top, bottom), "System", "System", own)
	home := f.newActivity("<Home />", "Home", "Home", shared)
	system.Pages[0].Name.Value, home.Pages[0].Name.Value = "System", "Home"
	for n, k := range slices.Concat(system.Keys, home.Keys) {
		k.ID = fmt.Sprint(n + 1)
	}
	jumps := map[int]string{2: JumpUp, 3: JumpDown, 25: JumpHome}
	for _, k := range system.Keys {
		k.ListID = f.newID("ActionList")
		if jump := jumps[k.KeyID.Value]; jump != "" {
			a, err := f.NewAction(k, nil, Action{Kind: ActionJump, Jump: jump})
			if err != nil {
				return nil, err
			}
			k.Actions = []*Action{a}
		}
	}
	f.Activities = []*Activity{system, home}
	return f.Encode()
}

// newArchive returns an archive without an activity.
func newArchive(comment string) ([]byte, error) {
	const text = `<?xml version="1.0" encoding="utf-8"?>` + "\r\n" + `<ConfigurationFile Version="6.1">` +
		"\r\n  <Images />\r\n  <Extenders />\r\n  <Activities />\r\n</ConfigurationFile>"
	picture, err := preview()
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, m := range []Member{{Name: "ConfigEdit.xml", Data: []byte(text)}, {Name: "preview.png", Data: picture}} {
		h := zip.FileHeader{
			Name: m.Name, CreatorVersion: 20, ReaderVersion: 20,
			ModifiedDate: 21<<9 | 1<<5 | 1, //nolint:staticcheck // 2001-01-01. CreateRaw ignores Modified.
		}
		if err := archive.WriteMember(w, h, m.Data); err != nil {
			return nil, err
		}
	}
	if err := w.SetComment(comment); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// preview draws a remote with an empty screen. Every real file has a picture of
// this size.
func preview() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 390, 390))
	for _, part := range []struct {
		at   image.Rectangle
		grey uint8
	}{{img.Rect, 0xff}, {image.Rect(45, 75, 345, 315), 0x30}, {image.Rect(75, 105, 315, 285), 0xa0}} {
		draw.Draw(img, part.at, image.NewUniform(color.Gray{Y: part.grey}), image.Point{}, draw.Src)
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}
