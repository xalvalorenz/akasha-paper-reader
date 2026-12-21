// Offline, deterministic geometry fixtures. No external packages or papers.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const require = createRequire(import.meta.url);
const katex = require("../ui/vendor/katex/katex.min.js");
globalThis.window = {};
await import("../ui/mathlayout.js");
const { extract } = window.AkashaLayout;
const fonts = {
  roman: "Example+CMR10",
  math: "Example+CMMI10",
  bold: "Example+CMMIB8",
  symbol: "Example+CMSY10",
  bb: "Example+MSBM10",
  ext: "Example+CMEX10",
};
const opts = { view: [0, 0, 600, 800], fonts };
function glyph(str, x, y = 200, size = 10, fontName = "roman", width = str.length * 5) {
  return { str, transform: [size, 0, 0, size, x, y], width, fontName };
}
function checked(items) {
  const before = JSON.stringify(items);
  const result = extract(items, {}, opts);
  assert.equal(JSON.stringify(items), before, "input must not be rewritten");
  for (const item of result) {
    for (const c of item.box) assert(c >= 0 && c <= 1);
    assert(item.box[2] > 0 && item.box[3] > 0);
    assert(["candidate", "low"].includes(item.confidence));
    assert(!item.tex.includes("$"));
    katex.renderToString(item.tex, { strict: "error", trust: false, throwOnError: true });
  }
  return result;
}
const compact = (s) => s.replace(/\s+/g, "");
const inline = checked([glyph("设 f ∈ C(X)，若 αᵢ² ≤ β，那么 x ∈ ℝᵈ。", 40)]);
assert.deepEqual(
  inline.map((x) => compact(x.tex)),
  ["f\\inC(X)", "\\alpha_{i}^{2}\\le\\beta", "x\\in\\mathbb{R}^{d}"],
);
assert(inline.every((x) => !x.display));
assert.equal(compact(checked([glyph("E = mc²", 265)])[0].tex), "E=mc^{2}");
assert.equal(compact(checked([glyph("A ⊆ B, A ∩ B = ∅", 225)])[0].tex), "A\\subseteqB,A\\capB=\\emptyset");
assert.equal(compact(checked([glyph("x̂ = γ + ℬ", 205)])[0].tex), "\\hat{x}=\\gamma+\\mathcal{B}");
const [unicode] = checked([glyph("x² + y² = z²     (7)", 252)]);
assert.equal(unicode.number, "7");
assert.equal(compact(unicode.tex), "x^{2}+y^{2}=z^{2}");
assert.equal(unicode.display, true);

const [eq] = checked([
  { ...glyph("Theorem 13.", 70, 240), hasEOL: true },
  glyph("‖", 211, 200, 10, "symbol"),
  glyph("u", 216, 200, 10, "math"),
  glyph("‖", 221, 200, 10, "symbol"),
  glyph("B", 226, 198, 7, "symbol"),
  glyph("q", 232, 197, 5, "math"),
  glyph("≤", 241, 200, 10, "symbol"),
  glyph("β", 253, 200, 10, "math"),
  glyph("3", 258, 204, 7),
  glyph("1", 258, 198, 7),
  glyph("+", 272),
  glyph("R", 283, 200, 10, "bb"),
  glyph("d", 288, 204, 7, "math"),
  glyph("(13)", 525),
]);
assert.equal(eq.number, "13");
assert.equal(eq.context, "Theorem 13");
assert.equal(eq.display, true);
assert.equal(eq.confidence, "candidate");
assert.equal(compact(eq.tex), "\\Vertu\\Vert_{\\mathcal{B}_{q}}\\le\\beta^{3}_{1}+\\mathbb{R}^{d}");
assert(eq.box[0] > 0.34 && eq.box[0] < 0.36 && eq.box[1] > 0.72 && eq.box[1] < 0.75);
const [sum] = checked([
  glyph("s =", 225),
  glyph("n", 253, 213, 7, "math"),
  glyph("∑", 250, 209, 10, "ext", 14),
  glyph("i=1", 250, 188, 7),
  glyph("u", 267, 200, 10, "math"),
  glyph("i", 272, 198, 7, "math"),
]);
assert.equal(compact(sum.tex), "s=\\sum^{n}_{i=1}u_{i}");
const [integral] = checked([
  glyph("inf", 217),
  glyph("ˆ", 223, 194, 7),
  glyph("g", 222, 192, 7, "math"),
  glyph("∫", 235, 213, 10, "ext"),
  glyph("R", 241, 191, 7, "bb"),
  glyph("k", 246, 193, 5, "math"),
  glyph("g(t)", 256, 200, 10, "math"),
]);
assert.equal(compact(integral.tex), "\\inf_{\\hat{g}}\\int_{\\mathbb{R}^{k}}g(t)");
// Synthetic variant of the mixed-size lower limit in arXiv:1906.08039v2,
// p. 4. Only the word inside the limit has full-size type. It still sits
// on the same row as ∈ and (ρ), not on the row of max and |a|.
function mixedLimit(op = "max", name = "supp", y = 193, delta = 0, dx = 0) {
  return [
    { ...glyph("The norm becomes", 80, 217), hasEOL: true },
    glyph("inf", 229),
    glyph("ρ", 234, 194, 7, "math"),
    { ...glyph(op, 280 + dx, 200, 10, "roman", 20), hasEOL: true },
    glyph("(", 260, y, 7, "roman", 3),
    glyph("a,", 263, y, 7, "math", 7),
    glyph("b", 270, y, 7, "bold", 4),
    glyph(",c", 274, y, 7, "math", 7),
    glyph(")", 281, y, 7, "roman", 3),
    glyph("∈", 284, y, 7, "symbol", 5),
    glyph(name, 289, y + delta, 10, "roman", 21),
    glyph("(", 310, y, 7, "roman", 3),
    glyph("ρ", 313, y, 7, "math", 4),
    glyph(")", 317, y, 7, "roman", 3),
    glyph("|a|", 324, 200, 10, "math"),
  ];
}
for (const [op, name, y, delta, dx] of [
  ["max", "supp", 193, 0, 0],
  // The limit is wider, lower and has a small baseline jitter.
  ["min", "span", 190, 0.2, 3],
]) {
  const result = checked(mixedLimit(op, name, y, delta, dx));
  assert.equal(result.length, 1);
  const [t] = result;
  assert.equal(compact(t.tex),
    "\\inf_{\\rho}\\" + op + "_{(a,\\mathbf{b},c)\\in\\operatorname{" + name + "}(\\rho)}|a|");
  assert.equal(t.raw, "infρ" + op + "\n(a,b,c)∈" + name + "(ρ)|a|");
  assert.equal(t.context, "The norm becomes");
  assert(t.display && !t.number && t.confidence === "low" && t.reason.includes("混用字号"));
  assert(t.box[0] <= 229 / 600 + 0.00001 && t.box[0] + t.box[2] >= 339 / 600 - 0.00001);
  assert(t.box[1] < (800 - 200) / 800 && t.box[1] + t.box[3] > (800 - y) / 800);
}
// The same word at the main baseline is not a part of the lower limit.
const [outside] = checked([
  glyph("max", 250), glyph("i", 255, 194, 7, "math"), glyph("supp", 270),
  glyph("(ρ)", 290, 200, 10, "math"),
]);
assert.equal(compact(outside.tex), "\\max_{i}\\operatorname{supp}(\\rho)");
const [misaligned] = checked(mixedLimit("max", "supp", 193, 2));
assert.equal(misaligned.confidence, "low");
assert(!misaligned.reason.includes("混用字号"));
assert(!misaligned.tex.includes("\\operatorname{supp}(\\rho)}"));
// Author initials with affiliation markers, superscript footnotes and a
// raised marker leading into contact text. No fixed page or person names.
for (const items of [
  [glyph("Sample Q", 100), glyph("∗", 142, 204, 7), glyph("1,2", 147, 204, 7)],
  [glyph("Example A", 100), glyph("3,4", 147, 204, 7)],
  [glyph("Sample Author", 100), glyph("∗", 167, 204, 7, "symbol")],
  [glyph("∗", 100, 204, 7), glyph("contact@example.invalid", 105)],
]) assert.deepEqual(checked(items), []);
for (const [symbol, expected] of [["f", "f"], ["ρ", "\\rho"], ["E", "E"]]) {
  const [star] = checked([
    glyph("Let", 100),
    glyph(symbol, 120, 200, 10, "math"),
    glyph("∗", 125, 204, 7, "symbol"),
  ]);
  assert.equal(compact(star.tex), expected + "^{\\ast}");
}
assert.equal(compact(checked([glyph("u ∗ v = w", 250)])[0].tex), "u\\astv=w");
assert.equal(compact(checked([glyph("Let E", 100), glyph("2", 126, 204, 7)])[0].tex), "E^{2}");
for (const s of ["ξ=�", "x=√4", "‖f", "x²^3", "x=\\input{A}"]) {
  const [f] = checked([glyph(s, 202)]);
  assert.equal(f.confidence, "low");
  assert(!f.tex.includes("\\input"));
  assert(f.reason.length);
}
assert.deepEqual(checked([glyph("An ordinary sentence with 3 figures.", 70)]), []);
assert.deepEqual(checked([]), []);
assert(extract(Array(24001).fill(glyph("", 1)), {}, opts).clipped);
console.log(
  "PASS layout: inline and display, scripts, styles, mixed-size limits, footnotes vs stars, context, uncertainty, source stability and KaTeX",
);
