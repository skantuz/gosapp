package main

import (
	"flag"
	"fmt"
	"os"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/skantuz/gosapp/internal/paths"
	"github.com/skantuz/gosapp/internal/ui"
)

func main() {
	demo := flag.Bool("demo", false, "Inicia con cuentas y chats de demostración sin vincular un teléfono")
	themeFlag := flag.String("theme", "", "Tema inicial: dark, light, nord, gruvbox, rosepine")
	dataDir := flag.String("data-dir", "", "Directorio raíz personalizado para configuración, estado y caché")
	flag.Parse()

	dirs, err := paths.Default(*dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error resolviendo directorios: %v\n", err)
		os.Exit(1)
	}

	go func() {
		w := new(app.Window)
		title := "Gosapp"
		if *demo {
			title = "Gosapp (Demo)"
		}
		w.Option(
			app.Title(title),
			app.Size(unit.Dp(1120), unit.Dp(740)),
			app.MinSize(unit.Dp(640), unit.Dp(480)),
		)

		application, err := ui.NewApp(ui.Config{
			Dirs:          dirs,
			Demo:          *demo,
			ThemeOverride: *themeFlag,
			Waker:         w.Invalidate,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error iniciando Gosapp: %v\n", err)
			os.Exit(1)
		}
		defer application.Shutdown()

		var ops op.Ops
		for {
			switch e := w.Event().(type) {
			case app.DestroyEvent:
				if e.Err != nil {
					fmt.Fprintf(os.Stderr, "ventana cerrada con error: %v\n", e.Err)
					os.Exit(1)
				}
				os.Exit(0)
			case app.FrameEvent:
				gtx := app.NewContext(&ops, e)
				application.Layout(gtx)
				e.Frame(gtx.Ops)
			}
		}
	}()

	app.Main()
}
