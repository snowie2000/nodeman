package proxy

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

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
		npmSh := fmt.Sprintf("#!/bin/sh\nexec \"%s\" npm \"$@\"\n", filepath.Join("$(dirname", "$0)", proxyBase))
		// The above attempt to use $(dirname $0) in Go string is awkward; instead write a robust wrapper
		npmSh = "#!/bin/sh\nPROGDIR=$(cd \"$(dirname \"$0\")\" && pwd)\nexec \"$PROGDIR/" + proxyBase + "\" npm \"$@\"\n"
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
