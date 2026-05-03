// Package config provides configuration data models for ClaudeGamepad-Win.
// Mirrors the original ClaudeGamepad's ButtonMapping.swift + SpeechSettings.swift.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// ---------------------------------------------------------------------------
// Paths
// ---------------------------------------------------------------------------

// AppDataDir returns %APPDATA%/ClaudeGamepad, creating it if needed.
func AppDataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		base = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
	}
	d := filepath.Join(base, "ClaudeGamepad")
	os.MkdirAll(d, 0700)
	return d
}

// ConfigPath returns the path to the user's config.json.
func ConfigPath() string { return filepath.Join(AppDataDir(), "config.json") }

// SpeechSettingsPath returns the path to speech_settings.json.
func SpeechSettingsPath() string { return filepath.Join(AppDataDir(), "speech_settings.json") }

// WhisperDataDir returns the whisper models directory.
func WhisperDataDir() string {
	d := filepath.Join(AppDataDir(), "whisper")
	os.MkdirAll(d, 0700)
	return d
}

// LoadConfig loads and returns the user's ButtonMapping, falling back to defaults.
func LoadConfig() (*ButtonMapping, error) {
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return DefaultMapping(), nil
	}
	m, err := ParseMapping(data)
	if err != nil {
		return DefaultMapping(), nil
	}
	return m, nil
}

// SaveConfig persists the ButtonMapping to disk.
func SaveConfig(m *ButtonMapping) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigPath(), data, 0644)
}

// LoadSpeechSettings loads speech configuration, falling back to defaults.
func LoadSpeechSettings() *SpeechSettings {
	data, err := os.ReadFile(SpeechSettingsPath())
	if err != nil {
		return DefaultSpeechSettings()
	}
	s := &SpeechSettings{}
	if err := json.Unmarshal(data, s); err != nil {
		return DefaultSpeechSettings()
	}
	return s
}

// SaveSpeechSettings persists the SpeechSettings to disk.
func SaveSpeechSettings(s *SpeechSettings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(SpeechSettingsPath(), data, 0644)
}
