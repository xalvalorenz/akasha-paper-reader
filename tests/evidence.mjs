import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
const code = await readFile(new URL("../ui/evidence.js", import.meta.url));
const {
  locateEvidence: loc,
  citationInfo: link,
  stepFields,
} = await import("data:text/javascript;base64," + code.toString("base64"));
const p = { pages: ["测试用的定理需要 x² ≥ y。", ""] },
  t = { basis: "原文", page: 1, quote: "测试用的定理\n需要x²≥y。" };
assert.equal(loc(p, t).hit, true);
for (const bad of [
  { page: 2 },
  { page: 3 },
  { page: 0 },
  { quote: "" },
  { quote: "测试用的" },
  { quote: t.quote.replace("²", "2") },
  { quote: t.quote.replace("≥", "≤") },
]) {
  const r = loc(p, { ...t, ...bad });
  assert.equal(r.hit, false);
  assert.ok(r.label.includes("待核验"));
}
assert.equal(loc(p, { ...t, basis: "推测" }).label, "推断或设想");
assert.ok(stepFields({}, 0)[2][1].includes("待核验"));
const target = { id: "x", title: "一篇合成的教学手记" },
  src = { id: "y", hits: { x: true } },
  l = { quote: "参见《一篇合成的教学手记》", verified: true };
assert.equal(link(l, src, target).sourced, true);
assert.equal(link(l, {}, target).sourced, false);
assert.equal(link({ ...l, quote: "任意引用" }, src, target).sourced, false);
console.log("PASS evidence, formulas, step gaps, reference provenance");
assert.equal(loc({ ...p, mode: "plan" }, { ...t, basis: "推测" }).label, "模型推断");
