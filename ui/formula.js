// Candidate math and PDF geometry are separate from the stored evidence.
const esc = x => String(x ?? "").replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
export const currentTex = f => f.edit || f.tex || "";
const state = f => f.unresolved ? (f.edit ? "用户修订 · 旧位置待核验" : "旧建议 · 位置待核验") : f.edit ? "用户修订" : f.confidence==="low" ? "低置信 · 待核验" : "本地候选 · 待核验";
export function typeset(tex, display=true) {
  if (!tex || !window.katex || tex.length>8000 || /[\u0000$]/.test(tex)) return "";
  try {
    const html = window.katex.renderToString(tex,{displayMode:display,trust:false,throwOnError:true,strict:"ignore",maxExpand:320,maxSize:12,output:"htmlAndMathml"});
    return window.AkashaMath.layout(tex, html, display);
  }
  catch {return ""}
}
const title = f => (f.context ? f.context+"　" : "")+(f.number ? "式 ("+f.number+")" : f.display?"独立公式":"行内数学");
// Keep historical LaTeX inert in the reader and standalone HTML. An old
// candidate is evidence for comparison, never an alternative current answer.
function historyHTML(f) {
  if (!f.previousTex && !(f.edit && f.tex)) return "";
  return `<details class="math-history"><summary>比较本地候选 · 待核验</summary>
    ${f.edit && f.tex ? `<p>本地候选 · 待核验</p><code data-local-tex>${esc(f.tex)}</code>` : ""}
    ${f.previousTex ? `<p>升级前候选 · 待核验</p><code data-previous-tex>${esc(f.previousTex)}</code>` : ""}
    </details>`;
}
export function formulaPage(p,pg) {
  const all=p.math||[],pages=new Map(), selected=[];
  all.forEach((f,i)=>{
    pages.set(f.page,(pages.get(f.page)||0)+1);
    if (f.page===pg) selected.push([f,i]);
  });
  const low=selected.filter(([f])=>f.confidence==="low"&&!f.edit).length;
  const card=([f,i])=>{
    const tex=currentTex(f),rendered=typeset(tex,f.display);
    return `<article data-eq-number="${esc(f.number)}" data-tex="${esc(tex)}" class="eqcard ${f.confidence==="low"&&!f.edit?"eq-doubt":""}">
      <div class="eqhead"><b>${esc(title(f))}</b><span>${state(f)}</span></div>
      <div class="eqtex">${rendered || "无法可靠排版 · 待核验"}</div>
      ${f.proposal?`<div class="eqalt">图文模型建议 · 待核验 ${typeset(f.proposal,false)||"无法排版"}</div>`:""}
      <div class="eqfoot"><small>${esc(f.reason)}</small>
      <button data-do="eq-go:${i}" data-eq-go class="outline">原图定位</button>
      <button data-do="eq-edit:${i}" data-eq-edit class="outline">核对与修订</button></div>
      ${historyHTML(f)}
      <details><summary>LaTeX 与提取片段</summary><pre>${esc(tex || "待核验")}</pre><pre>${esc(f.raw||"无可核对文字层")}</pre></details></article>`;
  };
  return `<div class="eqwrap"><div class="eqbar"><div><b>公式核对</b><small>全篇 ${all.length} 项 · 本页 ${selected.length} 项 · 低置信 ${low} 项</small></div>
    <div class="push"></div><label>原文页 <select id="mathPage">${p.pages.map((_,i)=>`<option value="${i+1}" ${pg===i+1?"selected":""}>${i+1}　(${pages.get(i+1)||0})</option>`).join("")}</select></label>
    <button class="outline" data-do="eq-source">查看本页</button><button class="primary" data-do="eq-assist">图文复核公式</button></div>
    <p class="hint">按 PDF 字形和位置推定。页码从封面算起，行列、上下标与范数请对照原图。图文复核需要另行确认发送。</p>
    ${p.mathClipped?'<p class="eqnotice">部分字形未解析、页面旋转或超过提取上限。请查看原版，缺失不代表没有公式。</p>':""}
    <details class="eqreading"><summary>查看本页排版摘录 · 候选待核验</summary><p class="hint">本机仅替换与文字层对应的公式。低置信项请回原图，不用此视图代替原文。</p><div class="prose"></div></details>
    ${selected.map(card).join("")||'<div class="eqempty">本页没有可靠的公式候选。扫描图像或字形编码缺失时，本机无法还原，请查看本页原图。</div>'}</div>`;
}
export function addBox(canvas,f) {
  if(!f?.box || !canvas.parentElement || canvas.parentElement.id!=="reader") return;
  const wrapper=document.createElement("div"), mark=document.createElement("div");
  wrapper.className="eqcanvas";
  wrapper.style.width=canvas.style.width;
  canvas.replaceWith(wrapper);
  wrapper.append(canvas,mark);
  mark.className="formula-box";
  const [x,y,w,h]=f.box;
  Object.assign(mark.style,{left:x*100+"%",top:y*100+"%",width:w*100+"%",height:h*100+"%"});
  mark.scrollIntoView({block:"center", inline:"nearest"});
}
const normal=x=>String(x||"").replace(/\s+/g,"").toLowerCase();
export function relatedMath(p,t) {
  if(!t?.page) return [];
  const hit=normal([t.title,t.source,t.body,t.quote].join(" "));
  return (p.math||[]).flatMap((f,i)=>{
    if(f.unresolved||f.page!==t.page)return [];
    const ctx=normal(f.context),raw=normal(f.raw);
    return (raw.length>=4 && hit.includes(raw)) ||
      (f.display && ctx.length>=5 && hit.includes(ctx) && !/\d/.test(hit[hit.indexOf(ctx)+ctx.length]||"")) ||
      (f.number && (hit.includes("("+f.number+")") || hit.includes("（"+f.number+"）"))) ? [{...f,i}] : [];
  }).sort((a,b)=>Number(b.display)-Number(a.display)).slice(0,4);
}
export function sideMath(p,t,offline=false) {
  return relatedMath(p,t).map(f=>`<div class="linked-formula"><small>第 ${f.page} 页 · ${esc(title(f))} · ${state(f)}</small>
    <div class="eqtex">${typeset(currentTex(f),f.display)||"未识别"}</div>
    ${offline?`<a href="#eq-${f.i}">查看公式记录</a>`:`<button class="ref" data-do="eq-go:${f.i}">回看原图</button> <button class="ref" data-do="formulas:${f.page}">核对本页</button>`}</div>`).join("");
}
function safeMd(s) {return String(s||"").replace(/[<>&]/g,c=>esc(c)).replace(/[\n\r]/g," ").replace(/([\\`*_[\]$])/g,"\\$1")}
const mathMd=(tex,display)=>tex && !/[\u0000$]|<\s*\/?[a-z]+[\s>]|\\(?:href|url|includegraphics|html|require|write|input|def|newcommand|style)/i.test(tex) ? (display?"\n$$\n"+tex+"\n$$\n":"$"+tex+"$"):"待核验";
export function mathMarkdown(p){
  if (!p.math?.length)return "";
  let pg=0,s="## 公式与原页索引\n\n本地提取与图文建议均需对照原件。"+(p.mathClipped?"部分页面未完整提取。":"")+"\n";
  for(const f of p.math){
    if(f.page!==pg){pg=f.page;s+="\n### PDF 第 "+pg+" 页\n\n"}
    s+=safeMd(title(f))+" · "+state(f)+"　"+mathMd(currentTex(f),f.display)+"\n\n";
    if(f.edit && f.tex)s+="本地候选 · 待核验　"+mathMd(f.tex,f.display)+"\n\n";
    if(f.previousTex)s+="升级前候选 · 待核验　"+mathMd(f.previousTex,f.display)+"\n\n";
    if(f.proposal)s+="图文模型建议 · 待核验　"+mathMd(f.proposal,f.display)+"\n\n";
  }
  return s;
}
export function mathHTML(p){
  if(!p.math?.length)return "";
  let pg=0;
  return '<section id="formulas"><h2>公式与原页索引</h2><p>对照 PDF 的物理页码核验。导出文件不嵌入 PDF 原件。'+(p.mathClipped?'部分页面提取不完整。':'')+'</p>'+
    p.math.map((f,i)=>{
      const lead=pg!==f.page?`<h3 id="math-p${f.page}-${i}">PDF 第 ${f.page} 页</h3>`:"";
      pg=f.page;
      return lead+`<div id="eq-${i}" data-eq-number="${esc(f.number)}" data-tex="${esc(currentTex(f))}" style="overflow-x:auto;margin:10px 0"><small>${esc(title(f))} · ${state(f)}</small> ${typeset(currentTex(f),f.display)||"未识别 · 待核验"}${f.proposal?"<br>图文建议 · 待核验 "+typeset(f.proposal,false):""}${historyHTML(f)}</div>`;
    }).join("")+"</section>";
}

// Only substitute exact non-whitespace occurrences of a page-local candidate
// in an automatic excerpt. Keep ambiguous repetitions, quotes, and data on disk intact.
export function excerpt(p,t) {
  const text=String(t.body||""), pg=t.page;
  if (!p.math?.length || !pg || !p.pages?.[pg-1] || !text || p.mode!=="local" ||
      text.includes("$") || !p.pages[pg-1].includes(text.replace(/…$/,""))) return text;
  const pos=[],letters=[];
  for(let i=0;i<text.length;i++) if(!/\s/.test(text[i])){pos.push(i);letters.push(text[i])}
  const compact=letters.join(""),candidates=new Map();
  for(const f of p.math) {
    if(f.unresolved||f.page!==pg||!f.raw)continue;
    const raw=f.raw.replace(/\s/g,""),tex=currentTex(f);
    if(!raw || !tex || raw.length<2 || tex.length>2400 || raw.length>4000 || !compact.includes(raw))continue;
    if(candidates.has(raw) && candidates.get(raw)?.tex!==tex) { candidates.set(raw,null); continue; }
    if(!f.edit && f.confidence==="low"){candidates.set(raw,null);continue}
    if(!candidates.has(raw))candidates.set(raw,{tex,display:f.display});
  }
  let changes=[];
  for(const [raw,f] of candidates){
    if(!f)continue;
    let start=0;
    while((start=compact.indexOf(raw,start))!==-1){
      const a=pos[start],b=pos[start+raw.length-1]+1;
      const splits=(s,t)=>/[a-zA-Z0-9]/.test(s||"")&&/[a-zA-Z0-9]/.test(t||"");
      if(!splits(text[a-1],text[a])&&!splits(text[b-1],text[b]))changes.push({a,b,tex:f.tex,display:f.display});
      start+=raw.length;
    }
  }
  changes.sort((x,y)=>x.a-y.a||y.b-x.b);
  let out="",end=0;
  for(const it of changes)if(it.a>=end){
    out+=text.slice(end,it.a)+(it.display?"\n$$"+it.tex+"$$\n":"$"+it.tex+"$");
    end=it.b;
  }
  return out+text.slice(end);
}
