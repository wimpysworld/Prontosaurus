package ng

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/session"
)

// script is a stream in memory. It gives each command its parts, one for each
// read, and is then quiet.
type script struct {
	replies map[string][]string
	pause   time.Duration // Before the second part of a reply.
	sent    []string
	parts   []string
	begun   bool
	frame   func(p []byte) []string // The replies to the frames of a read.
}

func (s *script) write(p []byte) error {
	s.sent = append(s.sent, string(p))
	s.parts, s.begun = s.replies[string(p)], false
	if p[0] == 0x68 {
		s.parts = s.frame(p)
	}
	return nil
}

func (s *script) read(limit time.Duration) ([]byte, error) {
	if s.begun && s.pause > 0 && len(s.parts) > 0 {
		wait := min(limit, s.pause)
		time.Sleep(wait)
		s.pause -= wait
		return nil, nil
	}
	if len(s.parts) == 0 {
		time.Sleep(limit)
		return nil, nil
	}
	part := s.parts[0]
	s.parts, s.begun = s.parts[1:], true
	return []byte(part), nil
}

func (s *script) loaderMode() error { return nil }

func (s *script) close() error { return nil }

// A command or a frame outside the list can erase a remote or restart it. ULCF
// starts a read of a grey remote, but it restarts a colour one.
func TestSendRefusesOtherCommands(t *testing.T) {
	for family, want := range map[Family][]string{
		Grey: {
			"DUMMY\n\r\n", "GPID\r\n", "GBLV\r\n", "GAPV\r\n", "GCFI\r\n", "ULCF\r\n", "LEAR B\r\n",
			"\x00", "\x0b", "\x0c\x00\x00\xc0\x00\x01\x00\x00\x00", "\x0c\x00\x00\xc0\x00\xf0\xff\x00\x00",
			"\x0d\x00\x00\x00\x00\x01\x00", "\x0d\x00\x00\x00\x00\x78\x00",
		},
		Colour: {
			"DUMMY\n\r\n", "GPID\r\n", "GBLV\r\n", "GBOV\r\n", "GAPV\r\n", "GVCF\r\n", "PARK UP\r\n",
			"\x00", "\x08\x00\x00\x00\x00\x01\x00", "\x08\x00\x00\x00\x00\xa0\x0f",
		},
	} {
		s := &script{frame: func([]byte) []string { return nil }}
		r := &Remote{stream: s, family: family, log: &session.Log{}}
		var got []string
		// try notes what the remote got. A refusal must write nothing.
		try := func(what string, err error) {
			if (err == nil) != (len(s.sent) == 1) {
				t.Errorf("%s: %q gives the error %v, and the remote got %q", family, what, err, s.sent)
			}
			if len(s.sent) > 0 {
				got = append(got, what)
			}
			s.sent = nil
		}
		for _, c := range []command{
			"DUMMY\n", "GPID", "GBLV", "GBOV", "GAPV", "GCFI", "GVCF", "ULCF", "PARK UP",
			"DLCF", "PARK DN", "PARK XX", "FVMS", "TNOR", "TNAN", "CBER", "CBPR", "RCAL", "BOOT", "STIM", "SDAT",
			"TRIR", "TRDB", "STTR", "LEAR", "LEAR A", "LEAR B", "ACK", "", "DUMMY", "gpid", "GPID\r\nBOOT",
		} {
			try(string(c)+"\r\n", r.send(c))
		}
		for number := range 256 {
			for _, data := range []string{
				"", "\x00", "\x00\x00\xc0\x00", "\x00\x00\x00\x00\x01\x00\x00\x00",
				"\x00\x00\xc0\x00\x00\x00\x00\x00", "\x00\x00\xc0\x00\x01\x00\x00\x00", // The sizes of 0C.
				"\x00\x00\xc0\x00\xf0\xff\x00\x00", "\x00\x00\xc0\x00\xf1\xff\x00\x00",
				"\x00\x00\x00\x00\x00\x00", "\x00\x00\x00\x00\x01\x00", // The counts of 0D and 08.
				"\x00\x00\x00\x00\x78\x00", "\x00\x00\x00\x00\x79\x00",
				"\x00\x00\x00\x00\xa0\x0f", "\x00\x00\x00\x00\xa1\x0f",
			} {
				if number == 8 && strings.ContainsAny(data, "\x78\x79") {
					continue // Ordinary lengths for 08.
				}
				try(string([]byte{byte(number)})+data, r.sendFrame(byte(number), []byte(data)))
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the %s remote got %q, not %q", family, got, want)
		}
	}
}

// Identify must join the parts of a reply, and must not give up when the numbers
// come some time after ACK, or when the remote does not tell its firmware.
func TestIdentifyJoinsParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &script{pause: 400 * time.Millisecond, replies: map[string][]string{
			"DUMMY\n\r\n": {"NAK\r\n"},
			"GBOV\r\n":    {"ACK 35243 \r\n"},
			"GPID\r\n":    {"ACK RU980 \r\n"},
			"GBLV\r\n":    {"ACK 7 \r\n"},
			"GVCF\r\n":    {"ACK", "4096 \r65", "536 \r1048576 \r"},
		}}
		id, err := (&Remote{stream: s, family: Colour, log: &session.Log{}}).Identify(t.Context())
		want := &Identity{Model: "RU980", Family: Colour, Battery: 7, Size: 65536, Largest: 1048576, Start: 4096}
		if err != nil || !reflect.DeepEqual(id, want) {
			t.Errorf("Identify gives %+v and the error %v, not %+v", id, err, want)
		}
	})
}

// A GCFI reply holds a text of the owner, which must not go into a log that people
// share. The forms of the replies come from the firmware of the RU960.
func TestLogHidesOwnText(t *testing.T) {
	for name, reply := range map[string][]string{
		"labels": {"ACK\n\rCF_Version v02.00\n\rCF_Product_ID 1\n\rCF_OEM_ID 35243\n\rCF_VersionString \"Sec", "ret\"\n\r" +
			"CF_Size 5\n\rCF_CreationDate 2001/02/03\n\rCF_CreationTime 04:05:06\n\rCF_MaximumSize 2162688\n\rCF_Location 1\n\rCurrent_CF_Size 65535\n\r"},
		"number":    {"ACK\n\rv02.00\n\r1\n\r35243\n\r555", "0199\n\r5\n\r2001/02/03\n\r04:05:06\n\r2162688\n\r1\n\r65535\n\r"},
		"no labels": {"ACK\n\rv02.00\n\r1\n\r35243\n\rSec", "ret 1\n\r5\n\r2001/02/03\n\r04:05:06\n\r2162688\n\r1\n\r65535\n\r"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				log := &session.Log{}
				s := &script{replies: map[string][]string{
					"DUMMY\n\r\n": {"NAK\n\r"},
					"GPID\r\n":    {"ACK\n\r", "RU960\n\r"},
					"GBLV\r\n":    {"ACK\n\r5 \n\r"},
					"GCFI\r\n":    reply,
				}}
				id, err := (&Remote{stream: s, family: Grey, log: log}).Identify(t.Context())
				if want := (&Identity{Model: "RU960", Family: Grey, Battery: 5, Size: 65536, Largest: 2162688, Made: "2001-02-03 04:05:06"}); err != nil || !reflect.DeepEqual(id, want) {
					t.Errorf("Identify gives %+v and the error %v, not %+v", id, err, want)
				}
				if text := log.String(); strings.Contains(text, "Sec") || strings.Contains(text, "ret") || strings.Contains(text, "0199") || !strings.Contains(text, "65535") || !strings.Contains(text, "04:05:06") {
					t.Errorf("the log is\n%s", text)
				}
			})
		})
	}
}

// A person must be able to stop while the remote says nothing.
func TestCancelStopsSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(300*time.Millisecond, cancel)
		begin := time.Now()
		_, err := (&Remote{stream: &script{}, family: Grey, log: &session.Log{}}).Identify(ctx)
		if took := time.Since(begin); !errors.Is(err, context.Canceled) || took > time.Second {
			t.Errorf("Identify stopped after %v with the error %v", took, err)
		}
	})
}

// A remote of the other family, or a device of another maker, must not pass.
func TestParseModelAndMaker(t *testing.T) {
	for reply, want := range map[string]string{
		"ACK TSU3500 V1\r\n": "TSU3500", "NAK TSU3500\r\n": "", "TSU7000\r\n": "", "TSU3000 TSU3500": "", "\x00\xff": "",
	} {
		if model, err := parseModel(reply, Grey); model != want || (err == nil) != (want != "") {
			t.Errorf("parseModel(%q) gives %q and the error %v", reply, model, err)
		}
	}
	for reply, want := range map[string]bool{"ACK 35243 \r\n": true, "ACK 135243 \r\n": false, "NAK 35243": false, "": false} {
		if err := checkMaker(reply); (err == nil) != want {
			t.Errorf("checkMaker(%q) gives the error %v", reply, err)
		}
	}
}

// A number that the reply can hold in a cut form must not show as a true size.
func TestParseNumbers(t *testing.T) {
	const names = "a \rb \rc \rd \re \rf \rg \rh \r"
	for _, test := range []struct {
		family Family
		reply  string
		size   int64 // -1 for a refusal.
	}{
		{Grey, names + "SIZE 5 \rj \rEND 1999\n\r", 2000},
		{Grey, names + "SIZE 5 \rj \r", -1}, // The size is lost, and item 8 is the largest size.
		{Grey, names + "SIZE 5 \rj \rEND 1999 \r", 2000},
		{Grey, names + "SIZE 5 \rj \rEND 1999\r", -1},   // A digit directly before the CR.
		{Grey, names + "SIZE 5 \rj \rEND 1999", -1},     // The last item has no end.
		{Grey, names + "SIZE 5 \rj \rEND x \r", -1},     // No number.
		{Colour, "ACK 1 \r20 \r300 \r", 20},             // One transfer.
		{Colour, "ACK\r\n1 \r\n20 \r\n300 \r\n", 20},    // ACK with its own end.
		{Colour, "ACK 1 \r20\r300 \r", -1},              // A digit directly before the CR.
		{Colour, "1 \r20 \r300 \r", -1},                 // No ACK.
		{Colour, "NAK\r\n", -1},                         // A refusal.
		{Colour, "ACK 1 \r300 \r20 \r", -1},             // Larger than the largest size.
		{Colour, "ACK 1 \r99999999999999 \r300 \r", -1}, // No size of a remote.
	} {
		id := &Identity{Family: test.family, Size: -1}
		if err := id.parseSize(test.reply); id.Size != test.size || (err == nil) != (test.size >= 0) {
			t.Errorf("parseSize(%q) gives %d and the error %v, not %d", test.reply, id.Size, err, test.size)
		}
	}
	for reply, want := range map[string]int{"ACK 7 \r\n": 7, "ACK7": 7, "ACK 87\r\n": 87, "7 \r\n": 0, "ACK 7 8 \r\n": 0} {
		if level, err := parseBattery(reply); level != want || (err == nil) != (want > 0) {
			t.Errorf("parseBattery(%q) gives %d and the error %v", reply, level, err)
		}
	}
}

// A count above 30 would take old or foreign bytes for data.
func TestUnpackReportRefusesLargeCount(t *testing.T) {
	report := append([]byte{0, 30}, strings.Repeat("x", 30)...)
	if data, err := unpackReport(report); err != nil || len(data) != 30 {
		t.Errorf("a full report gives %q and the error %v", data, err)
	}
	for _, count := range []byte{31, 255} {
		report[1] = count
		if _, err := unpackReport(report); err == nil {
			t.Errorf("a report with the count %d is accepted", count)
		}
	}
	if got := packReport([]byte("GPID\r\n")); string(got[:9]) != "\x00\x00\x06GPID\r\n" {
		t.Errorf("the report starts with % x", got[:9])
	}
}

// The descriptors of the two families. They follow the USB and HID
// standards and the sizes that check needs, and not a real remote.
const (
	greyReports = "06a0ff0901a101" + "0902150026ff0075089520" + "8102" + "0903" + "9102" + "0904" + "9505" + "b102" + "c0"
	device      = "12010001000000407104250200010102" + "0301"
	config      = "09022000010100a032"
	first       = "0904000002ff000000"
	bulkOut     = "07050202400000"
	bulkIn      = "07058102400000"
	interruptIn = "07058103080001"
)

// sysfs makes a folder with one remote of each family and some other devices. It
// returns the folders of the USB and of the hidraw devices.
func sysfs(t *testing.T, usbDescriptors, reports string) (usb, hid string) {
	t.Helper()
	root := t.TempDir()
	usb, hid = filepath.Join(root, "usb"), filepath.Join(root, "hidraw")
	put := func(name, text string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw := func(text string) string {
		data, err := hex.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for name, product := range map[string]string{"1-2": "0225", "1-3": "0815"} {
		put("usb/"+name+"/idVendor", "0471\n")
		put("usb/"+name+"/idProduct", product+"\n")
		put("usb/"+name+"/busnum", "1\n")
		put("usb/"+name+"/devnum", "7\n")
		put("usb/"+name+"/bConfigurationValue", "1\n")
		put("usb/"+name+"/descriptors", raw(usbDescriptors))
	}
	for name, id := range map[string]string{"hidraw0": "0003:046D:C52B.0001", "hidraw3": "0003:0471:160F.0002", "hidraw4": "0005:0471:1600.0003"} {
		put("devices/"+id+"/report_descriptor", raw(reports))
		if err := os.MkdirAll(filepath.Join(hid, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "devices", id), filepath.Join(hid, name, "device")); err != nil {
			t.Fatal(err)
		}
	}
	return usb, hid
}

// Another device in the list would get the commands of a remote.
func TestDevicesListsOnlyRemotes(t *testing.T) {
	usb, hid := sysfs(t, device+config+first+bulkOut+bulkIn, greyReports)
	found, err := devices(usb, hid)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, d := range found {
		paths = append(paths, d.Path+" "+d.Family.String()+" "+d.ID)
	}
	want := []string{"/dev/bus/usb/001/007 colour 0471:0225", "/dev/hidraw3 grey 0471:160f"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("the list is %q, not %q", paths, want)
	}
	if found, err := devices(filepath.Join(usb, "no"), filepath.Join(hid, "no")); err != nil || len(found) > 0 {
		t.Errorf("a system without USB gives %v and the error %v", found, err)
	}
}

// A device with another connection must get no bytes.
func TestOtherDescriptorsAreRefused(t *testing.T) {
	const good = device + config + first + bulkOut + bulkIn
	for name, test := range map[string]struct {
		usb, reports string
		family       Family
		ok           bool
	}{
		"colour":             {good, greyReports, Colour, true},
		"endpoints reversed": {device + config + first + bulkIn + bulkOut, greyReports, Colour, false},
		"interrupt endpoint": {device + config + first + bulkOut + interruptIn, greyReports, Colour, false},
		"one endpoint":       {device + config + first + bulkOut, greyReports, Colour, false},
		"cut descriptor":     {good[:len(good)-2], greyReports, Colour, false},
		"other setting":      {device + config + "0904000102ff000000" + bulkOut + bulkIn, greyReports, Colour, false},
		"other settings":     {device + "09022000010200a032" + first + bulkOut + bulkIn, greyReports, Colour, false},
		"grey":               {good, greyReports, Grey, true},
		"report number":      {good, "8501" + greyReports, Grey, false},
		"8 byte reports":     {good, strings.Replace(greyReports, "9520", "9508", 1), Grey, false},
		"large feature":      {good, strings.Replace(greyReports, "9505", "9506", 1), Grey, false},
		"no feature":         {good, strings.Replace(greyReports, "b102", "", 1), Grey, false},
		"cut item":           {good, greyReports + "95", Grey, false},
	} {
		usb, hid := sysfs(t, test.usb, test.reports)
		found, err := devices(usb, hid)
		if err != nil || len(found) != 2 {
			t.Fatalf("%s: the list is %v, and the error is %v", name, found, err)
		}
		d := found[0]
		if test.family == Grey {
			d = found[1]
		}
		description, err := describe(d)
		if err == nil {
			err = description.check()
		}
		var other *DescriptorError
		if test.ok && err != nil || !test.ok && !errors.As(err, &other) {
			t.Errorf("%s: the error is %v", name, err)
		}
	}
}

// A wrong learned code would go into the file of a person without an error. The
// forms of the replies come from the firmware of the RU960.
func TestLearn(t *testing.T) {
	for name, c := range map[string]struct {
		begin   []string
		code    string
		want    []byte
		err     error
		refused bool // Another error.
	}{
		"late signal":   {begin: []string{"ACK\n\r", "SUCC", "ESS 4\n\r"}, code: "\x0f\x6c\x01\x02", want: []byte{0, 0x0f, 0x6c, 1, 2}},
		"fast signal":   {begin: []string{"ACK\n\rSUCCESS 4\n\r"}, code: "\x0f\x6c\x01\x02", want: []byte{0, 0x0f, 0x6c, 1, 2}},
		"short code":    {begin: []string{"ACK\n\r", "SUCCESS 9\n\r"}, code: "\x0f\x6c\x01\x02", refused: true},
		"no signal":     {begin: []string{"ACK\n\r", "FAILED 0\n\r"}, err: ErrNoSignal},
		"no end":        {begin: []string{"ACK\n\r"}, err: ErrLearns},
		"other command": {begin: []string{"NAK\n\r"}, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := &script{pause: 5 * time.Second, replies: map[string][]string{
					"DUMMY\n\r\n": {"NAK\n\r"},
					"GPID\r\n":    {"ACK\n\rRU960\n\r"},
					"LEAR B\r\n":  c.begin,
					"ACK\r\n":     {c.code},
				}}
				r := &Remote{stream: s, family: Grey, log: &session.Log{}}
				waits := 0
				got, err := r.Learn(t.Context(), func() { waits++ })
				if want := c.begin[0] == "ACK\n\r"; waits > 1 || (waits == 1) != want {
					t.Errorf("Learn told %d times that the remote waits, and it must tell it once: %t", waits, want)
				}
				if !bytes.Equal(got, c.want) || (err != nil) != (c.refused || c.err != nil) || c.err != nil && !errors.Is(err, c.err) {
					t.Errorf("Learn gives % x and the error %v", got, err)
				}
				if r.send(collect) == nil {
					t.Error("ACK can go out after the learn")
				}
			})
		})
	}
}
