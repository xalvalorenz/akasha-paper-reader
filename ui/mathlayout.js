// Read-only interpretation of positioned PDF.js text. The source text remains
// authoritative. These are candidates, never OCR or proof verification.
(() => {
  "use strict";
  const names = Object.create(null);
  for (const pair of [
    [
      "αβγδεζηθικλμνξοπρστυφχψω",
      "alpha beta gamma delta varepsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho sigma tau upsilon varphi chi psi omega",
    ],
    ["ΓΔΘΛΞΠΣΥΦΨΩ", "Gamma Delta Theta Lambda Xi Pi Sigma Upsilon Phi Psi Omega"],
    ["ϵǫϑϕϖςϱ∂∇ℓ∞", "epsilon epsilon vartheta phi varpi varsigma varrho partial nabla ell infty"],
    [
      "∑∏∐∫∬∭∮⋃⋂∪∩∈∉∋∃∀∅⊂⊃⊆⊇⊊⊋",
      "sum prod coprod int iint iiint oint bigcup bigcap cup cap in notin ni exists forall emptyset subset supset subseteq supseteq subsetneq supsetneq",
    ],
    [
      "≤≥≠≡≈∼≃≔≪≫±∓×÷·∘◦∗⋆⊗⊕⊥∥∧∨¬",
      "le ge ne equiv approx sim simeq coloneqq ll gg pm mp times div cdot circ circ ast star otimes oplus perp parallel wedge vee neg",
    ],
    ["≲≳≅∝⋅⊙ℏ℘ℜℑℵ", "lesssim gtrsim cong propto cdot odot hbar wp Re Im aleph"],
    [
      "←→↓↑↦⇒⇐⇔↔…⋯⋮⋱〈〉⟨⟩⌈⌉⌊⌋",
      "leftarrow rightarrow downarrow uparrow mapsto Rightarrow Leftarrow Leftrightarrow leftrightarrow ldots cdots vdots ddots langle rangle langle rangle lceil rceil lfloor rfloor",
    ],
  ]) {
    const commands = pair[1].split(" ");
    [...pair[0]].forEach((c, i) => (names[c] = "\\" + commands[i] + " "));
  }
  const simple = {
    ℬ: "\\mathcal{B}",
    ℱ: "\\mathcal{F}",
    ℒ: "\\mathcal{L}",
    ℋ: "\\mathcal{H}",
    ℰ: "\\mathcal{E}",
    ℛ: "\\mathcal{R}",
    "−": "-",
    "∣": "|",
    "‖": "\\Vert ",
    "′": "'",
    "″": "''",
    "∖": "\\setminus ",
    "{": "\\{",
    "}": "\\}",
    ο: "o",
    "•": "\\bullet ",
  };
  const ops = new Set(
    "lim sin cos tan cot sec csc ln log exp sup inf min max det dim arg gcd ker arctan arcsin arccos sinh cosh tanh hom deg Pr".split(
      " ",
    ),
  );
  const custom = new Set("supp sign sgn diag span tr rank dist cov var Re Im".split(" "));
  const combining = { "̂": "hat", "̃": "tilde", "̄": "bar", "⃗": "vec", "̇": "dot" };
  const accents = { __proto__: null, ˆ: "hat", "˜": "tilde", "¯": "bar", "˙": "dot", "¨": "ddot", "⃗": "vec" };
  const sup = "⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ⁿⁱᵀᵃᵇᶜᵈᵉᶠᵍʰʲᵏˡᵐᵒᵖʳˢᵗᵘᵛʷˣʸᶻ";
  const sub = "₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓ";
  const maths =
    /[ℬℱℒℋℰℛ̂̃̄⃗≲≳≅∝⋅⊙ℏ℘ℜℑℵα-ωΓΔΘΛΞΠΣΥΦΨΩϵǫϑϕϖϱ∂∇ℓ∞∑∏∐∫∬∭∮⋃⋂∪∩∈∉∋∃∀∅⊂⊃⊆⊇⊊⊋≤≥≠≡≈∼≃≔≪≫±∓×÷·∘◦∗⋆⊗⊕⊥∥‖∧∨¬←→↓↑↦⇒⇐⇔↔√∖ℂℕℚℝℤℙ𝔼=+<>^_−⁰¹²³⁴⁵⁶⁷⁸⁹ⁿⁱᵀ₀-₉ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓ\u{1D400}-\u{1D7FF}]/u;
  const bigOp = /[∑∏∐∫∬∭∮⋃⋂]/u;
  const clamp = (v) => Math.round(Math.max(0, Math.min(1, v)) * 100000) / 100000;
  const clean = (s) =>
    s
      .replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, "")
      .replace(/[ \t]+/g, " ")
      .replace(/ *\n */g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();

  // Preserve the source offsets of regular-font punctuation surrounding an
  // inline equation. Text and equations may share one PDF text run.
  function split(item, font, offset, index) {
    const original = item.str,
      t = item.transform || [];
    if (
      !original.trim() ||
      !Number.isFinite(t[4] + t[5] + t[0] + t[3] + item.width) ||
      Math.abs(t[1]) + Math.abs(t[2]) > 0.05 ||
      t[0] <= 0 ||
      t[3] <= 0
    )
      return [];
    const size = Math.abs(t[3]),
      x = t[4],
      y = t[5],
      width = item.width;
    const mathFont = /^(CMMI|CMSY|CMEX|MSBM|MSAM|LMMATH|LM[MBS]I|LMSY|LMEX|STIX|CambriaMath)/i.test(font);
    const groups = [];
    const re = /[a-zA-Z]{2,}|[^ℬℱℒℋℰℛ\x00-\x7fα-ωΓΔΘΛΞΠΣΥΦΨΩϵǫϑϕϖϱℓℂℕℚℝℤℙ𝔼ℏ℘ℜℑℵ\u{1D400}-\u{1D7FF}]{1}/gu;
    let start = 0;
    const joinedLabel = original.match(/\s{2}\((?:\d{1,4}\.)?\d{1,4}[a-z]?\)\s*$/i);
    function add(begin, end, text) {
      const piece = original.slice(begin, end);
      if (!piece.trim()) return;
      const a = begin + piece.length - piece.trimStart().length,
        b = end - piece.length + piece.trimEnd().length;
      const s = original.slice(a, b);
      groups.push({
        s,
        x: x + (width * a) / original.length,
        end: x + (width * b) / original.length,
        y,
        h: size,
        font,
        a: offset + a,
        b: offset + b,
        index,
        text,
        mathFont,
        extended: /^(CMEX|LMEX)/i.test(font),
      });
    }
    if (!mathFont) {
      for (const m of original.matchAll(re)) {
        const s = m[0];
        const plainVariable =
          /^[a-zA-Z]{2,3}$/.test(s) &&
          (sup.includes(original[m.index + s.length]) ||
            sub.includes(original[m.index + s.length]) ||
            original[m.index + s.length] === "^" ||
            original[m.index + s.length] === "_");
        if (
          plainVariable ||
          accents[s] ||
          sup.includes(s) ||
          sub.includes(s) ||
          ops.has(s) ||
          custom.has(s) ||
          (!/[a-zA-Z]/.test(s) && !/[。，；：！？、（）\p{L}]/u.test(s))
        )
          continue;
        add(start, m.index, false);
        add(m.index, m.index + s.length, true);
        start = m.index + s.length;
      }
    }
    if (joinedLabel && joinedLabel.index > start && maths.test(original.slice(start, joinedLabel.index))) {
      add(start, joinedLabel.index, false);
      start = joinedLabel.index;
    }
    add(start, original.length, false);
    return groups;
  }

  function symbol(c, font, unknown) {
    if (c in simple) return simple[c];
    if (c === "√") {
      unknown.add("根号范围待核对");
      return "\\surd ";
    }
    if (/^CMSY/i.test(font) && /[67]/.test(c)) {
      unknown.add("数学字体映射待核对");
      return "\\text{?}";
    }
    if (names[c]) return names[c];
    if (/[A-Z]/.test(c) && /^(CMSY|LMSY)/i.test(font)) return "\\mathcal{" + c + "}";
    if (/[A-Z]/.test(c) && /^MSBM/i.test(font)) return "\\mathbb{" + c + "}";
    if (/[a-zA-Z]/.test(c) && /^(CMMIB|CMBX|LMMIB)/i.test(font)) return "\\mathbf{" + c + "}";
    if (/[ℂℕℚℝℤℙ𝔼]/u.test(c)) return "\\mathbb{" + c.normalize("NFKC") + "}";
    const cp = c.codePointAt(0);
    if (cp >= 0x1d400 && cp <= 0x1d7ff) {
      const v = c.normalize("NFKC");
      if (v !== c) {
        const x = symbol(v, "", unknown).trim();
        const style =
          cp >= 0x1d538 && cp <= 0x1d56b
            ? "mathbb"
            : cp >= 0x1d49c && cp <= 0x1d4cf
              ? "mathcal"
              : cp <= 0x1d433
                ? "mathbf"
                : "";
        return style ? "\\" + style + "{" + x + "}" : x + " ";
      }
    }
    if (/^[a-zA-Z0-9 \-+*/.,:;!=<>()[\]|']$/.test(c)) return c;
    unknown.add("存在无法确定的字形");
    return "\\text{?}";
  }

  function run(g, unknown) {
    let out = "";
    for (const token of g.s.match(
      /[a-zA-Zα-ωΓΔΘΛΞΠΣΥΦΨΩ][̂̃̄⃗̇]|[_^]\{[A-Za-z0-9]+\}|[A-Za-z]{2,}|[⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ⁿⁱᵀᵃᵇᶜᵈᵉᶠᵍʰʲᵏˡᵐᵒᵖʳˢᵗᵘᵛʷˣʸᶻ]+|[₀-₉₊₋₌₍₎ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓ]+|[_^][A-Za-z0-9]+|./gu,
    ) || []) {
      if (token.length === 2 && combining[token[1]])
        out += "\\" + combining[token[1]] + "{" + symbol(token[0], g.font, unknown).trim() + "}";
      else if (/^[_^]\{/.test(token)) out += token;
      else if (ops.has(token) && !g.mathFont) out += "\\" + token + " ";
      else if (custom.has(token) && !g.mathFont) out += "\\operatorname{" + token + "}";
      else if (sup.includes(token[0]) || sub.includes(token[0]))
        out += (sup.includes(token[0]) ? "^" : "_") + "{" + token.normalize("NFKC").replaceAll("−", "-") + "}";
      else if (/^[_^].+/u.test(token)) out += token[0] + "{" + token.slice(1) + "}";
      else for (const c of token) out += symbol(c, g.font, unknown);
    }
    return out;
  }

  // Choose the dominant em size and baseline by voting. A separate accent
  // or an extensible integral often has the same em but a displaced origin.
  function baseline(gs) {
    const votes = new Map();
    for (const g of gs) {
      if (g.extended || accents[g.s]) continue;
      const k = Math.round(g.y * 2) + "_" + Math.round(g.h * 2);
      const old = votes.get(k) || { g, weight: 0 };
      old.weight += Math.min(4, g.s.length) * g.h ** 7;
      votes.set(k, old);
    }
    return [...votes.values()].sort((a, b) => b.weight - a.weight)[0]?.g || gs[0];
  }
  // TeX can paint the upper limit *before* a large sum/product glyph.
  // Only reorder when their bounding spans overlap and the em is smaller.
  function align(gs) {
    const result = [];
    for (const g of gs) {
      const high = result.at(-1);
      if (
        /^[∑∏∐⋃⋂]$/.test(g.s) &&
        high &&
        high.h < g.h * 0.9 &&
        high.y > g.y &&
        high.x <= g.end &&
        high.end >= g.x
      ) {
        result.pop();
        result.push(g, high);
      } else result.push(g);
    }
    return result;
  }

  // A PDF can set a roman operator inside a limit in text size, even
  // though it sits on the same *lower* baseline as the rest of the limit.
  // Use the neighbours' em only for the script vote in convert(). Never
  // move a glyph, alter its source offsets or change the original crop.
  const limit = (g) => g && !g.mathFont && /^(?:min|max|sup|inf|lim)$/.test(g.s);
  function limitRows(gs) {
    const starts = new Set(), sizes = new Map();
    for (let i = 0; i + 3 < gs.length; i++) {
      const op = gs[i], first = gs[i + 1];
      if (!limit(op)) continue;
      const em = op.h, drop = op.y - first.y;
      if (drop < 0.22 * em || drop > 1.2 * em || first.h >= 0.9 * em || first.text || first.extended) continue;
      const onRow = (g) => g && !g.text && !g.extended && Math.abs(g.y - first.y) < 0.06 * em;
      const bridges = [];
      let j = i + 2;
      for (; j < gs.length && j - i < 100; j++) {
        const g = gs[j], prev = gs[j - 1], next = gs[j + 1];
        if (!onRow(g) || g.x < prev.end - 0.2 * em || g.x > prev.end + 0.45 * em) break;
        if (g.h < em * 0.9) continue;
        // Require small glyphs on both sides, matching height and baseline,
        // and a known roman operator. Do not absorb a following equation.
        if (
          g.h > 1.1 * em || g.mathFont || !(custom.has(g.s) || ops.has(g.s)) ||
          !onRow(next) || prev.h >= 0.9 * em || next.h >= 0.9 * em ||
          Math.abs(prev.h - next.h) > em * 0.08 ||
          next.x < g.end - 0.2 * em || next.x > g.end + 0.45 * em
        ) break;
        bridges.push(j);
      }
      if (!bridges.length || j - i >= 100 || first.x > op.end || gs[j - 1].end < op.x) continue;
      // Only join limits centred under the operator, e.g. a display limit.
      if (Math.abs(first.x + gs[j - 1].end - op.x - op.end) > em) continue;
      starts.add(first);
      for (const n of bridges) sizes.set(gs[n], gs[n - 1].h);
    }
    return { starts, sizes };
  }

  // Star-like footnote markers can use a symbol font even in otherwise
  // ordinary text. Require local typographic evidence, not a page number
  // or a list of names. In particular keep f*, rho* and binary operators.
  function noteMarker(gs, before, after) {
    const head = gs[0], tail = gs.at(-1);
    const raised = (g, t) => t && t.text && g.h < 0.9 * t.h &&
      g.y - t.y > 0.16 * t.h && g.y - t.y < 0.85 * t.h;
    const marks = gs.map((g) => g.s).join("").replace(/\s+/g, "");
    if (/^[∗⋆*†‡]+[\d,]*$/.test(marks))
      return (raised(head, before) && Math.abs(head.x - before.end) < before.h) ||
        (raised(tail, after) && Math.abs(tail.end - after.x) < after.h);
    // A single roman surname or initial can survive prose splitting.
    // Suppress it only with both a name-like neighbour and affiliation
    // evidence, never an isolated mathematical superscript.
    if (head.mathFont || !/^[A-Z](?:[∗⋆*†‡]+\d+(?:,\d+)*|\d+(?:,\d+)+)$/.test(marks) ||
        head.s.length !== 1 || !before?.text || !/^\p{Lu}\p{L}+$/u.test(before.s) ||
        Math.abs(head.y - before.y) > head.h * 0.1 || Math.abs(head.x - before.end) > head.h)
      return false;
    return gs.slice(1).every((g) => g.h < 0.9 * head.h && g.y - head.y > 0.16 * head.h &&
      g.y - head.y < 0.85 * head.h);
  }

  function convert(gs, unknown, level = 0) {
    if (level > 4 || !gs.length) {
      unknown.add("多层脚标待核对");
      return "\\text{?}";
    }
    const base = baseline(gs);
    function kind(g) {
      if (g.extended || bigOp.test(g.s) || g.h >= base.h * 0.9) return "";
      if (g.y > base.y + base.h * 0.07) return "^";
      if (g.y < base.y - base.h * 0.07) return "_";
      return "";
    }
    let out = "",
      scripts = "";
    for (let i = 0; i < gs.length; i++) {
      const g = gs[i],
        next = gs[i + 1];
      const k = kind(g);
      if (k) {
        let j = i + 1;
        while (j < gs.length && kind(gs[j]) === k) j++;
        const child = convert(gs.slice(i, j), unknown, level + 1);
        if (!out || scripts.includes(k) || /[=+\-<>]$/.test(out.trim())) {
          unknown.add("脚标归属不清");
          out += "{}";
          scripts = "";
        }
        out += k + "{" + child + "}";
        scripts += k;
        i = j - 1;
        continue;
      }
      scripts = "";
      // A vertically stacked pair has no text-layer evidence of a division
      // bar. Preserve both lines and flag the uncertainty instead of joining
      // 1 over 2 into the number 12 or silently guessing a fraction.
      if (
        next &&
        !g.extended &&
        !next.extended &&
        !bigOp.test(g.s + next.s) &&
        !accents[g.s] &&
        g.h * 0.9 <= next.h &&
        next.h <= g.h * 1.1 &&
        g.y - next.y > g.h * 0.65 &&
        next.x < g.end &&
        next.end > g.x
      ) {
        unknown.add("上下排列，分数线待核对");
        out += "\\substack{" + run(g, unknown).trim() + "\\\\ " + run(next, unknown).trim() + "}";
        i++;
        continue;
      }
      if (
        accents[g.s] &&
        next &&
        next.x <= g.end + g.h * 0.2 &&
        next.end >= g.x &&
        Math.abs(next.y - g.y) < g.h * 0.8
      ) {
        out += "\\" + accents[g.s] + "{" + run(next, unknown).trim() + "}";
        i++;
        continue;
      }
      if (!g.extended && Math.abs(g.y - base.y) > base.h * 0.12 && !bigOp.test(g.s))
        unknown.add("偏移字形或多行结构待核对");
      out += run(g, unknown);
    }
    return out
      .replace(/\s+/g, " ")
      .replace(/\s+(?=[_^{}()[\],.=+|<>])/g, "")
      .trim();
  }

  function extract(items, styles = {}, opts = {}) {
    const clipped = () => Object.assign([], { clipped: true });
    if (!Array.isArray(items) || items.length > 24000) return clipped();
    const view = opts.view || [0, 0, opts.width, opts.height];
    const W = view[2] - view[0],
      H = view[3] - view[1];
    if (!(W > 0 && H > 0)) return clipped();
    const rows = [],
      result = [];
    let source = "",
      chunk = [],
      chars = 0;
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      if (typeof item.str !== "string") continue;
      if (source.length + item.str.length > 300000 || rows.length > 32000 || item.str.length > 16000)
        return clipped();
      const id = item.fontName,
        meta = opts.fonts?.[id];
      const font = String(meta?.name || meta || styles[id]?.fontFamily || "")
        .split("+")
        .pop()
        .slice(0, 80);
      rows.push(...split(item, font, source.length, i));
      source += item.str + (item.hasEOL ? "\n" : "");
    }
    const limits = limitRows(rows);
    function finish(after) {
      const gs = chunk;
      chunk = [];
      if (!gs.length) return;
      if (gs.length > 300 || result.length >= 350 || chars > 70000) {
        result.clipped = true;
        return;
      }
      let first = gs[0],
        last = gs.at(-1);
      let number = "";
      if (
        gs.length > 1 &&
        /^\(\d{1,4}(?:\.\d{1,3})?[a-z]?\)$/i.test(last.s) &&
        (last.x - gs.at(-2).end > last.h * 2 ||
          last.x > view[0] + W * 0.8 ||
          (last.index === gs.at(-2).index && last.a - gs.at(-2).b >= 2))
      ) {
        number = last.s.slice(1, -1);
        gs.pop();
      }
      while (gs.length && /^[.,;:]+$/.test(gs.at(-1).s)) gs.pop();
      while (gs.length && /^[.,;:]+$/.test(gs[0].s)) gs.shift();
      if (!gs.length) return;
      first = gs[0];
      last = gs.at(-1);
      const raw = clean(source.slice(first.a, last.b));
      if (raw.length > 1500) {
        result.clipped = true;
        return;
      }
      if (!raw || !/[a-zA-Z0-9\p{L}\p{Sm}]/u.test(raw)) return;
      if (!number && noteMarker(gs, beforeOnLine, after)) return;
      const base = baseline(gs);
      const hasScript = gs.some((g) => g.h < base.h * 0.9 && Math.abs(g.y - base.y) > 0.07 * base.h);
      if (!maths.test(raw) && !gs.some((g) => g.mathFont) && !hasScript) return;
      const before = clean(source.slice(Math.max(0, first.a - 360), first.a));
      const label = [
        ...before.matchAll(
          /(?:^|\n)\s*(?:proposition|lemma|theorem|corollary|remark|definition)\s+\d+(?:\.\d+)*|(?:定理|命题|推论|引理|定义)\s*\d+(?:\.\d+)*/gi,
        ),
      ].at(-1);
      const context = label ? label[0].trim() : before.split("\n").at(-1).slice(-80);
      const x = Math.min(...gs.map((g) => g.x)),
        x2 = Math.max(...gs.map((g) => g.end));
      const t = Math.max(...gs.map((g) => g.y + (g.extended ? 0.1 : 0.86) * g.h)),
        b = Math.min(...gs.map((g) => g.y - (g.extended ? 1.9 : 0.26) * g.h));
      const x0 = clamp((x - view[0]) / W),
        y0 = clamp((view[3] - t) / H),
        x1 = clamp((x2 - view[0]) / W),
        y1 = clamp((view[3] - b) / H);
      if (!(x1 > x0 && y1 > y0)) return;
      const display =
        !!number ||
        (Math.abs((x + x2) * 0.5 - (view[0] + W * 0.5)) < W * 0.13 &&
          x2 - x > base.h * 2 &&
          !(after && after.text && Math.abs(after.y - base.y) < base.h * 0.15) &&
          !(beforeOnLine && Math.abs(beforeOnLine.y - base.y) < base.h * 0.3));
      const unknown = new Set();
      if (gs.some((g) => /^[A-Z]$/.test(g.s) && (!g.font || /^(sans-serif|serif|monospace)$/i.test(g.font))))
        unknown.add("字母字体待核对");
      const aligned = align(gs);
      for (let i = 0; i < aligned.length; i++) {
        const h = limits.sizes.get(aligned[i]);
        if (!h) continue;
        aligned[i] = { ...aligned[i], h };
        unknown.add("下标混用字号，按相邻字形基线合并，范围待核对");
      }
      let tex = convert(aligned, unknown).replace(/[,.]$/, "").trim();
      if (tex.length > 3600) {
        result.clipped = true;
        return;
      }
      if (!tex || !/[a-zA-Z0-9]/.test(tex)) return;
      if (/^[_^]/.test(tex)) {
        unknown.add("缺少脚标主体");
        tex = "{}" + tex;
      }
      tex = tex.replace(/([_^])\{([^{}]*)\}(?=\1\{)/g, (full) => {
        unknown.add("脚标位置待核对");
        return full + "{}";
      });
      if (
        (tex.match(/\\Vert(?![a-zA-Z])/g) || []).length % 2 ||
        (tex.match(/\|/g) || []).length % 2 ||
        (tex.match(/\(/g) || []).length !== (tex.match(/\)/g) || []).length
      )
        unknown.add("定界符未配对");
      if (
        /^[=<>+]|[=<>+\-]$|\\(?:le|ge|in|to|times|cdot|ne|supset|subset|subseteq|approx|rightarrow|leftarrow)$/.test(
          tex,
        )
      )
        unknown.add("片段边界待核对");
      chars += raw.length + tex.length;
      result.push({
        tex,
        raw,
        display,
        confidence: unknown.size ? "low" : "candidate",
        reason: [...unknown].join("，") || "依据文字层字形与基线排布，需对照原页",
        number,
        box: [x0, y0, clamp(x1 - x0), clamp(y1 - y0)],
        context,
      });
    }
    let beforeOnLine = false,
      prev = null,
      anchor = null;
    for (const g of rows) {
      if (g.text) finish(g);
      else {
        if (
          chunk.length &&
          // A wide lower limit can move the cursor far left. A full-size
          // glyph on that same row must not start a new display, either.
          !limits.starts.has(g) &&
          !limits.sizes.has(g) &&
          ((g.x < prev.x - Math.max(3 * g.h, 20) && Math.abs(g.y - prev.y) > g.h * 0.45) ||
            (!g.extended &&
              !accents[g.s] &&
              anchor &&
              g.h >= anchor.h * 0.92 &&
              Math.abs(g.y - anchor.y) > anchor.h * 0.8 &&
              !(g.h > anchor.h * 1.1 && chunk.some((a) => a.extended || bigOp.test(a.s))) &&
              !(anchor.y > g.y && g.x < prev.end && g.end > prev.x && prev.y - g.y < g.h * 1.5)))
        )
          finish(g);
        if (!chunk.length) {
          beforeOnLine = prev && prev.text ? prev : null;
          anchor = null;
        }
        if (!g.extended && !accents[g.s] && !limits.sizes.has(g) && (!anchor || g.h > anchor.h)) anchor = g;
        chunk.push(g);
      }
      prev = g;
    }
    finish(null);
    return result;
  }
  window.AkashaLayout = Object.freeze({ extract });
})();
