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
	// If the wrapper script invoked the proxy with the tool name as the
	// first argument (e.g. npm.cmd -> nodeman-proxy.exe npm <args>), treat
	// that first arg as the intended tool and shift the args. Do this for
	// any tool name when the running binary is the proxy itself.
	proxyBase := "nodeman-proxy"
	if runtime.GOOS == "windows" {
		proxyBase = proxyBase + ".exe"
	}
	if strings.EqualFold(filepath.Base(os.Args[0]), proxyBase) {
		if len(args) > 0 {
			tool = args[0]
			args = args[1:]
		}
	}

	if err := proxy.Run(tool, args); err != nil {
		fmt.Fprintln(os.Stderr, "proxy run failed:", err)
		os.Exit(1)
	}
}
