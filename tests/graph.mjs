// No browser or service. Synthetic rows exercise the same derived graph as app.js.
// PDF parsing, matching and persistence are covered independently.
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
const code = await readFile(new URL("../ui/graph.js", import.meta.url));
const { referenceRows, graphPeers, endpoints, hubPosition, peerPosition } =
  await import("data:text/javascript;base64," + code.toString("base64"));
const a = {id:"a", name:"a.pdf", title:"Source A", count:7};
const b = {id:"b", name:"b.pdf", title:"Target B", count:2};
const c = {id:"c", name:"c.txt", title:"Target B", count:1};
const d = {id:"d", mode:"sample", title:"Example", count:1};
const lib = [a,b,c,d];
const ab = {src:"a", dst:"b", page:7, quote:"[42] Synthetic\nreference", label:"[42]",
  basis:"arxiv", version:"unspecified", targetArxiv:"2302.12345v4", manual:false};
const ba = {...ab, src:"b", dst:"a", page:1, label:"[7]", basis:"doi",
  targetArxiv:"2201.12345v2", version:"different"};
function rows(center, ...items) {
  center.edges = items;
  return referenceRows(center, lib);
}
const hint = r => ({r, sourced:true, status:"原文提及题名 · 关系待核验"});
assert.equal(rows(a, ab).length,1);
assert.deepEqual(rows(a,ab),rows(b,ab));
const refs = rows(b,ab);
assert.match(refs[0].basis, /arXiv.*引文未限定版本/);
assert.match(refs[0].target, /2302.12345v4/);
assert.equal(refs[0].where, "来源第 7 页");
assert.equal(refs[0].quote, ab.quote);
assert.equal(refs[0].src, a.id);
assert.equal(refs[0].dst, b.id);
assert.match(rows(a, ba)[0].basis, /DOI.*版本不同/);
assert.match(rows(a, {...ab, version:"exact"})[0].basis, /版本一致/);
const manual = rows(a, {...ab,manual:true})[0];
assert.equal(manual.kind, "manual");
assert.doesNotMatch(manual.basis, /arXiv|未限定|一致/);
assert.match(manual.basis, /人工/);
assert.match(rows(a, {...ab,basis:"title",version:""})[0].basis, /完整题名一致/);
for (const bad of [{page:8},{page:0},{page:2.5},{dst:"missing"},{dst:"d"},
   {status:"unmatched"},{status:"ambiguous"},{dst:"a"},{basis:"similar"},{quote:"\n"},
   {src:"b",dst:"c",page:1}]) assert.deepEqual(rows(a,{...ab,...bad}),[]);
const hints = [hint(b),hint(c)];
const unresolved = graphPeers(a,lib,rows(a,{...ab,status:"ambiguous"}),hints);
assert.equal(unresolved.length, 2);
assert(unresolved.every(p=>p.hint && !p.routes.length));
const peers = graphPeers(a,lib,rows(a,ab),hints);
assert.equal(peers.length, 2);
assert.equal(peers[0].r.id, b.id);
assert(!peers[0].hint);
assert.equal(peers[0].routes.length,1);
assert.equal(peers[1].r.id, c.id); // Duplicate title cannot create a citation.
assert(peers[1].hint && !peers[1].routes.length);
const repeated = {...ab, label:"[41]", page:6}, override = {...ab, manual:true, page:1};
const combined = rows(a,ba,repeated,ab,override);
assert.deepEqual(combined, rows(b,ab,override,repeated,ba));
const mixed = graphPeers(a,lib,combined,[])[0];
assert.equal(mixed.refs.length,4);
assert.equal(mixed.routes.length,3);
assert.deepEqual(mixed.routes.map(x=>[x.src,x.dst,x.kind]),
  [["a","b","matched"],["b","a","matched"],["a","b","manual"]]);

// Confirm an arrow tip clears the target card, a flipped view swaps the
// endpoints, and parallel routes have distinct tracks in all eight slots.
for (let i=0;i<8;i++) {
  const pos = peerPosition(i), tracks = new Set();
  for (let j=0;j<4;j++) {
    const [x1,y1,x2,y2] = endpoints(pos, false, j, 4);
    assert.deepEqual(endpoints(pos,true,j,4), [x2,y2,x1,y1]);
    assert(Math.abs(x1-hubPosition[0]) > 94 || Math.abs(y1-hubPosition[1]) > 34);
    assert(Math.abs(x2-pos[0]) > 94 || Math.abs(y2-pos[1]) > 34);
    assert(Math.hypot(x2-pos[0],y2-pos[1]) < Math.hypot(x1-pos[0],y1-pos[1]));
    assert(Math.hypot(x2-x1,y2-y1) > 24);
    tracks.add([x1,y1,x2,y2].join());
  }
  assert.equal(tracks.size,4);
}
console.log("PASS citation-only arrows, provenance, versions, stale edges, hint suppression, reverse and parallel tracks");
