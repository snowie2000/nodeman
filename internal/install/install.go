package install

import (
	"archive/tar"
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ulikunitz/xz"

	"nodeman/internal/paths"
)

const indexURL = "https://nodejs.org/dist/index.json"

type remoteEntry struct {
	Version string      `json:"version"`
	LTS     interface{} `json:"lts"`
}

// PrintRemoteVersions fetches the index and prints remote versions.
// If all is true it prints the full list; otherwise it prints the most
// recent 30 entries.
func PrintRemoteVersions(all bool) error {
	resp, err := http.Get(indexURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var entries []remoteEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return err
	}
	// print entries
	printEntry := func(e remoteEntry) {
		v := strings.TrimPrefix(e.Version, "v")
		ltsName := ""
		switch t := e.LTS.(type) {
		case string:
			ltsName = t
		case bool:
			// false -> no lts
			ltsName = ""
		}
		if ltsName != "" {
			fmt.Printf("%s  (LTS: %s)\n", v, ltsName)
		} else {
			fmt.Println(v)
		}
	}

	if all {
		for _, e := range entries {
			printEntry(e)
		}
		return nil
	}
	// default: print first 30 entries
	limit := 30
	if len(entries) < limit {
		limit = len(entries)
	}
	for i := 0; i < limit; i++ {
		printEntry(entries[i])
	}
	return nil
}

// FetchRemoteLTSMap fetches the index.json and returns a map[version]ltsName
// where ltsName is empty string for non-LTS releases.
func FetchRemoteLTSMap() (map[string]string, error) {
	resp, err := http.Get(indexURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var entries []remoteEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}
	m := make(map[string]string, len(entries))
	for _, e := range entries {
		v := strings.TrimPrefix(e.Version, "v")
		ltsName := ""
		switch t := e.LTS.(type) {
		case string:
			ltsName = t
		case bool:
			ltsName = ""
		}
		m[v] = ltsName
	}
	return m, nil
}

// Install downloads and installs a Node distribution for the current OS/arch.
// Supports Windows (zip) and Linux (tar.xz) for amd64/arm64.
func Install(version string) error {
	v := version
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}

	goos := runtime.GOOS
	goarch := runtime.GOARCH

	var filename string
	switch goos {
	case "windows":
		// windows -> .zip
		archName := mapArch(goarch)
		if archName == "" {
			return fmt.Errorf("unsupported arch: %s", goarch)
		}
		filename = fmt.Sprintf("node-%s-win-%s.zip", v, archName)
	case "linux":
		archName := mapArch(goarch)
		if archName == "" {
			return fmt.Errorf("unsupported arch: %s", goarch)
		}
		filename = fmt.Sprintf("node-%s-linux-%s.tar.xz", v, archName)
	default:
		return fmt.Errorf("unsupported OS: %s (prototype supports windows and linux)", goos)
	}

	url := fmt.Sprintf("https://nodejs.org/dist/%s/%s", v, filename)

	// create dirs
	versionsDir := paths.VersionsDir()
	if err := os.MkdirAll(versionsDir, 0755); err != nil {
		return err
	}
	tmpFile := filepath.Join(os.TempDir(), filename)

	// download
	fmt.Println("downloading:", url)
	out, err := os.Create(tmpFile)
	if err != nil {
		return err
	}
	resp, err := http.Get(url)
	if err != nil {
		out.Close()
		return err
	}
	if resp.StatusCode != 200 {
		out.Close()
		resp.Body.Close()
		return errors.New("download failed: " + resp.Status)
	}
	_, err = io.Copy(out, resp.Body)
	out.Close()
	resp.Body.Close()
	if err != nil {
		return err
	}

	// extract into versions/<version>
	targetDir := filepath.Join(versionsDir, strings.TrimPrefix(v, "v"))
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return err
	}

	if strings.HasSuffix(filename, ".zip") {
		if err := unzipTo(tmpFile, targetDir); err != nil {
			return err
		}
	} else if strings.HasSuffix(filename, ".tar.xz") {
		if err := untarXzTo(tmpFile, targetDir); err != nil {
			return err
		}
	} else {
		return fmt.Errorf("unsupported archive: %s", filename)
	}

	fmt.Println("installed", version, "to", targetDir)
	return nil
}

func mapArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	default:
		return ""
	}
}

func unzipTo(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		// zip uses forward slashes in entries
		parts := strings.SplitN(f.Name, "/", 2)
		var rel string
		if len(parts) == 2 {
			rel = parts[1]
		} else {
			rel = parts[0]
		}
		if rel == "" {
			continue
		}
		target := filepath.Join(dest, rel)
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, f.Mode())
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untarXzTo(archivePath, dest string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	xzr, err := xz.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(xzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		// strip first path element
		parts := strings.SplitN(hdr.Name, "/", 2)
		var rel string
		if len(parts) == 2 {
			rel = parts[1]
		} else {
			rel = parts[0]
		}
		if rel == "" {
			continue
		}
		target := filepath.Join(dest, rel)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		default:
			// ignore other types
		}
	}
	return nil
}
