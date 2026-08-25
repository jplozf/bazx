package main

import (
	"bazx/version"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	displayRows = 5
	displayCols = 32
)

type HandheldComputer struct {
	window      fyne.Window
	screenText  *widget.TextGrid
	buffer      [5]string
	inputLine   string
	interpreter *Interpreter
}

func (h *HandheldComputer) handleInput(key string) {
	switch key {
	case "EXE":
		h.handleEXE()
		return
	case "CLR":
		if len(h.inputLine) > 0 {
			h.inputLine = h.inputLine[:len(h.inputLine)-1]
		}
	default:
		// Append alphanumeric/symbol characters
		if len(key) == 1 && len(h.inputLine) < 28 {
			h.inputLine += strings.ToUpper(key)
		}
	}
	h.refreshScreen()
}

func (h *HandheldComputer) initDisplay() {
	h.buffer[0] = "READY"
	h.buffer[1] = "> RUN"
	h.buffer[2] = "BaZX v" + version.GetBuildInfo()
	h.buffer[3] = "3071 BYTES FREE"
	h.buffer[4] = "█"
	h.refreshScreen()
}

func (h *HandheldComputer) refreshScreen() {
	h.buffer[4] = "> " + h.inputLine + "█"
	for r := 0; r < 5; r++ {
		line := h.buffer[r]
		if len(line) < 32 {
			line += strings.Repeat(" ", 32-len(line))
		}
		h.screenText.SetRow(r, widget.TextGridRow{Cells: createGridRow(line)})
	}
}

func createGridRow(text string) []widget.TextGridCell {
	cells := make([]widget.TextGridCell, len(text))
	for i, r := range text {
		cells[i] = widget.TextGridCell{Rune: r}
	}
	return cells
}

func (h *HandheldComputer) buildUI() fyne.CanvasObject {
	// --- LCD DISPLAY SECTION ---
	h.screenText = widget.NewTextGrid()
	h.screenText.SetText(" \n \n \n \n ") // Reserve 5 lines

	// Classic greenish LCD background overlay
	lcdBg := canvas.NewRectangle(theme.Color(theme.ColorNameDisabled))
	lcdContainer := container.NewStack(
		lcdBg,
		container.NewPadded(h.screenText),
	)

	// Top bezel with branding aesthetic
	bezelLabel := widget.NewLabelWithStyle("BaZX", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	topSection := container.NewVBox(bezelLabel, lcdContainer)

	// --- KEYBOARD SECTION ---
	keyboard := h.buildKeyboard()

	// Overall chassis layout
	chassis := container.NewBorder(
		topSection,
		nil, nil, nil,
		container.NewPadded(keyboard),
	)

	return container.NewPadded(chassis)
}

func (h *HandheldComputer) buildKeyboard() fyne.CanvasObject {
	// 1. Function / System Control Row
	funcRow := container.NewGridWithColumns(6,
		widget.NewButton("RUN", func() { h.handleInput("RUN") }),
		widget.NewButton("PRO", func() { h.handleInput("PRO") }),
		widget.NewButton("BRK", func() { h.handleInput("BRK") }),
		widget.NewButton("CLR", func() { h.handleInput("CLR") }),
		widget.NewButton("MODE", func() { h.handleInput("MODE") }),
		widget.NewButton("OFF", func() { h.handleInput("OFF") }),
	)

	// 2. Numeric Keypad + Basic Math
	numPad := container.NewGridWithColumns(4,
		widget.NewButton("7", func() { h.handleInput("7") }), widget.NewButton("8", func() { h.handleInput("8") }), widget.NewButton("9", func() { h.handleInput("9") }), widget.NewButton("/", func() { h.handleInput("/") }),
		widget.NewButton("4", func() { h.handleInput("4") }), widget.NewButton("5", func() { h.handleInput("5") }), widget.NewButton("6", func() { h.handleInput("6") }), widget.NewButton("*", func() { h.handleInput("*") }),
		widget.NewButton("1", func() { h.handleInput("1") }), widget.NewButton("2", func() { h.handleInput("2") }), widget.NewButton("3", func() { h.handleInput("3") }), widget.NewButton("-", func() { h.handleInput("-") }),
		widget.NewButton("0", func() { h.handleInput("0") }), widget.NewButton(".", func() { h.handleInput(".") }), widget.NewButton("=", func() { h.handleInput("=") }), widget.NewButton("+", func() { h.handleInput("+") }))

	// 3. QWERTY Alpha Layout
	r1 := []string{"Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"}
	r2 := []string{"A", "S", "D", "F", "G", "H", "J", "K", "L", ";"}
	r3 := []string{"Z", "X", "C", "V", "B", "N", "M", ",", "$", ":"}

	makeRow := func(keys []string) *fyne.Container {
		grid := container.NewGridWithColumns(len(keys))
		for _, k := range keys {
			key := k
			grid.Add(widget.NewButton(key, func() { h.handleInput(key) }))
		}
		return grid
	}

	// 4. Bottom Control Row (Space, Arrows, Symbols, EXE)
	bottomRow := container.NewGridWithColumns(6,
		widget.NewButton("SHIFT", func() { h.handleInput("SHIFT") }),
		widget.NewButton("SPACE", func() { h.handleInput("SPACE") }),
		widget.NewButton("▲", func() { h.handleInput("▲") }),
		widget.NewButton("▼", func() { h.handleInput("▼") }),
		widget.NewButton("◄", func() { h.handleInput("◄") }),
		widget.NewButton("EXE", func() { h.handleInput("EXE") }),
	)

	qwertyBox := container.NewVBox(
		makeRow(r1),
		makeRow(r2),
		makeRow(r3),
		bottomRow,
	)

	// Split Main Keyboard vs NumPad
	mainKeys := container.NewHSplit(
		qwertyBox,
		numPad,
	)
	mainKeys.SetOffset(0.70) // 70% QWERTY, 30% NumPad

	return container.NewVBox(
		funcRow,
		widget.NewSeparator(),
		mainKeys,
	)
}

func (h *HandheldComputer) PrintToScreen(msg string) {
	// Shift LCD display lines upward
	for i := 0; i < 4; i++ {
		h.buffer[i] = h.buffer[i+1]
	}
	h.buffer[4] = msg
	h.refreshScreen()
}

func (h *HandheldComputer) handleEXE() {
	fmt.Println("Executing command:", h.inputLine)
	currentCmd := h.inputLine
	h.PrintToScreen("> " + currentCmd)
	h.inputLine = ""

	// Pass the statement directly to the BASIC engine
	h.interpreter.ProcessLine(currentCmd)
}
