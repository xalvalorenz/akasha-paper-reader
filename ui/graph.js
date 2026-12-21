// Only the local bibliography index supplies endpoints. A model's statement,
// an exact quote hit, and a topical tag cannot upgrade a hint to a citation.
const methods = new Map([
  ["doi", "DOI 一致"], ["arxiv", "arXiv 主号一致"], ["title", "完整题名一致，请核对作者与版本"],
]);
const versions = new Map([
  ["unspecified", "引文未限定版本，请核对本机版本"],
  ["different", "版本不同或本机版本未知，请核对原文"],
  ["exact", "版本一致"],
]);
export function referenceRows(p, library) {
  const docs = new Map(library.map(r => [r.id, r]));
  const rows = [];
  for (const e of docs.get(p?.id)?.edges || []) {
    const src = docs.get(e.src), dst = docs.get(e.dst);
    if (!src || !dst || src === dst || src.mode === "sample" || dst.mode === "sample" ||
        (src.id !== p.id && dst.id !== p.id) ||
        !Number.isSafeInteger(e.page) || e.page < 1 || !(e.page <= src.count) ||
        typeof e.quote !== "string" || !e.quote.trim()) continue;
    const manual = e.manual === true;
    if (!manual && (!methods.has(e.basis) || (e.status && e.status !== "matched"))) continue;
    const pdf = /\.pdf$/i.test(src.name);
    // A manual correction can change the target. The old automatic decision
    // and its comparison of versions no longer describe that relationship.
    const basis = manual ? "人工指向，请核对出处及版本" :
      [methods.get(e.basis), versions.get(e.version)].filter(Boolean).join(" · ");
    const target = [e.targetArxiv && "arXiv:" + e.targetArxiv, e.targetDOI && "DOI " + e.targetDOI]
      .filter(Boolean).join(" · ");
    rows.push({
      src: src.id, dst: dst.id, manual, kind: manual ? "manual" : "matched",
      from: src.title || src.name, to: dst.title || dst.name, pdf, basis, target,
      label: e.label || "未编号", page: e.page, quote: e.quote,
      where: "来源第 " + e.page + (pdf ? " 页" : " 块"),
    });
  }
  // Init responses can arrive in a different order after a local save.
  rows.sort((a, b) => Number(a.manual) - Number(b.manual) || a.src.localeCompare(b.src) ||
    a.dst.localeCompare(b.dst) || a.page - b.page || a.label.localeCompare(b.label) ||
    a.quote.localeCompare(b.quote));
  rows.forEach((row, i) => {row.index = i;});
  return rows;
}

// A pair has one node, but may have references in either or both directions.
// Retain every distinct reference card even when the routes share an arrow.
export function graphPeers(center, library, rows, hints) {
  const docs = new Map(library.map(r => [r.id, r]));
  const peers = new Map();
  for (const e of rows) {
    const id = e.src === center.id ? e.dst : e.src;
    if (!peers.has(id)) peers.set(id, {r: docs.get(id), refs: [], routes: []});
    const peer = peers.get(id);
    peer.refs.push(e);
    if (!peer.routes.some(x => x.src === e.src && x.kind === e.kind)) peer.routes.push(e);
  }
  for (const hint of hints) {
    if (!peers.has(hint.r.id)) peers.set(hint.r.id, {r: hint.r, hint, refs: [], routes: []});
  }
  return [...peers.values()];
}

export const hubPosition = [370, 260];
// The surrounding eight slots fit 188 x 68 pt cards without overlaps.
const slots = [[626,260],[114,260],[370,78],[370,442],[626,78],[114,442],[114,78],[626,442]];
export function peerPosition(i) {
  return slots[i];
}

export function endpoints(position, incoming, lane, lanes) {
  // Clip both ends to the visible card boundary. Offset parallel tracks
  // perpendicular to the hub-to-peer axis *before* reversing an inbound edge.
  const [hx, hy] = hubPosition, [x, y] = position;
  const dx = x - hx, dy = y - hy, length = Math.hypot(dx, dy);
  const u = dx / length, v = dy / length;
  const shift = (lane - (lanes - 1) / 2) * 15;
  const ox = -v * shift, oy = u * shift;
  const limit = (extent, offset, speed) => speed ?
    (extent - Math.sign(speed) * offset) / Math.abs(speed) : Infinity;
  const clip = (cx, cy, a, b) => {
    const dist = Math.min(limit(94, ox, a), limit(34, oy, b)) + 4;
    return [cx + ox + a * dist, cy + oy + b * dist];
  };
  const left = clip(hx, hy, u, v), right = clip(x, y, -u, -v);
  return incoming ? [...right, ...left] : [...left, ...right];
}
