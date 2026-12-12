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
	"image/color"
	"time"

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
	fkeyEnter     = "_"
)

// Pseudo-adresse de la zone écran : displayRows x displayCols octets
const screenBase = 16384
// Premier octet des paramètres : juste après la zone écran
const paramBase = screenBase + displayRows*displayCols
// LCD_ONLY_FLAG : après 6 octets de couleurs et 2 octets RUN_DELAY
const lcdOnlyAddr = paramBase + 8
// ANS : 8 octets (float64), après LCD_ONLY_FLAG
const ansAddr = lcdOnlyAddr + 1

// Octets système : après les 8 octets de ANS (16793 à 16800)
const kbdBeepAddr = ansAddr + 8 // 16801

const (
	sysKbdBeep = iota // index dans h.sys
	sysAutoOff
	sysAutoLo
	sysAutoHi
)

// Bip des touches
const (
	kbdBeepFreq = 1800 // Hz
	kbdBeepMs   = 15   // ms
)

func defaultSys() [4]byte { return [4]byte{0, 0, 600 & 0xFF, 600 >> 8} }

// Style du texte de l'afficheur (remplacé quand FG_x change, sous h.mu)
var lcdFG = &widget.CustomTextGridStyle{FGColor: ColorLCDText}

func defaultLCD() [6]byte {
	return [6]byte{
		ColorLCDGreen.R, ColorLCDGreen.G, ColorLCDGreen.B,
		ColorLCDText.R, ColorLCDText.G, ColorLCDText.B,
	}
}

// On-screen SHIFT layer (physical keyboard types these characters directly)
var shiftMap = map[string]string{
	"/": "?", "*": "^", "-": "_", "+": "@", "=": "'",
	"(": "<", ")": ">",
	"F1": "!", "F2": "\"", "F3": "#", "F4": "$", "F5": "%", "F6": "&",
}

// SHIFT + flèche = fonctions d'édition
var shiftArrow = map[string]string{"▲": "PGUP", "▼": "PGDN", "◄": "CLR", "►": "END"}

// Touches du haut : texte inséré sans SHIFT (à redéfinir ici)
var defaultFKeys = [6]string{"PRINT ", "INPUT ", "GOTO ", "IF ", "THEN ", "LIST_"}

type keyDef struct {
	btn           *widget.Button
	base, shifted string // étiquettes sans / avec SHIFT
}

// keyTheme : thème local qui ne change que la couleur des touches
type keyTheme struct {
	fyne.Theme
	button color.Color
}


// MapMemory : déclare la zone écran dans la mémoire du BASIC (appelée par main)
func (h *HandheldComputer) mapMemory() {
	h.interpreter.MapMemory(screenBase, displayRows*displayCols, h.peekScreen, h.pokeScreen)
	h.interpreter.MapMemory(paramBase, len(h.lcd), h.readParam, h.writeParam)
	h.interpreter.OnReset(h.resetParams) // BASIC "RESET"
	h.interpreter.MapMemory(paramBase+len(h.lcd), 2, h.interpreter.ReadRunDelay, h.interpreter.WriteRunDelay)
	h.interpreter.OnReset(h.interpreter.ResetRunDelay) // RESET remet aussi la vitesse maximale
	h.interpreter.MapMemory(lcdOnlyAddr, 1, h.readLCDOnly, h.writeLCDOnly)
	h.interpreter.OnReset(h.resetLCDOnly) // RESET réaffiche le clavier
	h.interpreter.MapMemory(ansAddr, 8, h.interpreter.ReadAns, h.interpreter.WriteAns)
	h.interpreter.OnReset(h.interpreter.ResetAns) // RESET remet ANS à 0
	h.interpreter.MapMemory(kbdBeepAddr, len(h.sys), h.readSys, h.writeSys)
	h.interpreter.OnReset(h.resetSys)
}

func (h *HandheldComputer) readParam(off int) byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lcd[off]
}

func (h *HandheldComputer) writeParam(off int, v byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lcd[off] = v
	h.applyColorsLocked()
}

// resetParams : BASIC "RESET" -> toutes les valeurs initiales
func (h *HandheldComputer) resetParams() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lcd = defaultLCD()
	h.applyColorsLocked()
}

// applyColorsLocked applique les couleurs : fond, texte et curseur (vidéo inversée)
func (h *HandheldComputer) applyColorsLocked() {
	bg := color.NRGBA{R: h.lcd[0], G: h.lcd[1], B: h.lcd[2], A: 0xFF}
	fg := color.NRGBA{R: h.lcd[3], G: h.lcd[4], B: h.lcd[5], A: 0xFF}
	lcdFG = &widget.CustomTextGridStyle{FGColor: fg}
	cursorStyle = &widget.CustomTextGridStyle{FGColor: bg, BGColor: fg}
	if rect := h.lcdBg; rect != nil {
		fyne.Do(func() {
			rect.FillColor = bg
			rect.Refresh()
		})
	}
	h.refreshLocked()
}

// historyRowLocked : texte de la ligne de sortie r (0..3) actuellement affichée
func (h *HandheldComputer) historyRowLocked(r int) string {
	idx := len(h.history) - h.scroll - (displayRows - 1) + r
	if idx >= 0 && idx < len(h.history) {
		return h.history[idx]
	}
	return ""
}

// inputViewLocked : ligne de saisie complète, début visible et longueur du prompt
func (h *HandheldComputer) inputViewLocked() (full []rune, start, promptLen int) {
	full = []rune(h.prompt + string(h.input))
	promptLen = utf8.RuneCountInString(h.prompt)
	if cpos := promptLen + h.cursor; cpos >= displayCols {
		start = cpos - displayCols + 1
	}
	return
}

func runeToByte(r rune) byte {
	if r < 256 {
		return byte(r)
	}
	return '?'
}

// peekScreen : octet à la position off (= ligne*displayCols + colonne)
func (h *HandheldComputer) peekScreen(off int) byte {
	r, c := off/displayCols, off%displayCols
	h.mu.Lock()
	defer h.mu.Unlock()

	var line []rune
	if r < displayRows-1 {
		line = []rune(h.historyRowLocked(r))
	} else if full, start, _ := h.inputViewLocked(); start <= len(full) {
		line = full[start:]
	}
	if c < len(line) {
		return runeToByte(line[c])
	}
	return ' '
}

// pokeScreen : octet à la position off (zone mémoire de l'écran)
func (h *HandheldComputer) pokeScreen(off int, v byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pokeCellLocked(off, rune(v))
	h.refreshLocked()
}

// pokeCellLocked : écrit un caractère à la position off (h.mu tenu, sans redessin)
func (h *HandheldComputer) pokeCellLocked(off int, v rune) {
	r, c := off/displayCols, off%displayCols
	if r < displayRows-1 { // lignes de sortie : modifie l'historique
		idx := len(h.history) - h.scroll - (displayRows - 1) + r
		if idx < 0 {
			h.history = append(make([]string, -idx), h.history...)
			idx = 0
		}
		line := []rune(h.history[idx])
		if v == ' ' && c >= len(line) {
			return
		}
		for len(line) <= c {
			line = append(line, ' ')
		}
		line[c] = v
		h.history[idx] = string(line)
		return
	}
	// ligne de saisie : modifie le texte en cours de frappe (pas le prompt)
	_, start, promptLen := h.inputViewLocked()
	i := start + c - promptLen
	if i < 0 {
		return
	}
	if v == ' ' && i >= len(h.input) {
		return
	}
	for len(h.input) <= i {
		if len(h.input) >= maxInputLen {
			return
		}
		h.input = append(h.input, ' ')
	}
	h.input[i] = v
}

// PutText : BASIC "AT x,y" suivi d'un PRINT
func (h *HandheldComputer) PutText(x, y int, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, r := range []rune(text) {
		if x+i >= displayCols {
			break // le texte est coupé en fin de ligne, sans retour à la ligne
		}
		h.pokeCellLocked(y*displayCols+x+i, r)
	}
	h.refreshLocked()
}

func (t *keyTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	if name == theme.ColorNameButton {
		return t.button
	}
	return t.Theme.Color(name, variant)
}

// splitLayout : clavier alphabétique | espace | trait | espace | pavé numérique
type splitLayout struct {
	ratio float32 // part de la largeur donnée à gauche
	gap   float32 // espace de chaque côté du trait
}

func (l *splitLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	a, s, b := objs[0].MinSize(), objs[1].MinSize(), objs[2].MinSize()
	h := a.Height
	if b.Height > h {
		h = b.Height
	}
	return fyne.NewSize(a.Width+s.Width+b.Width+2*l.gap, h)
}

func (l *splitLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	sepW := objs[1].MinSize().Width
	avail := size.Width - sepW - 2*l.gap
	left := avail * l.ratio
	right := avail - left

	objs[0].Move(fyne.NewPos(0, 0))
	objs[0].Resize(fyne.NewSize(left, size.Height))

	objs[1].Move(fyne.NewPos(left+l.gap, 0))
	objs[1].Resize(fyne.NewSize(sepW, size.Height))

	objs[2].Move(fyne.NewPos(left+l.gap+sepW+l.gap, 0))
	objs[2].Resize(fyne.NewSize(right, size.Height))
}

func shiftLabel(base string) string {
	if base == "SPACE" {
		base = " "
	}
	if m, ok := shiftMap[base]; ok {
		return m
	}
	if m, ok := shiftArrow[base]; ok {
		return m
	}
	if utf8.RuneCountInString(base) == 1 {
		return strings.ToLower(base)
	}
	return base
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
	
	fkeys 	[6]string
	fkeyIdx [6]int // position des touches du haut dans h.keys
	keys        []keyDef       // touches dont l'étiquette change avec SHIFT
    shiftBtn    *widget.Button
    labelsShift bool           // état SHIFT actuellement affiché sur le clavier
    
    lcdBg *canvas.Rectangle // fond de l'afficheur
	lcd   [6]byte           // BG_R, BG_G, BG_B, FG_R, FG_G, FG_B
	kbBox   *fyne.Container // zone du clavier (masquée par LCD_ONLY_FLAG)
	lcdOnly byte            // valeur de LCD_ONLY_FLAG
	noRefresh bool // suspend les redessins pendant la restauration de la mémoire
	sys     [4]byte   // KBD_BEEP_FLAG, AUTO_OFF_FLAG, AUTO_OFF_LO, AUTO_OFF_HI
	lastAct time.Time // dernière activité (touche ou fin de commande)
	keyBuf []string // touches en attente pour INKEY$ (32 au maximum)
	running bool // programme ou commande long en cours : affiche l'indicateur X
	runID   int  // identifie la commande en cours (pour le minuteur de l'indicateur)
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
			if r[i] < 32 || (r[i] >= 127 && r[i] < 160) {
				cells[i].Rune = ' ' // code de contrôle : affiché vide, conservé en mémoire
			}
		}
		cells[i].Style = lcdFG
		if i == cursorCol {
			cells[i].Style = cursorStyle
		}
	}
	return cells
}

// pressCmd : touche à l'écran qui devient une commande avec SHIFT
func (h *HandheldComputer) pressCmd(label, cmd string) {
	h.mu.Lock()
	shifted := h.shift
	if shifted {
		h.shift = false
		h.refreshLocked() // rétablit les étiquettes du clavier
	}
	h.mu.Unlock()

	if shifted {
		h.handleInput(cmd)
	} else {
		h.handleInput(label)
	}
}

// refreshLocked redraws the 5 LCD rows (h.mu must be held):
// rows 0-3 = output (scrollable), row 4 = prompt + input line with cursor.
// The rows are computed here, then applied in the Fyne UI thread (fyne.Do),
// because the BASIC runs in its own goroutine.
func (h *HandheldComputer) refreshLocked() {
	if h.screenText == nil || h.noRefresh {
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
	if h.running {
		cells[displayCols-2] = widget.TextGridCell{Rune: 'X', Style: cursorStyle}
	}
	rows[outRows] = widget.TextGridRow{Cells: cells}

    shift := h.shift
    relabel := shift != h.labelsShift
    h.labelsShift = shift
	keys, sb := append([]keyDef(nil), h.keys...), h.shiftBtn
    
	grid := h.screenText
	fyne.Do(func() {
		for r, row := range rows {
			grid.SetRow(r, row)
		}
		grid.Refresh()
		if relabel {
			for _, k := range keys {
				if shift {
					k.btn.SetText(k.shifted)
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
	h.keyActivity()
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
		h.PowerOff()
	return
		return
	case "MODE":
		return // reserved
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.shift { // SHIFT + flèche = édition / défilement
		if alt, ok := shiftArrow[key]; ok {
			key = alt
			h.shift = false
		}
	}
	// un programme tourne (hors INPUT) : les touches alimentent INKEY$
	if h.busy && h.inCh == nil {
		switch key {
		case "SHIFT", "PGUP", "PGDN", "HOME", "END":
			// traitées normalement plus bas
		default:
			if s := h.inkeyLocked(key); s != "" {
				h.pushKeyLocked(s)
			}
			h.refreshLocked()
			return
		}
	}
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
	case "F1", "F2", "F3", "F4", "F5", "F6":
		h.fkeyLocked(key)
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
	h.insertRawLocked(s)
}

func (h *HandheldComputer) insertRawLocked(s string) {
	rs := []rune(s)
	if len(h.input)+len(rs) > maxInputLen {
		return
	}
	tail := append([]rune{}, h.input[h.cursor:]...)
	h.input = append(append(h.input[:h.cursor], rs...), tail...)
	h.cursor += len(rs)
	h.scroll = 0
}

// touches du haut : symbole avec SHIFT, sinon texte redéfinissable
func (h *HandheldComputer) fkeyLocked(key string) {
	if h.shift {
		h.insertLocked(key) // shiftMap["F1"] = "!" ...
		return
	}
	s := h.fkeys[int(key[1]-'1')]
	switch {
	case s == "":
	case strings.Contains(s, fkeyEnter):
		h.runFKey(s)
	default:
		h.insertRawLocked(s)
	}
}

// runFKey : insère chaque morceau puis le valide (comme EXE), dans l'ordre.
// Appelée avec h.mu tenu : tout le travail se fait dans une goroutine.
func (h *HandheldComputer) runFKey(text string) {
	parts := strings.Split(text, fkeyEnter)
	go func() {
		for i, part := range parts {
			h.mu.Lock()
			if i == 0 {
				h.input, h.cursor = nil, 0 // la commande remplace la saisie en cours
			}
			h.insertRawLocked(part)
			h.refreshLocked()
			h.mu.Unlock()

			if i == len(parts)-1 {
				return // texte après le dernier "_" : inséré, non validé
			}
			h.handleEXE()
			h.waitIdle()
		}
	}()
}

// waitIdle attend la fin de la commande ou du programme en cours
func (h *HandheldComputer) waitIdle() {
	for {
		h.mu.Lock()
		busy := h.busy
		h.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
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
	// 2) un programme tourne : EXE alimente INKEY$ (code 13)
	if h.busy {
		h.pushKeyLocked("\r")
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
	h.keyBuf = nil
	h.runID++
	id := h.runID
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

	// l'indicateur X n'apparaît que si la commande dure plus de 150 ms
	time.AfterFunc(150*time.Millisecond, func() {
		h.mu.Lock()
		if h.busy && h.runID == id {
			h.running = true
			h.refreshLocked()
		}
		h.mu.Unlock()
	})

	go func() {
		h.interpreter.ProcessLine(text)
		prefix, auto := h.interpreter.AutoPrefix()

		h.mu.Lock()
		h.busy = false
		h.running = false
		h.lastAct = time.Now()
		if auto && len(h.input) == 0 {
			h.input = []rune(prefix)
			h.cursor = len(h.input)
		}
		h.refreshLocked()
		h.mu.Unlock()
	}()
}

// handleBreak : BRK key (stops the program, aborts a pending INPUT)
func (h *HandheldComputer) handleBreak() {
	h.interpreter.Break()
	wasAuto := h.interpreter.StopAuto()

	h.mu.Lock()
	ch := h.inCh
	if ch != nil {
		h.inCh = nil
		h.prompt = defaultPrompt
		h.input, h.cursor = nil, 0
	}
	// AUTO arrêté : on retire le numéro de ligne pré-rempli
	if wasAuto && strings.Trim(string(h.input), "0123456789 ") == "" {
		h.input, h.cursor = nil, 0
	}
	h.refreshLocked()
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
	h.lcdBg = lcdBg
	h.lcd = defaultLCD()
	h.sys = defaultSys()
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
	h.kbBox = container.NewPadded(keyboard)
	chassis := container.NewBorder(
		topSection,
		nil, nil, nil,
		h.kbBox,
	)
	
	return container.NewPadded(chassis)
}

// *********************************************************************************
// buildKeyboard()
// *********************************************************************************
func (h *HandheldComputer) buildKeyboard() fyne.CanvasObject {
	h.fkeys = loadFKeys() // ~/.bazx/fkeys.json, ou les valeurs par défaut

	// btn : touche sans caractère secondaire
	btn := func(label string) *widget.Button {
		return widget.NewButton(label, func() { h.handleInput(label) })
	}
	// key : touche dont l'étiquette change avec SHIFT
	key := func(label string) *widget.Button {
		b := btn(label)
		h.keys = append(h.keys, keyDef{b, label, shiftLabel(label)})
		return b
	}
	// cmdKey : touche qui devient une commande avec SHIFT (RUN, BRK, OFF)
	cmdKey := func(label, cmd string) *widget.Button {
		b := widget.NewButton(label, func() { h.pressCmd(label, cmd) })
		h.keys = append(h.keys, keyDef{b, label, cmd})
		return b
	}
	// fkey : touche redéfinissable (symbole avec SHIFT)
	fkey := func(i int) *widget.Button {
		name := "F" + string(rune('1'+i))
		label := fkeyLabel(i, h.fkeys[i])
		b := widget.NewButton(label, func() { h.handleInput(name) })
		h.fkeyIdx[i] = len(h.keys)
		h.keys = append(h.keys, keyDef{b, label, shiftMap[name]})
		return b
	}

	// 0. Touches redéfinissables (marron)
	fRow := container.NewGridWithColumns(6,
		fkey(0), fkey(1), fkey(2), fkey(3), fkey(4), fkey(5),
	)
	topKeys := container.NewThemeOverride(fRow, &keyTheme{
		Theme:  fyne.CurrentApp().Settings().Theme(),
		button: ColorKeyCapBrown,
	})

	// 1. Pavé numérique (orangé)
	numPad := container.NewGridWithColumns(4,
		btn("7"), btn("8"), btn("9"), key("/"),
		btn("4"), btn("5"), btn("6"), key("*"),
		btn("1"), btn("2"), btn("3"), key("-"),
		btn("0"), btn("."), key("="), key("+"),
	)
	numPadColored := container.NewThemeOverride(numPad, &keyTheme{
		Theme:  fyne.CurrentApp().Settings().Theme(),
		button: ColorKeyCapCommon,
	})

	// 2. QWERTY
	r1 := []string{"Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"}
	r2 := []string{"A", "S", "D", "F", "G", "H", "J", "K", "L", ";"}
	r3 := []string{"Z", "X", "C", "V", "B", "N", "M", ",", "$", ":", "(", ")"}

	makeRow := func(keys []string) *fyne.Container {
		grid := container.NewGridWithColumns(len(keys))
		for _, k := range keys {
			if k == "$" {
				grid.Add(cmdKey("$", "OFF")) // SHIFT + $ = OFF
			} else {
				grid.Add(key(k))
			}
		}
		return grid
	}

	// 3. Rangée du bas
	h.shiftBtn = btn("SHIFT")
	bottomRow := container.NewGridWithColumns(7,
		h.shiftBtn,
		cmdKey("SPACE", "BRK"), // SHIFT + SPACE = BRK
		key("▲"), key("▼"), key("◄"), key("►"),
		cmdKey("EXE", "RUN"), // SHIFT + EXE = RUN
	)

	qwertyBox := container.NewVBox(makeRow(r1), makeRow(r2), makeRow(r3), bottomRow)
	mainKeys := container.New(&splitLayout{ratio: 0.70, gap: 12},
		qwertyBox, widget.NewSeparator(), numPadColored)

	return container.NewVBox(
		topKeys,
		widget.NewSeparator(),
		mainKeys,
	)
}

// SetFKey : BASIC "DEFKEY n,text" (restore = retour au texte par défaut)
func (h *HandheldComputer) SetFKey(n int, text string, restore bool) {
	i := n - 1
	h.mu.Lock()
	if restore {
		text = defaultFKeys[i]
	}
	h.fkeys[i] = text
	label := fkeyLabel(i, text)
	kd := &h.keys[h.fkeyIdx[i]]
	kd.base = label
	b, shifted := kd.btn, h.shift
	keys := h.fkeys
	h.mu.Unlock()

	if !shifted {
		fyne.Do(func() { b.SetText(label) })
	}
	if err := saveFKeys(keys); err != nil {
		h.PrintToScreen("?CANNOT SAVE KEYS")
	}
}

// PowerOff : BASIC "OFF" et touche OFF (SHIFT + $). Peut être appelée depuis
// la goroutine du BASIC, donc la fermeture passe par fyne.Do.
func (h *HandheldComputer) PowerOff() {
	fyne.Do(func() { h.window.Close() })
}

// fkeyLabel : texte de la touche, ou F1..F6 si elle est vide
// maxFKeyLabel : longueur maximale du libellé d'une touche du haut.
// Au-delà, il est tronqué avec "…" pour ne pas élargir le clavier (et la fenêtre).
const maxFKeyLabel = 6

// fkeyLabel : libellé de la touche (tronqué), ou F1..F6 si elle est vide
func fkeyLabel(i int, text string) string {
	l := strings.TrimSpace(text)
	if l == "" {
		return "F" + string(rune('1'+i))
	}
	if r := []rune(l); len(r) > maxFKeyLabel {
		l = string(r[:maxFKeyLabel-1]) + "…"
	}
	return l
}

func (h *HandheldComputer) readLCDOnly(off int) byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lcdOnly
}

func (h *HandheldComputer) writeLCDOnly(off int, v byte) {
	h.mu.Lock()
	changed := (v != 0) != (h.lcdOnly != 0)
	h.lcdOnly = v
	h.mu.Unlock()
	if changed {
		h.applyLCDOnly(v != 0)
	}
}

// resetLCDOnly : BASIC "RESET"
func (h *HandheldComputer) resetLCDOnly() { h.writeLCDOnly(0, 0) }

// applyLCDOnly masque ou réaffiche le clavier et ajuste la hauteur de la fenêtre
func (h *HandheldComputer) applyLCDOnly(hide bool) {
	box, w := h.kbBox, h.window
	if box == nil || w == nil {
		return
	}
	fyne.Do(func() {
		width := w.Canvas().Size().Width
		if hide {
			box.Hide()
		} else {
			box.Show()
		}
		// une fenêtre à taille fixe ne se redimensionne pas toujours par code :
		// on lève la contrainte le temps du changement
		w.SetFixedSize(false)
		w.Resize(fyne.NewSize(width, w.Content().MinSize().Height))
		w.SetFixedSize(true)
	})
}

func (h *HandheldComputer) readSys(off int) byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sys[off]
}

func (h *HandheldComputer) writeSys(off int, v byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sys[off] = v
	h.lastAct = time.Now() // un réglage compte comme une activité : le décompte repart
}

// resetSys : BASIC "RESET"
func (h *HandheldComputer) resetSys() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sys = defaultSys()
	h.lastAct = time.Now()
}

// keyActivity : appelée à chaque touche (écran ou clavier physique)
func (h *HandheldComputer) keyActivity() {
	h.mu.Lock()
	h.lastAct = time.Now()
	beep := h.sys[sysKbdBeep] != 0
	h.mu.Unlock()
	if beep {
		go playBeep(kbdBeepFreq, kbdBeepMs) // ne bloque pas l'interface
	}
}

// startAutoOff : surveille l'inactivité (appelée une fois par main)
func (h *HandheldComputer) startAutoOff() {
	h.mu.Lock()
	h.lastAct = time.Now()
	h.mu.Unlock()

	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			h.mu.Lock()
			secs := int(h.sys[sysAutoLo]) | int(h.sys[sysAutoHi])<<8
			due := h.sys[sysAutoOff] != 0 && secs > 0 &&
				!h.busy && h.inCh == nil && // jamais pendant un programme ou un INPUT
				time.Since(h.lastAct) >= time.Duration(secs)*time.Second
			h.mu.Unlock()
			if due {
				h.PowerOff()
				return
			}
		}
	}()
}

// pushKeyLocked met une touche dans le tampon d'INKEY$ (h.mu tenu)
func (h *HandheldComputer) pushKeyLocked(s string) {
	if len(h.keyBuf) < 32 {
		h.keyBuf = append(h.keyBuf, s)
	}
}

// popKey : appelée par INKEY$, renvoie la plus ancienne touche ou ""
func (h *HandheldComputer) popKey() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.keyBuf) == 0 {
		return ""
	}
	s := h.keyBuf[0]
	h.keyBuf = h.keyBuf[1:]
	return s
}

// inkeyLocked : texte renvoyé par INKEY$ pour une touche (gère SHIFT)
func (h *HandheldComputer) inkeyLocked(key string) string {
	switch key {
	case "EXE":
		return "\r"
	case "CLR":
		return "\b"
	case "DEL":
		return "\x7f"
	case "◄":
		return "\x1c"
	case "►":
		return "\x1d"
	case "▲":
		return "\x1e"
	case "▼":
		return "\x1f"
	case "SPACE":
		key = " "
	case "F1", "F2", "F3", "F4", "F5", "F6":
		if h.shift {
			h.shift = false
			return shiftMap[key] // ! " # $ % &
		}
		return string(rune(128 + int(key[1]-'0'))) // F1 = 129 ... F6 = 134
	}
	if utf8.RuneCountInString(key) != 1 {
		return "" // SHIFT, MODE, RUN... : pas de caractère
	}
	if h.shift {
		h.shift = false
		if m, ok := shiftMap[key]; ok {
			return m
		}
		return strings.ToLower(key)
	}
	return strings.ToUpper(key)
}

// SetInput : BASIC "EDIT n" -> place le texte sur la ligne de saisie, curseur à la fin.
// Renvoie false si la ligne est trop longue pour la ligne de saisie.
func (h *HandheldComputer) SetInput(text string) bool {
	rs := []rune(text)
	if len(rs) > maxInputLen {
		return false
	}
	h.mu.Lock()
	h.input, h.cursor = rs, len(rs)
	h.scroll = 0
	h.refreshLocked()
	h.mu.Unlock()
	return true
}