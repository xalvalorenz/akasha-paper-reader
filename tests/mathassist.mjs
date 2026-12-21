// Only fake UI events and in-memory transport. No paper, browser, host or user account.
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { readFile } from "node:fs/promises";
import vm from "node:vm";
import "../ui/mathtext.js";

const require = createRequire(import.meta.url);
const katex = require("../ui/vendor/katex/katex.min.js");
const js = await readFile(new URL("../ui/mathassist.js", import.meta.url), "utf8");

const modal = {
  open: false,
  fields: new Map(),
  querySelector(selector) { return this.fields.get(selector); },
  close() { this.open = false; this.fields.clear(); },
};
const window = { katex, AkashaMath: globalThis.AkashaMath };
const document = { querySelector(selector) { assert.equal(selector, "#modal"); return modal; } };
vm.runInNewContext(js, { window, document, TextEncoder });
const { prepare, decode, start } = window.AkashaAssist;
const paper = {
  id: "test", revision: 4,
  data: { title: "LOCAL_TITLE" }, note: "LOCAL_NOTE", chat: ["LOCAL_CHAT"],
  pages: ["PRIVATE_FIRST", "TEXT_TWO", "", "PRIVATE_LAST"],
  math: [
    { page: 1, tex: "OTHER_PAGE" },
    { page: 2, tex: "u^2", raw: "u2", box: [.2,.3,.45,.1], edit: "PRIVATE_EDIT", proposal: "PRIVATE_MODEL", context: "PRIVATE_CONTEXT" },
    { page: 2, tex: "v", confidence: "low" },

    { page: 4, tex: "OFF_PAGE" },
  ],
};
const request = prepare(paper, 2, 3);
assert.match(request.prompt, /TEXT_TWO/);
const revised = prepare({ ...paper, math: [...paper.math,
  { page: 3, raw: "", tex: "", proposal: "MODEL_PAGE_SUGGESTION" }] },3,3);
assert.doesNotMatch(revised.prompt, /MODEL_PAGE_SUGGESTION/);
assert.equal(revised.pages[0].targets[0].index,paper.math.length);
assert.equal(revised.pages[0].targets[0].wholePage,true);
assert.match(request.prompt, /u\^2/);
assert.doesNotMatch(request.prompt, /LOCAL_|PRIVATE_|OFF_PAGE|OTHER_PAGE|MODEL_PAGE|ACCOUNT|MODEL_NAME/);
assert.deepEqual(JSON.parse(request.prompt.split("\n").at(-1)).pages.flatMap((x) =>
  x.targets.map((t) => [t.index, t.page])), [[1,2],[2,2],[-1,3]]);
for (const [from,to] of [[0,1],[3,2],[1,4],[1.5,2],[2,5],[1,NaN]]) assert.throws(() => prepare(paper, from, to));
assert.throws(() => prepare({pages:["x".repeat(2100000)]},1,1));
assert.throws(() => prepare({pages:["x"],math:Array(241).fill({page:1})},1,1));
console.log("PASS page range, scan fallback, candidate count, prompt size and private data exclusions");

const first = {index:1,page:2,tex:"u^{2}",uncertain:false};
const second = {index:2,page:2,tex:"",uncertain:true};
const scan = {index:-1,page:3,tex:String.raw`\lVert f\rVert_{\mathcal B}\leq 2\gamma(f)+2\lVert\nabla f(0)\rVert_1+2|f(0)|`,uncertain:false};
const json = (formulas) => JSON.stringify({ formulas });
const good = json([scan,second,first]);
assert.deepEqual(JSON.parse(JSON.stringify(decode(good,request))), [first,second,scan].map(({index,page,tex}) => ({index,page,tex})));
const missing = json([first,second]);
const repeated = json([first,first,scan]);
const invalids = [
  "", "[]", "{}", "PRIVATE-ERROR-CANARY", good + good, good.slice(0,-2), missing, repeated,
  good.replace('"index":1','"index":3,"index":1'),
  good.replace('"uncertain":false','"uncertain":true,"uncertain":false'),
  json([first,second,{...scan,page:4}]), json([first,second,{...scan,index:1}]),
  ...[{page:4},{index:2.4},{index:"1"},{index:0},{uncertain:"false"},{uncertain:true},
      {tex:7},{tex:""},{unknown:1},{tex:"$x$"},{tex:"x".repeat(2001)},
      {tex:"<script>alert(1)</script>"},{tex:"\\href{https://example.invalid/}{x}"},{tex:"\\def\\a{1}\\a"},
      {tex:"\\includegraphics{url}"},{tex:"\\badcommand{x}"},{tex:"u^{"}].map((override) =>
    json([{...first,...override},second,scan])),
];
for (const bad of invalids) {
  assert.throws(() => decode(bad,request), (e) => !e.message.includes("PRIVATE-ERROR-CANARY"));
}
console.log("PASS KaTeX, reordered response, uncertainty and", invalids.length, "invalid/unsafe/truncated results");

function pop(title, body, footer) {
  modal.open = true;
  modal.title = title;
  modal.body = body;
  modal.fields = new Map([[".err",{}]]);
  for (const match of (body+footer).matchAll(/id="(ma\w+)"(?: value="(\d+)")?/g))
    modal.fields.set("#"+match[1],{ value: match[2] });
}
const field = (s) => modal.querySelector("#ma"+s);
const click = async (s) => {
  const button = field(s);
  assert.ok(button, s);
  await button.onclick();
};
const runs = [], saves = [], notices = [];
let response = good, ready = true;
const ctx = {
  paper, page:2, account:"ACCOUNT", model:"MODEL_NAME", ready:()=>ready,
  run:async (...args)=>{ runs.push(args); return response; },
  save:async (values)=>{ saves.push(JSON.parse(JSON.stringify(values))); },
  btn:()=>"", pop, notify:(msg)=>notices.push(msg), esc:(s)=>String(s).replaceAll("<","&lt;"),
};
async function showPreview() {
  start(ctx);
  assert.equal(field("From").value,"2");
  assert.equal(field("To").value,"2");
  field("To").value = "3";
  await click("Preview");
  assert.match(modal.body,/MODEL_NAME/);
  assert.match(modal.body,/ACCOUNT/);
  assert.match(modal.body,/第 2、3 页，共 2 张/);
  assert.ok(modal.body.includes(request.prompt));
}
await showPreview();
const stale = field("Send");
await click("Back");
await stale.onclick();
assert.equal(runs.length,0);
await showPreview();
ready = false;
await click("Send");
assert.equal(runs.length,0);
ready = true;
await showPreview();
const send = field("Send");
await Promise.all([send.onclick(),send.onclick()]);
assert.deepEqual(runs, [[2,3,request.prompt]]);
assert.equal(saves.length,0);
assert.match(modal.body,/模型建议仍待核验/);
const discarded = field("Save");
modal.close();
await discarded.onclick();
assert.equal(saves.length,0);
await showPreview();
await click("Send");
paper.revision++;
await click("Save");
assert.equal(saves.length,0);
for (const bad of [null,good.slice(0,-1),missing,repeated]) {
  response = bad;
  await showPreview();
  const count = runs.length;
  await click("Send");
  assert.equal(runs.length, count+1);
  assert.ok(!field("Save"));
  assert.equal(saves.length,0);
}
response = good;
await showPreview();
await click("Send");
const save = field("Save");
await Promise.all([save.onclick(),save.onclick()]);
assert.deepEqual(saves,[[first,scan].map(({index,page,tex})=>({index,page,tex}))]);
assert.ok(!modal.open);
assert.ok(notices.at(-1).includes("2 条模型建议"));
console.log("PASS mock UI preview, double-click, cancel, stale revision, incomplete response, explicit second confirmation");
