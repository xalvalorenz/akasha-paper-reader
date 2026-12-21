package main

// Extraction is separate from raw PDF text and from the seven-branch analysis.
// No model answer, note or imported analysis can change bibliographic provenance.
import (
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type Formula struct {
	Page       int       `json:"page"`
	Tex        string    `json:"tex"`
	Raw        string    `json:"raw"`
	Context    string    `json:"context,omitempty"`
	Number     string    `json:"number,omitempty"`
	Confidence string    `json:"confidence"`
	Reason     string    `json:"reason,omitempty"`
	Display    bool      `json:"display"`
	Box        []float64 `json:"box"`
	Edit       string    `json:"edit,omitempty"`
	Proposal   string    `json:"proposal,omitempty"`
	// Only the service may populate these from the pre-upgrade local record.
	PreviousTex string `json:"previousTex,omitempty"`
	Unresolved  bool   `json:"unresolved,omitempty"`
}
type MathChange struct {
	Index int
	Page  int
	Tex   string
}
type RefCorrection struct {
	Action   string `json:"action"`
	TargetID string `json:"targetID,omitempty"`
	Note     string `json:"note,omitempty"`
}
type refResult struct {
	ReferenceMatch
	Correction *RefCorrection `json:"correction,omitempty"`
}

func (h *Hub) indexReferences(p Paper) {
	if h.refs == nil {
		h.refs = map[string]ReferenceSet{}
		h.corrections = map[string]map[string]RefCorrection{}
	}
	h.corrections[p.ID] = p.Corrections
	if old := h.records[p.ID]; old != nil && old["title"] == p.Data.Title && old["mode"] == p.Mode {
		return
	}
	// A user-supplied or originally imported title is not replaced by model metadata.
	if p.LocalTitle != "" {
		p.Data.Title = p.LocalTitle
		p.Mode = "local"
	}
	set := ReferenceIndex(p)
	if p.LocalTitle != "" && !strings.EqualFold(strings.TrimSuffix(p.Name, filepath.Ext(p.Name)), p.LocalTitle) {
		set.Title = p.LocalTitle
	}
	h.refs[p.ID] = set
	h.resolved = nil
}
func (h *Hub) referenceListing(id string) Map {
	if h.resolved == nil {
		h.resolved = ResolveReferences(h.refs)
	}
	index := map[string]Map{}
	matches := map[string][]refResult{}
	for origin, set := range h.refs {
		index[origin] = Map{"title": set.Title, "doi": set.DOI, "arxiv": set.ArXiv, "truncated": set.Truncated}
		if id != "" && origin != id {
			continue
		}
		rows := []refResult{}
		for _, r := range h.resolved[origin] {
			row := refResult{ReferenceMatch: r}
			if c, ok := h.corrections[origin][r.Key]; ok {
				// A removed link target must never resolve to some other library entry.
				row.Correction = &c
			}
			rows = append(rows, row)
		}
		matches[origin] = rows
	}
	return Map{"index": index, "matches": matches}
}

func validTex(t string) bool {
	return len(t) <= 8000 && !strings.ContainsAny(t, "\x00$") && strings.TrimSpace(t) != ""
}
func checkMathSize(m []Formula) error {
	b, err := json.Marshal(m)
	if len(m) > 6000 || err != nil || len(b) > 10<<20 {
		return errors.New("公式记录过多或过长，请缩小范围")
	}
	return nil
}

// PDF.js records normalized boxes at five decimal places. Never move an edit
// by list index, approximate overlap or a repeated string on the same page.
// Only an exact one-to-one anchor may inherit a correction or suggestion.
func mergeLayout(old, next []Formula) ([]Formula, error) {
	type anchor struct {
		page                 int
		box                  [4]float64
		raw, context, number string
	}
	key := func(f Formula) anchor {
		return anchor{f.Page, [4]float64(f.Box), f.Raw, f.Context, f.Number}
	}
	count := make(map[anchor]int, len(old))
	for _, f := range old {
		if len(f.Box) != 4 || f.PreviousTex != "" || f.Unresolved {
			return nil, errors.New("旧公式索引异常，原记录已保留")
		}
		count[key(f)]++
	}
	unique := make(map[anchor]int, len(next))
	for i, f := range next {
		k := key(f)
		if _, seen := unique[k]; seen {
			unique[k] = -1
		} else {
			unique[k] = i
		}
	}
	for _, f := range old {
		k := key(f)
		i, ok := unique[k]
		if ok && i >= 0 && count[k] == 1 && strings.TrimSpace(f.Raw) != "" {
			next[i].Edit, next[i].Proposal = f.Edit, f.Proposal
			if f.Tex != next[i].Tex {
				next[i].PreviousTex = f.Tex
			}
			continue
		}
		// A suppressed author footnote may vanish. A user's work must not.
		// Whole-page image suggestions also lack a unique text anchor.
		if f.Edit != "" || f.Proposal != "" {
			f.Unresolved, f.Confidence = true, "low"
			f.Reason = "旧索引位置无法唯一对齐，单独保留，请对照原图核验"
			next = append(next, f)
		}
	}
	// Keep the order of the extractor within each page. Separate old entries
	// follow the new candidates on their own page, also in both exports.
	sort.SliceStable(next, func(i, j int) bool { return next[i].Page < next[j].Page })
	return next, nil
}

func insertLayout(p *Paper, q Request) error {
	if q.MathVersion == 0 && len(q.Math) == 0 {
		return nil
	}
	bad := errors.New("本机公式索引格式或页码无效，未写入")
	if (q.MathVersion != 1 && q.MathVersion != 2) || len(q.Math) > 6000 {
		return bad
	}
	for _, m := range q.Math {
		if m.Page < 1 || m.Page > len(p.Pages) || len(m.Box) != 4 || (m.Confidence != "low" && m.Confidence != "candidate") || len(m.Reason) > 1024 || len(m.Context) > 2048 || len(m.Raw) > 8192 || len(m.Number) > 60 || m.Edit != "" || m.Proposal != "" || m.PreviousTex != "" || m.Unresolved {
			return bad
		}
		if !validTex(m.Tex) && !(m.Tex == "" && m.Confidence == "low") {
			return bad
		}
		x, y, w, h := m.Box[0], m.Box[1], m.Box[2], m.Box[3]
		if x < 0 || y < 0 || w <= 0 || h <= 0 || x+w > 1.00001 || y+h > 1.00001 {
			return bad
		}
	}
	next := q.Math
	if len(p.Math) != 0 || p.MathVersion == 1 {
		if q.MathClipped {
			return errors.New("本次公式提取不完整，已保留旧索引与修订")
		}
		var err error
		next, err = mergeLayout(p.Math, append([]Formula(nil), next...))
		if err != nil {
			return err
		}
	}
	if err := checkMathSize(next); err != nil {
		return err
	}
	p.Math = next
	p.MathVersion = q.MathVersion
	p.MathClipped = q.MathClipped
	return nil
}

func (h *Hub) modifyResearch(p *Paper, q Request) error {
	switch q.Action {
	case "ref-edit":
		found := false
		for _, entry := range h.refs[p.ID].Entries {
			if entry.Key == q.RefKey {
				found = true
				break
			}
		}
		c := q.Correction
		if !found || utf8.RuneCountInString(c.Note) > 160 || strings.ContainsRune(c.Note, 0) {
			return errors.New("引文位置已变化或备注过长，未修改")
		}
		if p.Corrections == nil {
			p.Corrections = map[string]RefCorrection{}
		}
		switch c.Action {
		case "ignore":
			c.TargetID = ""
			p.Corrections[q.RefKey] = c
		case "link":
			if c.TargetID == p.ID || h.records[c.TargetID] == nil {
				return errors.New("请选择库中另一篇论文")
			}
			p.Corrections[q.RefKey] = c
		case "reset":
			delete(p.Corrections, q.RefKey)
		default:
			return errors.New("无法识别的引文校正")
		}
	default:
		if !strings.EqualFold(filepath.Ext(p.Name), ".pdf") {
			return errors.New("请打开 PDF 后再核对公式")
		}
		switch q.Action {
		case "math-index":
			if p.MathVersion < 0 || q.MathVersion <= p.MathVersion || q.MathVersion > 2 ||
				(q.MathVersion == 1 && len(p.Math) != 0) {
				return errors.New("已有索引或版本不匹配，原记录已保留")
			}
			// Migration requires identical page text, otherwise keep the old evidence.
			if len(q.Pages) != len(p.Pages) {
				return errors.New("重新提取的页数变化，已保留旧记录")
			}
			for i, v := range q.Pages {
				if v != p.Pages[i] {
					return errors.New("重新提取的文字有差异，已保留旧记录与页码")
				}
			}
			if err := insertLayout(p, q); err != nil {
				return err
			}
		case "math-edit":
			if q.MathIndex < 0 || q.MathIndex >= len(p.Math) || (q.Raw != "" && !validTex(q.Raw)) {
				return errors.New("请检查公式位置和 LaTeX 内容")
			}
			p.Math[q.MathIndex].Edit = q.Raw
		case "math-propose":
			if !q.Confirmed || len(q.MathChanges) == 0 || len(q.MathChanges) > 512 {
				return errors.New("请先核对整批公式建议")
			}
			seen, has := map[int]bool{}, map[int]bool{}
			for _, m := range p.Math {
				has[m.Page] = true
			}
			n := len(p.Math)
			for _, m := range q.MathChanges {
				if m.Page < 1 || m.Page > len(p.Pages) || !validTex(m.Tex) {
					return errors.New("图文建议内容或页码无效，未写入")
				}
				if m.Index == -1 && !has[m.Page] {
					has[m.Page] = true
					p.Math = append(p.Math, Formula{Page: m.Page, Confidence: "low", Reason: "仅有图像建议，原文位置与符号待核验", Display: true, Box: []float64{0, 0, 1, 1}, Proposal: m.Tex})
					continue
				}
				if m.Index < 0 || m.Index >= n || seen[m.Index] || p.Math[m.Index].Page != m.Page {
					return errors.New("图文建议与原始位置不符，未写入")
				}
				seen[m.Index] = true
				p.Math[m.Index].Proposal = m.Tex
			}
		default:
			return errors.New("无效操作")
		}
		if err := checkMathSize(p.Math); err != nil {
			return err
		}
	}
	p.Revision++
	return nil
}

// Compact edge descriptions for the main reading view, kept separate from
// inferred links in the analysis. Recompute after changes to the library.
func (h *Hub) referenceEdges() map[string][]Map {
	if h.resolved == nil {
		h.resolved = ResolveReferences(h.refs)
	}
	all := map[string][]Map{}
	for src, matches := range h.resolved {
		for _, m := range matches {
			dst := m.TargetID
			c, manual := h.corrections[src][m.Key]
			if manual {
				if c.Action != "link" {
					continue
				}
				dst = c.TargetID
			} else if m.Status != "matched" {
				continue
			}
			if src == dst || h.records[dst] == nil || h.records[dst]["mode"] == "sample" || m.Page <= 0 || m.Quote == "" {
				continue
			}
			row := Map{"src": src, "dst": dst, "basis": m.Basis, "manual": manual, "page": m.Page, "quote": m.Quote, "version": m.Version, "label": m.Label}
			row["targetArxiv"], row["targetDOI"] = h.refs[dst].ArXiv, h.refs[dst].DOI
			all[src] = append(all[src], row)
			all[dst] = append(all[dst], row)
		}
	}
	return all
}
