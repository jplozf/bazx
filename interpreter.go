package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// --- BASIC INTERPRETER CORE ---

type Interpreter struct {
	lines     map[int]string // Store lines: lineNum -> code statement
	vars      map[string]float64
	printFunc func(string) // Output callback to LCD screen
}

func NewInterpreter(outputFn func(string)) *Interpreter {
	return &Interpreter{
		lines:     make(map[int]string),
		vars:      make(map[string]float64),
		printFunc: outputFn,
	}
}

// ProcessLine handles direct commands vs line-numbered code statements
func (bi *Interpreter) ProcessLine(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" {
		return
	}

	parts := strings.SplitN(line, " ", 2)
	lineNum, err := strconv.Atoi(parts[0])

	// Case 1: Line number provided (e.g., "10 PRINT A") -> Edit Program Memory
	if err == nil {
		if len(parts) == 1 || strings.TrimSpace(parts[1]) == "" {
			delete(bi.lines, lineNum) // Delete line if empty
		} else {
			bi.lines[lineNum] = strings.TrimSpace(parts[1])
		}
		return
	}

	// Case 2: Direct Mode Execution (e.g., "RUN", "PRINT 5+2", "LET A=10")
	bi.executeStatement(line)
}

func (bi *Interpreter) RunProgram() {
	if len(bi.lines) == 0 {
		return
	}

	// Sort line numbers sequentially
	nums := make([]int, 0, len(bi.lines))
	for n := range bi.lines {
		nums = append(nums, n)
	}
	sort.Ints(nums)

	// Execute sequentially with basic GOTO support
	pc := 0
	for pc < len(nums) {
		lineNum := nums[pc]
		stmt := bi.lines[lineNum]

		// Check for GOTO
		if strings.HasPrefix(strings.ToUpper(stmt), "GOTO") {
			targetStr := strings.TrimSpace(stmt[4:])
			target, err := strconv.Atoi(targetStr)
			if err == nil {
				idx := sort.SearchInts(nums, target)
				if idx < len(nums) && nums[idx] == target {
					pc = idx
					continue
				} else {
					bi.printFunc(fmt.Sprintf("ERR: NO LINE %d", target))
					return
				}
			}
		}

		bi.executeStatement(stmt)
		pc++
	}
}

func (bi *Interpreter) executeStatement(stmt string) {
	tokens := strings.Fields(stmt)
	if len(tokens) == 0 {
		return
	}

	cmd := strings.ToUpper(tokens[0])

	switch cmd {
	case "RUN":
		bi.RunProgram()

	case "LIST":
		nums := make([]int, 0, len(bi.lines))
		for n := range bi.lines {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		for _, n := range nums {
			bi.printFunc(fmt.Sprintf("%d %s", n, bi.lines[n]))
		}

	case "NEW", "CLR":
		bi.lines = make(map[int]string)
		bi.vars = make(map[string]float64)
		bi.printFunc("READY")

	case "PRINT":
		expr := strings.TrimSpace(stmt[5:])
		val := bi.evalExpr(expr)
		bi.printFunc(fmt.Sprintf("%g", val))

	case "LET":
		expr := strings.TrimSpace(stmt[3:])
		parts := strings.Split(expr, "=")
		if len(parts) == 2 {
			varName := strings.ToUpper(strings.TrimSpace(parts[0]))
			val := bi.evalExpr(parts[1])
			bi.vars[varName] = val
		}

	default:
		// Implicit LET assignment (e.g. "A = 5")
		if strings.Contains(stmt, "=") {
			parts := strings.Split(stmt, "=")
			varName := strings.ToUpper(strings.TrimSpace(parts[0]))
			val := bi.evalExpr(parts[1])
			bi.vars[varName] = val
		} else {
			bi.printFunc("SYNTAX ERROR")
		}
	}
}

// Minimal mathematical expression evaluator
func (bi *Interpreter) evalExpr(expr string) float64 {
	expr = strings.TrimSpace(expr)

	// Check if it's a numeric literal
	if val, err := strconv.ParseFloat(expr, 64); err == nil {
		return val
	}

	// Check if it's a variable reference
	if val, ok := bi.vars[strings.ToUpper(expr)]; ok {
		return val
	}

	// Simple addition evaluator (+)
	if strings.Contains(expr, "+") {
		parts := strings.SplitN(expr, "+", 2)
		return bi.evalExpr(parts[0]) + bi.evalExpr(parts[1])
	}

	// Simple multiplication evaluator (*)
	if strings.Contains(expr, "*") {
		parts := strings.SplitN(expr, "*", 2)
		return bi.evalExpr(parts[0]) * bi.evalExpr(parts[1])
	}

	return 0
}
