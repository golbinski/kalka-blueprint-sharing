package core

// Dependencies between teams (spec 19.8).

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func depTexts(v DepsView) string {
	var out []string
	for _, l := range v.Lines {
		out = append(out, l.Text)
	}
	return strings.Join(out, "\n")
}

func TestTeamDepsRoles(t *testing.T) {
	x := twoTeams(t)
	x.ewa.write("lockers-domain.md", lockersDomainDoc)
	publishIn(t, x.ewa, "lockers-domain.md", "parcel-ops", "locker bank")
	x.ewa.write("pickup.md", "---\nkalka_parent: parcel-ops/lockers@v1\n---\n# Pickup\n\nA locker bank opens.\n")
	pickup := publishIn(t, x.ewa, "pickup.md", "library-desk", "Pickup")

	// Ewa owns parcel-ops and is in library-desk.
	v, err := x.ewa.d.TeamDeps("library-desk")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.DependsOn) != 1 || v.DependsOn[0].Team != "parcel-ops" || !v.DependsOn[0].Direct || len(v.DependsOn[0].Via) != 1 {
		t.Fatalf("depends on %+v", v.DependsOn)
	}
	if got := depTexts(v); got != "2 of 3 members of library-desk aren't in parcel-ops: jan, olga" || !reflect.DeepEqual(v.Lines[0].Invite, []string{"jan@library.example", "olga@library.example"}) {
		t.Fatalf("lines %q %+v", got, v.Lines)
	}
	v, _ = x.ewa.d.TeamDeps("parcel-ops")
	if len(v.Dependents) != 1 || depTexts(v) != "library-desk depends on this team; its owner jan is not a co-owner here" {
		t.Fatalf("dependents %+v %q", v.Dependents, depTexts(v))
	}

	// Jan owns library-desk and is not in parcel-ops.
	roundIn(t, x.ewa, x.jan, x.lib)
	v, _ = x.jan.d.TeamDeps("library-desk")
	if depTexts(v) != "library-desk depends on parcel-ops. You aren't in parcel-ops; ask one of its owners" || v.DependsOn[0].Held {
		t.Fatalf("jan %q", depTexts(v))
	}
	jp := must(x.jan.teamFile(must2(x.ewa.d.Store.Load(pickup)).Doc.KalkaID()))
	dv, _ := x.jan.d.Document(context.Background(), x.jan.d.rel(jp))
	if len(dv.Gaps) != 1 || !strings.Contains(dv.Gaps[0], "invite to parcel-ops") {
		t.Fatalf("gaps %q", dv.Gaps)
	}
	// Olga is a member only: the plain line.
	roundIn(t, x.jan, x.olga, x.lib)
	v, _ = x.olga.d.TeamDeps("library-desk")
	if !strings.HasPrefix(depTexts(v), "library-desk depends on parcel-ops, which is not kept here") {
		t.Fatalf("olga %q", depTexts(v))
	}
}

// Transitive dependencies and a cycle through three teams, the same
// whatever order the edges arrive in.
func TestDepGraph(t *testing.T) {
	edges := [][3]string{{"app-a", "platform", "a.md"}, {"platform", "core", "p.md"}, {"core", "app-a", "c.md"}, {"app-b", "platform", "b.md"}}
	build := func(order []int) depGraph {
		g := depGraph{}
		for _, i := range order {
			g.add(edges[i][0], edges[i][1], edges[i][2])
		}
		return g
	}
	a, b := build([]int{0, 1, 2, 3}), build([]int{3, 2, 1, 0})
	if r := a.reach("app-b"); !r["platform"] || !r["core"] || !r["app-a"] || r["app-b"] {
		t.Fatalf("reach %v", r)
	}
	ca, cb := a.cycles("app-a"), b.cycles("app-a")
	if len(ca) != 1 || strings.Join(ca[0], " › ") != "app-a › platform › core › app-a" || !reflect.DeepEqual(ca, cb) {
		t.Fatalf("cycles %v %v", ca, cb)
	}
	if c := a.cycles("app-b"); len(c) != 0 {
		t.Fatalf("app-b is on no cycle: %v", c)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("the graph depends on the order")
	}
}
