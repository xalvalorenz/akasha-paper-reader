package main

// Citation indexing is local and independent of the user's notes and model
// suggestions. Raw text, page locations and proposed targets are separate.
// Some formats are intentionally left unresolved instead of guessing an edge.
import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ReferenceSet struct {
	Title     string           `json:"title"`
	DOI       string           `json:"doi"`
	ArXiv     string           `json:"arxiv"`
	Entries   []ReferenceEntry `json:"entries"`
	Truncated bool             `json:"truncated"`
}
type ReferenceMention struct {
	Page  int    `json:"page"`
	Quote string `json:"quote"`
}
type ReferenceEntry struct {
	Key      string             `json:"key"`
	Label    string             `json:"label"`
	Raw      string             `json:"raw"`
	Quote    string             `json:"quote"`
	Title    string             `json:"title"`
	DOI      string             `json:"doi"`
	ArXiv    string             `json:"arxiv"`
	Page     int                `json:"page"`
	EndPage  int                `json:"endPage"`
	Mentions []ReferenceMention `json:"mentions"`
	Conflict bool               `json:"conflict,omitempty"`
}
type ReferenceMatch struct {
	ReferenceEntry
	Status     string   `json:"status"`
	Basis      string   `json:"basis"`
	TargetID   string   `json:"targetID"`
	Candidates []string `json:"candidates"`
	Reason     string   `json:"reason"`
	Version    string   `json:"version"`
}

const (
	maxReferences        = 500
	maxReferenceBytes    = 4096
	maxBibliographyBytes = 384 << 10
	maxReferenceMentions = 6
	refArPrefix          = `(?i)\b(?:arxiv\s*[:：]|arxiv\.org/(?:abs|pdf|html)/|10\.48550/arxiv\.)\s*`
)

var (
	refHeader      = regexp.MustCompile(`(?i)^(?:(?:references|bibliography|reference list|works cited|literature cited|参考文献|引用文献|參考文獻)\s*[:：.。]?|\\begin\{thebibliography\}(?:\{[^}]*\})?)$`)
	refTail        = regexp.MustCompile(`(?i)^(?:(?:appendix|appendices|supplementary material|supplement|acknowledgments|acknowledgements)\b|附录|致谢|\\end\{thebibliography\})`)
	refLabel       = regexp.MustCompile(`^(?:[\[［【]\s*[0-9]{1,5}\s*[\]］】]|[\(（][0-9]{1,4}[\)）]|[0-9]{1,3}[.、)](?:\s+|$)|\\bibitem(?:\[[^\]]{1,60}\])?\{[^}]{1,80}\})`)
	refPageNum     = regexp.MustCompile(`^(?:[0-9]{1,4}|[-–—]\s*[0-9]{1,4}\s*[-–—])$`)
	refYearEnd     = regexp.MustCompile(`(?:19|20)[0-9]{2}[a-z]?[。.,;，；)]?$`)
	refAuthorYear  = regexp.MustCompile(`^[\pL][^?!;]{0,80}(?:,\s*|\s+)[(（](?:19|20)[0-9]{2}[a-z]?[)）]`)
	refMentions    = regexp.MustCompile(`[\[［【]\s*[0-9]{1,5}(?:\s*[,，;；]\s*[0-9]{1,5}){0,24}\s*[\]］】]`)
	refProposition = regexp.MustCompile(`(?i)\b(?:proposition|lemma|corollary|theorem)\b|定理|命题|引理|推论`)
	refDigits      = regexp.MustCompile(`[0-9]{1,5}`)
	refArxiv       = regexp.MustCompile(refArPrefix + `((?:[0-9]{2}(?:0[1-9]|1[0-2])\.[0-9]{4,5}|[a-z][a-z.\-]{1,24}/[0-9]{7})(?:v[1-9][0-9]{0,3})?)\b`)
	refDOI         = regexp.MustCompile(`(?i)\b10\.[0-9]{4,9}/[a-z0-9._;():/\-]+`)
	refOwnID       = regexp.MustCompile(`(?i)^(?:(?:https?://)?(?:www\.)?(?:(?:dx\.)?doi\.org/|arxiv\.org/(?:abs|pdf|html)/)|arxiv\s*[:：]|doi\s*[:：]?\s*10\.|10\.[0-9]{4,9}/)`)
	refStamp       = regexp.MustCompile(`(?i)^arxiv\s*:\s*\S+\s*\[[^\]]{1,30}\]\s*\d{1,2}\s*\pL+\s*(19|20)\d\d$`)
	refAuthorLine  = regexp.MustCompile(`(?:[∗*†‡@]|\b[A-Z]\.|\b(?:Department|University|Institute|School|College|Faculty)\b|\d[, ]\d)`)
	refFrontEnd    = regexp.MustCompile(`(?i)^(?:abstract\b|contents\b|introduction\b|keywords\b|摘要|关键词|引言|1[. ]+introduction\b)`)
	refQuotedTitle = regexp.MustCompile(`["“《「]([^"”》」]{4,500})["”》」]`)
	refAuthorDate  = regexp.MustCompile(`(?:\(|（)(?:19|20)\d\d[a-z]?[)）][.,，。\s:：]*`)
	refSplitTitle  = regexp.MustCompile(`[。．]|[.?!](?:\s+|$)|\[[JCMDRN][^\]]{0,8}\]`)
	refBreak       = regexp.MustCompile(`[-\x{00ad}]\s*\n\s*`)
	refArBreak     = regexp.MustCompile(`([0-9]{2,4}\.[0-9]{0,3})\s*\n\s*([0-9]{1,5})`)
	refArDot       = regexp.MustCompile(`(` + refArPrefix + `[0-9]{4})[ \t]*\r?\n[ \t]*(\.[0-9]{4,5}(?:[vV][1-9][0-9]{0,3})?)\b`)
	refArVersion   = regexp.MustCompile(`(` + refArPrefix + `[0-9]{4}\.[0-9]{4,5})[ \t]*\r?\n[ \t]*([0-9]?[vV][1-9][0-9]{0,3})\b`)
	refDOIBreak    = regexp.MustCompile(`(?i)(10\.[0-9]{4,9}/[a-z0-9._;():/\-]*[-_./])\s*\n\s*([a-z0-9])`)
	refJoin        = regexp.MustCompile(`(?i)(10\.[0-9]{4,9}|arxiv\.org|doi\.org)\s*/\s*`)
	refSuffixStart = regexp.MustCompile(`(?i)(?:10\.[0-9]{4,9}\s*/(?:[a-z0-9._;():/-]*[-_./])?|arxiv\s*[:：]\s*[0-9]{4}\.[0-9]{0,3})$`)
	refSymbols     = strings.NewReplacer("ﬁ", "fi", "ﬂ", "fl", "ﬀ", "ff", "ﬃ", "ffi", "ﬄ", "ffl", "‐", "-", "‑", "-", "／", "/", "：", ":", "．", ".", "\u200b", "", "\u00ad", "")
)

func refShort(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

func refNormalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(refSymbols.Replace(s)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || unicode.IsSymbol(r) || r == '#' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func refUseful(s string) bool {
	letters, han := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
		}
		if unicode.In(r, unicode.Han) {
			han++
		}
	}
	return (letters >= 8 || han >= 4) && letters <= 500 && !strings.Contains(s, "…") && s != "未命名论文"
}

func refStripHeading(s string) string {
	s = strings.TrimLeft(s, "#* \t")
	if strings.HasPrefix(s, "\\begin{") || strings.HasPrefix(s, "\\end{") {
		return s
	}
	s = localHeadingPrefix.ReplaceAllString(s, "")
	return strings.Trim(strings.TrimSpace(s), "}* ")
}

func refIDList(raw string) (doi, arxiv string, conflict bool) {
	s := refSymbols.Replace(raw)
	s = refJoin.ReplaceAllString(s, "${1}/")
	// Keep the raw excerpt and correction key intact. A break before the
	// final digit or version must not turn an explicit version into a
	// different four-digit record or an unspecified version.
	s = refArDot.ReplaceAllString(s, "${1}${2}")
	s = refArBreak.ReplaceAllString(s, "${1}${2}")
	s = refArVersion.ReplaceAllString(s, "${1}${2}")
	s = refDOIBreak.ReplaceAllString(s, "${1}${2}")
	for _, m := range refArxiv.FindAllStringSubmatch(s, -1) {
		v := strings.ToLower(m[1])
		if arxiv != "" && arxiv != v {
			conflict = true
		}
		arxiv = v
	}
	for _, v := range refDOI.FindAllString(s, -1) {
		v = strings.ToLower(strings.TrimRight(v, ".;:"))
		for strings.HasSuffix(v, ")") && strings.Count(v, ")") > strings.Count(v, "(") {
			v = strings.TrimRight(strings.TrimSuffix(v, ")"), ".;:")
		}
		if strings.HasSuffix(v, "/") || len(v) > 256 || strings.HasPrefix(v, "10.48550/arxiv.") {
			continue
		}
		if doi != "" && doi != v {
			conflict = true
		}
		doi = v
	}
	return
}

// Restrict self-identifiers to explicit front-matter lines, except for the
// rotated dated arXiv stamp that PDF.js may place at the end of page one.
func refFront(p Paper) ReferenceSet {
	idx := ReferenceSet{Entries: []ReferenceEntry{}}
	if len(p.Pages) == 0 {
		return idx
	}
	first := p.Pages[0]
	header := true
	structured := false
	lines := []string{}
	ids := []string{}
	rest := first
	offset := 0
	for rest != "" {
		line, tail, _ := strings.Cut(rest, "\n")
		rest = tail
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		offset += len(line)
		if len(line) > 4096 {
			header = false
			continue
		}
		if refHeader.MatchString(refStripHeading(line)) {
			break
		}
		if header && refFrontEnd.MatchString(line) {
			structured = true
			header = false
		}
		if offset > 2200 {
			header = false
		}
		if !header && !refStamp.MatchString(line) {
			continue
		}
		if refOwnID.MatchString(line) {
			if len(ids) < 6 {
				if rest != "" {
					next, tail, _ := strings.Cut(rest, "\n")
					if t := strings.TrimSpace(next); t != "" && len(next) < 512 {
						full := line + "\n" + t
						if refSuffixStart.MatchString(line) || refArDot.MatchString(full) || refArVersion.MatchString(full) {
							if d, a, _ := refIDList(full); d != "" || a != "" {
								line = full
								rest = tail
								offset += len(next)
							}
						}
					}
				}
				ids = append(ids, line)
			}
			continue
		}
		if len(lines) < 5 {
			lines = append(lines, line)
		}
	}
	d, a, bad := refIDList(strings.Join(ids, "\n"))
	if !bad {
		idx.DOI = d
		idx.ArXiv = a
	}
	title := strings.TrimSpace(p.Data.Title)
	name := strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
	if refUseful(title) && (p.Mode == "" || p.Mode == "local" || p.Mode == "sample") && !strings.EqualFold(title, name) {
		idx.Title = title
	} else if len(lines) > 0 {
		// Use consecutive title lines only when a plausible authorship or section
		// boundary follows. Do not take a file name as bibliographical evidence.
		block := strings.TrimLeft(lines[0], "# ")
		structured = structured || d != "" || a != "" || strings.HasPrefix(lines[0], "#") || (len(lines) > 1 && refAuthorLine.MatchString(lines[1]))
		for i := 1; i < len(lines) && i < 3; i++ {
			next := lines[i]
			if refAuthorLine.MatchString(next) || len(block) < 30 || strings.HasSuffix(block, ".") {
				break
			}
			if (len(lines) > i+1 && refAuthorLine.MatchString(lines[i+1])) || unicode.IsLower([]rune(next)[0]) {
				block += "\n" + next
			} else {
				break
			}
		}
		block = strings.TrimSpace(strings.Join(strings.Fields(refBreak.ReplaceAllString(block, "")), " "))
		if structured && refUseful(block) && len(block) <= 1000 && !strings.ContainsAny(block, "@\\") {
			idx.Title = block
		}
	}
	return idx
}

func refCleanTitle(t string) string {
	t = strings.Trim(t, " .,;:，。；：《》“”\"\t")
	if len(t) == 0 || len(t) > 1800 || refOwnID.MatchString(t) || refPageNum.MatchString(t) || strings.HasPrefix(strings.ToLower(t), "arxiv preprint") {
		return ""
	}
	if utf8.RuneCountInString(t) < 3 {
		return ""
	}
	return t
}

func refExtractTitle(body string) string {
	t := refSymbols.Replace(refBreak.ReplaceAllString(body, ""))
	t = strings.Join(strings.Fields(t), " ")
	if m := refQuotedTitle.FindStringSubmatchIndex(t); len(m) > 0 {
		// An embedded quotation or the first part of a longer title is
		// insufficient. Identifiers, if present, are resolved separately.
		before, title, after := strings.TrimSpace(t[:m[0]]), t[m[2]:m[3]], strings.TrimSpace(t[m[1]:])
		left, _ := utf8.DecodeLastRuneInString(before)
		right, _ := utf8.DecodeRuneInString(after)
		last, _ := utf8.DecodeLastRuneInString(title)
		if (before == "" || strings.ContainsRune(".,。，)）", left)) &&
			(after == "" || strings.ContainsRune(".,;。，；[【", right) || strings.ContainsRune(".,。，", last)) {
			return refCleanTitle(title)
		}
		return ""
	}
	hasYear := false
	if pos := refAuthorDate.FindStringIndex(t); pos != nil && pos[0] < 180 && refUseful(t[pos[1]:]) {
		t = t[pos[1]:]
		hasYear = true
	}
	if i := refArxiv.FindStringIndex(t); i != nil {
		t = t[:i[0]]
	}
	if i := refDOI.FindStringIndex(t); i != nil {
		t = t[:i[0]]
	}
	t = strings.TrimSpace(t)
	sentences := []string{}
	start := 0
	for _, m := range refSplitTitle.FindAllStringIndex(t, -1) {
		x := strings.TrimSpace(t[start:m[0]])
		// An author's initial and abbreviations do not end the author list.
		words := strings.Fields(x)
		if len(words) > 0 && strings.HasPrefix(t[m[0]:], ".") && utf8.RuneCountInString(words[len(words)-1]) == 1 && len(sentences) == 0 && !hasYear {
			continue
		}
		if x != "" {
			sentences = append(sentences, x)
		}
		start = m[1]
	}
	if rest := strings.TrimSpace(t[start:]); rest != "" {
		sentences = append(sentences, rest)
	}
	if len(sentences) == 0 {
		return ""
	}
	if !hasYear && len(sentences) > 1 {
		first := sentences[0]
		second := sentences[1]
		words := strings.Fields(first)
		// An unquoted entry without an author may begin directly with the title.
		// Avoid taking a following standalone year, DOI or preprint marker as one.
		if len(words) <= 24 && refCleanTitle(second) != "" && !refYearEnd.MatchString(second) &&
			!strings.HasPrefix(strings.ToLower(second), "doi") &&
			!strings.HasPrefix(strings.ToLower(second), "http") {
			return refCleanTitle(second)
		}
	}
	return refCleanTitle(sentences[0])
}

// Limit retained snippets to the actual source page without adding an ellipsis.
func refCollectMentions(pages []string, count int) map[string][]ReferenceMention {
	out := map[string][]ReferenceMention{}
	total := 0
	for i := 0; i < count && total < 1500; i++ {
		rest := pages[i]
		for rest != "" && total < 1500 {
			s, tail, _ := strings.Cut(rest, "\n")
			rest = tail
			s = strings.TrimSpace(s)
			if i+1 == count && len(s) < 250 && refHeader.MatchString(refStripHeading(s)) {
				break
			}
			if !strings.ContainsAny(s, "[［【") {
				continue
			}
			for _, loc := range refMentions.FindAllStringIndex(s, 64) {
				q := s
				if len(q) > 240 {
					a := max(0, loc[0]-88)
					for a > 0 && !utf8.RuneStart(s[a]) {
						a--
					}
					q = refShort(s[a:], 200)
					if len(q) < loc[1]-a {
						continue
					}
				}
				for _, n := range refDigits.FindAllString(s[loc[0]:loc[1]], -1) {
					if len(out[n]) >= maxReferenceMentions {
						continue
					}
					out[n] = append(out[n], ReferenceMention{Page: i + 1, Quote: strings.Clone(q)})
					total++
				}
			}
		}
	}
	return out
}

func ReferenceIndex(p Paper) ReferenceSet {
	idx := refFront(p)
	var cur ReferenceEntry
	var parts []string
	var mentions map[string][]ReferenceMention
	used, size := 0, 0
	active, numbered, blank, skip := false, false, false, false
	flush := func() {
		if !skip && len(parts) > 0 {
			cur.Raw = strings.Clone(strings.Join(parts, "\n"))
			q := refShort(cur.Raw, 200)
			if cur.Page == cur.EndPage && strings.Contains(p.Pages[cur.Page-1], q) {
				cur.Quote = q
			}
			cur.Key = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d/%d/%d/%s", cur.Page, cur.EndPage, len(idx.Entries), cur.Raw))))[:24]
			body := strings.TrimSpace(strings.TrimPrefix(cur.Raw, cur.Label))
			cur.Title = refExtractTitle(body)
			cur.DOI, cur.ArXiv, cur.Conflict = refIDList(body)
			if cur.Label != "" && !strings.HasPrefix(cur.Label, "\\bibitem") {
				cur.Mentions = mentions[refDigits.FindString(cur.Label)]
				sort.SliceStable(cur.Mentions, func(i, j int) bool {
					return refProposition.MatchString(cur.Mentions[i].Quote) && !refProposition.MatchString(cur.Mentions[j].Quote)
				})
			}
			idx.Entries = append(idx.Entries, cur)
		}
		cur = ReferenceEntry{}
		parts = nil
		size = 0
		skip = false
	}
	for i, s := range p.Pages {
		for s != "" {
			line, rest, _ := strings.Cut(s, "\n")
			s = rest
			line = strings.TrimSpace(line)
			if line == "" {
				blank = true
				continue
			}
			if len(line) < 250 {
				h := refStripHeading(line)
				if refHeader.MatchString(h) {
					if mentions == nil {
						mentions = refCollectMentions(p.Pages, i+1)
					}
					if !active {
						numbered = false
					}
					active = true
					blank = false
					continue
				}
				if active && refTail.MatchString(h) {
					flush()
					active = false
					continue
				}
			}
			if !active || refPageNum.MatchString(line) {
				continue
			}
			label := strings.TrimSpace(refLabel.FindString(line))
			if label != "" || (!numbered && len(parts) > 0 && (blank || refAuthorYear.MatchString(line) || refYearEnd.MatchString(parts[len(parts)-1]))) {
				flush()
			}
			if len(idx.Entries) >= maxReferences || used+len(line) > maxBibliographyBytes {
				idx.Truncated = true
				return idx
			}
			blank = false
			used += len(line) + 1
			if label != "" {
				numbered = true
			}
			if skip {
				continue
			}
			if size+len(line)+1 > maxReferenceBytes {
				idx.Truncated = true
				skip = true
				continue
			}
			if len(parts) == 0 {
				cur.Page = i + 1
				cur.Label = strings.Clone(label)
				cur.Quote = strings.Clone(refShort(line, 200))
			}
			cur.EndPage = i + 1
			parts = append(parts, line)
			size += len(line) + 1
		}
	}
	flush()
	return idx
}

func refArBase(s string) string {
	if i := strings.LastIndexByte(s, 'v'); i > 0 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
		return s[:i]
	}
	return s
}

func ResolveReferences(index map[string]ReferenceSet) map[string][]ReferenceMatch {
	type catalogue map[string][]string
	titles, dois, arxivs := catalogue{}, catalogue{}, catalogue{}
	for id, set := range index {
		if refUseful(set.Title) {
			key := refNormalize(set.Title)
			titles[key] = append(titles[key], id)
		}
		if set.DOI != "" {
			k := strings.ToLower(set.DOI)
			dois[k] = append(dois[k], id)
		}
		if set.ArXiv != "" {
			k := refArBase(strings.ToLower(set.ArXiv))
			arxivs[k] = append(arxivs[k], id)
		}
	}
	result := map[string][]ReferenceMatch{}
	for source, set := range index {
		rows := make([]ReferenceMatch, 0, len(set.Entries))
		for _, e := range set.Entries {
			row := ReferenceMatch{ReferenceEntry: e, Status: "unmatched", Basis: "none", Reason: "库内未找到可靠标识或完整题名一致的文献", Candidates: []string{}}
			unique := func(ids []string) []string {
				filtered := []string{}
				for _, id := range ids {
					if id != source {
						filtered = append(filtered, id)
					}
				}
				return filtered
			}
			title := unique(titles[refNormalize(e.Title)])
			doi := unique(dois[strings.ToLower(e.DOI)])
			ar := unique(arxivs[refArBase(strings.ToLower(e.ArXiv))])
			if refArBase(e.ArXiv) != e.ArXiv {
				exact := []string{}
				for _, id := range ar {
					if strings.EqualFold(e.ArXiv, index[id].ArXiv) {
						exact = append(exact, id)
					}
				}
				if len(exact) > 0 {
					ar = exact
				}
			}
			candidates := map[string]bool{}
			for _, list := range [][]string{doi, ar, title} {
				for _, id := range list {
					candidates[id] = true
				}
			}
			for id := range candidates {
				row.Candidates = append(row.Candidates, id)
			}
			sort.Strings(row.Candidates)
			preferred := doi
			basis := "doi"
			if len(preferred) == 0 {
				preferred = ar
				basis = "arxiv"
			}
			if len(preferred) == 0 {
				preferred = title
				basis = "title"
			}
			eligible := []string{}
			for _, id := range preferred {
				target := index[id]
				if len(title) > 0 && !containsRefID(title, id) {
					continue
				}
				if len(ar) > 0 && !containsRefID(ar, id) {
					continue
				}
				if e.DOI != "" && target.DOI != "" && !strings.EqualFold(e.DOI, target.DOI) {
					continue
				}
				if e.ArXiv != "" && target.ArXiv != "" && !strings.EqualFold(refArBase(e.ArXiv), refArBase(target.ArXiv)) {
					continue
				}
				eligible = append(eligible, id)
			}
			switch {
			case e.Conflict || len(eligible) == 0 && len(candidates) > 0:
				row.Status = "ambiguous"
				row.Basis = "conflict"
				row.Reason = "文献中的标识或题名互相冲突，请核对原文"
				// A title cannot distinguish files sharing an identifier, nor
			// choose among same-title records missing the cited identifier.
			case len(eligible) > 1 || (len(preferred) > 1 && (len(ar) == 0 || len(doi) == 0)):
				row.Status = "ambiguous"
				row.Basis = basis
				row.Reason = "库内存在多个可能目标，未自动选定"
			case len(eligible) == 1:
				id := eligible[0]
				row.Status = "matched"
				row.Basis = basis
				row.TargetID = id
				switch basis {
				case "doi":
					row.Reason = "参考文献的 DOI 与库内记录一致"
				case "arxiv":
					row.Reason = "参考文献的 arXiv 主编号与库内记录一致"
				case "title":
					row.Reason = "提取的完整题名与库内题名一致，请核对作者与版本"
				}
				if a := index[id].ArXiv; e.ArXiv != "" && a != "" {
					switch {
					case e.ArXiv == refArBase(e.ArXiv):
						row.Version = "unspecified"
					case strings.EqualFold(e.ArXiv, a):
						row.Version = "exact"
					default:
						row.Version = "different"
						row.Reason += "，仅定位到同一作品，版本待核对"
					}
				}
			case !refUseful(e.Title) && e.DOI == "" && e.ArXiv == "":
				row.Reason = "未提取到可辨认的标识或完整题名"
			}
			rows = append(rows, row)
		}
		result[source] = rows
	}
	return result
}
func containsRefID(list []string, id string) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}
