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
    return { project, binary, policy, workspaceRoots, binarySha256:profile.binarySha256.toLowerCase(), policySha256:profile.policySha256.toLowerCase(), base:profile.base.toLowerCase() };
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

function parseReport(raw, exitCode, profile, quick=false) {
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
    // Legacy architecture reports may omit only the strict-coverage
    // aggregate. RC6 workflow.quick additionally caps all visible actions
    // at 100; omitted findings remain exact and never become successes.
    if(coverageDiagnostics){
        const c=coverageDiagnostics;
        const visible=actions.filter(a=>a.code==='ARCH_COVERAGE_UNCLASSIFIED');
        const visibleFiles=new Set(visible.map(a=>a.file));
        const commonInvalid=data.status!=='failed'||!c.baselineScanComplete||!c.currentScanComplete||
            c.baselineFilesTotal!==0||c.currentFilesTotal!==c.filesTotal||c.filesTotal>r.new_count||
            visibleFiles.size!==visible.length||visible.some(a=>!c.currentFiles.includes(a.file));
        if(commonInvalid)throw new Error('Agrégat de couverture incompatible avec le résultat.');
        if(quick){
            if(omitted<c.filesTotal-visible.length||actions.length>100||
               (omitted>c.filesOmitted&&actions.length!==100))throw new Error('Troncature rapide incohérente.');
        }else if(omitted!==c.filesOmitted||visible.length!==c.currentFiles.length||
            c.currentFiles.some(f=>!visibleFiles.has(f)))throw new Error('Agrégat de couverture incompatible avec le résultat.');
    }else if(omitted!==0){
        if(!quick||data.status!=='failed'||actions.length!==100||r.new_count<=100)
            throw new Error('Diagnostics omis sans agrégat de couverture.');
    }
    if(quick&&actions.length>100)throw new Error('Rapport rapide trop volumineux.');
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

// RC6 quick workflow is a different envelope: validate it independently,
// reuse the already strict architecture parser, and never reinterpret a
// partial/blocked result as a delivery certification.
function parseQuickReport(raw, exitCode, profile) {
    let data;
    try { data=JSON.parse(raw); } catch { throw new Error('Rapport rapide DevDoctor non valide.'); }
    const invalid=()=>{throw new Error('Rapport rapide incomplet ou références incohérentes.');};
    if(!data||data.schema_version!==1)invalid();
    if(data.status==='error'&&exitCode===2&&data.error?.code==='DD-USAGE')throw new Error('Le contrôle rapide exige le moteur DevDoctor RC6 approuvé. Vérifiez sa version et les références.');
    if(data.status==='error'&&exitCode===3){
        // Standard engine error, not a successfully observed quick result.
        const ref=safeCode(data.error?.details?.diagnostic_code);
        const error=new Error('Contrôle rapide non terminé ('+ref+'). Vérifiez les références et l’environnement.');
        if(data.error?.details?.files_total!==undefined)error.coverageDiagnostics=parseCoverageDiagnostics(data.error.details);
        error.diagnosticCode=ref;throw error;
    }
    const codes={pass:0,failed:10,blocked:14};
    if(data.command!=='workflow.quick'||!Object.prototype.hasOwnProperty.call(codes,data.status)||
       data.exit_code!==exitCode||codes[data.status]!==exitCode)invalid();
    const r=data.result;
    if(!r||r.status!==data.status||r.base_commit!==profile.base||r.policy_sha256!==profile.policySha256||
       r.delivery_certified!==false||!validCount(r.changed_count)||!validCount(r.duration_ms)||
       typeof r.changed_files_truncated!=='boolean'||!Array.isArray(r.changed_files)||
       r.changed_files.length!==Math.min(r.changed_count,50)||
       r.changed_files_truncated!==(r.changed_count>50)||!r.changed_files.every(safeRelative)||
       new Set(r.changed_files).size!==r.changed_files.length)invalid();
    const tree=r.worktree_sha256;
    if(data.status==='blocked'){
        if(tree!==undefined&&tree!==''&&(typeof tree!=='string'||!SHA.test(tree)))invalid();
    }else if(typeof tree!=='string'||!SHA.test(tree))invalid();
    if(r.reason!==undefined&&typeof r.reason!=='string')invalid();
    const expectedNext={pass:'run_approved_tests_and_full_gate',failed:'correct_then_recheck'};
    if(data.status!=='blocked'&&(r.next_action!==expectedNext[data.status]||(r.reason&&!(data.status==='pass'&&r.reason==='partial_coverage_advisory'))))invalid();
    let reason=data.status==='pass'?(r.reason||''):'';
    if(data.status==='blocked'){
        if(typeof r.reason!=='string'||(!/^[a-z][a-z0-9_]{0,80}$/.test(r.reason)&&!CODE.test(r.reason)))invalid();
        reason=r.reason;
    }
    let arch=null;
    if(r.architecture!=null){
        const a=r.architecture;
        if(!a||!GIT.test(a.head_commit||'')||!validCount(a.new_count))invalid();
        const nestedStatus=a.new_count===0?'pass':'failed',nestedExit=a.new_count===0?0:10;
        arch=parseReport(JSON.stringify({schema_version:1,command:'architecture.repair',status:nestedStatus,exit_code:nestedExit,result:a}),nestedExit,profile,true);
        if(!arch.coverage)invalid();
        if((data.status==='pass'&&(arch.added!==0||((arch.coverage.status==='partial')!==(reason==='partial_coverage_advisory'))))||(data.status==='failed'&&arch.added===0))invalid();
        if(data.status==='blocked'&&(arch.added!==0||!((arch.coverage.status==='partial'&&reason==='partial_coverage')||(arch.coverage.status==='complete'&&reason==='baseline_partial_coverage_changed'))||r.next_action!=='review_scope'))invalid();
    }else if(data.status!=='blocked'||r.next_action!=='stop_and_review')invalid();
    const quick={status:data.status,exitCode,base:r.base_commit,policySha256:r.policy_sha256,
        worktreeSha256:typeof tree==='string'&&SHA.test(tree)?tree.toLowerCase():'',
        changedCount:r.changed_count,changedFiles:r.changed_files.slice(),truncated:r.changed_files_truncated,
        durationMs:r.duration_ms,deliveryCertified:false,reason,nextAction:r.next_action};
    // Copy only validated data, not raw engine text (which may contain
    // candidate-controlled import names or arbitrary messages). The agent
    // receives the same workflow identity, explicit projection label,
    // counts and actionable relative file/line data, never trusted paths.
    const clipboard={schema_version:1,command:'workflow.quick',status:data.status,exit_code:exitCode,
        projection:'vscode-validated-compact',result:{status:data.status,base_commit:quick.base,
            policy_sha256:quick.policySha256,worktree_sha256:quick.worktreeSha256,
            changed_count:quick.changedCount,changed_files:quick.changedFiles,
            changed_files_truncated:quick.truncated,duration_ms:quick.durationMs,delivery_certified:false,
            ...(quick.reason?{reason:quick.reason}:{}),next_action:quick.nextAction,
            architecture:arch?compactArchitecture(arch,r.architecture,profile):null}};
    return {...(arch||{checked:0,existing:0,added:0,resolved:0,actions:[],actionsOmitted:0,warnings:[],coverage:null,coverageDiagnostics:null,advisories:[]}),
        status:data.status,quick,architectureAvailable:!!arch,agentReport:clipboard};
}
const quickReasons=Object.freeze({
    repository_root_required:'Ouvrez la racine du dépôt Git approuvé.',
    worktree_fingerprint_unavailable:'Impossible de vérifier l’état des fichiers du projet.',
    git_changes_unavailable:'Impossible d’identifier les modifications depuis la référence.',
    worktree_changed_during_review:'Des fichiers ont changé pendant le contrôle : relancez-le.',
    approval_changed_or_unavailable:'L’approbation ou la politique a changé ; le responsable doit vérifier les références.',
    partial_coverage:'Couverture partielle : le responsable doit examiner le périmètre avant de conclure.',
    partial_coverage_advisory:'Couverture partielle hors modifications : avis, pas une certification.',
    baseline_partial_coverage_changed:'Un fichier non couvert par la référence a été modifié ou supprimé.'
});
function explainQuickReason(code){
    return quickReasons[code]||(CODE.test(code||'')?'Analyse architecturale non vérifiée ('+code+').':'Motif technique à examiner dans le rapport DevDoctor.');
}

function compactArchitecture(arch,raw,profile){
    const items=values=>values.map(a=>({code:a.code,file:a.file,line:a.line,from:a.from,to:a.to,import:a.dependency}));
    const c=arch.coverage;
    const result={base_commit:profile.base,head_commit:raw.head_commit.toLowerCase(),
        policy_sha256:profile.policySha256,current_tree:'working-tree',
        checked_files:arch.checked,existing_count:arch.existing,new_count:arch.added,resolved_count:arch.resolved,
        actions:items(arch.actions),actions_omitted:arch.actionsOmitted,warnings:items(arch.warnings),
        advisories:arch.advisories.map(code=>({code})),
        inventory:{scope_status:c.status,source_files:c.total,checked_files:c.checked,
            unclassified_files:c.unclassified,excluded_files:c.excluded,unsupported_files:c.unsupported,
            rejected_files:c.rejected,limited_files:c.limited,excluded_directory_count:c.pruned}};
    if(arch.coverageDiagnostics){
        const d=arch.coverageDiagnostics;
        result.coverage_diagnostics={files:d.files,files_total:d.filesTotal,files_omitted:d.filesOmitted,
            baseline_files:d.baselineFiles,baseline_files_total:d.baselineFilesTotal,baseline_scan_complete:d.baselineScanComplete,
            current_files:d.currentFiles,current_files_total:d.currentFilesTotal,current_scan_complete:d.currentScanComplete,
            directories:d.directories.map(dir=>({directory:dir.directory,files:dir.files,files_total:dir.filesTotal,
                files_omitted:dir.filesOmitted,baseline_files_total:dir.baselineFilesTotal,current_files_total:dir.currentFilesTotal,
                layer_choices:dir.layers,layer_choices_omitted:dir.layersOmitted,options:['classify','exclude']})),
            directories_total:d.directoriesTotal,directories_omitted:d.directoriesOmitted};
    }
    return result;
}
function quickArgs(p){
    if(!path.isAbsolute(p.manifest||'')||!SHA.test(p.manifestSha256||''))throw new Error('Le contrôle rapide exige un fichier d’approbation Studio épinglé. Configurez les références du projet.');
    return ['--project',p.project,'--format','agent-json','workflow','quick',p.manifest,p.manifestSha256];
}
async function quickEnvironment(p){
    const env={...process.env};
    const workspaceRoots=p.workspaceRoots||[p.project];
    for(const key of Object.keys(env)){
        const name=key.toUpperCase();
        if(name.startsWith('DEVDOCTOR_APPROVED_')||name.startsWith('GIT_')||
            (name.startsWith('PYTHON')||name.startsWith('DYLD_')||['NODE_OPTIONS','NODE_PATH','LD_PRELOAD','LD_LIBRARY_PATH','LD_AUDIT','GCONV_PATH','BASH_ENV','ENV'].includes(name)))delete env[key];
        else if(name==='PATH'){
            const entries=[];
            for(const value of (env[key]||'').split(path.delimiter)){
                const literal=value.trim().replace(/^"(.*)"$/,'$1');
                if(!path.isAbsolute(literal))continue;
                try{
                    const canonical=await fs.realpath(literal);
                    if(workspaceRoots.every(root=>!inside(root,canonical))&&(await fs.stat(canonical)).isDirectory())entries.push(canonical);
                }catch{}
            }
            // Never inherit an empty/relative PATH entry (which can resolve
            // executables from an audited working directory).
            env[key]=entries.join(path.delimiter);
        }else if(name==='DEVDOCTOR_TYPESCRIPT_MODULE'){
            let canonical;
            try{canonical=path.isAbsolute(env[key]||'')?await fs.realpath(env[key]):null;}catch{}
            if(!canonical||workspaceRoots.some(root=>inside(root,canonical)))throw new Error('Le fournisseur TypeScript doit être installé et approuvé hors des dépôts candidats.');
            env[key]=canonical;
        }
    }
    return env;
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

function runPinned(p,args,parser,env,token,spawnProcess=spawn,timeoutMs=180000) {
    return new Promise((resolve,reject)=>{
        if(token?.isCancellationRequested){reject(new Error('Contrôle annulé.'));return;}
        // Explicit arguments, no shell, no executable or policy from the repo.
        // Remove inherited shortcuts; the pinned values above are authoritative.
        // The caller keeps the executable in a trusted folder outside the project.
        const child=spawnProcess(p.binary,args,{cwd:path.dirname(p.binary),env,shell:false,windowsHide:true,stdio:['ignore','pipe','pipe']});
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
            try {complete(null,parser(Buffer.concat(chunks).toString('utf8'),code,p));}
            catch(err){complete(err);}
        });
        timer=setTimeout(()=>stop('Délai dépassé. Lancez le contrôle dans le terminal pour un grand projet.'),timeoutMs);
        sub=token?.onCancellationRequested(()=>stop('Contrôle annulé.'));
        if(done)sub?.dispose();
        if(token?.isCancellationRequested)stop('Contrôle annulé.');
    });
}

function runReview(p, token, spawnProcess=spawn, timeoutMs=180000) {
    const env={...process.env};
    for(const key of Object.keys(env))if(key.toUpperCase().startsWith('DEVDOCTOR_APPROVED_'))delete env[key];
    return runPinned(p,childArgs(p),parseReport,env,token,spawnProcess,timeoutMs);
}
async function runQuick(p,token,spawnProcess=spawn,timeoutMs=180000,checkTrust=()=>{}){
    const args=quickArgs(p);
    const env=await quickEnvironment(p);
    checkTrust();
    return runPinned(p,args,parseQuickReport,env,token,spawnProcess,timeoutMs);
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
module.exports={inside,fileDigest,validateProfile,parseReport,parseQuickReport,safeLocation,childArgs,quickArgs,runReview,runQuick,quickEnvironment,explainQuickReason,explain,SHA,GIT};
