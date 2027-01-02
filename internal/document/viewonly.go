package document

import (
	"image"
	"image/color"
	"time"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

// viewOnly is the part of format for a file that Prontosaurus only shows, and
// that places no controls. Each edit changes nothing.
type viewOnly struct{ withoutScripts }

func (viewOnly) rename(ID, string) (changes, error)                { return nil, nil }
func (viewOnly) put(ID, image.Point, image.Point) changes          { return nil }
func (viewOnly) rights(Part) Rights                                { return Rights{} }
func (viewOnly) adds(Part) ([]PartKind, []string)                  { return nil, nil }
func (viewOnly) slots(Part) ([]Slot, []string)                     { return nil, nil }
func (viewOnly) addPart(PartKind, Part) (Part, changes, error)     { return Part{}, nil, nil }
func (viewOnly) copyPart(Part, Slot) (Part, changes, error)        { return Part{}, nil, nil }
func (viewOnly) movePart(Part, Slot) (Part, changes, error)        { return Part{}, nil, nil }
func (viewOnly) setHidden(Part, bool) changes                      { return nil }
func (viewOnly) remove(Part, []ID) (changes, []string)             { return nil, nil }
func (viewOnly) order(Part, []ID, Order) ([]ID, changes, error)    { return nil, nil, nil }
func (viewOnly) clip([]ID) any                                     { return nil }
func (viewOnly) deletePart(Part) (changes, []string)               { return nil, nil }
func (viewOnly) renameKey(ID, int, string) (changes, error)        { return nil, nil }
func (viewOnly) kinds(ID, int) ([]Kind, []string)                  { return nil, nil }
func (viewOnly) stepNote(ID) string                                { return "" }
func (viewOnly) insertStep(_ ID, i int, _ Step) (int, changes)     { return i, nil }
func (viewOnly) moveStep(_ ID, from, _ int) (int, changes)         { return from, nil }
func (viewOnly) setStep(_ ID, i int, _ Step) (int, changes)        { return i, nil }
func (viewOnly) removeStep(ID, int) changes                        { return nil }
func (viewOnly) setCommand(ID, int, Step, string) (changes, error) { return nil, nil }

func (viewOnly) copyControls(Part, []ID, image.Point) ([]ID, changes, error) { return nil, nil, nil }

func (viewOnly) paste(any, Part, []image.Point) ([]ID, int, changes, error) { return nil, 0, nil, nil }

func (viewOnly) addCodes(ID, []namedCode) (Part, changes, error) { return Part{}, nil, nil }

func (viewOnly) radio(ID) (Radio, bool)           { return Radio{}, false }
func (viewOnly) setRadioExtender(ID, int) changes { return nil }
func (viewOnly) setChannel(int) changes           { return nil }

func (viewOnly) timerFields(ID) []Field                              { return nil }
func (viewOnly) systemFields() []Field                               { return nil }
func (viewOnly) cannotAddTimer(Part) string                          { return "This file cannot change." }
func (viewOnly) addTimer(time.Time, Part) (ID, changes, error)       { return ID{}, nil, nil }
func (viewOnly) dress(ID, image.Image, image.Image) (changes, error) { return nil, nil }

func (viewOnly) cannotMerge(format) error { return errMergeOther }
func (viewOnly) merge(format, []ID) (Part, MergeSummary, changes, error) {
	return Part{}, MergeSummary{}, nil, errMergeOther
}

// The rest is about controls.

func (viewOnly) place(ID) []panel.Control                { return nil }
func (viewOnly) button(ID) ID                            { return ID{} }
func (viewOnly) bounds(ID) (at, size image.Point)        { return at, size }
func (viewOnly) placeOf(ID, ID) (place, bool)            { return place{}, false }
func (viewOnly) sizeFixed(ID) bool                       { return false }
func (viewOnly) imageSized(ID) bool                      { return false }
func (viewOnly) kindWord(ID) string                      { return "control" }
func (viewOnly) sizeNote(ID) string                      { return "" }
func (viewOnly) caption(ID) (string, int)                { return "", 0 }
func (viewOnly) letters() panel.Letters                  { return panel.PageLetters }
func (viewOnly) image(ID, bool) ID                       { return ID{} }
func (viewOnly) imageText(ID, bool) string               { return "" }
func (viewOnly) picture(ID, bool) (image.Image, error)   { return nil, errNoImage }
func (viewOnly) setImage(ID, bool, ID) (changes, error)  { return nil, nil }
func (viewOnly) states(ID) []string                      { return nil }
func (viewOnly) fonts() []string                         { return nil }
func (viewOnly) font(ID) (int, string)                   { return -1, "" }
func (viewOnly) setFont(ID, int) changes                 { return nil }
func (viewOnly) palette() color.Palette                  { return nil }
func (viewOnly) colour(ID, int, bool) (int, color.Color) { return -1, nil }
func (viewOnly) setColour(ID, int, bool, int) changes    { return nil }
func (viewOnly) alignments() []string                    { return nil }
func (viewOnly) alignment(ID) (int, string)              { return -1, "" }
func (viewOnly) setAlignment(ID, int) changes            { return nil }

func (viewOnly) imageReader(ID, bool) func(string) (ID, error) {
	return func(string) (ID, error) { return ID{}, nil }
}
