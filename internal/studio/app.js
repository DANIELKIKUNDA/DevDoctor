'use strict';
const $ = id => document.getElementById(id);
const labels = {'':'Non classé', domain:'Domaine', application:'Application', infrastructure:'Infrastructure', interfaces:'Interface'};
let qualityCurrent=null, qualityRevision=0, qualitySelection=new Set();
let inventory, assignments = new Map(), roots = new Set(), reads = new Set(), current = null, revision = 0;
function node(tag,text){const el=document.createElement(tag);if(text!==undefined)el.textContent=text;return el;}
function invalid(){revision++;current=null;$('download').disabled=true;$('result').hidden=true;$('feedback').textContent='';}
function render(){
 const q=$('search').value.toLowerCase(); const body=$('directories');body.replaceChildren();
 let shown=0;
 for(const d of inventory.directories){
  const value=assignments.get(d.path)||'';
  if(!d.path.toLowerCase().includes(q)||(!$('all').checked&&!q&&!d.suggested&&!value))continue;
  if(shown>=300)continue;shown++;
  const row=node('tr'), select=node('select');select.setAttribute('aria-label','Couche de '+d.path);
  for(const [k,v] of Object.entries(labels)){const option=node('option',v);option.value=k;select.append(option);}
  select.value=value;select.onchange=()=>{assignments.set(d.path,select.value);invalid();$('selected').textContent=[...assignments.values()].filter(Boolean).length;};
  row.append(node('td',d.path),node('td',String(d.sources)));const td=node('td');td.append(select);row.append(td);body.append(row);
 }
 $('selected').textContent=[...assignments.values()].filter(Boolean).length;
 $('directory-count').textContent=shown+' dossier(s) affiché(s) sur '+inventory.directories.length+' ; affinez la recherche si nécessaire.';
}
function checkbox(parent,value,checked,cb){
 const label=node('label');label.className='option';const input=node('input');input.type='checkbox';input.checked=checked;input.onchange=()=>{cb(input.checked);invalid();};label.append(input,node('span',value));parent.append(label);
}
function renderRoots(){
 $('roots').replaceChildren();
 const possible=new Set(['.',...inventory.directories.filter(d=>d.python>0).map(d=>d.path)]);
 for(const root of possible){checkbox($('roots'),root,roots.has(root),yes=>yes?roots.add(root):roots.delete(root));}
}
function renderReads(){
 const q=$('file-search').value.toLowerCase();$('reads').replaceChildren();
 let count=0;
 for(const f of inventory.python_files){if(!f.toLowerCase().includes(q)||(!q&&!reads.has(f)&&!/(query|read|projection)/i.test(f)))continue;if(count++>=200)continue;checkbox($('reads'),f,reads.has(f),yes=>{yes?reads.add(f):reads.delete(f);$('read-count').textContent=reads.size+' fichier(s) sélectionné(s).';});}
 $('read-count').textContent=reads.size+' fichier(s) sélectionné(s). Recherchez par nom pour afficher d’autres fichiers.';
}
function switchTab(name){
 const quality=name==='quality';
 $('architecture-panel').hidden=quality;$('quality-panel').hidden=!quality;
 for(const [id,active] of [['tab-quality',quality],['tab-architecture',!quality]]){
  $(id).setAttribute('aria-pressed',String(active));$(id).classList.toggle('secondary',!active);
 }
}
$('tab-quality').onclick=()=>switchTab('quality');$('tab-architecture').onclick=()=>switchTab('architecture');
function invalidateQuality(){
 qualityRevision++;qualityCurrent=null;$('quality-download').disabled=true;$('quality-result').hidden=true;
 $('quality-feedback').textContent='';$('quality-preview').disabled=qualitySelection.size===0;
}
function renderQuality(){
 const q=inventory.quality||{technologies:[],checks:[],unavailable:true};
 $('technologies').replaceChildren(...q.technologies.map(x=>{const span=node('span',x);span.className='tech';return span;}));
 if(!q.technologies.length)$('technologies').append(node('p','Aucune technologie détectée.'));
 $('quality-checks').replaceChildren();
 const empty=$('quality-empty');empty.hidden=!!q.checks?.length;
 empty.textContent=q.unavailable?'Inventaire indisponible ou trop volumineux. Utilisez la configuration manuelle.':'Aucun contrôle déterministe proposé ; une configuration manuelle reste possible.';
 const names={generic:'Contrôle général',typescript:'Vérification TypeScript',test:'Tests',eslint:'Qualité du code'};
 for(const c of q.checks||[]){
  const label=node('label');label.className='check-option';
  const input=node('input');input.type='checkbox';input.value=c.id;input.setAttribute('aria-label',c.id);
  input.onchange=()=>{if(input.checked)qualitySelection.add(c.id);else qualitySelection.delete(c.id);invalidateQuality();};
  const body=node('div'),heading=node('strong',c.id),tag=node('span',names[c.adapter]||c.adapter);tag.className='check-tag';
  body.append(heading,tag,node('p','Dossier : '+(c.working_dir||'.')),node('code',[c.executable,...c.args].join(' ')));
  label.append(input,body);$('quality-checks').append(label);
 }
}
async function previewQuality(){
 invalidateQuality();const requested=qualityRevision;
 $('quality-preview').disabled=true;$('quality-feedback').textContent='Validation de la configuration…';
 try{
  const response=await fetch('quality-preview',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({checks:[...qualitySelection],max_parallel:Number(document.querySelector('input[name=parallel]:checked').value)})});
  if(!response.ok)throw Error(await response.text());
  const result=await response.json();if(requested!==qualityRevision)return;
  qualityCurrent=result;$('quality-yaml').textContent=result.yaml;$('quality-digest').textContent=result.sha256;
  $('quality-warnings').replaceChildren(...result.warnings.map(x=>node('li',x)));
  $('quality-result').hidden=false;$('quality-download').disabled=false;
  $('quality-feedback').className='ok';$('quality-feedback').textContent=result.checks+' contrôle(s) proposé(s). À relire avant utilisation.';
 }catch(e){if(requested!==qualityRevision)return;$('quality-feedback').className='error';$('quality-feedback').textContent=e.message;}
 finally{$('quality-preview').disabled=qualitySelection.size===0;}
}
$('quality-preview').onclick=previewQuality;
$('quality-download').onclick=()=>{if(!qualityCurrent)return;const url=URL.createObjectURL(new Blob([qualityCurrent.yaml],{type:'application/yaml;charset=utf-8'}));const a=node('a');a.href=url;a.download='devdoctor-qualite-proposition.yaml';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};
for(const input of document.querySelectorAll('input[name=parallel]'))input.onchange=invalidateQuality;
function preset(){return document.querySelector('input[name=preset]:checked').value;}
async function preview(){
 invalid();const requested=revision;const groups={};for(const [dir,g] of assignments){if(g)(groups[g]??=[]).push(dir);}
 $('preview').disabled=true;$('feedback').textContent='Validation de la proposition…';
 try{
  const response=await fetch('preview',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({preset:preset(),groups,python_roots:[...roots],read_only:preset()==='cqrs'?[...reads]:[],typescript_ast:$('ts').checked})});
  if(!response.ok)throw new Error(await response.text());
  const result=await response.json();if(requested!==revision)return;current=result;$('yaml').textContent=current.yaml;$('digest').textContent=current.sha256;
  $('classified').textContent=current.classified;$('unclassified').textContent=current.unclassified;
  $('warnings').replaceChildren(...current.warnings.map(x=>node('li',x)));
  $('result').hidden=false;$('download').disabled=false;$('feedback').className='ok';$('feedback').textContent='Proposition valide. À relire avant approbation.';
 }catch(e){if(requested!==revision)return;$('feedback').className='error';$('feedback').textContent=e.message;}
 finally{$('preview').disabled=false;}
}
$('download').onclick=()=>{if(!current)return;const url=URL.createObjectURL(new Blob([current.yaml],{type:'application/yaml;charset=utf-8'}));const a=node('a');a.href=url;a.download='devdoctor-architecture-proposition.yaml';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};
$('preview').onclick=preview;
$('search').oninput=render;$('all').onchange=render;$('clear').onclick=()=>{assignments.clear();invalid();render();};
$('file-search').oninput=renderReads;$('ts').onchange=invalid;
for(const input of document.querySelectorAll('input[name=preset]'))input.onchange=()=>{$('cqrs').hidden=preset()!=='cqrs';invalid();};
(async()=>{try{
 const r=await fetch('inventory');if(!r.ok)throw Error('Inventaire indisponible');inventory=await r.json();
 $('project').textContent=inventory.project;$('sources').textContent=inventory.sources;
 $('notice').textContent+=' '+inventory.excluded_directories+' dossier(s) techniques ou masqués exclus de l’inventaire.';
 for(const d of inventory.directories){if(d.suggested && ![...assignments.keys()].some(parent=>d.path.startsWith(parent+'/')))assignments.set(d.path,d.suggested);}
 roots=new Set(inventory.python_roots);
 $('python-section').hidden=inventory.python_files.length===0;render();renderRoots();renderReads();renderQuality();
 }catch(e){$('notice').textContent=e.message;$('preview').disabled=true;$('quality-preview').disabled=true;}})();
