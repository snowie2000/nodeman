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
		// ensure the proxy process and any children see the active version paths
		setActiveEnv(tgt)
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

		// If the requested tool exists in the project-local version, run it.
		if existsInVersion(tool, tgt) {
			return runExecFromDir(tool, args, tgt)
		}

		// Tool not found in the active project version. Offer to install it
		// globally into that version using npm (assume package name == tool).
		fmt.Fprintf(os.Stderr, "%s not found in project node %s. Install globally into this version? [Y/n]: ", tool, v)
		rdr := bufio.NewReader(os.Stdin)
		line, _ := rdr.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" || strings.ToLower(line) == "y" || strings.ToLower(line) == "yes" {
			// run npm install -g <tool> inside the target version
			if err := runExecFromDir("npm", []string{"install", "-g", tool}, tgt); err != nil {
				return fmt.Errorf("failed to install %s: %w", tool, err)
			}
			// refresh shims so the new binary appears in shims
			_ = RefreshBinShims(tgt)
			return runExecFromDir(tool, args, tgt)
		}
		return fmt.Errorf("%s not found in project node %s", tool, v)
	}

	// fallback to global active version recorded in the active_version file
	cur := filepath.Clean(paths.ActiveVersionDir())
	// ensure the proxy process and any children see the active version paths
	setActiveEnv(cur)
	if cur == "" {
		return fmt.Errorf("no active version set")
	}
	// if the tool exists in the current active version, run it
	if existsInVersion(tool, cur) {
		return runExec(tool, args, cur)
	}
	// otherwise prompt to install into the current version
	fmt.Fprintf(os.Stderr, "%s not found in current node %s. Install globally into this version? [Y/n]: ", tool, cur)
	rdr := bufio.NewReader(os.Stdin)
	line, _ := rdr.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" || strings.ToLower(line) == "y" || strings.ToLower(line) == "yes" {
		if err := runExecFromDir("npm", []string{"install", "-g", tool}, cur); err != nil {
			return fmt.Errorf("failed to install %s: %w", tool, err)
		}
		_ = RefreshBinShims(cur)
		return runExec(tool, args, cur)
	}
	return fmt.Errorf("%s not found in current node %s", tool, cur)
}

// setActiveEnv prepends the active version locations to PATH in the current
// process environment and sets npm prefix variables so both the proxy and any
// child processes resolve binaries from the active version.
func setActiveEnv(cur string) {
	if cur == "" {
		return
	}
	var prefixEntries []string
	if runtime.GOOS == "windows" {
		prefixEntries = append(prefixEntries, cur)
		prefixEntries = append(prefixEntries, filepath.Join(cur, "node_modules", ".bin"))
	} else {
		prefixEntries = append(prefixEntries, filepath.Join(cur, "bin"))
		prefixEntries = append(prefixEntries, filepath.Join(cur, "lib", "node_modules", ".bin"))
	}
	sep := string(os.PathListSeparator)
	existing := os.Getenv("PATH")
	newPath := strings.Join(prefixEntries, sep)
	if existing != "" {
		newPath = newPath + sep + existing
	}
	_ = os.Setenv("PATH", newPath)
	// set npm prefix envs as well
	_ = os.Setenv("NPM_CONFIG_PREFIX", cur)
	_ = os.Setenv("npm_config_prefix", cur)
}

// existsInVersion checks whether `tool` is present in the given version
// directory. It uses the same candidates as runExecFromDir.
func existsInVersion(tool string, cur string) bool {
	candidates := []string{}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(cur, tool+".cmd"))
		candidates = append(candidates, filepath.Join(cur, tool+".exe"))
		candidates = append(candidates, filepath.Join(cur, tool))
	} else {
		candidates = append(candidates, filepath.Join(cur, "bin", tool))
		candidates = append(candidates, filepath.Join(cur, tool))
		candidates = append(candidates, filepath.Join(cur, "lib", "node_modules", ".bin", tool))
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return true
		}
	}
	return false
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

// runToolFromVersion removed; callers now use runExecFromDir with explicit path.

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
	candidates := []string{}
	if runtime.GOOS == "windows" {
		// try multiple candidates: <cur>\tool.cmd, <cur>\tool.exe, <cur>\tool
		candidates = append(candidates, filepath.Join(cur, tool+".cmd"))
		candidates = append(candidates, filepath.Join(cur, tool+".exe"))
		candidates = append(candidates, filepath.Join(cur, tool))
	} else {
		candidates = append(candidates, filepath.Join(cur, "bin", tool))
		candidates = append(candidates, filepath.Join(cur, tool))
		candidates = append(candidates, filepath.Join(cur, "lib", "node_modules", ".bin", tool))
	}
	found := false
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			exe = c
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("executable not found (tried: %v)", candidates)
	}

	cmd := exec.Command(exe, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Augment environment so that binaries installed into the active version
	// are found. Prepend the active version's bin and node_modules/.bin to PATH
	// and set npm prefix environment vars so future `npm -g` installs target
	// the active version directory.
	env := os.Environ()
	// build PATH prefix entries (platform-specific)
	var prefixEntries []string
	if runtime.GOOS == "windows" {
		// Windows: root (where npm and tools often live) + node_modules/.bin
		prefixEntries = append(prefixEntries, cur)
		prefixEntries = append(prefixEntries, filepath.Join(cur, "node_modules", ".bin"))
	} else {
		// Unix: bin + lib/node_modules/.bin
		prefixEntries = append(prefixEntries, filepath.Join(cur, "bin"))
		prefixEntries = append(prefixEntries, filepath.Join(cur, "lib", "node_modules", ".bin"))
	}

	// find existing PATH and prepend
	pathKey := "PATH"
	// On some systems PATH key may appear in different case; collect and replace
	var newEnv []string
	foundPath := false
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") || strings.HasPrefix(e, "Path=") {
			// extract existing value
			parts := strings.SplitN(e, "=", 2)
			existing := ""
			if len(parts) == 2 {
				existing = parts[1]
			}
			// build new path with prefix entries
			sep := string(os.PathListSeparator)
			newPath := strings.Join(prefixEntries, sep)
			if existing != "" {
				newPath = newPath + sep + existing
			}
			newEnv = append(newEnv, pathKey+"="+newPath)
			foundPath = true
		} else {
			newEnv = append(newEnv, e)
		}
	}
	if !foundPath {
		newEnv = append(newEnv, pathKey+"="+strings.Join(prefixEntries, string(os.PathListSeparator)))
	}

	// set npm prefix vars so `npm -g` writes into the active version prefix
	newEnv = append(newEnv, "NPM_CONFIG_PREFIX="+cur)
	newEnv = append(newEnv, "npm_config_prefix="+cur)

	cmd.Env = newEnv

	// Detect npm global install commands so we can refresh shims after
	// successful installs. This handles forms like: -g, --global, --location=global
	needRefresh := false
	if tool == "npm" {
		if isNpmGlobalInstall(args) {
			needRefresh = true
		}
	}

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			os.Exit(exitErr.ExitCode())
		}
		return err
	}

	if needRefresh {
		// best-effort refresh of shims for global bins
		_ = RefreshBinShims(cur)
	}
	return nil
}

// isNpmGlobalInstall inspects npm arguments and returns true when the
// invocation requests a global install (e.g. -g, --global, --location=global).
func isNpmGlobalInstall(args []string) bool {
	for _, a := range args {
		la := strings.ToLower(a)
		if la == "-g" || la == "--global" {
			return true
		}
		if strings.HasPrefix(la, "--global=") {
			return true
		}
		if strings.HasPrefix(la, "--location=") && strings.Contains(la, "global") {
			return true
		}
	}
	return false
}
