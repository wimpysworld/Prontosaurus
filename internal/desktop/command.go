package desktop

import (
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// commandID names a command. The order is the order of the menus.
type commandID int

const (
	cmdNew commandID = iota
	cmdOpen
	cmdSave
	cmdSaveAs
	cmdQuit

	cmdUndo
	cmdRedo
	cmdDuplicate
	cmdDelete
	cmdDeselect
	cmdRename
	cmdHide
	cmdMoveUp
	cmdMoveDown
	cmdFind

	cmdStructurePane
	cmdPropertiesPane
	cmdZoomIn
	cmdZoomOut
	cmdZoomFit
	cmdActualSize
	cmdRemoteOutline
	cmdPressedImages
	cmdThemeSystem
	cmdThemeMocha
	cmdThemeLatte

	cmdAddDevice
	cmdAddMacroGroup
	cmdAddPanel
	cmdAddFrame
	cmdAddButton
	cmdAddAction

	cmdShortcuts
	cmdAbout

	commandCount
)

// chord is one key with its modifiers. primary is Ctrl, or Command on macOS.
type chord struct {
	primary, shift, alt bool
	key                 ebiten.Key
}

// command is an entry of the menus.
type command struct {
	text    string  // As a menu shows it.
	keys    []chord // For Linux. A menu shows the first one.
	macKeys []chord // For macOS. Nil means the same as keys.
}

var commands = [commandCount]command{
	cmdNew:    {text: "New…", keys: []chord{{primary: true, key: ebiten.KeyN}}},
	cmdOpen:   {text: "Open…", keys: []chord{{primary: true, key: ebiten.KeyO}}},
	cmdSave:   {text: "Save", keys: []chord{{primary: true, key: ebiten.KeyS}}},
	cmdSaveAs: {text: "Save As…", keys: []chord{{primary: true, shift: true, key: ebiten.KeyS}}},
	cmdQuit:   {text: "Quit", keys: []chord{{primary: true, key: ebiten.KeyQ}}},

	cmdUndo: {text: "Undo", keys: []chord{{primary: true, key: ebiten.KeyZ}}},
	cmdRedo: {
		text:    "Redo",
		keys:    []chord{{primary: true, shift: true, key: ebiten.KeyZ}, {primary: true, key: ebiten.KeyY}},
		macKeys: []chord{{primary: true, shift: true, key: ebiten.KeyZ}},
	},
	cmdDuplicate: {text: "Duplicate", keys: []chord{{primary: true, key: ebiten.KeyD}}},
	cmdDelete:    {text: "Delete", keys: []chord{{key: ebiten.KeyDelete}}, macKeys: []chord{{key: ebiten.KeyBackspace}}},
	cmdDeselect:  {text: "Deselect", keys: []chord{{key: ebiten.KeyEscape}}},
	cmdRename:    {text: "Rename", keys: []chord{{key: ebiten.KeyF2}}, macKeys: []chord{{key: ebiten.KeyEnter}}},
	cmdHide:      {text: "Hide on the Remote", keys: []chord{{primary: true, shift: true, key: ebiten.KeyE}}},
	cmdMoveUp:    {text: "Move Up", keys: []chord{{alt: true, key: ebiten.KeyArrowUp}}},
	cmdMoveDown:  {text: "Move Down", keys: []chord{{alt: true, key: ebiten.KeyArrowDown}}},
	cmdFind:      {text: "Find in Structure", keys: []chord{{primary: true, key: ebiten.KeyF}}},

	cmdStructurePane:  {text: "Structure Pane", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit1}}},
	cmdPropertiesPane: {text: "Properties Pane", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit3}}},
	cmdZoomIn:         {text: "Zoom In", keys: []chord{{primary: true, key: ebiten.KeyEqual}}},
	cmdZoomOut:        {text: "Zoom Out", keys: []chord{{primary: true, key: ebiten.KeyMinus}}},
	cmdZoomFit:        {text: "Zoom to Fit", keys: []chord{{primary: true, key: ebiten.KeyDigit0}}},
	cmdActualSize:     {text: "Actual Size", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit0}}},
	cmdRemoteOutline:  {text: "Remote Outline", keys: []chord{{primary: true, shift: true, key: ebiten.KeyR}}},
	cmdPressedImages:  {text: "Pressed Images", keys: []chord{{primary: true, shift: true, key: ebiten.KeyP}}},
	cmdThemeSystem:    {text: "Same as the System"},
	cmdThemeMocha:     {text: "Mocha"},
	cmdThemeLatte:     {text: "Latte"},

	cmdAddDevice:     {text: "Device", keys: []chord{{primary: true, shift: true, key: ebiten.KeyD}}},
	cmdAddMacroGroup: {text: "Macro Group"},
	cmdAddPanel:      {text: "Panel", keys: []chord{{primary: true, shift: true, key: ebiten.KeyN}}},
	cmdAddFrame:      {text: "Frame", keys: []chord{{primary: true, shift: true, key: ebiten.KeyF}}},
	cmdAddButton:     {text: "Button", keys: []chord{{primary: true, shift: true, key: ebiten.KeyB}}},
	cmdAddAction:     {text: "Action", keys: []chord{{primary: true, shift: true, key: ebiten.KeyA}}},

	cmdShortcuts: {text: "Keyboard Shortcuts", keys: []chord{{primary: true, key: ebiten.KeySlash}}},
	cmdAbout:     {text: "About Prontosaurus"},
}

// menuEntry is a line of a menu.
type menuEntry struct {
	id      commandID
	text    string // In place of the text of the command, for example "Add Panel".
	heading string // A heading, in place of a command.
	rule    bool   // A separator comes before this line.
}

var menuTitles = [...]string{"File", "Edit", "View", "Insert", "Help"}

var barMenus = [len(menuTitles)][]menuEntry{
	{
		{id: cmdNew},
		{id: cmdOpen},
		{id: cmdSave, rule: true},
		{id: cmdSaveAs},
		{id: cmdQuit, rule: true},
	},
	{
		{id: cmdUndo},
		{id: cmdRedo},
		{id: cmdDuplicate, rule: true},
		{id: cmdDelete},
		{id: cmdDeselect, rule: true},
		{id: cmdRename, rule: true},
		{id: cmdHide},
		{id: cmdMoveUp},
		{id: cmdMoveDown},
		{id: cmdFind, rule: true},
	},
	{
		{id: cmdStructurePane},
		{id: cmdPropertiesPane},
		{id: cmdZoomIn, rule: true},
		{id: cmdZoomOut},
		{id: cmdZoomFit},
		{id: cmdActualSize},
		{id: cmdRemoteOutline, rule: true},
		{id: cmdPressedImages},
		{heading: "Theme"},
		{id: cmdThemeSystem},
		{id: cmdThemeMocha},
		{id: cmdThemeLatte},
	},
	{
		{id: cmdAddDevice},
		{id: cmdAddMacroGroup},
		{id: cmdAddPanel},
		{id: cmdAddFrame},
		{id: cmdAddButton},
		{id: cmdAddAction, rule: true},
	},
	{
		{id: cmdShortcuts},
		{id: cmdAbout, rule: true},
	},
}

// treeMenu opens on an item of the tree, and addMenu opens from the toolbar.
var (
	treeMenu = []menuEntry{
		{id: cmdAddPanel, text: "Add Panel"},
		{id: cmdAddFrame, text: "Add Frame"},
		{id: cmdAddButton, text: "Add Button"},
		{id: cmdDuplicate, rule: true},
		{id: cmdDelete},
		{id: cmdRename, rule: true},
		{id: cmdHide},
		{id: cmdMoveUp},
		{id: cmdMoveDown},
	}
	addMenu = []menuEntry{
		{id: cmdAddDevice}, {id: cmdAddMacroGroup}, {id: cmdAddPanel}, {id: cmdAddFrame}, {id: cmdAddButton},
	}
)

// commandState is what a command is now.
type commandState struct {
	off, checked bool
	text         string // In place of the text of the command, or empty.
}

// actions connects the commands to the window.
type actions struct {
	state func(c *guigui.Context, id commandID) commandState
	run   func(c *guigui.Context, id commandID)
}

// chords returns the keys of a command on this platform.
func (v *command) chords(c *guigui.Context) []chord {
	if c.KeyBindingMode() == guigui.KeyBindingModeCommand && v.macKeys != nil {
		return v.macKeys
	}
	return v.keys
}

// keyText returns the first key of a command as a menu shows it, or "".
func keyText(c *guigui.Context, id commandID) string {
	chords := commands[id].chords(c)
	if len(chords) == 0 {
		return ""
	}
	return chords[0].text(c)
}

func (k chord) text(c *guigui.Context) string {
	text := ""
	if c.KeyBindingMode() == guigui.KeyBindingModeCommand {
		if k.alt {
			text += "⌥"
		}
		if k.shift {
			text += "⇧"
		}
		if k.primary {
			text += "⌘"
		}
		if name, ok := macKeyNames[k.key]; ok {
			return text + name
		}
		return text + keyName(k.key)
	}
	if k.primary {
		text += "Ctrl+"
	}
	if k.shift {
		text += "Shift+"
	}
	if k.alt {
		text += "Alt+"
	}
	return text + keyName(k.key)
}

var macKeyNames = map[ebiten.Key]string{
	ebiten.KeyArrowUp: "↑", ebiten.KeyArrowDown: "↓", ebiten.KeyBackspace: "⌫", ebiten.KeyEnter: "Return",
}

// keyName returns the name of a key on a United States keyboard.
func keyName(key ebiten.Key) string {
	switch key {
	case ebiten.KeyEqual:
		return "="
	case ebiten.KeyMinus:
		return "-"
	case ebiten.KeySlash:
		return "/"
	case ebiten.KeyEscape:
		return "Esc"
	}
	return strings.TrimPrefix(strings.TrimPrefix(key.String(), "Arrow"), "Digit")
}

// pressedCommand returns the command whose key went down in this tick.
func pressedCommand(c *guigui.Context) (commandID, bool) {
	if len(inpututil.AppendJustPressedKeys(nil)) == 0 {
		return 0, false
	}
	mode := c.KeyBindingMode()
	primary, other := ebiten.KeyControl, ebiten.KeyMeta
	if mode.ShortcutModifierKey() == ebiten.KeyMeta {
		primary, other = other, primary
	}
	if ebiten.IsKeyPressed(other) {
		return 0, false
	}
	down := chord{
		primary: ebiten.IsKeyPressed(primary),
		shift:   ebiten.IsKeyPressed(ebiten.KeyShift),
		alt:     ebiten.IsKeyPressed(ebiten.KeyAlt),
	}
	for id := range commandCount {
		for _, k := range commands[id].chords(c) {
			// With an Emacs keymap, Ctrl+Y pastes in an entry field.
			if k.key == ebiten.KeyY && mode.UsesEmacsKeymap() {
				continue
			}
			down.key = k.key
			if k == down && inpututil.IsKeyJustPressed(onLayout(k.key)) {
				return id, true
			}
		}
	}
	return 0, false
}

// onLayout returns the key that types the character of a key on the present
// keyboard layout, or the key itself when no key does.
func onLayout(key ebiten.Key) ebiten.Key {
	name := strings.ToLower(keyName(key))
	if len(name) != 1 {
		return key
	}
	// Ebitengine names a key by its position on a United States keyboard.
	for k := ebiten.Key(0); k <= ebiten.KeyMax; k++ {
		// The number pad types some of the same characters.
		if (k < ebiten.KeyNumpad0 || k > ebiten.KeyNumpadSubtract) && ebiten.KeyName(k) == name {
			return k
		}
	}
	return key
}
