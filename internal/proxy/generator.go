package proxy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"nodeman/internal/paths"
)

// Generate builds a small proxy binary into the shims directory. The proxy
// will inspect os.Args[0] (the invoked name) to determine which real
// executable to forward to (node, npm, npx, etc) by looking into the
// current version directory.
func Generate() error {
	shims := paths.ShimsDir()
	if err := os.MkdirAll(shims, 0755); err != nil {
		return err
	}

	// copy prebuilt proxy binaries from prebuilt/<os>-<arch>
	archDir := fmt.Sprintf("prebuilt/%s-%s", runtime.GOOS, runtime.GOARCH)
	// prefer prebuilt location next to the running nodeman executable
	var repoRoot string
	if exePath, err := os.Executable(); err == nil {
		repoRoot = filepath.Dir(exePath)
	} else {
		repoRoot, _ = filepath.Abs(".")
	}
	srcBin := filepath.Join(repoRoot, archDir, "nodeman-proxy")
	if runtime.GOOS == "windows" {
		srcBin += ".exe"
	}
	if _, err := os.Stat(srcBin); err != nil {
		// if running via `go run` the executable path points to a temp dir
		// so also try the current working directory repo root.
		cwd, _ := filepath.Abs(".")
		alt := filepath.Join(cwd, archDir, "nodeman-proxy")
		if runtime.GOOS == "windows" {
			alt += ".exe"
		}
		if _, err2 := os.Stat(alt); err2 == nil {
			srcBin = alt
		} else {
			return fmt.Errorf("prebuilt proxy not found for %s/%s; expected %s or %s", runtime.GOOS, runtime.GOARCH, srcBin, alt)
		}
	}
	binPath := filepath.Join(shims, filepath.Base(srcBin))
	if err := copyFile(srcBin, binPath); err != nil {
		return fmt.Errorf("failed to copy proxy binary: %w", err)
	}

	// create standalone shim executables by copying the proxy binary to tool names
	if runtime.GOOS == "windows" {
		// copy proxy to node.exe
		nodeExe := filepath.Join(shims, "node.exe")
		if err := copyFile(binPath, nodeExe); err != nil {
			return fmt.Errorf("failed to create shim %s: %w", nodeExe, err)
		}

		// Create npm.cmd and npx.cmd that invoke the proxy exe with the tool
		// name as the first argument: nodeman-proxy.exe npm <args>
		proxyExeName := filepath.Base(binPath)
		npmCmd := filepath.Join(shims, "npm.cmd")
		npxCmd := filepath.Join(shims, "npx.cmd")
		npmContent := fmt.Sprintf("@echo off\n%%~dp0\\%s npm %%*\n", proxyExeName)
		npxContent := fmt.Sprintf("@echo off\n%%~dp0\\%s npx %%*\n", proxyExeName)
		if err := os.WriteFile(npmCmd, []byte(npmContent), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", npmCmd, err)
		}
		if err := os.WriteFile(npxCmd, []byte(npxContent), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", npxCmd, err)
		}
	} else {
		// copy proxy to node
		nodeBin := filepath.Join(shims, "node")
		if err := copyFile(binPath, nodeBin); err != nil {
			return fmt.Errorf("failed to create shim %s: %w", nodeBin, err)
		}
		os.Chmod(nodeBin, 0755)

		// create small shell wrappers for npm and npx that exec the proxy
		proxyBase := filepath.Base(binPath)
		npmPath := filepath.Join(shims, "npm")
		npxPath := filepath.Join(shims, "npx")
		// robust wrapper that resolves the proxy binary next to the shim
		npmSh := "#!/bin/sh\nPROGDIR=$(cd \"$(dirname \"$0\")\" && pwd)\nexec \"$PROGDIR/" + proxyBase + "\" npm \"$@\"\n"
		npxSh := "#!/bin/sh\nPROGDIR=$(cd \"$(dirname \"$0\")\" && pwd)\nexec \"$PROGDIR/" + proxyBase + "\" npx \"$@\"\n"
		if err := os.WriteFile(npmPath, []byte(npmSh), 0755); err != nil {
			return fmt.Errorf("failed to write %s: %w", npmPath, err)
		}
		if err := os.WriteFile(npxPath, []byte(npxSh), 0755); err != nil {
			return fmt.Errorf("failed to write %s: %w", npxPath, err)
		}
	}

	return nil
}

// proxySource removed: prebuilt binaries are used instead of building at install time.

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

// RefreshBinShims scans the active version directory and creates wrapper
// shims in the shims directory for binaries that npm installs globally
// (e.g. <cur>/bin and <cur>/lib/node_modules/.bin). This makes globally
// installed package CLIs available on the PATH which points at the shims
// directory.
func RefreshBinShims(cur string) error {
	shims := paths.ShimsDir()
	if err := os.MkdirAll(shims, 0755); err != nil {
		return err
	}

	// track newly created shims so the caller/user can see what changed
	var created []string

	// platform-specific global binary locations
	var dirs []string
	if runtime.GOOS == "windows" {
		// On Windows, global npm-installed shims often live alongside npm/node
		// in the root of the Node installation. Also consider node_modules/.bin.
		dirs = []string{cur, filepath.Join(cur, "node_modules", ".bin")}
	} else {
		// On Unix-like systems, global binaries typically live under bin and
		// lib/node_modules/.bin inside the installation prefix.
		curBin := filepath.Join(cur, "bin")
		nmBin := filepath.Join(cur, "lib", "node_modules", ".bin")
		dirs = []string{curBin, nmBin}
	}
	for _, d := range dirs {
		fi, err := os.Stat(d)
		if err != nil || !fi.IsDir() {
			continue
		}
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			srcPath := filepath.Join(d, name)

			if runtime.GOOS == "windows" {
				// only consider .exe and .cmd files
				lname := strings.ToLower(name)
				if !(strings.HasSuffix(lname, ".exe") || strings.HasSuffix(lname, ".cmd")) {
					continue
				}
				// skip npm and npx: those shims are managed by Generate()
				baseNoExt := strings.TrimSuffix(strings.TrimSuffix(lname, ".exe"), ".cmd")
				if baseNoExt == "npm" || baseNoExt == "npx" {
					continue
				}
				proxyExe := "nodeman-proxy.exe"
				proxyPath := filepath.Join(shims, proxyExe)
				if strings.HasSuffix(lname, ".exe") {
					// create an exe shim by copying the proxy binary to the target name
					dest := filepath.Join(shims, name)
					if _, err := os.Stat(dest); err == nil {
						// already exists, skip
					} else {
						if err := copyFile(proxyPath, dest); err != nil {
							return err
						}
						created = append(created, dest)
					}
				} else {
					// .cmd: create a cmd wrapper that forwards to the proxy with the
					// tool name (without extension)
					tool := strings.TrimSuffix(name, ".cmd")
					dest := filepath.Join(shims, name)
					if _, err := os.Stat(dest); err == nil {
						// already exists, skip
					} else {
						content := fmt.Sprintf("@echo off\r\n%%~dp0\\%s %s %%*\r\n", proxyExe, tool)
						if err := os.WriteFile(dest, []byte(content), 0644); err != nil {
							return err
						}
						created = append(created, dest)
					}
				}
			} else {
				// unix: only consider files with executable bit set
				fi, err := os.Stat(srcPath)
				if err != nil {
					continue
				}
				if fi.Mode()&0111 == 0 {
					continue
				}
				// skip npm and npx wrappers (managed by Generate)
				if name == "npm" || name == "npx" {
					continue
				}
				// create a shell wrapper that calls the proxy in the same shims dir
				dest := filepath.Join(shims, name)
				if _, err := os.Stat(dest); err == nil {
					// already exists, skip
					continue
				}
				sh := "#!/bin/sh\n"
				sh += "PROGDIR=$(cd \"$(dirname \"$0\")\" && pwd)\n"
				sh += fmt.Sprintf("exec \"$PROGDIR/nodeman-proxy\" %s \"$@\"\n", name)
				if err := os.WriteFile(dest, []byte(sh), 0755); err != nil {
					return err
				}
				created = append(created, dest)
			}
		}
	}
	if len(created) > 0 {
		fmt.Println("created shims:")
		for _, p := range created {
			fmt.Println(" -", p)
		}
	}
	return nil
}
