package paths

import (
	"os"
	"path/filepath"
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
	return filepath.Join(CurrentSymlink(), "bin")
}
