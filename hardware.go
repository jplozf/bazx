package main

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
	"bazx/version"
	"strings"
	"sync"
	"math"
	"unicode/utf8"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// *********************************************************************************
// CONSTANTS
// *********************************************************************************
const (
	displayRows   = 5
	displayCols   = 80
	maxInputLen   = 128 // the input line scrolls horizontally on the LCD
	maxHistory    = 500 // scrollback lines
	maxCmdHistory = 50
	defaultPrompt = "> "
)

// On-screen SHIFT layer (physical keyboard types these characters directly)
var shiftMap = map[string]string{
	"1": "!", "2": "\"", "3": "#", "4": "&", "5": "%", "7": "'", "8": "(", "9": ")", "0": "@",
	",": "<", ".": ">", "=": "^", ";": "?", ":": "|", "/": "\\", "-": "_",
}

// shiftLabel : ce qu'affiche une touche quand SHIFT est actif
func shiftLabel(base string) string {
	if m, ok := shiftMap[base]; ok {
		return m
	}
	return strings.ToLower(base) // lettres ; sans effet sur les autres
}

type keyDef struct {
	btn  *widget.Button
	base string
}

// Reverse video for the cursor cell
var cursorStyle = &widget.CustomTextGridStyle{FGColor: ColorLCDGreen, BGColor: ColorLCDText}

// *********************************************************************************
// TYPES
// *********************************************************************************
type inputResult struct {
	text  string
	abort bool
}

type HandheldComputer struct {
	window      fyne.Window
	screenText  *widget.TextGrid
	interpreter *Interpreter

	mu      sync.Mutex // protects everything below (the BASIC runs in its own goroutine)
	history []string   // wrapped output lines (scrollback)
	scroll  int        // 0 = live, n = n lines back
	input   []rune
	cursor  int
	prompt  string
	shift   bool
	busy    bool             // a BASIC command / program is running
	inCh    chan inputResult // non-nil while INPUT (or -MORE-) waits for a line
	cmdHist []string
	cmdPos  int
	
	keys        []keyDef       // touches dont l'étiquette change avec SHIFT
    shiftBtn    *widget.Button
    labelsShift bool           // état SHIFT actuellement affiché sur le clavier
}

// Marge supplémentaire en pixels : à ajuster si le texte est coupé à droite
// (valeur positive) ou s'il reste un vide (valeur négative).
const lcdMargin float32 = 0

// lcdWindowWidth donne la largeur de fenêtre pour afficher exactement
// displayCols colonnes dans la police monospace du thème.
func lcdWindowWidth() float32 {
	cw := fyne.MeasureText("M", theme.TextSize(), fyne.TextStyle{Monospace: true}).Width
	return float32(math.Ceil(float64(cw*displayCols + 4*theme.Padding() + lcdMargin)))
}

// *********************************************************************************
// Screen model
// *********************************************************************************

// wrapLine cuts a message into rows of displayCols characters
func wrapLine(msg string) []string {
	r := []rune(msg)
	var out []string
	for len(r) > displayCols {
		out = append(out, string(r[:displayCols]))
		r = r[displayCols:]
	}
	return append(out, string(r))
}

// pushLocked appends output to the scrollback (h.mu must be held)
func (h *HandheldComputer) pushLocked(msg string) {
	for _, seg := range strings.Split(msg, "\n") {
		h.history = append(h.history, wrapLine(seg)...)
	}
	if over := len(h.history) - maxHistory; over > 0 {
		h.history = h.history[over:]
	}
	h.scroll = 0
}

func makeCells(text string, cursorCol int) []widget.TextGridCell {
	r := []rune(text)
	cells := make([]widget.TextGridCell, displayCols)
	for i := range cells {
		cells[i].Rune = ' '
		if i < len(r) {
			cells[i].Rune = r[i]
		}
		if i == cursorCol {
			cells[i].Style = cursorStyle
		}
	}
	return cells
}

// refreshLocked redraws the 5 LCD rows (h.mu must be held):
// rows 0-3 = output (scrollable), row 4 = prompt + input line with cursor.
// The rows are computed here, then applied in the Fyne UI thread (fyne.Do),
// because the BASIC runs in its own goroutine.
func (h *HandheldComputer) refreshLocked() {
	if h.screenText == nil {
		return
	}
	outRows := displayRows - 1
	rows := make([]widget.TextGridRow, displayRows)

	end := len(h.history) - h.scroll
	for r := 0; r < outRows; r++ {
		line := ""
		if idx := end - outRows + r; idx >= 0 && idx < len(h.history) {
			line = h.history[idx]
		}
		rows[r] = widget.TextGridRow{Cells: makeCells(line, -1)}
	}

	full := []rune(h.prompt + string(h.input))
	cpos := utf8.RuneCountInString(h.prompt) + h.cursor
	start := 0
	if cpos >= displayCols { // horizontal scroll so the cursor stays visible
		start = cpos - displayCols + 1
	}
	cells := makeCells(string(full[start:]), cpos-start)
	if h.shift {
		cells[displayCols-1] = widget.TextGridCell{Rune: 'S', Style: cursorStyle}
	}
	rows[outRows] = widget.TextGridRow{Cells: cells}

    shift := h.shift
    relabel := shift != h.labelsShift
    h.labelsShift = shift
    keys, sb := h.keys, h.shiftBtn
    
	grid := h.screenText
	fyne.Do(func() {
		for r, row := range rows {
			grid.SetRow(r, row)
		}
		grid.Refresh()
		if relabel {
        	for _, k := range keys {
        		if shift {
        			k.btn.SetText(shiftLabel(k.base))
        		} else {
        			k.btn.SetText(k.base)
        		}
        	}
        	if sb != nil {
        		if shift {
        			sb.Importance = widget.HighImportance
        		} else {
        			sb.Importance = widget.MediumImportance
        		}
        		sb.Refresh()
        	}
        }
	})
}

func (h *HandheldComputer) refreshScreen() {
	h.mu.Lock()
	h.refreshLocked()
	h.mu.Unlock()
}

// *********************************************************************************
// initDisplay()
// *********************************************************************************
func (h *HandheldComputer) initDisplay() {
	h.mu.Lock()
	h.prompt = defaultPrompt
	h.history = []string{APP_NAME + " v" + version.GetBuildInfo(), "READY"}
	h.refreshLocked()
	h.mu.Unlock()
}

// *********************************************************************************
// PrintToScreen() : called by the interpreter, one call = one logical line
// (long lines are wrapped on several LCD rows)
// *********************************************************************************
func (h *HandheldComputer) PrintToScreen(msg string) {
	h.mu.Lock()
	h.pushLocked(msg)
	h.refreshLocked()
	h.mu.Unlock()
}

// ClearScreen : BASIC "CLS"
func (h *HandheldComputer) ClearScreen() {
	h.mu.Lock()
	h.history = nil
	h.scroll = 0
	h.refreshLocked()
	h.mu.Unlock()
}

// *********************************************************************************
// readInput() : blocking line input for the interpreter (INPUT, LIST -MORE-)
// *********************************************************************************
func (h *HandheldComputer) readInput(prompt string) (string, bool) {
	ch := make(chan inputResult, 1)
	h.mu.Lock()
	if h.interpreter.brk.Load() {
		h.mu.Unlock()
		return "", false
	}
	h.inCh = ch
	h.prompt = prompt
	h.input, h.cursor = nil, 0
	h.refreshLocked()
	h.mu.Unlock()

	res := <-ch
	return res.text, !res.abort
}

// *********************************************************************************
// handleInput() : on-screen keys and physical keyboard
// *********************************************************************************
func (h *HandheldComputer) handleInput(key string) {
	switch key {
	case "EXE":
		h.handleEXE()
		return
	case "RUN":
		h.command("RUN")
		return
	case "PRO":
		h.command("LIST")
		return
	case "BRK":
		h.handleBreak()
		return
	case "OFF":
		h.window.Close()
		return
	case "MODE":
		return // reserved
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	switch key {
	case "CLR": // backspace
		if h.cursor > 0 {
			h.input = append(h.input[:h.cursor-1], h.input[h.cursor:]...)
			h.cursor--
		}
	case "DEL":
		if h.cursor < len(h.input) {
			h.input = append(h.input[:h.cursor], h.input[h.cursor+1:]...)
		}
	case "SHIFT":
		h.shift = !h.shift
	case "SPACE":
		h.insertLocked(" ")
	case "◄":
		if h.cursor > 0 {
			h.cursor--
		}
	case "►":
		if h.cursor < len(h.input) {
			h.cursor++
		}
	case "HOME":
		h.cursor = 0
	case "END":
		h.cursor = len(h.input)
	case "▲":
		h.recallLocked(-1)
	case "▼":
		h.recallLocked(+1)
	case "PGUP":
		h.scroll = clampInt(h.scroll+displayRows-1, 0, maxInt(len(h.history)-(displayRows-1), 0))
	case "PGDN":
		h.scroll = clampInt(h.scroll-(displayRows-1), 0, len(h.history))
    default:
    	if utf8.RuneCountInString(key) == 1 {
    		h.insertLocked(key)
    	}
	}
	h.refreshLocked()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (h *HandheldComputer) insertLocked(s string) {
	if h.shift {
		if m, ok := shiftMap[s]; ok {
			s = m
		} else {
			s = strings.ToLower(s)
		}
		h.shift = false
	} else {
		s = strings.ToUpper(s)
	}
	rs := []rune(s)
	if len(h.input)+len(rs) > maxInputLen {
		return
	}
	tail := append([]rune{}, h.input[h.cursor:]...)
	h.input = append(append(h.input[:h.cursor], rs...), tail...)
	h.cursor += len(rs)
	h.scroll = 0
}

// recallLocked browses the command history (UP / DOWN)
func (h *HandheldComputer) recallLocked(dir int) {
	if len(h.cmdHist) == 0 {
		return
	}
	h.cmdPos += dir
	if h.cmdPos < 0 {
		h.cmdPos = 0
	}
	if h.cmdPos >= len(h.cmdHist) {
		h.cmdPos = len(h.cmdHist)
		h.input, h.cursor = nil, 0
		return
	}
	h.input = []rune(h.cmdHist[h.cmdPos])
	h.cursor = len(h.input)
}

// *********************************************************************************
// handleEXE()
// *********************************************************************************
func (h *HandheldComputer) handleEXE() {
	h.mu.Lock()
	// 1) the interpreter is waiting for a line (INPUT / -MORE-)
	if ch := h.inCh; ch != nil {
		text := strings.TrimSpace(string(h.input))
		if !strings.HasPrefix(h.prompt, "-MORE-") {
			h.pushLocked(h.prompt + text)
		}
		h.inCh = nil
		h.prompt = defaultPrompt
		h.input, h.cursor = nil, 0
		h.refreshLocked()
		h.mu.Unlock()
		ch <- inputResult{text: text}
		return
	}
	// 2) a program is running: keep what is typed
	if h.busy {
		h.mu.Unlock()
		return
	}
	// 3) normal command
	text := strings.TrimSpace(string(h.input))
	h.input, h.cursor = nil, 0
	h.mu.Unlock()
	h.command(text)
}

// command echoes the text and runs it in a goroutine (so BRK / INPUT work)
func (h *HandheldComputer) command(text string) {
	if text == "" {
		return
	}
	h.mu.Lock()
	if h.busy || h.inCh != nil {
		h.mu.Unlock()
		return
	}
	h.busy = true
	h.pushLocked(defaultPrompt + text)
	if n := len(h.cmdHist); n == 0 || h.cmdHist[n-1] != text {
		h.cmdHist = append(h.cmdHist, text)
		if len(h.cmdHist) > maxCmdHistory {
			h.cmdHist = h.cmdHist[1:]
		}
	}
	h.cmdPos = len(h.cmdHist)
	h.refreshLocked()
	h.mu.Unlock()

	go func() {
		h.interpreter.ProcessLine(text)
		h.mu.Lock()
		h.busy = false
		h.refreshLocked()
		h.mu.Unlock()
	}()
}

// handleBreak : BRK key (stops the program, aborts a pending INPUT)
func (h *HandheldComputer) handleBreak() {
	h.interpreter.Break()
	h.mu.Lock()
	ch := h.inCh
	if ch != nil {
		h.inCh = nil
		h.prompt = defaultPrompt
		h.input, h.cursor = nil, 0
		h.refreshLocked()
	}
	h.mu.Unlock()
	if ch != nil {
		ch <- inputResult{abort: true}
	}
}

// *********************************************************************************
// buildUI()
// *********************************************************************************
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
	// bezelLabel := widget.NewLabelWithStyle(APP_NAME, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	// topSection := container.NewVBox(bezelLabel, lcdContainer)
	topSection := container.NewVBox(lcdContainer)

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

// *********************************************************************************
// buildKeyboard()
// *********************************************************************************
func (h *HandheldComputer) buildKeyboard() fyne.CanvasObject {
	btn := func(label string) *widget.Button {
		return widget.NewButton(label, func() { h.handleInput(label) })
	}

    key := func(label string) *widget.Button {
    	b := btn(label)
    	h.keys = append(h.keys, keyDef{b, label})
    	return b
    }
    
	// 1. Function / System Control Row
	funcRow := container.NewGridWithColumns(6,
		btn("RUN"), btn("PRO"), btn("BRK"), btn("CLR"), btn("MODE"), btn("OFF"),
	)

	// 2. Numeric Keypad + Basic Math
	numPad := container.NewGridWithColumns(4,
		key("7"), key("8"), key("9"), key("/"),
		key("4"), key("5"), key("6"), key("*"),
		key("1"), key("2"), key("3"), key("-"),
		key("0"), key("."), key("="), key("+"),
	)	

	// 3. QWERTY Alpha Layout
	r1 := []string{"Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"}
	r2 := []string{"A", "S", "D", "F", "G", "H", "J", "K", "L", ";"}
	r3 := []string{"Z", "X", "C", "V", "B", "N", "M", ",", "$", ":"}

	makeRow := func(keys []string) *fyne.Container {
		grid := container.NewGridWithColumns(len(keys))
		for _, k := range keys {
			grid.Add(btn(k))
		}
		return grid
	}

	// 4. Bottom Control Row (Space, Arrows, Symbols, EXE)
    h.shiftBtn = btn("SHIFT")
    bottomRow := container.NewGridWithColumns(7,
    	h.shiftBtn, btn("SPACE"), btn("▲"), btn("▼"), btn("◄"), btn("►"), btn("EXE"),
    )

	qwertyBox := container.NewVBox(
		makeRow(r1),
		makeRow(r2),
		makeRow(r3),
		bottomRow,
	)

	// Split Main Keyboard vs NumPad
	mainKeys := container.NewHSplit(qwertyBox, numPad)
	mainKeys.SetOffset(0.70) // 70% QWERTY, 30% NumPad

	return container.NewVBox(
		funcRow,
		widget.NewSeparator(),
		mainKeys,
	)
}

