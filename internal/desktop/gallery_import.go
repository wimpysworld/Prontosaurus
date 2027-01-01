package desktop

import (
	"github.com/hajimehoshi/dialog"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// importGallery adds the items of a gallery file, a layout or a ZIP file, or one
// image.
func (w *window) importGallery() {
	chooser := dialog.File().Title("Import into the gallery").
		Filter("Galleries, images and layouts (*.json, *.png, *.bmp, *.zip, *.ccf, *.pcf, *.ncf, *.icf, *.xcf)",
			"json", "JSON", "png", "PNG", "bmp", "BMP", "zip", "ZIP", "ccf", "CCF", "pcf", "PCF", "ncf", "NCF", "icf", "ICF", "xcf", "XCF").Filter("All files", "*")
	screen := w.doc.GalleryScreen()
	w.load("read", choose(chooser.Load), func(path string) (func(), error) {
		r, err := document.ImportItems(path, screen)
		return func() { w.addImport(r) }, err
	})
}

// importGalleryFolder adds the images and layouts of a folder. The chooser for files cannot
// choose one.
func (w *window) importGalleryFolder() {
	chooser := dialog.Directory().Title("Import a folder into the gallery")
	screen := w.doc.GalleryScreen()
	w.load("read", choose(chooser.Browse), func(path string) (func(), error) {
		r, err := document.ImportFolder(path, screen)
		return func() { w.addImport(r) }, err
	})
}

// addImport adds the items, and says how many images were refused.
func (w *window) addImport(r document.GalleryImport) {
	if !w.addItems(r.Items) {
		w.notice.text += " Nothing was added."
		return
	}
	if refused := r.RefusedText(); refused != "" {
		w.message += ". " + refused
	}
}
