package document

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/gallery"
)

// The limits of a ZIP file or a folder. maxFile limits each image, and a layout
// has the limits of a file that opens.
const (
	maxImportEntries = 10000
	maxImportSize    = maxNG
)

// GalleryImport holds the items of a file or a folder.
type GalleryImport struct {
	Items []gallery.Item

	images, layouts int    // How many were refused.
	first           string // Why the first one was refused.
	size            int    // The bytes read from a ZIP file or a folder.
	held            int    // The bytes of the images in a gallery file.
	single          bool   // The ZIP file has one layout, often with a name such as "gallery".
	seen            map[itemKey]bool
}

// itemKey tells items apart. The name is empty for an item of a layout, where
// many controls can have the same images.
type itemKey struct {
	screen                          gallery.Screen
	category, name, normal, pressed string
	button                          bool
	looks                           [2]gallery.Look
}

// ImportItems reads a gallery file, an image, a layout, or a ZIP file with images
// and layouts. The screen is for images, because a layout has its own. It can run
// on any goroutine.
func ImportItems(file string, s gallery.Screen) (GalleryImport, error) {
	var r GalleryImport
	var err error
	switch strings.ToLower(filepath.Ext(file)) {
	case ".png", ".bmp":
		r.Items = make([]gallery.Item, 1)
		r.Items[0], err = ImageItem(file, s)
	case ".zip":
		return importZIP(file, s)
	case ".ccf", ".pcf", ".ncf", ".icf", ".xcf":
		c, err := Load(file)
		if err != nil {
			return r, err
		}
		if !c.format.screen().Known() {
			return r, errNoGallery
		}
		if err := r.addLayout(stem(filepath.Base(file)), c.format); err != nil {
			return r, err
		}
		return r, r.check("the layout has no images. Choose another layout")
	default:
		r.Items, err = gallery.Load(file)
	}
	return r, err
}

func importZIP(file string, s gallery.Screen) (GalleryImport, error) {
	var r GalleryImport
	data, err := read(file)
	var large tooLargeError
	if errors.As(err, &large) {
		return r, fmt.Errorf("the ZIP file is larger than %d MiB. Import a smaller one", int(large)>>20)
	}
	if err != nil {
		return r, err
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // No name becomes a path on the disk.
		return r, errors.New("the ZIP file is damaged, or it is not a ZIP file. Try another copy of it")
	}
	if len(z.File) > maxImportEntries {
		return r, errEntries
	}
	all := 0
	for _, f := range z.File {
		if isLayout(f.Name) {
			all++
		}
	}
	r.single = all == 1
	category := stem(filepath.Base(file))
	for _, f := range z.File {
		if !f.Mode().IsRegular() {
			continue
		}
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/")) // An old program can store a backslash.
		if err := r.addFile(name, category, f.Open, s); err != nil {
			return r, err
		}
	}
	return r, r.check("the ZIP file has no images, and no layouts with images. Choose another ZIP file")
}

// ImportFolder reads the images and the layouts in a folder and in its subfolders.
// It can run on any goroutine.
func ImportFolder(folder string, s gallery.Screen) (GalleryImport, error) {
	var r GalleryImport
	files, entries, category := os.DirFS(folder), 0, validText(filepath.Base(folder))
	err := fs.WalkDir(files, ".", func(file string, e fs.DirEntry, err error) error { // It follows no symbolic link.
		if err != nil {
			return err
		}
		if entries++; entries > maxImportEntries {
			return errEntries
		}
		if !e.Type().IsRegular() {
			return nil
		}
		return r.addFile(path.Base(file), category, func() (io.ReadCloser, error) { return files.Open(file) }, s)
	})
	if err != nil {
		return r, err
	}
	return r, r.check("the folder has no images, and no layouts with images. Choose another folder")
}

var errEntries = fmt.Errorf("it holds more than %d files and folders. Import a smaller part of it", maxImportEntries)

// validText replaces what a gallery file cannot hold.
func validText(name string) string { return strings.ToValidUTF8(name, "_") }

// stem returns the name of a file without its extension.
func stem(name string) string {
	name = validText(name)
	return cmp.Or(strings.TrimSuffix(name, filepath.Ext(name)), name)
}

func isLayout(name string) bool {
	return slices.Contains([]string{".ccf", ".pcf", ".ncf", ".icf", ".xcf"}, strings.ToLower(path.Ext(name)))
}

// addFile reads an image or a layout that can come from another person, and
// ignores another file. The category is for an image or a single layout. It returns an error only
// when the import must stop.
func (r *GalleryImport) addFile(name, category string, open func() (io.ReadCloser, error), s gallery.Screen) error {
	layout, limit := isLayout(name), maxFile
	if layout {
		limit = maxNG
	} else if ext := strings.ToLower(path.Ext(name)); ext != ".png" && ext != ".bmp" {
		return nil
	}
	data, err := readAtMost(open, limit+1)
	if r.size += len(data); r.size > maxImportSize {
		return fmt.Errorf("its images and layouts have more than %d MiB together. Import a smaller part of it", maxImportSize>>20)
	}
	if layout {
		var c Configuration
		if err == nil {
			err = checkSize(data)
		}
		if err == nil {
			c, err = loadData(data, name)
		}
		if err == nil && !c.format.screen().Known() {
			err = errNoGallery
		}
		if err != nil {
			r.refuse(&r.layouts, name, err)
			return nil
		}
		if !r.single {
			category = stem(name)
		}
		return r.addLayout(category, c.format)
	}
	var i gallery.Item
	if err == nil {
		i, err = imageItem(name, data, s)
	}
	if err != nil {
		r.refuse(&r.images, name, err)
		return nil
	}
	i.Category = category
	return r.add(i, i.Name)
}

// readAtMost does not use the size that a ZIP file declares.
func readAtMost(open func() (io.ReadCloser, error), limit int) ([]byte, error) {
	f, err := open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(limit)))
}

// addLayout makes an item from each different control with an image. The screen
// must be known.
func (r *GalleryImport) addLayout(category string, f format) error {
	// A hostile file can share a panel or a large image between many records, so
	// look at each combination once, before the images are read.
	type parts struct {
		normal, pressed ID
		button          bool
		looks           [2]gallery.Look
	}
	panels, done := map[ID]bool{}, map[parts]bool{}
	for _, row := range f.rows() {
		if row.Panel.IsZero() || panels[row.Panel] {
			continue
		}
		panels[row.Panel] = true
		for _, placed := range f.place(row.Panel) {
			control := recordOf(placed)
			p := parts{f.image(control, false), f.image(control, true), !f.button(control).IsZero(), looksOf(f, control)}
			if p.normal.IsZero() && p.pressed.IsZero() || done[p] {
				continue
			}
			done[p] = true
			i, err := itemOf(f, control)
			if err != nil {
				r.refuse(&r.images, cmp.Or(f.title(control), "a "+f.kindWord(control)), err)
				continue
			}
			i.Category = category
			if err := r.add(i, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// refuse counts an image or a layout.
func (r *GalleryImport) refuse(count *int, name string, err error) {
	if r.images+r.layouts == 0 {
		r.first = fmt.Sprintf("The first one is “%s”. %s", label(name), Explain(err, false).Text)
	}
	*count++
}

// add keeps an item that is new. The name tells it apart. It returns an error
// when a gallery cannot hold the items.
func (r *GalleryImport) add(i gallery.Item, name string) error {
	k := itemKey{i.Screen, i.Category, name, string(i.Normal), string(i.Pressed), i.Button, i.Looks}
	if r.seen[k] {
		return nil
	}
	if len(r.Items) == gallery.MaxItems {
		return fmt.Errorf("it has more than %d different images, and the gallery cannot hold more items. Nothing was added", gallery.MaxItems)
	}
	// A gallery file holds images as base64 text.
	r.held += base64.StdEncoding.EncodedLen(len(i.Normal)) + base64.StdEncoding.EncodedLen(len(i.Pressed))
	if r.held > gallery.MaxFile {
		return fmt.Errorf("its images need more than %d MiB in the gallery file, and the gallery cannot hold more. Nothing was added", gallery.MaxFile>>20)
	}
	if r.seen == nil {
		r.seen = map[itemKey]bool{}
	}
	r.seen[k] = true
	r.Items = append(r.Items, i)
	return nil
}

// check returns why there are no items, or nil.
func (r *GalleryImport) check(none string) error {
	switch refused := r.RefusedText(); {
	case len(r.Items) > 0:
		return nil
	case refused != "":
		return fmt.Errorf("no image was added, and %s. %s", refused, r.first)
	}
	return errors.New(none)
}

// RefusedText says how many images and layouts were refused, or is empty.
func (r *GalleryImport) RefusedText() string {
	var refused []string
	if r.images > 0 {
		refused = append(refused, count(r.images, "image"))
	}
	if r.layouts > 0 {
		refused = append(refused, count(r.layouts, "layout"))
	}
	switch r.images + r.layouts {
	case 0:
		return ""
	case 1:
		return refused[0] + " was refused"
	}
	return strings.Join(refused, " and ") + " were refused"
}
