package pcf

import (
	"archive/zip"
	"bytes"
	"fmt"

	"github.com/wimpysworld/Prontosaurus/internal/archive"
)

const emptyXML = `<?xml version="1.0" encoding="UTF-8"?>
<ConfigurationFile Mode="ADVANCED" Version = "3">
<UserComments></UserComments>
<Bitmaps>
</Bitmaps>
<ModuleExtDatas>
</ModuleExtDatas>
<Actions>
</Actions>
<ActionLists>
</ActionLists>
<Strings xml:space="preserve">
</Strings>
<Items>
</Items>
<Keys>
</Keys>
<Pages>
</Pages>
<Modules>
</Modules>
<Roots>
<ROOT>
<OEMID>PHILIPS</OEMID>
<ProductID></ProductID>
<UserCF>
<SETTINGS>
<CFReadOnly>false</CFReadOnly>
<CFModified>false</CFModified>
</SETTINGS>
<SystemModule id="0"/>
<Home id="0"/>
<Device id="0"/>
</UserCF>
</ROOT>
</Roots>
</ConfigurationFile>
`

// systemKeys holds the system function (GID) of each key of the system device
// that has one in real files. The Philips editor shows Page Up, Page Down, Device
// Left, Device Right, Navigate Screen and Home for these six keys.
var systemKeys = []struct{ key, function int }{{12, 403}, {13, 404}, {14, 416}, {15, 415}, {22, 417}, {25, 401}}

// New returns a configuration with a system device, a home device with a page,
// and one device with a page. The type is that of the archive comment, such as
// "007". A ProntoNEO file and an iPronto file have no system device.
func New(typ string) ([]byte, error) {
	switch {
	case typ == "004":
		return newIPronto()
	case typ == "9001":
		return newRC9001()
	case (Variant{Type: typ, Version: "001.000"}).Family() == NEO:
		return newNEO(typ)
	}
	data, err := Build(typ, emptyXML, nil)
	if err != nil {
		return nil, err
	}
	f, err := Decode(data)
	if err != nil {
		return nil, err
	}

	// In real files, the devices have the ids 1, 2 and 3 in this order.
	system, _ := f.AddDevice([]byte("System"))
	home, _ := f.AddDevice([]byte("Home"))
	device, _ := f.AddDevice([]byte("New device"))
	f.DeletePage(system, system.FirstPage.Target)
	home.FirstPage.Target.Name.Target = newText([]byte("Home"))
	// The system and home devices are in no chain.
	system.Next, home.Next = Ref[Device]{}, Ref[Device]{}
	f.SystemDevice.Target, f.Home.Target, f.FirstDevice.Target = system, home, device
	text, _, err := f.encodeXML()
	if err != nil {
		return nil, err
	}
	for _, k := range systemKeys {
		// The keys of the system device come first.
		id := fmt.Sprintf("<KeyID>%d</KeyID>", k.key)
		old, with := "<HARDKEY>\n</HARDKEY>"+id, fmt.Sprintf("<HARDKEY><GID>%d</GID></HARDKEY>", k.function)+id
		text = bytes.Replace(text, []byte(old), []byte(with), 1)
	}
	return f.archive(text)
}

// Build returns the archive of a Pronto NG file from the text of its XML file and
// its images. The type is that of the archive comment, such as "007".
func Build(typ, text string, images []*Member) ([]byte, error) {
	data, err := newArchive("/ConfigEdit.xml", text, "Type:"+typ+"\nVersion:003.001\n")
	if err != nil {
		return nil, err
	}
	return archive.Replace(data, nil, nil, images)
}

// decodeNew reads the text of a new file.
func decodeNew(name, text, comment string) (*File, error) {
	data, err := newArchive(name, text, comment)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

// newArchive returns an archive with only the XML file.
func newArchive(name, text, comment string) ([]byte, error) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	h := zip.FileHeader{
		Name: name, CreatorVersion: 20, ReaderVersion: 20,
		ModifiedDate: 21<<9 | 1<<5 | 1, //nolint:staticcheck // 2001-01-01. CreateRaw ignores Modified.
	}
	if err := archive.WriteMember(w, h, []byte(text)); err != nil {
		return nil, err
	}
	if err := w.SetComment(comment); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
