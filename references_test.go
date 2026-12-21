package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func refFixture(title string, pages ...string) ReferenceSet {
	return ReferenceIndex(Paper{Name: "synthetic.pdf", Data: Analysis{Title: title}, Mode: "local", Pages: pages})
}

func TestReferenceDirectedLocalEvidence(t *testing.T) {
	const marker = "Proposition 7 (Theorem 3 in [8])."
	pages := []string{"arXiv:2502.01234v2 [math.NA] 3 Feb 2025\nSynthetic source\nAbstract\nConsider [8, 9].\n" + marker + "\nA discussion of arXiv:1705.02468.", "7. References\n[8] A. Hunter and B. Tester. Sample long-term error estimates for de-\n", "terministic networks. arXiv preprint arXiv:2211.\n12345, 2022.\n[9] Missing fields.\nAppendix A\n[10] Not a citation."}
	s := refFixture("Synthetic Source", pages...)
	if s.ArXiv != "2502.01234v2" || len(s.Entries) != 2 || s.Truncated {
		t.Fatalf("%+v", s)
	}
	entry := s.Entries[0]
	if entry.Label != "[8]" || entry.Page != 2 || entry.EndPage != 3 || entry.ArXiv != "2211.12345" || entry.Title != "Sample long-term error estimates for deterministic networks" || !strings.Contains(pages[1], entry.Quote) || entry.Quote == "" {
		t.Fatalf("%+v", entry)
	}
	if len(entry.Mentions) != 2 || entry.Mentions[0].Page != 1 || entry.Mentions[0].Quote != marker {
		t.Fatalf("%+v", entry.Mentions)
	}
	target := ReferenceIndex(Paper{Name: "fixture.pdf", Mode: "local", Data: Analysis{Title: "fixture"}, Pages: []string{"arXiv:2211.12345v4 [math.NA] 1 Jan 2023\nSample Long-Term Error Estimates\nfor Deterministic Networks\nA. Hunter and B. Tester\nAbstract\nA discussion of 10.4567/not-own."}})
	if target.Title != "Sample Long-Term Error Estimates for Deterministic Networks" || target.DOI != "" {
		t.Fatalf("%+v", target)
	}
	library := map[string]ReferenceSet{"src": s}
	if got := ResolveReferences(library)["src"][0]; got.Status != "unmatched" || got.TargetID != "" {
		t.Fatalf("%+v", got)
	}
	library["dst"] = target
	matched := ResolveReferences(library)
	row := matched["src"][0]
	if row.Status != "matched" || row.TargetID != "dst" || row.Basis != "arxiv" || row.Version != "unspecified" || row.Key != entry.Key || len(matched["dst"]) > 0 || matched["src"][1].Status != "unmatched" {
		t.Fatalf("%+v", matched)
	}
	library["otherVersion"] = ReferenceSet{Title: "An earlier paper title", ArXiv: "2211.12345v2"}
	if check := ResolveReferences(library)["src"][0]; check.Status != "ambiguous" || check.TargetID != "" {
		t.Fatal("unversioned work selected one of multiple versions")
	}
	if got := refFixture("Changed source title", pages...).Entries[0].Key; got != entry.Key {
		t.Fatal("title changed stable correction key")
	}
}

func TestReferenceIdentityAndFrontMatter(t *testing.T) {
	for _, f := range []struct{ name, first, doi, ar string }{
		{"doi", "DOI: 10.1016/Example.(12).", "10.1016/example.(12)", ""},
		{"split-doi", "https://DOI.org/10.12345/\nA4.B/2", "10.12345/a4.b/2", ""},
		{"legacy-arxiv", "ArXiv:math.NA/0301234v2", "", "math.na/0301234v2"},
		{"split-arxiv", "arXiv:2407.\n01023v3 [math.PR]", "", "2407.01023v3"},
		{"arxiv-url", "https://arxiv.org/pdf/2407.01023v3.pdf", "", "2407.01023v3"},
		{"arxiv-doi", "doi:10.48550/arXiv.2407.01023", "", "2407.01023"},
		{"exclude-body", "Abstract\nWe extend arXiv:2212.00001 and DOI:10.5012/no.\nReferences\n[1] DOI:10.1234/excluded.", "", ""},
		{"dated-end-stamp", "Abstract\nWe revisit [2].\narXiv:2301.12345v2 [math.NA] 1 Feb 2023", "", "2301.12345v2"},
		{"invalid-month", "arXiv:2213.12345v2", "", ""},
		{"suspicious-two", "doi:10.0102/a\ndoi:10.0102/b", "", ""},
	} {
		t.Run(f.name, func(t *testing.T) {
			doc := refFixture("Sample source", f.first)
			if doc.DOI != f.doi || doc.ArXiv != f.ar {
				t.Fatalf("self identifiers %+v", doc)
			}
		})
	}
	p := Paper{Mode: "plan", Name: "arXiv:2311.12345.pdf", Data: Analysis{Title: "Invented by a model"}, Pages: []string{"Ordinary prose without a reliable heading."}}
	if doc := ReferenceIndex(p); doc.Title != "" || doc.ArXiv != "" {
		t.Fatalf("unguarded identity %+v", doc)
	}
}

func TestReferenceConflictAndVersion(t *testing.T) {
	for _, f := range []struct {
		name, record               string
		targets                    map[string]ReferenceSet
		status, basis, id, version string
		n                          int
	}{
		{"doi-fold", "A. Hunter. Test Study. https://doi.org/10.3456/EX.\nQ2.)", map[string]ReferenceSet{"a": {DOI: "10.3456/ex.q2"}}, "matched", "doi", "a", "", 1},
		{"title-punctuation", "Example, J. (2020). A sample: ridge-\nfunction result. Journal.", map[string]ReferenceSet{"a": {Title: "A Sample Ridge Function Result"}}, "matched", "title", "a", "", 1},
		{"title-no-partial", "Example, J. (2020). A sample: ridge function result on spheres.", map[string]ReferenceSet{"a": {Title: "A Sample Ridge Function Result"}}, "unmatched", "none", "", "", 0},
		{"chinese-title", "张某. 《张量近似方法》. 研究期刊, 2021.", map[string]ReferenceSet{"a": {Title: "张量近似方法"}}, "matched", "title", "a", "", 1},
		{"same-title", "A. Hunter. Approximation by Sums. Example.", map[string]ReferenceSet{"a": {Title: "Approximation by Sums"}, "b": {Title: "Approximation by sums"}}, "ambiguous", "title", "", "", 2},
		{"same-id", "arXiv:2012.12345.", map[string]ReferenceSet{"a": {ArXiv: "2012.12345v2"}, "b": {ArXiv: "2012.12345v4"}}, "ambiguous", "arxiv", "", "", 2},
		{"version", "arXiv:2012.12345V2.", map[string]ReferenceSet{"a": {ArXiv: "2012.12345v2"}, "b": {ArXiv: "2012.12345v4"}}, "matched", "arxiv", "a", "exact", 1},
		{"different-version", "arXiv:2012.12345v2.", map[string]ReferenceSet{"b": {ArXiv: "2012.12345v4"}}, "matched", "arxiv", "b", "different", 1},
		{"distinct-identifiers", "arXiv:2012.12345. doi:10.2040/xyz.", map[string]ReferenceSet{"a": {ArXiv: "2012.12345v3"}, "b": {DOI: "10.2040/xyz"}}, "ambiguous", "conflict", "", "", 2},
		{"title-conflict", "A. Author. A second title. doi:10.2040/xyz.", map[string]ReferenceSet{"a": {Title: "A second title"}, "b": {DOI: "10.2040/xyz"}}, "ambiguous", "conflict", "", "", 2},
		{"identifier-mismatch", "A. Author. A second title. doi:10.2040/xyz.", map[string]ReferenceSet{"a": {Title: "A second title", DOI: "10.2040/uvw"}}, "ambiguous", "conflict", "", "", 1},
		{"multi-arxiv", "arXiv:2012.12345. arXiv:2012.12346.", map[string]ReferenceSet{"a": {ArXiv: "2012.12346v2"}}, "ambiguous", "conflict", "", "", 1},
		{"missing", "???", map[string]ReferenceSet{"a": {Title: "A second title"}}, "unmatched", "none", "", "", 0},
		{"self", "doi:10.1111/ex", map[string]ReferenceSet{}, "unmatched", "none", "", "", 0},
	} {
		t.Run(f.name, func(t *testing.T) {
			f.targets["src"] = refFixture("Source Study", "DOI:10.1111/ex\nReferences\n[1] "+f.record)
			rows := ResolveReferences(f.targets)["src"]
			if len(rows) != 1 {
				t.Fatalf("%+v", rows)
			}
			row := rows[0]
			if row.Status != f.status || row.Basis != f.basis || row.TargetID != f.id || row.Version != f.version || len(row.Candidates) != f.n {
				t.Fatalf("%+v", row)
			}
			if !reflect.DeepEqual(rows, ResolveReferences(f.targets)["src"]) {
				t.Fatal("unstable candidates")
			}
			raw, _ := json.Marshal(row)
			if strings.Contains(string(raw), "targetID") && row.TargetID == "src" {
				t.Fatal("self-reference")
			}
		})
	}
}

func TestReferenceFormatsAndLimits(t *testing.T) {
	for _, f := range []struct {
		name, raw string
		n         int
	}{
		{"no-heading", "[1] As a numbered claim. doi:10.1111/abc.", 0},
		{"Chinese", "参考文献：\n【1】张某. 样本方法.\n【2】王某. 另一方法.\n附录\n【3】额外资料.", 2},
		{"plain", "References\n1. First. A full title.\n2. Second. Another full title.", 2},
		{"year-on-line", "References\n[1] First. A full title.\n2001.\n[2] Second. Another full title.", 2},
		{"author-date", "Bibliography\nRoberts, A. (2020). A full title.\nHunter, B. (2019). Another full title.", 2},
		{"paragraph", "Works Cited\nA. Hunter. First title.\nA wrapped line.\n\nB. Hunter. Another title.", 2},
		{"tex", "\\begin{thebibliography}{99}\n\\bibitem{alex} A. Hunter. First title.\n\\bibitem{bo} B. Hunter. Another title.\n\\end{thebibliography}\n\\bibitem{other}", 2},
	} {
		t.Run(f.name, func(t *testing.T) {
			doc := refFixture("Synthetic group", f.raw)
			if len(doc.Entries) != f.n {
				t.Fatalf("%+v", doc)
			}
		})
	}
	doc := refFixture("Synthetic group", "References\n[1] doi:10.1234/xyz "+strings.Repeat("a", maxReferenceBytes)+"\n[2] A valid entry.")
	if !doc.Truncated || len(doc.Entries) != 1 || doc.Entries[0].Label != "[2]" {
		t.Fatal("oversized entry was used")
	}
	doc = refFixture("Synthetic group", "References\n"+strings.Repeat("[1] A synthetic entry.\n", maxReferences+2))
	if !doc.Truncated || len(doc.Entries) != maxReferences {
		t.Fatal("entry limit")
	}
}
