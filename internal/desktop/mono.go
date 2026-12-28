package desktop

import (
	"bytes"
	_ "embed"
	"sync"

	"github.com/guigui-gui/guigui/textwidget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// The variable font of the JetBrains Mono release 2.304. Its licence is in
// packaging/notices/jetbrains-mono.
//
//go:embed JetBrainsMono.ttf
var monoFont []byte

// monoFamily returns the font for Pronto Hex.
var monoFamily = sync.OnceValue(func() *textwidget.FontFamily {
	source, err := text.NewGoTextFaceSource(bytes.NewReader(monoFont))
	if err != nil {
		panic(err) // The font is a part of the program.
	}
	return textwidget.NewFontFamily([]textwidget.FaceSourceEntry{{FaceSource: source}}, nil)
})
