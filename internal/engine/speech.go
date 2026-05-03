package engine

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ---------------------------------------------------------------------------
// SpeechEngine interface
// ---------------------------------------------------------------------------

// SpeechEngine handles voice input.  Implementations are selected at
// runtime based on SpeechEngineType (system SAPI vs local whisper.cpp).
type SpeechEngine interface {
	// StartListening begins capturing audio and transcribing.  It should
	// call the associated Manager callbacks (OnAudioLevel, OnSpeechResult)
	// as results arrive.
	StartListening(ctx context.Context) error

	// StopListening cancels the current recording session.
	StopListening()
}

// ---------------------------------------------------------------------------
// Windows SAPI implementation (via COM / ISpRecognizer)
// ---------------------------------------------------------------------------

//go:generate go run golang.org/x/sys/windows/mkwinsyscall -output zspeech.go speech.go

// SAPIEngine uses the Windows built-in speech recognition engine via
// the SAPI COM interface.  It is always available on Windows 8+ and runs
// entirely offline.
type SAPIEngine struct {
	manager *Manager // callback target
	ctx     context.Context
	cancel  context.CancelFunc
	running bool
}

// NewSAPIEngine creates a SAPI-based speech engine.
func NewSAPIEngine(mgr *Manager) *SAPIEngine {
	return &SAPIEngine{manager: mgr}
}

// StartListening runs the PowerShell-based speech recognition sandbox.
// This approach avoids COM interop complexity by shelling out to the
// built-in System.Speech PowerShell module.
func (s *SAPIEngine) StartListening(ctx context.Context) error {
	if s.running {
		return nil
	}
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.running = true

	go func() {
		defer func() { s.running = false }()

		// PowerShell script: load System.Speech, listen for one utterance.
		script := `
Add-Type -AssemblyName System.Speech
$recognizer = New-Object System.Speech.Recognition.SpeechRecognitionEngine
$grammar = New-Object System.Speech.Recognition.DictationGrammar
$recognizer.LoadGrammar($grammar)
$recognizer.SetInputToDefaultAudioDevice()
try {
	$result = $recognizer.Recognize([TimeSpan]::FromSeconds(15))
	if ($result) { Write-Output $result.Text }
} catch {
	Write-Output "__ERROR__"
}
`
		cmd := exec.CommandContext(s.ctx, "powershell", "-NoProfile", "-Command", script)
		var out bytes.Buffer
		cmd.Stdout = &out

		// Simulate audio-level "heartbeats" while running.
		go s.heartbeat()

		err := cmd.Run()
		if err != nil && !strings.Contains(err.Error(), "canceled") {
			s.manager.OnSpeechResult("")
			return
		}

		text := strings.TrimSpace(out.String())
		if text == "" || text == "__ERROR__" {
			s.manager.OnSpeechResult("")
			return
		}
		s.manager.OnSpeechResult(text)
	}()

	return nil
}

func (s *SAPIEngine) StopListening() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *SAPIEngine) heartbeat() {
	// Send periodic audio-level updates so the waveform shows activity.
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			// Simple simulated level (sine wave)
			t := float64(time.Now().UnixMilli()) / 1000.0
			level := 0.3 + 0.4*math.Abs(math.Sin(t*3.0))
			s.manager.OnAudioLevel(level)
		}
	}
}

// ---------------------------------------------------------------------------
// Default speech factory
// ---------------------------------------------------------------------------

// NewSpeechEngine creates the appropriate speech engine from settings.
func NewSpeechEngine(mgr *Manager) SpeechEngine {
	scfg := mgr.scfg
	switch scfg.EngineType {
	case "Whisper (local whisper.cpp)", "whisper":
		return NewWhisperEngine(mgr)
	default:
		return NewSAPIEngine(mgr)
	}
}

// ---------------------------------------------------------------------------
// Wave input utility (kept here for whisper engine reuse)
// ---------------------------------------------------------------------------

var (
	winmm = windows.NewLazySystemDLL("winmm.dll")
	procWaveInOpen      = winmm.NewProc("waveInOpen")
	procWaveInStart     = winmm.NewProc("waveInStart")
	procWaveInStop      = winmm.NewProc("waveInStop")
	procWaveInClose     = winmm.NewProc("waveInClose")
	procWaveInReset     = winmm.NewProc("waveInReset")
	procWaveInUnprepareHeader = winmm.NewProc("waveInUnprepareHeader")
	procWaveInPrepareHeader   = winmm.NewProc("waveInPrepareHeader")
	procWaveInAddBuffer       = winmm.NewProc("waveInAddBuffer")
)

const (
	waveFormatPCM = 1
	waveMapMapper = 0x0001
	whdrDone      = 0x0001

	// Silence threshold — RMS below this is considered silence.
	silenceRMS = 0.01
	// Silence duration before auto-stopping (seconds).
	silenceDuration = 1.5
	// Max recording duration (seconds).
	maxRecordingDuration = 30
)

// wavHeader represents a WAV file header.
type wavHeader struct {
	ChunkID       [4]byte // "RIFF"
	ChunkSize     uint32
	Format        [4]byte // "WAVE"
	Subchunk1ID   [4]byte // "fmt "
	Subchunk1Size uint32
	AudioFormat   uint16
	NumChannels   uint16
	SampleRate    uint32
	ByteRate      uint32
	BlockAlign    uint16
	BitsPerSample uint16
	Subchunk2ID   [4]byte // "data"
	Subchunk2Size uint32
}

func buildWAV(samples []int16, sampleRate uint32) []byte {
	numSamples := uint32(len(samples))
	dataSize := numSamples * 2 // 16-bit mono

	hdr := wavHeader{
		ChunkID:       [4]byte{'R', 'I', 'F', 'F'},
		ChunkSize:     36 + dataSize,
		Format:        [4]byte{'W', 'A', 'V', 'E'},
		Subchunk1ID:   [4]byte{'f', 'm', 't', ' '},
		Subchunk1Size: 16,
		AudioFormat:   1, // PCM
		NumChannels:   1, // mono
		SampleRate:    sampleRate,
		ByteRate:      sampleRate * 2, // 16-bit mono
		BlockAlign:    2,
		BitsPerSample: 16,
		Subchunk2ID:   [4]byte{'d', 'a', 't', 'a'},
		Subchunk2Size: dataSize,
	}

	buf := new(bytes.Buffer)
	// Write header (little-endian)
	windowsS := (*[44]byte)(unsafe.Pointer(&hdr))
	buf.Write(windowsS[:])

	// Write samples (little-endian 16-bit)
	for _, s := range samples {
		buf.WriteByte(byte(s & 0xFF))
		buf.WriteByte(byte(s >> 8))
	}
	return buf.Bytes()
}

// rms computes the root-mean-square of 16-bit audio samples, normalized 0-1.
func rmsSamples(samples []int16) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		v := float64(s) / 32768.0
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(samples)))
}

// execPath searches for a binary in common locations and PATH.
func execPath(candidates ...string) string {
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		// Also check absolute paths
		if _, err := windows.UTF16PtrFromString(name); err == nil {
			// Try running it via cmd
			check := exec.Command("cmd", "/c", "where", name)
			if out, err := check.Output(); err == nil {
				first := strings.Split(strings.TrimSpace(string(out)), "\r\n")[0]
				if first != "" {
					return first
				}
			}
		}
	}
	return ""
}

// findWhisperBinary locates the whisper.cpp CLI on this system.
func findWhisperBinary() string {
	return execPath(
		"whisper-cli.exe",
		"whisper-cpp.exe",
		"whisper.exe",
		`C:\ProgramData\chocolatey\bin\whisper-cli.exe`,
	)
}

// isEmptyOrWhitespace returns true if text is blank.
func isEmptyOrWhitespace(s string) bool {
	return strings.TrimSpace(s) == ""
}

// fmtDur formats a time.Duration as "Xs" for display.
func fmtDur(d time.Duration) string {
	return fmt.Sprintf("%.0fs", d.Seconds())
}
