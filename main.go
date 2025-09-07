package main

import (
	"fmt"
	"os"
	"strings"

	"nodeman/internal/install"
	"nodeman/internal/paths"
	"nodeman/internal/proxy"
	"nodeman/internal/versions"
)

func printHelp() {
	fmt.Println("nodeman - simple Node.js version manager (prototype)")
	fmt.Println()
	fmt.Println("Usage: nodeman <command> [args]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  install <version>   Download and install a Node.js version (e.g. 20.5.1)")
	fmt.Println("  list                List installed versions")
	fmt.Println("  ls-remote           List recent remote versions (fetched from nodejs.org)")
	fmt.Println("  use <version>       Mark a version as current (create shims)")
}

func main() {
	if len(os.Args) < 2 {
		printHelp()
		return
	}

	cmd := os.Args[1]

	switch cmd {
	case "install":
		if len(os.Args) < 3 {
			fmt.Println("install requires a version, e.g. nodeman install 20.5.1")
			os.Exit(2)
		}
		ver := os.Args[2]
		if err := install.Install(ver); err != nil {
			fmt.Fprintln(os.Stderr, "install failed:", err)
			os.Exit(1)
		}
	case "list":
		if err := versions.PrintInstalled(); err != nil {
			fmt.Fprintln(os.Stderr, "list failed:", err)
			os.Exit(1)
		}
	case "ls-remote":
		all := false
		for _, a := range os.Args[2:] {
			if a == "--all" || a == "-a" {
				all = true
			}
		}
		if err := install.PrintRemoteVersions(all); err != nil {
			fmt.Fprintln(os.Stderr, "ls-remote failed:", err)
			os.Exit(1)
		}
	case "use":
		if len(os.Args) < 3 {
			fmt.Println("use requires a version, e.g. nodeman use 20.5.1")
			os.Exit(2)
		}
		ver := os.Args[2]
		// parse optional save flag: --save=package or --save=dot (default)
		saveTarget := ""
		for _, a := range os.Args[3:] {
			if strings.HasPrefix(a, "--save=") {
				saveTarget = strings.TrimPrefix(a, "--save=")
			} else if a == "--save" {
				saveTarget = "dot"
			}
		}
		if err := versions.UseVersion(ver, saveTarget); err != nil {
			fmt.Fprintln(os.Stderr, "use failed:", err)
			os.Exit(1)
		}
	case "help", "-h", "--help":
		printHelp()
	case "init":
		// create shims dir and copy prebuilt proxy into it
		if err := proxy.Generate(); err != nil {
			fmt.Fprintln(os.Stderr, "init failed:", err)
			os.Exit(1)
		}
		shims := paths.ShimsDir()
		fmt.Println("shims installed to:", shims)
		fmt.Println("Add this directory to your PATH so 'node' and 'npm' point to nodeman shims.")
		if os.Getenv("PATH") != "" {
			fmt.Println()
			fmt.Println("Example (Windows cmd):")
			fmt.Printf("setx PATH \"%%PATH%%;%s\"\n", shims)
			fmt.Println()
			fmt.Println("Example (Linux/mac):")
			fmt.Printf("echo 'export PATH=%s:$PATH' >> ~/.profile\n", shims)
		}
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", cmd)
		printHelp()
		os.Exit(2)
	}
}
