package main

import (
	"reflect"
	"strings"
	"testing"
)

// Deliberately place the shorter work's exact title inside another title.
// A passage mentioning or quoting it is not evidence of a bibliography edge.
func TestReferenceTitleBoundaries141(t *testing.T) {
	for _, tc := range []struct {
		name, entry, status string
	}{
		{"quoted-full", "A. Torres. “Stable ridge estimates”. Journal.", "matched"},
		{"quoted-with-date", "Torres, A. (2021) “Stable ridge estimates.”", "matched"},
		{"quoted-part", "B. Chen. Variations on “Stable ridge estimates”. Journal.", "unmatched"},
		{"quoted-subtitle", "B. Chen. “Stable ridge estimates”: a sequel. Journal.", "unmatched"},
		{"similar", "B. Chen. Stable ridge estimates in two variables. Journal.", "unmatched"},
		{"no-title", "B. Chen. 2023.", "unmatched"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := refFixture("Another synthetic study", "References\n[5] "+tc.entry)
			got := ResolveReferences(map[string]ReferenceSet{"source": s, "short": {Title: "Stable ridge estimates"}})["source"]
			if len(got) != 1 || got[0].Status != tc.status ||
				(got[0].TargetID == "short") != (tc.status == "matched") {
				t.Fatalf("reference title boundary %+v", got)
			}
		})
	}
}

func TestReferenceSplitVersion141(t *testing.T) {
	for _, text := range []string{"arXiv:2401.01234\nv4", "arXiv:2401.0123\n4V4", "https://arxiv.org/pdf/2401\n.01234v4.pdf"} {
		t.Run(strings.ReplaceAll(text, "\n", "-"), func(t *testing.T) {
			a := refFixture("Synthetic paper index", "References\n[15] "+text)
			b := ReferenceIndex(Paper{Name: "b.pdf", Pages: []string{text + "\nStable ridge estimates\nA. Torres\nAbstract"}})
			if b.ArXiv != "2401.01234v4" || b.Title != "Stable ridge estimates" {
				t.Fatalf("lost the front-matter identity or title %+v", b)
			}
			m := ResolveReferences(map[string]ReferenceSet{
				"a": a, "b": b, "earlier": {ArXiv: "2401.01234v2"}, "different": {ArXiv: "2401.0123v4"},
			})["a"]
			if len(m) != 1 || m[0].ArXiv != b.ArXiv || m[0].TargetID != "b" ||
				m[0].Version != "exact" || m[0].Basis != "arxiv" || m[0].Quote != "[15] "+text {
				t.Fatalf("wrong target, version or text %+v", m)
			}
		})
	}
}

// Check what the main graph receives, not just the resolver. The incoming
// view of an edge must preserve the source, page, label and quote. A reverse
// edge needs its own reference entry even when both works have shared tags.
func TestGraphEvidenceBothViews141(t *testing.T) {
	c := newHubTest(t)
	const forward = "[15] A. Author. An indexed sample. arXiv:2311.\n01234, 2023."
	const back = "[2] DOI:10.4321/EXAMPLE."
	a := import140(t, c, "first", []string{"First study\nDOI:10.4321/example\nAbstract\nAn indexed sample.", "References\n" + forward})
	b := import140(t, c, "second", []string{"arXiv:2311.01234v4\nAn indexed sample\nA. Author\nAbstract\nReferences\n" + back})
	check := func(ambiguous bool) {
		t.Helper()
		edges := c.h.listing()["edges"].(map[string][]Map)
		want := 2
		if ambiguous {
			want = 1
		}
		if len(edges[a.ID]) != want || !reflect.DeepEqual(edges[a.ID], edges[b.ID]) {
			t.Fatalf("unexpected views %+v", edges)
		}
		seen := map[string]bool{}
		for _, e := range edges[a.ID] {
			src := e["src"].(string)
			if seen[src] || e["manual"] != false {
				t.Fatalf("duplicate or manual edge %+v", e)
			}
			seen[src] = true
			switch src {
			case a.ID:
				if ambiguous || e["dst"] != b.ID || e["page"] != 2 || e["quote"] != forward ||
					e["label"] != "[15]" || e["basis"] != "arxiv" || e["version"] != "unspecified" ||
					e["targetArxiv"] != "2311.01234v4" {
					t.Fatalf("forward edge %+v", e)
				}
			case b.ID:
				if e["dst"] != a.ID || e["page"] != 1 || e["quote"] != back || e["label"] != "[2]" ||
					e["basis"] != "doi" || e["targetDOI"] != "10.4321/example" {
					t.Fatalf("reverse edge %+v", e)
				}
			default:
				t.Fatalf("invented edge %+v", e)
			}
		}
	}
	check(false)
	c.start(c.h.dir)
	check(false)
	other := import140(t, c, "third", []string{"arXiv:2311.01234v1\nAn indexed sample\nA. Author\nAbstract"})
	check(true)
	row := c.h.resolved[a.ID][0]
	if row.Status != "ambiguous" || row.TargetID != "" || len(row.Candidates) != 2 || len(c.h.referenceEdges()[other.ID]) != 0 {
		t.Fatalf("same title with two possible versions %+v", row)
	}
	c.request(Request{Action: "remove", ID: other.ID}, 200, nil)
	check(false)
}
