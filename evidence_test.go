package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestEvidenceFromSamples(t *testing.T) {
	h, e := newHub(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"barron", "tensor"} {
		p, e := h.read(id)
		if e != nil {
			t.Fatal(e)
		}
		for _, b := range p.Data.Branches {
			for _, x := range b.Items {
				if x.Page <= 0 || x.Page > len(p.Pages) || len([]rune(x.Quote)) < 8 || !strings.Contains(p.Pages[x.Page-1], x.Quote) {
					t.Fatalf("bad anchor %s %s", id, x.Title)
				}
				if b.ID == "proof" && (x.Step == "" || x.Assumption == "" || x.Reason == "" || x.Uncertainty == "") {
					t.Fatalf("step missing %s", x.Title)
				}
			}
		}
		if len(p.Data.Links) != 1 || !linkHits(p)[p.Data.Links[0].ID] {
			t.Fatal("missing reference")
		}
		p.Data.Links[0].Quote = "this sentence was not provided"
		if len(linkHits(p)) != 0 {
			t.Fatal("fabricated match")
		}
	}
}
func TestEditingProvenanceAndRevisions(t *testing.T) {
	h, err := newHub(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.read("barron")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	_, err = h.run(ctx, Request{Action: "load", ID: "tensor", Peek: true})
	if err != nil || h.cfg.Last != "barron" {
		t.Fatal("comparison modified reading position")
	}
	p.Data.Branches[3].Items[0].Page = len(p.Pages) + 1
	p.Data.Links[0].Page = -1
	raw, _ := json.Marshal(p.Data)
	q := Request{Action: "apply", ID: p.ID, Mode: "edit", Raw: string(raw), Revision: p.Revision}
	got, err := h.run(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	edited := got.(Paper)
	if edited.Mode != p.Mode || edited.Data.Branches[3].Items[0].Basis != "待核对" || edited.Data.Links[0].Page != 0 {
		t.Fatal("invalid page or edit source")
	}
	if _, err = h.run(ctx, q); err == nil {
		t.Fatal("stale edit accepted")
	}
	if _, err = parseAnalysis(strings.Replace(q.Raw, "\"links\":", "\"verified\":true,\"links\":", 1)); err == nil {
		t.Fatal("model verification flag accepted")
	}
}
func TestVisualsAndOriginalQuote(t *testing.T) {
	h, err := newHub(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	q := Request{Name: "test.pdf", File: []byte("%PDF-1.4\nsynthetic"), Pages: []string{"Theorem 1. Assume x is real. Then its square is nonnegative.", ""}, Visuals: []int{2, 1}}
	bad := q
	bad.Visuals = []int{1}
	if _, err = h.add(bad); err == nil {
		t.Fatal("incomplete flags accepted")
	}
	r, err := h.add(q)
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.read(r["id"].(string))
	if err != nil {
		t.Fatal(err)
	}
	x := p.Data.Branches[3].Items[0]
	if len(p.Visuals) != 2 || p.Visuals[1] != 1 || x.Quote == "" || !strings.Contains(q.Pages[0], x.Quote) {
		t.Fatal("no local evidence", x.Title)
	}
}

func TestLegacyLessonDoesNotOverwrite(t *testing.T) {
	h, err := newHub(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.read("barron")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range p.Data.Branches {
		for j := range b.Items {
			x := &b.Items[j]
			x.Quote, x.Step, x.Assumption, x.Reason, x.Uncertainty = "", "", "", "", ""
		}
	}
	for j := range p.Data.Links {
		p.Data.Links[j].Page = 0
		p.Data.Links[j].Quote = ""
	}
	p.Note = "我的旧笔记"
	if err := h.save(p); err != nil {
		t.Fatal(err)
	}
	f := h.path(p.ID, ".json")
	before, _ := readRegular(f)
	updated, err := h.read(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := readRegular(f)
	if string(before) != string(after) || updated.Data.Branches[3].Items[0].Quote == "" || updated.Note != p.Note {
		t.Fatal("demo upgrade")
	}
	p.Data.Title = "自定义示例"
	enrichDemo(&p)
	if p.Data.Title != "自定义示例" || p.Data.Branches[3].Items[0].Quote != "" {
		t.Fatal("changed sample overwritten")
	}
}
