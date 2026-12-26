package cli

import (
	"bytes"
	"encoding/json"
	bp "github.com/golbinski/kalka/internal/blueprint"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestSamples keeps the invented samples (samples/library, samples/lending)
// and the documents for trying the app by hand (testdata/samples) as their
// READMEs describe them: each file passes `kalka check` with no error and
// only the warnings it is there to show, and every trace block is valid.
// Each folder's plans are checked against its domain document (--domain).
func TestSamples(t *testing.T) {
	samples, byHand := filepath.Join("..", "..", "samples"), filepath.Join("..", "..", "testdata", "samples")
	want := map[string][]string{ // the warnings shown on purpose
		"kalka-core-sync-domain.md":                           nil,
		"push-during-round.md":                                nil,
		"retry-first-release.md":                              nil,
		"relay-indicator.md":                                  nil,
		"seed-push-latency.md":                                nil,
		"join-flow-trace.md":                                  nil,
		"rendering-checks.md":                                 nil,
		"packaging/packaging-release-domain.md":               nil,
		"packaging/windows-installer.md":                      nil,
		"packaging/windows-app-icon.md":                       nil,
		"lending/loans-domain.md":                             nil,
		"lending/online-renewals.md":                          {"invariant-unguarded"},
		"lending/hold-notices.md":                             {"alias-used", "alias-used"},
		"lending/overdue-reminders.md":                        nil,
		"lending/drop-box-returns.md":                         nil,
		"library/team-lending-library-domain.md":              nil,
		"library/team-lending-library.reservations-domain.md": nil,
		"library/holds-on-return.md":                          {"goal-unclaimed"},
		"library/return-creates-hold.md":                      nil,
		"library/hold-blocks-lending.md":                      nil,
	}
	// The domain document each folder's plans are checked against.
	domains := map[string]string{
		"lending":   "lending/loans-domain.md",
		"packaging": "packaging/packaging-release-domain.md",
		".":         "kalka-core-sync-domain.md",
		"library":   "library",
	}
	var seen []string
	root := ""
	one := func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir // released versions, not samples
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".md") || d.Name() == "README.md" {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		seen = append(seen, rel)
		hints, ok := want[rel]
		if !ok {
			t.Errorf("%s: not listed here", rel)
			return nil
		}
		var out, errb bytes.Buffer
		args := []string{"check", "--json", p}
		args = append(args, "--domain", filepath.Join(root, filepath.FromSlash(domains[path.Dir(rel)])))
		code := Run(args, nil, &out, &errb)
		if code != checkClean && code != checkWarnings {
			t.Errorf("%s: check exit %d: %s", rel, code, errb.String())
			return nil
		}
		var res checkOutput
		if err := json.Unmarshal(out.Bytes(), &res); err != nil || len(res.Files) != 1 {
			t.Fatalf("%s: %v\n%s", rel, err, out.String())
		}
		r := res.Files[0]
		var got []string
		for _, p := range r.Diagnostics {
			switch {
			case p.Severity == bp.Error:
				t.Errorf("%s: %s %s: %s", rel, p.Severity, p.Rule, p.Message)
			case p.Severity == bp.Warning:
				got = append(got, p.Rule)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, hints) {
			t.Errorf("%s: warnings %v, want %v", rel, got, hints)
		}
		for i, tr := range r.Traces {
			if !tr.Valid {
				t.Errorf("%s: trace block %d is invalid", rel, i)
			}
		}
		// No sample carries a key kalka dropped.
		raw, _ := os.ReadFile(p)
		for _, k := range []string{"kalka_status:", "kalka_origin:", "kalka_breakdown:", "kalka_copied_from:", "kalka_moved_from:", "kalka_reference:"} {
			if strings.Contains(string(raw), "\n"+k) {
				t.Errorf("%s: %s is no longer a kalka key", rel, k)
			}
		}
		return nil
	}
	for _, x := range [][2]string{{byHand, ""}, {samples, "library"}, {samples, "lending"}} {
		root = x[0]
		if err := filepath.WalkDir(filepath.Join(root, x[1]), one); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("samples %v, want %d files", seen, len(want))
	}
}

// The samples of real projects give exactly the findings their READMEs speak
// of, and a step taken out of the Seastar one is missed where it is needed.
func TestRealSamples(t *testing.T) {
	root := filepath.Join("..", "..", "samples")
	said := func(dir string, want int) string {
		var out, errb bytes.Buffer
		if code := Run([]string{"check", dir}, nil, &out, &errb); code != want {
			t.Errorf("%s: exit %d: %s", dir, code, errb.String())
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		for i, l := range lines {
			lines[i] = strings.TrimPrefix(filepath.ToSlash(l), filepath.ToSlash(dir)+"/")
		}
		return strings.Join(lines, "\n")
	}
	for dir, want := range map[string]string{
		"healthchecks": "claim-on-worker.md:23: divergence: step C2: unestablished claimed: not true on C1 → C2",
		"certmagic":    "get-a-certificate.md:37: question: step C5: partly-reached: C1 → C5 ends without a goal",
		"seastar": "run-on-another-shard.md:33: divergence: step C2: implementation-only: realizes no step above\n" +
			"run-on-another-shard.md:43: divergence: step C4: implementation-only: realizes no step above",
		"agnesse": "run-a-parallel-suite.md:42: divergence: step C6: unestablished quiet: not true on C1 → C2 → C4 → C5 → C6\n" +
			"run-a-parallel-suite.md:66: divergence: step S4: unestablished settled: not true on S1 → S3 → S4",
	} {
		if got := said(filepath.Join(root, dir), checkClean); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", dir, got, want)
		}
	}

	broken := t.TempDir()
	if err := os.CopyFS(broken, os.DirFS(filepath.Join(root, "seastar"))); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(broken, "sleep-when-idle.md")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	c6 := regexp.MustCompile(`(?m)^step C6: .*\n(?:  .*\n)*`)
	text := c6.ReplaceAllString(string(raw), "")
	text = strings.Replace(text, "next C6", "next C7", 1)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// The stops that tell of the step no longer have it.
	got := said(broken, checkErrors)
	for _, want := range []string{
		"sleep-when-idle.md:69: divergence: step C8: unestablished empty: not true on C1 → C3 → C4 → C5 → C9 → back C1 → C3 → C4 → C5 → C7 → C8",
		"stop W6: shows C6, which is no step, goal or invariant of this document",
		"stop V1: shows C6, which is no step, goal or invariant of this document",
		"stop V3: without names C6, which is not a step of this document",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("without C6:\n%s\nwant\n%s", got, want)
		}
	}
	if n := strings.Count(got, ": error: "); n != 3 {
		t.Errorf("%d errors:\n%s", n, got)
	}

	// The one step that no stop tells is said on request.
	var out, errb bytes.Buffer
	Run([]string{"check", "--verbose", filepath.Join(root, "seastar")}, nil, &out, &errb)
	if s := out.String(); strings.Count(s, "steps-not-told") != 1 || !strings.Contains(s, "no walkthrough tells C2;") {
		t.Errorf("--verbose:\n%s", s)
	}
}

// The story of the library samples in kalka graph and kalka context: its
// goal states are unclaimed or claimed, and its documents are team
// documents with an approval state as their files say: DEV-100 a draft,
// DEV-123 and DEV-124 approved.
func TestSampleStoryStates(t *testing.T) {
	root := filepath.Join("..", "..", "samples")
	story := filepath.Join(root, "library", "holds-on-return.md")
	for _, cmd := range []string{"graph", "context"} {
		var out, errb bytes.Buffer
		if code := Run([]string{cmd, "--json", story, "--domain", filepath.Join(root, "library")}, nil, &out, &errb); code != exitOK {
			t.Fatalf("%s: exit %d: %s", cmd, code, errb.String())
		}
		s := out.String()
		for _, gone := range []string{`"state": "delivered"`, `"state": "ready"`, `"state": "open"`, `"closed"`} {
			if strings.Contains(s, gone) {
				t.Errorf("kalka %s prints %s:\n%s", cmd, gone, s)
			}
		}
		if cmd == "graph" && (!strings.Contains(s, `"state": "unclaimed"`) || !strings.Contains(s, `"state": "claimed"`) || !strings.Contains(s, `"approval": {`)) {
			t.Errorf("kalka graph has no goal or approval states:\n%s", s)
		}
		if cmd == "context" && (!strings.Contains(s, `"state": "draft"`) || !strings.Contains(s, `"approved v1"`)) {
			t.Errorf("kalka context names no approval states:\n%s", s)
		}
	}
}
