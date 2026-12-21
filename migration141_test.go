package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
)

// Isolated fixture: one author footnote disappears, two identical equations
// differ only by location, and one page contains an image-only suggestion.
func fixture141(t *testing.T) (*hubTestClient, Paper, Request) {
	t.Helper()
	c := newHubTest(t)
	foot := Formula{Page: 1, Raw: "X∗", Tex: "X^{*}", Confidence: "low", Box: []float64{.1, .2, .2, .1}}
	old := Formula{Page: 4, Raw: "max\n(a,b,c)∈supp(ρ)", Context: "norm (3) becomes", Display: true,
		Tex: `\max_{(a,b,c)\in}\operatorname{supp}_{(\rho)}`, Confidence: "low",
		Box: []float64{.37863, .26649, .2377, .02527}}
	duplicate := old
	duplicate.Box = []float64{.37863, .6, .2377, .02527}
	p := import140(t, c, "index upgrade", []string{foot.Raw, "", "Text", old.Raw + "\n" + old.Raw})
	c.request(Request{Action: "math-index", ID: p.ID, Revision: p.Revision, MathVersion: 1, Pages: p.Pages,
		Math: []Formula{foot, old, duplicate}}, 200, nil)
	c.request(Request{Action: "note", ID: p.ID, Note: "a private note"}, 200, nil)
	c.request(Request{Action: "star", ID: p.ID, Star: true}, 200, nil)
	c.request(Request{Action: "answer", ID: p.ID, Revision: c.load(p.ID).Revision, Question: "question", Raw: "answer"}, 200, nil)
	c.request(Request{Action: "math-edit", ID: p.ID, Revision: c.load(p.ID).Revision, MathIndex: 1,
		Raw: `\max_{(a,b,c)\in\mathrm{supp}(\rho)}`}, 200, nil)
	c.request(Request{Action: "math-propose", ID: p.ID, Confirmed: true, Revision: c.load(p.ID).Revision,
		MathChanges: []MathChange{{1, 4, `\max_{x\in S}`}, {-1, 2, `\alpha`}}}, 200, nil)

	// Opening a library must not itself rewrite the old record.
	c.start(c.h.dir)
	p = c.load(p.ID)
	if p.MathVersion != 1 || len(p.Math) != 4 || p.Math[1].Edit == "" || p.Math[1].Proposal == "" ||
		!p.Star || p.Note == "" || len(p.Chat) != 1 {
		t.Fatal("incomplete fixture")
	}
	old.Tex = `\max_{(a,b,c)\in\operatorname{supp}(\rho)}`
	duplicate.Tex = old.Tex
	// Change array order as well as count. No edit may follow the old index.
	return c, p, Request{Action: "math-index", ID: p.ID, Revision: p.Revision, MathVersion: 2, Pages: p.Pages,
		Math: []Formula{duplicate, old}}
}

func TestReindex141PreserveAndRestart(t *testing.T) {
	c, p, q := fixture141(t)
	c.request(q, 200, nil)
	for i := 0; i < 2; i++ {
		c.start(c.h.dir)
		got := c.load(p.ID)
		if got.MathVersion != 2 || got.Revision != p.Revision+1 || len(got.Math) != 3 {
			t.Fatalf("restart %d: wrong index metadata or author marker retained", i)
		}
		scan, plain, edited := got.Math[0], got.Math[1], got.Math[2]
		if scan.Page != 2 || !scan.Unresolved || scan.Proposal != p.Math[3].Proposal || scan.Confidence != "low" ||
			plain.Edit != "" || plain.Proposal != "" || plain.PreviousTex != p.Math[2].Tex ||
			edited.Edit != p.Math[1].Edit || edited.Proposal != p.Math[1].Proposal || edited.Unresolved ||
			edited.PreviousTex != p.Math[1].Tex || edited.Tex != q.Math[1].Tex || edited.Raw != p.Math[1].Raw ||
			!reflect.DeepEqual(edited.Box, p.Math[1].Box) {
			t.Fatal("annotation moved, lost, or overwrote an original or new candidate")
		}
		unchanged := got
		unchanged.Math, unchanged.MathVersion, unchanged.Revision = p.Math, p.MathVersion, p.Revision
		if !reflect.DeepEqual(unchanged, p) {
			t.Fatal("non-index record changed")
		}
		for _, version := range []int{1, 2, 3} {
			replay := q
			replay.MathVersion, replay.Revision = version, got.Revision
			c.request(replay, 400, nil)
		}
	}
	c.request(Request{Action: "math-edit", ID: p.ID, Revision: p.Revision + 1, MathIndex: 2, Raw: ""}, 200, nil)
	c.start(c.h.dir)
	restored := c.load(p.ID).Math[2]
	if restored.Edit != "" || restored.Tex != q.Math[1].Tex || restored.PreviousTex != p.Math[1].Tex ||
		restored.Proposal != p.Math[1].Proposal {
		t.Fatal("revert destroyed history")
	}
}

func TestReindex141RefuseUnsafeChanges(t *testing.T) {
	c, p, q := fixture141(t)
	disk := func() []byte {
		b, err := os.ReadFile(c.h.path(p.ID, ".json"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := disk()
	for _, bad := range []string{"revision", "same-version", "future-version", "truncated", "page-count",
		"text", "fake-edit", "fake-proposal", "fake-previous", "fake-unresolved", "bad-box", "overfull"} {
		r := q
		r.Math = append([]Formula(nil), q.Math...)
		switch bad {
		case "revision":
			r.Revision--
		case "same-version":
			r.MathVersion = 1
		case "future-version":
			r.MathVersion = 3
		case "truncated":
			r.MathClipped = true
		case "page-count":
			r.Pages = r.Pages[:3]
		case "text":
			r.Pages = append([]string(nil), r.Pages...)
			r.Pages[3] += " "
		case "fake-edit":
			r.Math[0].Edit = "other"
		case "fake-proposal":
			r.Math[0].Proposal = "other"
		case "fake-previous":
			r.Math[0].PreviousTex = "other"
		case "fake-unresolved":
			r.Math[0].Unresolved = true
		case "bad-box":
			r.Math[0].Box = nil
		case "overfull":
			// The input fits; retaining the existing annotated rows would exceed the cap.
			for len(r.Math) < 6000 {
				r.Math = append(r.Math, q.Math[0])
			}
		}
		c.request(r, 400, nil)
		if !bytes.Equal(before, disk()) {
			t.Fatalf("unsafe migration %s changed the record", bad)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.h.run(ctx, q); !errors.Is(err, context.Canceled) || !bytes.Equal(before, disk()) {
		t.Fatal("cancelled migration committed")
	}
}

func TestReindex141AmbiguousAnchors(t *testing.T) {
	_, p, q := fixture141(t)

	for _, conflict := range []string{"duplicate-old", "duplicate-new", "context", "page", "number", "box", "raw", "filtered"} {
		old, fresh := []Formula{p.Math[1]}, []Formula{q.Math[1]}
		switch conflict {
		case "duplicate-old":
			old = append(old, q.Math[1])
		case "duplicate-new":
			fresh = append(fresh, q.Math[1])
		case "context":
			fresh[0].Context = "other"
		case "page":
			fresh[0].Page = 1
		case "number":
			fresh[0].Number = "3"
		case "box":
			fresh[0].Box = q.Math[0].Box
		case "raw":
			fresh[0].Raw += "x"
		case "filtered":
			fresh = nil
		}
		out, err := mergeLayout(old, fresh)
		if err != nil || len(out) != len(fresh)+1 {
			t.Fatalf("%s lost annotated candidate: %v", conflict, err)
		}
		orphan := out[len(out)-1]
		if !orphan.Unresolved || orphan.Confidence != "low" || orphan.Reason == "" || orphan.Edit != p.Math[1].Edit ||
			orphan.Tex != p.Math[1].Tex || orphan.Proposal != p.Math[1].Proposal ||
			!reflect.DeepEqual(orphan.Box, p.Math[1].Box) {
			t.Fatalf("%s destroyed original", conflict)
		}
		for _, f := range out[:len(fresh)] {
			if f.Edit != "" || f.Proposal != "" || f.PreviousTex != "" || f.Unresolved {
				t.Fatalf("%s misattributed old edit", conflict)
			}
		}
	}
}
