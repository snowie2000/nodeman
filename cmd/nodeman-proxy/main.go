package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"nodeman/internal/proxy"
)

func main() {
	tool := filepath.Base(os.Args[0])
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(tool), ".exe") {
		tool = tool[:len(tool)-4]
	}
	args := os.Args[1:]
	// If the wrapper script invoked the proxy with the tool name as the first
	// argument (e.g. npm.cmd -> nodeman-proxy.exe npm <args>), treat that as
	// the intended tool and shift the args.
	if len(args) > 0 {
		first := args[0]
		if first == "node" || first == "npm" || first == "npx" {
			tool = first
			args = args[1:]
		}
	}

	if err := proxy.Run(tool, args); err != nil {
		fmt.Fprintln(os.Stderr, "proxy run failed:", err)
		os.Exit(1)
	}
}
