'use strict';
// Poll from the test process through locators, not page.waitForFunction's
// in-page eval. Studio's production CSP stays strict (no unsafe-eval).
async function until(locator, predicate, label) {
 const deadline=Date.now()+30000;
 while(Date.now()<deadline) {
  if(await predicate(locator))return;
  await new Promise(resolve=>setTimeout(resolve,50));
 }
 const state=await locator.page().locator('#review-status,#review-message,#workflow-quick-status,#workflow-quick-message').allTextContents();
 throw Error('Timed out: '+label+'; Studio: '+JSON.stringify(state).slice(0,600));
}
const waitText=(page,id,value,exact=false)=>until(page.locator('#'+id),async loc=>{
 const text=await loc.textContent();
 return exact?text===value:text.includes(value);
},id+' text '+value);
const waitEnabled=(page,id)=>until(page.locator('#'+id),loc=>loc.isEnabled(),id+' enabled');
const waitClass=(page,id,value)=>until(page.locator('#'+id),async loc=>(await loc.getAttribute('class'))===value,id+' class '+value);
module.exports={waitText,waitEnabled,waitClass};
