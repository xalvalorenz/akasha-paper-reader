// Renders only the local bibliography index. Model suggestions and topic tags
// remain undirected hints in the graph. Raw quotes never become markup.
(() => {
  "use strict";
  const escape = (text) => String(text ?? "").replace(/[&<>"']/g, (s) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[s]);
  const norm = (s) => String(s ?? "").normalize("NFKC").toLowerCase().replace(/\s+/gu, "");
  const labels = { matched: "确定匹配", corrected: "人工纠正", ambiguous: "存在歧义", unmatched: "未匹配", all: "全部" };
  const basis = new Map([["doi", "DOI 一致"], ["arxiv", "arXiv 编号一致"], ["title", "完整题名一致"]]);
  const versions = new Map([
    ["unspecified", "引文未限定版本，请核对本机版本"],
    ["different", "版本不同或本机版本未知，请核对原引用"],
    ["exact", "版本一致"],
  ]);
  const pageSize = 8;
  const button = (act, text, page = "", cls = "") =>
    `<button type="button" data-ref-act="${act}" data-ref-page="${page}" class="${cls}">${escape(text)}</button>`;
  const idLabel = (item) =>
    [item?.arxiv && "arXiv:" + item.arxiv, item?.doi && "DOI " + item.doi].filter(Boolean).join(" · ");
  const choose = (which, choice, text, current) =>
    `<button type="button" data-ref-${which}="${choice}" aria-pressed="${choice === current}">${escape(text)}</button>`;
  const visible = (el) => el?.isConnected && el.closest("#refpanel");

  // Each mount owns its data and click handlers. Discard pending work when the
  // user navigates to another paper or the graph center changes.
  async function render(el, ctx) {
    if (!el) return;
    const { id, library, jump, load, save, notify } = ctx;
    const byID = new Map(library.map((p) => [p.id, p]));
    let rows = [], index = {}, scope = "current", filter = "all", query = "", offset = 0;
    let locked = false, pending = false;
    const title = (pid) => index[pid]?.title || byID.get(pid)?.title || byID.get(pid)?.name || "题名待核对";
    const describe = (pid) => {
      const p = byID.get(pid);
      return [title(pid), idLabel(index[pid]), p?.authors, p?.year, p?.name, pid.slice(0, 8)].filter(Boolean).join(" · ");
    };
    const linkTitle = (pid) =>
      `<button class="rf-doc" type="button" data-do="open:${escape(pid)}" title="${escape(describe(pid))}">${escape(title(pid))}</button>`;
    const accepts = (src, target) => byID.has(target) && src !== target && byID.get(target)?.mode !== "sample";
    const pageOK = (src, page) => Number.isSafeInteger(page) && page > 0 && page <= byID.get(src)?.count;
    const positions = (src, entry, mention = false) => {
      const page = entry.page;
      if (!pageOK(src, page)) return '<span class="rf-caution">位置待核对</span>';
      const pdf = /\.pdf$/i.test(byID.get(src)?.name || "");
      const where = "第 " + page + (pdf ? " 页" : " 块");
      let html = button(mention ? "mention-page" : "page", where + (pdf ? "原图" : "原文"), page);
      if (!mention && entry.endPage > page && pageOK(src, entry.endPage))
        html += button("end", "续至第 " + entry.endPage + (pdf ? " 页" : " 块"), entry.endPage);
      if (entry.quote)
        html += button(mention ? "mention" : "quote", mention ? "高亮提及" : "高亮引文", page);
      return html;
    };

    function makeRow(src, r) {
      const correction = r.correction || {};
      const manual = correction.action === "link" || correction.action === "ignore";
      const requested = manual ? (correction.action === "link" ? correction.targetID : "") : r.targetID;
      const valid = accepts(src, requested) && pageOK(src,r.page) && Boolean(r.raw || r.quote);
      const status = manual ? "corrected" : r.status === "ambiguous" ? "ambiguous" :
        r.status === "matched" && valid && basis.has(r.basis) ? "matched" : "unmatched";
      const target = valid && (status === "matched" || status === "corrected") ? requested : "";
      return { src, r, status, target, order: rows.length };
    }

    function form(item) {
      const { r, src } = item;
      const options = [...new Set([...(r.candidates || []), ...byID.keys()])]
        .filter((pid) => accepts(src, pid))
        .map((pid) => `<option value="${escape(pid)}" ${pid === r.correction?.targetID ? "selected" : ""}>${escape(describe(pid))}</option>`)
        .join("");
      return `<div class="rf-edit">
        <p>对照原图后调整本条匹配。更正仅保存在本机，原文和自动判断保留。可在「全库」的「人工纠正」中恢复。</p>
        <label>这条参考文献指向
          <select class="rf-target"><option value="">请选择库内目标，含同名文献时核对版本与文件名</option>${options}</select>
        </label>
        <label>核对备注（选填）<input type="text" class="rf-note" maxlength="160" value="${escape(r.correction?.note)}"></label>
        <div class="rf-buttons">
          ${button("save", "保存人工指向", "", "primary")}
          ${button("ignore", "忽略此条", "", "outline")}
          ${item.status === "corrected" ? button("reset", "恢复自动判断", "", "outline") : ""}
          ${button("cancel", "取消")}
        </div></div>`;
    }

    function card(item) {
      const { src, target, r, status, order } = item;
      const manual = status === "corrected";
      const text = manual
        ? r.correction.action === "ignore" ? "已忽略" : target ? "人工指定" : "人工目标已失效"
        : status === "matched" ? basis.get(r.basis) : labels[status];
      const cited = target ? `<div class="rf-edge" aria-label="指向被引文献"><span>${manual ? "人工关联" : "引用"}</span>
        <svg width="68" height="14" viewBox="0 0 68 14" aria-hidden="true">
          <path d="M1 7H65M58 1L65 7L58 13" stroke="currentColor" fill="none" stroke-width="1.6"/>
        </svg></div>
        <div class="rf-node"><small>被引文献${manual ? " · 人工指定" : ""}</small>
        ${linkTitle(target)}<span>${escape(idLabel(index[target]))}</span></div>` : "";
      const candidates = status === "ambiguous" && r.candidates?.length
        ? `<details class="rf-choices"><summary>可能的目标 · ${r.candidates.length}</summary>${
            r.candidates.filter((pid) => accepts(src, pid)).map((pid) =>
              `<button type="button" data-do="open:${escape(pid)}">${escape(describe(pid))}</button>`).join("")
          }</details>` : "";
      const mentions = (r.mentions || []).filter((m) => pageOK(src, m.page));
      return `<article class="rf-card" data-ref-source="${escape(src)}" data-ref-key="${escape(r.key)}"
            data-ref-status="${status}" data-ref-target="${escape(target)}" data-ref-index="${order}">
        <div class="rf-head">
          <b>${escape(r.label || "未编号")}</b><span class="rf-state">${escape(text)}</span>
          ${src !== id && target === id ? "<span>引用当前论文</span>" : ""}
          <span class="push"></span>${button("correct", "纠正匹配", "", "outline")}
        </div>
        <div class="rf-flow${target ? "" : " rf-single"}">
          <div class="rf-node"><small>引用来源</small>${linkTitle(src)}<span>${escape(idLabel(index[src]))}</span></div>
          ${cited}
        </div>
        <div class="rf-facts">
          ${r.title && !target ? `<strong>${escape(r.title)}</strong>` : ""}
          ${idLabel(r) ? `<span>引文标识　${escape(idLabel(r))}</span>` : ""}
          ${r.reason ? `<span>${manual ? "原自动判断　" : ""}${escape(r.reason)}</span>` : ""}
          ${!manual && target && versions.has(r.version) ? `<span class="${r.version !== "exact" ? "rf-caution" : ""}">${versions.get(r.version)}</span>` : ""}
          ${manual && r.correction?.note ? `<span>人工备注　${escape(r.correction.note)}</span>` : ""}
        </div>
        ${candidates}
        <blockquote class="rf-quote">${escape(r.raw || r.quote || "原文摘录缺失，需对照原页")}</blockquote>
        <div class="rf-buttons">${positions(src, r)}</div>
        ${mentions.length ? `<div class="rf-mentions"><small>正文提及该编号 · 仅作定位线索</small>
          ${mentions.map((m, i) => `<div class="rf-mention" data-mention="${i}">
            <span>${escape(m.quote)}</span><div class="rf-buttons">${positions(src, m, true)}</div>
          </div>`).join("")}</div>` : ""}
        <div class="rf-slot"></div>
      </article>`;
    }

    function update() {
      const q = norm(query);
      const matching = rows.filter(({ src, r, target }) => {
        if (scope !== "all" && src !== id && target !== id) return false;
        return !q || norm([r.label,r.raw,r.title,r.doi,r.arxiv,title(src),idLabel(index[src]),
          target && title(target),idLabel(index[target])].join(" ")).includes(q);
      });
      const counts = { matched: 0, ambiguous: 0, corrected: 0, unmatched: 0, all: matching.length };
      for (const item of matching) counts[item.status]++;
      const items = matching.filter((row) => filter === "all" || row.status === filter);
      const pageStart = Math.max(0, Math.floor((items.length - 1) / pageSize) * pageSize);
      offset = Math.max(0, Math.min(offset, pageStart));
      const slice = items.slice(offset, offset + pageSize);
      el.querySelector(".rf-stats").innerHTML = Object.keys(labels).map((k) =>
        choose("filter", k, labels[k] + " " + counts[k], filter)).join("");
      el.querySelector(".rf-scope").innerHTML =
        choose("scope", "current", "当前论文", scope) + choose("scope", "all", "全库", scope);
      const clipped = scope === "all" ? Object.values(index).some((a) => a?.truncated) : index[id]?.truncated;
      const intro = scope === "all" ? "全库参考文献" :
        "当前论文列出 " + matching.filter((x) => x.src === id).length + " 条 · 被库内其他论文引用或人工关联 " +
          matching.filter((x) => x.target === id).length + " 次";
      el.querySelector(".rf-count").textContent = (query ? "筛选后 · " : "") + intro +
        (clipped ? " · 部分文献过长，索引未覆盖全文" : "");
      const list = el.querySelector(".rf-list");
      list.innerHTML = slice.map(card).join("") ||
        `<p class="rf-empty">${!matching.length && !q
          ? "尚未提取到可展示的文献条目。扫描页、特殊排版或缺少参考文献标题都可能影响识别。"
          : "当前筛选下没有条目。"}</p>`;
      list.scrollTop = 0;
      el.querySelector(".rf-nav").innerHTML = items.length > pageSize
        ? (offset > 0 ? button("prev", "上一组", "", "outline") : "") +
          `<span>${offset+1}–${offset+slice.length} / ${items.length}</span>` +
          (offset < pageStart ? button("next", "下一组", "", "outline") : "")
        : "";
    }

    async function refresh() {
      pending = true;
      let result;
      try { result = await load(); }
      catch {
        if (visible(el)) el.innerHTML = '<p class="rf-empty">本机参考文献索引暂不可用，已有论文和笔记未改动。请核对是否使用完整版。</p>';
        return;
      } finally { pending = false; }
      if (!visible(el)) return;
      index = result?.index || {};
      rows = [];
      for (const [src, refs] of Object.entries(result?.matches || {})) {
        if (!byID.has(src) || byID.get(src).mode === "sample" || !Array.isArray(refs)) continue;
        for (const r of refs) rows.push(makeRow(src, r));
      }
      // Keep edges first without mutating the stored order of the bibliography.
      const ranks = { matched: 0, corrected: 1, ambiguous: 2, unmatched: 3 };
      rows.sort((a,b) => ranks[a.status] - ranks[b.status] || a.order - b.order);
      rows.forEach((row,i) => {row.order=i;});
      el.innerHTML = `<section class="rf-root" aria-label="参考文献引用网络">
        <div class="rf-title"><h3>参考文献 · 引用方向</h3><div class="rf-scope"></div></div>
        <p class="hint">从列出条目的论文指向库内匹配的文献。编号和题名帮助定位出处，不能据此判断推理成立。歧义与未匹配项不连线。</p>
        <div class="rf-tools"><div class="rf-stats"></div>
          <input type="search" aria-label="在参考文献中查找" placeholder="编号、题名、DOI 或 arXiv" value="${escape(query)}" maxlength="200"></div>
        <div class="rf-count" role="status"></div>
        <div class="rf-list"></div><div class="rf-nav"></div></section>`;
      update();
    }

    async function act(e) {
      const t = e.target.closest("button");
      if (!t || !el.contains(t) || locked || pending || t.hasAttribute("data-do")) return;
      const {refScope,refFilter,refAct:action} = t.dataset;
      if (refScope || refFilter) {
        if (refScope) scope = refScope;
        if (refFilter) filter = refFilter;
        offset = 0;
        update();
        return;
      }
      if (action === "prev" || action === "next") {
        offset += action === "prev" ? -pageSize : pageSize;
        update();
        el.querySelector(".rf-tools").scrollIntoView({block:"nearest"});
        return;
      }
      const article = t.closest("[data-ref-index]");
      if (!article) return;
      const item = rows[+article.dataset.refIndex];
      const {src,r}=item;
      if (["page","quote","end","mention","mention-page"].includes(action)) {
        const pg = Number(t.dataset.refPage);
        if (!pageOK(src,pg)) throw Error("位置无效，未跳转。");
        const quote = action === "mention"
          ? (r.mentions || []).filter((m) => pageOK(src,m.page))[+t.closest("[data-mention]").dataset.mention]?.quote
          : action === "quote" ? r.quote : "";
        return jump(src, pg, quote || "");
      }
      const slot = article.querySelector(".rf-slot");
      if (action === "correct") {
        if (!slot.childElementCount) slot.innerHTML = form(item);
        slot.querySelector("select").focus();
        return;
      }
      if (action === "cancel") {
        slot.replaceChildren();
        article.querySelector('[data-ref-act="correct"]').focus();
        return;
      }
      if (!["ignore","save","reset"].includes(action)) return;
      const targetID = action === "save" ? slot.querySelector(".rf-target").value : "";
      if (action === "save" && !accepts(src, targetID)) throw Error("请先选择一篇库内目标论文。");
      const change = {action:action === "save" ? "link" : action, targetID,
        note:action === "reset" ? "" : slot.querySelector(".rf-note").value.trim()};
      locked = true;
      t.disabled = true;
      try {
        await save(src, r.key, change);
        if (visible(el)) {
          if (src !== id && scope === "current") scope = "all";
          filter = "all";
          offset = 0;
          notify(action === "reset" ? "已恢复本条的自动判断。" : "已在本机保存纠正，可在「人工纠正」中复核。");
          await refresh();
        }
      } finally {locked = false; t.disabled = false;}
    }

    el.onclick = (e) => act(e).catch((err) => notify(err?.message || "本机操作未完成。", true));
    el.oninput = (e) => {
      if (e.target.matches('.rf-tools input') && !locked && !pending) {
        query = e.target.value;
        offset = 0;
        update();
      }
    };
    el.innerHTML = '<p class="hint" role="status">正在读取本机参考文献索引…</p>';
    return refresh();
  }

  window.AkashaRefs = Object.freeze({ render });
})();
