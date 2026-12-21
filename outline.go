package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The offline map is an index of verbatim, page-local passages. Keyword
// matching can suggest an interesting passage but cannot establish an author's
// intentions, prove anything, or assert a link to a different paper.
type localBranch struct {
	id, label, cue, gap string
	headings, phrases   []string
}

var localSections = []localBranch{
	{"origin", "问题与背景摘录", "研究问题", "问题的来源与已有工作的不足",
		[]string{"introduction", "background", "problem statement", "problem formulation", "introduction and motivation", "引言", "问题背景", "研究背景", "问题的提出", "问题描述", "绪论", "研究问题", "前言"},
		[]string{"open problem", "the problem of", "we investigate", "we consider", "we study", "a key challenge", "main difficulty", "the aim of", "our goal", "the goal of", "we address", "it remains unclear", "研究的问题", "本文考察", "本文研究", "最直接的问题", "本文考虑", "本文旨在", "本文的目标", "研究目的", "主要困难", "问题在于", "尚未解决", "存在的问题"}},
	{"idea", "思路与动机摘录", "思路线索", "作者选用这一方法的原因与启发来源",
		[]string{"motivation", "intuition", "key ideas", "main ideas", "proof strategy", "overview of the proof", "idea of the proof", "proof sketch", "研究动机", "基本思想", "核心思路", "思路来源", "证明思路", "主要思想", "方法动机"},
		[]string{"motivated by", "inspired by", "insight is", "idea is", "idea behind", "key idea", "the intuition", "key observation", "building on", "draw on", "our motivation", "main ingredient", "基本思想", "研究思路", "主要思路", "受到启发", "启发", "借鉴", "思路是", "出发点", "关键想法", "动机", "基本想法", "核心思想", "关键观察", "直观上", "关键在于", "直接估计", "若直接", "要利用", "直观地", "如果直接", "若仅用"}},
	{"method", "定义与方法摘录", "方法线索", "主要定义、假设和方法步骤",
		[]string{"methods", "method", "methodology", "our approach", "the proposed method", "method and analysis", "numerical method", "preliminaries", "the algorithm", "研究方法", "方法", "算法", "符号与定义", "预备知识", "主要方法", "方法介绍"},
		[]string{"we propose", "we introduce", "we define", "we construct", "we develop", "we use ", "we employ", "our approach", "our method", "the proposed algorithm", "our algorithm", "本文提出", "引入", "我们定义", "定义为", "我们采用", "本文采用", "构造", "算法步骤", "所提方法", "具体做法", "我们使用", "本文使用", "展开内积", "可先对", "再展开", "归一化为", "逐一换成"}},
	{"proof", "定理与证明摘录", "证明线索", "定理的完整条件、用到的引理及证明细节", nil,
		[]string{"we prove that", "to prove the", "we first prove", "it suffices to show", "by applying", "proof of the", "下面证明", "需要证明", "只需证明", "欲证", "利用引理", "即可证得", "证明如下"}},
	{"result", "结论与结果摘录", "主要结果", "最终结论与适用范围",
		[]string{"conclusions and future work", "conclusion and outlook", "conclusions and outlook", "concluding remarks", "summary and discussion", "main results", "results and discussion", "our contributions", "conclusion", "conclusions", "results", "discussion", "主要结果", "主要结论", "主要贡献", "结论与展望", "总结与展望", "结论", "结语", "总结", "实验结果"},
		[]string{"we show that", "we establish", "we obtain", "our main result", "we conclude", "we demonstrate", "our results", "results show", "we have shown", "we have proved", "our contribution", "we prove that", "in conclusion", "本文证明", "我们证明", "我们得到", "结果表明", "结果显示", "本文的贡献", "本文得到", "证明了", "本文给出", "综上所述", "研究表明"}},
	{"future", "展望与问题摘录", "后续问题", "作者是否提出后续方向或尚待解决的问题",
		[]string{"future work", "future research", "open questions", "open problems", "outlook", "conclusions and future work", "conclusion and outlook", "conclusions and outlook", "limitations and future work", "未来工作", "研究展望", "进一步研究", "开放问题", "结论与展望", "总结与展望", "展望"},
		[]string{"future work", "future research", "future studies", "remains open", "open question", "interesting to", "remains to be", "further investigation", "further research", "left for future", "open problem", "we conjecture", "future direction", "未来工作", "未来的工作", "今后", "有待", "值得进一步", "进一步研究", "尚待", "开放问题", "未来研究", "我们猜想", "将来研究", "后续工作", "未来可以", "未来的研究", "仍是一个问题", "延伸问题", "继续研究的问题", "尚未估计"}},
	{"related", "相关文献摘录", "文献线索", "本文与其他论文的关系及引用依据",
		[]string{"related work", "related works", "previous work", "literature review", "相关工作", "相关研究", "文献综述", "已有工作", "相关文献", "前人工作", "已有研究"},
		[]string{"et al.", "previous work", "previous studies", "prior work", "related work", "in contrast to", "compared to", "compared with", "as shown in [", "following [", "generalizes", "extends the", "extended by", "\\cite", "文献[", "文献 [", "已有研究", "与文献", "相比", "等人", "在此基础上", "推广了", "改进了"}},
}

var (
	localHeadingPrefix = regexp.MustCompile(`(?i)^(?:(?:section\s+|§)?(?:[0-9]+(?:\.[0-9]+)*[.、)]?\s*|[ivx]+\b[.、)]?\s*|[一二三四五六七八九十]+[.、)]\s*)|第[一二三四五六七八九十0-9]+[章节]\s*|\\(?:sub)*section\*?\{)`)
	localThm           = regexp.MustCompile(`(?i)^(?:(?:theorem|proposition|lemma|corollary|claim)\b|thm\.|定理|引理|命题|推论|断言)(?:\s*(?:[A-Z]\.)?\d+(?:\.\d+)*|\s+[A-Z]\b|[一二三四五六七八九十]+)?`)
	localProof         = regexp.MustCompile(`(?i)^(?:proof(?: of (?:the )?(?:theorem|proposition|lemma|corollary|claim)(?: [0-9A-Z.]+)?)?\b|证明|证[.。:：]|定理\s*\d+(?:\.\d+)*\s*的证明)`)
	localMethod        = regexp.MustCompile(`(?i)^(?:definition\b|algorithm\b|assumption\b|定义|算法|假设)(?:\s*[0-9]+(?:\.\d+)*)?`)
	localEnvironment   = regexp.MustCompile(`(?i)^\\begin\{(theorem|thm|lemma|corollary|proposition|proof|definition|algorithm|assumption)\*?\}`)
	localKeyword       = regexp.MustCompile(`(?i)^(?:key[ -]?words|关键词|关键字)\s*[.:：—–-]*\s*`)
	localDivider       = regexp.MustCompile(`[,，;；·、|•]`)
)

func localClip(s string, n int) string {
	s = strings.TrimSpace(s)
	i := 0
	for pos := range s {
		i++
		if i == n {
			_, width := utf8.DecodeRuneInString(s[pos:])
			if pos+width < len(s) {
				return strings.TrimSpace(s[:pos]) + "…"
			}
			break
		}
	}
	return s
}

func localHead(s string, names []string) string {
	for _, word := range names {
		if !strings.HasPrefix(s, word) {
			continue
		}
		rest := s[len(word):]
		if rest == "" {
			return word
		}
		next, _ := utf8.DecodeRuneInString(rest)
		// Avoid treating ordinary words (e.g. "results from ...") as titles
		// except when PDF extraction puts the first sentence on the same line.
		if strings.ContainsRune("{}、:：.。—–-\n\r", next) || unicode.IsSpace(next) {
			return word
		}
	}
	return ""
}

type localPassage struct {
	page, pos, end int
	kind, locator  string
	scores         [7]int
}

// Split at likely starts of lines and sentences while retaining offsets into
// the unmodified page. Individual symbols and numbered equations are common
// in extracted PDFs, so never infer a theorem from a standalone number.
func localVisit(s string, emit func(int, int)) {
	start := -1
	for i, r := range s {
		if start < 0 && !unicode.IsSpace(r) {
			start = i
		}
		if start < 0 {
			continue
		}
		switch r {
		case '\n', '\r', '。', '！', '？', '!', '?':
		case '.':
			if i+1 >= len(s) || (s[i+1] != ' ' && s[i+1] != '\t') {
				continue
			}
		default:
			continue
		}
		emit(start, i+utf8.RuneLen(r))
		start = -1
	}
	if start >= 0 {
		emit(start, len(s))
	}
}

func localTopics(s string, ref *bool, pass *localPassage) {
	clean := strings.TrimLeft(s, "# \t*")
	clean = strings.TrimSpace(localHeadingPrefix.ReplaceAllString(clean, ""))
	h := strings.ToLower(clean)
	if localHead(h, []string{"references", "bibliography", "参考文献", "引用文献", "\\begin{thebibliography}", "\\bibliography"}) != "" {
		*ref = true
		pass.kind = "ref"
		pass.locator = "参考文献"
		pass.scores[6] = 6
		return
	}
	if *ref && localHead(h, []string{"appendix", "supplement", "supplementary material", "附录"}) != "" {
		*ref = false
	}
	if *ref {
		return
	}
	if localHead(h, []string{"abstract", "摘要", "摘 要", "\\begin{abstract}"}) != "" {
		pass.kind = "abs"
		pass.locator = "摘要"
		pass.scores[0] = 4
	}
	// In Chinese a word such as “定理” at the beginning of a sentence
	// (“定理中的 ...”) need not introduce a theorem.
	heading := func(m string) bool {
		if m == "" {
			return false
		}
		if m == clean {
			return true
		}
		r, _ := utf8.DecodeRuneInString(clean[len(m):])
		return unicode.IsSpace(r) || strings.ContainsRune(".。:：、(（[]{}*，,·-", r) || strings.HasPrefix(clean, "证明第")
	}
	if m := localEnvironment.FindStringSubmatch(clean); len(m) > 0 {
		switch strings.ToLower(m[1]) {
		case "proof":
			pass.kind = "proof"
			pass.scores[3] = 10
		case "definition", "algorithm", "assumption":
			pass.kind = "def"
			pass.scores[2] = 10
		default:
			pass.kind = "thm"
			pass.scores[3] = 10
		}
		pass.locator = m[1]
	} else if m := localProof.FindString(clean); heading(m) {
		pass.kind = "proof"
		pass.scores[3] = 10
		pass.locator = strings.TrimSpace(m)
	} else if m := localThm.FindString(clean); heading(m) {
		pass.kind = "thm"
		pass.scores[3] = 10
		pass.locator = strings.TrimSpace(m)
	} else if m := localMethod.FindString(clean); heading(m) {
		pass.kind = "def"
		pass.scores[2] = 10
		pass.locator = strings.TrimSpace(m)
	}
	if pass.kind == "thm" && (strings.HasPrefix(h, "theorem") || strings.HasPrefix(h, "定理") || strings.HasPrefix(h, "corollary") || strings.HasPrefix(h, "推论") || pass.locator == "theorem" || pass.locator == "thm" || pass.locator == "corollary") {
		// A theorem is an explicit result, even when a short note has no
		// conclusion section. Prefer any actual conclusion over this fallback.
		pass.scores[4] = 4
	}
	for i, section := range localSections {
		if word := localHead(h, section.headings); word != "" {
			pass.scores[i] = 9
			if pass.kind == "" {
				pass.kind = "heading"
				pass.locator = word
			}
		}
		for _, phrase := range section.phrases {
			if strings.Contains(h, phrase) {
				if pass.scores[i] < 8 {
					pass.scores[i] = 7
				}
				break
			}
		}
	}
}

func localExtractTags(title string, pages []string) []string {
	tags := []string{}
	add := func(s string) {
		s = strings.Trim(s, " .$。\n\t-:：{}")
		if len(tags) >= 6 || utf8.RuneCountInString(s) < 2 || utf8.RuneCountInString(s) > 28 {
			return
		}
		for _, old := range tags {
			if strings.EqualFold(old, s) {
				return
			}
		}
		tags = append(tags, s)
	}
	corpus := title
	for _, page := range pages[:min(len(pages), 2)] {
		sample := localClip(page, 7000)
		corpus += " " + sample
		for _, line := range strings.Split(sample, "\n") {
			if prefix := localKeyword.FindString(strings.TrimLeft(line, "# *\t")); prefix != "" {
				terms := strings.TrimLeft(line, "# *\t")[len(prefix):]
				for _, tag := range localDivider.Split(terms, 8) {
					add(tag)
				}
			}
		}
	}
	lower := strings.ToLower(corpus)
	for _, name := range []string{"Barron", "Sobolev", "Hilbert", "Fourier", "ReLU", "TNN", "PINN", "Monte Carlo", "Hölder", "Wasserstein", "optimal transport", "neural network", "tensor product", "approximation theory", "张量神经网络", "张量积", "逼近论", "最优传输", "蒙特卡洛", "维数灾难", "神经网络", "有限元", "椭圆方程", "偏微分方程", "稀疏网格", "随机特征", "泛化误差", "变差空间", "分离秩", "秩复杂度", "希尔伯特空间", "随机采样", "误差估计"} {
		if strings.Contains(lower, strings.ToLower(name)) {
			add(name)
		}
	}
	return tags
}

func outline(title, authors string, pages []string) Analysis {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "未命名论文"
	}
	a := Analysis{Title: title, Authors: authors, ShortTitle: localClip(title, 14), Tags: localExtractTags(title, pages), Links: []Link{}}
	var matches [7][]localPassage
	pages = append([]string(nil), pages...)
	ref := false
	abstract, lead := "", ""
	for pi, s := range pages {
		// Match the JSON importer's restrictions on accidental control
		// characters without normalizing mathematical notation.
		if strings.ContainsAny(s, "\x00\b\f") {

			s = strings.NewReplacer("\x00", " ", "\b", " ", "\f", "\n").Replace(s)
			pages[pi] = s
		}
		if strings.TrimSpace(s) == "" {
			continue
		}
		if lead == "" {
			lead = localClip(s, 220)
		}
		// A heading's excerpt ends before the next heading. A sentence
		// match ends at the next match. Hold only one of each while scanning.
		var heading, sentence localPassage
		save := func(p localPassage, end int) {
			if p.page == 0 {
				return
			}
			p.end = end
			if p.kind == "abs" && abstract == "" {
				abstract = localClip(s[p.pos:p.end], 240)
			}
			for i, score := range p.scores {
				if score == 0 {
					continue
				}
				list := matches[i]
				if len(list) < 48 {
					matches[i] = append(list, p)
					continue
				}
				// Retain the earliest high-priority matches on long papers.
				low := len(list) - 1
				for k := low - 1; k >= 0; k-- {
					if list[k].scores[i] < list[low].scores[i] {
						low = k
					}
				}
				if score > list[low].scores[i] {
					list[low] = p
				}
			}
		}
		localVisit(s, func(pos, end int) {
			part := strings.TrimSpace(s[pos:end])
			if len(part) < 4 {
				return
			}
			p := localPassage{page: pi + 1, pos: pos}
			// A very long line (TeX, tables, missing punctuation) is not a
			// reliable passage. Match only near its start.
			localTopics(localClip(part, 720), &ref, &p)
			if p.scores == [7]int{} {
				return
			}
			save(sentence, p.pos)
			sentence = localPassage{}
			if p.kind != "" {
				save(heading, p.pos)
				heading = p
			} else {
				sentence = p
			}
		})
		save(sentence, len(s))
		save(heading, len(s))
	}
	switch {
	case abstract != "":
		a.Summary = "自动摘录 · " + abstract
	case lead != "":
		a.Summary = "自动摘录 · 开篇片段\n" + lead
	default:
		a.Summary = "自动摘录未找到可读文字。请核对原始页面，可用带文字层的文件重新导入或附原文精读。"
	}
	for i, section := range localSections {
		list := matches[i]
		sort.SliceStable(list, func(j, k int) bool {
			if list[j].scores[i] != list[k].scores[i] {
				return list[j].scores[i] > list[k].scores[i]
			}
			if list[j].page != list[k].page {
				return list[j].page < list[k].page
			}
			return list[j].pos < list[k].pos
		})
		b := Branch{ID: section.id, Label: section.label}
		used := []localPassage{}
		capItems := 3
		if i == 3 {
			capItems = 10
		}
		for _, p := range list {
			if len(b.Items) >= capItems {
				break
			}
			if len(used) > 0 && p.scores[i] <= 4 {
				continue
			}
			duplicate := false
			for _, q := range used {
				if p.page == q.page && p.pos < q.end && p.end > q.pos {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			limit := 480
			if i == 3 {
				limit = 1400
			}
			text := localClip(pages[p.page-1][p.pos:p.end], limit)
			if text == "" {
				continue
			}
			q := p
			q.end = min(q.end, q.pos+len(text))
			used = append(used, q)
			name := p.locator
			// Use each proof's opening words to distinguish multiple proofs,
			// without assigning it to an unverified theorem.
			if p.kind == "proof" && strings.HasPrefix(text, name) && (strings.EqualFold(name, "proof") || name == "证明") {
				words := strings.TrimLeft(strings.TrimPrefix(text, name), ". 。:：\n\t　")
				if words != "" {
					name += " · " + strings.Join(strings.Fields(words), " ")
				}
			}
			if name == "" || p.kind == "heading" {
				name = localClip(strings.Join(strings.Fields(text), " "), 20)
			}
			if name == "" {
				name = section.cue
			}
			src := "自动摘录"
			if p.locator != "" {
				src += " · " + p.locator
			}
			quote := strings.TrimSpace(pages[p.page-1][p.pos:p.end])
			if runes := []rune(localClip(quote, 145)); len(runes) > 140 {
				quote = string(runes[:140])
			}
			b.Items = append(b.Items, Item{Quote: quote, Title: localClip(name, 20), Body: text, Source: src, Page: p.page, Basis: "原文"})
		}
		if len(b.Items) == 0 {
			b.Label = "待核对"
			note := "自动摘录未定位到对应段落。请查看原文，核对" + section.gap + "。"
			if lead == "" {
				note = "没有识别到正文文字。请在原始文件中核对" + section.gap + "。"
			}
			b.Items = []Item{{Title: "待核对 · " + section.cue, Body: note, Source: "自动摘录", Basis: "待核对"}}
		}
		a.Branches = append(a.Branches, b)
	}
	return a
}
