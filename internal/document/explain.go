package document

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"

	"github.com/wimpysworld/Prontosaurus/internal/ccf"
	"github.com/wimpysworld/Prontosaurus/internal/ngdata"
	"github.com/wimpysworld/Prontosaurus/internal/pcf"
)

// ErrChanged tells that Save found another content than the known one.
var ErrChanged = ccf.ErrChanged

// ErrName tells that a Professional file would get a name with which it does not
// open again.
var ErrName = errors.New("the name of a Professional file must end in .xcf")

var (
	errDamaged  = errors.New("the file is damaged")
	errNotImage = errors.New("it is not a PNG or BMP image that Prontosaurus can read")
	errNoImage  = errors.New("there is no image to export")
	errStart    = errors.New("the new configuration cannot be read")
)

// tooLargeError has the limit in bytes that a file exceeds.
type tooLargeError int

func (e tooLargeError) Error() string { return fmt.Sprintf("it is larger than %d MiB", int(e)>>20) }

// Message is an error in the words of the window.
type Message struct {
	Text   string // Why, and what the person can do.
	Detail string // The technical detail, or empty.
}

// Explain returns the message for an error of Load, Save, Encode, New, an
// image or an edit. saving says that the file could not be written.
func Explain(err error, saving bool) Message {
	err = reason(err)
	m := Message{Detail: err.Error()}
	var invalid *ccf.ValidationError
	var large tooLargeError
	var disk syscall.Errno
	var backup *Backup
	var unsupported ngdata.Unsupported
	switch {
	case errors.Is(err, errStart):
		m.Text = "Show the detail, and report the problem."
	case errors.Is(err, ccf.ErrCopy): // It can contain any of the errors below.
		m.Text = saveText(err)
	case errors.As(err, &invalid):
		// The other faults are in the problem list, and there can be thousands.
		fault := invalid.Faults[0]
		m.Text, m.Detail = fault.Text+" "+fault.Fix, detailOf(fault)
		if fault.Object != nil {
			m.Text = fault.Place + ": " + m.Text
		}
	case errors.Is(err, pcf.ErrEncode) && saving:
		m.Text = "Prontosaurus cannot write the last change. Undo it, then save again."
	case saving:
		m.Text = saveText(err)
	case errors.As(err, &backup): // The person can open one, but not merge it.
		m.Text = "This is a raw backup of a Pronto NG remote. Open the backup first, save it as a .pcf file, then use that file."
	case errors.As(err, &unsupported):
		m = Message{Text: Capital(unsupported.Error()) + ". The backup file is still good for safe keeping."}
	case errors.Is(err, errBackup):
		m.Text = "This backup is damaged, or Prontosaurus does not know its form. Keep the file, and make a new backup if you can."
	case errors.Is(err, fs.ErrNotExist):
		m.Text = "The file is no longer at this place. Look for it in another folder."
	case errors.Is(err, fs.ErrPermission):
		m.Text = "You do not have permission to read this file. Change its permissions, or ask its owner for a copy."
	case errors.Is(err, errNotImage): // Its cause can be a folder.
		m.Text = "It is not a PNG or BMP image that Prontosaurus can read. Choose another image."
	case errors.Is(err, syscall.EISDIR):
		m.Text = "This is a folder. Open a .ccf, .pcf, .ncf, .icf, .xcf, .mcf or .bin file."
	case errors.Is(err, ccf.ErrNotRegular):
		m.Text = "This is not an ordinary file. Open a .ccf, .pcf, .ncf, .icf, .xcf, .mcf or .bin file."
	case errors.As(err, &large):
		m.Text = Capital(large.Error()) + ", so it is not a Pronto configuration."
	case errors.Is(err, ccf.ErrOtherFile):
		m.Text = "This is not a Pronto configuration. Open a .ccf, .pcf, .ncf, .icf, .xcf, .mcf or .bin file."
	case errors.Is(err, ccf.ErrUnsupported):
		m.Text = "It is for a remote or a version that Prontosaurus does not support yet."
	case errors.Is(err, errDamaged):
		m.Text = "The file is damaged. Try a backup copy of the file."
	case errors.As(err, &disk):
		m.Text = "The disk reported a problem. Try again, or copy the file to another disk."
	default: // An edit that the document refuses says why in plain words.
		why := strings.TrimPrefix(err.Error(), pcf.ErrEncode.Error()+": ")
		return Message{Text: Capital(strings.TrimSuffix(why, ".")) + "."}
	}
	return m
}

// saveText explains why the disk did not take the file.
func saveText(err error) string {
	text := "The disk reported a problem. Save a copy in another folder."
	switch {
	case errors.Is(err, ccf.ErrCopy):
		text = "The disk did not keep a correct copy, so the old file is unchanged. Save a copy on another disk."
	case errors.Is(err, ErrName):
		text = "The name of a Professional file must end in .xcf. Save it with such a name."
	case errors.Is(err, errKeepBackup):
		text = "This file is a backup of a remote, so Prontosaurus does not replace it. Save with another name."
	case errors.Is(err, ccf.ErrReadOnly):
		text = "The file is read-only. Use Save As to save a copy."
	case errors.Is(err, ccf.ErrNotRegular):
		text = "The name belongs to something that is not an ordinary file. Save a copy with another name."
	case errors.Is(err, syscall.ENAMETOOLONG):
		text = "The name is too long. Save a copy with a shorter name."
	case errors.Is(err, fs.ErrPermission):
		text = "You do not have permission to write there. Save a copy in another folder."
	case errors.Is(err, syscall.EROFS):
		text = "The disk is read-only. Save a copy on another disk."
	case errors.Is(err, syscall.ENOSPC):
		text = "The disk is full. Free some space, or save a copy on another disk."
	case errors.Is(err, fs.ErrNotExist):
		text = "The folder is no longer there. Save a copy in another folder."
	}
	return text
}
