// Command site writes the content of the documentation site (site/) from
// the documents of the repository, and checks the links of the built site.
//
//	go run ./tools/site -ref v0.10.0      write the pages, for a release
//	go run ./tools/site                   write them for main
//	go run ./tools/site -check site/dist  follow every link of the built site
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/golbinski/kalka/internal/site"
)

var release = regexp.MustCompile(`^v(\d+\.\d+\.\d+)$`)

func main() {
	ref := flag.String("ref", "main", "the tag or branch the site describes")
	built := flag.String("check", "", "follow every link of the site built in this folder")
	flag.Parse()
	if *built != "" {
		bad, err := site.Follow(os.DirFS(*built))
		if err != nil {
			fail(err)
		}
		for _, b := range bad {
			fmt.Fprintln(os.Stderr, b)
		}
		if len(bad) > 0 {
			os.Exit(1)
		}
		return
	}
	if err := write(*ref); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "site:", err)
	os.Exit(1)
}

func write(ref string) error {
	version := ""
	if m := release.FindStringSubmatch(ref); m != nil {
		version = m[1]
	}
	// kalka --help goes to standard output, or is an error.
	help, err := exec.Command("go", "run", "./cmd/kalka", "--help").Output()
	if err != nil {
		return fmt.Errorf("kalka --help: %w", err)
	}
	w, err := site.Write(os.DirFS("."), ref, version, string(help))
	if err != nil {
		return err
	}
	content := filepath.Join("site", "src", "content", "docs")
	if err := os.RemoveAll(content); err != nil {
		return err
	}
	for name, text := range w.Pages {
		if err := put(filepath.Join(content, filepath.FromSlash(name)), []byte(text)); err != nil {
			return err
		}
	}
	made := filepath.Join("site", "src", "generated")
	shown := "kalka " + version
	if version == "" {
		shown = "kalka, the state of " + ref
	}
	for name, v := range map[string]any{"menu.json": w.Menu, "examples.json": w.Examples, "about.json": map[string]string{"version": shown, "ref": ref}} {
		b, err := json.MarshalIndent(v, "", " ")
		if err != nil {
			return err
		}
		if err := put(filepath.Join(made, name), b); err != nil {
			return err
		}
	}
	if err := styles(); err != nil {
		return err
	}
	if err := checker(); err != nil {
		return err
	}
	return viewer(version)
}

// styles makes the examples' styles from the app's: its colours, which a
// page sets on an example so that they follow the site's light and dark,
// and the rest, for inside the example, where neither side reaches the
// other.
func styles() error {
	raw, err := os.ReadFile(filepath.Join("web", "src", "styles.css"))
	if err != nil {
		return err
	}
	colours, inside, err := site.Styles(string(raw))
	if err != nil {
		return err
	}
	if err := put(filepath.Join("site", "src", "generated", "colours.css"), []byte(colours)); err != nil {
		return err
	}
	return put(filepath.Join("site", "public", "example.css"), []byte(inside))
}

// checker builds the WebAssembly program of the live examples.
func checker() error {
	return program("./tools/site/wasm", filepath.Join("site", "public", "checker"), "checker.wasm.gz", "", 0)
}

// viewLimit is the most that kalka's program may weigh for the page that
// shows a folder on GitHub, packed. A visitor waits for it, and a package
// that the page does not need (peers, updates, TLS) shows here first.
const viewLimit = 3_600_000

// viewer builds the page that is kalka view in the browser, and its
// program.
func viewer(version string) error {
	if version == "" {
		version = "dev"
	}
	cmd := exec.Command("npm", "run", "page")
	cmd.Dir = "web"
	cmd.Env = append(os.Environ(), "VITE_KALKA_VERSION="+version)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the page of kalka view: %w\n%s", err, out)
	}
	return program("./tools/site/view", filepath.Join("site", "public", "view"), "kalka.wasm.gz", version, viewLimit)
}

// program compiles a package to WebAssembly into dir, packed here so that
// no server has to do it, with the part of Go that runs it beside it. A
// limit other than 0 is the most bytes it may have.
func program(pkg, dir, name, version string, limit int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "kalka-site")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	bin := filepath.Join(tmp, "program.wasm")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w -X main.version="+version, "-o", bin, pkg)
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", pkg, err, out)
	}
	raw, err := os.ReadFile(bin)
	if err != nil {
		return err
	}
	var packed bytes.Buffer
	gz, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := gz.Write(raw); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	fmt.Printf("%s: %d bytes packed\n", name, packed.Len())
	if limit > 0 && packed.Len() > limit {
		return fmt.Errorf("%s has %d bytes packed, more than the %d allowed: go list -deps %s shows what came in", name, packed.Len(), limit, pkg)
	}
	if err := put(filepath.Join(dir, name), packed.Bytes()); err != nil {
		return err
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	glue, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return err
	}
	return put(filepath.Join(dir, "wasm_exec.js"), glue)
}

func put(name string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}
