package blueprint

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The words of the language that the app shows as written (specification.md
// 11.1). web/src/words.test.ts holds the app's list to the same file, so a new
// keyword or class fails one of the two tests until both have it.
func TestWordsOfTheLanguage(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/language/words.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Blocks, Keywords, Change []string
		Classes                  map[string]string
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}

	same(t, "blocks", file.Blocks, Kinds)
	var keywords, change []string
	for _, l := range []*blockLang{glossaryLang, invariantsLang, goalsLang, traceLang, walkthroughLang} {
		keywords = append(append(keywords, l.headerNames()...), l.attrNames()...)
		for _, h := range l.headers {
			if a := h.attr("change"); a != nil {
				change = a.values
			}
		}
	}
	same(t, "keywords", file.Keywords, keywords)
	same(t, "values of change", file.Change, change)

	// The classes are constants, so they are read from the source.
	src, err := parser.ParseFile(token.NewFileSet(), "trace.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var classes []string
	ast.Inspect(src, func(n ast.Node) bool {
		v, ok := n.(*ast.ValueSpec)
		if !ok || len(v.Values) != 1 || !strings.HasPrefix(v.Names[0].Name, "Div") {
			return true
		}
		if lit, ok := v.Values[0].(*ast.BasicLit); ok {
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			classes = append(classes, s)
		}
		return true
	})
	same(t, "classes of divergence", slices.Collect(maps.Keys(file.Classes)), classes)
	listed := map[string]string{}
	for _, c := range Classes {
		listed[c.Name] = c.Meaning
	}
	if len(listed) != len(Classes) || !maps.Equal(listed, file.Classes) {
		t.Errorf("Classes and testdata/language/words.json differ: %v, %v", listed, file.Classes)
	}
}

func same(t *testing.T, what string, file, program []string) {
	t.Helper()
	sorted := func(xs []string) []string {
		xs = slices.Clone(xs)
		slices.Sort(xs)
		return slices.Compact(xs)
	}
	if f, p := sorted(file), sorted(program); !slices.Equal(f, p) {
		t.Errorf("%s: testdata/language/words.json has %v, the program %v; add what is missing there and in web/src/words.ts", what, f, p)
	}
}

// Every class that comes from the files is worded as the app words it;
// web/src/words.test.ts reads the same cases.
func TestFindingText(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/language/findings.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Divergence Divergence
		Text       string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := c.Divergence.Text(); got != c.Text {
			t.Errorf("%s, want %s", got, c.Text)
		}
	}
}
