// Local view / Markdown formatting. Never use this representation for quote
// matching. No normalization of source fields and no inference of missing glyphs.
(() => {
  "use strict";
  const commands = Object.create(null);
  for (const [letters, names] of [
    [
      "αβγδεζηθικλμνξπρστυφχψω",
      "alpha beta gamma delta varepsilon zeta eta theta iota kappa lambda mu nu xi pi rho sigma tau upsilon varphi chi psi omega",
    ],
    ["ϵϑϰϖϱςϕ", "epsilon vartheta varkappa varpi varrho varsigma phi"],
    ["ΑΒΕΖΗΙΚΜΝΟΡΤΧ", "Alpha Beta Epsilon Zeta Eta Iota Kappa Mu Nu Omicron Rho Tau Chi"],
    ["∖∔⊎△⊈⊉⋱⋮", "setminus dotplus uplus triangle nsubseteq nsupseteq ddots vdots"],
    ["ΓΔΘΛΞΠΣΥΦΨΩ", "Gamma Delta Theta Lambda Xi Pi Sigma Upsilon Phi Psi Omega"],
    [
      "∀∃∄∈∉∋∅∪∩⊂⊃⊆⊇⊊⊋",
      "forall exists nexists in notin ni emptyset cup cap subset supset subseteq supseteq subsetneq supsetneq",
    ],
    [
      "≠≤≥≲≳≪≫≈≃≅≡∼∝±∓×÷⋅∘⊗⊕⊙∗",
      "ne le ge lesssim gtrsim ll gg approx simeq cong equiv sim propto pm mp times div cdot circ otimes oplus odot ast",
    ],
    [
      "∞∫∬∭∮∑∏∂∇√∥⊥∧∨¬∴∵",
      "infty int iint iiint oint sum prod partial nabla surd Vert perp land lor neg therefore because",
    ],
    [
      "→←↔⇒⇐⇔↦↑↓⟶⟹⟨⟩⌊⌋⌈⌉",
      "to leftarrow leftrightarrow Rightarrow Leftarrow Leftrightarrow mapsto uparrow downarrow longrightarrow Longrightarrow langle rangle lfloor rfloor lceil rceil",
    ],
    ["ℓℏ℘ℜℑℵ⋯…", "ell hbar wp Re Im aleph cdots ldots"],
  ])
    names.split(" ").forEach((name, i) => {
      commands[letters[i]] = "\\" + name;
    });
  for (const [g, name] of Object.entries({
    ℝ: "R",
    ℂ: "C",
    ℤ: "Z",
    ℕ: "N",
    ℚ: "Q",
    ℙ: "P",
    𝔼: "E",
    𝔻: "D",
    𝕋: "T",
  }))
    commands[g] = "\\mathbb{" + name + "}";
  Object.assign(commands, {
    "−": "-",
    "‖": "\\Vert",
    "∣": "\\vert",
    "·": "\\cdot",
    "≔": ":=",
    "′": "'",
    "″": "''",
    ο: "\\mathrm{o}",
  });
  // Preserve distinctive alphabet families. Normalize only individual
  // mathematical characters in known ranges, never an article or quotation.
  for (const [g, name] of Object.entries({ ℬ: "B", ℰ: "E", ℱ: "F", ℋ: "H", ℐ: "I", ℒ: "L", ℳ: "M", ℛ: "R" }))
    commands[g] = "\\mathcal{" + name + "}";
  for (const [start, n, cmd] of [
    [0x1d400, 52, "mathbf"],
    [0x1d434, 52, ""],
    [0x1d49c, 26, "mathcal"],
    [0x1d504, 52, "mathfrak"],
    [0x1d538, 26, "mathbb"],
    [0x1d608, 52, "mathsf"],
    [0x1d6e2, 58, ""],
    [0x1d7ce, 10, "mathbf"],
  ]) {
    for (let i = 0; i < n; i++) {
      const ch = String.fromCodePoint(start + i),
        base = ch.normalize("NFKC");
      if (!/^[A-Za-z0-9α-ωΑ-Ω]$/.test(base)) continue;
      commands[ch] = cmd ? "\\" + cmd + "{" + base + "}" : commands[base] || base;
    }
  }
  const commandsBack = new Map(
    Object.entries(commands)
      .reverse()
      .map(([key, val]) => [val, key]),
  );
  const scripts = new Map(),
    reversed = { "^": new Map(), _: new Map() };
  for (const [mode, raised, base] of [
    ["^", "⁰¹²³⁴⁵⁶⁷⁸⁹⁺⁻⁼⁽⁾ⁿⁱᵃᵇᶜᵈᵉᶠᵍʰʲᵏˡᵐᵒᵖʳˢᵗᵘᵛʷˣʸᶻ", "0123456789+-=()niabcdefghjklmoprstuvwxyz"],
    ["_", "₀₁₂₃₄₅₆₇₈₉₊₋₌₍₎ₐₑₕᵢⱼₖₗₘₙₒₚᵣₛₜᵤᵥₓ", "0123456789+-=()aehijklmnoprstuvx"],
  ])
    [...raised].forEach((g, i) => {
      scripts.set(g, [mode, base[i]]);
      reversed[mode].set(base[i], g);
    });
  const vars = /^[A-Za-z]$/;
  const mathCue =
    /(?:[设令取若由给有对使记当为的随于用求与在及则将把项数维量到和]|(?:^|\s)(?:let|for|where|variable|denote|given|assume))\s*$/i;
  const mathTail =
    /^\s*(?:[的是为取值表示满足趋于维阶范数空间变化项次无关有限非依赖增减逼近对应乘积函数映射至上中的界下]|(?:is|denotes|satisfies|varies)\b)/i;
  // Keep DOI, arXiv, URLs, code, file names and version strings opaque. A
  // physical line without recognizable syntax remains ordinary selectable text.
  const token =
    /[A-Za-zα-ωΓ-Ω][\u0302\u0303\u0305\u20d7ˆ]|https?:\/\/[^\s，。；）]+|(?:arxiv\s*:\s*)?\d{4}\.\d{4,5}(?:v\d+)?\b|(?:doi\s*:\s*)?10\.\d{4,9}\/[^\s，。；）]+|[a-z0-9_.-]{1,80}\.(?:pdf|tex|md|txt)\b|v?\d+(?:\.\d+){2,}(?:-[\w-]+)?|\\(?:mathbb|mathbf|mathcal|mathrm|mathsf|mathfrak|hat|bar|vec|tilde|sqrt)\{[A-Za-z0-9]{1,12}\}|\\[A-Za-z]+|\\[|{}]|[_^]\{[A-Za-z0-9+*=()\-]{1,32}\}|[A-Za-z]+|\d+(?:\.\d+)?|[ \t]+|:=|[\s\S]/giu;
  const operator = /^[+<>=\-*/]$|^:=$/;
  const groupClose = { __proto__: null, "(": ")", "[": "]", "{": "}", "⟨": "⟩", "⌊": "⌋", "⌈": "⌉" };
  const fn = /^(?:sin|cos|tan|ln|log|exp|lim|inf|sup|min|max|det|dim)$/;
  const isDelim = /^[()\[\]{}⟨⟩⌊⌋⌈⌉]$/;
  const isKnown = (t) =>
    t.startsWith("\\") &&
    (commandsBack.has(t) ||
      /^\\(?:leq|geq|neq|lVert|rVert|lvert|rvert|vert|Vert|cdots|ldots|sin|cos|tan|ln|log|exp|lim|inf|sup|min|max|det|dim|to|in|cup|cap|subset|subseteq|mathbb\{\w+\}|mathbf\{\w+\}|mathcal\{\w+\}|mathrm\{\w+\}|mathsf\{\w+\}|mathfrak\{\w+\}|hat\{\w+\}|bar\{\w+\}|vec\{\w+\}|tilde\{\w+\}|sqrt\{\w+\}|[|{}])$/.test(
        t,
      ));
  const accents = { "\u0302": "hat", "\u0303": "tilde", "\u0305": "bar", "\u20d7": "vec", ˆ: "hat" };
  const accent = (t) => t.length === 2 && accents[t[1]] && /^[A-Za-zα-ωΓ-Ω]/.test(t);
  const isMarked = (t) => !!(accent(t) || (!!commands[t] && !/^[·…−]$/.test(t)) || isKnown(t));
  const isBasic = (t) => vars.test(t) || /^\d+(?:\.\d+)?$/.test(t);
  const scriptMark = (t) => t[0] === "_" || t[0] === "^" || scripts.has(t);
  function mathGlyph(t) {
    if (accent(t)) return "\\" + accents[t[1]] + "{" + (commands[t[0]] || t[0]) + "}";
    if (t === "{" || t === "}") return "\\" + t;
    if (fn.test(t)) return "\\" + t;
    return commands[t] || t;
  }
  // Restrict formatting of plain prose to actual visible math. No automatic
  // subscript inference from a digit on the same baseline ("x2" stays x2).
  function toTex(tokens) {
    const out = [];
    for (let i = 0; i < tokens.length; i++) {
      const t = tokens[i];
      if (scripts.has(t)) {
        const [mode, digit] = scripts.get(t);
        let group = digit;
        while (scripts.get(tokens[i + 1])?.[0] === mode) group += scripts.get(tokens[++i])[1];
        out.push(mode + "{" + group + "}");
      } else {
        const tex = mathGlyph(t);
        if (/^\\[A-Za-z]+$/.test(out.at(-1) || "") && /^[A-Za-z]/.test(tex)) out.push(" ");
        out.push(tex);
      }
    }
    return out.join("").trim();
  }

  function detect(str, emit) {
    if (!str || str.length > 32768) return emit("text", str);
    const list = Array.from(str.matchAll(token), (m) => ({ s: m[0], at: m.index }));
    let end = 0,
      n = 0;
    const at = (i) => list[i]?.s || "";
    while (n < list.length) {
      const first = at(n);
      if (
        !isBasic(first) &&
        !isMarked(first) &&
        !groupClose[first] &&
        !fn.test(first) &&
        !/^[|−-]$/.test(first)
      ) {
        n++;
        continue;
      }
      const open = [],
        words = [];
      let strong = false,
        atom = false,
        op = false,
        call = false,
        last = -1,
        capture = -1;
      const begin = list[n].at;
      for (let k = n; k < list.length && k - n < 300; k++) {
        const s = at(k);
        if (/^[ \t]+$/.test(s)) {
          words.push(s);
          continue;
        }
        const prev = at(last);
        if (isBasic(s) || fn.test(s) || isMarked(s)) {
          const operand = isBasic(s) || /^[α-ωΓ-Ωℝℤℂℕℚ]$/u.test(s) || fn.test(s);
          if (
            last >= 0 &&
            !open.length &&
            operand &&
            words.length &&
            /^\s+$/.test(words.at(-1)) &&
            (isBasic(prev) || /^[)\]]$/.test(prev))
          )
            break;
          if (isMarked(s)) strong = true;
          if (operand || accent(s) || /^(?:∞|∅)$/.test(s)) atom = true;
        } else if (operator.test(s) || /^[·…|−]$/.test(s)) {
          if (
            k !== n &&
            ((s === "*" && (at(k + 1) === "*" || prev === "*")) || (s === "-" && at(k + 1) === "-"))
          )
            break;
          op = true;
        } else if (scriptMark(s)) {
          if (
            last < 0 ||
            (!isBasic(prev) &&
              !isMarked(prev) &&
              !scripts.has(prev) &&
              !/^[)\]|}]$/.test(prev) &&
              !/^[_^]\{/.test(prev))
          )
            break;
          if ((s === "_" || s === "^") && !isBasic(at(k + 1)) && !isMarked(at(k + 1))) break;
          strong = true;
        } else if (isDelim.test(s)) {
          if (groupClose[s]) {
            if (s === "(" && (vars.test(prev) || fn.test(prev))) call = true;
            open.push(groupClose[s]);
          } else if (open.pop() !== s) break;
        } else if (!((s === "," && open.length) || (s === ":" && atom))) break;
        words.push(s);
        last = k;
        if (!open.length && !operator.test(s) && !/^[·…:−_^]$/.test(s)) capture = k;
      }
      if (capture < n) {
        n++;
        continue;
      }
      const index = list[capture].at + at(capture).length;
      const raw = str.slice(begin, index);
      const isolated =
        vars.test(raw) &&
        !(/^[aAI]$/.test(raw) && /[A-Za-z]\s+$/.test(str.slice(Math.max(0, begin - 20), begin))) &&
        (str[begin - 1] === "、" ||
          str[index] === "、" ||
          mathCue.test(str.slice(Math.max(0, begin - 24), begin)) ||
          mathTail.test(str.slice(index, index + 16)) ||
          (/^[b-hj-zB-HJ-Z]$/.test(raw) && str.trim() === raw));
      // Exclude page/date ranges, punctuation and lone articles. Naked variables
      // need a cue unless they occur in an actual expression.
      const arithmetic =
        atom && op && !/^[\d \t./−-]+$/.test(raw) && /[+*=<>/]|[A-Za-z]\s*[-−]\s*[a-zA-Z\d]|\|.*\|/.test(raw);
      if (strong || arithmetic || (call && atom && /\([^()]+\)/.test(raw)) || isolated) {
        const tex = toTex(words.slice(0, capture - n + 1));
        if (tex && tex.length < 3000 && !/^(?:[<>]|[+-]$)/.test(tex)) {
          emit("text", str.slice(end, begin));
          emit("inline", tex, raw);
          end = index;
        }
      }
      n = capture + 1;
    }
    emit("text", str.slice(end));
  }

  // Parse delimiters before detecting additional symbols. Protect backtick
  // spans and escaped dollars. Numeric currency pairs are not inline math.
  const boundaries =
    /```[\s\S]*?```|`[^`\n]{0,4096}`|\\\$|\$\$[\s\S]{1,10000}?\$\$|\\\[[\s\S]{1,10000}?\\\]|\\\([^\n]{1,2400}?\\\)|(?<!\\)\$(?!\$)(?:\\.|[^$\\\n]){1,2400}?\$/g;
  function chunks(value) {
    const input = String(value ?? ""),
      out = [];
    function emit(kind, value, source) {
      if (!value) return;
      if (kind === "text" && out.at(-1)?.kind === "text") out.at(-1).value += value;
      else out.push({ kind, value, ...(source !== undefined ? { source } : {}) });
    }
    function scan(plain) {
      const lines = plain.split("\n");
      lines.forEach((s, i) => {
        if (i) emit("text", "\n");
        detect(s, emit);
      });
    }
    if (input.length > 512 * 1024) return [{ kind: "text", value: input }];
    let count = 0,
      cursor = 0;
    const matches = new RegExp(boundaries);
    for (let m; (m = matches.exec(input)) && count++ < 4096; ) {
      const raw = m[0],
        start = m.index;
      scan(input.slice(cursor, start));
      if (raw[0] === "`" || raw === "\\$") emit("text", raw);
      else if (
        raw[0] === "$" &&
        /^\$\d/.test(raw) &&
        (/[\s,，、；。]\$$/.test(raw) || /\d/.test(input[start + raw.length] || ""))
      ) {
        emit("text", "$");
        matches.lastIndex = start + 1;
      } else {
        const display = raw.startsWith("$$") || raw.startsWith("\\[");
        const pad = display || raw.startsWith("\\(") ? 2 : 1;
        emit(display ? "display" : "inline", raw.slice(pad, -pad), raw);
      }
      cursor = matches.lastIndex;
    }
    scan(input.slice(cursor));
    return out;
  }
  const wrap = (item) =>
    item.kind === "text"
      ? item.value
      : (item.kind === "display" ? "$$" : "$") + item.value + (item.kind === "display" ? "$$" : "$");
  const convert = (input) =>
    chunks(input)
      .map((item) =>
        item.source?.startsWith("\\(") || item.source?.startsWith("\\[") ? item.source : wrap(item),
      )
      .join("");
  function preview(input, n) {
    const parts = chunks(input);
    let remaining = n,
      out = "";
    for (const part of parts) {
      const s = wrap(part),
        len = [...s].length;
      if (len > remaining) {
        if (part.kind !== "text" && len <= 2000) out += s;
        else if (part.kind === "text") out += [...s].slice(0, remaining).join("");
        return out + "…";
      }
      out += s;
      remaining -= len;
    }
    return out;
  }
  // For third-party Markdown viewers suppress inline HTML, Markdown images
  // and explicit TeX resource commands. Keep raw quotes unchanged in storage.
  const resource =
    /\\(?:href|url|includegraphics|html\w*|require|write|input|def|newcommand|style|csname|include|usepackage|openout|read)\b/gi;
  function literal(input) {
    return String(input ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replace(/!(?=\s*\[)/g, "&#33;")
      .replace(resource, (cmd) => "&#92;" + cmd.slice(1));
  }
  function unsafeFormula(t) {
    resource.lastIndex = 0;
    return (
      resource.test(t) ||
      /!(?=\s*\[)|<\s*\/?(?:img|a|svg|script|style|iframe|object|source|video|audio|embed)\b[^<>]*>/i.test(t)
    );
  }
  function markdown(input) {
    return chunks(input)
      .map((p) =>
        p.kind === "text"
          ? literal(p.value)
          : unsafeFormula(p.value)
            ? "［公式含资源指令 · 待核验］"
            : wrap(p),
      )
      .join("");
  }
  function cell(input, raw = false) {
    const safe = (s) =>
      literal(s)
        .replaceAll("\\", "\\\\")
        .replaceAll("|", "\\|")
        .replace(/[\r\n]+/g, "<br>");
    if (raw) return safe(String(input ?? ""));
    return chunks(input)
      .map((p) =>
        p.kind === "text"
          ? safe(p.value)
          : unsafeFormula(p.value)
            ? "［公式含资源指令 · 待核验］"
            : "$" +
              p.value
                .replace(/\\\||\|/g, (t) => (t === "|" ? "\\vert{}" : "\\Vert{}"))
                .replaceAll("<", "\\lt{}")
                .replaceAll(">", "\\gt{}")
                .replace(/[\r\n]+/g, " ") +
              "$",
      )
      .join("");
  }
  function label(input) {
    return chunks(input)
      .map((p) =>
        p.kind === "text"
          ? p.value
          : p.value
              .replace(/\\mathbb\{[A-Za-z]\}|\\[A-Za-z]+/g, (k) => commandsBack.get(k) || k)
              .replace(/([_^])(?:\{([a-z0-9+=()\-]+)\}|([a-z0-9]))/g, (whole, mark, a, b) => {
                const nums = [...(a || b)].map((k) => reversed[mark].get(k));
                return nums.every(Boolean) ? nums.join("") : whole;
              }),
      )
      .join("");
  }
  // Short symbols stay in the text's own line box. This conservative test
  // chooses the markup only. CSS decides whether there is any scroll range
  // at the actual font size and column width (also in script-free exports).
  function layout(tex, html, display) {
    const simple = tex.replace(/\\[a-zA-Z]+/g, "x").replace(/[{}_^\s]/g, "");
    const small = simple.length <= 7 && tex.length < 56 &&
      !/\\(?:[hv]space|rule|kern|mkern|qquad|quad|huge|Huge|LARGE|Large|begin|phantom|tag|def|newcommand|char|overset|underset)/.test(tex);
    if (display) {
      return small ? html : html.replace('class="katex-display"', 'class="katex-display" tabindex="0" role="group" aria-label="独立公式，超宽时可横向滚动"');
    }
    if (small) return html;
    return '<span class="math-scroll" tabindex="0" role="group" aria-label="行内公式，超宽时可横向滚动"><span class="math-ink">' + html + '</span></span>';
  }
  globalThis.AkashaMath = Object.freeze({
    layout,
    convert,
    chunks,
    preview,
    cell,
    label,
    markdown,
    literal,
  });
})();
