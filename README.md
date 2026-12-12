# BaZX

**BaZX** is an emulator of a vintage BASIC pocket computer, written in Go with the [Fyne](https://fyne.io) toolkit. It features a retro green LCD (5 rows × 80 columns), a virtual keyboard inspired by the Sharp PC-1500, and a classic line-numbered BASIC interpreter with a small "pseudo memory" that you can `PEEK` and `POKE` to control the machine itself.

> BaZX is an independent hobby project. It is inspired by the look and feel of 1980s pocket computers but is not affiliated with Sharp or any other manufacturer.

Project home: <https://github.com/jplozf/bazx>

---

## Features

- **Retro LCD display**: 5 rows × 80 columns, monospaced, with a blinking-style reverse-video cursor. Four rows show output, the last row is the input line. Long lines are wrapped, and a 500-line scrollback can be browsed.
- **Virtual keyboard** with a SHIFT layer, six programmable function keys, and a colored numeric pad. The physical keyboard works as well.
- **Classic BASIC interpreter**: line numbers, labels, strings, arrays, `FOR/NEXT`, `GOSUB`, `DATA/READ`, `PRINT USING`, `AUTO` line numbering and more.
- **Pseudo memory** (`PEEK` / `POKE`): the screen is mapped in memory, along with parameters such as LCD colors, execution speed, keyboard beep and auto power-off.
- **Persistence**: programs, programmable keys and the whole pseudo memory are saved in `~/.bazx` and restored at the next start.
- **Sound**: `BEEP frequency,duration` and an optional keyboard click.
- **Threaded execution**: programs run in the background; `BRK` / `Esc` stops them, and `INPUT` waits for the keyboard without freezing the window.

---

## Building

### Requirements

- Go 1.19 or newer
- A C compiler and the usual [Fyne prerequisites](https://docs.fyne.io/started/) for your platform
- Linux only: ALSA development headers for the sound output, e.g. `sudo apt install libasound2-dev`

### Build and run

```sh
git clone https://github.com/jplozf/bazx.git
cd bazx
go mod tidy
go build
./bazx
```

Dependencies are fetched by `go mod tidy`; the main ones are:

| Module | Used for |
|---|---|
| `fyne.io/fyne/v2` (2.6 or newer) | GUI |
| `github.com/ebitengine/oto/v3` | Sound (`BEEP`, keyboard click) |

BaZX uses the `fyne.Do` threading model. To silence the Fyne migration notice, add the following to a `FyneApp.toml` file at the root of the project:

```toml
[Details]
  Icon = "bazx.png"

[Migrations]
  fyneDo = true
```

---

## The machine

### Display

The LCD shows **80 columns × 5 rows**:

- rows 1–4: program and command output (scrollable)
- row 5: the prompt `>` and the line being typed; it scrolls horizontally for lines longer than the screen (up to 128 characters)

Two indicators appear in reverse video at the right end of the input row: **`S`** while `SHIFT` is active, and **`X`** while a program (or any command lasting more than about 150 ms) is running.

All typed text is upper case, except when `SHIFT` is active on the virtual keyboard (lower-case letters, useful inside quoted strings).

### Virtual keyboard

```
 [ F1 ][ F2 ][ F3 ][ F4 ][ F5 ][ F6 ]          programmable keys
 Q W E R T Y U I O P            |  7 8 9 /
 A S D F G H J K L ;            |  4 5 6 *
 Z X C V B N M , $ : ( )        |  1 2 3 -
 SHIFT  SPACE  ▲ ▼ ◄ ►  EXE     |  0 . = +
```

| Key | Normal | With `SHIFT` |
|---|---|---|
| Letters | upper case | lower case |
| `F1` … `F6` (top row) | programmable text (see `DEFKEY`) | `!` `"` `#` `$` `%` `&` |
| `/` `*` `-` `+` `=` | operators | `?` `^` `_` `@` `'` |
| `(` `)` | parentheses | `<` `>` |
| `EXE` | validate the line | `RUN` |
| `SPACE` | space | `BRK` (stop) |
| `$` | `$` | `OFF` (quit) |
| `▲` `▼` `◄` `►` | command history / cursor | `PGUP` `PGDN` `CLR` (backspace) `END` |

`SHIFT` applies to the next key only and the labels of the keys change on screen while it is active. Digits and `.` have no secondary function.

The six programmable keys insert a text when pressed. Their default texts are `PRINT `, `INPUT `, `GOTO `, `IF `, `THEN ` and `LIST_`. If the text contains an underscore `_`, it acts as an **Enter**: everything before it is typed and executed immediately (see `DEFKEY`).

### Physical keyboard

| Key | Action |
|---|---|
| Letters, digits, symbols | typed directly (all characters are available, no `SHIFT` layer needed) |
| `Enter` | `EXE` |
| `Esc` | `BRK` (stops a program, an `INPUT`, a `LIST` pause or `AUTO`) |
| `Backspace` / `Delete` | erase before / after the cursor |
| `←` `→` / `Home` `End` | move the cursor |
| `↑` `↓` | recall previous commands |
| `PageUp` `PageDown` | scroll the output |
| `F1` … `F6` | programmable keys |

---

## BASIC reference

Programs are made of numbered lines (1–65535). A line typed without a number is executed immediately. Several statements can share a line, separated by `:`. Typing only a line number deletes that line.

```
10 INPUT "NAME";N$
20 FOR I=1 TO 3
30 PRINT "HELLO ";N$;" ";I^2
40 NEXT I
RUN
```

### Program management

| Command | Description |
|---|---|
| `RUN [line\|label]` | run the program (variables are cleared) |
| `LIST [a][-][b]` | list the program, e.g. `LIST 10-50`; pauses with `-MORE-` every 4 lines |
| `NEW` | erase the program and the variables |
| `CLEAR` | clear the variables only |
| `EDIT n` | put line *n* (or the line holding a label) on the input line to modify it; `EXE` stores the result |
| `AUTO [start][,step]` | automatic line numbering (default `10,10`); `Esc` / `BRK` or an unnumbered line ends it |
| `SAVE "NAME"` / `LOAD "NAME"` | save / load a program (`~/.bazx/programs/NAME.BAS`) |
| `FILES` or `CAT` | list the saved programs |
| `HELP` | list the available commands |
| `RESET` | restore all the machine parameters of the pseudo memory to their initial values |
| `OFF` | quit the application |

### Statements

| Statement | Description |
|---|---|
| `REM text` | comment |
| `[LET] A=expr` | assignment (numbers: `A`, strings: `A$`, arrays: `A(3)`) |
| `PRINT list` / `? list` | print values; `;` joins, `,` jumps to the next 8-column zone, a trailing `;` suppresses the newline; `TAB(n)` is supported |
| `PRINT USING "fmt";list` | formatted output (see below) |
| `INPUT ["prompt";]var[,var...]` | read from the keyboard |
| `IF cond THEN line\|statement [ELSE line\|statement]` | conditional (`IF cond GOTO n` also works) |
| `GOTO target` / `GOSUB target` / `RETURN` | jumps and subroutines; a target is a line number, a numeric expression or a label |
| `FOR v=a TO b [STEP s]` / `NEXT [v[,v]]` | loops |
| `DIM A(n[,m])` | dimension arrays (up to 3 dimensions; an undeclared array is created with indices 0–10 on its first assignment, but reading one that does not exist gives `?UNDEFINED ARRAY`) |
| `DATA ...` / `READ var...` / `RESTORE` | inline data |
| `END` / `STOP` | end the program / stop with a message |
| `CLS` | clear the screen |
| `AT x,y` | the next `PRINT` is written at column *x*, row *y* (0-based) without scrolling the screen |
| `PAUSE list` | like `PRINT`, then waits about 0.85 s |
| `DELAY n` | wait *n* fiftieths of a second |
| `BEEP freq,ms` | play a tone (20–20000 Hz, 0–5000 ms) |
| `RANDOMIZE [seed]` | reseed the random generator |
| `DEFKEY n,"text"` | program function key *n* (1–6); `DEFKEY n` restores the default |
| `POKE addr,v[,v...]` | write bytes in the pseudo memory |
| `ANS` | display the last numeric result |

### Labels

A label is a name followed by `:` on a numbered line. It can be used instead of a line number:

```
10 PRINT "START"
20 GOSUB SHOW:
30 GOTO FIN:
40 SHOW: PRINT "HELLO": RETURN
50 FIN: PRINT "DONE"
```

Label names use letters, digits and `_` (starting with a letter), are case-insensitive and cannot be a BASIC keyword. `RUN SHOW` also starts at a label.

### Operators

From lowest to highest precedence: `OR`, `AND`, `NOT`, comparisons (`=` `<>` `<` `>` `<=` `>=`), `+ -`, `* / MOD`, unary `-`, `^`.
True is `-1` and false is `0`; `AND`, `OR` and `NOT` are bitwise. `+` also concatenates strings.

### Functions

| Group | Functions |
|---|---|
| Numeric | `ABS INT FRAC SGN SQR SIN COS TAN ATN ASIN` (`ASN`) `ACOS` (`ACS`) `EXP LN LOG` (base 10) `RND PI TIMER` |
| Strings | `LEN ASC VAL CHR$ STR$ LEFT$ RIGHT$ MID$` |
| System | `TIME$` `DATE$` `VERSION$` `INKEY$` `PEEK(addr)` `ANS` |

`PI`, `RND`, `TIMER`, `TIME$`, `DATE$`, `VERSION$`, `INKEY$` and `ANS` are written without parentheses. Angles are in radians.

### Reading the keyboard: `INKEY$`

`INKEY$` returns the next key pressed while a program is running, or an empty string if no key is waiting. It never blocks. Keys pressed during a run are queued (up to 32) instead of being typed on the input line.

| Key | Value |
|---|---|
| letters, digits, symbols | the character (upper case, lower case with `SHIFT`) |
| `Enter` / `EXE` | 13 |
| `Backspace` / `CLR` | 8 |
| `Delete` | 127 |
| `◄` `►` `▲` `▼` | 28 29 30 31 |
| `F1` … `F6` | 129 … 134 (with `SHIFT`: `!` `"` `#` `$` `%` `&`) |

```basic
10 PRINT "PRESS A KEY (Q TO QUIT)"
20 K$=INKEY$
30 IF K$="" THEN 20
40 IF K$="Q" THEN END
50 PRINT K$;" ";ASC(K$)
60 GOTO 20
```

### `PRINT USING`

| Format | Meaning |
|---|---|
| `#` | a digit position |
| `.` | decimal point |
| `,` | thousands separator |
| `+` | (before a field) always show the sign |
| `&` | a string field, one `&` per character |

```
PRINT USING "###.##";3.14159          →   3.14
PRINT USING "TOTAL: #,###";1234       → TOTAL: 1,234
```

A number that does not fit its field is preceded by `%`.

### Errors

Errors are short and include the line number when a program is running, e.g. `?TYPE MISMATCH IN 120`. Typical messages: `SYNTAX ERROR`, `TYPE MISMATCH`, `DIV BY ZERO`, `BAD ARGUMENT`, `BAD SUBSCRIPT`, `UNDEFINED ARRAY`, `NO LINE n`, `NO LABEL x`, `OUT OF DATA`, `NEXT W/O FOR`, `RETURN W/O GOSUB`, `BAD ADDRESS`, `BREAK`.

---

## Pseudo memory

The pseudo memory is accessed with `PEEK(address)` (returns 0–255) and `POKE address,value[,value...]`. Unmapped addresses give `?BAD ADDRESS`.

| Address | Name | Description | Default |
|---|---|---|---|
| 16384 – 16783 | screen | 5 × 80 characters, address = `16384 + row*80 + column` (rows 0–3: output, row 4: input line) | |
| 16784 | `BG_R` | LCD background, red | 155 |
| 16785 | `BG_G` | LCD background, green | 176 |
| 16786 | `BG_B` | LCD background, blue | 117 |
| 16787 | `FG_R` | LCD text, red | 26 |
| 16788 | `FG_G` | LCD text, green | 36 |
| 16789 | `FG_B` | LCD text, blue | 16 |
| 16790 | `RUN_DELAY_HI` | execution delay per statement, high byte | 0 |
| 16791 | `RUN_DELAY_LO` | execution delay per statement, low byte (value = HI×256+LO, in microseconds) | 0 |
| 16792 | `LCD_ONLY_FLAG` | 0 = normal, other = show the LCD only (no keyboard) | 0 |
| 16793 – 16800 | `ANS` | last numeric result (8 bytes, IEEE 754 float64, most significant byte first) | 0 |
| 16801 | `KBD_BEEP_FLAG` | 0 = silent keys, other = beep on each key press | 0 |
| 16802 | `AUTO_OFF_FLAG` | 0 = no auto power-off, other = enabled | 0 |
| 16803 | `AUTO_OFF_LO` | idle delay in seconds, low byte | 88 |
| 16804 | `AUTO_OFF_HI` | idle delay in seconds, high byte (default 600 s) | 2 |

Examples:

```basic
POKE 16384, ASC("*")                 REM a star in the top-left corner
POKE 16784, 0, 0, 0                  REM black background
POKE 16787, 0, 255, 0                REM bright green text
POKE 16790, 39, 16                   REM 10 ms per statement: a "vintage" speed
POKE 16801, 1                        REM key click on
POKE 16802, 1, 44, 1                 REM auto power-off after 300 s of inactivity
RESET                                REM back to the initial values
```

`RESET` restores every parameter of the table above (the screen content is left untouched). Auto power-off never triggers while a program is running or an `INPUT` is waiting.

---

## Files and persistence

Everything is stored in `~/.bazx`:

| Path | Content |
|---|---|
| `~/.bazx/programs/*.BAS` | programs saved with `SAVE` |
| `~/.bazx/fkeys.json` | texts of the six programmable keys (`DEFKEY`) |
| `~/.bazx/memory.json` | the whole pseudo memory (screen and parameters), written when the application quits and restored at startup |

To start from a clean machine, delete `~/.bazx/memory.json`. If you quit with `LCD_ONLY_FLAG` set, the keyboard stays hidden at the next start: type `RESET` on the physical keyboard to get it back.

---

## Project layout

| File | Role |
|---|---|
| `bazx.go` | entry point, window and event wiring |
| `hardware.go` | LCD, virtual keyboard, input handling, pseudo memory devices |
| `interpreter.go` | BASIC interpreter |
| `ui.go` | retro LCD theme and colors |
| `config.go` | application constants |
| `beep.go` | sound output |
| `fkeys.go` | persistence of the programmable keys |
| `memory.go` | persistence of the pseudo memory |
| `version/` | build information (`version.GetBuildInfo()`) |
| `bazx.png` | application icon |

---

## Extending the machine

The interpreter knows nothing about the GUI. It talks to it through a few callbacks (`SetInputFunc`, `SetClearFunc`, `SetBeepFunc`, `SetOffFunc`, `SetDefKeyFunc`, `SetVersionFunc`) and through the pseudo memory:

```go
// declare a new group of bytes at a given address
interp.MapMemory(base, size, readFunc, writeFunc)

// make RESET restore it
interp.OnReset(resetFunc)
```

Anything registered with `MapMemory` becomes reachable with `PEEK` / `POKE` and is automatically saved and restored with the rest of the memory.
