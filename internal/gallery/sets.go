package gallery

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"sync"
)

// A Set is a group of supplied items.
type Set struct {
	Name    string
	Screen  Screen // Empty for every known screen.
	Classic bool   // For a Classic remote only. Without a screen, it has no meaning.
	Items   []Item
}

// Fits reports whether the set is for a remote with the screen.
func (s *Set) Fits(screen Screen, classic bool) bool {
	if s.Screen == "" {
		return screen.Known()
	}
	return s.Screen == screen && s.Classic == classic
}

//go:embed philips/sets.zip
var philips []byte

// Sets returns the supplied sets. The ones of Philips hold the artwork of its
// editors, see philips/README.md.
var Sets = sync.OnceValue(func() []Set {
	all, err := unpack(philips)
	if err != nil {
		panic(err) // The build has a damaged set.
	}
	return append([]Set{{Name: "Prontosaurus", Items: supplied()}}, all...)
})

// unpack reads the index of the archive. The images are not compressed, so each
// one stays where it is in the data.
func unpack(data []byte) ([]Set, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{"": nil}
	for _, f := range z.File {
		from, err := f.DataOffset()
		if err != nil {
			return nil, err
		}
		files[f.Name] = data[from:][:f.UncompressedSize64:f.UncompressedSize64]
	}
	var index []struct {
		Set
		Items []struct {
			Item
			// The name of a file, in place of the image.
			Normal  string `json:"normal"`
			Pressed string `json:"pressed"`
		}
	}
	if err := json.Unmarshal(files["index.json"], &index); err != nil {
		return nil, err
	}
	sets := make([]Set, len(index))
	for n, s := range index {
		sets[n] = s.Set
		for _, i := range s.Items {
			i.Screen, i.Item.Normal, i.Item.Pressed = s.Screen, files[i.Normal], files[i.Pressed]
			sets[n].Items = append(sets[n].Items, i.Item)
		}
	}
	return sets, nil
}
