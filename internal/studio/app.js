'use strict';
const $ = id => document.getElementById(id);
const labels = {'':translate('Non classé'), domain:translate('Domaine'), application:'Application', infrastructure:'Infrastructure', interfaces:'Interface',excluded:translate('Exclu (.py, strict)')};
let qualityCurrent=null, qualityRevision=0, qualitySelection=new Set();
let currentProposal=null, approvalEnabled=false, approvalBusy=false, approvedArchitecture=false;
let inventory, activeSteps={architecture:0,quality:0}, assignments = new Map(), roots = new Set(), reads = new Set(), current = null, revision = 0;
function node(tag,text){const el=document.createElement(tag);if(text!==undefined)el.textContent=text;return el;}
function invalid(){$("trial-area").hidden=true;$("trial-feedback").textContent="";$("trial-items").replaceChildren();revision++;current=null;currentProposal=null;updateApprovalButton();$('architecture-state').textContent=approvedArchitecture?translate('Proposition modifiée · référence inchangée'):translate('À configurer');$('download').disabled=true;$('result').hidden=true;$('feedback').textContent='';}
const ui=(fr,en)=>studioLanguage==='en'?en:fr;
const names={'ddd-clean':'DDD + Clean',mvc:'MVC',mvvm:'MVVM',composants:ui('Composants','Components'),mixed:ui('Projet mixte','Mixed project')};
const front={view:ui('Vue','View'),model:ui('Modèle','Model'),vm:'ViewModel',controller:ui('Contrôleur','Controller'),service:'Service',page:'Page',component:ui('Composant','Component'),hook:'Hook'};
Object.assign(labels,front);
const roles={mvc:['view','controller','model','service'],mvvm:['view','vm','model','service'],composants:['page','component','hook','service']};
function allowed(k){
 if(!k||k==='excluded'||preset()==='mixed')return true;
 return roles[preset()]?roles[preset()].includes(k):!Object.hasOwn(front,k);
}
const manual=new Map(),resolved=new Map();
function setRoles(){
 assignments.clear();
 for(const d of inventory.directories){
  const parent=d.path.includes('/')?d.path.slice(0,d.path.lastIndexOf('/')):'.';
  const root=resolved.get(parent);
  const base=d.path.split('/').pop().replace(/[-_]/g,'').toLowerCase();
  const guess={views:'view',view:'view',vues:'view',model:'model',models:'model',modeles:'model',viewmodels:'vm',viewmodel:'vm',vm:'vm',controllers:'controller',controller:'controller',controleurs:'controller',components:'component',composants:'component',hooks:'hook',composables:'hook',screens:'page',pages:'page',services:'service',service:'service',data:'service',domain:'domain',application:'application',infrastructure:'infrastructure',interfaces:'interfaces'}[base];
  const guessedRole=inventory.profiles?.find(r=>r.path===parent)?.evidence?({ui:'component',routes:'page'}[base]||guess):guess;
  const detected=root?(roles[root]?roles[root].includes(guessedRole):!Object.hasOwn(front,guessedRole))?guessedRole:'':d.suggested;
  const v=manual.has(d.path)?manual.get(d.path):detected;
  if(v&&Object.hasOwn(labels,v)&&allowed(v)&&![...assignments.keys()].some(parent=>d.path.startsWith(parent+'/')))assignments.set(d.path,v);
 }
}
function chooseProfile(){
 const profiles=inventory.profiles||[];
 const kinds=new Set(profiles.map(r=>r.models.length===1?r.models[0]:resolved.get(r.path)));
 const pending=kinds.has(undefined);
 const kind=pending?'':kinds.size>1?'mixed':[...kinds][0];
 $('cqrs').hidden=!!kind||preset()!=='cqrs';
 if(kind)document.querySelector('input[name=preset][value="'+kind+'"]').checked=true;
 $('profile-name').textContent=!inventory.sources?ui('Aucune source analysable','No eligible sources'):pending?ui('Quel modèle utilisez-vous ?','Which model do you use?'):names[kind]||ui('Choisissez votre architecture','Choose your architecture');
 $('profile-detail').textContent=!inventory.sources?ui('Vérifiez les formats et les exclusions dans le périmètre. Aucun résultat global disponible.','Check file types and exclusions in scope. No overall result is available.'):pending?ui('Plusieurs modèles correspondent à ces dossiers. Choisissez pour chaque racine.','Several models match these folders. Select one per root.'):kind?ui('Suggestion basée sur les noms des dossiers. Vérifiez les rôles avant approbation.','Based on folder names. Review roles before approval.'):ui('Les noms des dossiers ne suffisent pas à identifier un modèle.','Folder names alone do not identify a model.');
 $('instant').disabled=!kind||!inventory.sources;
 $('adjust').textContent=kind?ui('Ajuster les dossiers','Edit folders'):ui('Choisir un modèle','Choose a model');
 $('adjust').onclick=()=>{switchTab('architecture');showStep('architecture',kind?1:0,true);};
 setRoles();render();invalid();
}
function showInventory(){
 const c=inventory.coverage;
 document.body.dataset.remember=inventory.remember_language?'yes':'no';
 $('project').textContent=inventory.project;
 $('sources').textContent=c.source_files;$('supported').textContent=inventory.sources;$('unsupported').textContent=c.unsupported_files;
 if(c.unsupported_files)$('unsupported').className='limited-count';
 const langs=Object.entries(c.languages||{}).sort((a,b)=>b[1].discovered-a[1].discovered);
 $('scope-title').textContent=ui('Périmètre','Scope')+'  ·  '+(langs.slice(0,4).map(([k,v])=>k+' '+v.discovered).join('  ·  ')||ui('Langage indéterminé','Unknown language'))+(langs.length>4?'  +'+(langs.length-4):'')+'  ·  '+inventory.other_files+(inventory.other_files===1?ui(' autre fichier',' other file'):ui(' autres fichiers',' other files'));
 const body=$('scope-body');
 body.append(node('p',langs.map(([k,v])=>k+' '+v.discovered).join(' · ')),node('p',units(inventory.excluded_directories,ui('dossier technique ou masqué ignoré. ','technical or hidden folder skipped. '),ui('dossiers techniques ou masqués ignorés. ','technical or hidden folders skipped. '))+ui('Autres fichiers hors extensions reconnues · ','Other files outside recognized extensions · ')+inventory.other_files+ui('. Liens ignorés.','. Links skipped.')));
 for(const [k,title] of [['unsupported',ui('Sans analyseur','Unsupported')],['excluded',ui('Sources écartées','Excluded sources')]]){
  const paths=c[k+'_paths']||[];body.append(node('strong',title+' · '+c[k+'_files']));
  if(paths.length)body.append(node('pre',paths.slice(0,50).join('\n')+(paths.length>50?'\n…':'')));
  else body.append(node('br'));
 }
 const js=langs.some(([k,v])=>['JavaScript','TypeScript','Vue','Svelte'].includes(k)&&v.discovered>v.unsupported);
 $('ts').checked=js&&inventory.ast_ready;
 $('engine-status').textContent=js?inventory.ast_ready?ui('JS/TS · Analyse approfondie disponible','JS/TS · Deep analysis available'):ui('JS/TS limité. Vérifiez Node.js et le fournisseur TypeScript, puis relancez Studio.','Limited JS/TS. Check Node.js and the TypeScript provider, then restart Studio.'):'';
 for(const [key,v] of langs.filter(([k])=>k==='PHP'||k==='C#')){
  const msg=v.unsupported?ui('Ouvrez le lanceur 09 pour activer cet analyseur.','Use launcher 09 to enable this analyzer.'):ui('Imports explicites · cibles locales uniquement','Explicit imports · local targets only');
  $('engine-status').textContent+=($('engine-status').textContent?' · ':'')+key+' · '+msg;
 }
 for(const [key,v] of langs.filter(([k])=>k==='Vue'||k==='Svelte')){
  const msg=v.unsupported?ui('Utilisez le lanceur 10.','Use launcher 10.'):ui('Blocs script uniquement · activez l’analyse approfondie.','Script blocks only · enable deep analysis.');
  $('engine-status').textContent+=($('engine-status').textContent?' · ':'')+key+' · '+msg;
 }
 const dart=langs.find(([k])=>k==='Dart')?.[1];
 if(dart?.discovered){
  const msg=dart.unsupported?ui('Dart non activé. Ouvrez le lanceur 08.','Dart disabled. Use launcher 08.'):ui('Dart · Imports, exports et parties. Les cibles inconnues bloquent la validation.','Dart · Imports, exports and parts. Unknown targets block validation.');
  $('engine-status').textContent+=($('engine-status').textContent?' · ':'')+msg;
 }
 const java=langs.find(([k])=>k==='Java')?.[1];
 if(java?.discovered){
  const msg=java.unsupported?ui('Java non activé. Ouvrez Studio avec le lanceur Java 21.','Java disabled. Open Studio with the Java 21 launcher.'):ui('Java 21 · Imports explicites uniquement. Les références non résolues bloquent la validation.','Java 21 · Explicit imports only. Unresolved references block validation.');
  $('engine-status').textContent+=($('engine-status').textContent?' · ':'')+msg;
 }
 if(js&&!inventory.ast_ready)$('engine-status').className='limited-count';
 for(const r of inventory.profiles||[]){
  const label=node('label',r.path+'  ·  ');
  if(r.models.length===1)label.append(node('strong',names[r.models[0]]));
  else{
   const pick=node('select');
   pick.append(new Option(ui('Choisir…','Select…'),''));
   for(const m of r.models)pick.append(new Option(names[m],m));
   pick.onchange=()=>{resolved.set(r.path,pick.value||undefined);chooseProfile();};
   label.append(pick);
  }
  if(r.evidence)label.append(node('span','  ·  package.json / '+r.evidence));
  $('profile-roots').append(label);
 }
 $('first-check').hidden=false;chooseProfile();
}
function units(n,one,many){return n+' '+(n===1?one:many);}
function showEvidence(a){
 const holder=$('trial-evidence');holder.replaceChildren();
 if(!a||a.contract!==1)return false;
 const engines={'vue-script':'Vue · script','svelte-script':'Svelte · script','php-use':'PHP · use','csharp-using':'C# · using','dart-directives':ui('Dart · directives','Dart · directives'),'java21-explicit-imports':ui('Java 21 · imports explicites','Java 21 · explicit imports'),'python-ast':'Python AST','js-ts-ast':'JS/TS AST','go-imports':'Go','js-ts-limited':ui('JS/TS limité','Limited JS/TS')};
 const list=Object.entries(a.files).map(([key,n])=>(engines[key]||key)+' · '+n);
 holder.append(node('p',list.join('   /   ')));
 const limits=a.unlinked+a.dynamic;
 const detail=node('details'),label=node('summary',ui('Imports et dépendances','Imports and dependencies'));
 const metrics=node('div');
 metrics.className='import-metrics';
 for(const [n,text] of [[a.local,ui('Fichier local identifié','Local file identified')],[a.unlinked,ui('Cible locale non confirmée','Local target unconfirmed')],[a.dynamic,ui('Import dynamique non résolu','Unresolved dynamic import')]]){
  const cell=node('div'),total=node('strong',String(n));
  cell.append(total,node('span',text));
  metrics.append(cell);
 }
 holder.append(metrics);
 if(a.platform)holder.append(node('p',ui('Références de plateforme · ','Platform references · ')+a.platform));
 if(a.external)holder.append(node('p',ui('Bibliothèques externes, non contrôlées · ','External libraries, not checked · ')+a.external+((a.external_names||[]).length?' ('+a.external_names.join(', ')+(a.external>a.external_names.length?', …':'')+')':'')));
 detail.append(label);
 if(limits){
  label.className='limited-count';
  detail.append(node('p',ui('Une bibliothèque externe ou un chemin non résolu peut rester sans cible locale. Vérifiez les alias et les dépendances avant approbation.','External libraries and unresolved paths may have no local target. Check aliases and dependencies before approval.')));
  for(const ex of a.examples||[]){
   const reason=ex.reason==='ambiguous'?ui('Plusieurs fichiers possibles. Précisez le chemin.','Multiple matching files. Specify the path.'):ex.reason==='package-only'?ui('Paquet Go, fichier non déterminé','Go package, file undetermined'):ex.reason==='path-only'?ui('Chemin sans fichier confirmé','Path without a confirmed file'):ui('Cible locale non établie','No established local target');
   detail.append(node('p',ex.file+':'+ex.line+' · '+reason));
  }
  if(a.unlinked>8)detail.append(node('p',ui('Huit exemples affichés.','Showing eight examples.')));
 }else detail.append(node('p',ui('Ces chiffres portent sur les imports observés par les analyseurs actifs.','Counts cover imports observed by the active analyzers.')));
 holder.append(detail);
 return !!limits;
}

async function runTrial(){
 if(!current||!currentProposal)return;
 const requested=revision,hash=current.sha256,output=$('trial-feedback');
 $('trial-evidence').replaceChildren();$('trial').disabled=true;$('trial-items').replaceChildren();output.className='';
 output.textContent=ui('Analyse locale en cours…','Running local checks…');
 try{
  const r=await fetch('trial',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({proposal:currentProposal,policy_sha256:hash})});
  if(!r.ok)throw Error(await r.text());
  const t=await r.json();if(requested!==revision)return;
  if(!t.provisional||t.policy_sha256!==hash)throw Error(ui('Régénérez la proposition.','Regenerate the proposal.'));
  const c=t.inventory;
  const partial=!c.checked_files||c.scope_status==='partial'||c.checked_files<c.source_files||c.limited_files||c.rejected_files;
  const uncertain=showEvidence(t.analysis);
  output.className=t.violations?'error':partial||t.total||uncertain?'limited-count':'ok';
  output.textContent=[partial?ui('Couverture partielle','Partial coverage'):ui('Essai terminé','Trial finished'),c.checked_files+'/'+c.source_files+ui(c.checked_files===1?' contrôlé dont ':' contrôlés dont ',' checked including ')+units(c.limited_files,ui('limité','limited'),ui('limités','limited')),c.unsupported_files+ui(' sans analyseur',' unsupported'),units(c.unclassified_files,ui('non classé','unassigned'),ui('non classés','unassigned')),c.excluded_files+ui(' exclus',' excluded'),units(c.excluded_directory_count,ui('dossier ignoré','folder skipped'),ui('dossiers ignorés','folders skipped')),units(c.rejected_files,ui('rejeté','rejected'),ui('rejetés','rejected')),units(t.violations,'violation','violations')].join(' · ');
  for(const f of t.findings||[]){
   const item=node('li'),code=f.code||'';
   const msg=code==='ARCH_LOCAL_UNRESOLVED'?ui('Cible locale introuvable. Vérifiez le chemin et l’alias.','Local target missing. Check the path and alias.'):code==='ARCH_LOCAL_AMBIGUOUS'?ui('Plusieurs fichiers correspondent. Précisez le nom et l’extension.','Multiple matches. Specify the file name and extension.'):code==='ARCH_CONTEXT_PRIVATE_IMPORT'?ui('Fichier privé. Utilisez le fichier public du module.','Private file. Use the public entry point.'):code==='ARCH_CONTEXT_EDGE_FORBIDDEN'?ui('Accès interdit entre modules. Vérifiez le sens de l’autorisation.','Cross-module import denied. Check permission direction.'):code==='ARCH_REACHABLE_FORBIDDEN'?ui('Chemin interdit. Vérifiez chaque import de cette chaîne.','Forbidden path. Check each import in this chain.'):['ARCH_VUE_INCOMPLETE','ARCH_SVELTE_INCOMPLETE'].includes(code)?ui('Vérifiez le bloc script, la cible de cet import et le mode approfondi.','Check the script block, import target and deep analysis mode.'):['ARCH_PHP_INCOMPLETE','ARCH_CSHARP_INCOMPLETE'].includes(code)?ui('Vérifiez la déclaration des types, les espaces de noms, les doublons et les dépendances externes.','Check type declarations, namespaces, duplicates and external dependencies.'):code==='ARCH_DART_INCOMPLETE'?ui('Vérifiez la syntaxe Dart, le chemin, le nom du paquet dans pubspec.yaml ou une bibliothèque externe.','Check Dart syntax, the path, the package name in pubspec.yaml or an external library.'):code==='ARCH_JAVA_INCOMPLETE'?ui('Vérifiez les imports non résolus, les types en double et les déclarations de module.','Check unresolved imports, duplicate types and module declarations.'):code==='ARCH_DYNAMIC_IMPORT_UNVERIFIABLE'?ui('La cible dépend d’une valeur calculée. Vérifiez les modules possibles.','The target depends on a computed value. Review the possible modules.'):code==='ARCH_NONREGULAR_SOURCE'?ui('Vérifiez le type de fichier. Cette entrée a été rejetée.','Check the file type. This entry was rejected.'):code.includes('HTTP')?ui('Déplacez l’appel HTTP vers un service.','Move the HTTP call to a service.'):code.includes('CYCLE')?ui('Vérifiez le cycle de dépendances.','Check the dependency cycle.'):code.includes('DEPENDENCY')?ui('Dépendance interdite. Passez par la couche prévue.','Forbidden dependency. Route through the intended layer.'):code.includes('IMPORT')?ui('Vérifiez cet import et la règle de la couche.','Check this import against the layer rule.'):ui('Vérifiez la règle et le fichier concernés.','Review the affected file and rule.');
   item.append(node('strong',[f.file,f.line].filter(Boolean).join(':')),node('code',code),node('p',msg));
   if(f.message && (code==='ARCH_REACHABLE_FORBIDDEN'||code==='ARCH_FILE_CYCLE')){
    const detail=node('p',f.message.replace(/^cycle edge to /,ui('Retour dans le cycle vers ','Cycle edge to ')).split(' -> ').join(' → '));
    detail.className='path-detail';item.append(detail);
   }
   if(code.startsWith('ARCH_CONTEXT_')&&f.from&&f.to)item.append(node('p',f.from+' → '+f.to));
   if(f.import)item.append(node('span',ui('Référence · ','Reference · ')+f.import));
   $('trial-items').append(item);
  }
  if(t.total>50)output.textContent+=ui(' · 50 premiers constats sur ',' · First 50 findings of ')+t.total;
 }catch(e){if(requested===revision){output.textContent=e.message;output.className='error';}}
 finally{$('trial').disabled=false;}
}
$('trial').onclick=runTrial;
$('path-label').textContent=ui('Contrôler les chemins interdits et les cycles','Check forbidden paths and cycles');
$('path-help').textContent=ui('Suit les imports résolus, même via plusieurs fichiers. Un accès direct peut déclencher deux règles. Pour JS/TS, activez l’analyse approfondie.','Follows resolved imports across files. A direct dependency can trigger two rules. Enable deep analysis for JS/TS.');
$('strict-paths').onchange=invalid;
$('module-title').textContent=ui('Modules et alias JS/TS · facultatif','JS/TS modules and aliases · optional');
$('module-info').textContent=ui('Déclarez au moins deux dossiers distincts. Chaque nom crée un alias @nom/. Seuls les accès entre modules explicitement autorisés vers un fichier public sont permis. Les imports relatifs et alias déclarés doivent avoir une cible unique. Videz les deux champs pour désactiver.','Declare at least two separate folders. Each name creates an @name/ alias. Cross-module imports require explicit permission and a public file. Relative imports and declared aliases must have a unique target. Clear both fields to disable.');
$('modules-label').textContent=ui('Par ligne, nom puis dossier puis fichier public facultatif, séparés par des espaces','One per line, name then folder then optional public file, separated by spaces');
$('links-label').textContent=ui('Autorisations, une par ligne (source > destination)','Permissions, one per line (source > destination)');
$('modules').oninput=$('links').oninput=()=>{$('use-discovery').disabled=$('module-demo').disabled=!!($('modules').value||$('links').value);invalid();};
$('module-demo').textContent=ui('Remplir avec l’exemple Caisse et Scolarité','Fill in the Cashier and School example');
$('module-demo').onclick=()=>{for(const id of ['modules','links'])$(id).value=$(id).placeholder;$('modules').oninput();};
$('instant').onclick=async()=>{
 $('instant').disabled=true;
 try{switchTab('architecture');showStep('architecture',3,true);await preview();if(current)await runTrial();}
 finally{chooseInstantState();}
};
function chooseInstantState(){$('instant').disabled=!inventory.sources||!(inventory.profiles||[]).length||inventory.profiles.some(r=>r.models.length>1&&!resolved.get(r.path));}

function showAssigned(){
 const n=[...assignments.values()].filter(x=>x&&x!=='excluded').length;
 $('selected').textContent=n;
 $('selected').nextSibling.textContent=n===1?ui(' dossier classé',' folder assigned'):ui(' dossiers classés',' folders assigned');
}
function render(){
 const q=$('search').value.toLowerCase(); const body=$('directories');body.replaceChildren();
 let shown=0;
 for(const d of inventory.directories){
  const value=assignments.get(d.path)||'';
  if(!d.path.toLowerCase().includes(q)||(!$('all').checked&&!q&&!d.suggested&&!value))continue;
  if(shown>=300)continue;shown++;
  const row=node('tr'), select=node('select');select.setAttribute('aria-label',translate('Couche de ')+d.path);
  for(const [k,v] of Object.entries(labels)){if((k==='excluded'&&!d.python)||!allowed(k))continue;const option=node('option',v);option.value=k;select.append(option);}
  select.value=value;select.onchange=()=>{manual.set(d.path,select.value);assignments.set(d.path,select.value);invalid();showAssigned();};
  row.append(node('td',d.path),node('td',String(d.sources)));const td=node('td');td.append(select);row.append(td);body.append(row);
 }
 showAssigned();
 $('directory-count').textContent=shown+translate(' dossier(s) affiché(s) sur ')+inventory.directories.length+translate(' ; affinez la recherche si nécessaire.');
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
 for(const f of inventory.python_files){if(!f.toLowerCase().includes(q)||(!q&&!reads.has(f)&&!/(query|read|projection)/i.test(f)))continue;if(count++>=200)continue;checkbox($('reads'),f,reads.has(f),yes=>{yes?reads.add(f):reads.delete(f);$('read-count').textContent=reads.size+translate(' fichier(s) sélectionné(s).');});}
 $('read-count').textContent=reads.size+translate(' fichier(s) sélectionné(s). Recherchez par nom pour afficher d’autres fichiers.');
}
function showStep(name,index,focus=false){
 const panes=[...$(name+'-panel').querySelectorAll(':scope > section.panel')];
 index=Math.max(0,Math.min(index,panes.length-1));activeSteps[name]=index;
 panes.forEach((panel,i)=>{panel.hidden=i!==index;});
 for(const button of $(name+'-steps').querySelectorAll('button')){
  if(Number(button.dataset.step)===index)button.setAttribute('aria-current','step');
  else button.removeAttribute('aria-current');
 }
 $(name+'-step-label').textContent=translate('Étape ')+(index+1)+' / '+panes.length;
 $(name+'-prev').disabled=index===0;$(name+'-next').textContent=index===panes.length-1?translate('Retour au tableau de bord'):translate('Continuer →');
 if(focus){const h=panes[index].querySelector('h2');h.tabIndex=-1;h.focus({preventScroll:true});panes[index].scrollIntoView({block:'nearest'});}
}
function switchTab(name,focus=false){
 if(name!=='home'&&!inventory)return;
 $('workspace').dataset.view=name;
 for(const id of ['home','architecture','quality','audits']){
  $(id+'-panel').hidden=name!==id;const b=$('tab-'+id);
  if(name===id)b.setAttribute('aria-current','page');else b.removeAttribute('aria-current');
  if(id!=='home')b.setAttribute('aria-pressed',String(name===id));
 }
 if(name==='architecture'||name==='quality')showStep(name,activeSteps[name],focus);
 else if(focus&&name==='home'){$('home-title').tabIndex=-1;$('home-title').focus();}
 else if(focus){$('audits-panel').querySelector('h2').tabIndex=-1;$('audits-panel').querySelector('h2').focus();}
}
for(const name of ['home','architecture','quality','audits'])$('tab-'+name).onclick=()=>switchTab(name,true);
for(const name of ['architecture','quality']){
 $('home-'+name).onclick=()=>switchTab(name,true);
 for(const btn of $(name+'-steps').querySelectorAll('button'))btn.onclick=()=>showStep(name,Number(btn.dataset.step),true);
 $(name+'-prev').onclick=()=>showStep(name,activeSteps[name]-1,true);
 $(name+'-next').onclick=()=>{if(activeSteps[name]===3)switchTab('home',true);else showStep(name,activeSteps[name]+1,true);};
 showStep(name,0);
}
function invalidateQuality(){
 qualityRevision++;qualityCurrent=null;$('quality-state').textContent=translate('À configurer');$('quality-download').disabled=true;$('quality-result').hidden=true;
 $('quality-feedback').textContent='';$('quality-preview').disabled=qualitySelection.size===0;
}
function renderQuality(){
 const q=inventory.quality||{technologies:[],checks:[],unavailable:true};
 $('technologies').replaceChildren(...q.technologies.map(x=>{const span=node('span',x);span.className='tech';return span;}));
 if(!q.technologies.length)$('technologies').append(node('p',translate('Aucune technologie détectée.')));
 $('quality-checks').replaceChildren();
 $('external-tools').replaceChildren(...(q.tools||[]).map(t=>{
  const card=node('div');card.className='tool-card';
  const status=node('span',t.available?translate('Trouvé dans le PATH'):translate('Non trouvé'));status.className=t.available?'present':'missing';
  card.append(node('strong',t.name),status,node('span',t.required_by?.length?translate('Utilisé par : ')+t.required_by.map(v=>v==='Contrôle d’architecture'?translate(v):v).join(', '):translate('Selon les contrôles configurés')));
  return card;
 }));
 const empty=$('quality-empty');empty.hidden=!!q.checks?.length;
 empty.textContent=q.unavailable?translate('Inventaire indisponible ou trop volumineux. Utilisez la configuration manuelle.'):translate('Aucun contrôle déterministe proposé ; une configuration manuelle reste possible.');
 const names={generic:translate('Contrôle général'),typescript:translate('Vérification TypeScript'),test:'Tests',eslint:translate('Qualité du code')};
 for(const c of q.checks||[]){
  const label=node('label');label.className='check-option';
  const input=node('input');input.type='checkbox';input.value=c.id;input.setAttribute('aria-label',c.id);
  input.onchange=()=>{if(input.checked)qualitySelection.add(c.id);else qualitySelection.delete(c.id);invalidateQuality();};
  const body=node('div'),heading=node('strong',c.id),tag=node('span',names[c.adapter]||c.adapter);tag.className='check-tag';
  body.append(heading,tag,node('p',translate('Dossier : ')+(c.working_dir||'.')),node('code',[c.executable,...c.args].join(' ')));
  label.append(input,body);$('quality-checks').append(label);
 }
}
async function previewQuality(){
 invalidateQuality();const requested=qualityRevision;
 $('quality-preview').disabled=true;$('quality-feedback').textContent=translate('Validation de la configuration…');
 try{
  const response=await fetch('quality-preview',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({checks:[...qualitySelection],max_parallel:Number(document.querySelector('input[name=parallel]:checked').value)})});
  if(!response.ok)throw Error(await response.text());
  const result=await response.json();if(requested!==qualityRevision)return;
  qualityCurrent=result;$('quality-state').textContent=translate('Proposition générée · non approuvée');$('quality-yaml').textContent=result.yaml;$('quality-digest').textContent=result.sha256;
  $('quality-warnings').replaceChildren(...result.warnings.map(x=>node('li',translate(x))));
  $('quality-result').hidden=false;$('quality-download').disabled=false;
  $('quality-feedback').className='ok';$('quality-feedback').textContent=result.checks+translate(' contrôle(s) proposé(s). À relire avant utilisation.');
 }catch(e){if(requested!==qualityRevision)return;$('quality-feedback').className='error';$('quality-feedback').textContent=translate(e.message);}
 finally{$('quality-preview').disabled=qualitySelection.size===0;}
}
$('quality-preview').onclick=previewQuality;
$('quality-download').onclick=()=>{if(!qualityCurrent)return;const url=URL.createObjectURL(new Blob([qualityCurrent.yaml],{type:'application/yaml;charset=utf-8'}));const a=node('a');a.href=url;a.download='devdoctor-qualite-proposition.yaml';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};
for(const input of document.querySelectorAll('input[name=parallel]'))input.onchange=invalidateQuality;
function preset(){return document.querySelector('input[name=preset]:checked').value;}
async function preview(){
 invalid();const requested=revision;const groups={},excludedDirectories=[];for(const [dir,g] of assignments){if(g==='excluded')excludedDirectories.push(dir);else if(g)(groups[g]??=[]).push(dir);}
 $('preview').disabled=true;$('feedback').textContent=translate('Validation de la proposition…');
 try{
  const proposal={preset:preset(),groups,python_roots:[...roots],read_only:preset()==='cqrs'?[...reads]:[],modules:$('modules').value,links:$('links').value,strict_paths:$('strict-paths').checked,typescript_ast:$('ts').checked,dynamic_modules:$('dynamic-modules').checked,strict_python_scope:$('strict-python-scope').checked,excluded_directories:excludedDirectories};
  const response=await fetch('preview',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify(proposal)});
  if(!response.ok)throw new Error(await response.text());
  const result=await response.json();if(requested!==revision)return;current=result;currentProposal=proposal;$('architecture-state').textContent=approvedArchitecture?translate('Nouvelle proposition · référence inchangée'):translate('Proposition générée · non approuvée');$('yaml').textContent=current.yaml;$('digest').textContent=current.sha256;
  $('classified').textContent=current.classified;$('unclassified').textContent=current.unclassified;$('excluded-count').textContent=current.excluded||0;
  $('warnings').replaceChildren(...current.warnings.map(x=>node('li',translate(x))));
  $('preview-unclassified').hidden=!(current.unclassified_paths?.length);
  $('preview-unclassified-list').replaceChildren(...(current.unclassified_paths||[]).map(x=>node('li',x)));
  $('preview-excluded').hidden=!(current.excluded_paths?.length);$('preview-excluded-list').replaceChildren(...(current.excluded_paths||[]).map(x=>node('li',x)));
  $('trial-area').hidden=false;$('result').hidden=false;$('download').disabled=false;updateApprovalButton();$('feedback').className='ok';$('feedback').textContent=translate('Proposition valide. À relire avant approbation.');
 }catch(e){if(requested!==revision)return;$('feedback').className='error';$('feedback').textContent=translate(e.message);}
 finally{$('preview').disabled=false;}
}
function updateApprovalButton(){
 const valid=/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test($('approval-base').value.trim());
 $('approval-submit').disabled=!approvalEnabled||approvalBusy||!current||!currentProposal||!valid||!$('approval-confirm').checked;
}
async function loadApprovalState(){
 try{
  const r=await fetch('approval-state');if(!r.ok)return;
  const st=await r.json();if(translate(st.warning))$('approval-feedback').textContent=translate(st.warning);approvalEnabled=!!st.enabled&&!st.approved;$('approval-form').hidden=!approvalEnabled;
  $('approval-base-choice').replaceChildren(node('option',translate('Choisir une référence…')));$('approval-base-choice').options[0].value='';
  for(const candidate of st.candidates||[]){
   if(!/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/.test(candidate.commit))continue;
   const opt=node('option',candidate.commit.slice(0,12)+' · '+candidate.subject);opt.value=candidate.commit;$('approval-base-choice').append(opt);
  }
  $('approval-base-choice').value='';
  $('agent-command').hidden=!st.command;$('agent-command-text').value=st.command||'';$('saved-manifest').textContent=st.manifest||'';$('saved-manifest-sha').textContent=st.manifest_sha256||'';
  updateApprovalButton();
 }catch(e){$('approval-feedback').textContent=translate('Configuration graphique indisponible.');}
}
$('approval-base-choice').onchange=()=>{$('approval-base').value=$('approval-base-choice').value;$('approval-confirm').checked=false;updateApprovalButton();};
$('approval-base').oninput=()=>{$('approval-base-choice').value=$('approval-base').value;$('approval-confirm').checked=false;updateApprovalButton();};
$('approval-confirm').onchange=updateApprovalButton;
$('approval-submit').onclick=async()=>{
 if($('approval-submit').disabled)return;
 approvalBusy=true;updateApprovalButton();$('approval-feedback').textContent=translate('Confirmez la référence dans la fenêtre de confiance de votre ordinateur…');
 try{
  const r=await fetch('approval',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({proposal:currentProposal,policy_sha256:current.sha256,base_commit:$('approval-base').value.trim(),confirm:true})});
  if(!r.ok)throw Error(await r.text()||translate('Approbation refusée'));
  const st=await r.json();if(!st.approved)throw Error(translate('Approbation non enregistrée'));
  $('approval-feedback').textContent=translate('Configuration approuvée et enregistrée.');
  $('architecture-state').textContent=translate('Configuration approuvée');$('approval-confirm').checked=false;
  await loadApprovalState();switchTab('home',true);await loadReview();
 }catch(e){$('approval-feedback').textContent=translate(e.message);}
 finally{approvalBusy=false;updateApprovalButton();}
};
$('agent-command-copy').onclick=async()=>{
 const field=$('agent-command-text');
 try{await navigator.clipboard.writeText(field.value);$('agent-copy-feedback').textContent=translate('Commande copiée.');}
 catch(e){field.focus();field.select();$('agent-copy-feedback').textContent=translate('Texte sélectionné ; utilisez Copier.');}
};
loadApprovalState();
$('download').onclick=()=>{if(!current)return;const url=URL.createObjectURL(new Blob([current.yaml],{type:'application/yaml;charset=utf-8'}));const a=node('a');a.href=url;a.download='devdoctor-architecture-proposition.yaml';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};
$('preview').onclick=preview;
$('search').oninput=render;$('all').onchange=render;$('clear').onclick=()=>{manual.clear();for(const d of inventory.directories)manual.set(d.path,'');assignments.clear();invalid();render();};
$('file-search').oninput=renderReads;$('ts').onchange=invalid;$('dynamic-modules').onchange=invalid;$('strict-python-scope').onchange=invalid;
for(const input of document.querySelectorAll('input[name=preset]'))input.onchange=()=>{
 setRoles();render();$('cqrs').hidden=preset()!=='cqrs';invalid();
 $('profile-name').textContent=input.parentElement.querySelector('strong').textContent;
 $('profile-detail').textContent=ui('Modèle choisi manuellement. Vérifiez les rôles avant l’essai.','Model selected manually. Review roles before the trial.');
 $('adjust').textContent=ui('Ajuster les dossiers','Edit folders');
 $('adjust').onclick=()=>{switchTab('architecture');showStep('architecture',1,true);};
};
async function loadProjects(){
 try{
  const response=await fetch('projects');if(!response.ok)throw Error(translate('Liste des projets indisponible'));
  const projects=await response.json(),select=$('project-choice');
  select.replaceChildren();let currentURL='';
  for(const project of projects){
   // Session token and numeric project ID only; never a filesystem path.
   if(!/^\/[a-f0-9]{48}\/(?:advanced\/[0-9]+\/)?(?:project\/[1-9][0-9]*\/)?$/.test(project.url))continue;
   const opt=node('option',project.name);opt.value=project.url;opt.selected=project.current;select.append(opt);
   if(project.current)currentURL=project.url;
  }
  if(!currentURL)throw Error(translate('Projet courant introuvable'));
  select.disabled=select.options.length<2;
  select.onchange=()=>{$('project-open').disabled=select.value===currentURL;};
  $('project-open').onclick=()=>{if(select.value!==currentURL && [...select.options].some(x=>x.value===select.value))location.assign(select.value+'?lang='+studioLanguage);};
 }catch(e){$('project-choice').replaceChildren(node('option',translate(e.message)));$('project-choice').disabled=true;}
}
$('home-link').hidden=!/\/advanced\/[0-9]+\/$/.test(location.pathname);
loadProjects();
(async()=>{try{
 const r=await fetch('inventory');if(!r.ok)throw Error(await r.text()||translate('Inventaire indisponible'));inventory=await r.json();
 showInventory();
 const found=inventory.suggested_modules||'';
 if(found){
  $('module-box').open=true;
  $('use-discovery').hidden=false;
  $('use-discovery').textContent=ui('Reprendre les modules détectés','Use detected modules');
  $('use-discovery').onclick=()=>{$('modules').value=found;$('modules').oninput();};
 }
 $('discovery-info').textContent=(found?found.split('\n').length+ui(' modules proposés. Vérifiez les fichiers publics et les alias. Un point dans le nom représente une barre oblique. Aucune autorisation ajoutée.',' suggested modules. Review public files and aliases. A dot in a name represents a slash. No permissions added.'):'')+(inventory.discovery_partial?ui(' Détection partielle. Vérifiez les configurations.',' Partial discovery. Review configurations.'):'');
 if(inventory.config_count){
  $('module-box').open=true;
  $('discovery-info').textContent+=' · TypeScript · '+inventory.config_count+ui(' configurations lues, dont ',' configurations read, including ')+(inventory.inherited_count||0)+ui(' avec héritage local.',' with local inheritance.');
 }
 roots=new Set(inventory.python_roots);
 $('python-section').hidden=inventory.python_files.length===0;render();renderRoots();renderReads();renderQuality();for(const id of ['home-architecture','home-quality','tab-architecture','tab-quality','tab-audits'])$(id).disabled=false;
 }catch(e){$('notice').textContent=translate(e.message);$('preview').disabled=true;$('quality-preview').disabled=true;}})();

// The browser can request a fresh scan only against the pins selected at
// startup. Never send a proposed YAML, filesystem path, or baseline as input.
let reviewBusy=false, reviewApproved=false, workflowQuickBusy=false;
const statusText={pass:translate('Aucune nouvelle violation'),failed:translate('Nouvelles violations'),error:translate('Contrôle non terminé')};
function displayReview(result) {
 $('review-result').hidden=!result;
 if(!result)return;
 $('review-message').className='review-message '+(result.status==='pass'?(result.scope_status==='partial'||result.advisories?.length?'warning':'ok'):'error');
 $('review-message').textContent=translate(result.message);
 for(const [key,id] of [['checked_files','checked'],['existing_count','existing'],['new_count','new'],['resolved_count','resolved']])$('review-'+id).textContent=result.status==='error'?'—':String(result[key]);
 $('review-debt').hidden=!result.existing_count || result.status==='error';
 const inv=result.inventory;
 $('review-coverage').hidden=!inv;
 if(inv){
  $('review-coverage-summary').textContent=inv.checked_files+' / '+inv.source_files+translate(' sources reconnues analysées · ')+inv.unclassified_files+translate(' non classées · ')+inv.unsupported_files+translate(' non prises en charge · ')+inv.excluded_files+translate(' exclues · ')+inv.rejected_files+translate(' non analysables · ')+inv.limited_files+translate(' en analyse limitée. ')+inv.excluded_directory_count+translate(' dossier(s) techniques écartés sans compter leurs fichiers.');
  $('review-coverage-languages').replaceChildren(...Object.entries(inv.languages||{}).sort(([a],[b])=>a.localeCompare(b)).map(([lang,c])=>{const t=node('span',lang+' : '+c.checked+'/'+c.discovered);t.className='tech';return t;}));
  const sections=[['unclassified_paths',translate('Sources non classées')],['unsupported_paths',translate('Sources non prises en charge')],['excluded_paths',translate('Sources explicitement exclues')],['rejected_paths',translate('Sources non analysables')],['limited_paths',translate('Analyse limitée')],['excluded_directories',translate('Dossiers techniques exclus')],['checked_paths',translate('Sources analysées')]];
  $('review-coverage-details').replaceChildren(...sections.filter(([key])=>inv[key]?.length).map(([key,label])=>{
   const d=node('details'),summary=node('summary',label+' ('+inv[key].length+')'),pre=node('pre',inv[key].join('\n'));pre.className='path-list';d.append(summary,pre);return d;
  }));
  $('review-timing').textContent=translate('Durée du contrôle : ')+(Number(result.elapsed_ms||0)/1000).toLocaleString(translate('fr-FR'),{maximumFractionDigits:2})+translate(' s. Résultat limité aux analyseurs et règles choisis.');
 }
 const advisoryText={ARCH_SAME_SOURCE:translate('La référence et les sources reconnues sont identiques : aucun nouveau code n’a été comparé.'),ARCH_LOCAL_MAIN_BEHIND:translate('La branche est en retard sur une référence main connue localement. Aucun accès distant ni changement n’a été effectué.'),ARCH_LOCAL_MAIN_DIVERGENCE:translate('La branche courante diffère d’une référence main disponible localement. Aucun accès au serveur Git ni changement de branche n’a été effectué.')};
 $('review-advisories').replaceChildren(...(result.advisories||[]).map(a=>node('li',advisoryText[a.code]||translate(a.message)||a.code)));

 const coverage=result.coverage_diagnostics;
 $('review-coverage-diagnostics').hidden=!coverage;
 if(coverage){
  $('review-coverage-diagnostic-summary').textContent=coverage.files_total+translate(' fichier(s) non classé(s) dans ')+coverage.directories_total+translate(' dossier(s) · ')+coverage.baseline_files_total+translate(' à la référence, ')+coverage.current_files_total+translate(' dans le dossier de travail. ')+(coverage.files_omitted?translate('Liste limitée : ')+coverage.files_omitted+translate(' fichier(s) supplémentaire(s). '):'')+(!coverage.baseline_scan_complete||!coverage.current_scan_complete?translate('Inventaire incomplet : une analyse n’a pas pu aboutir.'):'');
  $('review-coverage-diagnostic-groups').replaceChildren(...(coverage.directories||[]).map(g=>{
   const d=node('details'),summary=node('summary',g.directory+' · '+g.files_total+translate(' fichier(s)')),pre=node('pre',(g.files||[]).join('\n'));pre.className='path-list';
   const advice=node('p',translate('À décider : classer dans une couche appropriée (')+(g.layer_choices||[]).join(', ')+translate(') ou définir une exclusion explicite après revue. Aucun changement automatique.'));
   d.append(summary,pre,advice);if(g.files_omitted)d.append(node('p',g.files_omitted+translate(' fichier(s) supplémentaire(s) non affichés.')));return d;
  }));
  if(coverage.directories_omitted)$('review-coverage-diagnostic-groups').append(node('p',coverage.directories_omitted+translate(' dossier(s) supplémentaire(s) non affichés.')));
 }
 $('review-warnings').hidden=!(result.warnings||[]).length;
 $('review-warning-actions').replaceChildren(...(result.warnings||[]).map(action=>{const li=node('li');li.append(node('strong',translate(action.title)||action.code),node('p',(action.file||'')+(action.line?translate(' · ligne ')+action.line:'')),node('p',translate(action.correction)||''));return li;}));
 if((result.warnings_total||0)>(result.warnings||[]).length)$('review-warning-actions').append(node('li',(result.warnings_total-result.warnings.length)+translate(' avertissement(s) supplémentaire(s) : consultez le rapport CLI pour la liste.')));
 $('review-actions').replaceChildren(...(result.actions||[]).map(action=>{
  const li=node('li');li.append(node('strong',translate(action.title)));
  if(action.file)li.append(node('p',action.file+(action.line?translate(' · ligne ')+action.line:'')));
  li.append(node('p',translate(action.correction)));return li;
 }));
 $('review-truncated').hidden=!result.truncated;
}
async function loadReview(){
 if(reviewBusy)return;
 $('review-refresh').disabled=true;
 try{
  const r=await fetch('review-state');if(!r.ok)throw Error(translate('Résultats indisponibles. Actualisez après la fin du contrôle.'));
  const data=await r.json();reviewApproved=data.approved;approvedArchitecture=data.approved;$('policy-upgrade-panel').hidden=!data.approved;
  $('home-title').textContent=data.approved?translate('Contrôlez vos modifications'):translate('Préparez votre premier contrôle');
  $('home-approval-status').textContent=data.approved?translate('Référence approuvée'):translate('Propositions à valider');
  $('home-quick-review').hidden=!data.approved;$('workflow-quick-card').hidden=!data.approved;$('workflow-quick-run').disabled=!data.approved||workflowQuickBusy;$('home-quick-review').disabled=!data.approved||reviewBusy||workflowQuickBusy;
  if(data.approved&&!current)$('architecture-state').textContent=translate('Référence approuvée');
  $('home-architecture').firstChild.textContent=data.approved?translate('Préparer une nouvelle proposition '):translate('Configurer l’architecture ');
  $('review-approval').textContent=data.approved?translate('Référence approuvée'):translate('Non configuré');
  $('review-setup').textContent=data.approved?translate('La politique et la référence sont fixées au démarrage. L’empreinte est vérifiée à chaque contrôle.'):translate('Demandez au responsable de sélectionner une politique externe et un commit Git approuvés au démarrage (voir le guide). Une proposition exportée ne vaut pas approbation.');
  $('review-pins').hidden=!data.approved;
  $('review-base').textContent=data.base_commit||'';$('review-digest').textContent=data.policy_sha256||'';
  displayReview(data.latest);
  $('review-history').replaceChildren(...(data.history||[]).map(h=>node('li',new Date(h.time).toLocaleString(translate('fr-FR'))+' · '+(statusText[h.status]||h.status)+(h.status==='error'?'':' · '+h.new_count+translate(' nouvelle(s), ')+h.existing_count+translate(' préexistante(s)')+(h.scope_status==='partial'?translate(' · couverture partielle'):'')))));
  if(!data.history?.length)$('review-history').append(node('li',translate('Aucun contrôle réalisé.')));
  $('review-status').textContent='';
 }catch(e){$('review-status').textContent=translate(e.message);}
 finally{$('review-refresh').disabled=false;$('review-run').disabled=!reviewApproved||reviewBusy;$('home-quick-review').disabled=!reviewApproved||reviewBusy||workflowQuickBusy;}
}
$('review-refresh').onclick=loadReview;
$('review-run').onclick=async()=>{
 if(reviewBusy||workflowQuickBusy||!reviewApproved)return;
 reviewBusy=true;$('review-run').disabled=true;$('review-refresh').disabled=true;$('home-quick-review').disabled=true;
 $('review-status').textContent=translate('Analyse des sources et de la référence approuvée…');
 $('review-result').hidden=true;
 try{
  const r=await fetch('review',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({confirm:true})});
  if(!r.ok)throw Error(translate('Contrôle non lancé. Vérifiez la configuration ou réessayez après la fin du contrôle en cours.'));
  displayReview(await r.json());
  reviewBusy=false;await loadReview();
 }catch(e){$('review-status').textContent=translate(e.message);}
 finally{reviewBusy=false;$('review-run').disabled=!reviewApproved;$('review-refresh').disabled=false;$('home-quick-review').disabled=!reviewApproved;}
};
$('home-quick-review').onclick=()=>{$('workflow-quick-card').scrollIntoView({block:'start'});$('workflow-quick-run').click();};
function displayWorkflowQuick(result){
 const b=result.architecture,pass=result.status==='pass';
 const partial=b?.scope_status==='partial'||!!b?.advisories_total||!!b?.warnings_total;
 const message=result.status==='failed'?translate('Nouveaux écarts détectés : corrigez avant de continuer.'):pass?(partial?translate('Aucun nouvel écart dans le périmètre analysé ; des limites ou avertissements restent à examiner.'):translate('Aucun nouvel écart détecté. Le gate complet reste obligatoire avant livraison.')):translate('Contrôle bloqué ou non établi. Ne concluez pas à une conformité.');
 $('workflow-quick-message').textContent=message+(translate(result.reason)?' '+translate(result.reason):'');
 $('workflow-quick-message').className='review-message '+(pass?(partial?'warning':'ok'):'error');
 $('workflow-quick-changed').textContent=String(result.changed_count??'—');
 $('workflow-quick-new').textContent=String(b?.new_count??'—');
 $('workflow-quick-existing').textContent=String(b?.existing_count??'—');
 $('workflow-quick-duration').textContent=(Number(result.duration_ms||0)/1000).toLocaleString(translate('fr-FR'),{maximumFractionDigits:2})+' s';
 $('workflow-quick-scope').textContent=b?b.checked_files+translate(' source(s) analysée(s) par les règles approuvées. Périmètre ')+(b.scope_status==='partial'?translate('partiel'):translate('déclaré'))+translate('. Ce résultat est ponctuel ; relancez après toute modification.'):translate('Aucun résultat d’architecture vérifiable. Consultez le contrôle d’architecture détaillé.');
 $('workflow-quick-files').replaceChildren(...(result.changed_files||[]).map(f=>node('li',f)));
 $('workflow-quick-omitted').textContent=result.changed_files_truncated?translate('Liste abrégée ; le nombre total est affiché.'):'';
 $('workflow-quick-actions').replaceChildren(...(b?.actions||[]).map(a=>{const li=node('li');li.append(node('strong',translate(a.title)),node('p',(a.file||'')+(a.line?translate(' · ligne ')+a.line:'')),node('p',translate(a.correction)));return li;}));
 $('workflow-quick-warning').textContent=b?((b.actions_omitted||0)?b.actions_omitted+translate(' action(s) supplémentaire(s). '):'')+(b.warnings_total||0)+translate(' avertissement(s) et ')+(b.advisories_total||0)+translate(' conseil(s) ; consultez le contrôle d’architecture détaillé.'):'';
 $('workflow-quick-agent').hidden=!b||result.status!=='failed';
 $('workflow-quick-report-text').value=translate('DevDoctor · Contrôle ciblé statique · ')+result.status+translate('\nRéférence : ')+result.base_commit+translate('\nPolitique SHA-256 : ')+result.policy_sha256+'\n'+(result.worktree_sha256?translate('Instantané SHA-256 : ')+result.worktree_sha256+'\n':'')+message+(translate(result.reason)?' '+translate(result.reason):'')+translate('\nFichiers modifiés : ')+result.changed_count+translate(' ; nouvelles violations : ')+(b?.new_count??translate('non établi'))+translate(' ; durée : ')+result.duration_ms+' ms.\n'+(b?.actions||[]).map(a=>[translate(a.title),a.file+(a.line?' : '+a.line:''),translate(a.correction)].join(' · ')).join('\n')+'\n'+((b?.actions_omitted||0)?b.actions_omitted+translate(' action(s) supplémentaire(s).\n'):'')+translate('Aucune certification de livraison. Le gate complet approuvé reste obligatoire.');
 $('workflow-quick-report-copy-status').textContent='';
 // Only include an independently approved command, not untrusted file names,
 // source strings or report content in instructions sent to a coding agent.
 const approvedCommand=$('agent-command-text').value;
 const command=approvedCommand.includes('architecture review-approved')?approvedCommand.replace('architecture review-approved','workflow quick'):approvedCommand;
 const workflowCommands=approvedCommand.includes('architecture review-approved')?translate('\nPour un cycle contrôlé : demandez au responsable un nouveau chemin de session JSON absolu et privé, hors du projet. Lancez cette commande avec workflow start (à la place de workflow quick), puis le chemin de session ; pour chaque recontrôle, workflow step avec le même chemin. Suivez decision.action et ne recréez jamais une session pour dépasser la limite.'):'';
 $('workflow-quick-agent-text').value=translate('Vérifie les nouveaux écarts d’architecture avec les références déjà approuvées. Ne modifie ni la politique, ni la référence Git, ni les exemptions ni les contrôles. Corrige seulement le code concerné, en préservant le comportement et les tests. Relance un contrôle frais après chaque correction. Deux tentatives maximum ; si un écart reste, arrête-toi et explique-le au responsable. Ne livre rien avant le gate complet indépendant approuvé.')+(command?translate('\nCommande de contrôle d’architecture approuvée :\n')+command:translate('\nUtilise les références et la commande de contrôle déjà approuvées par le responsable.'))+workflowCommands;
 $('workflow-quick-copy-status').textContent='';
 $('workflow-quick-result').hidden=false;
}
$('workflow-quick-report-copy').onclick=async()=>{
 const field=$('workflow-quick-report-text');
 try{await navigator.clipboard.writeText(field.value);$('workflow-quick-report-copy-status').textContent=translate('Rapport copié.');}
 catch(e){field.focus();field.select();$('workflow-quick-report-copy-status').textContent=translate('Texte sélectionné ; utilisez Copier.');}
};
$('workflow-quick-copy').onclick=async()=>{
 const field=$('workflow-quick-agent-text');
 try{await navigator.clipboard.writeText(field.value);$('workflow-quick-copy-status').textContent=translate('Instruction copiée.');}
 catch(e){field.focus();field.select();$('workflow-quick-copy-status').textContent=translate('Texte sélectionné ; utilisez Copier.');}
};
$('workflow-quick-run').onclick=async()=>{
 if(workflowQuickBusy||reviewBusy||!reviewApproved)return;
 workflowQuickBusy=true;for(const id of ['workflow-quick-run','home-quick-review','review-run','review-refresh'])$(id).disabled=true;
 $('workflow-quick-status').textContent=translate('Vérification Git et architecture avec la référence approuvée…');
 $('workflow-quick-result').hidden=true;
 try{
  const r=await fetch('workflow-quick',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({confirm:true})});
  if(!r.ok)throw Error(translate('Contrôle non établi. Vérifiez la configuration approuvée ou réessayez après le contrôle en cours.'));
  displayWorkflowQuick(await r.json());$('workflow-quick-status').textContent='';
 }catch(e){$('workflow-quick-status').textContent=translate(e.message);}
 finally{workflowQuickBusy=false;for(const id of ['workflow-quick-run','home-quick-review','review-run'])$(id).disabled=!reviewApproved;$('review-refresh').disabled=false;}
};
loadReview();

$('self-test-run').onclick=async()=>{
 const button=$('self-test-run');button.disabled=true;$('self-test-results').replaceChildren();$('self-test-feedback').textContent=translate('Analyse des fichiers fictifs…');
 try{
  const r=await fetch('self-test',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({confirm:true})});
  if(!r.ok)throw Error(await r.text());
  const result=await r.json();const caught=result.scenarios.filter(x=>x.detected).length;
  $('self-test-feedback').textContent=(result.passed?translate('Autotest réussi : '):translate('Autotest incomplet : '))+caught+'/'+result.scenarios.length+translate(' scénarios réussis ; ')+result.before+translate(' anomalie(s) avant, ')+result.after+translate(' après nettoyage. Aucun code de votre projet testé par cet autotest.');
  $('self-test-results').replaceChildren(...result.scenarios.map(x=>node('li',(x.detected?translate('Réussi : '):translate('Échec : '))+translate(x.name))));
 }catch(e){$('self-test-feedback').textContent=translate(e.message);}
 finally{button.disabled=false;}
};

// A proposal is derived from the currently approved bytes, not from the
// wizard selections or candidate configuration. Saving never approves it.
let upgradeCurrent=null,upgradeBusy=false;
function upgradeSaveState(){
 $('policy-upgrade-save').disabled=upgradeBusy||!upgradeCurrent||!$('policy-upgrade-confirm').checked||!upgradeCurrent.changes?.length;
}
function showUpgradeCoverage(which,value){
 $( 'policy-upgrade-'+which).textContent=value?.verified?String(value.inventory.checked_files):translate('NON VÉRIFIÉ');
 $( 'policy-upgrade-'+which+'-scope').textContent=value?.verified?value.inventory.unclassified_files+translate(' non classées · ')+value.inventory.excluded_files+translate(' exclues · ')+value.inventory.unsupported_files+translate(' non prises en charge · ')+value.inventory.limited_files+translate(' analyse limitée'):(value?.diagnostic||translate('Analyse non terminée'));
}
$('policy-upgrade-preview').onclick=async()=>{
 if(upgradeBusy)return;
 upgradeBusy=true;upgradeCurrent=null;$('policy-upgrade-preview').disabled=true;$('policy-upgrade-result').hidden=true;$('policy-upgrade-confirm').checked=false;$('policy-upgrade-saved').textContent='';
 $('policy-upgrade-feedback').textContent=translate('Comparaison des règles et mesure des fichiers avant/après…');
 try{
  const r=await fetch('policy-upgrade-preview',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({confirm:true})});
  if(!r.ok)throw Error(await r.text());
  const p=await r.json();upgradeCurrent=p;
  showUpgradeCoverage('before',p.before);showUpgradeCoverage('after',p.after);
  $('policy-upgrade-unclassified').hidden=!(p.after?.unclassified_paths?.length||p.after?.unclassified_omitted);$('policy-upgrade-unclassified-paths').textContent=(p.after?.unclassified_paths||[]).join('\n');$('policy-upgrade-unclassified-omitted').textContent=p.after?.unclassified_omitted?p.after.unclassified_omitted+translate(' fichier(s) supplémentaire(s) non affichés.'):'';
  $('policy-upgrade-changes').replaceChildren(...(p.changes||[]).map(change=>{const li=node('li');li.append(node('strong',change.path),node('p',translate('Avant : ')+change.before),node('p',translate('Après : ')+change.after));return li;}));
  if(!p.changes?.length)$('policy-upgrade-changes').append(node('li',translate('Aucune amélioration automatique supplémentaire proposée.')));
  $('policy-upgrade-warnings').replaceChildren(...(p.warnings||[]).map(w=>node('li',translate(w))));
  $('policy-upgrade-yaml').textContent=p.yaml;$('policy-upgrade-old-sha').textContent=p.approved_policy_sha256;$('policy-upgrade-sha').textContent=p.proposal_sha256;
  $('policy-upgrade-save-form').hidden=!p.can_save||!p.changes?.length;
  $('policy-upgrade-feedback').textContent=p.can_save?translate('Proposition NON APPROUVÉE, vérifiez les différences.'):translate('Proposition NON APPROUVÉE. Pour enregistrer le fichier hors du projet, utilisez le lanceur graphique ou la commande architecture propose-upgrade.');
  $('policy-upgrade-result').hidden=false;
 }catch(e){$('policy-upgrade-feedback').textContent=translate(e.message);}
 finally{upgradeBusy=false;$('policy-upgrade-preview').disabled=false;upgradeSaveState();}
};
$('policy-upgrade-confirm').onchange=upgradeSaveState;
$('policy-upgrade-save').onclick=async()=>{
 if($('policy-upgrade-save').disabled)return;
 upgradeBusy=true;upgradeSaveState();$('policy-upgrade-saved').textContent=translate('Confirmez l’enregistrement dans la fenêtre Windows…');
 try{
  const r=await fetch('policy-upgrade-save',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({confirm:true,proposal_sha256:upgradeCurrent.proposal_sha256})});
  if(!r.ok)throw Error(await r.text());const p=await r.json();
  $('policy-upgrade-saved').textContent=translate('Proposition non approuvée enregistrée : ')+p.saved_path+translate('. Vos références actives restent inchangées.');
  $('policy-upgrade-confirm').checked=false;
 }catch(e){$('policy-upgrade-saved').textContent=translate(e.message);}
 finally{upgradeBusy=false;upgradeSaveState();}
};

let auditBusy=false,auditRevision=0;
const auditLines=id=>$(id).value.split(/\r?\n/).map(x=>x.trim()).filter(Boolean);
function resetAudit(){
 auditRevision++;const kind=$('audit-kind').value;
 for(const n of ['routes','business','tenant'])$('audit-'+n+'-options').hidden=n!==(kind==='tenants'?'tenant':kind);
 $('audit-result').hidden=true;$('audit-feedback').textContent='';
}
$('audit-kind').onchange=resetAudit;
$('api-label').textContent=ui('Contrats API facultatifs · une règle par ligne','Optional API contracts · one rule per line');
$('api-info').textContent=ui('Méthode, route exacte du serveur, dossier client autorisé (* pour tous), puis champs JSON obligatoires. Les valeurs dynamiques restent à vérifier.','Method, exact server route, permitted client folder (* for all), then required JSON fields. Dynamic values need review.');
$('api-demo').textContent=ui('Insérer la règle de démonstration','Insert demo rule');
$('api-demo').onclick=()=>{if(!$('api-rules').value){$('api-rules').value=$('api-rules').placeholder;$('api-rules').dispatchEvent(new Event('input'));}};
$('api-spec-title').textContent=ui('Lire le contrat OpenAPI 3 ou Swagger 2 du projet','Read the project OpenAPI 3 or Swagger 2 contract');
$('api-spec-info').textContent=ui('À la racine, un fichier openapi ou swagger (.json, .yaml ou .yml). Paramètres, en-têtes, authentification déclarée et réponses. Seule la présence du mécanisme est examinée. Aucune requête réseau.','One openapi or swagger file (.json, .yaml or .yml) at project root. Checks parameters, headers, declared authentication and responses. Only the presence of authentication is reviewed. No network requests.');
const apiLabels={
 API_QUERY_MISSING:ui('Paramètre de requête obligatoire absent','Missing required query parameter'),
 API_HEADER_MISSING:ui('En-tête obligatoire absent','Missing required header'),
 API_INPUT_UNKNOWN:ui('Paramètre ou en-tête à vérifier','Review parameter or header'),
 API_AUTH_MISSING:ui('Authentification déclarée non visible ou incompatible','Declared authentication missing or incompatible'),
 API_AUTH_UNKNOWN:ui('Authentification à vérifier manuellement','Review authentication manually'),
 RESPONSE_STATUS_UNKNOWN:ui('Plusieurs réponses possibles, code à vérifier','Several possible responses, check status'),
 RESPONSE_STATUS:ui('Code HTTP absent du contrat','Undocumented HTTP status'),
 SPEC_INVALID:ui('Contrat ambigu, non pris en charge ou illisible','Ambiguous, unsupported or unreadable specification'),
 SPEC_MISSING:ui('Aucun contrat JSON ou YAML à la racine','No JSON or YAML specification at project root'),
 SPEC_PARTIAL:ui('Schéma à vérifier manuellement','Review schema manually'),
 SPEC_NO_ROUTE:ui('Opération documentée sans route résolue','Documented operation without resolved route'),
 SPEC_UNDOCUMENTED:ui('Route absente du contrat','Undocumented route'),
 RESPONSE_FIELD_MISSING:ui('Réponse · champ obligatoire absent','Response · required field missing'),
 RESPONSE_TYPE_MISMATCH:ui('Réponse · type produit → attendu','Response · returned type → expected'),
 RESPONSE_BODY_UNKNOWN:ui('Réponse à vérifier manuellement','Review response manually'),
 API_METHOD_MISMATCH:ui('Méthode incompatible · méthodes disponibles après la flèche','Method mismatch · available methods after arrow'),
 API_ROUTE_NOT_FOUND:ui('Route absente du périmètre résolu','Route absent from resolved scope'),
 API_AMBIGUOUS:ui('Plusieurs routes possibles','Multiple possible routes'),
 API_RULE_UNBOUND:ui('Contrat sans route résolue','Contract without a resolved route'),
 API_FIELD_MISSING:ui('Champ JSON obligatoire absent','Missing required JSON field'),
 API_TYPE_MISMATCH:ui('Type JSON reçu → attendu','JSON type received → expected'),
 API_BODY_UNKNOWN:ui('Corps JSON à vérifier manuellement','Review JSON body manually'),
 API_CALLER_DENIED:ui('Appel hors du dossier autorisé','Call outside permitted folder')
};
for(const id of ['api-spec','api-rules','audit-backend','audit-frontend','audit-external','audit-business-roots','audit-business-terms','audit-tenant-roots','audit-tenant-tables'])$(id).oninput=()=>{auditRevision++;$('audit-result').hidden=true;$('audit-feedback').textContent='';};
$('audit-run').onclick=async()=>{
 if(auditBusy)return;const kind=$('audit-kind').value;const policy={};
 try{
 if(kind==='routes'){
   policy.use_spec=$('api-spec').checked;policy.contracts=auditLines('api-rules');
   const keys=new Set();
   for(const [i,row] of policy.contracts.entries()){
    const [method,url,folder,...fields]=row.split(/\s+/),key=method.toUpperCase()+' '+url;
    if(!/^(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|CONNECT|TRACE)$/i.test(method)||!url?.startsWith('/')||!folder||keys.has(key)||fields.length>32||fields.some(x=>!/^[_A-Za-z][_A-Za-z0-9]{0,63}:(number|string|array|object|boolean)$/.test(x))||new Set(fields.map(x=>x.split(':')[0])).size!==fields.length)throw Error(ui('Contrat API invalide ou répété à la ligne ','Invalid or repeated API contract on line ')+(i+1));
    keys.add(key);
   }
   policy.backend_roots=auditLines('audit-backend');policy.frontend_roots=auditLines('audit-frontend');
   policy.external_uses=auditLines('audit-external').map(x=>{const a=x.match(/^(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|CONNECT|TRACE)\s+(\S+)\s+(.+)$/i);if(!a)throw Error(translate('Chaque route externe doit préciser une méthode, un chemin et une raison.'));return {method:a[1].toUpperCase(),path:a[2],reason:a[3]};});
 }else if(kind==='business'){policy.roots=auditLines('audit-business-roots');const terms=auditLines('audit-business-terms');if(terms.length)policy.business_terms=terms;}
 else{
   policy.roots=auditLines('audit-tenant-roots');policy.tables=auditLines('audit-tenant-tables').map(x=>{const a=x.match(/^([A-Za-z_][A-Za-z0-9_.]*)\s*:\s*([A-Za-z_][A-Za-z0-9_]*)$/);if(!a)throw Error(translate('Format requis : table : colonne (une par ligne).'));return {name:a[1],tenant_column:a[2]};});
   if(!policy.roots.length||!policy.tables.length)throw Error(translate('Indiquez au moins un dossier et une table réellement isolée.'));
 }
 }catch(e){$('audit-feedback').textContent=translate(e.message);return;}
 const requested=++auditRevision;auditBusy=true;$('audit-run').disabled=true;$('audit-result').hidden=true;$('audit-feedback').textContent=translate('Analyse locale en cours…');
 try{
   const r=await fetch('audit-static',{method:'POST',headers:{'X-DevDoctor-Language':studioLanguage,'Content-Type':'application/json'},body:JSON.stringify({kind,policy})});
   if(!r.ok)throw Error(await r.text()||translate('Audit non établi'));
   const summary=await r.json();if(requested!==auditRevision)return;
   $('audit-title').textContent=translate(summary.title);
   $('audit-metrics').replaceChildren(...summary.metrics.map(m=>{const c=node('div');c.append(node('small',translate(m.label)),node('strong',String(m.count)));return c;}));
   $('audit-notes').replaceChildren(...summary.notes.map(x=>node('li',translate(x))));
   $('audit-observations').replaceChildren(...summary.observations.map(o=>{const c=node('li');c.append(node('strong',apiLabels[o.code]||translate(o.label)),node('p',[o.file,o.line?translate('ligne ')+o.line:'',o.detail].filter(Boolean).join(' · ')));return c;}));
   $('audit-omitted').textContent=summary.omitted?summary.omitted+translate(' détail(s) non affichés. Utilisez le rapport complet de l’agent.'):'';
   $('audit-feedback').textContent=translate('Analyse terminée. Examinez les avis et la couverture.');$('audit-result').hidden=false;
 }catch(e){if(requested===auditRevision)$('audit-feedback').textContent=translate(e.message);}
 finally{auditBusy=false;$('audit-run').disabled=false;}
};
