package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/config"
	"github.com/golbinski/kalka/internal/merge"
	"github.com/golbinski/kalka/internal/rtc"
	"github.com/golbinski/kalka/internal/syncproto"
	"github.com/golbinski/kalka/internal/teamlog"
	"github.com/golbinski/kalka/internal/transport"
)

// Random histories of one team over the sessions kalka runs, between real
// folders but without a network: members act on what they hold, sessions
// break off anywhere, kalka is started again (docs/session-model.md).

// pipeEnd is one side of a channel that breaks once left messages were
// sent on it, by either side.
type pipeEnd struct {
	in, out chan []byte
	wire    *wire
}

type wire struct {
	mu   sync.Mutex
	left int
	cut  chan struct{}
	once sync.Once
}

func (w *wire) close() { w.once.Do(func() { close(w.cut) }) }

var errCut = errors.New("the connection was cut")

func (p *pipeEnd) Send(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p.wire.mu.Lock()
	defer p.wire.mu.Unlock()
	if p.wire.left == 0 {
		p.wire.close()
	}
	p.wire.left--
	select {
	case <-p.wire.cut:
		return errCut
	default:
	}
	p.out <- raw
	return nil
}

func (p *pipeEnd) Receive(time.Duration) (transport.Envelope, error) {
	open := func(raw []byte) (transport.Envelope, error) {
		var head struct {
			Type string `json:"type"`
		}
		err := json.Unmarshal(raw, &head)
		return transport.Envelope{Type: head.Type, Raw: raw}, err
	}
	select { // what was sent before the cut arrives
	case raw := <-p.in:
		return open(raw)
	default:
	}
	select {
	case raw := <-p.in:
		return open(raw)
	case <-p.wire.cut:
		select {
		case raw := <-p.in:
			return open(raw)
		default:
			return transport.Envelope{}, io.EOF
		}
	}
}

// offNode is a node that is never connected.
type offNode struct {
	email, root string
	d           *Node
	log         *strings.Builder
}

// start starts kalka, or starts it again: Run does what it does at a start
// and drains, then the node is used without a network.
func (n *offNode) start(t *testing.T, now func() time.Time) {
	t.Helper()
	folder := filepath.Join(n.root, "blueprints")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	d, err := New(Options{Network: &rtc.Network{}, Config: &config.Config{Email: n.email, Rendezvous: "http://127.0.0.1:1", Folder: folder, UIPort: 1},
		ConfigDir: filepath.Join(n.root, "config"), Now: now, Log: n.log, Paused: true, manualReplication: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := d.Run(ctx); err != nil {
		t.Fatal(err)
	}
	d.work, d.stopping = context.Background(), context.Background()
	n.d = d
}

func (n *offNode) held(t *testing.T) *held {
	t.Helper()
	ts := n.d.teamDirs()
	if len(ts) != 1 {
		t.Fatalf("%s holds %d teams", n.email, len(ts))
	}
	h, err := n.d.heldTeam(ts[0].Team)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// meetOff runs a session from a to b that breaks after msgs messages, or
// not at all when msgs is negative.
func meetOff(t *testing.T, a, b *offNode, msgs int) (SessionResult, error) {
	t.Helper()
	w := &wire{left: msgs, cut: make(chan struct{})}
	ab, ba := make(chan []byte, 4096), make(chan []byte, 4096)
	ca, cb := &pipeEnd{ba, ab, w}, &pipeEnd{ab, ba, w}
	done := make(chan struct{})
	team := a.held(t).dir.Team
	go func() {
		defer close(done)
		defer w.close()
		first, err := cb.Receive(0)
		if err != nil {
			return
		}
		_, _ = b.d.exchange(cb, transport.Peer{Email: a.email, Key: a.d.pub}, team, &first)
	}()
	res, err := a.d.exchange(ca, transport.Peer{Email: b.email, Key: b.d.pub}, team, nil)
	w.close()
	<-done
	a.d.bg.Wait()
	b.d.bg.Wait()
	return res, err
}

type offTeam struct {
	ns  []*offNode
	id  []string
	log strings.Builder
	now func() time.Time
}

func newOffTeam(t *testing.T, docs int) *offTeam {
	t.Helper()
	ticks := 0
	var mu sync.Mutex
	x := &offTeam{now: func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		ticks++
		return time.Date(2026, 11, 12, 9, 0, 0, 0, time.UTC).Add(time.Duration(ticks) * time.Second)
	}}
	for _, e := range []string{"marek", "zofia", "ewa", "olga"} {
		n := &offNode{email: e + "@parcels.example", root: t.TempDir(), log: &strings.Builder{}}
		n.start(t, x.now)
		x.ns = append(x.ns, n)
	}
	marek := x.ns[0]
	if _, err := marek.d.CreateTeam("parcels"); err != nil {
		t.Fatal(err)
	}
	h := marek.held(t)
	sg := marek.d.teamSigner(h.dir)
	for _, n := range x.ns[1:] {
		h = marek.held(t)
		if _, err := marek.d.commit(h.dir, []teamlog.Op{sg.AddMember(h.st.Heads, n.email, n.d.pub, "", x.now())}); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range x.ns[1:2] {
		if _, err := marek.d.SetOwner(h.dir.Team, n.email, true); err != nil {
			t.Fatal(err)
		}
	}
	h = marek.held(t)
	for _, n := range x.ns[1:] {
		td := n.d.newTeamDir("parcels", h.dir.Team)
		if _, err := teamlog.AppendFile(td.Log, h.ops); err != nil {
			t.Fatal(err)
		}
	}
	for i := range docs {
		n := x.ns[2+i%2]
		p := filepath.Join(n.held(t).dir.Dir, fmt.Sprintf("d%d-domain.md", i))
		doc, err := bp.Parse([]byte(fmt.Sprintf("---\nkalka_kind: domain\nkalka_domain: d%d\n---\n# Lockers\n\nWord none.\n", i)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, doc.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		n.d.Store.Forget(p)
		r, err := n.d.Release(p, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		f, err := n.d.Store.Load(r.Path)
		if err != nil {
			t.Fatal(err)
		}
		x.id = append(x.id, f.Doc.KalkaID())
	}
	x.wait()
	return x
}

func (x *offTeam) wait() {
	for _, n := range x.ns {
		n.d.bg.Wait()
	}
}

func (n *offNode) file(t *testing.T, id string) (string, *bp.Document) {
	t.Helper()
	f, err := n.d.Store.FindIn(n.held(t).dir.Dir, id)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		return "", nil
	}
	return f.Path, f.Doc
}

// write replaces the text's last word on disk, as an editor would.
func (n *offNode) write(t *testing.T, id, word string) {
	t.Helper()
	p, doc := n.file(t, id)
	at := strings.Index(doc.Plan(), "Word ")
	old := strings.SplitN(doc.Plan()[at:], "\n", 2)[0]
	raw := strings.Replace(string(doc.Bytes()), old, "Word "+word+".", 1)
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	n.d.Store.Forget(p)
}

// state is all a member holds, in one line per thing, and what is not
// settled about it.
func (n *offNode) state(t *testing.T) (holds string, open []string) {
	h := n.held(t)
	set := n.d.replicaSet(h)
	lines := []string{strings.Join(h.st.Heads, " "), digest(set, n.d.snapInventory(h, set))}
	for _, id := range slices.Sorted(maps.Keys(set)) {
		td := set[id]
		if td.tomb {
			lines = append(lines, id[:8]+" deleted")
			continue
		}
		lines = append(lines, id[:8]+" shows "+td.doc.PlanHash()[:8])
		if td.chain.Pending != nil {
			open = append(open, fmt.Sprintf("%s: %s is awaited", id[:8], td.chain.Pending.Owner))
		}
		if head, ok := td.chain.Head(); ok && head.Release.Plan != td.doc.PlanHash() {
			open = append(open, fmt.Sprintf("%s: the file does not show version %d", id[:8], head.Release.Version))
		}
	}
	return strings.Join(lines, "\n"), open
}

func (x *offTeam) step(t *testing.T, rng *rand.Rand, seen map[string]int, comments map[string]string) {
	i := rng.Intn(len(x.ns))
	n := x.ns[i]
	id := x.id[rng.Intn(len(x.id))]
	p, doc := n.file(t, id)
	say := func(kind string, err error) {
		if err == nil {
			seen[kind]++
			fmt.Fprintf(&x.log, "%s: %s %s\n", n.email[:5], kind, id[:8])
		}
	}
	other := x.ns[rng.Intn(len(x.ns))]
	switch k := rng.Intn(20); {
	case k < 5: // edit and release
		if doc == nil {
			return
		}
		h := n.held(t)
		if merge.Releases(entriesOf(doc), id, h.team()).NextSigner() != n.email {
			return
		}
		n.write(t, id, strconv.Itoa(rng.Intn(1000)))
		_, err := n.d.Release(p, "", nil)
		say("release", err)
	case k == 5 && doc != nil:
		_, err := n.d.Handoff(p, other.email)
		say("hand over", err)
	case k == 6 && doc != nil:
		e, err := n.d.AddEntry(EntryRequest{Path: p, Kind: bp.KindComment, Body: "Number them."})
		if err == nil {
			comments[e.ID] = id
		}
		say("comment", err)
	case k == 7 && doc != nil:
		_, err := n.d.Reassign(p, other.email)
		say("reassign to "+other.email[:5], err)
	case k == 8 && doc != nil && rng.Intn(2) == 0:
		say("delete", n.d.Delete(p))
	case k == 9 && i == 0:
		_, err := n.d.SetOwner(n.held(t).dir.Team, x.ns[1].email, rng.Intn(2) == 0)
		say("change zofia's ownership", err)
	case k == 10:
		n.d.bg.Wait()
		n.start(t, x.now)
		say("start again", nil)
	default:
		if other == n {
			return
		}
		msgs := -1
		if rng.Intn(2) == 0 {
			msgs = rng.Intn(14)
		}
		_, err := meetOff(t, n, other, msgs)
		kind := "session with " + other.email[:5]
		if err != nil {
			kind = "broken " + kind
		}
		say(kind+fmt.Sprintf(" (%d)", msgs), nil)
	}
	n.d.bg.Wait()
}

// Whatever members did, and wherever sessions broke off: once everyone has
// met, all hold the same log, documents and versions and show the same
// texts, the files show the versions that count, nobody is awaited, and no
// comment on a document that is there is lost (S4 to S6).
// KALKA_HISTORIES sets how many histories are tried, KALKA_FIRST the first.
func TestSessionHistories(t *testing.T) {
	n := 6
	if s := os.Getenv("KALKA_HISTORIES"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	noCatchUp(t)
	first, _ := strconv.Atoi(os.Getenv("KALKA_FIRST"))
	const parts = 3
	for part := range parts {
		t.Run(strconv.Itoa(part), func(t *testing.T) {
			t.Parallel()
			seen := map[string]int{}
			for seed := first + part; seed < first+n; seed += parts {
				x := newOffTeam(t, 2)
				rng, comments := rand.New(rand.NewSource(int64(seed))), map[string]string{}
				for range 50 {
					x.step(t, rng, seen, comments)
				}
				fmt.Fprintln(&x.log, "-- everyone meets")
				why := ""
				for pass := range 5 {
					for i := 1; i < len(x.ns); i++ {
						meetOff(t, x.ns[i-1], x.ns[i], -1)
					}
					for i := len(x.ns) - 1; i > 0; i-- {
						meetOff(t, x.ns[i], x.ns[i-1], -1)
					}
					why = ""
					want, _ := x.ns[0].state(t)
					for _, n := range x.ns {
						got, open := n.state(t)
						if got != want {
							why += fmt.Sprintf("%s differs from %s:\n%s\n--\n%s\n", n.email, x.ns[0].email, got, want)
						}
						for _, o := range open {
							why += n.email + ": " + o + "\n"
						}
					}
					if why == "" {
						seen[fmt.Sprintf("settled after pass %d", pass+1)]++
						break
					}
				}
				for c, id := range comments {
					if _, doc := x.ns[0].file(t, id); doc != nil && !slices.ContainsFunc(entriesOf(doc), func(e *bp.Entry) bool { return e.ID == c }) {
						why += "comment " + c + " on " + id[:8] + " is lost\n"
					}
				}
				if why != "" {
					t.Errorf("seed %d:\n%s%s", seed, why, x.log.String())
				}
			}
			t.Log(seen)
		})
	}
}

// unsettled says in what the members differ and what is still open.
func (x *offTeam) unsettled(t *testing.T) string {
	t.Helper()
	why := ""
	want, _ := x.ns[0].state(t)
	for _, n := range x.ns {
		got, open := n.state(t)
		if got != want {
			why += n.email + " differs; "
		}
		if len(open) > 0 {
			why += n.email + ": " + strings.Join(open, "; ") + "; "
		}
	}
	return why
}

// settled lets the members meet along a chain and back until nothing is
// open, and says what still is after five times.
func (x *offTeam) settled(t *testing.T) string {
	t.Helper()
	why := x.unsettled(t)
	for pass := 0; pass < 5 && why != ""; pass++ {
		for i := 1; i < len(x.ns); i++ {
			meetOff(t, x.ns[i-1], x.ns[i], -1)
		}
		for i := len(x.ns) - 1; i > 0; i-- {
			meetOff(t, x.ns[i], x.ns[i-1], -1)
		}
		why = x.unsettled(t)
	}
	return why
}

func noCatchUp(t *testing.T) {
	old := CatchUpTimeout
	CatchUpTimeout = 0
	t.Cleanup(func() { CatchUpTimeout = old })
}

func (n *offNode) releaseWord(t *testing.T, id, word string) {
	t.Helper()
	n.write(t, id, word)
	p, _ := n.file(t, id)
	if _, err := n.d.Release(p, "", nil); err != nil {
		t.Fatal(err)
	}
	n.d.bg.Wait()
}

// A new owner's release is made wherever the session that brought the
// reassignment, or the version it waits for, broke off (S5).
func TestReassignedOverBrokenSession(t *testing.T) {
	noCatchUp(t)
	for _, olgaCalls := range []bool{true, false} {
		for _, newVersion := range []bool{true, false} {
			t.Run(fmt.Sprintf("olga calls %v, new version %v", olgaCalls, newVersion), func(t *testing.T) {
				t.Parallel()
				for cut := 1; ; cut++ {
					x := newOffTeam(t, 1)
					x.settled(t)
					marek, ewa, olga := x.ns[0], x.ns[2], x.ns[3]
					if newVersion {
						ewa.releaseWord(t, x.id[0], "two")
						meetOff(t, ewa, marek, -1)
					}
					p, _ := marek.file(t, x.id[0])
					if _, err := marek.d.Reassign(p, olga.email); err != nil {
						t.Fatal(err)
					}
					marek.d.bg.Wait()
					a, b := marek, olga
					if olgaCalls {
						a, b = b, a
					}
					_, err := meetOff(t, a, b, cut)
					if why := x.settled(t); why != "" {
						t.Errorf("cut after %d messages (%v): %s", cut, err, why)
					}
					if err == nil {
						if cut < 8 {
							t.Fatalf("a session of %d messages: too short to test anything", cut)
						}
						return
					}
				}
			})
		}
	}
}

// Kalka is killed once the log is written, before it did anything about
// it: the next start does.
func TestReassignedOverStop(t *testing.T) {
	noCatchUp(t)
	x := newOffTeam(t, 1)
	x.settled(t)
	marek, olga := x.ns[0], x.ns[3]
	p, _ := marek.file(t, x.id[0])
	if _, err := marek.d.Reassign(p, olga.email); err != nil {
		t.Fatal(err)
	}
	marek.d.bg.Wait()
	h := olga.held(t)
	if _, err := olga.d.mergeOps(h, missingOps(marek.held(t), h.st.Heads)); err != nil {
		t.Fatal(err)
	}
	olga.start(t, x.now)
	if _, doc := olga.file(t, x.id[0]); doc.Owner() != olga.email {
		t.Errorf("the owner after the start is %s", doc.Owner())
	}
	if why := x.settled(t); why != "" {
		t.Error(why)
	}
}

// A member two versions behind gets both texts in one session.
func TestVersionsWithDocument(t *testing.T) {
	noCatchUp(t)
	x := newOffTeam(t, 1)
	x.settled(t)
	ewa, olga := x.ns[2], x.ns[3]
	ewa.releaseWord(t, x.id[0], "two")
	ewa.releaseWord(t, x.id[0], "three")
	if res, err := meetOff(t, olga, ewa, -1); err != nil || len(res.Received) != 1 || res.Versions == 0 {
		t.Errorf("the first session: %+v, %v", res, err)
	}
	if res, err := meetOff(t, olga, ewa, -1); err != nil || !res.Equal {
		t.Errorf("the second session had something left: %+v, %v", res, err)
	}
}

// Documents refused every time do not keep the others from arriving.
func TestRefusedDoNotBlock(t *testing.T) {
	noCatchUp(t)
	x := newOffTeam(t, 3) // the first and the last are Ewa's
	x.settled(t)
	ewa, olga := x.ns[2], x.ns[3]
	bad, good := x.id[0], x.id[2]
	if bad > good {
		bad, good = good, bad
	}
	// A release that renames the domain is signed right and always refused.
	p, _ := ewa.file(t, bad)
	f, err := ewa.d.Store.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	h := ewa.held(t)
	doc, err := bp.Parse(f.Raw)
	if err != nil {
		t.Fatal(err)
	}
	doc.SetFrontmatter("kalka_domain", "renamed")
	if doc, err = doc.Reparse(); err != nil {
		t.Fatal(err)
	}
	e, err := bp.NewRelease(doc, ewa.email, x.now(), 2, merge.Releases(entriesOf(f.Doc), bad, h.team()).Follows(), false, nil, "", ewa.d.signerIn(h))
	if err != nil {
		t.Fatal(err)
	}
	doc.AddEntry(e)
	if err := ewa.d.Store.Update(f, doc); err != nil {
		t.Fatal(err)
	}
	ewa.releaseWord(t, good, "new")
	old := syncproto.MaxWant
	syncproto.MaxWant = 1
	t.Cleanup(func() { syncproto.MaxWant = old })
	_, want := ewa.file(t, good)
	refused := false
	for range 40 { // each session asks for one of the two
		res, err := meetOff(t, olga, ewa, -1)
		if err != nil {
			t.Fatal(err)
		}
		refused = refused || len(res.Refused) > 0
		if _, got := olga.file(t, good); refused && got.PlanHash() == want.PlanHash() {
			return
		}
	}
	t.Errorf("after 40 sessions the good document is not here, or nothing was refused (%v)", refused)
}

// A document locked for longer than a write waits is brought up to date,
// and taken over, once it is free.
func TestReassignedWhileBusy(t *testing.T) {
	noCatchUp(t)
	old := syncproto.LockWait
	syncproto.LockWait = 200 * time.Millisecond
	t.Cleanup(func() { syncproto.LockWait = old })
	x := newOffTeam(t, 1)
	x.settled(t)
	marek, olga := x.ns[0], x.ns[3]
	p, _ := marek.file(t, x.id[0])
	if _, err := marek.d.Reassign(p, olga.email); err != nil {
		t.Fatal(err)
	}
	marek.d.bg.Wait()
	unlock, ok := olga.d.Store.Lock(x.id[0], time.Second)
	if !ok {
		t.Fatal("locked already")
	}
	early := make(chan bool, 1)
	time.AfterFunc(time.Second, func() {
		_, doc := olga.file(t, x.id[0])
		early <- doc.Owner() == olga.email
		unlock()
	})
	// meetOff waits for the work in the background, the later tries too.
	if _, err := meetOff(t, olga, marek, -1); err != nil {
		t.Fatal(err)
	}
	if <-early {
		t.Fatal("taken over in spite of the lock")
	}
	waitFor(t, "the release of the new owner", func() bool {
		_, doc := olga.file(t, x.id[0])
		return doc.Owner() == olga.email
	})
	olga.d.bg.Wait()
	if !strings.Contains(olga.log.String(), "is busy") {
		t.Error("the lock was never in the way")
	}
	if why := x.settled(t); why != "" {
		t.Error(why)
	}
}
