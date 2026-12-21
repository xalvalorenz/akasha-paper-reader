package main

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLocalOutline(t *testing.T) {
	papers := []struct {
		pages     []string
		evidence  []string
		positions []int
	}{
		{
			[]string{
				"Approximation of integrals\nAbstract. Approximation of integrals by finite sums is studied.\nKeywords: Hilbert space, Barron norms\n1 Introduction\nIntegration in high dimensions is expensive.\nMotivated by a variance estimate, we seek a quadrature formula.",
				"2 Methods\nDefinition 2.1. Let $H$ be a Hilbert space.\nTheorem 2.2. If $x=0$, then $2x=0$.\nProof. This follows by linearity.\n3 Conclusion\nThe error is bounded.\nAn open question is whether this bound is sharp.",
				"References\n[1] Another author. Theorem 9. This is just a title.",
			},
			[]string{"Introduction", "variance estimate", "Definition 2.1", "Theorem 2.2", "Conclusion", "open question", "Another author"},
			[]int{1, 1, 2, 2, 2, 2, 3},
		}, {
			[]string{
				"摘要：本文研究神经网络。\n一、引言\n研究的问题是如何逼近。已有研究给出初步答案。\n基本思想是利用正交性。\n我们定义新的内积。",
				"定理 1.1 设 $x=0$，则 $x+x=0$。证明：直接相加即得。\n结论\n我们得到误差估计。未来工作将考虑其他范数。",
			},
			[]string{"如何逼近", "正交性", "定义新的内积", "定理 1.1", "结论", "未来工作", "已有研究"},
			[]int{1, 1, 1, 2, 2, 2, 1},
		},
	}
	for _, p := range papers {
		a := outline("Test", "Author", p.pages)
		if a.Authors != "Author" || len(a.Branches) != 7 || len(a.Links) != 0 {
			t.Fatalf("missing data %+v", a)
		}
		for i, b := range a.Branches {
			if b.ID != analysisIDs[i] || utf8.RuneCountInString(b.Label) > 14 || len(b.Items) == 0 {
				t.Errorf("invalid branch %+v", b)
			}
			found := false
			for _, it := range b.Items {
				if it.Page == p.positions[i] && strings.Contains(it.Body, p.evidence[i]) {
					found = true
				}
				if it.Basis != "原文" || it.Page <= 0 || !strings.Contains(p.pages[it.Page-1], strings.TrimSuffix(it.Body, "…")) || utf8.RuneCountInString(it.Title) > 20 || !strings.Contains(it.Source, "自动摘录") {
					t.Errorf("unfaithful excerpt %s: %+v", b.ID, it)
				}
			}
			if !found {
				t.Errorf("did not find %s in %+v", p.evidence[i], b)
			}
		}
		bs, _ := json.Marshal(a)
		if _, e := parseAnalysis(string(bs)); e != nil {
			t.Fatal(e)
		}
		proof := a.Branches[3].Items
		if len(proof) != 2 || !strings.Contains(proof[1].Body, "直接相加") && !strings.Contains(proof[1].Body, "linearity") {
			t.Errorf("unexpected proof %+v", proof)
		}
	}
}

func TestLocalGaps(t *testing.T) {
	for _, pages := range [][]string{nil, {"", "  \n "}, {"A paper without other information."}} {
		a := outline("", "", pages)
		if len(a.Branches) != 7 || a.Title == "" || a.Summary == "" {
			t.Fatal("empty outline")
		}
		for _, b := range a.Branches {
			if len(b.Items) != 1 || b.Items[0].Page != 0 || b.Items[0].Basis != "待核对" {
				t.Errorf("unlabeled gap: %+v", b)
			}
		}
	}
}

func TestLocalTeX(t *testing.T) {
	raw := "\\section{Introduction}\nA problem.\n\\begin{theorem} $f=0$.\\end{theorem}\n\\begin{proof}\n" + strings.Repeat("这是一个测试。", 240) + "\\end{proof}"
	a := outline("题目", "", []string{raw})
	p := a.Branches[3].Items
	if len(p) != 2 || !strings.HasSuffix(p[1].Body, "…") || !utf8.ValidString(p[1].Body) || utf8.RuneCountInString(p[1].Body) > 1400 {
		t.Fatal("TeX proof excerpt missing or broken")
	}
}

func BenchmarkLocalOutline(b *testing.B) {
	pages := make([]string, 160)
	for i := range pages {
		pages[i] = strings.Repeat("A sample line of text found on the page with equations.\n", 100) + "\nTheorem 1. A statement.\nProof. An argument."
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		outline("", "", pages)
	}
}

func TestLocalCitationBoundary(t *testing.T) {
	pages := []string{"摘要\n中文摘要。\n1. Introduction\nMain problem.\nReferences\n[1] Author. Theorem 78.\n\f", "Appendix\nProof of Theorem 2.3. We proceed by induction.\n定理中的条件可以放宽。"}
	a := outline("Title", "", pages)
	if strings.Contains(a.Summary, "Introduction") || !strings.Contains(a.Summary, "中文摘要") {
		t.Errorf("bad abstract: %q", a.Summary)
	}
	if p := a.Branches[3].Items; len(p) != 1 || p[0].Page != 2 || !strings.Contains(p[0].Body, "induction") {
		t.Errorf("unexpected evidence in proof: %+v", p)
	}
	if !strings.Contains(pages[0], "\f") {
		t.Error("paper mutated")
	}
	bs, _ := json.Marshal(a)
	if _, e := parseAnalysis(string(bs)); e != nil {
		t.Fatal(e)
	}
}
