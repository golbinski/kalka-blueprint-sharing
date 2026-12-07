package core

import (
	"context"
	"testing"
)

// A member holds one team of a name (spec 19.2): creating a second is
// refused, and so is joining another team of that name, from the token,
// before anything is tried.
func TestTeamNameTaken(t *testing.T) {
	fastJoins(t)
	w := newWorld(t)
	alice, bob := w.node("alice@corp.com"), w.node("bob@corp.com")
	waitKeyOnline(t, alice)
	waitKeyOnline(t, bob)
	if _, err := alice.d.CreateTeam("lending"); err != nil {
		t.Fatal(err)
	}
	if _, err := alice.d.CreateTeam("lending"); KindOf(err) != KindTeamNameTaken {
		t.Fatalf("second team of a name: %v", err)
	}
	// Bob owns another team named lending and invites alice to it.
	if _, err := bob.d.CreateTeam("lending"); err != nil {
		t.Fatal(err)
	}
	inv, err := bob.d.Invite("", alice.email, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := alice.d.Join(context.Background(), inv.Token); KindOf(err) != KindTeamNameTaken {
		t.Fatalf("joined a second team named lending: %v", err)
	}
	if len(alice.d.teamDirs()) != 1 {
		t.Fatal("alice holds two teams")
	}
	// A team of another name joins fine, into <folder>/<name>.
	if _, err := bob.d.CreateTeam("returns"); err != nil {
		t.Fatal(err)
	}
	var returns string
	for _, td := range bob.d.teamDirs() {
		if td.Name == "returns" {
			returns = td.Team
		}
	}
	joinTeam(t, bob, alice, returns)
	for _, td := range alice.d.teamDirs() {
		if td.Name == "returns" && td.Dir != alice.abs("returns") {
			t.Fatalf("returns lies in %s", td.Dir)
		}
	}
}
