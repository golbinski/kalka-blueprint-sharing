package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/site"
)

// reads are the commands a console block of a page may run: they need no
// setup and write nothing.
var reads = []string{"check", "context", "graph", "what-if", "invariants"}

// What the pages of Start and Guide say kalka prints is what it prints. A
// page's examples are files of one folder, named by the paragraph above
// them; a diff block changes the last one named, and a console block runs
// its commands there. A page about the samples has a copy of them.
func TestPagesPrintWhatTheySay(t *testing.T) {
	t.Setenv("KALKA_CONFIG_DIR", t.TempDir())
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	commands := 0
	for _, p := range site.Walked() {
		raw, err := os.ReadFile(filepath.Join(root, p.File))
		if err != nil {
			t.Error(err)
			continue
		}
		t.Run(p.File, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if strings.Contains(string(raw), "samples/") {
				if err := os.CopyFS("samples", os.DirFS(filepath.Join(root, "samples"))); err != nil {
					t.Fatal(err)
				}
			}
			at := func(b site.Block) string { return fmt.Sprintf("%s:%d", p.File, b.First+1) }
			last, code, printed := "", 0, ""
			live := map[string]string{} // what kalka says of each example, by where it is
			for _, b := range site.Blocks(string(raw)) {
				switch b.Lang {
				case "markdown":
					if !b.Live() && b.File == "" {
						continue
					}
					last = b.Name()
					putFile(t, last, b.Body)
					if b.Live() {
						_, out, errs := runCLI("check", "--domain", ".", last)
						if out != "" {
							live[at(b)] = out + errs
						}
					}
				case "diff":
					if b.File != "" {
						last = b.File
					}
					text, err := os.ReadFile(last)
					if err != nil {
						t.Fatalf("%s: %v", at(b), err)
					}
					now, err := site.Patch(string(text), b.Body)
					if err != nil {
						t.Fatalf("%s: %v", at(b), err)
					}
					putFile(t, last, now)
				case "console":
					cs, err := b.Commands()
					if err != nil {
						t.Fatalf("%s: %v", at(b), err)
					}
					for _, c := range cs {
						commands++
						args := strings.Fields(c.Line)
						var got string
						switch {
						case c.Line == "echo $?":
							got = fmt.Sprintln(code)
						case len(args) > 1 && args[0] == "kalka" && slicesHas(reads, args[1]):
							var out, errs string
							code, out, errs = runCLI(args[1:]...)
							got = filepath.ToSlash(out + errs) // the pages write paths with /
							printed += got
						default:
							t.Fatalf("%s: a console block runs only %v; put %q into a sh block", at(b), reads, c.Line)
						}
						if !site.Same(c.Prints, got) {
							t.Errorf("%s: $ %s\nprints\n%s\nand the page says\n%s", at(b), c.Line, got, c.Prints)
						}
					}
				}
			}
			// An example with a finding has it on purpose: the page shows it.
			for where, said := range live {
				for _, l := range strings.Split(strings.TrimSpace(said), "\n") {
					if _, rest, ok := strings.Cut(l, ".md:"); ok && !strings.Contains(printed, ".md:"+rest) {
						t.Errorf("%s: kalka says %q, and the page does not show it", where, l)
					}
				}
			}
		})
	}
	if commands < 10 {
		t.Errorf("only %d commands were run", commands)
	}
}

func slicesHas(in []string, s string) bool {
	for _, x := range in {
		if x == s {
			return true
		}
	}
	return false
}

func putFile(t *testing.T, name, body string) {
	t.Helper()
	if !filepath.IsLocal(name) {
		t.Fatalf("%s leaves the folder", name)
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A sentence has one home: none of the pages in docs/start and docs/guide
// is somewhere else too (examples aside).
func TestPagesRepeatNothing(t *testing.T) {
	end := regexp.MustCompile(`[.:?!]\s`)
	sentences := func(file string) []string {
		raw, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		for _, b := range site.Blocks(string(raw)) {
			for i := b.First; i <= b.Last && i < len(lines); i++ {
				lines[i] = "."
			}
		}
		var out []string
		for _, s := range end.Split(strings.Join(lines, "\n")+"\n", -1) {
			if s = strings.Join(strings.Fields(strings.Trim(s, "*_ \n")), " "); len(strings.Fields(s)) > 11 {
				out = append(out, s)
			}
		}
		return out
	}
	home := map[string]string{}
	files := []string{"README.md", "docs/writing-blueprints.md", "docs/language.md", "docs/headless.md", "docs/trace.md"}
	for _, p := range site.Walked() {
		files = append(files, p.File)
	}
	for _, f := range files {
		for _, s := range sentences(f) {
			if was := home[s]; was != "" && was != f {
				t.Errorf("%s and %s both say %q", was, f, s)
			}
			home[s] = f
		}
	}
}

// What stands below a live example is what kalka check prints.
func TestExamplesPrintWhatCheckPrints(t *testing.T) {
	n := 0
	for _, p := range site.Walked() {
		raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(p.File)))
		if err != nil {
			t.Fatal(err)
		}
		var live []site.Block
		for _, b := range site.Blocks(strings.ReplaceAll(string(raw), "\r\n", "\n")) {
			if b.Live() {
				live = append(live, b)
			}
		}
		t.Run(p.Label, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for _, b := range live {
				putFile(t, b.Name(), b.Body)
			}
			var names []string
			var lines string
			var says []string
			for _, b := range live {
				n++
				names = append(names, b.Name())
				var beside []string
				for _, o := range live {
					if o.Name() != b.Name() {
						beside = append(beside, o.Body)
					}
				}
				got := site.Check(b.Name(), b.Body, beside)
				lines += got.Lines
				says = append(says, got.Says)
			}
			if len(names) == 0 {
				return
			}
			_, out, errs := runCLI(append([]string{"check"}, names...)...)
			if lines != out || len(says) == 1 && !strings.HasSuffix(errs, "checked: "+says[0]+"\n") {
				t.Errorf("the site says\n%s%s\nand kalka check\n%s%s", lines, strings.Join(says, "; "), out, errs)
			}
		})
	}
	if n < 5 {
		t.Errorf("only %d examples", n)
	}
}
