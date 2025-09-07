package proxy

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"nodeman/internal/install"
	"nodeman/internal/paths"
)

// Run executes the real tool from the current version. It is intended to be
// used by a standalone proxy binary (cmd project) which calls this library.
// It supports per-project configuration by searching upwards for a `.nodeman`
// file that can specify a version (JSON or simple key=value). If a project
// version is specified but not installed, the user is prompted to install it.
func Run(tool string, args []string) error {
	// 1) check for project-local .nodeman with a version
	if v := findProjectVersion(); v != "" {
		// ensure installed
		v = strings.TrimPrefix(v, "v")
		tgt := filepath.Join(paths.VersionsDir(), v)
		if _, err := os.Stat(tgt); os.IsNotExist(err) {
			// prompt user to install
			fmt.Fprintf(os.Stderr, "project requests node version %s which is not installed. Install now? [Y/n]: ", v)
			rdr := bufio.NewReader(os.Stdin)
			line, _ := rdr.ReadString('\n')
			line = strings.TrimSpace(line)
			if line == "" || strings.ToLower(line) == "y" || strings.ToLower(line) == "yes" {
				if err := install.Install(v); err != nil {
					return fmt.Errorf("install failed: %w", err)
				}
			} else {
				return fmt.Errorf("version %s not installed", v)
			}
		}

		// use the project-local version
		return runToolFromVersion(tool, args, v)
	}

	// fallback to global current
	cur := filepath.Clean(paths.CurrentSymlink())
	return runExec(tool, args, cur)
}

func findProjectVersion() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}

	// (top-level wrapper added below)
	for {
		cand := filepath.Join(dir, ".nodeman")
		if _, err := os.Stat(cand); err == nil {
			// read file
			b, err := os.ReadFile(cand)
			if err != nil {
				return ""
			}
			// try JSON first
			var m map[string]string
			if err := json.Unmarshal(b, &m); err == nil {
				if v, ok := m["version"]; ok {
					return v
				}
				if v, ok := m["node"]; ok {
					return v
				}
			}
			// fallback to simple key=value lines
			rd := bufio.NewReader(strings.NewReader(string(b)))
			for {
				line, err := rd.ReadString('\n')
				if err != nil && err != io.EOF {
					break
				}
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "#") || line == "" {
					if err == io.EOF {
						break
					}
					continue
				}
				if kv := strings.SplitN(line, "=", 2); len(kv) == 2 {
					key := strings.TrimSpace(kv[0])
					val := strings.TrimSpace(kv[1])
					if key == "version" || key == "node" {
						return val
					}
				}
				if err == io.EOF {
					break
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func runToolFromVersion(tool string, args []string, version string) error {
	verDir := filepath.Join(paths.VersionsDir(), strings.TrimPrefix(version, "v"))
	return runExecFromDir(tool, args, verDir)
}

// GetProjectVersion returns the project-local version found by searching for
// a .nodeman file upward from the current directory. Returns empty string if
// none found.
func GetProjectVersion() string {
	return findProjectVersion()
}

func runExec(tool string, args []string, cur string) error {
	return runExecFromDir(tool, args, cur)
}

func runExecFromDir(tool string, args []string, cur string) error {
	var exe string
	if runtime.GOOS == "windows" {
		// npm and npx in Windows distributions are batch files: npm.cmd / npx.cmd
		if tool == "npm" || tool == "npx" {
			exe = filepath.Join(cur, tool+".cmd")
		} else {
			exe = filepath.Join(cur, tool+".exe")
		}
	} else {
		exe = filepath.Join(cur, "bin", tool)
	}
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("executable not found: %s", exe)
	}

	cmd := exec.Command(exe, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}
	return nil
}
