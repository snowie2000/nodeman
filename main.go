package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nodeman/internal/install"
	"nodeman/internal/paths"
	"nodeman/internal/proxy"
	"nodeman/internal/versions"
)

func printHelp() {
	fmt.Println("nodeman — simple Node.js version manager (prototype)")
	fmt.Println()
	fmt.Println("Usage: nodeman <command> [args]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  install <version>")
	fmt.Println("      Download and install a Node.js distribution into nodeman's versions directory.")
	fmt.Println("      Example: nodeman install 22.16.0")
	fmt.Println()
	fmt.Println("  list")
	fmt.Println("      Show installed Node.js versions. The output shows a 'project' active version (if a .nodeman or package.json\n      specifies one for the current directory) and the global active version.")
	fmt.Println()
	fmt.Println("  ls-remote [--all|-a]")
	fmt.Println("      List Node.js versions available on nodejs.org. By default a recent subset is shown; use --all to list the")
	fmt.Println("      entire index (useful to find older LTS releases).")
	fmt.Println()
	fmt.Println("  use <version> [--save=package|--save=dot|--save]")
	fmt.Println("      Set the active Node.js version that the shims will forward to. Version accepts full semver or a partial")
	fmt.Println("      prefix (for example '22.16' will match '22.16.0' if installed).")
	fmt.Println("      --save=package   writes the selected version into package.json 'engines.node' (creates package.json if needed)")
	fmt.Println("      --save=dot       writes the version into a .nodeman file in the current directory (alias: --save)")
	fmt.Println("      Notes: if a project-local .nodeman or package.json 'engines.node' is present, the proxy prioritizes the\n      project version over the global active version when you run node/npm inside that project.")
	fmt.Println()
	fmt.Println("  refresh")
	fmt.Println("      Recreate shims for binaries installed globally into the active version (e.g. CLIs installed by 'npm -g').")
	fmt.Println("      Prefer project-local active version when run inside a project; otherwise refreshes the global active version.")
	fmt.Println()
	fmt.Println("  init")
	fmt.Println("      Install nodeman's shims directory (copies a prebuilt proxy into the shims folder). You must add the printed")
	fmt.Println("      shims directory to your PATH so 'node' and 'npm' point to nodeman's shims.")
	fmt.Println()
	fmt.Println("  help")
	fmt.Println("      Show this help text.")
	fmt.Println()
	fmt.Println("Behavior notes:")
	fmt.Println("  - Project-aware: nodeman searches upward from the current working directory for a .nodeman file or package.json")
	fmt.Println("    with an 'engines.node' field. When found, that project version is used for commands run inside that tree.")
	fmt.Println("  - Shims & PATH: nodeman provides a 'shims' directory (usually ~/.nodeman/shims) which contains small proxy")
	fmt.Println("    executables and wrapper scripts. Add this directory to your PATH. The proxy forwards calls to the currently")
	fmt.Println("    active Node installation (project or global). To expose binaries installed by 'npm -g', run 'nodeman refresh'.")
	fmt.Println("  - npm behavior: when a requested CLI is missing from the active version the proxy can offer to install it into")
	fmt.Println("    the active version (interactive). npm global installs performed through the proxy are detected and will trigger")
	fmt.Println("    an automatic shim refresh on success.")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  nodeman install 22.16.0")
	fmt.Println("  nodeman use 22.16 --save=dot    # set active and write .nodeman in project")
	fmt.Println("  nodeman refresh                  # recreate shims for globally-installed CLIs")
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
	case "refresh":
		// regenerate shims for global package binaries in the active version
		// prefer project-local version if present
		if pv := proxy.GetProjectVersion(); pv != "" {
			tgt := filepath.Join(paths.VersionsDir(), strings.TrimPrefix(pv, "v"))
			if err := proxy.RefreshBinShims(tgt); err != nil {
				fmt.Fprintln(os.Stderr, "refresh failed:", err)
				os.Exit(1)
			}
			fmt.Println("refreshed shims for project version", pv)
			return
		}
		// global current
		cur := filepath.Clean(paths.ActiveVersionDir())
		if cur == "" {
			fmt.Fprintln(os.Stderr, "no active version set")
			os.Exit(1)
		}
		if err := proxy.RefreshBinShims(cur); err != nil {
			fmt.Fprintln(os.Stderr, "refresh failed:", err)
			os.Exit(1)
		}
		fmt.Println("refreshed shims for current version")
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
