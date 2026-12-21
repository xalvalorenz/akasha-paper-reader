// Offline PDF reader. Both the worker and all auxiliary fonts / maps are local.
const assets = (path) => new URL("./vendor/pdfjs/" + path, import.meta.url).href;
const MiB = 1024 * 1024;
const encoder = new TextEncoder();
let library;

class PDFError extends Error {}

async function pdfLibrary() {
  if (!library) {
    library = import("./vendor/pdfjs/pdf.min.mjs")
      .then((pdf) => {
        pdf.GlobalWorkerOptions.workerSrc = assets("pdf.worker.min.mjs");
        return pdf;
      })
      .catch(() => {
        library = null;
        throw new PDFError("无法加载本地 PDF 阅读器。请更新系统中的 Safari 组件，确认应用文件完整后重开。");
      });
  }
  return library;
}

function checkSize(n) {
  if (!n) throw new PDFError("PDF 是空文件。");
  if (n > 32 * MiB) throw new PDFError("PDF 超过 32 MiB，请拆分或压缩后再导入。");
}

async function openDocument(data, inspectLayout = false) {
  const pdf = await pdfLibrary();
  const task = pdf.getDocument({
    data,
    cMapUrl: assets("cmaps/"),
    cMapPacked: true,
    standardFontDataUrl: assets("standard_fonts/"),
    iccUrl: assets("iccs/"),
    wasmUrl: assets("wasm/"),
    useWorkerFetch: true,
    isEvalSupported: false, // Defensive for readers that support the older option.
    enableXfa: false,
    fontExtraProperties: inspectLayout,
    maxImageSize: 64 * 1024 * 1024,
    canvasMaxAreaInBytes: 32 * MiB,
    verbosity: pdf.VerbosityLevel.ERRORS,
  });
  try {
    const doc = await task.promise;
    if (doc.numPages > 500) throw new PDFError("PDF 超过 500 页，请按章节拆分后导入。");
    if (!doc.numPages) throw new PDFError("PDF 没有可读取的页面。");
    return { doc, close: () => task.destroy().catch(() => {}) };
  } catch (e) {
    await task.destroy().catch(() => {});
    if (e instanceof PDFError) throw e;
    if (e.name === "PasswordException") {
      throw new PDFError("这份 PDF 需要密码。请先导出可正常阅读的副本，再导入。");
    }
    throw new PDFError("无法打开 PDF。请确认文件格式正确、已下载完整且可以正常阅读。");
  }
}

function metadataField(value) {
  if (Array.isArray(value)) value = value.join(", ");
  if (typeof value !== "string") return "";
  value = value
    .replace(/[\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  return /^(?:untitled|unknown|anonymous|none|undefined|无标题|未命名|Microsoft Word - .*|.*\.(?:pdf|docx?))$/i.test(
    value,
  )
    ? ""
    : Array.from(value.slice(0, 800)).slice(0, 400).join("");
}

async function readText(page, remaining, layout) {
  // Use PDF.js line breaks. Joining every individual item with spaces splits
  // CJK words and mathematical symbols in papers with positioned glyphs.
  const reader = page.streamTextContent().getReader();
  const chunks = [];
  let size = 0;
  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      let part = "";
      Object.assign(layout.styles, value.styles || {});
      if (layout.items.length + value.items.length > 35000) layout.clipped = true;
      if (!layout.clipped) for (const it of value.items) if (typeof it.str === "string") layout.items.push(it);
      for (const item of value.items) {
        if (typeof item.str === "string") part += item.str;
        if (item.hasEOL) part += "\n";
      }
      if (!part) continue;
      size += encoder.encode(part).length;
      if (size > remaining) {
        throw new PDFError("PDF 文字超过 10 MiB，请拆分后导入。");
      }
      chunks.push(part);
    }
    // Map Kangxi-radical glyphs to searchable Han characters. Applying NFKC
    // to all text would erase distinctions such as x² vs x2 or Xᵢ vs Xi.
    return chunks
      .join("")
      .replace(/[\u2f00-\u2fd5]+/g, (s) => s.normalize("NFKC"))
      .replace(/[⻅⻆⻓⻔⻚⻛⻬]/g, (c) => "见角长门页风齐"["⻅⻆⻓⻔⻚⻛⻬".indexOf(c)])
      .replace(/[\u0000-\u0008\u000b-\u001f\u007f]/g, "")
      .replace(/[ \t]+/g, " ")
      .replace(/ *\n */g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();
  } catch (err) {
    // PDF.js requires an Error to release the worker's stream backpressure.
    reader.cancel(err).catch(() => {});
    throw err;
  } finally {
    reader.releaseLock();
  }
}

// These flags describe the drawing commands exposed by PDF.js. They do not
// identify the contents of pictures, the semantics of paths, or OCR quality.
async function visualClues(page) {
  try {
    const { OPS, AnnotationMode } = await pdfLibrary();
    const { fnArray } = await page.getOperatorList({ annotationMode: AnnotationMode.DISABLE });
    const images = new Set([
      OPS.paintImageXObject, OPS.paintImageXObjectRepeat, OPS.paintInlineImageXObject,
      OPS.paintInlineImageXObjectGroup, OPS.paintImageMaskXObject, OPS.paintImageMaskXObjectGroup,
      OPS.paintImageMaskXObjectRepeat,
    ]);
    let mask = 0;
    for (const op of fnArray) {
      if (images.has(op)) mask |= 1;
      if (op === OPS.constructPath || op === OPS.rawFillPath) mask |= 2;
      if (mask === 3) break;
    }
    return mask;
  } catch {
    // A damaged or unsupported graphic must not destroy the text of the page.
    return -1;
  }
}

export async function extractPDF(file, progress = () => {}) {
  checkSize(file.size);
  const { doc, close } = await openDocument(new Uint8Array(await file.arrayBuffer()), true);
  const pages = [], visuals = [], math = [];
  let mathClipped = false, size = 0;
  try {
    const { info, metadata } = await doc.getMetadata().catch(() => ({}));
    const title = metadataField(info?.Title) || metadataField(metadata?.get("dc:title"));
    const authors = metadataField(info?.Author) || metadataField(metadata?.get("dc:creator"));
    let remaining = 10 * MiB;
    for (let i = 1; i <= doc.numPages; i++) {
      let page;
      try {
        page = await doc.getPage(i);
        const layout = {items:[],styles:Object.create(null)};
        const text = await readText(page, remaining, layout);
        // Empty strings are deliberate. Preserve page numbers even in scans.
        pages.push(text);
        visuals.push(await visualClues(page));
        // Fonts become available after getOperatorList. Never persist font objects.
        if (layout.clipped || page.rotate || !window.AkashaLayout || math.length>=6000 || size>6500000) mathClipped=true;
        else try {
          const fonts = Object.create(null);
          for (const {fontName:id} of layout.items) if (id && !(id in fonts))
            fonts[id] = page.commonObjs.has(id) ? page.commonObjs.get(id)?.name || "" : "";
          const {width,height}=page.getViewport({scale:1});
          const entries = window.AkashaLayout.extract(layout.items, layout.styles, {width,height,view:page.view,fonts,text});
          if(entries.clipped || entries.length>200) mathClipped=true;
          for (const f of entries.slice(0,200)) {
            const n = encoder.encode(JSON.stringify(f)).length;
            if(math.length>=6000 || (size+=n)>6500000) {mathClipped=true; break}
            if (!Array.isArray(f.box) || f.box.some(x=>!Number.isFinite(x)) || f.box[2]<=0 || f.box[3]<=0 ||
               f.box[0]<0 || f.box[1]<0 || f.box[0]+f.box[2]>1.00001 || f.box[1]+f.box[3]>1.00001 ||
               f.tex.includes("$") || encoder.encode(f.tex).length>8000 || encoder.encode(f.raw).length>8192 ||
               (f.context||"").length>480 || (f.number||"").length>14 || (f.reason||"").length>250) {
              mathClipped=true;continue;
            }
            if (!f.tex || !f.tex.trim()) { f.confidence="low"; f.tex=""; }
            math.push({...f,page:i});
          }
        } catch { mathClipped=true; }
        remaining -= encoder.encode(text).length;
      } catch (e) {
        if (e instanceof PDFError) throw e;
        throw new PDFError(`第 ${i} 页解析失败，请重新导出 PDF 后再导入。`);
      } finally {
        page?.cleanup();
      }
      progress(i, doc.numPages);
    }
    return { pages, title, authors, visuals, math, mathClipped, mathVersion:2 };
  } finally {
    await close();
  }
}

// Keep one worker and document alive while the active paper is open. PDF.js
// transfers its buffer to the worker, so only pass it a *copy* of caller data.
let current;
function activeDocument(bytes) {
  if (current && current.bytes === bytes) return current;
  checkSize(bytes?.byteLength);
  const previous = current;
  const copy = bytes instanceof Uint8Array ? new Uint8Array(bytes) : new Uint8Array(bytes.slice(0));
  const state = { bytes, ready: openDocument(copy) };
  current = state;
  state.ready.catch(() => {
    if (current === state) current = null;
  });
  if (previous) previous.ready.then((pdf) => pdf.close()).catch(() => {});
  return state;
}

const canvases = new WeakMap();

// width is measured in CSS pixels. Cancel a superseded draw so a slow page
// cannot overwrite a newer page selected by the user on the same canvas.
export async function drawPage(bytes, number, canvas, width) {
  const state = activeDocument(bytes);
  const old = canvases.get(canvas);
  old?.render?.cancel();
  const run = {};
  canvases.set(canvas, run);
  const superseded = () => current !== state || canvases.get(canvas) !== run;
  let page;
  try {
    const { doc } = await state.ready;
    if (superseded()) return;
    if (!Number.isInteger(number) || number < 1 || number > doc.numPages) {
      throw new PDFError("页码超出这份 PDF 的范围。");
    }
    page = await doc.getPage(number);
    if (superseded()) return;
    const base = page.getViewport({ scale: 1 });
    const cssWidth = Number.isFinite(width) && width > 0 ? width : canvas.clientWidth || 700;
    // Bound both area and long edge on high-DPI displays and poster-size PDFs.
    const ratio = Math.min(3, window.devicePixelRatio || 1);
    const scale = Math.min(
      (cssWidth * ratio) / base.width,
      Math.sqrt((12 * MiB) / (base.width * base.height)),
      8192 / Math.max(base.width, base.height),
    );
    const viewport = page.getViewport({ scale });
    canvas.width = Math.max(1, Math.round(viewport.width));
    canvas.height = Math.max(1, Math.round(viewport.height));
    canvas.style.width = cssWidth + "px";
    canvas.style.height = "auto";
    run.render = page.render({ canvas, viewport, background: "#fff" });
    await run.render.promise;
  } catch (e) {
    if (canvases.get(canvas) !== run || (current && current !== state)) return;
    if (e instanceof PDFError) throw e;
    throw new PDFError(`无法渲染第 ${number} 页，请用系统阅读器打开原件。`);
  } finally {
    if (canvases.get(canvas) === run) canvases.delete(canvas);
    page?.cleanup();
  }
}
