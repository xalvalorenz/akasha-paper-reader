// Synthetic strings only. No network, account or actual paper is used.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import "../ui/mathtext.js";
const M = globalThis.AkashaMath;
const katex = createRequire(import.meta.url)("../ui/vendor/katex/katex.min.js");
const cases = [
  ["取 xᵢ ∈ ℝᵈ，γ(f) < ∞。", "取 $x_{i} \\in \\mathbb{R}^{d}$，$\\gamma(f) < \\infty$。"],
  ["x⁻¹² + λₙ² ≥ 0", "$x^{-12} + \\lambda_{n}^{2} \\ge 0$"],
  ["yᵢ² + xᵢ² = r²", "$y_{i}^{2} + x_{i}^{2} = r^{2}$"],
  [
    "∥f∥_B ≤ 2γ(f) + 2∥∇f(0)∥₁ + 2|f(0)|",
    "$\\Vert f\\Vert_B \\le 2\\gamma(f) + 2\\Vert\\nabla f(0)\\Vert_{1} + 2|f(0)|$",
  ],
  [
    "γ(f) := inf ∫ ℝᵈ ∥ω∥₁² |f̂(ω)| dω < ∞",
    "$\\gamma(f) := \\inf \\int \\mathbb{R}^{d} \\Vert\\omega\\Vert_{1}^{2} |\\hat{f}(\\omega)| d\\omega < \\infty$",
  ],
  ["∀x∈X", "$\\forall x\\in X$"],
  ["∃ω∉Ω", "$\\exists\\omega\\notin\\Omega$"],
  ["令 x、y、z 为坐标", "令 $x$、$y$、$z$ 为坐标"],
  ["𝑥ᵢ ∈ ℬₚ", "$x_{i} \\in \\mathcal{B}_{p}$"],
  ["𝜔 ∈ ℝᵈ", "$\\omega \\in \\mathbb{R}^{d}$"],
  ["A ∩ B ⊆ ℝᵈ", "$A \\cap B \\subseteq \\mathbb{R}^{d}$"],
  ["A ∖ B ≠ ∅", "$A \\setminus B \\ne \\emptyset$"],
  ["取 x ∈ [0,1]", "取 $x \\in [0,1]$"],
  ["设 f ∈ C(X)。", "设 $f \\in C(X)$。"],
  ["p=1/2", "$p=1/2$"],
  ["a^2 + b_{i+1}", "$a^2 + b_{i+1}$"],
  ["\\alpha \\leq \\beta", "$\\alpha \\leq \\beta$"],
];
for (const [raw, exp] of cases) {
  assert.equal(M.convert(raw), exp);
  assert.equal(M.convert(exp), exp);
  assert.equal(
    M.chunks(raw)
      .map((p) => p.source ?? p.value)
      .join(""),
    raw,
  );
  for (const part of M.chunks(raw)) {
    if (part.kind === "text") continue;
    assert.match(
      katex.renderToString(part.value, { throwOnError: true, trust: false, maxExpand: 500, maxSize: 12 }),
      /class="katex"/,
    );
  }
}
for (const raw of [
  "arXiv:1906.08039v2 与 arXiv:1607.01434v4",
  "DOI 10.1234/AB_x2.123",
  "https://example.invalid/α_x^2?a=4",
  "售价 $10 至 $20。",
  "A student reviewed a paper.",
  "第 1–32 页、36-42 页，Mac 1.3.1",
  "x2 与 y3",
  "x_1.pdf",
  "错误符号 �",
  "`α_1`",
  "\\$30",
  "```\nx²\n```",
  "已有 $\\frac{x_1}{y_1}$ 及 $$\\sum_{k=1}^p x_k$$",
  "已有 \\(\\gamma(x)\\) 和 \\[x^2\\]",
])
  assert.equal(M.convert(raw), raw);
assert.equal(M.markdown("\\(\\alpha\\) 与 \\[x^2\\]"), "$\\alpha$ 与 $$x^2$$");
assert.equal(M.cell("α < β"), "$\\alpha \\lt{} \\beta$");
assert.equal(M.cell("$|f|\\leq\\|x\\|$"), "$\\vert{}f\\vert{}\\leq\\Vert{}x\\Vert{}$");
assert.equal(M.cell("x²", true), "x²");
assert.equal(M.cell("2 + 2 = 4", true), "2 + 2 = 4");
assert.match(M.preview("公式 $\\sum_{i=1}^{10}x_i$ 之后", 6), /\\sum_\{i=1\}\^\{10\}x_i\$/);
assert.equal(M.label("$x_{1}^{2} \\le \\gamma$"), "x₁² ≤ γ");
assert.equal(M.chunks("a".repeat(524289)).length, 1);
// Run the production HTML formatter without launching the app or a browser.
const js = readFileSync(new URL("../ui/app.js", import.meta.url), "utf8");
const formatter = js.slice(js.indexOf("function rich("), js.indexOf("async function api("));
const esc = (s) => String(s).replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
const rich = runInNewContext(formatter + "\nrich", { mathText: M, window: { katex }, katex, esc });
assert.match(rich("条件 xᵢ ∈ ℝᵈ"), /class="katex"/);
assert.doesNotMatch(rich("短式 $x_i^2$ 与 $\\rho$"), /math-scroll|tabindex/);
const wide = "w".repeat(138);
assert.match(rich("左 $" + wide + "$ 右"), /左 <span class="math-scroll" tabindex="0".*<\/span> 右/);
assert.match(rich("$$" + wide + "$$"), /class="katex-display" tabindex="0"/);
assert.doesNotMatch(rich("$" + wide + "$", true, true), /tabindex/);
assert.match(rich("$\\hspace{9em}x$"), /class="math-scroll"/);
assert.match(rich("$$a+b$$"), /katex-display/);
assert.doesNotMatch(rich("$$a+b$$", true), /katex-display/);
assert.match(rich("$\\doesNotExist$"), /待核验/);
assert.doesNotMatch(rich("<img src=x onerror=alert()>"), /<img/);
assert.doesNotMatch(rich("$\\href{https://example.invalid}{x}$"), /<a\s|href="/);
assert.doesNotMatch(rich("$\\includegraphics{https://example.invalid}$"), /<img/);
assert.doesNotMatch(rich("$\\htmlClass{x}{X}$"), /class="x"/);
const raw = "未改写 x² 和作者原句。Proof. 2 + 2 = 4.";
assert.equal(M.literal(raw), raw);
for (const format of [M.literal, M.markdown, M.cell, (t) => M.cell(t, true)]) {
  assert.doesNotMatch(format("<img src='https://example.invalid/user'>"), /<img/i);
  assert.doesNotMatch(format("前 ![a](https://example.invalid/) 和 ![[image]]"), /!\[/);
  assert.doesNotMatch(format("$\\includegraphics{https://example.invalid/image}$"), /\\includegraphics/i);
  assert.doesNotMatch(format("$\\href{https://example.invalid}{x}$"), /\\href/i);
}
assert.equal(M.literal("x < y & z > w"), "x &lt; y &amp; z &gt; w");
assert.equal(M.markdown("$x<y$"), "$x<y$");
assert.equal(M.markdown("$x < a$"), "$x < a$");
console.log(
  "PASS inline math: local symbols, scripts, delimiters, identifier/quote preservation, KaTeX safety and Markdown",
);
