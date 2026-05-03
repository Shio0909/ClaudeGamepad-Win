//go:build windows

package input

import (
	"bytes"
	"fmt"
	"os/exec"
)

// setClipboard writes text to the Windows clipboard by shelling out to
// clip.exe, the built-in Windows clipboard utility.  This avoids unsafe
// pointer gymnastics and is reliable across all Windows versions.
func setClipboard(text string) error {
	cmd := exec.Command("clip")
	cmd.Stdin = bytes.NewReader([]byte(text))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clip: %w", err)
	}
	return nil
}
