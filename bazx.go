package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

func main() {
	myApp := app.NewWithID("fr.ozf.bazx")
	myApp.Settings().SetTheme(&RetroLCDTheme{})
	w := myApp.NewWindow("Go Pocket BASIC")
	w.Resize(fyne.NewSize(720, 480))
	hc := &HandheldComputer{window: w}
	w.SetContent(hc.buildUI())
	hc.interpreter = NewInterpreter(hc.PrintToScreen)

	hc.initDisplay()

	w.Canvas().SetOnTypedRune(func(r rune) {
		hc.inputLine += string(r)
		hc.refreshScreen()
	})

	w.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		switch k.Name {
		case fyne.KeyReturn, fyne.KeyEnter:
			hc.handleInput("EXE")
		case fyne.KeyBackspace:
			hc.handleInput("CLR")
		case fyne.KeyLeft:
			hc.handleInput("◄")
		case fyne.KeyRight:
			hc.handleInput("►")
		case fyne.KeyUp:
			hc.handleInput("▲")
		case fyne.KeyDown:
			hc.handleInput("▼")
		}
	})

	hc.refreshScreen()
	w.ShowAndRun()
}
