package main

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// *********************************************************************************
// CONSTANTS
// *********************************************************************************
const (
	maxStack   = 64     // max depth for GOSUB / FOR
	listPage   = 4      // lines shown by LIST before "-MORE-"
	zoneWidth  = 8      // PRINT "," tab zone
	progExt    = ".BAS"
)

// programDir : dossier des programmes (SAVE / LOAD / FILES), indépendant
// du répertoire de lancement
var programDir = defaultProgramDir()

func defaultProgramDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".bazx", "programs")
	}
	return "programs"
}


// *********************************************************************************
// TYPES
// *********************************************************************************

// Value is either a number or a string
type Value struct {
	N     float64
	S     string
	IsStr bool
}

func numV(n float64) Value { return Value{N: n} }
func strV(s string) Value  { return Value{S: s, IsStr: true} }
func boolV(b bool) Value {
	if b {
		return numV(-1) // classic BASIC: TRUE = -1
	}
	return numV(0)
}

type basicError string

// fail aborts the current statement with a BASIC error message
func fail(msg string) { panic(basicError(msg)) }

type progLine struct {
	num   int // 0 = direct mode line
	stmts []string
}

type forFrame struct {
	name      string
	limit     float64
	step      float64
	li, si    int // resume point (statement following FOR)
}

type retFrame struct{ li, si int }

type array struct {
	dims []int
	data []Value
}

type Interpreter struct {
	lines  map[int]string // program memory: lineNum -> code
	vars   map[string]Value
	arrays map[string]*array

	printFunc func(string)                       // one call = one output line
	inputFunc func(prompt string) (string, bool) // blocking keyboard input (false = BREAK)
	clearFunc func()                             // CLS
	beepFunc  func(freq, ms float64)             // BEEP (blocking)
	offFunc   func()                             // OFF (quit the application)
	versionFunc func() string // VERSION$
	keyFunc    func() string // INKEY$ : next key from the keyboard buffer ("" if none)
	editFunc   func(text string) bool // EDIT : put a line on the input line
	atFunc     func(x, y int, text string) // AT : write text at a screen position
	atX, atY   int                         // position set by AT
	atSet      bool                        // the next PRINT goes to (atX, atY)
	autoOn     atomic.Bool // AUTO line numbering active
	autoNext   int
	autoStep   int
	regions    []memRegion // pseudo memory map (PEEK / POKE)
	resetHooks []func()    // called by RESET
	runDelay   atomic.Uint32 // RUN_DELAY: microseconds of delay after each statement
	ansBits    atomic.Uint64 // ANS : last numeric result (float64 bits)
	defKeyFunc func(n int, text string, restore bool) // DEFKEY

	// execution state
	prog       []progLine // [0] = direct line, then program lines in order
	index      map[int]int
	labels     map[string]labelPos // label -> position (line index, statement index)
	li, si     int
	halted     bool
	forStack   []forFrame
	retStack   []retFrame
	data       []Value
	dataPos    int
	out        string // pending (not yet printed) output line
	brk        atomic.Bool
	rng        *rand.Rand
}

// *********************************************************************************
// NewInterpreter
// *********************************************************************************
func NewInterpreter(outputFn func(string)) *Interpreter {
	bi := &Interpreter{
		lines:     make(map[int]string),
		vars:      make(map[string]Value),
		arrays:    make(map[string]*array),
		printFunc: outputFn,
		index:     make(map[int]int),
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	return bi
}

func (bi *Interpreter) SetInputFunc(f func(string) (string, bool)) { bi.inputFunc = f }
func (bi *Interpreter) SetClearFunc(f func())                      { bi.clearFunc = f }
func (bi *Interpreter) SetBeepFunc(f func(freq, ms float64))       { bi.beepFunc = f }
func (bi *Interpreter) SetOffFunc(f func())                        { bi.offFunc = f }
func (bi *Interpreter) SetVersionFunc(f func() string) { bi.versionFunc = f }
func (bi *Interpreter) SetKeyFunc(f func() string) { bi.keyFunc = f }
func (bi *Interpreter) SetAtFunc(f func(x, y int, text string)) { bi.atFunc = f }
func (bi *Interpreter) SetEditFunc(f func(text string) bool) { bi.editFunc = f }
func (bi *Interpreter) SetDefKeyFunc(f func(n int, text string, restore bool)) { bi.defKeyFunc = f }

// Break may be called from another goroutine (BRK key)
func (bi *Interpreter) Break() { bi.brk.Store(true) }

// *********************************************************************************
// ProcessLine() handles direct commands vs line-numbered code statements
// *********************************************************************************
func (bi *Interpreter) ProcessLine(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return
	}
	line = normalize(line)

	// AUTO mode: a bare line number (nothing typed after it) is just skipped
	if bi.autoOn.Load() && strings.Trim(line, "0123456789") == "" {
		if n, err := strconv.Atoi(line); err == nil {
			bi.autoAdvance(n)
		}
		return
	}
	if ok, n := bi.storeLine(line); ok {
		if bi.autoOn.Load() && n > 0 {
			bi.autoAdvance(n)
		}
		return
	}
	bi.autoOn.Store(false) // an unnumbered line ends AUTO mode
	bi.runDirect(line)
}

// storeLine stores/deletes a numbered line.
// Returns (false, 0) if the line has no number, else (true, number).
func (bi *Interpreter) storeLine(line string) (bool, int) {
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 {
		return false, 0
	}
	n, err := strconv.Atoi(line[:i])
	if err != nil || n < 1 || n > 65535 {
		bi.printFunc("?BAD LINE NUMBER")
		return true, 0
	}
	body := strings.TrimSpace(line[i:])
	if body == "" {
		delete(bi.lines, n)
	} else {
		bi.lines[n] = body
	}
	return true, n
}

// RunProgram kept for compatibility
func (bi *Interpreter) RunProgram() { bi.runDirect("RUN") }

func (bi *Interpreter) runDirect(line string) {
	bi.compile(splitStatements(line))
	bi.li, bi.si = 0, 0
	bi.halted = false
	bi.brk.Store(false)
	bi.execLoop()
	bi.flush()
}

// *********************************************************************************
// compile : direct line at index 0, then the program lines
// *********************************************************************************
func (bi *Interpreter) sortedNums() []int {
	nums := make([]int, 0, len(bi.lines))
	for n := range bi.lines {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	return nums
}

func (bi *Interpreter) compile(direct []string) {
	bi.prog = bi.prog[:0]
	bi.prog = append(bi.prog, progLine{num: 0, stmts: stripLabels(direct)})
	bi.index = make(map[int]int)
	bi.labels = make(map[string]labelPos)
	for _, n := range bi.sortedNums() {
		li := len(bi.prog)
		bi.index[n] = li
		var clean []string
		for _, st := range splitStatements(bi.lines[n]) {
			if strings.HasPrefix(st, labelMark) {
				name := st[len(labelMark):]
				if _, dup := bi.labels[name]; !dup { // first definition wins
					bi.labels[name] = labelPos{li, len(clean)}
				}
				continue
			}
			clean = append(clean, st)
		}
		bi.prog = append(bi.prog, progLine{num: n, stmts: clean})
	}
}

// rebuild recompiles after the program memory changed (NEW, LOAD)
func (bi *Interpreter) rebuild() {
	direct := bi.prog[0].stmts
	bi.compile(direct)
	if bi.li > 0 { // we were running a program that no longer exists
		bi.halted = true
	}
}

// *********************************************************************************
// execLoop
// *********************************************************************************
func (bi *Interpreter) execLoop() {
	for !bi.halted && bi.li < len(bi.prog) {
		if bi.brk.Load() {
			bi.report("BREAK", bi.prog[bi.li].num)
			return
		}
		pl := bi.prog[bi.li]
		if bi.si >= len(pl.stmts) {
			if bi.li == 0 { // end of the direct line: do not fall into the program
				return
			}
			bi.li++
			bi.si = 0
			continue
		}
		stmt := pl.stmts[bi.si]
		bi.si++
		if msg := bi.safeExec(stmt); msg != "" {
			bi.report(msg, pl.num)
			return
		}
		bi.throttle()
	}
}

func (bi *Interpreter) report(msg string, line int) {
	bi.flush()
	if line > 0 {
		bi.printFunc(fmt.Sprintf("?%s IN %d", msg, line))
	} else {
		bi.printFunc("?" + msg)
	}
}

func (bi *Interpreter) safeExec(stmt string) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			if be, ok := r.(basicError); ok {
				msg = string(be)
			} else {
				msg = "INTERNAL ERROR"
			}
		}
	}()
	bi.exec(stmt)
	return ""
}

// *********************************************************************************
// Output helpers (PRINT builds a line, newline() sends it to the LCD)
// *********************************************************************************
func (bi *Interpreter) write(s string) { bi.out += s }

func (bi *Interpreter) newline() {
	bi.printFunc(bi.out)
	bi.out = ""
}

func (bi *Interpreter) flush() {
	if bi.out == "" {
		return
	}
	if bi.atSet {
		bi.putAt()
		return
	}
	bi.newline()
}

func (bi *Interpreter) col() int { return len([]rune(bi.out)) }

func (bi *Interpreter) padTo(n int) {
	if c := bi.col(); n > c {
		bi.write(strings.Repeat(" ", n-c))
	}
}

func formatNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', 10, 64)
}

func formatValue(v Value) string {
	if v.IsStr {
		return v.S
	}
	return formatNum(v.N)
}

// *********************************************************************************
// exec : one statement
// *********************************************************************************
func (bi *Interpreter) exec(stmt string) {
	stmt = strings.TrimSpace(stmt)
	if stmt == "" {
		return
	}
	if stmt[0] == '?' {
		bi.doPrint(stmt[1:])
		return
	}
	kw, rest := splitKeyword(stmt)

	switch kw {
	case "REM", "DATA":
		// nothing at run time
	case "LET":
		bi.doAssign(rest)
	case "PRINT":
		bi.doPrint(rest)
	case "INPUT":
		bi.doInput(rest)
	case "IF":
		bi.doIf(rest)
	case "GOTO":
		bi.li, bi.si = bi.resolve(rest)
	case "GOSUB":
		if len(bi.retStack) >= maxStack {
			fail("STACK OVERFLOW")
		}
		bi.retStack = append(bi.retStack, retFrame{bi.li, bi.si})
		bi.li, bi.si = bi.resolve(rest)
	case "RETURN":
		if len(bi.retStack) == 0 {
			fail("RETURN W/O GOSUB")
		}
		f := bi.retStack[len(bi.retStack)-1]
		bi.retStack = bi.retStack[:len(bi.retStack)-1]
		bi.li, bi.si = f.li, f.si
	case "FOR":
		bi.doFor(rest)
	case "NEXT":
		bi.doNext(rest)
	case "END":
		bi.halted = true
	case "OFF":
		bi.halted = true
		if bi.offFunc != nil {
			bi.offFunc()
		}
	case "STOP":
		fail("STOP")
	case "DIM":
		bi.doDim(rest)
	case "READ":
		bi.doRead(rest)
	case "RESTORE":
		bi.dataPos = 0
	case "CLS":
		bi.out = ""
		if bi.clearFunc != nil {
			bi.clearFunc()
		}
	case "RUN":
		li, si := 1, 0
		if t := strings.TrimSpace(rest); t != "" {
			li, si = bi.resolve(t)
		}
		bi.resetState()
		bi.li, bi.si = li, si
	case "LIST":
		bi.doList(rest)
	case "NEW", "CLR":
		bi.lines = make(map[int]string)
		bi.resetState()
		bi.rebuild()
		bi.printFunc("READY")
	case "CLEAR":
		bi.resetState()
	case "SAVE":
		bi.doSave(rest)
	case "LOAD":
		bi.doLoad(rest)
	case "FILES", "CAT":
		bi.doFiles()
	case "ANS": // recalls the last result on the screen
		if strings.TrimSpace(rest) != "" {
			fail("SYNTAX ERROR")
		}
		bi.write(formatNum(bi.lastAns()))
		bi.newline()
	case "EDIT":
		bi.doEdit(rest)
	case "AT":
		bi.doAt(rest)
	case "RESET":
		for _, f := range bi.resetHooks {
			f()
		}
	case "POKE":
		bi.doPoke(rest)
	case "AUTO":
		bi.doAuto(rest)
	case "DELAY":
		bi.doDelay(rest)
	case "PAUSE":
		bi.doPause(rest)
	case "BEEP":
		bi.doBeep(rest)
	case "DEFKEY":
		bi.doDefKey(rest)
	case "RANDOMIZE":
		seed := time.Now().UnixNano()
		if t := strings.TrimSpace(rest); t != "" {
			seed = int64(bi.evalNum(t))
		}
		bi.rng = rand.New(rand.NewSource(seed))
	case "HELP":
		for _, l := range []string{
			"RUN LIST NEW AUTO EDIT SAVE LOAD FILES CAT PRINT INPUT LET IF/THEN/ELSE",
			"ASC AT CHR$ RIGHT$ LEFT$ MID$ INKEY$ LEN VAL TIME$ DATE$ VERSION$",
			"GOTO GOSUB RETURN FOR NEXT DIM READ DATA RESTORE REM",
			"CLS BEEP DEFKEY PAUSE DELAY END STOP RANDOMIZE OFF PEEK POKE RESET ANS",
		} {
			bi.printFunc(l)
		}
	default:
		bi.doAssign(stmt) // implicit LET
	}
}

// resetState = what RUN / NEW / CLEAR do to the machine state
func (bi *Interpreter) resetState() {
	bi.atSet = false
	bi.vars = make(map[string]Value)
	bi.arrays = make(map[string]*array)
	bi.forStack = nil
	bi.retStack = nil
	bi.dataPos = 0
	bi.data = nil
	for i := 1; i < len(bi.prog); i++ {
		for _, st := range bi.prog[i].stmts {
			if kw, rest := splitKeyword(st); kw == "DATA" {
				bi.data = append(bi.data, parseDataItems(rest)...)
			}
		}
	}
}

// *********************************************************************************
// Statements
// *********************************************************************************
func (bi *Interpreter) gotoLine(n int) {
	idx, ok := bi.index[n]
	if !ok {
		fail(fmt.Sprintf("NO LINE %d", n))
	}
	bi.li, bi.si = idx, 0
}

func (bi *Interpreter) evalNum(s string) float64 {
	p := newParser(bi, s)
	v := p.parseExpr()
	p.expectEnd()
	return numOf(v)
}

func (bi *Interpreter) doAssign(rest string) {
	p := newParser(bi, rest)
	name, idx, has := p.parseTarget()
	if !p.accept('=') {
		fail("SYNTAX ERROR")
	}
	v := p.parseExpr()
	p.expectEnd()
	bi.setAns(v)
	bi.setVar(name, idx, has, v)
}

func (bi *Interpreter) doPrint(rest string) {
	p := newParser(bi, rest)
	if p.word("USING") {
		bi.doPrintUsing(p)
		return
	}
	newline := true
	for !p.eof() {
		newline = true
		switch {
		case p.accept(';'):
			newline = false
		case p.accept(','):
			newline = false
			bi.padTo((bi.col()/zoneWidth + 1) * zoneWidth)
		case p.word("TAB"):
			p.expect('(')
			n := int(numOf(p.parseExpr()))
			p.expect(')')
			bi.padTo(n)
		default:
			v := p.parseExpr()
			bi.setAns(v)
			bi.write(formatValue(v))
		}
	}
	bi.endPrint(newline)
}

func (bi *Interpreter) doInput(rest string) {
	p := newParser(bi, rest)
	prompt := "? "
	if p.peek() == '"' {
		prompt = p.parsePrimary().S
		if p.accept(';') {
			prompt += "? "
		} else {
			p.accept(',')
		}
	}
	for {
		name, idx, has := p.parseTarget()
		var v Value
		for {
			text := bi.readLine(prompt)
			if strings.HasSuffix(name, "$") {
				v = strV(text)
				break
			}
			f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
			if err != nil {
				bi.printFunc("?REDO")
				continue
			}
			v = numV(f)
			break
		}
		bi.setVar(name, idx, has, v)
		if !p.accept(',') {
			break
		}
		prompt = "?? "
	}
	p.expectEnd()
}

func (bi *Interpreter) readLine(prompt string) string {
	if bi.inputFunc == nil {
		fail("NO INPUT DEVICE")
	}
	prompt = bi.out + prompt // keep text printed with a trailing ";"
	bi.out = ""
	text, ok := bi.inputFunc(prompt)
	if !ok {
		fail("BREAK")
	}
	return text
}

func (bi *Interpreter) doIf(rest string) {
	p := newParser(bi, rest)
	truth := numOf(p.parseExpr()) != 0
	var body string
	if p.word("THEN") {
		body = p.s[p.pos:]
	} else {
		p.skip()
		body = p.s[p.pos:]
		if !strings.HasPrefix(body, "GOTO") {
			fail("SYNTAX ERROR")
		}
	}
	chosen := body
	hasElse := false
	if i := findWord(body, "ELSE"); i >= 0 {
		hasElse = true
		if !truth {
			chosen = body[i+4:]
		} else {
			chosen = body[:i]
		}
	}
	if !truth && !hasElse {
		bi.si = len(bi.prog[bi.li].stmts) // skip the rest of the line
		return
	}
	chosen = strings.TrimSpace(chosen)
	if chosen == "" {
		fail("SYNTAX ERROR")
	}
	if pos, ok := bi.labels[chosen]; ok && isLabelName(chosen) {
		bi.li, bi.si = pos.li, pos.si
		return
	}
	if n, err := strconv.Atoi(chosen); err == nil {
		bi.gotoLine(n)
		return
	}
	bi.exec(chosen)
}

func (bi *Interpreter) doFor(rest string) {
	p := newParser(bi, rest)
	name, _, has := p.parseTarget()
	if has || strings.HasSuffix(name, "$") {
		fail("SYNTAX ERROR")
	}
	if !p.accept('=') {
		fail("SYNTAX ERROR")
	}
	start := numOf(p.parseExpr())
	if !p.word("TO") {
		fail("SYNTAX ERROR")
	}
	limit := numOf(p.parseExpr())
	step := 1.0
	if p.word("STEP") {
		step = numOf(p.parseExpr())
	}
	p.expectEnd()

	bi.vars[name] = numV(start)
	for i := len(bi.forStack) - 1; i >= 0; i-- { // restarting the same loop variable
		if bi.forStack[i].name == name {
			bi.forStack = bi.forStack[:i]
			break
		}
	}
	if len(bi.forStack) >= maxStack {
		fail("STACK OVERFLOW")
	}
	bi.forStack = append(bi.forStack, forFrame{name, limit, step, bi.li, bi.si})
}

func (bi *Interpreter) doNext(rest string) {
	names := []string{""}
	if t := strings.TrimSpace(rest); t != "" {
		names = strings.Split(t, ",")
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		fi := len(bi.forStack) - 1
		if fi < 0 {
			fail("NEXT W/O FOR")
		}
		if name != "" {
			for fi >= 0 && bi.forStack[fi].name != name {
				fi--
			}
			if fi < 0 {
				fail("NEXT W/O FOR")
			}
			bi.forStack = bi.forStack[:fi+1]
		}
		f := bi.forStack[fi]
		v := bi.vars[f.name].N + f.step
		bi.vars[f.name] = numV(v)
		if (f.step >= 0 && v <= f.limit) || (f.step < 0 && v >= f.limit) {
			bi.li, bi.si = f.li, f.si
			return
		}
		bi.forStack = bi.forStack[:fi]
	}
}

func (bi *Interpreter) doDim(rest string) {
	p := newParser(bi, rest)
	for {
		name, dims, has := p.parseTarget()
		if !has {
			fail("SYNTAX ERROR")
		}
		size := 1
		for _, d := range dims {
			if d < 0 {
				fail("BAD SUBSCRIPT")
			}
			size *= d + 1
			if size > 100000 {
				fail("OUT OF MEMORY")
			}
		}
		bi.arrays[name] = newArray(name, dims, size)
		if !p.accept(',') {
			break
		}
	}
	p.expectEnd()
}

func newArray(name string, dims []int, size int) *array {
	a := &array{dims: dims, data: make([]Value, size)}
	if strings.HasSuffix(name, "$") {
		for i := range a.data {
			a.data[i] = strV("")
		}
	}
	return a
}

func (bi *Interpreter) doRead(rest string) {
	p := newParser(bi, rest)
	for {
		name, idx, has := p.parseTarget()
		if bi.dataPos >= len(bi.data) {
			fail("OUT OF DATA")
		}
		v := bi.data[bi.dataPos]
		bi.dataPos++
		if strings.HasSuffix(name, "$") && !v.IsStr {
			v = strV(formatNum(v.N))
		}
		bi.setVar(name, idx, has, v)
		if !p.accept(',') {
			break
		}
	}
	p.expectEnd()
}

func (bi *Interpreter) doList(rest string) {
	lo, hi := 0, math.MaxInt32
	if r := strings.TrimSpace(rest); r != "" {
		if i := strings.Index(r, "-"); i >= 0 {
			if a := strings.TrimSpace(r[:i]); a != "" {
				lo = mustInt(a)
			}
			if b := strings.TrimSpace(r[i+1:]); b != "" {
				hi = mustInt(b)
			}
		} else {
			lo = mustInt(r)
			hi = lo
		}
	}
	var sel []int
	for _, n := range bi.sortedNums() {
		if n >= lo && n <= hi {
			sel = append(sel, n)
		}
	}
	for i, n := range sel {
		bi.printFunc(fmt.Sprintf("%d %s", n, bi.lines[n]))
		if (i+1)%listPage == 0 && i+1 < len(sel) && bi.inputFunc != nil {
			if _, ok := bi.inputFunc("-MORE- "); !ok {
				fail("BREAK")
			}
		}
	}
}

// PAUSE : like PRINT, then waits about 0.85 s (BRK interrupts)
func (bi *Interpreter) doPause(rest string) {
	bi.doPrint(rest)
	bi.flush()
	end := time.Now().Add(850 * time.Millisecond)
	for time.Now().Before(end) {
		if bi.brk.Load() {
			fail("BREAK")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// DELAY n : plain wait, n in 1/50 s (this was PAUSE n before)
func (bi *Interpreter) doDelay(rest string) {
	ticks := bi.evalNum(rest) // 1 tick = 1/50 s, like the ZX
	end := time.Now().Add(time.Duration(ticks*20) * time.Millisecond)
	for time.Now().Before(end) {
		if bi.brk.Load() {
			fail("BREAK")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// BEEP freq, ms   (freq in Hz: 20..20000, duration in ms: 0..5000)
// A comma is recommended between the two values: BEEP 440,500
func (bi *Interpreter) doBeep(rest string) {
	p := newParser(bi, rest)
	freq := numOf(p.parseExpr())
	p.accept(',')
	dur := numOf(p.parseExpr())
	p.expectEnd()
	if freq < 20 || freq > 20000 || dur < 0 || dur > 5000 {
		fail("BAD ARGUMENT")
	}
	if bi.beepFunc != nil {
		bi.beepFunc(freq, dur)
	}
}

// DEFKEY n,"text"  : redefine programmable key n (1..6)
// DEFKEY n         : restore the default text of key n
func (bi *Interpreter) doDefKey(rest string) {
	p := newParser(bi, rest)
	n := int(numOf(p.parseExpr()))
	text, restore := "", true
	if p.accept(',') {
		v := p.parseExpr()
		if !v.IsStr {
			fail("TYPE MISMATCH")
		}
		text, restore = v.S, false
	}
	p.expectEnd()
	if n < 1 || n > 6 {
		fail("BAD ARGUMENT")
	}
	if bi.defKeyFunc != nil {
		bi.defKeyFunc(n, text, restore)
	}
}

// --- files -----------------------------------------------------------------------
func (bi *Interpreter) progPath(rest string) string {
	p := newParser(bi, rest)
	name := ""
	if p.peek() == '"' {
		name = p.parsePrimary().S
	} else {
		name = strings.TrimSpace(rest)
	}
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == string(filepath.Separator) {
		fail("BAD FILE NAME")
	}
	if !strings.HasSuffix(strings.ToUpper(name), progExt) {
		name += progExt
	}
	return filepath.Join(programDir, name)
}

func (bi *Interpreter) doSave(rest string) {
	path := bi.progPath(rest)
	var sb strings.Builder
	for _, n := range bi.sortedNums() {
		sb.WriteString(fmt.Sprintf("%d %s\n", n, bi.lines[n]))
	}
	if err := os.MkdirAll(programDir, 0o755); err != nil {
		fail("FILE ERROR")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		fail("FILE ERROR")
	}
	bi.printFunc("SAVED")
}

func (bi *Interpreter) doLoad(rest string) {
	data, err := os.ReadFile(bi.progPath(rest))
	if err != nil {
		fail("FILE NOT FOUND")
	}
	bi.lines = make(map[int]string)
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			bi.storeLine(normalize(l))
		}
	}
	bi.resetState()
	bi.rebuild()
	bi.printFunc("LOADED")
}

func (bi *Interpreter) doFiles() {
	entries, _ := os.ReadDir(programDir)
	found := false
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(strings.ToUpper(n), progExt) {
			bi.printFunc(n[:len(n)-len(progExt)])
			found = true
		}
	}
	if !found {
		bi.printFunc("NO FILES")
	}
}

// *********************************************************************************
// Variables & arrays
// *********************************************************************************
func (bi *Interpreter) getVar(name string) Value {
	if v, ok := bi.vars[name]; ok {
		return v
	}
	if strings.HasSuffix(name, "$") {
		return strV("")
	}
	return numV(0)
}

func (bi *Interpreter) setVar(name string, idx []int, has bool, v Value) {
	if strings.HasSuffix(name, "$") != v.IsStr {
		fail("TYPE MISMATCH")
	}
	if has {
		*bi.elem(name, idx) = v
		return
	}
	bi.vars[name] = v
}

// elem returns a pointer to an array element (auto-DIM to 10 like old BASICs)
func (bi *Interpreter) elem(name string, idx []int) *Value {
	arr, ok := bi.arrays[name]
	if !ok {
		if len(idx) > 3 {
			fail("BAD SUBSCRIPT")
		}
		dims := make([]int, len(idx))
		size := 1
		for i := range dims {
			dims[i] = 10
			size *= 11
		}
		arr = newArray(name, dims, size)
		bi.arrays[name] = arr
	}
	if len(idx) != len(arr.dims) {
		fail("BAD SUBSCRIPT")
	}
	flat := 0
	for i, k := range idx {
		if k < 0 || k > arr.dims[i] {
			fail("BAD SUBSCRIPT")
		}
		flat = flat*(arr.dims[i]+1) + k
	}
	return &arr.data[flat]
}

// *********************************************************************************
// Expression parser (recursive descent)
// precedence: OR < AND < NOT < comparison < + - < * / MOD < unary - < ^
// *********************************************************************************
type parser struct {
	s   string
	pos int
	bi  *Interpreter
}

func newParser(bi *Interpreter, s string) *parser { return &parser{s: s, bi: bi} }

func (p *parser) skip() {
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\t') {
		p.pos++
	}
}
func (p *parser) peek() byte {
	p.skip()
	if p.pos >= len(p.s) {
		return 0
	}
	return p.s[p.pos]
}
func (p *parser) eof() bool { return p.peek() == 0 }
func (p *parser) accept(c byte) bool {
	if p.peek() == c {
		p.pos++
		return true
	}
	return false
}
func (p *parser) expect(c byte) {
	if !p.accept(c) {
		fail("SYNTAX ERROR")
	}
}
func (p *parser) expectEnd() {
	if !p.eof() {
		fail("SYNTAX ERROR")
	}
}

// word consumes keyword kw if present (with a word boundary after it)
func (p *parser) word(kw string) bool {
	p.skip()
	if strings.HasPrefix(p.s[p.pos:], kw) {
		end := p.pos + len(kw)
		if end >= len(p.s) || !isIdentChar(p.s[end]) {
			p.pos = end
			return true
		}
	}
	return false
}

func (p *parser) parseExpr() Value { return p.parseOr() }

func (p *parser) parseOr() Value {
	v := p.parseAnd()
	for p.word("OR") {
		r := p.parseAnd()
		v = numV(float64(int64(numOf(v)) | int64(numOf(r))))
	}
	return v
}

func (p *parser) parseAnd() Value {
	v := p.parseNot()
	for p.word("AND") {
		r := p.parseNot()
		v = numV(float64(int64(numOf(v)) & int64(numOf(r))))
	}
	return v
}

func (p *parser) parseNot() Value {
	if p.word("NOT") {
		return numV(float64(^int64(numOf(p.parseNot()))))
	}
	return p.parseCmp()
}

func (p *parser) parseCmp() Value {
	l := p.parseAdd()
	for {
		p.skip()
		rest := p.s[p.pos:]
		op := ""
		switch {
		case strings.HasPrefix(rest, "<>"):
			op = "<>"
		case strings.HasPrefix(rest, "<="):
			op = "<="
		case strings.HasPrefix(rest, ">="):
			op = ">="
		case strings.HasPrefix(rest, "<"):
			op = "<"
		case strings.HasPrefix(rest, ">"):
			op = ">"
		case strings.HasPrefix(rest, "="):
			op = "="
		default:
			return l
		}
		p.pos += len(op)
		l = compareValues(l, p.parseAdd(), op)
	}
}

func compareValues(a, b Value, op string) Value {
	if a.IsStr != b.IsStr {
		fail("TYPE MISMATCH")
	}
	var c int
	if a.IsStr {
		c = strings.Compare(a.S, b.S)
	} else if a.N < b.N {
		c = -1
	} else if a.N > b.N {
		c = 1
	}
	switch op {
	case "=":
		return boolV(c == 0)
	case "<>":
		return boolV(c != 0)
	case "<":
		return boolV(c < 0)
	case ">":
		return boolV(c > 0)
	case "<=":
		return boolV(c <= 0)
	}
	return boolV(c >= 0)
}

func (p *parser) parseAdd() Value {
	v := p.parseMul()
	for {
		c := p.peek()
		if c != '+' && c != '-' {
			return v
		}
		p.pos++
		r := p.parseMul()
		switch {
		case c == '+' && v.IsStr && r.IsStr:
			v = strV(v.S + r.S)
		case c == '+':
			v = numV(numOf(v) + numOf(r))
		default:
			v = numV(numOf(v) - numOf(r))
		}
	}
}

func (p *parser) parseMul() Value {
	v := p.parseUnary()
	for {
		switch {
		case p.accept('*'):
			v = numV(numOf(v) * numOf(p.parseUnary()))
		case p.accept('/'):
			d := numOf(p.parseUnary())
			if d == 0 {
				fail("DIV BY ZERO")
			}
			v = numV(numOf(v) / d)
		case p.word("MOD"):
			d := numOf(p.parseUnary())
			if d == 0 {
				fail("DIV BY ZERO")
			}
			v = numV(math.Mod(numOf(v), d))
		default:
			return v
		}
	}
}

func (p *parser) parseUnary() Value {
	switch p.peek() {
	case '-':
		p.pos++
		return numV(-numOf(p.parseUnary()))
	case '+':
		p.pos++
		return p.parseUnary()
	}
	return p.parsePower()
}

func (p *parser) parsePower() Value {
	base := p.parsePrimary()
	if p.accept('^') {
		exp := p.parseUnary() // right associative
		return numV(chk(math.Pow(numOf(base), numOf(exp))))
	}
	return base
}

func (p *parser) parsePrimary() Value {
	c := p.peek()
	switch {
	case c == '(':
		p.pos++
		v := p.parseExpr()
		p.expect(')')
		return v
	case c == '"':
		p.pos++
		start := p.pos
		for p.pos < len(p.s) && p.s[p.pos] != '"' {
			p.pos++
		}
		s := p.s[start:p.pos]
		if p.pos < len(p.s) {
			p.pos++
		}
		return strV(s)
	case (c >= '0' && c <= '9') || c == '.':
		return numV(p.parseNumber())
	case isLetter(c):
		return p.parseIdent()
	}
	fail("SYNTAX ERROR")
	return Value{}
}

func (p *parser) parseNumber() float64 {
	start := p.pos
	digits := func() {
		for p.pos < len(p.s) && p.s[p.pos] >= '0' && p.s[p.pos] <= '9' {
			p.pos++
		}
	}
	digits()
	if p.pos < len(p.s) && p.s[p.pos] == '.' {
		p.pos++
		digits()
	}
	if p.pos < len(p.s) && p.s[p.pos] == 'E' {
		j := p.pos + 1
		if j < len(p.s) && (p.s[j] == '+' || p.s[j] == '-') {
			j++
		}
		if j < len(p.s) && p.s[j] >= '0' && p.s[j] <= '9' {
			p.pos = j
			digits()
		}
	}
	f, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		fail("SYNTAX ERROR")
	}
	return f
}

func (p *parser) readIdent() string {
	p.skip()
	start := p.pos
	if p.pos >= len(p.s) || !isLetter(p.s[p.pos]) {
		return ""
	}
	for p.pos < len(p.s) && (isLetter(p.s[p.pos]) || (p.s[p.pos] >= '0' && p.s[p.pos] <= '9')) {
		p.pos++
	}
	if p.pos < len(p.s) && p.s[p.pos] == '$' {
		p.pos++
	}
	return p.s[start:p.pos]
}

func (p *parser) parseIndexList() []int {
	p.expect('(')
	var idx []int
	for {
		idx = append(idx, int(math.Floor(numOf(p.parseExpr()))))
		if !p.accept(',') {
			break
		}
	}
	p.expect(')')
	return idx
}

// parseTarget reads  NAME  or  NAME(i,j)
func (p *parser) parseTarget() (string, []int, bool) {
	name := p.readIdent()
	if name == "" {
		fail("SYNTAX ERROR")
	}
	if p.peek() == '(' {
		return name, p.parseIndexList(), true
	}
	return name, nil, false
}

func (p *parser) parseIdent() Value {
	name := p.readIdent()
	if funcNames[name] {
		var args []Value
		if p.peek() == '(' {
			p.pos++
			if p.peek() != ')' {
				for {
					args = append(args, p.parseExpr())
					if !p.accept(',') {
						break
					}
				}
			}
			p.expect(')')
		} else if !noParenFuncs[name] {
			fail("SYNTAX ERROR")
		}
		return p.bi.callFunc(name, args)
	}
	if p.peek() == '(' {
		idx := p.parseIndexList()
		if _, ok := p.bi.arrays[name]; !ok { // reading an array that was never created
			fail("UNDEFINED ARRAY")
		}
		return *p.bi.elem(name, idx)
	}
	return p.bi.getVar(name)
}

// *********************************************************************************
// Built-in functions
// *********************************************************************************
var funcNames = map[string]bool{
	"PI": true, "TIMER": true, "RND": true, "ABS": true, "INT": true, "SGN": true,
	"SQR": true, "SIN": true, "COS": true, "TAN": true, "ATN": true, "EXP": true,
	"LOG": true, "LEN": true, "ASC": true, "VAL": true, "CHR$": true, "STR$": true,
	"LEFT$": true, "RIGHT$": true, "MID$": true,
	"TIME$": true, "DATE$": true, "VERSION$": true, "PEEK": true, "ANS": true, "INKEY$": true, "FRAC": true, "ASIN": true, "ASN": true,
	"ACOS": true, "ACS": true, "LN": true,
}

func (bi *Interpreter) callFunc(name string, a []Value) Value {
	argc := func(n int) {
		if len(a) != n {
			fail("BAD ARGUMENT")
		}
	}
	n := func(i int) float64 { return numOf(a[i]) }
	s := func(i int) string {
		if !a[i].IsStr {
			fail("TYPE MISMATCH")
		}
		return a[i].S
	}

	switch name {
	case "PI":
		argc(0)
		return numV(math.Pi)
	case "TIMER":
		argc(0)
		t := time.Now()
		return numV(float64(t.Hour()*3600+t.Minute()*60+t.Second()) + float64(t.Nanosecond())/1e9)
	case "RND":
		if len(a) > 1 {
			fail("BAD ARGUMENT")
		}
		return numV(bi.rng.Float64()) // RND or RND(1): float in [0,1)
	case "ABS":
		argc(1)
		return numV(math.Abs(n(0)))
	case "INT":
		argc(1)
		return numV(math.Floor(n(0)))
	case "SGN":
		argc(1)
		switch x := n(0); {
		case x > 0:
			return numV(1)
		case x < 0:
			return numV(-1)
		}
		return numV(0)
	case "SQR":
		argc(1)
		if n(0) < 0 {
			fail("BAD ARGUMENT")
		}
		return numV(math.Sqrt(n(0)))
	case "SIN":
		argc(1)
		return numV(math.Sin(n(0)))
	case "COS":
		argc(1)
		return numV(math.Cos(n(0)))
	case "TAN":
		argc(1)
		return numV(chk(math.Tan(n(0))))
	case "ATN":
		argc(1)
		return numV(math.Atan(n(0)))
	case "EXP":
		argc(1)
		return numV(chk(math.Exp(n(0))))
	case "LOG":
		argc(1)
		if n(0) <= 0 {
			fail("BAD ARGUMENT")
		}
		return numV(math.Log10(n(0))) // LOG = base 10, LN = natural
	case "LN":
		argc(1)
		if n(0) <= 0 {
			fail("BAD ARGUMENT")
		}
		return numV(math.Log(n(0)))
	case "FRAC":
		argc(1)
		return numV(n(0) - math.Trunc(n(0)))
	case "ASIN", "ASN":
		argc(1)
		if n(0) < -1 || n(0) > 1 {
			fail("BAD ARGUMENT")
		}
		return numV(math.Asin(n(0)))
	case "ACOS", "ACS":
		argc(1)
		if n(0) < -1 || n(0) > 1 {
			fail("BAD ARGUMENT")
		}
		return numV(math.Acos(n(0)))
	case "ANS":
		argc(0)
		return numV(bi.lastAns())
	case "INKEY$":
		argc(0)
		if bi.keyFunc == nil {
			return strV("")
		}
		k := bi.keyFunc()
		if k == "" {
			time.Sleep(time.Millisecond) // polling loops must not burn a whole CPU core
		}
		return strV(k)
	case "PEEK":
		argc(1)
		return numV(float64(bi.peek(int(n(0)))))
	case "VERSION$":
		argc(0)
		if bi.versionFunc == nil {
			return strV("")
		}
		return strV(bi.versionFunc())
	case "TIME$":
		argc(0)
		return strV(time.Now().Format("15:04:05"))
	case "DATE$":
		argc(0)
		return strV(time.Now().Format("02/01/2006")) // JJ/MM/AAAA
	case "LEN":
		argc(1)
		return numV(float64(len([]rune(s(0)))))
	case "ASC":
		argc(1)
		r := []rune(s(0))
		if len(r) == 0 {
			fail("BAD ARGUMENT")
		}
		return numV(float64(r[0]))
	case "VAL":
		argc(1)
		f, err := strconv.ParseFloat(strings.TrimSpace(s(0)), 64)
		if err != nil {
			f = 0
		}
		return numV(f)
	case "CHR$":
		argc(1)
		return strV(string(rune(int(n(0)))))
	case "STR$":
		argc(1)
		return strV(formatNum(n(0)))
	case "LEFT$":
		argc(2)
		r := []rune(s(0))
		return strV(string(r[:clampInt(int(n(1)), 0, len(r))]))
	case "RIGHT$":
		argc(2)
		r := []rune(s(0))
		return strV(string(r[len(r)-clampInt(int(n(1)), 0, len(r)):]))
	case "MID$":
		if len(a) < 2 || len(a) > 3 {
			fail("BAD ARGUMENT")
		}
		r := []rune(s(0))
		start := int(n(1)) - 1
		if start < 0 {
			fail("BAD ARGUMENT")
		}
		start = clampInt(start, 0, len(r))
		end := len(r)
		if len(a) == 3 {
			l := int(n(2))
			if l < 0 {
				fail("BAD ARGUMENT")
			}
			if start+l < end {
				end = start + l
			}
		}
		return strV(string(r[start:end]))
	}
	fail("UNDEFINED FUNCTION")
	return Value{}
}

// *********************************************************************************
// Small helpers
// *********************************************************************************
func numOf(v Value) float64 {
	if v.IsStr {
		fail("TYPE MISMATCH")
	}
	return v.N
}

func chk(f float64) float64 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		fail("OVERFLOW")
	}
	return f
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mustInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		fail("SYNTAX ERROR")
	}
	return n
}

func isLetter(c byte) bool     { return c >= 'A' && c <= 'Z' }
func isIdentChar(c byte) bool  { return isLetter(c) || (c >= '0' && c <= '9') || c == '$' }

// normalize upper-cases everything except text between double quotes
func normalize(s string) string {
	var b strings.Builder
	inQ := false
	for _, r := range s {
		if r == '"' {
			inQ = !inQ
		}
		if inQ {
			b.WriteRune(r)
		} else {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// splitKeyword splits "PRINT A" into ("PRINT", " A"). An identifier such as
// A1 or N$ is not a keyword -> kw == "".
func splitKeyword(stmt string) (string, string) {
	i := 0
	for i < len(stmt) && isLetter(stmt[i]) {
		i++
	}
	if i == 0 || (i < len(stmt) && (stmt[i] == '$' || (stmt[i] >= '0' && stmt[i] <= '9'))) {
		return "", stmt
	}
	return stmt[:i], stmt[i:]
}

// splitStatements splits a line on ':' (outside quotes). REM swallows the rest.
// A bare identifier followed by ':' is a label and is returned as labelMark+NAME.
func splitStatements(line string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	flush := func(colon bool) {
		t := strings.TrimSpace(cur.String())
		cur.Reset()
		if t == "" {
			return
		}
		if colon && isLabelName(t) {
			out = append(out, labelMark+t)
			return
		}
		out = append(out, t)
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			inQ = !inQ
		}
		if !inQ && c == ':' {
			flush(true)
			continue
		}
		cur.WriteByte(c)
		if !inQ && strings.TrimSpace(cur.String()) == "REM" && (i+1 >= len(line) || !isIdentChar(line[i+1])) {
			cur.WriteString(line[i+1:])
			break
		}
	}
	flush(false)
	return out
}

// findWord finds a whole word outside quotes
func findWord(s, w string) int {
	inQ := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQ = !inQ
			continue
		}
		if inQ || !strings.HasPrefix(s[i:], w) {
			continue
		}
		before := i == 0 || !isIdentChar(s[i-1])
		after := i+len(w) >= len(s) || !isIdentChar(s[i+len(w)])
		if before && after {
			return i
		}
	}
	return -1
}

// parseDataItems parses the arguments of a DATA statement
func parseDataItems(rest string) []Value {
	var items []Value
	var cur strings.Builder
	inQ := false
	push := func() {
		t := strings.TrimSpace(cur.String())
		cur.Reset()
		if strings.HasPrefix(t, "\"") {
			items = append(items, strV(strings.Trim(t, "\"")))
		} else if f, err := strconv.ParseFloat(t, 64); err == nil {
			items = append(items, numV(f))
		} else {
			items = append(items, strV(t))
		}
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '"' {
			inQ = !inQ
		}
		if c == ',' && !inQ {
			push()
			continue
		}
		cur.WriteByte(c)
	}
	push()
	return items
}

// *********************************************************************************
// Functions that may be written without parentheses
// *********************************************************************************
var noParenFuncs = map[string]bool{"PI": true, "RND": true, "TIMER": true, "TIME$": true, "DATE$": true, "VERSION$": true, "ANS": true, "INKEY$": true}

// *********************************************************************************
// PRINT USING "format"; value [; value ...]
//   #  digit position        .  decimal point      ,  thousands separator
//   +  (before a field) always show the sign
//   &  string field (one & per character, left-justified, truncated)
//   any other character is printed as is
// *********************************************************************************
type useSeg struct {
	kind        byte // 'l' literal, 'n' numeric field, 's' string field
	text        string
	width, dec  int
	comma, plus bool
}

func (bi *Interpreter) doPrintUsing(p *parser) {
	f := p.parseExpr()
	if !f.IsStr {
		fail("TYPE MISMATCH")
	}
	if !p.accept(';') {
		p.accept(',')
	}
	var vals []Value
	newline := true
	for !p.eof() {
		vals = append(vals, p.parseExpr())
		newline = true
		if p.accept(';') || p.accept(',') {
			newline = false
		} else {
			break
		}
	}
	p.expectEnd()
	bi.write(formatUsing(parseUsing(f.S), vals))
	if n := len(vals); n > 0 {
		bi.setAns(vals[n-1])
	}
	bi.endPrint(newline)
}

func startsNumField(r []rune, i int) bool {
	if i < len(r) && r[i] == '+' {
		i++
	}
	if i >= len(r) {
		return false
	}
	return r[i] == '#' || (r[i] == '.' && i+1 < len(r) && r[i+1] == '#')
}

func parseUsing(f string) []useSeg {
	r := []rune(f)
	var segs []useSeg
	var lit []rune
	flush := func() {
		if len(lit) > 0 {
			segs = append(segs, useSeg{kind: 'l', text: string(lit)})
			lit = nil
		}
	}
	for i := 0; i < len(r); {
		switch {
		case r[i] == '&':
			j := i
			for j < len(r) && r[j] == '&' {
				j++
			}
			flush()
			segs = append(segs, useSeg{kind: 's', width: j - i})
			i = j
		case startsNumField(r, i):
			flush()
			seg := useSeg{kind: 'n'}
			j := i
			if r[j] == '+' {
				seg.plus = true
				j++
			}
			seenDot := false
			for j < len(r) {
				if r[j] == '#' {
					if seenDot {
						seg.dec++
					}
					j++
				} else if r[j] == ',' {
					seg.comma = true
					j++
				} else if r[j] == '.' && !seenDot && j+1 < len(r) && r[j+1] == '#' {
					seenDot = true
					j++
				} else {
					break
				}
			}
			seg.width = j - i
			segs = append(segs, seg)
			i = j
		default:
			lit = append(lit, r[i])
			i++
		}
	}
	flush()
	return segs
}

func formatUsing(segs []useSeg, vals []Value) string {
	var out strings.Builder
	if len(vals) == 0 {
		for _, s := range segs {
			if s.kind == 'l' {
				out.WriteString(s.text)
			}
		}
		return out.String()
	}
	vi := 0
	for vi < len(vals) { // the format is reused while values remain
		used := false
		for _, s := range segs {
			if s.kind == 'l' {
				out.WriteString(s.text)
				continue
			}
			if vi >= len(vals) {
				break
			}
			out.WriteString(formatField(s, vals[vi]))
			vi++
			used = true
		}
		if !used {
			break
		}
	}
	return out.String()
}

func formatField(s useSeg, v Value) string {
	if s.kind == 's' {
		if !v.IsStr {
			fail("TYPE MISMATCH")
		}
		r := []rune(v.S)
		if len(r) > s.width {
			r = r[:s.width]
		}
		return string(r) + strings.Repeat(" ", s.width-len(r))
	}
	if v.IsStr {
		fail("TYPE MISMATCH")
	}
	digits := strconv.FormatFloat(math.Abs(v.N), 'f', s.dec, 64)
	neg := v.N < 0 && strings.Trim(digits, "0.") != "" // no "-0.00"
	if s.comma {
		digits = groupThousands(digits)
	}
	switch {
	case neg:
		digits = "-" + digits
	case s.plus:
		digits = "+" + digits
	}
	n := len([]rune(digits))
	if n > s.width {
		return "%" + digits // overflow
	}
	return strings.Repeat(" ", s.width-n) + digits
}

func groupThousands(s string) string {
	intPart, frac := s, ""
	if i := strings.Index(s, "."); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String() + frac
}

// *********************************************************************************
// Labels :  MYLABEL:  (on a numbered line)  ->  GOTO MYLABEL / GOSUB MYLABEL / RUN MYLABEL
// *********************************************************************************
const labelMark = "\x01" // internal marker, cannot be typed on the keyboard

type labelPos struct{ li, si int }

// words that can never be a label name
var reservedWords = map[string]bool{
	"REM": true, "DATA": true, "LET": true, "PRINT": true, "INPUT": true, "IF": true,
	"GOTO": true, "GOSUB": true, "RETURN": true, "FOR": true, "NEXT": true, "END": true,
	"STOP": true, "DIM": true, "READ": true, "RESTORE": true, "CLS": true, "RUN": true,
	"LIST": true, "NEW": true, "CLR": true, "CLEAR": true, "SAVE": true, "LOAD": true,
	"FILES": true, "CAT": true, "PAUSE": true, "DELAY": true, "BEEP": true, "DEFKEY": true,
	"OFF": true, "RANDOMIZE": true, "HELP": true, "AUTO": true, "POKE": true, "RESET": true, "AT": true, "EDIT": true,
	"TO": true, "STEP": true, "THEN": true, "ELSE": true, "AND": true, "OR": true,
	"NOT": true, "MOD": true, "USING": true, "TAB": true,
}

// isLabelName : letters, digits and '_' (starting with a letter), not a keyword/function
func isLabelName(t string) bool {
	if t == "" || !isLetter(t[0]) || reservedWords[t] || funcNames[t] {
		return false
	}
	for i := 0; i < len(t); i++ {
		if !isLetter(t[i]) && !(t[i] >= '0' && t[i] <= '9') && t[i] != '_' {
			return false
		}
	}
	return true
}

func stripLabels(stmts []string) []string {
	var out []string
	for _, st := range stmts {
		if !strings.HasPrefix(st, labelMark) {
			out = append(out, st)
		}
	}
	return out
}

// resolve turns a GOTO / GOSUB / RUN target (label, line number or numeric
// expression) into a position (line index, statement index)
func (bi *Interpreter) resolve(t string) (int, int) {
	t = strings.TrimSpace(t)
	if isLabelName(t) {
		if pos, ok := bi.labels[t]; ok {
			return pos.li, pos.si
		}
		if _, isVar := bi.vars[t]; !isVar { // a numeric variable is still a valid computed target
			fail("NO LABEL " + t)
		}
	}
	n := int(bi.evalNum(t))
	idx, ok := bi.index[n]
	if !ok {
		fail(fmt.Sprintf("NO LINE %d", n))
	}
	return idx, 0
}

// *********************************************************************************
// AUTO [start][,step] : automatic line numbering (defaults 10,10)
// The LCD side (hardware.go) pre-fills the input line with AutoPrefix().
// BRK / ESC call StopAuto(); an unnumbered line also ends the mode.
// *********************************************************************************
func (bi *Interpreter) doAuto(rest string) {
	start, step := 10, 10
	p := newParser(bi, rest)
	if !p.eof() && p.peek() != ',' {
		start = int(numOf(p.parseExpr()))
	}
	if p.accept(',') {
		step = int(numOf(p.parseExpr()))
	}
	p.expectEnd()
	if start < 1 || start > 65535 || step < 1 {
		fail("BAD ARGUMENT")
	}
	bi.autoNext, bi.autoStep = start, step
	bi.autoOn.Store(true)
}

func (bi *Interpreter) autoAdvance(n int) {
	bi.autoNext = n + bi.autoStep
	if bi.autoNext > 65535 {
		bi.autoOn.Store(false)
	}
}

// AutoPrefix returns the text to pre-fill on the input line ("20 ") when AUTO is on
func (bi *Interpreter) AutoPrefix() (string, bool) {
	if !bi.autoOn.Load() {
		return "", false
	}
	return fmt.Sprintf("%d ", bi.autoNext), true
}

// StopAuto leaves AUTO mode; returns true if it was active
func (bi *Interpreter) StopAuto() bool { return bi.autoOn.Swap(false) }

// *********************************************************************************
// Pseudo memory : PEEK(addr) / POKE addr,value[,value...]
// The address space (0..65535) is a table of regions; each region is backed by
// callbacks, so a region can be the LCD screen, a machine parameter, etc.
// *********************************************************************************
type memRegion struct {
	base, size int
	read       func(off int) byte
	write      func(off int, v byte)
}

// MapMemory declares a region [base, base+size). read/write receive the offset
// inside the region. Regions must not overlap.
func (bi *Interpreter) MapMemory(base, size int, read func(off int) byte, write func(off int, v byte)) {
	bi.regions = append(bi.regions, memRegion{base, size, read, write})
}

func (bi *Interpreter) region(addr int) (*memRegion, int) {
	for i := range bi.regions {
		r := &bi.regions[i]
		if addr >= r.base && addr < r.base+r.size {
			return r, addr - r.base
		}
	}
	fail("BAD ADDRESS")
	return nil, 0
}

func (bi *Interpreter) peek(addr int) byte {
	r, off := bi.region(addr)
	if r.read == nil {
		return 0
	}
	return r.read(off)
}

func (bi *Interpreter) poke(addr int, v byte) {
	r, off := bi.region(addr)
	if r.write != nil {
		r.write(off, v)
	}
}

// POKE addr, v1 [, v2 ...] : consecutive addresses
func (bi *Interpreter) doPoke(rest string) {
	p := newParser(bi, rest)
	addr := int(numOf(p.parseExpr()))
	if !p.accept(',') {
		fail("SYNTAX ERROR")
	}
	for {
		v := numOf(p.parseExpr())
		if v < 0 || v > 255 {
			fail("BAD ARGUMENT")
		}
		bi.poke(addr, byte(int(v)))
		addr++
		if !p.accept(',') {
			break
		}
	}
	p.expectEnd()
}

// OnReset registers a function called by the RESET statement
// (each group of machine parameters registers its own).
func (bi *Interpreter) OnReset(f func()) { bi.resetHooks = append(bi.resetHooks, f) }

// *********************************************************************************
// RUN_DELAY : slows the interpreter down (vintage speed)
// 16-bit value HI*256+LO = microseconds waited after every statement (0 = full speed)
// Mapped in memory by hardware.go (RUN_DELAY_HI, RUN_DELAY_LO).
// *********************************************************************************
func (bi *Interpreter) ReadRunDelay(off int) byte {
	v := bi.runDelay.Load()
	if off == 0 {
		return byte(v >> 8) // RUN_DELAY_HI
	}
	return byte(v) // RUN_DELAY_LO
}

func (bi *Interpreter) WriteRunDelay(off int, b byte) {
	v := bi.runDelay.Load()
	if off == 0 {
		v = uint32(b)<<8 | v&0x00FF
	} else {
		v = v&0xFF00 | uint32(b)
	}
	bi.runDelay.Store(v)
}

func (bi *Interpreter) ResetRunDelay() { bi.runDelay.Store(0) }

// throttle waits RUN_DELAY microseconds (BRK interrupts long waits)
func (bi *Interpreter) throttle() {
	d := time.Duration(bi.runDelay.Load()) * time.Microsecond
	for d > 0 {
		step := d
		if step > 10*time.Millisecond {
			step = 10 * time.Millisecond
		}
		time.Sleep(step)
		d -= step
		if bi.brk.Load() {
			return // execLoop reports BREAK at the next statement
		}
	}
}

// *********************************************************************************
// Save / restore the whole pseudo memory (screen + parameters)
// *********************************************************************************

// MemChunk : the bytes of one memory region (JSON: Data is base64)
type MemChunk struct {
	Base int    `json:"base"`
	Data []byte `json:"data"`
}

// SnapshotMemory reads every mapped region through its read callback
func (bi *Interpreter) SnapshotMemory() []MemChunk {
	var out []MemChunk
	for _, r := range bi.regions {
		if r.read == nil {
			continue
		}
		data := make([]byte, r.size)
		for i := range data {
			data[i] = r.read(i)
		}
		out = append(out, MemChunk{Base: r.base, Data: data})
	}
	return out
}

// RestoreMemory writes saved bytes back through the write callbacks.
// Addresses that are no longer mapped are ignored (the layout may evolve).
func (bi *Interpreter) RestoreMemory(chunks []MemChunk) {
	for _, c := range chunks {
		for i, b := range c.Data {
			addr := c.Base + i
			for j := range bi.regions {
				r := &bi.regions[j]
				if addr >= r.base && addr < r.base+r.size {
					if r.write != nil {
						r.write(addr-r.base, b)
					}
					break
				}
			}
		}
	}
}

// *********************************************************************************
// ANS : last numeric result (set by PRINT, PRINT USING and assignments)
// Stored as the 8 bytes of a float64 so that it lives in the pseudo memory
// (ANS_0..ANS_7, most significant byte first) and is saved/restored with it.
// *********************************************************************************
func (bi *Interpreter) setAns(v Value) {
	if !v.IsStr {
		bi.ansBits.Store(math.Float64bits(v.N))
	}
}

func (bi *Interpreter) lastAns() float64 { return math.Float64frombits(bi.ansBits.Load()) }

func (bi *Interpreter) ReadAns(off int) byte {
	return byte(bi.ansBits.Load() >> (8 * uint(7-off)))
}

func (bi *Interpreter) WriteAns(off int, b byte) {
	shift := 8 * uint(7-off)
	v := bi.ansBits.Load()
	v = v&^(uint64(0xFF)<<shift) | uint64(b)<<shift
	bi.ansBits.Store(v)
}

func (bi *Interpreter) ResetAns() { bi.ansBits.Store(0) }

// *********************************************************************************
// AT x,y : the next PRINT is written at column x, row y (0-based) instead of
// scrolling the screen. A trailing ";" keeps the position for the next PRINT.
// *********************************************************************************
func (bi *Interpreter) doAt(rest string) {
	p := newParser(bi, rest)
	x := int(numOf(p.parseExpr()))
	if !p.accept(',') {
		fail("SYNTAX ERROR")
	}
	y := int(numOf(p.parseExpr()))
	p.expectEnd()
	if x < 0 || x >= displayCols || y < 0 || y >= displayRows {
		fail("BAD ARGUMENT")
	}
	bi.flush() // finish any pending line first
	bi.atX, bi.atY, bi.atSet = x, y, true
}

// endPrint finishes a PRINT: normal newline, or positioned output after AT
func (bi *Interpreter) endPrint(newline bool) {
	if bi.atSet {
		if newline {
			bi.putAt()
		}
		return
	}
	if newline {
		bi.newline()
	}
}

func (bi *Interpreter) putAt() {
	if bi.atFunc != nil {
		bi.atFunc(bi.atX, bi.atY, bi.out)
	} else {
		bi.printFunc(bi.out)
	}
	bi.out = ""
	bi.atSet = false
}

// *********************************************************************************
// EDIT n (or EDIT label) : puts line n on the input line so it can be modified;
// EXE then stores the modified line.
// *********************************************************************************
func (bi *Interpreter) doEdit(rest string) {
	t := strings.TrimSpace(rest)
	var n int
	if pos, ok := bi.labels[t]; ok && isLabelName(t) {
		n = bi.prog[pos.li].num // the line holding the label
	} else {
		n = int(bi.evalNum(t))
	}
	body, ok := bi.lines[n]
	if !ok {
		fail(fmt.Sprintf("NO LINE %d", n))
	}
	if bi.editFunc == nil {
		fail("NO EDITOR")
	}
	if !bi.editFunc(fmt.Sprintf("%d %s", n, body)) {
		fail("LINE TOO LONG")
	}
}