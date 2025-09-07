package paths

import (
	"os"
	"path/filepath"
	"strings"
)

// RootDir returns the directory where versions will be installed. Use
// %USERPROFILE%\.nodeman on Windows, or $HOME/.nodeman on other OS.
func RootDir() string {
	if v := os.Getenv("NODMAN_DIR"); v != "" {
		return v
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		return filepath.Join(home, ".nodeman")
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".nodeman")
	}
	// fallback to current dir
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, ".nodeman")
}

func VersionsDir() string {
	return filepath.Join(RootDir(), "versions")
}

func CurrentSymlink() string {
	return filepath.Join(RootDir(), "current")
}

// ShimsDir is the directory that should be added to PATH and contains our
// proxy executables (node, npm...).
func ShimsDir() string {
	return filepath.Join(RootDir(), "shims")
}

// CurrentBin returns the bin directory inside the current active version.
func CurrentBin() string {
	// derive bin from active version directory (no 'current' copy used)
	return filepath.Join(ActiveVersionDir(), "bin")
}

// ActiveVersionFile returns the path to the file that stores the active
// version name. We prefer reading/writing this marker instead of creating
// a 'current' directory; the proxy resolves versions by name at runtime.
func ActiveVersionFile() string {
	return filepath.Join(RootDir(), "active_version")
}

// ActiveVersionName returns the active version name recorded in the
// active_version file, or empty string if none is set.
func ActiveVersionName() string {
	p := ActiveVersionFile()
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ActiveVersionDir returns the filesystem path to the active version's
// installation directory (versions/<name>) or empty string if not set.
func ActiveVersionDir() string {
	name := ActiveVersionName()
	if name == "" {
		return ""
	}
	return filepath.Join(VersionsDir(), name)
}
