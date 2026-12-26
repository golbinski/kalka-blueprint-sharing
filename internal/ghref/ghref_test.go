package ghref

import "testing"

// A snippet has the named lines, and a few around them apart.
func TestCutAround(t *testing.T) {
	file := []byte("1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	for _, c := range []struct {
		from, to            int
		before, text, after string
	}{
		{5, 6, "2\n3\n4\n", "5\n6\n", "7\n8\n9\n"},
		{1, 1, "", "1\n", "2\n3\n4\n"},
		{8, 9, "5\n6\n7\n", "8\n9\n", ""},
		{0, 0, "", string(file), ""}, // no lines are named, so none are around them
	} {
		s, warns := Cut(file, Target{Path: "a.go", From: c.from, To: c.to})
		if s.Before != c.before || s.Text != c.text || s.After != c.after || len(warns) != 0 {
			t.Errorf("L%d-L%d: %q %q %q %v", c.from, c.to, s.Before, s.Text, s.After, warns)
		}
	}
}
