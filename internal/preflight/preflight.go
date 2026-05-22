// Package preflight checks that all required system and Python dependencies are
// present before the pipeline runs, and prints OS-specific install instructions
// for anything that is missing.
package preflight

import (
	"bytes"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// Check runs all dependency checks and returns a combined error if anything is
// missing. Call this once at startup before doing any real work.
func Check() error {
	os := detectOS()
	var missing []string

	for _, dep := range systemDeps {
		if !commandExists(dep.binary) {
			missing = append(missing, dep.message(os))
		}
	}

	whisperOK, whisperMsg := checkWhisper(os)
	if !whisperOK {
		missing = append(missing, whisperMsg)
	}

	if len(missing) == 0 {
		return nil
	}

	var b strings.Builder
	b.WriteString("missing required dependencies — install them and re-run:\n\n")
	for _, msg := range missing {
		b.WriteString(msg)
		b.WriteString("\n")
	}
	return fmt.Errorf("%s", strings.TrimRight(b.String(), "\n"))
}

// ─── OS detection ────────────────────────────────────────────────────────────

type detectedOS int

const (
	osMacOS detectedOS = iota
	osLinuxDebian
	osLinuxArch
	osLinuxFedora
	osLinuxGeneric
	osUnsupported
)

func detectOS() detectedOS {
	switch runtime.GOOS {
	case "darwin":
		return osMacOS
	case "linux":
		return detectLinuxDistro()
	default:
		return osUnsupported
	}
}

func detectLinuxDistro() detectedOS {
	// Try lsb_release first
	if out, err := exec.Command("lsb_release", "-is").Output(); err == nil {
		id := strings.ToLower(strings.TrimSpace(string(out)))
		switch {
		case strings.Contains(id, "ubuntu"), strings.Contains(id, "debian"):
			return osLinuxDebian
		case strings.Contains(id, "arch"), strings.Contains(id, "manjaro"):
			return osLinuxArch
		case strings.Contains(id, "fedora"), strings.Contains(id, "rocky"), strings.Contains(id, "centos"), strings.Contains(id, "rhel"):
			return osLinuxFedora
		}
	}
	// Fall back to /etc/os-release
	if out, err := exec.Command("sh", "-c", "grep -i ^ID= /etc/os-release 2>/dev/null").Output(); err == nil {
		id := strings.ToLower(strings.TrimSpace(string(out)))
		switch {
		case strings.Contains(id, "ubuntu"), strings.Contains(id, "debian"):
			return osLinuxDebian
		case strings.Contains(id, "arch"), strings.Contains(id, "manjaro"):
			return osLinuxArch
		case strings.Contains(id, "fedora"), strings.Contains(id, "rhel"), strings.Contains(id, "centos"):
			return osLinuxFedora
		}
	}
	return osLinuxGeneric
}

// ─── System dependency checks ─────────────────────────────────────────────────

type systemDep struct {
	binary  string
	message func(detectedOS) string
}

var systemDeps = []systemDep{
	{
		binary: "ffmpeg",
		message: func(os detectedOS) string {
			return formatInstall("ffmpeg", os, map[detectedOS]string{
				osMacOS:        "brew install ffmpeg",
				osLinuxDebian:  "sudo apt-get update && sudo apt-get install -y ffmpeg",
				osLinuxArch:    "sudo pacman -S --noconfirm ffmpeg",
				osLinuxFedora:  "sudo dnf install -y ffmpeg",
				osLinuxGeneric: "install ffmpeg using your distro's package manager",
				osUnsupported:  "install ffmpeg from https://ffmpeg.org/download.html",
			})
		},
	},
	{
		binary: "ffprobe",
		message: func(os detectedOS) string {
			// ffprobe ships with ffmpeg — only show a note if it is somehow absent
			return formatInstall("ffprobe (part of ffmpeg)", os, map[detectedOS]string{
				osMacOS:        "brew install ffmpeg",
				osLinuxDebian:  "sudo apt-get install -y ffmpeg",
				osLinuxArch:    "sudo pacman -S --noconfirm ffmpeg",
				osLinuxFedora:  "sudo dnf install -y ffmpeg",
				osLinuxGeneric: "install ffmpeg using your distro's package manager",
				osUnsupported:  "install ffmpeg from https://ffmpeg.org/download.html",
			})
		},
	},
	{
		binary: "python3",
		message: func(os detectedOS) string {
			return formatInstall("python3", os, map[detectedOS]string{
				osMacOS:        "brew install python",
				osLinuxDebian:  "sudo apt-get install -y python3 python3-pip",
				osLinuxArch:    "sudo pacman -S --noconfirm python python-pip",
				osLinuxFedora:  "sudo dnf install -y python3 python3-pip",
				osLinuxGeneric: "install python3 using your distro's package manager",
				osUnsupported:  "install python3 from https://www.python.org/downloads/",
			})
		},
	},
}

func commandExists(binary string) bool {
	_, err := exec.LookPath(binary)
	return err == nil
}

// ─── Python / Whisper checks ──────────────────────────────────────────────────

func checkWhisper(os detectedOS) (bool, string) {
	hasFaster := pythonImportExists("faster_whisper")
	hasOpenAI := pythonImportExists("whisper")

	if hasFaster || hasOpenAI {
		return true, ""
	}

	pip := pipInstallPrefix(os)
	msg := fmt.Sprintf(
		"whisper (transcription runtime) — install at least one of:\n"+
			"    %s faster-whisper        # recommended\n"+
			"    %s openai-whisper        # fallback",
		pip, pip,
	)
	return false, msg
}

func pythonImportExists(module string) bool {
	var stderr bytes.Buffer
	cmd := exec.Command("python3", "-c", fmt.Sprintf("import %s", module))
	cmd.Stderr = &stderr
	return cmd.Run() == nil
}

func pipInstallPrefix(os detectedOS) string {
	// On some Linux setups pip3 is needed; on macOS both work
	if os == osMacOS {
		return "pip3 install"
	}
	return "python3 -m pip install"
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func formatInstall(name string, os detectedOS, instructions map[detectedOS]string) string {
	cmd, ok := instructions[os]
	if !ok {
		cmd = instructions[osLinuxGeneric]
	}
	return fmt.Sprintf("%-30s →  %s", name, cmd)
}
