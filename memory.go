package main

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
	"encoding/json"
	"os"
	"path/filepath"
)

// *********************************************************************************
// memoryPath() : ~/.bazx/memory.json
// *********************************************************************************
func memoryPath() string { return filepath.Join(configDir(), "memory.json") }

// *********************************************************************************
// saveMemory() : called when the application quits
// *********************************************************************************
func (h *HandheldComputer) saveMemory() error {
	data, err := json.Marshal(h.interpreter.SnapshotMemory())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(memoryPath(), data, 0o644)
}

// *********************************************************************************
// restoreMemory() : called at startup, after initDisplay()
// *********************************************************************************
func (h *HandheldComputer) restoreMemory() {
	data, err := os.ReadFile(memoryPath())
	if err != nil {
		return
	}
	var chunks []MemChunk
	if json.Unmarshal(data, &chunks) != nil {
		return
	}

	// one single redraw at the end instead of one per restored byte
	h.mu.Lock()
	h.noRefresh = true
	h.mu.Unlock()

	h.interpreter.RestoreMemory(chunks)

	h.mu.Lock()
	h.noRefresh = false
	h.refreshLocked()
	h.mu.Unlock()
}