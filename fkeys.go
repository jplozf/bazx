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
// configDir() : ~/.bazx
// *********************************************************************************
func configDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".bazx")
	}
	return ".bazx"
}

func fkeysPath() string { return filepath.Join(configDir(), "fkeys.json") }

// *********************************************************************************
// loadFKeys() : texts of the 6 programmable keys (defaults if no valid file)
// *********************************************************************************
func loadFKeys() [6]string {
	keys := defaultFKeys
	data, err := os.ReadFile(fkeysPath())
	if err != nil {
		return keys
	}
	var saved []string
	if json.Unmarshal(data, &saved) != nil {
		return keys
	}
	for i := 0; i < len(keys) && i < len(saved); i++ {
		keys[i] = saved[i] // an empty string = key deliberately disabled
	}
	return keys
}

// *********************************************************************************
// saveFKeys()
// *********************************************************************************
func saveFKeys(keys [6]string) error {
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(keys[:], "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(fkeysPath(), data, 0o644)
}