package pcf

import (
	"archive/zip"
	"bytes"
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

// New returns a configuration with a system device, a home device with a page,
// and one device with a page. The type is that of the archive comment, such as
// "007".
func New(typ string) ([]byte, error) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	h := zip.FileHeader{
		Name: "/ConfigEdit.xml", CreatorVersion: 20, ReaderVersion: 20,
		ModifiedDate: 21<<9 | 1<<5 | 1, //nolint:staticcheck // 2001-01-01. CreateRaw ignores Modified.
	}
	if err := writeXML(w, h, []byte(emptyXML)); err != nil {
		return nil, err
	}
	if err := w.SetComment("Type:" + typ + "\nVersion:003.001\n"); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	f, err := Decode(out.Bytes())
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
	return f.Encode()
}
