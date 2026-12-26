'use strict';
const $ = id => document.getElementById(id);
let busy=false;
function digest(){return $('legacy-digest').value.trim().toLowerCase();}
function update(){
 $('legacy-open').disabled=busy||!$('legacy-confirm').checked||!/^[a-f0-9]{64}$/.test(digest());
}
$('legacy-digest').oninput=()=>{$('legacy-confirm').checked=false;update();};
$('legacy-confirm').onchange=update;
$('legacy-open').onclick=async()=>{
 if($('legacy-open').disabled)return;
 busy=true;update();$('legacy-feedback').textContent='Vérification et confirmation Windows…';
 try{
  const response=await fetch('open-legacy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({manifest_sha256:digest(),confirm:true})});
  if(!response.ok)throw Error(await response.text()||'Ouverture refusée.');
  if(!(await response.json()).opened)throw Error('Configuration non ouverte.');
  location.reload();
 }catch(e){$('legacy-feedback').textContent=e.message;busy=false;update();}
};
