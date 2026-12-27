package document

import (
	"strings"

	"github.com/wimpysworld/Prontosaurus/internal/panel"
)

const (
	tooLong = "The list is too long to show in full."
	// A hostile file can place the largest number of controls on every panel.
	maxExamined = 200000
)

// NodeKind is what a line of the tree shows.
type NodeKind int

// The kinds of a line.
const (
	NodeFile NodeKind = iota
	NodeHeading
	NodeHome
	NodeDevice
	NodeMacroGroup
	NodePanel
	NodeFrame
	NodeButton
	NodeKeys // "Hard keys", with a line for each key under it.
	NodeKey
	NodeTimer
	NodeActivity // Of a TSU9200 project or a Professional file.
)

// Node is a line of the tree.
type Node struct {
	Kind   NodeKind
	Text   string
	Depth  int  // 0 for the file and a heading, 1 for a device or an activity, 2 for a panel.
	Part   Part // Zero for the file and a heading. The device for hard keys.
	List   int  // The List of a HardKey, or 0.
	Fold   Part // The key for open. An edit makes new controls, but it keeps their frames.
	Index  int  // The index of a control in the placed controls of its panel, or -1.
	Hidden bool
	Script bool // It has script text.
	Folds  bool // It has lines under it. Always false for a heading.
	Open   bool // It shows them.
}

// keysBranch is in the place of the panel in the Fold of a line "Hard keys".
type keysBranch struct{}

// Tree returns the lines of the tree. open reports whether a line shows the
// lines under it, from its Fold. With a filter, the result has each line whose text contains
// the filter, and the lines above it, all open.
func (d *Document) Tree(open func(fold Part) bool, filter string) []Node {
	if d.format == nil {
		return nil
	}
	b := treeBuilder{format: d.format, open: open, filter: strings.ToLower(filter)}
	b.add(Node{Kind: NodeFile, Text: d.FileName(), Index: -1})
	examined := 0
	for i, r := range d.Rows {
		n := Node{Kind: r.Kind, Text: r.Text, Part: Part{Device: r.Device, Panel: r.Panel}, Index: -1, Hidden: r.Hidden}
		n.Fold = n.Part
		switch r.Kind {
		case NodeHeading:
		case NodePanel:
			n.Depth = 2
		default:
			n.Depth = 1
		}
		shown := b.add(n)
		if r.Kind == NodePanel && (shown || b.filter != "") {
			if examined+panel.Limit > maxExamined {
				b.stop()
			} else {
				controls := d.format.place(r.Panel)
				examined += len(controls)
				d.addControls(&b, n.Part, controls)
			}
		}
		if !r.Device.IsZero() && (i+1 == len(d.Rows) || d.Rows[i+1].Kind != NodePanel) {
			b.addKeys(r.Device, d.format.hardKeys(r.Device))
		}
		if b.full {
			break
		}
	}
	return b.nodes
}

func (b *treeBuilder) addKeys(device ID, keys []HardKey) {
	if len(keys) == 0 {
		return
	}
	p := Part{Device: device}
	b.add(Node{Kind: NodeKeys, Text: "Hard keys", Depth: 2, Part: p, Fold: Part{Device: device, Panel: ID{keysBranch{}}}, Index: -1})
	for _, k := range keys {
		text := k.Name
		if k.Label != "" {
			text += " “" + label(k.Label) + "”"
		}
		b.add(Node{Kind: NodeKey, Text: text, Depth: 3, Part: p, Fold: Part{Device: device, Panel: ID{k.List}}, List: k.List, Index: -1})
	}
}

func (d *Document) addControls(b *treeBuilder, p Part, controls []panel.Control) {
	for i, c := range controls {
		p.Control = recordOf(c)
		n := Node{Kind: NodeFrame, Text: label(d.format.name(p.Control)), Depth: 3 + c.Depth, Part: p, Fold: p, Index: i}
		if c.Child != nil && c.Child.Frame != nil {
			n.Fold.Control = idOf(c.Child.Frame)
		}
		if !d.format.button(p.Control).IsZero() {
			n.Kind = NodeButton
		}
		if b.add(n); b.full {
			return
		}
	}
}

// SelectNode selects what a line shows. A heading and the line "Hard keys"
// select nothing. It reports whether the selection could change.
func (d *Document) SelectNode(n Node) bool {
	if n.Kind == NodeFile {
		return d.SelectFile()
	}
	if n.Kind == NodeKeys { // The line is not the device, so Delete must not act on that.
		d.chosen = ID{}
	}
	if n.Kind == NodeHeading || n.Kind == NodeKeys || !d.Settled() {
		return false
	}
	if n.Kind == NodeKey { // The canvas stays on the same panel of the device.
		if n.Part.Device != d.Device {
			d.Show(n.Part.Device, ID{})
		}
		d.selectList(n.List)
		return true
	}
	if n.Part.Device != d.Device || n.Part.Panel != d.Panel {
		d.Show(n.Part.Device, n.Part.Panel)
	}
	if n.Part.Panel.IsZero() {
		d.selectList(0)
	} else {
		d.selectControl(n.Index)
	}
	d.chosen = n.Part.Record()
	return true
}

// FromTree reports whether the person chose the selected part in the tree. An
// edit or a click on the canvas can select a panel that nobody asked for.
func (d *Document) FromTree() bool {
	part := d.Part().Record()
	return !part.IsZero() && part == d.chosen
}

type treeBuilder struct {
	format format
	open   func(Part) bool
	filter string // In lower case.
	nodes  []Node
	above  []branch // The last line and the lines above it, from the file down.
	full   bool
}

// branch is a line that can have lines under it.
type branch struct {
	Node
	at   int // Its index in nodes, or -1 when it does not show.
	open bool
}

// level puts a heading between the file and a device.
func (n Node) level() int {
	if n.Kind == NodeFile {
		return -1
	}
	return n.Depth
}

// add takes the lines from the top to the bottom, and reports whether the line
// shows.
func (b *treeBuilder) add(n Node) bool {
	if n.Kind != NodeKeys { // Its part is the device.
		s, _ := b.format.script(n.Part, n.List)
		n.Script = s.text != ""
	}
	for len(b.above) > 0 && b.above[len(b.above)-1].level() >= n.level() {
		b.above = b.above[:len(b.above)-1]
	}
	shown := true
	if len(b.above) > 0 {
		parent := &b.above[len(b.above)-1]
		if parent.Kind != NodeHeading {
			parent.Folds, parent.Open = true, parent.open
			if parent.at >= 0 {
				b.nodes[parent.at] = parent.Node
			}
		}
		shown = parent.at >= 0 && parent.open
	}
	line := branch{Node: n, at: -1, open: n.Kind == NodeHeading || b.filter == "" && b.open(n.Fold)}
	if b.filter != "" {
		if shown = strings.Contains(strings.ToLower(n.Text), b.filter); shown {
			for i := range b.above {
				b.show(&b.above[i])
			}
		}
	}
	if shown {
		b.put(&line)
	}
	b.above = append(b.above, line)
	return shown
}

// show opens a line above a match.
func (b *treeBuilder) show(line *branch) {
	if line.Kind != NodeHeading {
		line.open, line.Open = true, true
	}
	if line.at < 0 {
		b.put(line)
	} else {
		b.nodes[line.at] = line.Node
	}
}

func (b *treeBuilder) put(line *branch) {
	if b.full {
		return
	}
	if len(b.nodes) == maxRows {
		b.stop()
		return
	}
	line.at = len(b.nodes)
	b.nodes = append(b.nodes, line.Node)
}

// stop ends the list with a line that says so.
func (b *treeBuilder) stop() {
	b.full = true
	b.nodes = append(b.nodes[:min(len(b.nodes), maxRows-1)], Node{Kind: NodeHeading, Text: tooLong, Index: -1})
}
