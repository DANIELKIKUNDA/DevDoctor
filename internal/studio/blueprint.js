"use strict";
const el = id => document.getElementById(id);
const en = () => el("lang").value === "en";
const t = (fr, english) => en() ? english : fr;
const put = (id, value) => el(id).textContent = value;
const choices = () => ({Profile:el("profile").value, Mode:el("mode").value, Lang:el("lang").value});
let pin="", serial=0, busy=false;
el("lang").value = new URLSearchParams(location.search).get("lang")==="en" ? "en" : "fr";
function labels(){
  document.documentElement.lang=el("lang").value;
  put("tag",t("PROJET NEUF   /   LOCAL","NEW PROJECT   /   LOCAL"));
  put("title",t("Avant le premier code","Before the first line of code"));
  put("intro",t("Préparez un dossier vide ou reprenez le dossier qui contient déjà Project et Control.","Prepare an empty folder or reopen the folder containing Project and Control."));
  put("new",t("01   Définir les règles","01   Set the rules"));
  put("architecture",t("Architecture et langage","Architecture and language"));
  el("profile").options[3].textContent=t("Composants","Components")+" · JS / TS";
  put("limit",t("Dépendances interdites","Forbidden dependencies"));
  el("mode").options[0].textContent=t("Imports directs","Direct imports");
  el("mode").options[1].textContent=t("Imports directs et chemins indirects","Direct imports and indirect paths");
  put("explain",el("mode").value==="paths"?t("Plus strict. Un intermédiaire autorisé peut conduire à une cible interdite.","Stricter. An allowed intermediary may lead to a forbidden target."):t("Seuls les imports directs interdits et les cycles résolus sont visés par ces règles de dépendance.","These dependency rules target forbidden direct imports and resolved cycles."));
  put("read",t("Lire les consignes et les règles","Read instructions and rules"));
  put("save",t("Créer après confirmation","Create after confirmation"));
  put("dest",t("Project recevra le code et les consignes pour Codex, Claude Code et Copilot. Control gardera les règles à l’extérieur. Aucun fichier existant ne sera remplacé.","Project receives the code and guidance for Codex, Claude Code and Copilot. Control keeps rules separately. Existing files are never replaced."));
  put("resume",t("02   Guider et contrôler","02   Guide and check"));
  put("hint",t("Gardez l’empreinte après création, hors de portée de l’agent. À la reprise, collez celle que vous avez conservée.","Keep the digest out of the agent’s reach after creation. Paste your saved copy when reopening."));
  put("copy",t("Copier","Copy"));
  put("check",t("Contrôler","Check"));
  put("proof",t("Rapport technique du contrôle","Technical check report"));
  put("foot",t("Analyse statique locale. Les consignes ne connectent aucun compte IA. Le contrôle se déclenche à votre demande. La validation métier et la décision de publier restent distinctes.","Local static analysis. Instructions do not connect an AI account. Run the check on demand. Business testing and release approval are separate."));
}
function state(code, message, next=""){
  el("status").dataset.state=code;
  put("status",message);put("next",next);put("issues","");put("report","");
  el("detail").hidden=true;
}
async function post(path,data){
  const res=await fetch(path,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(data)});
  if(!res.ok)throw Error(await res.text());
  return res.json();
}
async function preview(){
  labels();
  const request=++serial;
  pin="";el("save").disabled=true;put("roles","");put("preview","");
  try {
    const out=await post("preview",choices());
    if(request!==serial)return;
    pin=out.Pin;put("preview",out.Plan.Brief);
    for(const role of out.Plan.Roles){
      const span=document.createElement("span");span.textContent="src/"+role;el("roles").append(span);
    }
    if(out.State==="terminal"){
      put("save",t("Création par terminal","Create from terminal"));
      put("dest","devdoctor --lang "+out.Plan.Choices.Lang+" --project . blueprint create "+out.Plan.Choices.Profile+" "+out.Plan.Choices.Mode+" "+pin);
    }else el("save").disabled=false;
  }catch(e){if(request===serial)state("error",e.message);}
}
async function run(action){
  if(busy)return;
  const digest=action==="create"?pin:el("pin").value.trim();
  if(!/^[a-f0-9]{64}$/.test(digest)){state("error",t("Empreinte requise","Digest required"));return;}
  busy=true;
  const controls=[...document.querySelectorAll("button,select,textarea")].filter(c=>!c.disabled);
  controls.forEach(c=>c.disabled=true);
  state("busy",action==="create"?t("Confirmez dans la fenêtre Windows.","Confirm in the Windows dialog."):t("Analyse en cours…","Checking…"));
  try{
    const out=await post(action,{...choices(),Pin:digest});
    if(action==="create"){
      el("pin").value=out.Pin;
      state("created",t("Espace créé. Copiez l’empreinte.","Workspace created. Copy the digest."),t("Ouvrez uniquement Project dans votre outil IA. Demandez-lui de résumer les consignes avant de coder. Revenez ici dès le premier fichier.","Open only Project in your AI tool. Ask it to summarize the rules before coding. Return after the first file."));
    }else{
      const r=out.Report;
      const verdict={blocked:t("Écart détecté","Finding detected"),partial:t("Contrôle incomplet","Incomplete check"),clear:t("Aucun écart détecté sur ce périmètre","No finding within this scope")};
      state(out.State,verdict[out.State]+" · "+out.Plan.Choices.Profile+" / "+out.Plan.Choices.Mode,
        r.inventory.checked_files+" / "+r.inventory.source_files+t(" sources connues contrôlées. "," known sources checked. ")+out.Evidence.unlinked+t(" imports non reliés. "," unlinked imports. ")+t("Vérifiez les limites dans le rapport.","Review limitations in the report."));
      for(const f of (r.findings||[]).slice(0,20)){
        const item=document.createElement("li");
        item.textContent=(f.file||f.from||"")+(f.line?":"+f.line:"")+" · "+f.code+(f.to?" → "+f.to:"");
        el("issues").append(item);
      }
      put("report",JSON.stringify(out,null,2));el("detail").hidden=false;
    }
  }catch(e){state("error",t("Contrôle suspendu. ","Stopped. ")+e.message);}
  finally{busy=false;controls.forEach(c=>c.disabled=false);}
}
for(const id of ["profile","mode","lang"])el(id).onchange=()=>{state("","");preview();};
el("pin").oninput=()=>state("","");
el("save").onclick=()=>run("create");
el("check").onclick=()=>run("check");
el("copy").onclick=async()=>{
  el("pin").select();
  try{await navigator.clipboard.writeText(el("pin").value);put("copy",t("Copié","Copied"));}
  catch{put("copy","Ctrl+C");}
  setTimeout(()=>put("copy",t("Copier","Copy")),1500);
};
preview();
