'use strict';
const vscode=require('vscode');
const core=require('./core');

function activate(context){
    const out=vscode.window.createOutputChannel('DevDoctor');
    const diagnostics=vscode.languages.createDiagnosticCollection('devdoctor');
    context.subscriptions.push(out,diagnostics);
    let busy=false, epoch=0;
    function clear(){epoch++;diagnostics.clear();}
    function roots(){
        const folders=vscode.workspace.workspaceFolders||[];
        if(!vscode.workspace.isTrusted)throw Error('Ouvrez uniquement un espace de travail de confiance.');
        if(!folders.length||folders.some(f=>f.uri.scheme!=='file'))throw Error('Ouvrez un dossier local Git.');
        return folders;
    }
    async function choose(){
        const folders=roots();
        const current=vscode.window.activeTextEditor&&vscode.workspace.getWorkspaceFolder(vscode.window.activeTextEditor.document.uri);
        if(folders.length===1)return folders[0];
        const choice=await vscode.window.showQuickPick(folders.map(f=>({label:f.name,description:f.uri.fsPath,folder:f})),{placeHolder:current?'Choisir le dépôt à contrôler (éditeur actif : '+current.name+')':'Choisir le dépôt à contrôler'});
        return choice?.folder;
    }
    const key=f=>'devdoctor.approved.v1:'+f.uri.toString();
    async function pickFile(title){
        const result=await vscode.window.showOpenDialog({title,canSelectFiles:true,canSelectFolders:false,canSelectMany:false,openLabel:'Choisir'});
        return result?.[0]?.scheme==='file'?result[0].fsPath:undefined;
    }
    async function pin(prompt,pattern){
        const value=await vscode.window.showInputBox({prompt,ignoreFocusOut:true,validateInput:v=>pattern.test(v.trim())?undefined:'Empreinte complète requise.'});
        return value?.trim().toLowerCase();
    }
    async function guarded(fn){
        try{await fn();}
        catch(e){vscode.window.showErrorMessage(e instanceof Error?e.message:'Erreur DevDoctor.');}
    }
    async function configure(){
        const folder=await choose();if(!folder)return;
        const binary=await pickFile('Choisir le binaire DevDoctor approuvé (hors du projet)');if(!binary)return;
        const binarySha256=await pin('SHA-256 approuvé du binaire, communiqué par le distributeur',core.SHA);if(!binarySha256)return;
        const manifest=await pickFile('Choisir le fichier JSON d’approbation créé dans DevDoctor Studio (hors du projet)');if(!manifest)return;
        const manifestSha256=await pin('SHA-256 approuvé du fichier JSON affiché dans Studio',core.SHA);if(!manifestSha256)return;
        const profile=await core.validateProfile(folder.uri.fsPath,{binary,binarySha256,manifest,manifestSha256},roots().map(f=>f.uri.fsPath));
        const ok=await vscode.window.showWarningMessage('Enregistrer ces références approuvées pour '+folder.name+' ? Aucun contrôle ne sera lancé automatiquement.',{modal:true},'Enregistrer');
        if(ok!=='Enregistrer')return;
        await context.globalState.update(key(folder),profile);
        clear();vscode.window.showInformationMessage('DevDoctor : références enregistrées localement.');
    }
    function printCoverageDiagnostics(c){
        if(!c)return;
        out.appendLine('Couverture stricte : '+c.filesTotal+' fichier(s) non classé(s), '+c.directoriesTotal+' dossier(s).');
        out.appendLine('Référence : '+c.baselineFilesTotal+' | Code actuel : '+c.currentFilesTotal+' (chemins uniques).');
        if(!c.baselineScanComplete||!c.currentScanComplete)out.appendLine('ATTENTION : analyse incomplète ; ces nombres sont des minimums observés.');
        const baseline=new Set(c.baselineFiles),current=new Set(c.currentFiles);
        for(const d of c.directories){
            out.appendLine('Dossier '+d.directory+' : '+d.filesTotal+' fichier(s).');
            for(const file of d.files){
                const origin=baseline.has(file)?(current.has(file)?'référence et code actuel':'référence'):'code actuel';
                out.appendLine('  '+file+' ('+origin+')');
            }
            if(d.filesOmitted)out.appendLine('  '+d.filesOmitted+' fichier(s) non affiché(s).');
            out.appendLine('  Choix à faire valider : classer dans une couche'+(d.layers.length?' ('+d.layers.join(', ')+')':'')+
                (d.layersOmitted?' et '+d.layersOmitted+' autre(s)':'')+' ou exclure explicitement si le fichier est réellement hors périmètre.');
        }
        if(c.filesOmitted||c.directoriesOmitted)out.appendLine('Non affichés : '+c.filesOmitted+' fichier(s), '+c.directoriesOmitted+' dossier(s).');
        out.appendLine('Aucune référence ni politique n’a été modifiée. Le responsable doit relire et approuver les propositions.');
    }
    async function addDiagnostic(grouped,p,a,severity){
        const [title,advice]=core.explain(a.code);
        const file=await core.safeLocation(p.project,a.file);
        if(file&&(a.line||a.code==='ARCH_COVERAGE_UNCLASSIFIED')){
            const uri=vscode.Uri.file(file),line=a.line?a.line-1:0;
            const range=new vscode.Range(line,0,line,1);
            const message=title+' '+advice+(a.line?'':' (Fichier entier : aucune ligne précise.)');
            const issue=new vscode.Diagnostic(range,message,severity);
            issue.source='DevDoctor';issue.code=a.code;
            if(!grouped.has(file))grouped.set(file,{uri,issues:[]});
            grouped.get(file).issues.push(issue);
        }
    }
    async function review(){
        if(busy){vscode.window.showInformationMessage('Un contrôle DevDoctor est déjà en cours.');return;}
        const folder=await choose();if(!folder)return;
        if(busy)return;
        if(vscode.workspace.textDocuments.some(doc=>doc.isDirty&&doc.uri.scheme==='file'&&vscode.workspace.getWorkspaceFolder(doc.uri)?.uri.toString()===folder.uri.toString())){
            vscode.window.showWarningMessage('Enregistrez vos fichiers avant le contrôle DevDoctor.');return;
        }
        const profile=context.globalState.get(key(folder));
        if(!profile){vscode.window.showWarningMessage('Configurez d’abord les références approuvées de ce projet.');return;}
        busy=true;clear();const current=epoch;
        try{
            const p=await core.validateProfile(folder.uri.fsPath,profile,roots().map(f=>f.uri.fsPath));
            // Re-check trust after asynchronous file reads.
            roots();
            let report;
            try{
                report=await vscode.window.withProgress({location:vscode.ProgressLocation.Notification,title:'DevDoctor : contrôle frais d’architecture',cancellable:true},(_,token)=>core.runReview(p,token));
            }catch(e){
                // A structural coverage error is still a blocking error. Its
                // observed current paths can be shown without pretending that
                // baseline approval or comparison succeeded.
                const c=e?.coverageDiagnostics;
                if(!c)throw e;
                if(current!==epoch){vscode.window.showWarningMessage('Le projet a changé pendant le contrôle : relancez DevDoctor.');return;}
                out.clear();out.appendLine('DevDoctor — CONTRÔLE NON TERMINÉ : livraison bloquée ('+e.diagnosticCode+').');
                printCoverageDiagnostics(c);
                const grouped=new Map();
                for(const file of c.currentFiles)await addDiagnostic(grouped,p,{file,line:0,code:'ARCH_COVERAGE_UNCLASSIFIED'},vscode.DiagnosticSeverity.Error);
                if(current!==epoch){clear();out.appendLine('Résultat périmé : des modifications ont été détectées.');return;}
                for(const {uri,issues} of grouped.values())diagnostics.set(uri,issues);
                out.show(true);
                vscode.window.showErrorMessage('DevDoctor : contrôle bloqué, '+c.filesTotal+' fichier(s) non classé(s) observés. Consultez Sortie.');
                return;
            }
            if(current!==epoch){vscode.window.showWarningMessage('Le projet a changé pendant le contrôle : relancez DevDoctor.');return;}
            const grouped=new Map();out.clear();
            out.appendLine('DevDoctor — '+new Date().toLocaleString());
            out.appendLine(report.status==='pass'?
                (!report.coverage||report.coverage.status==='partial'?'Aucune nouvelle violation dans le périmètre analysé. Contrôle partiel ou couverture inconnue.':'Aucune nouvelle violation dans le périmètre analysé.'):
                'Nouvelles violations : livraison à bloquer.');
            if(report.coverage){
                const c=report.coverage;
                out.appendLine('Couverture '+(c.status==='partial'?'PARTIELLE':'des sources reconnues')+' : '+c.checked+'/'+c.total+' analysées ; '+c.unclassified+' non classées, '+c.excluded+' exclues, '+c.unsupported+' non prises en charge, '+c.rejected+' non analysables et '+c.limited+' en analyse limitée.');
                if(c.pruned)out.appendLine(c.pruned+' dossier(s) techniques ignorés (nombre de fichiers non connu).');
            }else out.appendLine('Couverture globale non fournie par cette ancienne version du moteur.');
            const warningText={ARCH_SAME_SOURCE:'Référence identique : aucun nouveau code comparé.',ARCH_LOCAL_MAIN_BEHIND:'Code en retard sur main locale.',ARCH_LOCAL_MAIN_DIVERGENCE:'Code divergent de main locale.',
                ARCH_POLICY_RECURSIVE_PATTERNS_MISSING:'Motifs des futurs modules absents ou incomplets.',
                ARCH_POLICY_PORTS_UNCLASSIFIED:'Des dossiers ports peuvent rester hors des couches.',
                ARCH_POLICY_INTERFACE_SQL_MISSING:'Contrôle SQL dans les interfaces absent.',
                ARCH_POLICY_DOCUMENT_EXPORT_MISSING:'Protection PDF/Excel dans les couches métier incomplète.',
                ARCH_POLICY_STRICT_SCOPE_MISSING:'Périmètre strict absent ; les fichiers non classés ne bloquent pas ce contrôle.',
                ARCH_POLICY_DYNAMIC_IMPORTS_MISSING:'Contrôle des imports dynamiques absent.'};
            for(const code of report.advisories)out.appendLine('ATTENTION : '+(warningText[code]||'Avertissement du moteur ('+code+'). Consultez le rapport détaillé.'));
            out.appendLine('Fichiers : '+report.checked+' | Préexistants : '+report.existing+' | Nouveaux : '+report.added+' | Résolus : '+report.resolved);
            out.appendLine('Les signalements préexistants restent à examiner. Ce rapport est un instantané, pas une certification métier.');
            printCoverageDiagnostics(report.coverageDiagnostics);
            if(report.actionsOmitted)out.appendLine(report.actionsOmitted+' action(s) non affichée(s) ; le total des violations reste '+report.added+'.');
            if(report.warnings.length)out.appendLine('Avertissements non bloquants : '+report.warnings.length+'. Ils restent à examiner.');
            for(const [items,severity,isWarning] of [[report.actions,vscode.DiagnosticSeverity.Error,false],[report.warnings,vscode.DiagnosticSeverity.Warning,true]]){
                for(const a of items){
                    const [title,advice]=core.explain(a.code);
                    if(isWarning||!report.coverageDiagnostics||a.code!=='ARCH_COVERAGE_UNCLASSIFIED'){
                        out.appendLine([isWarning?'AVERTISSEMENT':'',a.file,a.line?'ligne '+a.line:'',title,advice].filter(Boolean).join(' | '));
                    }
                    await addDiagnostic(grouped,p,a,severity);
                }
            }
            if(current!==epoch){clear();out.appendLine('Résultat périmé : des modifications ont été détectées.');vscode.window.showWarningMessage('Le projet a changé : relancez DevDoctor.');return;}
            for(const {uri,issues} of grouped.values())diagnostics.set(uri,issues);
            out.show(true);
            const uncertain=!report.coverage||report.coverage.status==='partial'||report.advisories.length>0||report.warnings.length>0||report.actionsOmitted>0;
            const msg=report.status==='pass'?(uncertain?'DevDoctor : aucune nouvelle violation dans le périmètre analysé ; limites et avertissements dans Sortie.':'DevDoctor : aucune nouvelle violation.'):
                'DevDoctor : '+report.added+' nouvelle(s) violation(s). Livraison à bloquer.'+(report.actionsOmitted?' '+report.actionsOmitted+' non affichée(s).':'')+' Consultez Problèmes et Sortie.';
            if(report.status==='pass'&&!uncertain)vscode.window.showInformationMessage(msg);else vscode.window.showWarningMessage(msg);
        }finally{busy=false;}
    }
    context.subscriptions.push(
        vscode.commands.registerCommand('devdoctor.configure',()=>guarded(configure)),
        vscode.commands.registerCommand('devdoctor.review',()=>guarded(review)),
        vscode.commands.registerCommand('devdoctor.clear',()=>{clear();out.clear();}),
        vscode.commands.registerCommand('devdoctor.forget',()=>guarded(async()=>{const f=await choose();if(f){await context.globalState.update(key(f),undefined);clear();vscode.window.showInformationMessage('Références locales oubliées.');}})),
        // No commands run on edits. Invalidate visible diagnostics when VS Code
        // observes changes; external edits to closed files may remain unnoticed.
        vscode.workspace.onDidChangeTextDocument(e=>{if(e.contentChanges.length&&vscode.workspace.getWorkspaceFolder(e.document.uri))clear();}),
        vscode.workspace.onDidCreateFiles(clear),vscode.workspace.onDidDeleteFiles(clear),vscode.workspace.onDidRenameFiles(clear),vscode.workspace.onDidChangeWorkspaceFolders(clear)
    );
}
function deactivate(){ }
module.exports={activate,deactivate};
