package versions

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nodeman/internal/install"
	"nodeman/internal/paths"
	"nodeman/internal/proxy"
	"nodeman/internal/term"
)

// PrintInstalled lists installed versions under the versions directory.
func PrintInstalled() error {
	dir := paths.VersionsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("no versions installed")
			return nil
		}
		return err
	}
	// read global active marker
	activePath := filepath.Join(paths.RootDir(), "active_version")
	globalActive := ""
	if b, err := os.ReadFile(activePath); err == nil {
		globalActive = strings.TrimSpace(string(b))
	}

	// project active (if any)
	projectActive := proxy.GetProjectVersion()

	term.Init()
	projLabel := "(none)"
	if projectActive != "" {
		projLabel = term.Color(term.Green, projectActive)
	}
	globLabel := "(none)"
	if globalActive != "" {
		globLabel = term.Color(term.Cyan, globalActive)
	}
	fmt.Println("Project:", projLabel)
	fmt.Println("Global:", globLabel)
	fmt.Println()

	// fetch LTS info (best-effort)
	ltsMap, _ := install.FetchRemoteLTSMap()

	for _, e := range entries {
		info, _ := e.Info()
		if !info.IsDir() {
			continue
		}
		name := e.Name()
		flags := "    "
		if name == projectActive {
			flags = "=> (project) "
		} else if name == globalActive {
			flags = "-> (global)  "
		}
		label := name
		if lts, ok := ltsMap[name]; ok && lts != "" {
			label = label + " " + term.Color(term.Yellow, "(LTS:"+lts+")")
		}
		fmt.Printf("%s%s\n", flags, label)
	}
	return nil
}

// UseVersion sets the 'current' symlink/directory to point to a named version.
func UseVersion(version string, saveTarget string) error {
	// Normalize requested version (strip leading 'v')
	req := strings.TrimPrefix(version, "v")

	versionsDir := paths.VersionsDir()

	// if exact match exists, use it
	src := filepath.Join(versionsDir, req)
	if _, err := os.Stat(src); os.IsNotExist(err) {
		// attempt partial match among installed versions
		entries, err := os.ReadDir(versionsDir)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("no versions installed")
			}
			return err
		}
		var candidates []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasPrefix(name, req) {
				candidates = append(candidates, name)
			}
		}
		if len(candidates) == 0 {
			return fmt.Errorf("version not installed: %s", version)
		}
		// choose highest semver among candidates
		sort.Slice(candidates, func(i, j int) bool {
			return semverCompare(candidates[i], candidates[j]) > 0
		})
		chosen := candidates[0]
		src = filepath.Join(versionsDir, chosen)
		fmt.Println("matched", version, "->", chosen)
	} else if err != nil {
		return err
	}

	// write active marker (no 'current' copy): proxy resolves versions at runtime
	selName := filepath.Base(src)

	// optionally save into project package.json or .nodeman
	if saveTarget != "" {
		switch saveTarget {
		case "package":
			_ = writePackageNodeVersion(selName)
		case "dot":
			dot := filepath.Join(".nodeman")
			_ = os.WriteFile(dot, []byte("version="+selName), 0644)
		default:
			// unsupported target ignored
		}
	} else {
		activePath := paths.ActiveVersionFile()
		if err := os.WriteFile(activePath, []byte(selName), 0644); err != nil {
			return err
		}
	}

	// Generate proxy shims so the system PATH can point to our shims dir.
	if err := proxy.Generate(); err != nil {
		return fmt.Errorf("failed to generate proxy shims: %w", err)
	}

	// Generate shims for any globally-installed npm binaries so they are
	// visible on PATH (they live under the active version directory).
	vdir := filepath.Join(paths.VersionsDir(), selName)
	if err := proxy.RefreshBinShims(vdir); err != nil {
		// non-fatal, warn
		fmt.Fprintln(os.Stderr, "warning: failed to refresh binary shims:", err)
	}

	return nil
}

// copyDir copies directory recursively. Minimal implementation.
func copyDir(src, dest string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		// file
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
}

// semverCompare compares two version strings (e.g. 22.16.0) and returns 1 if a>b,
// -1 if a<b, 0 if equal.
func semverCompare(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(as) {
			ai = atoiSafe(as[i])
		}
		if i < len(bs) {
			bi = atoiSafe(bs[i])
		}
		if ai > bi {
			return 1
		}
		if ai < bi {
			return -1
		}
	}
	return 0
}

func atoiSafe(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		// try trim non-digits
		digits := ""
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= '0' && c <= '9' {
				digits += string(c)
			} else {
				break
			}
		}
		if digits == "" {
			return 0
		}
		v, _ = strconv.Atoi(digits)
		return v
	}
	return v
}

// writePackageNodeVersion sets the package.json engines.node field in the
// current working directory. If package.json does not exist, it will be created
// with a minimal structure.
func writePackageNodeVersion(v string) error {
	pkgPath := "package.json"
	var data map[string]interface{}
	if b, err := os.ReadFile(pkgPath); err == nil {
		// attempt to parse
		if err := json.Unmarshal(b, &data); err != nil {
			// fallback: overwrite
			data = map[string]interface{}{}
		}
	} else {
		data = map[string]interface{}{}
	}
	engines, _ := data["engines"].(map[string]interface{})
	if engines == nil {
		engines = map[string]interface{}{}
	}
	engines["node"] = v
	data["engines"] = engines
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pkgPath, out, 0644)
}

func getDotNodemanVersion() string {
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
