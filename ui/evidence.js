// Only whitespace is ignored. Superscripts, minus signs and letter case matter.
const compact = (s) => String(s || "").replace(/\s/gu, "");
export function locateEvidence(p, item) {
  const quote = compact(item.quote),
    page = item.page;
  const check = Number.isInteger(page) && page >= 1 && page <= p.pages.length;
  const result = { page: check ? page : 0, hit: false, message: "" };
  if (!check) result.message = "没有有效页码";
  else if (!quote) result.message = "只有位置提示，未提供原句";
  else if ([...quote].length < 8) result.message = "原句少于 8 个非空白字符";
  else if (!p.pages[page - 1].trim()) result.message = "该页无提取文字";
  else if (!compact(p.pages[page - 1]).includes(quote)) result.message = "指定位置未找到引文";
  else {
    result.hit = true;
    result.message = "原句命中 · 需核对解释";
  }
  const inferred = p.mode === "plan" ? "模型推断" : "推断或设想";
  result.label =
    item.basis === "原文"
      ? result.hit
        ? "原文线索"
        : "待核验 · 声称原文"
      : { 推导: p.mode === "plan" ? "模型推导 · 待核验" : "补充推导", 推测: inferred, 待核对: "待核验" }[item.basis] || "待核验";
  return result;
}
export function citationInfo(l, source, target) {
  const title = compact(target.title),
    quote = compact(l.quote);
  // Source hits come from the local service, never from imported JSON.
  const direct = !!source.hits?.[target.id] && [...title].length >= 6 && quote.includes(title);
  return {
    sourced: direct,
    sourceID: source.id,
    status: direct
      ? "原文提及题名 · 关系待核验"
      : source.hits?.[target.id]
        ? "有原句，目标待核验"
        : "未核验建议",
  };
}
export function stepFields(t, j) {
  return [
    ["条目 " + (j + 1), t.step || "待拆解"],
    ["使用的假设", t.assumption || "待核验，原记录未逐项说明。"],
    ["关键推理", t.reason || "待核验，请按原文逐行核对。"],
    ["不确定性", t.uncertainty || "未提供核验说明，不能据此判定证明完整。"],
  ];
}
export const prompts = [
  "先用一句话说清作者想解决什么，旧办法卡在哪里？",
  "为什么能想到这个办法？找出作者自己提到的启发。",
  "弄清每个符号代表什么，再找方法的第一步。",
  "把定理拆成条件和结论，检查每步推理依赖了哪个条件。",
  "结论在哪些条件下成立？常数是否随维数变化？",
  "作者留下什么问题？把自己的猜想单独记下。",
  "哪一句提到别的论文？核对题名、引用方向和适用条件。",
];
