package main

import (
	"bytes"
	"context"
	"os"
	"reflect"
	"testing"
)

func import140(t *testing.T, c *hubTestClient, name string, pages []string) Paper {
	t.Helper()
	var added struct{ ID string }
	c.request(Request{Action: "import", Name: name + ".pdf", Pages: pages, File: []byte("%PDF-1.4\nmock " + name), Title: name}, 200, &added)
	return c.load(added.ID)
}
func TestResearchMigrationAndSuggestions(t *testing.T) {
	c := newHubTest(t)
	old := import140(t, c, "synthetic", []string{"Proposition 3. f ∈ C(X).\nα ≤ 2", ""})
	c.request(Request{Action: "note", ID: old.ID, Note: "keep my note"}, 200, nil)
	old = c.load(old.ID)
	layout := Request{Action: "math-index", ID: old.ID, Revision: old.Revision, MathVersion: 1, Pages: old.Pages, Math: []Formula{{Page: 1, Raw: "α ≤ 2", Tex: `\alpha \le 2`, Confidence: "low", Box: []float64{.25, .4, .3, .1}}}}
	path := c.h.path(old.ID, ".json")
	disk := func() []byte {
		p, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	before := disk()
	for _, bad := range []string{"edited-text", "page", "bounds", "unsafe", "proposal", "clipped-box"} {
		q := layout
		q.Math = append([]Formula(nil), layout.Math...)
		switch bad {
		case "edited-text":
			q.Pages = []string{"other", ""}
		case "page":
			q.Math[0].Page = 3
		case "bounds":
			q.Math[0].Box = []float64{0.3, 0.4, 1, 1}
		case "unsafe":
			q.Math[0].Tex = "$a$"
		case "proposal":
			q.Math[0].Proposal = "model"
		case "clipped-box":
			q.Math[0].Box = []float64{1}
		}
		c.request(q, 400, nil)
		if !bytes.Equal(before, disk()) {
			t.Fatalf("%s mutated paper", bad)
		}
	}
	var p Paper
	c.request(layout, 200, &p)
	if !reflect.DeepEqual(old.Data, p.Data) || !reflect.DeepEqual(old.Pages, p.Pages) || p.Note != old.Note || p.MathVersion != 1 || len(p.Math) != 1 {
		t.Fatal("migration damaged record")
	}
	q := Request{Action: "math-edit", ID: old.ID, MathIndex: 0, Revision: p.Revision, Raw: `\alpha \leq 2`}
	c.request(q, 200, &p)
	before = disk()
	c.request(q, 400, nil)
	q = Request{Action: "math-propose", ID: p.ID, Revision: p.Revision, MathChanges: []MathChange{{0, 1, "x"}, {1, 3, "y"}}}
	c.request(q, 400, nil)
	q.Confirmed = true
	c.request(q, 400, nil)
	q.MathChanges[1] = q.MathChanges[0]
	c.request(q, 400, nil)
	q.MathChanges[1] = MathChange{-1, 2, `\beta`}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.h.run(ctx, q); err == nil || !bytes.Equal(before, disk()) {
		t.Fatal("committed invalid, stale or cancelled batch")
	}
	c.request(q, 200, &p)
	c.start(c.h.dir)
	v := c.load(old.ID)
	if len(v.Math) != 2 || v.Math[0].Edit != `\alpha \leq 2` || v.Math[0].Tex != layout.Math[0].Tex || v.Math[0].Proposal != "x" || v.Math[1].Confidence != "low" || v.Math[1].Tex != "" || v.Math[1].Proposal != `\beta` || v.Note != old.Note || !reflect.DeepEqual(v.Data, old.Data) {
		t.Fatal("suggestion replaced source or disappeared")
	}
}
func TestResearchGraphLifecycle(t *testing.T) {
	c := newHubTest(t)
	src := import140(t, c, "alpha", []string{"Synthetic Study\nAbstract\nAs in [7].", "References\n[7] A. Young. A second synthetic study. arXiv:2311.01234, 2023."})
	if len(c.h.referenceEdges()[src.ID]) != 0 {
		t.Fatal("edge with missing target")
	}
	dst := import140(t, c, "beta", []string{"arXiv:2311.01234v2 [math.NA]\nA second synthetic study\nA. Young\nAbstract\nText."})
	if len(c.h.resolved[src.ID]) != 1 {
		t.Fatal("automatic resolution on import")
	}
	row := c.h.resolved[src.ID][0]
	if row.TargetID != dst.ID || row.Status != "matched" || row.Page != 2 || row.Version != "unspecified" {
		t.Fatalf("wrong automatic edge %+v", row)
	}
	edges := c.h.referenceEdges()
	if len(edges[src.ID]) != 1 || len(edges[dst.ID]) != 1 || edges[dst.ID][0]["src"] != src.ID || edges[dst.ID][0]["dst"] != dst.ID {
		t.Fatal("edge orientation")
	}
	edit := Request{Action: "ref-edit", ID: src.ID, Revision: src.Revision, RefKey: row.Key, Correction: RefCorrection{Action: "ignore", Note: "private"}}
	c.request(edit, 200, &src)
	c.request(edit, 400, nil)
	c.start(c.h.dir)
	if len(c.h.referenceEdges()[dst.ID]) != 0 {
		t.Fatal("ignored edge returned")
	}
	edit.Revision = src.Revision
	edit.Correction = RefCorrection{Action: "link", TargetID: src.ID}
	c.request(edit, 400, nil)
	edit.Correction.TargetID = dst.ID
	c.request(edit, 200, &src)
	if c.h.referenceEdges()[dst.ID][0]["manual"] != true {
		t.Fatal("manual attribution lost")
	}
	c.request(Request{Action: "remove", ID: dst.ID}, 200, nil)
	if len(c.h.referenceEdges()[src.ID]) != 0 {
		t.Fatal("dangling target")
	}
}
