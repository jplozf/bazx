package main

// *********************************************************************************
//
// BBBBBBBBBBBBBBBBB                     ZZZZZZZZZZZZZZZZZZZXXXXXXX       XXXXXXX
// B::::::::::::::::B                    Z:::::::::::::::::ZX:::::X       X:::::X
// B::::::BBBBBB:::::B                   Z:::::::::::::::::ZX:::::X       X:::::X
// BB:::::B     B:::::B                  Z:::ZZZZZZZZ:::::Z X::::::X     X::::::X
//   B::::B     B:::::B  aaaaaaaaaaaaa   ZZZZZ     Z:::::Z  XXX:::::X   X:::::XXX
//   B::::B     B:::::B  a::::::::::::a          Z:::::Z       X:::::X X:::::X
//   B::::BBBBBB:::::B   aaaaaaaaa:::::a        Z:::::Z         X:::::X:::::X
//   B:::::::::::::BB             a::::a       Z:::::Z           X:::::::::X
//   B::::BBBBBB:::::B     aaaaaaa:::::a      Z:::::Z            X:::::::::X
//   B::::B     B:::::B  aa::::::::::::a     Z:::::Z            X:::::X:::::X
//   B::::B     B:::::B a::::aaaa::::::a    Z:::::Z            X:::::X X:::::X
//   B::::B     B:::::Ba::::a    a:::::a ZZZ:::::Z     ZZZZZXXX:::::X   X:::::XXX
// BB:::::BBBBBB::::::Ba::::a    a:::::a Z::::::ZZZZZZZZ:::ZX::::::X     X::::::X
// B:::::::::::::::::B a:::::aaaa::::::a Z:::::::::::::::::ZX:::::X       X:::::X
// B::::::::::::::::B   a::::::::::aa:::aZ:::::::::::::::::ZX:::::X       X:::::X
// BBBBBBBBBBBBBBBBB     aaaaaaaaaa  aaaaZZZZZZZZZZZZZZZZZZZXXXXXXX       XXXXXXX
//
// *********************************************************************************

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
    _ "embed"
    
	"bazx/version"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
)

//go:embed bazx.png
var iconData []byte

var appIcon = fyne.NewStaticResource("bazx.png", iconData)

// *********************************************************************************
// main()
// *********************************************************************************
func main() {
	myApp := app.NewWithID(APP_ID)
	myApp.Settings().SetTheme(&RetroLCDTheme{})
	w := myApp.NewWindow(APP_NAME + " v" + version.GetBuildInfo())
	w.SetIcon(appIcon)
    hc := &HandheldComputer{window: w}
    w.SetContent(hc.buildUI())
    width := lcdWindowWidth()
    if mw := w.Content().MinSize().Width; mw > width { // le clavier ne doit pas être comprimé
    	width = mw
    }
    w.Resize(fyne.NewSize(width, w.Content().MinSize().Height))
    w.SetFixedSize(true)
    w.SetOnClosed(func() { hc.saveMemory() })
	hc.interpreter = NewInterpreter(hc.PrintToScreen)
	hc.interpreter.SetInputFunc(hc.readInput)
	hc.interpreter.SetClearFunc(hc.ClearScreen)
	hc.interpreter.SetBeepFunc(playBeep)
	hc.interpreter.SetDefKeyFunc(hc.SetFKey)
	hc.interpreter.SetOffFunc(hc.PowerOff)
	hc.interpreter.SetVersionFunc(func() string {
		return "v" + version.GetBuildInfo()
	})
	hc.interpreter.SetKeyFunc(hc.popKey)
	hc.interpreter.SetAtFunc(hc.PutText)
	hc.interpreter.SetEditFunc(hc.SetInput)
	hc.mapMemory()

	hc.initDisplay()
	hc.restoreMemory()	
	hc.startAutoOff()

	// Physical keyboard: same path as the on-screen keys
	w.Canvas().SetOnTypedRune(func(r rune) {
		hc.handleInput(string(r))
	})

	w.Canvas().SetOnTypedKey(func(k *fyne.KeyEvent) {
		switch k.Name {
		case fyne.KeyReturn, fyne.KeyEnter:
			hc.handleInput("EXE")
		case fyne.KeyBackspace:
			hc.handleInput("CLR")
		case fyne.KeyDelete:
			hc.handleInput("DEL")
		case fyne.KeyEscape:
			hc.handleInput("BRK")
		case fyne.KeyLeft:
			hc.handleInput("◄")
		case fyne.KeyRight:
			hc.handleInput("►")
		case fyne.KeyUp:
			hc.handleInput("▲")
		case fyne.KeyDown:
			hc.handleInput("▼")
		case fyne.KeyHome:
			hc.handleInput("HOME")
		case fyne.KeyEnd:
			hc.handleInput("END")
		case fyne.KeyPageUp:
			hc.handleInput("PGUP")
		case fyne.KeyPageDown:
			hc.handleInput("PGDN")
		case fyne.KeyF1:
			hc.handleInput("F1")
		case fyne.KeyF2:
			hc.handleInput("F2")
		case fyne.KeyF3:
			hc.handleInput("F3")
		case fyne.KeyF4:
			hc.handleInput("F4")
		case fyne.KeyF5:
			hc.handleInput("F5")
		case fyne.KeyF6:
			hc.handleInput("F6")			
		}
	})

	w.ShowAndRun()
}