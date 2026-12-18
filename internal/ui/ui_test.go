package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/skantuz/gosapp/internal/paths"
)

func TestAppHeadlessLayoutAllViews(t *testing.T) {
	dirs := paths.Under(t.TempDir())
	app, err := NewApp(Config{
		Dirs: dirs,
		Demo: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()

	// Wait briefly for demo backend to seed fixtures and emit initial events.
	time.Sleep(150 * time.Millisecond)

	var router input.Router
	var ops op.Ops

	renderFrame := func() layout.Dimensions {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Now:         time.Now(),
			Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(image.Pt(1120, 740)),
			Source:      router.Source(),
		}
		return app.Layout(gtx)
	}

	// 1. Connected chat list + conversation view
	dims := renderFrame()
	if dims.Size != image.Pt(1120, 740) {
		t.Fatalf("unexpected frame dims: %v", dims.Size)
	}
	// Trigger a second frame so loaded messages from selectChat render too.
	time.Sleep(80 * time.Millisecond)
	renderFrame()

	// 2. Render each modal dialog cleanly
	for _, dlg := range []dialogKind{dialogAccounts, dialogSettings, dialogNewChat, dialogExport, dialogChatInfo} {
		app.dialog = dlg
		renderFrame()
	}
	app.dialog = dialogNone

	// 3. Switch to demo account #2 (unlinked QR + phone pairing view)
	app.switchAccount("2")
	time.Sleep(80 * time.Millisecond)
	renderFrame()
	app.showPhonePair = true
	renderFrame()

	// 4. Switch theme palettes and re-render
	for _, name := range []string{"light", "nord", "gruvbox", "rosepine", "dark"} {
		app.setTheme(name)
		renderFrame()
	}
}
