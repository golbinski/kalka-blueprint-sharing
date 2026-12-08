package core

// Dependencies between teams (spec 19.8): team T depends on team F when
// a document of T pins a node of F anywhere along its domain paths, through
// every plan parent and every domain parent on the way to the roots.
// Computed from the files held here; never declared, never stored. The
// lines are information only and depend on who looks.

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/teamlog"
)

// DepsView is one team's dependencies as the local user sees them.
type DepsView struct {
	Team string `json:"team"`
	// DependsOn are the teams this one rests on, Dependents those resting
	// on it, among the teams held here; each sorted by name.
	DependsOn  []TeamDep `json:"depends_on"`
	Dependents []TeamDep `json:"dependents"`
	// Cycles are the chains of teams leading back to this one, such as
	// [app-a platform app-a].
	Cycles [][]string `json:"cycles,omitempty"`
	// Lines are the sentences for the local user's roles, in order.
	Lines []DepLine `json:"lines"`
}

// TeamDep is one dependency: the other team, whether it is held here,
// and the documents that pin it (relative paths, sorted).
type TeamDep struct {
	Team   string   `json:"team"`
	Held   bool     `json:"held"`
	Direct bool     `json:"direct"`
	Via    []string `json:"via,omitempty"`
	// Missing are members of the dependent team who are not in the team
	// it rests on, when both are held here.
	Missing []string `json:"missing,omitempty"`
}

// DepLine is one information line; Invite names the people it offers an
// invite to, in Team.
type DepLine struct {
	Text   string   `json:"text"`
	Team   string   `json:"team,omitempty"`
	Invite []string `json:"invite,omitempty"`
}

// depGraph is T → F → the documents of T that pin F (directly or along
// the path).
type depGraph map[string]map[string]map[string]bool

func (g depGraph) add(t, f, via string) {
	if t == f || t == "" || f == "" {
		return
	}
	if g[t] == nil {
		g[t] = map[string]map[string]bool{}
	}
	if g[t][f] == nil {
		g[t][f] = map[string]bool{}
	}
	g[t][f][via] = true
}

// depGraph computes the dependencies among the teams held here.
func (d *Node) depGraph() (depGraph, map[string]bool) {
	g := depGraph{}
	held := map[string]bool{}
	for _, t := range d.teamDirs() {
		held[t.Name] = true
	}
	for _, in := range d.Store.List() {
		if in.Team == "" || in.Duplicate || !held[in.Team] || in.Seed {
			continue
		}
		f, err := d.Store.Load(in.Path)
		if err != nil || f.Doc.Deleted() {
			continue
		}
		for _, team := range d.pinnedTeams(f.Doc) {
			g.add(in.Team, team, d.rel(in.Path))
		}
	}
	return g, held
}

// pinnedTeams are the teams of every domain node on doc's paths: its own
// pins, its plan ancestors' pins, and each node's parents up to the root.
func (d *Node) pinnedTeams(doc *bp.Document) []string {
	teams := map[string]bool{}
	seenDoc := map[string]bool{}
	seenNode := map[string]bool{}
	var node func(team, domain string)
	node = func(team, domain string) {
		k := team + "/" + domain
		if seenNode[k] {
			return
		}
		seenNode[k] = true
		teams[team] = true
		for _, in := range d.Store.FindDomain(team, domain) {
			if in.Duplicate {
				continue
			}
			if f, err := d.Store.Load(in.Path); err == nil {
				if up, ok := f.Doc.DomainParent(); ok {
					node(up.Team, up.Domain)
				}
			}
			break
		}
	}
	var walk func(doc *bp.Document)
	walk = func(doc *bp.Document) {
		if id := strings.ToLower(doc.KalkaID()); id != "" {
			if seenDoc[id] {
				return
			}
			seenDoc[id] = true
		}
		if doc.IsDomain() {
			if up, ok := doc.DomainParent(); ok {
				node(up.Team, up.Domain)
			}
			return
		}
		for _, r := range doc.DomainRefsNamed() {
			node(r.Team, r.Domain)
		}
		if id := doc.PlanParent(); id != "" {
			if f, err := d.Store.Find(id); err == nil && f != nil {
				walk(f.Doc)
			}
		}
	}
	walk(doc)
	out := make([]string, 0, len(teams))
	for t := range teams {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// reach are the teams t depends on directly or through others.
func (g depGraph) reach(t string) map[string]bool {
	out := map[string]bool{}
	var walk func(string)
	walk = func(x string) {
		for f := range g[x] {
			if !out[f] {
				out[f] = true
				walk(f)
			}
		}
	}
	walk(t)
	return out
}

// cycles are the shortest chains from t back to itself, one per first
// step, sorted.
func (g depGraph) cycles(t string) [][]string {
	var out [][]string
	firsts := sortedKeys(g[t])
	for _, f := range firsts {
		// Breadth first from f back to t.
		prev := map[string]string{f: ""}
		queue := []string{f}
		for len(queue) > 0 && prev[t] == "" {
			x := queue[0]
			queue = queue[1:]
			for _, y := range sortedKeys(g[x]) {
				if _, ok := prev[y]; ok && y != t {
					continue
				}
				if y == t {
					prev[t] = x
					break
				}
				prev[y] = x
				queue = append(queue, y)
			}
		}
		if prev[t] == "" {
			continue
		}
		chain := []string{t}
		for x := prev[t]; x != ""; x = prev[x] {
			chain = append(chain, x)
		}
		chain = append(chain, t)
		// chain is t, back…, t reversed but for the ends.
		mid := chain[1 : len(chain)-1]
		slices.Reverse(mid)
		out = append(out, chain)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TeamDeps is the dependency view of the team named ref, for the local
// user (spec 19.8).
func (d *Node) TeamDeps(ref string) (DepsView, error) {
	t, err := d.findTeam(ref)
	if err != nil {
		return DepsView{}, err
	}
	g, held := d.depGraph()
	name := t.Name
	v := DepsView{Team: name, DependsOn: []TeamDep{}, Dependents: []TeamDep{}, Lines: []DepLine{}}
	states := map[string]*teamlog.State{}
	for n := range held {
		if h, err := d.heldTeamNamed(n); err == nil {
			states[n] = h.st
		}
	}
	me := d.self.Email
	isOwner := func(team, email string) bool {
		st := states[team]
		if st == nil {
			return false
		}
		m, ok := memberOf(st, email)
		return ok && m.Owner
	}
	missing := func(from, to string) []string {
		a, b := states[from], states[to]
		if a == nil || b == nil {
			return nil
		}
		var out []string
		for _, e := range sortedKeys(a.Members) {
			if _, ok := memberOf(b, e); !ok {
				out = append(out, e)
			}
		}
		return out
	}
	reach := g.reach(name)
	for _, f := range sortedKeys(reach) {
		dep := TeamDep{Team: f, Held: held[f], Direct: g[name][f] != nil, Via: sortedKeys(g[name][f]), Missing: missing(name, f)}
		v.DependsOn = append(v.DependsOn, dep)
		of := len(states[name].Members)
		switch {
		case isOwner(f, me) && len(dep.Missing) > 0:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%d of %d members of %s aren't in %s: %s", len(dep.Missing), of, name, f, names(dep.Missing)), Team: f, Invite: dep.Missing})
		case isOwner(name, me) && !isOwner(f, me) && !held[f]:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%s depends on %s. You aren't in %s; ask one of its owners", name, f, f)})
		case isOwner(name, me) && !isOwner(f, me) && len(dep.Missing) > 0:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%d of %d members of %s aren't in %s: %s; ask an owner of %s", len(dep.Missing), of, name, f, names(dep.Missing), f)})
		case !held[f]:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%s depends on %s, which is not kept here. Ask your team owner for an invite to %s.", name, f, f)})
		}
	}
	for _, tn := range sortedKeys(g) {
		if tn == name || !g.reach(tn)[name] {
			continue
		}
		dep := TeamDep{Team: tn, Held: true, Direct: g[tn][name] != nil, Via: sortedKeys(g[tn][name]), Missing: missing(tn, name)}
		v.Dependents = append(v.Dependents, dep)
		if !isOwner(name, me) || states[tn] == nil {
			continue
		}
		var outside []string
		for _, o := range states[tn].Owners {
			if !isOwner(name, o) {
				outside = append(outside, o)
			}
		}
		switch len(outside) {
		case 0:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%s depends on this team", tn)})
		case 1:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%s depends on this team; its owner %s is not a co-owner here", tn, nameOf(outside[0]))})
		default:
			v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("%s depends on this team; its owners %s are not co-owners here", tn, names(outside))})
		}
	}
	v.Cycles = g.cycles(name)
	for _, c := range v.Cycles {
		v.Lines = append(v.Lines, DepLine{Text: fmt.Sprintf("Teams depend on each other in a cycle: %s. Consider moving the shared domain to one team.", strings.Join(c, " › "))})
	}
	return v, nil
}

// nameOf is the part of an address before @, as the views show people.
func nameOf(email string) string {
	n, _, _ := strings.Cut(email, "@")
	return n
}

func names(emails []string) string {
	out := make([]string, len(emails))
	for i, e := range emails {
		out[i] = nameOf(e)
	}
	return strings.Join(out, ", ")
}

// gapLines are a document's lines about teams the viewer lacks (spec
// 19.8): each team on its paths that is not kept here, and on an
// approved blueprint each for node whose team the approver is not in.
func (d *Node) gapLines(doc *bp.Document, ctx check.DomainContext, a bp.Approval) []string {
	held := map[string]bool{}
	for _, t := range d.teamDirs() {
		held[t.Name] = true
	}
	var out []string
	for _, team := range d.pinnedTeams(doc) {
		if !held[team] {
			out = append(out, fmt.Sprintf("Its domain path goes through %s, which is not kept here. Ask your team owner for an invite to %s.", team, team))
		}
	}
	if a.State != bp.ApprovalApproved && a.State != bp.ApprovalChanged {
		return out
	}
	approver := ""
	if e := entryByID(doc, a.Entry); e != nil {
		approver = e.Author
	}
	seen := map[string]bool{}
	for _, f := range doc.ForNodes() {
		team, _, _ := bp.ParseNode(f.Ref)
		if n, _ := ctx.LookupNode(f.Ref); n != nil && team == "" {
			team = n.Team()
		}
		if team == "" || seen[team] || approver == "" {
			continue
		}
		seen[team] = true
		h, err := d.heldTeamNamed(team)
		if err != nil {
			continue // not kept here: said above
		}
		if _, ok := memberOf(h.st, approver); !ok {
			who := "you're"
			if !bp.SameEmail(approver, d.self.Email) {
				who = nameOf(approver) + " is"
			}
			out = append(out, fmt.Sprintf("Not proposed to %s: %s not in %s.", team, who, team))
		}
	}
	return out
}
