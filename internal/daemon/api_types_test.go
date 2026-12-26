package daemon

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/agents"
	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/core"
	_ "github.com/golbinski/kalka/internal/daemon/apitest" // no null lists
	"github.com/golbinski/kalka/internal/doctor"
	"github.com/golbinski/kalka/internal/plugin"
	"github.com/golbinski/kalka/internal/resolve"
	"github.com/golbinski/kalka/internal/rules"
	"github.com/golbinski/kalka/internal/store"
)

// apiType is what an interface of web/src/api.ts stands for.
type apiType struct {
	// of is a value of the Go type; nil: the interface is the app's only.
	of any
	// unused are Go fields the app does not use; added are fields of the
	// interface that Go adds in another way than by the type.
	unused, added []string
}

var apiTypes = map[string]apiType{
	// The setup handler answers with setup and defaults, in a map.
	"Status":            {of: core.Status{}, added: []string{"setup", "defaults"}},
	"Backend":           {}, // how the page reaches kalka
	"Project":           {of: core.Project{}},
	"ProjectSource":     {of: core.ProjectSource{}},
	"ProjectEntry":      {of: ProjectView{}},
	"Summary":           {of: core.Summary{}},
	"WaitingSummary":    {of: core.WaitingSummary{}},
	"WaitingItem":       {of: core.WaitingItem{}},
	"Unread":            {of: core.Unread{}},
	"Settings":          {of: Settings{}, unused: []string{"autostart_initialized", "close_notice_shown"}},
	"UpdateStatus":      {of: UpdateStatus{}},
	"Notice":            {of: core.Notice{}},
	"BlueprintInfo":     {of: store.Info{}, unused: []string{"domain_version", "scope", "team"}},
	"IssueMeta":         {of: plugin.IssueMeta{}},
	"IssueCaps":         {of: plugin.IssueCaps{}},
	"IssueView":         {of: resolve.IssueView{}},
	"IssuesView":        {of: core.IssuesView{}},
	"Exported":          {of: bp.Exported{}},
	"Approval":          {of: bp.Approval{}, unused: []string{"ignored"}},
	"ApproveResult":     {of: core.ApproveResult{}},
	"ProposeLine":       {of: core.ProposeLine{}, unused: []string{"founding"}},
	"ExportState":       {of: core.ExportState{}},
	"ExportResult":      {of: core.ExportResult{}},
	"Heading":           {of: bp.Heading{}},
	"Section":           {of: bp.Section{}},
	"Entry":             {of: core.EntryView{}},
	"Problem":           {of: bp.Problem{}},
	"Rule":              {of: rules.Rule{}},
	"TraceEdge":         {of: bp.TraceEdge{}},
	"TraceNode":         {of: bp.TraceNode{}},
	"Term":              {of: bp.Term{}},
	"Glossary":          {of: check.Glossary{}},
	"InvariantRow":      {of: check.Row{}},
	"Guard":             {of: check.Guard{}},
	"DoctorResult":      {of: doctor.Result{}},
	"DoctorReport":      {of: doctor.Report{}},
	"Affected":          {of: check.Affected{}},
	"RouteStep":         {of: bp.RouteStep{}},
	"Divergence":        {of: bp.Divergence{}},
	"Condition":         {of: bp.Condition{}},
	"Assumption":        {of: bp.Assumption{}},
	"TraceProblem":      {of: bp.TraceError{}, unused: []string{"fix"}},
	"Trace":             {of: core.TraceView{}},
	"RefView":           {of: resolve.RefView{}},
	"Walkthrough":       {of: check.Walkthrough{}},
	"Stop":              {of: check.Stop{}},
	"Shown":             {of: check.Shown{}},
	"StopFind":          {of: check.StopFind{}},
	"PictureGroup":      {of: check.PictureGroup{}},
	"StepName":          {of: check.StepName{}},
	"Doc":               {of: core.DocView{}},
	"Crumb":             {of: core.Crumb{}},
	"GoalNode":          {of: check.GoalNode{}},
	"PlanView":          {of: core.PlanView{}},
	"GraphNode":         {of: check.GraphNode{}},
	"GraphEdge":         {of: check.GraphEdge{}},
	"OpenItem":          {of: check.OpenItem{}},
	"Graph":             {of: check.Graph{}},
	"TransferInfo":      {of: core.TransferInfo{}},
	"TransferView":      {of: core.TransferView{}},
	"About":             {of: About{}},
	"AgentTool":         {of: agents.ToolState{}},
	"Agents":            {of: agents.State{}},
	"DomainInfo":        {of: core.DomainInfo{}},
	"ProposalItem":      {of: bp.ProposalItem{}},
	"DecisionItem":      {of: bp.DecisionItem{}},
	"ProposalView":      {of: core.ProposalView{}, unused: []string{"proposal.source_plan"}},
	"AdoptSource":       {of: core.AdoptSource{}},
	"AdoptResult":       {of: core.AdoptResult{}},
	"DomainRefView":     {of: core.DomainRefView{}},
	"DomainRow":         {of: core.DomainRow{}},
	"TeamDep":           {of: core.TeamDep{}},
	"DepsView":          {of: core.DepsView{}},
	"TeamDocState":      {of: core.TeamDocState{}},
	"ReassignResult":    {of: core.ReassignResult{}},
	"PublishAs":         {of: core.PublishAs{}},
	"MetaChange":        {of: core.Meta{}, unused: []string{"kind", "name"}},
	"MetaResult":        {of: core.MetaResult{}},
	"PublishResult":     {of: core.PublishResult{}},
	"Refusal":           {of: core.Refusal{}},
	"ReplicationStatus": {of: core.TeamStatus{}},
	"SeedRow":           {of: core.SeedView{}},
	"BudResult":         {of: core.BudResult{}},
	"TeamMember":        {of: core.MemberView{}},
	"TeamInvite":        {of: core.InviteView{}},
	"TeamHistory":       {of: core.HistoryLine{}},
	"Team":              {of: core.TeamView{}},
	"InviteResult":      {of: core.InviteResult{}},
	"Join":              {of: core.JoinView{}},
	"JoinPreview":       {of: core.JoinPreview{}},
	"Reassigned":        {of: core.Reassigned{}},
	"PluginCaps":        {of: plugin.Capabilities{}},
	"PluginListed":      {of: plugin.Listed{}},
	"PluginList":        {of: plugin.List{}},
	"PluginStatus":      {of: plugin.Status{}},
	"PluginField":       {of: plugin.Field{}},
	"PluginSettings":    {of: plugin.Answer{}},
	// GET /api/context answers with a map: apiContext.
	"AgentContextResult": {},
}

// The app's types say what the API answers (web/src/api.ts, by hand).
func TestAPITypes(t *testing.T) {
	src, err := os.ReadFile("../../web/src/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := interfaces(string(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range compareAPI(ts, apiTypes) {
		t.Error(m)
	}
}

// Each way the two can part is reported.
func TestCompareAPI(t *testing.T) {
	type inner struct {
		B int `json:"b,omitempty"`
	}
	type loan struct {
		inner
		A string `json:"a"`
		C []struct {
			D string `json:"d,omitzero"`
		} `json:"c"`
	}
	const good = "export interface Loan {\n  /** The copy: x */\n  a: string\n  b?: number\n  c: { d?: string }[]\n}\n"
	table := map[string]apiType{"Loan": {of: loan{}}}
	for _, c := range []struct {
		src   string
		table map[string]apiType
		want  string
	}{
		{good, table, ""},
		{good, map[string]apiType{"Loan": {}}, ""},
		{good, nil, "Loan is not in apiTypes"},
		{"", table, "apiTypes names Loan"},
		{strings.Replace(good, "  a:", "  e: string\n  a:", 1), table, "Loan has e, and daemon.loan has not"},
		{strings.Replace(good, "  a: string\n", "", 1), table, "Loan has no a, which daemon.loan has"},
		{strings.Replace(good, "  a: string\n", "", 1), map[string]apiType{"Loan": {of: loan{}, unused: []string{"a"}}}, ""},
		{good, map[string]apiType{"Loan": {of: loan{}, unused: []string{"a"}}}, "lists a of Loan as unused"},
		{strings.Replace(good, "  a:", "  e?: string\n  a:", 1), map[string]apiType{"Loan": {of: loan{}, added: []string{"e"}}}, ""},
		{strings.Replace(good, "b?:", "b:", 1), table, "b of Loan must be optional"},
		{strings.Replace(good, "d?:", "d:", 1), table, "c.d of Loan must be optional"},
		{strings.Replace(good, "c: { d?: string }[]", "c: {\n    // the day\n    d: string\n  }[]", 1), table, "c.d of Loan must be optional"},
		{strings.Replace(good, "d?: string", "f?: string", 1), table, "Loan has c.f, and daemon.loan has not"},
	} {
		ts, err := interfaces(c.src)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(compareAPI(ts, c.table), "\n")
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s\nsays %q, want %q", c.src, got, c.want)
		}
	}
}

func compareAPI(ts map[string][]tsField, table map[string]apiType) (out []string) {
	for _, name := range slices.Sorted(maps.Keys(ts)) {
		e, ok := table[name]
		if !ok {
			out = append(out, fmt.Sprintf("api.ts: %s is not in apiTypes: name its Go type there, or leave it empty with a comment if it is the app's only", name))
			continue
		}
		if e.of == nil {
			continue
		}
		typ := reflect.TypeOf(e.of)
		says := func(format string, a ...any) { out = append(out, "api.ts: "+fmt.Sprintf(format, a...)) }
		var compare func(at string, fields []tsField, typ reflect.Type)
		compare = func(at string, fields []tsField, typ reflect.Type) {
			inGo := goFields(typ)
			for _, f := range fields {
				path := at + f.name
				g, ok := inGo[f.name]
				switch {
				case slices.Contains(e.added, path):
				case !ok:
					says("%s has %s, and %s has not: remove it, or say in apiTypes how Go adds it", name, path, reflect.TypeOf(e.of))
				case g.omits && !f.optional:
					says("%s of %s must be optional (%s?:): Go leaves it out when it is empty", path, name, f.name)
				}
				if ok && len(f.object) > 0 {
					compare(path+".", f.object, element(g.typ))
				}
			}
			for _, k := range slices.Sorted(maps.Keys(inGo)) {
				has := slices.ContainsFunc(fields, func(f tsField) bool { return f.name == k })
				if unused := slices.Contains(e.unused, at+k); unused && has {
					says("apiTypes lists %s of %s as unused, and the app has it: take it off the list", at+k, name)
				} else if !unused && !has {
					says("%s has no %s, which %s has: add it, or list it in apiTypes as unused", name, at+k, reflect.TypeOf(e.of))
				}
			}
		}
		compare("", ts[name], typ)
	}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		if _, ok := ts[name]; !ok {
			out = append(out, fmt.Sprintf("apiTypes names %s, and api.ts has no such interface: remove it", name))
		}
	}
	return out
}

type goField struct {
	typ   reflect.Type
	omits bool
}

// goFields are the fields encoding/json writes, those of embedded structs
// included.
func goFields(t reflect.Type) map[string]goField {
	out := map[string]goField{}
	if t.Kind() != reflect.Struct {
		return out
	}
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			for k, x := range goFields(element(f.Type)) {
				if _, ok := out[k]; !ok {
					out[k] = x
				}
			}
			continue
		}
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = goField{f.Type, strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero")}
	}
	return out
}

// element is what a pointer, list or map holds.
func element(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	return t
}

// tsField is a field of an interface; object are the fields of a type
// written in place, such as { name: string }[].
type tsField struct {
	name     string
	optional bool
	object   []tsField
}

var (
	tsHead    = regexp.MustCompile(`^export interface (\w+) \{$`)
	tsOpen    = regexp.MustCompile(`^(\w+)(\??): \{$`)
	tsClose   = regexp.MustCompile(`^\}(\[\])?( \| null)?$`)
	tsLine    = regexp.MustCompile(`^(\w+)(\??): (.+)$`)
	tsObject  = regexp.MustCompile(`^\{ (.+) \}(\[\])?( \| null)?$`)
	tsComment = regexp.MustCompile(`^(/\*\*|\*|//)`)
)

// interfaces reads the interfaces of api.ts line by line: one field a line,
// and an object written in place on one line or on lines of its own.
func interfaces(src string) (map[string][]tsField, error) {
	out := map[string][]tsField{}
	in := ""
	var open []tsField // the interface, and the objects open in it
	for i, l := range strings.Split(src, "\n") {
		text := strings.TrimSpace(l)
		if text == "" || tsComment.MatchString(text) {
			continue
		}
		if in == "" {
			if m := tsHead.FindStringSubmatch(l); m != nil {
				in, open = m[1], []tsField{{}}
			} else if strings.Contains(l, "interface ") {
				return nil, fmt.Errorf("api.ts:%d: write it as `export interface Name {`, so the test can read it", i+1)
			}
			continue
		}
		last := &open[len(open)-1]
		if m := tsOpen.FindStringSubmatch(text); m != nil {
			open = append(open, tsField{name: m[1], optional: m[2] == "?"})
		} else if f, ok := tsParse(text); ok {
			last.object = append(last.object, f)
		} else if !tsClose.MatchString(text) {
			return nil, fmt.Errorf("api.ts:%d: write one field a line, so the test can read it: %s", i+1, text)
		} else if done := *last; len(open) > 1 {
			open = open[:len(open)-1]
			open[len(open)-1].object = append(open[len(open)-1].object, done)
		} else {
			out[in], in = done.object, ""
		}
	}
	return out, nil
}

func tsParse(text string) (tsField, bool) {
	m := tsLine.FindStringSubmatch(text)
	if m == nil {
		return tsField{}, false
	}
	f := tsField{name: m[1], optional: m[2] == "?"}
	if o := tsObject.FindStringSubmatch(m[3]); o != nil {
		depth, from := 0, 0
		body := o[1] + ";"
		for i, c := range body {
			switch c {
			case '{':
				depth++
			case '}':
				depth--
			case ';':
				if depth > 0 {
					continue
				}
				x, ok := tsParse(strings.TrimSpace(body[from:i]))
				if !ok {
					return f, false
				}
				f.object, from = append(f.object, x), i+1
			}
		}
	}
	return f, true
}
