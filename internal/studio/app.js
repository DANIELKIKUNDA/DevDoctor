'use strict';
const $ = id => document.getElementById(id);
const labels = {'':'Non classé', domain:'Domaine', application:'Application', infrastructure:'Infrastructure', interfaces:'Interface'};
let qualityCurrent=null, qualityRevision=0, qualitySelection=new Set();
let inventory, activeSteps={architecture:0,quality:0}, assignments = new Map(), roots = new Set(), reads = new Set(), current = null, revision = 0;
function node(tag,text){const el=document.createElement(tag);if(text!==undefined)el.textContent=text;return el;}
function invalid(){revision++;current=null;$('architecture-state').textContent='À configurer';$('download').disabled=true;$('result').hidden=true;$('feedback').textContent='';}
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
function showStep(name,index,focus=false){
 const panes=[...$(name+'-panel').querySelectorAll(':scope > section.panel')];
 index=Math.max(0,Math.min(index,panes.length-1));activeSteps[name]=index;
 panes.forEach((panel,i)=>{panel.hidden=i!==index;});
 for(const button of $(name+'-steps').querySelectorAll('button')){
  if(Number(button.dataset.step)===index)button.setAttribute('aria-current','step');
  else button.removeAttribute('aria-current');
 }
 $(name+'-step-label').textContent='Étape '+(index+1)+' / '+panes.length;
 $(name+'-prev').disabled=index===0;$(name+'-next').textContent=index===panes.length-1?'Retour au tableau de bord':'Continuer →';
 if(focus){const h=panes[index].querySelector('h2');h.tabIndex=-1;h.focus({preventScroll:true});panes[index].scrollIntoView({block:'nearest'});}
}
function switchTab(name,focus=false){
 if(name!=='home'&&!inventory)return;
 $('workspace').dataset.view=name;
 for(const id of ['home','architecture','quality']){
  $(id+'-panel').hidden=name!==id;const b=$('tab-'+id);
  if(name===id)b.setAttribute('aria-current','page');else b.removeAttribute('aria-current');
  if(id!=='home')b.setAttribute('aria-pressed',String(name===id));
 }
 if(name!=='home')showStep(name,activeSteps[name],focus);
 else if(focus){$('home-title').tabIndex=-1;$('home-title').focus();}
}
for(const name of ['home','architecture','quality'])$('tab-'+name).onclick=()=>switchTab(name,true);
for(const name of ['architecture','quality']){
 $('home-'+name).onclick=()=>switchTab(name,true);
 for(const btn of $(name+'-steps').querySelectorAll('button'))btn.onclick=()=>showStep(name,Number(btn.dataset.step),true);
 $(name+'-prev').onclick=()=>showStep(name,activeSteps[name]-1,true);
 $(name+'-next').onclick=()=>{if(activeSteps[name]===3)switchTab('home',true);else showStep(name,activeSteps[name]+1,true);};
 showStep(name,0);
}
function invalidateQuality(){
 qualityRevision++;qualityCurrent=null;$('quality-state').textContent='À configurer';$('quality-download').disabled=true;$('quality-result').hidden=true;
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
  qualityCurrent=result;$('quality-state').textContent='Proposition générée · non approuvée';$('quality-yaml').textContent=result.yaml;$('quality-digest').textContent=result.sha256;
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
  const result=await response.json();if(requested!==revision)return;current=result;$('architecture-state').textContent='Proposition générée · non approuvée';$('yaml').textContent=current.yaml;$('digest').textContent=current.sha256;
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
async function loadProjects(){
 try{
  const response=await fetch('projects');if(!response.ok)throw Error('Liste des projets indisponible');
  const projects=await response.json(),select=$('project-choice');
  select.replaceChildren();let currentURL='';
  for(const project of projects){
   // Session token and numeric project ID only; never a filesystem path.
   if(!/^\/[a-f0-9]{48}\/(?:project\/[1-9][0-9]*\/)?$/.test(project.url))continue;
   const opt=node('option',project.name);opt.value=project.url;opt.selected=project.current;select.append(opt);
   if(project.current)currentURL=project.url;
  }
  if(!currentURL)throw Error('Projet courant introuvable');
  select.disabled=select.options.length<2;
  select.onchange=()=>{$('project-open').disabled=select.value===currentURL;};
  $('project-open').onclick=()=>{if(select.value!==currentURL && [...select.options].some(x=>x.value===select.value))location.assign(select.value);};
 }catch(e){$('project-choice').replaceChildren(node('option',e.message));$('project-choice').disabled=true;}
}
loadProjects();
(async()=>{try{
 const r=await fetch('inventory');if(!r.ok)throw Error(await r.text()||'Inventaire indisponible');inventory=await r.json();
 $('project').textContent=inventory.project;$('sources').textContent=inventory.sources;
 $('notice').textContent+=' '+inventory.excluded_directories+' dossier(s) techniques ou masqués exclus de l’inventaire.';
 for(const d of inventory.directories){if(d.suggested && ![...assignments.keys()].some(parent=>d.path.startsWith(parent+'/')))assignments.set(d.path,d.suggested);}
 roots=new Set(inventory.python_roots);
 $('python-section').hidden=inventory.python_files.length===0;render();renderRoots();renderReads();renderQuality();for(const id of ['home-architecture','home-quality','tab-architecture','tab-quality'])$(id).disabled=false;
 }catch(e){$('notice').textContent=e.message;$('preview').disabled=true;$('quality-preview').disabled=true;}})();

// The browser can request a fresh scan only against the pins selected at
// startup. Never send a proposed YAML, filesystem path, or baseline as input.
let reviewBusy=false, reviewApproved=false;
const statusText={pass:'Aucune nouvelle violation',failed:'Nouvelles violations',error:'Contrôle non terminé'};
function displayReview(result) {
 $('review-result').hidden=!result;
 if(!result)return;
 $('review-message').className='review-message '+(result.status==='pass'?'ok':'error');
 $('review-message').textContent=result.message;
 for(const [key,id] of [['checked_files','checked'],['existing_count','existing'],['new_count','new'],['resolved_count','resolved']])$('review-'+id).textContent=result.status==='error'?'—':String(result[key]);
 $('review-debt').hidden=!result.existing_count || result.status==='error';
 $('review-actions').replaceChildren(...(result.actions||[]).map(action=>{
  const li=node('li');li.append(node('strong',action.title));
  if(action.file)li.append(node('p',action.file+(action.line?' · ligne '+action.line:'')));
  li.append(node('p',action.correction));return li;
 }));
 $('review-truncated').hidden=!result.truncated;
}
async function loadReview(){
 if(reviewBusy)return;
 $('review-refresh').disabled=true;
 try{
  const r=await fetch('review-state');if(!r.ok)throw Error('Résultats indisponibles. Actualisez après la fin du contrôle.');
  const data=await r.json();reviewApproved=data.approved;
  $('review-approval').textContent=data.approved?'Référence approuvée':'Non configuré';
  $('review-setup').textContent=data.approved?'La politique et la référence sont fixées au démarrage. L’empreinte est vérifiée à chaque contrôle.':'Demandez au responsable de sélectionner une politique externe et un commit Git approuvés au démarrage (voir le guide). Une proposition exportée ne vaut pas approbation.';
  $('review-pins').hidden=!data.approved;
  $('review-base').textContent=data.base_commit||'';$('review-digest').textContent=data.policy_sha256||'';
  displayReview(data.latest);
  $('review-history').replaceChildren(...(data.history||[]).map(h=>node('li',new Date(h.time).toLocaleString('fr-FR')+' · '+(statusText[h.status]||h.status)+(h.status==='error'?'':' · '+h.new_count+' nouvelle(s), '+h.existing_count+' préexistante(s)'))));
  if(!data.history?.length)$('review-history').append(node('li','Aucun contrôle réalisé.'));
  $('review-status').textContent='';
 }catch(e){$('review-status').textContent=e.message;}
 finally{$('review-refresh').disabled=false;$('review-run').disabled=!reviewApproved||reviewBusy;}
}
$('review-refresh').onclick=loadReview;
$('review-run').onclick=async()=>{
 if(reviewBusy||!reviewApproved)return;
 reviewBusy=true;$('review-run').disabled=true;$('review-refresh').disabled=true;
 $('review-status').textContent='Analyse des sources et de la référence approuvée…';
 $('review-result').hidden=true;
 try{
  const r=await fetch('review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({confirm:true})});
  if(!r.ok)throw Error('Contrôle non lancé. Vérifiez la configuration ou réessayez après la fin du contrôle en cours.');
  displayReview(await r.json());
  reviewBusy=false;await loadReview();
 }catch(e){$('review-status').textContent=e.message;}
 finally{reviewBusy=false;$('review-run').disabled=!reviewApproved;$('review-refresh').disabled=false;}
};
loadReview();
