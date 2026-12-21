// Pure local diagnostics. Nothing in these helpers reads a file or sends text.
// Visual masks produced by pdf.js are per physical page, never printed labels.
function inspectPage(text, index, flag) {
  const known = Number.isInteger(flag) && flag >= 0 && flag <= 3;
  const raster = known && !!(flag & 1),
    vector = known && !!(flag & 2);
  let chars = 0,
    suspicious = 0;
  for (const ch of text) {
    if (/\s/u.test(ch)) continue;
    chars++;
    const code = ch.codePointAt(0);
    if (
      (code >= 0xfffd && code <= 0xffff) ||
      (code >= 0xe000 && code <= 0xf8ff) ||
      (code >= 0xf0000 && code <= 0x10fffd)
    )
      suspicious++;
  }
  const sparse = chars > 0 && chars < 45;
  const math =
    /[∫∑∂⊗≈≥≤∞∏∥∇√∀∃∈²³]|\\(?:frac|sum|int|begin\{equation)|[\p{L}\d)]\s*[=^_]\s*[\p{L}\d(+-]/u.test(text);
  const table =
    /(?:\btab(?:le)?\.?|表)\s*(?:[\d一二三四五六七八九十]|[IVX]+\b)|\\begin\{tabular|(?:^|\n)\s*\|[^\n|]+\|[^\n|]+\|/iu.test(
      text,
    );
  const figure = /(?:\bfig(?:ure)?\.?|图)\s*(?:[\d一二三四五六七八九十]|[IVX]+\b)/iu.test(text);
  const clues = [];
  if (!chars) clues.push(raster ? "无文字，含图片，疑似扫描" : "未提取到文字");
  if (sparse) clues.push("文字少");
  if (suspicious) clues.push(`替换或私用字符 ${suspicious} 个，可能乱码`);
  if (raster && chars) clues.push("图片");
  if (vector) clues.push("矢量路径");
  if (!known) clues.push("图形未检测");
  if (figure) clues.push("图号线索");
  if (table) clues.push("表格线索");
  if (math) clues.push("公式线索");
  return { page: index + 1, chars, sparse, suspicious, known, raster, vector, math, table, figure, clues };
}

export function diagnose(paper) {
  const rows = paper.pages.map((s, i) => inspectPage(s, i, paper.visuals?.[i]));
  const count = (key) => rows.filter((r) => r[key]).length;
  const total = rows.length,
    withText = count("chars"),
    sparse = count("sparse");
  const raster = count("raster"),
    vector = count("vector"),
    suspicious = count("suspicious");
  const unknown = total - count("known");
  const isImageOnly = total > 0 && !withText && raster === total;
  const summary = isImageOnly
    ? "每页都含图片，未提取到文字，疑似扫描件"
    : !withText
      ? "全篇未提取到文字，请查看原件"
      : [
          `${withText}/${total} 页有文字`,
          withText < total && `${total - withText} 页无文字`,
          sparse && `${sparse} 页文字少`,
          suspicious && `${suspicious} 页可能乱码`,
        ]
          .filter(Boolean)
          .join(" · ");
  return {
    rows,
    summary,
    total,
    withText,
    sparse,
    suspicious,
    raster,
    vector,
    unknown,
    isImageOnly,
    math: count("math"),
    table: count("table"),
    figure: count("figure"),
  };
}

// Return constants and calculated counts only. Never put PDF-supplied strings in HTML.
export function diagnosticsHTML(paper) {
  if (!/\.pdf$/i.test(paper.name)) return "";
  const d = diagnose(paper);
  const review = d.withText < d.total || d.sparse || d.suspicious;
  return `<details class="pdfcheck${review ? " pdfcheck-review" : ""}">
    <summary><strong>提取检查</strong>　${d.summary}</summary>
    <div class="pdfcheck-body">
      <p>${review ? "先点下方页码，对照原件和提取文字。没有文字的页不会进入纯文字精读。可先在本机做 OCR，再导入带文字层的副本。" : "请抽查原件与提取文字的顺序，尤其是双栏正文和上下标。"}</p>
      <p>${d.unknown === d.total ? "本记录缺少图形检测数据。" : `含图片指令 ${d.raster} 页，矢量路径 ${d.vector} 页。${d.unknown ? `有 ${d.unknown} 页图形未检测。` : ""}`}文字中出现图号线索 ${d.figure} 页、表格线索 ${d.table} 页、公式线索 ${d.math} 页。</p>
      <p>本地不做 OCR，不还原表格单元格、图中数值或公式结构。线索来自图形指令、标题编号和数学符号，可能误判或遗漏。图片可能只是标志，矢量路径也可能只是边框。</p>
      <div class="pdfcheck-list" tabindex="0" aria-label="提取检查逐页明细">
        <table><thead><tr><th>原件页序</th><th>字符数</th><th>核对提示</th></tr></thead>
        <tbody>${d.rows.map((r) => `<tr><td><button type="button" data-do="diag-page:${r.page}">第 ${r.page} 页</button></td><td>${r.chars}</td><td>${r.clues.join(" · ") || "已提取文字"}</td></tr>`).join("")}</tbody></table>
      </div>
      <small>页序从封面算起。字符数不计空白，少于 45 个记为文字少。封面、留白页也可能触发提示。替换字符与私用字符只能提示部分编码问题。</small>
    </div>
  </details>`;
}

const safe = (s) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\n/g, "<br>");

// No approximate or compatibility folding (x² and x2 are different). Locate
// a verbatim quote split across PDF text lines without hiding intervening spaces.
export function markedText(text, quote = "") {
  const q = String(quote || "").replace(/\s/g, "");
  if (!q || !text) return safe(text || "");
  const pos = text.replace(/\s/g, "").indexOf(q);
  if (pos < 0) return safe(text);
  let start = 0,
    end = 0,
    count = 0;
  // String.indexOf and slice both use UTF-16 offsets.
  for (let i = 0; i < text.length; i++) {
    if (/\s/.test(text[i])) continue;
    if (count === pos) start = i;
    if (++count === pos + q.length) {
      end = i + 1;
      break;
    }
  }
  return (
    safe(text.slice(0, start)) + "<mark>" + safe(text.slice(start, end)) + "</mark>" + safe(text.slice(end))
  );
}
