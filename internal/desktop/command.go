package desktop

import (
	"cmp"
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wimpysworld/Prontosaurus/internal/document"
)

// commandID names a command. The order is the order of the menus.
type commandID int

const (
	cmdNew commandID = iota
	cmdOpen
	cmdSave
	cmdSaveAs
	cmdRemote
	cmdMerge
	cmdImportCodes
	cmdExportCodes
	cmdImportGallery
	cmdGalleryFolder
	cmdExportGallery
	cmdConfig
	cmdClose
	cmdQuit

	cmdUndo
	cmdRedo
	cmdCut
	cmdCopy
	cmdPaste
	cmdDuplicate
	cmdDelete
	cmdSelectAll
	cmdDeselect
	cmdRename
	cmdHide
	cmdMoveUp
	cmdMoveDown
	cmdFind

	cmdLayout
	cmdScript
	cmdCodes
	cmdPreview
	cmdPreviewAgain
	cmdStructurePane
	cmdGallery
	cmdPropertiesPane
	cmdProblems
	cmdZoomIn
	cmdZoomOut
	cmdZoomFit
	cmdActualSize
	cmdRemoteOutline
	cmdPressedImages
	cmdBorders
	cmdGrid
	cmdSnapGrid
	cmdSnapGuides
	cmdSnap // Both, for the strip. No menu has it.
	cmdGridSize
	cmdThemeSystem
	cmdThemeMocha
	cmdThemeLatte

	cmdAddDevice
	cmdAddMacroGroup
	cmdAddPanel
	cmdAddFrame
	cmdAddButton
	cmdAddTimer
	cmdAddAction
	cmdAddToGallery // In the menu of the canvas.

	cmdAlignLeft
	cmdAlignCentre
	cmdAlignRight
	cmdAlignTop
	cmdAlignMiddle
	cmdAlignBottom
	cmdCentreAcross
	cmdCentreDown
	cmdSpaceAcross
	cmdSpaceDown
	cmdFront
	cmdForward
	cmdBackward
	cmdBack

	cmdIdentify
	cmdBackUp
	cmdWrite
	cmdRestore
	cmdSaveLog

	cmdShortcuts
	cmdOpenExample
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

// textFor returns the text of a command with the words of the open file, for
// example "Page" in place of "Panel".
func (id commandID) textFor(t document.Traits) string {
	text, word := commands[id].text, ""
	switch id {
	case cmdAddDevice:
		word = t.OwnerWord
	case cmdAddPanel:
		word = t.PanelWord
	case cmdAddFrame:
		word = t.FrameWord
	case cmdMerge:
		if t.OwnerWord != "" {
			return strings.Replace(text, "Devices", "Activities", 1)
		}
	case cmdCentreAcross, cmdCentreDown:
		if t.PanelWord != "" {
			return strings.Replace(text, "Panel", document.Capital(t.PanelWord), 1)
		}
	}
	return cmp.Or(document.Capital(word), text)
}

var commands = [commandCount]command{
	cmdNew:           {text: "New…", keys: []chord{{primary: true, key: ebiten.KeyN}}},
	cmdOpen:          {text: "Open…", keys: []chord{{primary: true, key: ebiten.KeyO}}},
	cmdSave:          {text: "Save", keys: []chord{{primary: true, key: ebiten.KeyS}}},
	cmdSaveAs:        {text: "Save As…", keys: []chord{{primary: true, shift: true, key: ebiten.KeyS}}},
	cmdRemote:        {text: "Remote Model…"},
	cmdConfig:        {text: "Configuration Properties"},
	cmdMerge:         {text: "Merge Devices from File…"},
	cmdImportCodes:   {text: "Import Code List…"},
	cmdExportCodes:   {text: "Export Code List…"},
	cmdImportGallery: {text: "Import Gallery…"},
	cmdGalleryFolder: {text: "Import Gallery Folder…"},
	cmdExportGallery: {text: "Export Gallery…"},
	cmdClose:         {text: "Close", keys: []chord{{primary: true, key: ebiten.KeyW}}},
	cmdQuit:          {text: "Quit", keys: []chord{{primary: true, key: ebiten.KeyQ}}},

	cmdUndo: {text: "Undo", keys: []chord{{primary: true, key: ebiten.KeyZ}}},
	cmdRedo: {
		text:    "Redo",
		keys:    []chord{{primary: true, shift: true, key: ebiten.KeyZ}, {primary: true, key: ebiten.KeyY}},
		macKeys: []chord{{primary: true, shift: true, key: ebiten.KeyZ}},
	},
	cmdCut:       {text: "Cut", keys: []chord{{primary: true, key: ebiten.KeyX}}},
	cmdCopy:      {text: "Copy", keys: []chord{{primary: true, key: ebiten.KeyC}}},
	cmdPaste:     {text: "Paste", keys: []chord{{primary: true, key: ebiten.KeyV}}},
	cmdDuplicate: {text: "Duplicate", keys: []chord{{primary: true, key: ebiten.KeyD}}},
	cmdDelete:    {text: "Delete", keys: []chord{{key: ebiten.KeyDelete}}, macKeys: []chord{{key: ebiten.KeyBackspace}}},
	cmdSelectAll: {text: "Select All", keys: []chord{{primary: true, key: ebiten.KeyA}}},
	cmdDeselect:  {text: "Deselect", keys: []chord{{key: ebiten.KeyEscape}}},
	cmdRename:    {text: "Rename", keys: []chord{{key: ebiten.KeyF2}}, macKeys: []chord{{key: ebiten.KeyEnter}}},
	cmdHide:      {text: "Hide on the Remote", keys: []chord{{primary: true, shift: true, key: ebiten.KeyE}}},
	cmdMoveUp:    {text: "Move Up", keys: []chord{{alt: true, key: ebiten.KeyArrowUp}}},
	cmdMoveDown:  {text: "Move Down", keys: []chord{{alt: true, key: ebiten.KeyArrowDown}}},
	cmdFind:      {text: "Find in Structure", keys: []chord{{primary: true, key: ebiten.KeyF}}},

	cmdLayout:         {text: "Layout", keys: []chord{{primary: true, key: ebiten.KeyDigit1}}},
	cmdScript:         {text: "Script", keys: []chord{{primary: true, key: ebiten.KeyDigit2}}},
	cmdCodes:          {text: "Codes", keys: []chord{{primary: true, key: ebiten.KeyDigit3}}},
	cmdPreview:        {text: "Preview", keys: []chord{{primary: true, key: ebiten.KeyDigit4}, {key: ebiten.KeyF5}}},
	cmdPreviewAgain:   {text: "Start the Preview Again", keys: []chord{{primary: true, key: ebiten.KeyR}}},
	cmdStructurePane:  {text: "Structure Pane", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit1}}},
	cmdGallery:        {text: "Gallery", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit2}}},
	cmdPropertiesPane: {text: "Properties Pane", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit3}}},
	cmdProblems:       {text: "Problems", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit4}}},
	cmdZoomIn:         {text: "Zoom In", keys: []chord{{primary: true, key: ebiten.KeyEqual}}},
	cmdZoomOut:        {text: "Zoom Out", keys: []chord{{primary: true, key: ebiten.KeyMinus}}},
	cmdZoomFit:        {text: "Zoom to Fit", keys: []chord{{primary: true, key: ebiten.KeyDigit0}}},
	cmdActualSize:     {text: "Actual Size", keys: []chord{{primary: true, alt: true, key: ebiten.KeyDigit0}}},
	cmdRemoteOutline:  {text: "Remote Outline", keys: []chord{{primary: true, shift: true, key: ebiten.KeyR}}},
	cmdPressedImages:  {text: "Pressed Images", keys: []chord{{primary: true, shift: true, key: ebiten.KeyP}}},
	cmdBorders:        {text: "Control Borders"},
	cmdGrid:           {text: "Grid", keys: []chord{{primary: true, key: ebiten.KeyQuote}}},
	cmdSnapGrid:       {text: "Snap to Grid", keys: []chord{{primary: true, shift: true, key: ebiten.KeyQuote}}},
	cmdSnapGuides:     {text: "Snap to Guides", keys: []chord{{primary: true, key: ebiten.KeySemicolon}}},
	cmdSnap:           {text: "Snap"},
	cmdGridSize:       {text: "Grid Size…"},
	cmdThemeSystem:    {text: "Same as the System"},
	cmdThemeMocha:     {text: "Mocha"},
	cmdThemeLatte:     {text: "Latte"},

	cmdAddDevice:     {text: "Device", keys: []chord{{primary: true, shift: true, key: ebiten.KeyD}}},
	cmdAddMacroGroup: {text: "Macro Group"},
	cmdAddPanel:      {text: "Panel", keys: []chord{{primary: true, shift: true, key: ebiten.KeyN}}},
	cmdAddFrame:      {text: "Frame", keys: []chord{{primary: true, shift: true, key: ebiten.KeyF}}},
	cmdAddButton:     {text: "Button", keys: []chord{{primary: true, shift: true, key: ebiten.KeyB}}},
	cmdAddTimer:      {text: "Timer"},
	cmdAddAction:     {text: "Action", keys: []chord{{primary: true, shift: true, key: ebiten.KeyA}}},
	cmdAddToGallery:  {text: "Add to Gallery"},

	cmdAlignLeft:    {text: "Align Left", keys: []chord{{primary: true, shift: true, key: ebiten.KeyArrowLeft}}},
	cmdAlignCentre:  {text: "Align Centre", keys: []chord{{primary: true, shift: true, key: ebiten.KeyH}}},
	cmdAlignRight:   {text: "Align Right", keys: []chord{{primary: true, shift: true, key: ebiten.KeyArrowRight}}},
	cmdAlignTop:     {text: "Align Top", keys: []chord{{primary: true, shift: true, key: ebiten.KeyArrowUp}}},
	cmdAlignMiddle:  {text: "Align Middle", keys: []chord{{primary: true, shift: true, key: ebiten.KeyM}}},
	cmdAlignBottom:  {text: "Align Bottom", keys: []chord{{primary: true, shift: true, key: ebiten.KeyArrowDown}}},
	cmdCentreAcross: {text: "Centre on Panel Horizontally"},
	cmdCentreDown:   {text: "Centre on Panel Vertically"},
	cmdSpaceAcross:  {text: "Space Evenly Horizontally"},
	cmdSpaceDown:    {text: "Space Evenly Vertically"},
	cmdFront:        {text: "Bring to Front", keys: []chord{{primary: true, shift: true, key: ebiten.KeyBracketRight}}},
	cmdForward:      {text: "Bring Forward", keys: []chord{{primary: true, key: ebiten.KeyBracketRight}}},
	cmdBackward:     {text: "Send Backward", keys: []chord{{primary: true, key: ebiten.KeyBracketLeft}}},
	cmdBack:         {text: "Send to Back", keys: []chord{{primary: true, shift: true, key: ebiten.KeyBracketLeft}}},

	cmdIdentify: {text: "Identify…"},
	cmdBackUp:   {text: "Back Up…"},
	cmdWrite:    {text: "Write…"},
	cmdRestore:  {text: "Restore…"},
	cmdSaveLog:  {text: "Save Log…"},

	cmdShortcuts:   {text: "Keyboard Shortcuts", keys: []chord{{primary: true, key: ebiten.KeySlash}}},
	cmdOpenExample: {text: "Open the Example"},
	cmdAbout:       {text: "About Prontosaurus"},
}

// menuEntry is a line of a menu.
type menuEntry struct {
	id      commandID
	text    string // In place of the text of the command, for example "Add Panel".
	heading string // A heading, in place of a command.
	rule    bool   // A separator comes before this line.
}

var menuTitles = [...]string{"File", "Edit", "View", "Insert", "Arrange", "Remote", "Help"}

var barMenus = [len(menuTitles)][]menuEntry{
	{
		{id: cmdNew},
		{id: cmdOpen},
		{id: cmdSave, rule: true},
		{id: cmdSaveAs},
		{id: cmdRemote},
		{id: cmdMerge, rule: true},
		{id: cmdImportCodes},
		{id: cmdExportCodes},
		{id: cmdImportGallery},
		{id: cmdGalleryFolder},
		{id: cmdExportGallery},
		{id: cmdConfig, rule: true},
		{id: cmdClose, rule: true},
		{id: cmdQuit},
	},
	{
		{id: cmdUndo},
		{id: cmdRedo},
		{id: cmdCut, rule: true},
		{id: cmdCopy},
		{id: cmdPaste},
		{id: cmdDuplicate},
		{id: cmdDelete},
		{id: cmdSelectAll, rule: true},
		{id: cmdDeselect},
		{id: cmdRename, rule: true},
		{id: cmdHide},
		{id: cmdMoveUp},
		{id: cmdMoveDown},
		{id: cmdFind, rule: true},
	},
	{
		{id: cmdLayout},
		{id: cmdScript},
		{id: cmdCodes},
		{id: cmdPreview},
		{id: cmdPreviewAgain},
		{id: cmdStructurePane, rule: true},
		{id: cmdGallery},
		{id: cmdPropertiesPane},
		{id: cmdProblems},
		{id: cmdZoomIn, rule: true},
		{id: cmdZoomOut},
		{id: cmdZoomFit},
		{id: cmdActualSize},
		{id: cmdRemoteOutline, rule: true},
		{id: cmdPressedImages},
		{id: cmdBorders},
		{id: cmdGrid},
		{id: cmdSnapGrid},
		{id: cmdSnapGuides},
		{id: cmdGridSize},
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
		{id: cmdAddTimer},
		{id: cmdAddAction, rule: true},
	},
	{
		{id: cmdAlignLeft},
		{id: cmdAlignCentre},
		{id: cmdAlignRight},
		{id: cmdAlignTop},
		{id: cmdAlignMiddle},
		{id: cmdAlignBottom},
		{id: cmdCentreAcross, rule: true},
		{id: cmdCentreDown},
		{id: cmdSpaceAcross},
		{id: cmdSpaceDown},
		{id: cmdFront, rule: true},
		{id: cmdForward},
		{id: cmdBackward},
		{id: cmdBack},
	},
	{
		{id: cmdIdentify},
		{id: cmdBackUp},
		{id: cmdWrite},
		{id: cmdRestore},
		{id: cmdSaveLog, rule: true},
	},
	{
		{id: cmdShortcuts},
		{id: cmdOpenExample},
		{id: cmdAbout, rule: true},
	},
}

// treeMenu opens on an item of the tree, canvasMenu on the canvas, and addMenu
// from the toolbar.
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
	canvasMenu = []menuEntry{
		{id: cmdCut},
		{id: cmdCopy},
		{id: cmdPaste},
		{id: cmdDuplicate},
		{id: cmdDelete},
		{id: cmdFront, rule: true},
		{id: cmdBack},
		{id: cmdAddToGallery, rule: true},
	}
	addMenu = []menuEntry{
		{id: cmdAddDevice}, {id: cmdAddMacroGroup}, {id: cmdAddPanel}, {id: cmdAddFrame}, {id: cmdAddButton}, {id: cmdAddTimer},
	}
)

// commandState is what a command is now.
type commandState struct {
	off, checked bool
	text         string // As textFor returns it.
	why          string // Why the command is off, for its tooltip, or empty.
}

// hint returns the tooltip of a tool and its key, or why the tool is off.
func (s commandState) hint(c *guigui.Context, id commandID) (text, keys string) {
	if s.off && s.why != "" {
		return s.why, ""
	}
	return strings.TrimSuffix(cmp.Or(s.text, commands[id].text), "…"), keyText(c, id)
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
	ebiten.KeyArrowUp: "↑", ebiten.KeyArrowDown: "↓", ebiten.KeyArrowLeft: "←", ebiten.KeyArrowRight: "→",
	ebiten.KeyBackspace: "⌫", ebiten.KeyEnter: "Return",
}

// macSigns are for the names of keys in a sentence or in the list of shortcuts.
var macSigns = strings.NewReplacer("Shift+", "⇧", "Enter", "Return", "Right, Left", "→, ←", "Up, Down", "↑, ↓")

// keySigns returns the names of keys as this platform shows them.
func keySigns(c *guigui.Context, keys string) string {
	if c.KeyBindingMode() == guigui.KeyBindingModeCommand {
		return macSigns.Replace(keys)
	}
	return keys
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
	case ebiten.KeyQuote:
		return "'"
	case ebiten.KeySemicolon:
		return ";"
	case ebiten.KeyBracketLeft:
		return "["
	case ebiten.KeyBracketRight:
		return "]"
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
