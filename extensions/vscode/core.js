'use strict';
const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
const { spawn } = require('node:child_process');

const SHA = /^[a-f0-9]{64}$/i;
const GIT = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/i;
const CODE = /^ARCH_[A-Z0-9_]{1,80}$/;
const MAX_OUTPUT = 2 * 1024 * 1024;
const MAX_ACTIONS = 10000;

function inside(parent, child) {
    const rel = path.relative(parent, child);
    return rel === '' || (!path.isAbsolute(rel) && rel !== '..' && !rel.startsWith('..' + path.sep));
}

async function fileDigest(file, max) {
    const handle = await fs.open(file, 'r');
    try {
        const st = await handle.stat();
        if (!st.isFile() || st.size > max) throw new Error('Fichier approuvé non valide.');
        const hash = crypto.createHash('sha256');
        let total = 0;
        for await (const chunk of handle.createReadStream({autoClose: false})) {
            total += chunk.length;
            if (total > max) throw new Error('Fichier approuvé trop volumineux.');
            hash.update(chunk);
        }
        return hash.digest('hex');
    } finally { await handle.close(); }
}

async function validateProfile(root, profile, otherRoots = []) {
    if(profile?.manifest)return validateManifestProfile(root,profile,otherRoots);
    return validatePins(root,profile,otherRoots);
}

async function validateManifestProfile(root, profile, otherRoots) {
    if(!path.isAbsolute(profile.manifest||'')||!SHA.test(profile.manifestSha256||''))throw new Error('Fichier d’approbation et empreinte complète requis.');
    const project=await fs.realpath(root), manifest=await fs.realpath(profile.manifest);
    const workspaceRoots=[project,...await Promise.all(otherRoots.map(p=>fs.realpath(p)))];
    if(workspaceRoots.some(r=>inside(r,manifest)))throw new Error('Le fichier d’approbation doit être hors des dépôts candidats.');
    const handle=await fs.open(manifest,'r');let bytes;
    try {
        const st=await handle.stat();
        if(!st.isFile()||st.size>1024*1024)throw new Error('Fichier d’approbation non valide.');
        const buffer=Buffer.alloc(st.size+1);
        const {bytesRead}=await handle.read(buffer,0,buffer.length,0);
        bytes=buffer.subarray(0,bytesRead);
        if(bytesRead!==st.size||crypto.createHash('sha256').update(bytes).digest('hex')!==profile.manifestSha256.toLowerCase())throw new Error('Empreinte du fichier d’approbation différente.');
    } finally {await handle.close();}
    let entries;try{entries=JSON.parse(bytes.toString('utf8'));}catch{throw new Error('Fichier d’approbation non valide.');}
    if(!Array.isArray(entries)||entries.length<1||entries.length>12)throw new Error('Fichier d’approbation non valide.');
    const matches=[];
    for(const entry of entries){
        if(!entry||!path.isAbsolute(entry.project||'')||!path.isAbsolute(entry.policy||'')||!GIT.test(entry.base_commit||'')||!SHA.test(entry.policy_sha256||''))throw new Error('Entrée d’approbation non valide.');
        const dir=await fs.realpath(entry.project);
        if(path.relative(project,dir)==='')matches.push(entry);
    }
    if(matches.length!==1)throw new Error('Ce projet n’est pas approuvé de manière unique dans le fichier.');
    const a=matches[0],p=await validatePins(project,{...profile,policy:a.policy,policySha256:a.policy_sha256,base:a.base_commit},otherRoots);
    return {...p,manifest,manifestSha256:profile.manifestSha256.toLowerCase()};
}
async function validatePins(root, profile, otherRoots = []) {
    if (!profile || !path.isAbsolute(profile.binary || '') || !path.isAbsolute(profile.policy || '') ||
        !SHA.test(profile.binarySha256 || '') || !SHA.test(profile.policySha256 || '') || !GIT.test(profile.base || '')) {
        throw new Error('Références approuvées absentes ou invalides.');
    }
    const project = await fs.realpath(root);
    const binary = await fs.realpath(profile.binary);
    const policy = await fs.realpath(profile.policy);
    const workspaceRoots = [project, ...await Promise.all(otherRoots.map(p => fs.realpath(p)))];
    if (workspaceRoots.some(r => inside(r,binary) || inside(r,policy))) {
        throw new Error('Le binaire et la politique doivent être hors des dépôts candidats.');
    }
    if (process.platform === 'win32' && path.extname(binary).toLowerCase() !== '.exe') {
        throw new Error('Choisissez un exécutable DevDoctor .exe, pas un script.');
    }
    if ((await fileDigest(binary, 100*1024*1024)) !== profile.binarySha256.toLowerCase()) {
        throw new Error('Empreinte du binaire différente : mise à jour ou fichier non approuvé.');
    }
    if ((await fileDigest(policy, 1024*1024)) !== profile.policySha256.toLowerCase()) {
        throw new Error('Empreinte de la politique différente : vérifier les règles approuvées.');
    }
    return { project, binary, policy, binarySha256:profile.binarySha256.toLowerCase(), policySha256:profile.policySha256.toLowerCase(), base:profile.base.toLowerCase() };
}

function safeCode(c) { return typeof c === 'string' && CODE.test(c) ? c : 'ARCH_UNKNOWN'; }
function safeText(s, max=512) { return typeof s === 'string' && s.length <= max && !/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/u.test(s) ? s : ''; }
function validCount(value) { return Number.isSafeInteger(value) && value >= 0; }

// Paths are consumed as data, never commands. Don't accept an absolute,
// traversing, control-bearing or cross-platform ambiguous path for locations
// or coverage output.
function safeRelative(relative) {
    return typeof relative === 'string' && !!safeText(relative) && !relative.startsWith('/') && !relative.includes('\\') &&
        !relative.includes(':') && !relative.split('/').some(p=>p===''||p==='.'||p==='..');
}

function parseCoverageDiagnostics(inv) {
    if (inv === undefined) return null;
    const invalid=()=>{throw new Error('Diagnostic de couverture stricte incohérent.');};
    const countFields=['files_total','files_omitted','baseline_files_total','current_files_total','directories_total','directories_omitted'];
    if(!inv||!countFields.every(k=>validCount(inv[k]))||!inv.files_total||typeof inv.baseline_scan_complete!=='boolean'||typeof inv.current_scan_complete!=='boolean')invalid();
    function paths(values) {
        if(!Array.isArray(values)||values.length>100||!values.every(safeRelative)||new Set(values).size!==values.length)invalid();
        return values;
    }
    const files=paths(inv.files), baselineFiles=paths(inv.baseline_files), currentFiles=paths(inv.current_files);
    const all=new Set(files), baseline=new Set(baselineFiles), current=new Set(currentFiles);
    if(inv.files_total-files.length!==inv.files_omitted||
       inv.baseline_files_total<baseline.size||inv.current_files_total<current.size||
       inv.baseline_files_total>inv.files_total||inv.current_files_total>inv.files_total||
       inv.files_total-inv.baseline_files_total>inv.current_files_total||
       ![...baseline,...current].every(f=>all.has(f))||files.some(f=>!baseline.has(f)&&!current.has(f)))invalid();
    if(!Array.isArray(inv.directories)||inv.directories.length>100||inv.directories_total-inv.directories.length!==inv.directories_omitted)invalid();
    const seenDirs=new Set(), seenFiles=new Set();let totalDirsFiles=0,totalDirsBaseline=0,totalDirsCurrent=0;
    const directories=inv.directories.map(d=>{
        const dirCount=['files_total','files_omitted','baseline_files_total','current_files_total','layer_choices_omitted'];
        if(!d||!dirCount.every(k=>validCount(d[k]))||(d.directory!=='.'&&!safeRelative(d.directory))||seenDirs.has(d.directory))invalid();
        seenDirs.add(d.directory);
        const dirFiles=paths(d.files);
        let visibleBaseline=0, visibleCurrent=0;
        for(const f of dirFiles){
            if(!all.has(f)||seenFiles.has(f)||path.posix.dirname(f)!==d.directory)invalid();
            seenFiles.add(f);
            if(baseline.has(f))visibleBaseline++;
            if(current.has(f))visibleCurrent++;
        }
        if(!dirFiles.length||d.files_total-dirFiles.length!==d.files_omitted||
           d.baseline_files_total<visibleBaseline||d.current_files_total<visibleCurrent||
           d.baseline_files_total>d.files_total||d.current_files_total>d.files_total||
           d.files_total-d.baseline_files_total>d.current_files_total||
           !Array.isArray(d.layer_choices)||d.layer_choices.length>50||
           !d.layer_choices.every(s=>typeof s==='string'&&/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(s))||
           new Set(d.layer_choices).size!==d.layer_choices.length||
           !Array.isArray(d.options)||d.options.length!==2||d.options[0]!=='classify'||d.options[1]!=='exclude')invalid();
        // Accumulate with subtraction checks to avoid integer overflow.
        if(d.files_total>inv.files_total-totalDirsFiles||
           d.baseline_files_total>inv.baseline_files_total-totalDirsBaseline||
           d.current_files_total>inv.current_files_total-totalDirsCurrent)invalid();
        totalDirsFiles+=d.files_total;totalDirsBaseline+=d.baseline_files_total;totalDirsCurrent+=d.current_files_total;
        return {directory:d.directory,files:dirFiles,filesTotal:d.files_total,filesOmitted:d.files_omitted,
            baselineFilesTotal:d.baseline_files_total,currentFilesTotal:d.current_files_total,
            layers:d.layer_choices,layersOmitted:d.layer_choices_omitted};
    });
    if(seenFiles.size!==all.size||(!inv.directories_omitted&&(totalDirsFiles!==inv.files_total||
       totalDirsBaseline!==inv.baseline_files_total||totalDirsCurrent!==inv.current_files_total)))invalid();
    return {files,filesTotal:inv.files_total,filesOmitted:inv.files_omitted,baselineFiles,baselineFilesTotal:inv.baseline_files_total,
        baselineScanComplete:inv.baseline_scan_complete,currentFiles,currentFilesTotal:inv.current_files_total,
        currentScanComplete:inv.current_scan_complete,directories,directoriesTotal:inv.directories_total,directoriesOmitted:inv.directories_omitted};
}

function parseItems(items) {
    if(!Array.isArray(items)||items.length>MAX_ACTIONS)throw new Error('Diagnostics invalides.');
    return items.map(a=>{
        if (!a || typeof a !== 'object') throw new Error('Diagnostic invalide.');
        return {code:safeCode(a.code), file:safeRelative(a.file)?a.file:'', line:Number.isSafeInteger(a.line)&&a.line>0&&a.line<=1000000?a.line:0,
            from:safeText(a.from,128), to:safeText(a.to,128), dependency:safeText(a.import,256)};
    });
}

function parseReport(raw, exitCode, profile) {
    let data;
    try { data = JSON.parse(raw); } catch { throw new Error('Rapport DevDoctor non valide.'); }
    if (!data || data.schema_version !== 1) throw new Error('Version de rapport DevDoctor inconnue.');
    if (data.status === 'error' && exitCode !== 0 && exitCode !== 10) {
        const details=data.error?.details;
        const ref=safeCode(details?.diagnostic_code);
        const error=new Error('Contrôle non terminé ('+ref+'). Vérifiez les références et l’environnement.');
        // Legacy errors have no aggregates. RC3 structural errors may include
        // observed paths even though comparison was blocked; retain the error.
        if(details?.files_total!==undefined)error.coverageDiagnostics=parseCoverageDiagnostics(details);
        error.diagnosticCode=ref;
        throw error;
    }
    if (data.command !== 'architecture.repair' || !['pass','failed'].includes(data.status) ||
        data.exit_code !== exitCode || (data.status === 'pass' ? exitCode !== 0 : exitCode !== 10)) {
        throw new Error('Résultat ou code de sortie incohérent.');
    }
    const r=data.result;
    const omitted=r?.actions_omitted===undefined?0:r.actions_omitted;
    if (!r || r.base_commit !== profile.base || r.policy_sha256 !== profile.policySha256 || r.current_tree !== 'working-tree' ||
        ![r.checked_files,r.existing_count,r.new_count,r.resolved_count,omitted].every(validCount) ||
        !Array.isArray(r.actions) || r.new_count-r.actions.length!==omitted || r.actions.length > MAX_ACTIONS ||
        (r.new_count === 0) !== (exitCode === 0)) {
        throw new Error('Rapport incomplet ou références incohérentes.');
    }
    const actions=parseItems(r.actions);
    const warnings=parseItems(r.warnings===undefined?[]:r.warnings);
    const coverageDiagnostics=parseCoverageDiagnostics(r.coverage_diagnostics);
    // Only the known strict-coverage aggregation can omit compact actions.
    // A successful comparison cannot have baseline strict-coverage findings.
    // Never turn omitted or unclassified checks into a successful result.
    if(coverageDiagnostics){
        const c=coverageDiagnostics;
        const visible=actions.filter(a=>a.code==='ARCH_COVERAGE_UNCLASSIFIED');
        const visibleFiles=new Set(visible.map(a=>a.file));
        if(data.status!=='failed'||!c.baselineScanComplete||!c.currentScanComplete||c.baselineFilesTotal!==0||
           c.currentFilesTotal!==c.filesTotal||c.filesTotal>r.new_count||
           omitted!==c.filesOmitted||visible.length!==c.currentFiles.length||visibleFiles.size!==visible.length||
           c.currentFiles.some(f=>!visibleFiles.has(f)))throw new Error('Agrégat de couverture incompatible avec le résultat.');
    }else if(omitted!==0){
        throw new Error('Diagnostics omis sans agrégat de couverture.');
    }
    let coverage=null;
    if(r.inventory!==undefined){
        const inv=r.inventory;
        const fields=['source_files','checked_files','unclassified_files','excluded_files','unsupported_files','rejected_files','limited_files','excluded_directory_count'];
        if(!inv||!['complete','partial'].includes(inv.scope_status)||!fields.every(k=>validCount(inv[k]))||inv.checked_files!==r.checked_files||
           inv.source_files!==inv.checked_files+inv.unclassified_files+inv.excluded_files+inv.unsupported_files+inv.rejected_files||inv.limited_files>inv.checked_files||
           (data.coverage_status!==undefined&&data.coverage_status!==inv.scope_status))throw new Error('Inventaire de couverture incohérent.');
        if(inv.scope_status==='complete'&&(!inv.checked_files||inv.unclassified_files+inv.unsupported_files+inv.rejected_files+inv.limited_files))throw new Error('Couverture annoncée complète mais incomplète.');
        coverage={status:inv.scope_status,total:inv.source_files,checked:inv.checked_files,unclassified:inv.unclassified_files,excluded:inv.excluded_files,unsupported:inv.unsupported_files,rejected:inv.rejected_files,limited:inv.limited_files,pruned:inv.excluded_directory_count};
    }
    if(coverageDiagnostics&&(!coverage||coverage.status!=='partial'||coverage.unclassified<coverageDiagnostics.filesTotal))throw new Error('Couverture stricte incompatible avec l’inventaire.');
    if(r.advisories!==undefined&&(!Array.isArray(r.advisories)||r.advisories.length>MAX_ACTIONS))throw new Error('Avertissements de comparaison invalides.');
    // Future engine notices are shown with their safe code, not silently
    // ignored; never display arbitrary advisory/repair messages.
    const advisories=(r.advisories||[]).map(a=>safeCode(a?.code));
    return { status:data.status, checked:r.checked_files, existing:r.existing_count, added:r.new_count, resolved:r.resolved_count, actions,
        actionsOmitted:omitted,warnings,coverage,coverageDiagnostics,advisories };
}

async function safeLocation(root, relative) {
    if (!safeRelative(relative)) return null;
    const target=path.resolve(root,...relative.split('/'));
    try {
        const canonical=await fs.realpath(target);
        if (!inside(root, canonical) || !(await fs.stat(canonical)).isFile()) return null;
        return canonical;
    } catch { return null; }
}

function childArgs(p) {
    if(p.manifest)return ['--project',p.project,'--format','agent-json','architecture','review-approved',p.manifest,p.manifestSha256];
    return ['--project',p.project,'--base',p.base,'--format','agent-json','architecture','review',p.policy,p.policySha256];
}

function runReview(p, token, spawnProcess=spawn, timeoutMs=180000) {
    return new Promise((resolve,reject)=>{
        if(token?.isCancellationRequested){reject(new Error('Contrôle annulé.'));return;}
        // Explicit arguments, no shell, no executable or policy from the repo.
        // Remove inherited shortcuts; the pinned values above are authoritative.
        // The caller keeps the executable in a trusted folder outside the project.
        const env={...process.env};
        for(const key of Object.keys(env))if(key.toUpperCase().startsWith('DEVDOCTOR_APPROVED_'))delete env[key];
        const child=spawnProcess(p.binary,childArgs(p),{cwd:path.dirname(p.binary),env,shell:false,windowsHide:true,stdio:['ignore','pipe','pipe']});
        let done=false, bytes=0, chunks=[], timer, sub;
        function complete(err,result){
            if(done)return;done=true;clearTimeout(timer);sub?.dispose();
            if(err)reject(err);else resolve(result);
        }
        function stop(message){complete(new Error(message));try{child.kill();}catch{}}
        child.stdout.on('data',chunk=>{
            if(done)return;bytes+=chunk.length;
            if(bytes>MAX_OUTPUT){stop('Rapport trop volumineux. Utilisez le terminal pour le contrôle détaillé.');return;}
            chunks.push(Buffer.from(chunk));
        });
        // Do not display raw stderr (may include environment/project data).
        child.stderr.on('data',chunk=>{if(!done){bytes+=chunk.length;if(bytes>MAX_OUTPUT)stop('Sortie du contrôle trop volumineuse.');}});
        child.once('error',()=>complete(new Error('Impossible de démarrer le binaire DevDoctor.')));
        child.once('close',(code)=>{
            if(done)return;
            try {complete(null,parseReport(Buffer.concat(chunks).toString('utf8'),code,p));}
            catch(err){complete(err);}
        });
        timer=setTimeout(()=>stop('Délai dépassé. Lancez le contrôle dans le terminal pour un grand projet.'),timeoutMs);
        sub=token?.onCancellationRequested(()=>stop('Contrôle annulé.'));
        if(done)sub?.dispose();
        if(token?.isCancellationRequested)stop('Contrôle annulé.');
    });
}

const guidance = Object.freeze({
    ARCH_DYNAMIC_IMPORT_UNVERIFIABLE:['Import dynamique calculé non vérifiable.','Utiliser une cible fixe ou un contrat de dépendance relu par le responsable.'],
    ARCH_HTTP_FORBIDDEN:['Appel HTTP direct dans une couche interdite.','Déplacer l’appel dans un adaptateur réseau derrière un port ; conserver les autorisations, les erreurs et les délais.'],
    ARCH_SQL_FORBIDDEN:['Requête SQL dans une couche interdite.','Déplacer le SQL dans un adaptateur derrière un port, en conservant les transactions et l’isolation des clients.'],
    ARCH_IMPORT_FORBIDDEN:['Dépendance technique interdite.','Utiliser un port ou une abstraction autorisée ; déplacer l’implémentation technique dans la couche prévue.'],
    ARCH_DEPENDENCY_FORBIDDEN:['Dépendance interdite entre couches.','Respecter la direction des dépendances et placer l’implémentation dans la couche autorisée.'],
    ARCH_CQRS_WRITE_FORBIDDEN:['Écriture interdite dans une projection de lecture.','Déplacer la mutation dans le côté commande, derrière un port.'],
    ARCH_CQRS_ORM_WRITE_FORBIDDEN:['Écriture ORM interdite dans une projection de lecture.','Déplacer la mutation dans le côté commande, derrière un port.'],
    ARCH_CONTEXT_EDGE_FORBIDDEN:['Dépendance interdite entre contextes.','Utiliser un contrat d’intégration approuvé.'],
    ARCH_CONTEXT_PRIVATE_IMPORT:['Import d’un élément privé d’un autre contexte.','Utiliser le contrat public déclaré du contexte cible.'],
    ARCH_COVERAGE_UNCLASSIFIED:['Source non classée dans le périmètre strict.','Classer la source dans une couche autorisée ou faire examiner une exclusion explicite.'],
    ARCH_IMPORT_CYCLE:['Dépendance circulaire.','Rompre le cycle par une abstraction autorisée.']
});
function explain(code) {return guidance[code]||['Violation à examiner.','Consulter le rapport complet et vérifier le périmètre avant toute correction.'];}
module.exports={inside,fileDigest,validateProfile,parseReport,safeLocation,childArgs,runReview,explain,SHA,GIT};
