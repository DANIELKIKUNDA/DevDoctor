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
            const report=await vscode.window.withProgress({location:vscode.ProgressLocation.Notification,title:'DevDoctor : contrôle frais d’architecture',cancellable:true},(_,token)=>core.runReview(p,token));
            if(current!==epoch){vscode.window.showWarningMessage('Le projet a changé pendant le contrôle : relancez DevDoctor.');return;}
            const grouped=new Map();out.clear();
            out.appendLine('DevDoctor — '+new Date().toLocaleString());
            out.appendLine(report.status==='pass'?'Aucune nouvelle violation dans le périmètre analysé.':'Nouvelles violations : livraison à bloquer.');
            if(report.coverage){
                const c=report.coverage;
                out.appendLine('Couverture '+(c.status==='partial'?'PARTIELLE':'des sources reconnues')+' : '+c.checked+'/'+c.total+' analysées ; '+c.unclassified+' non classées, '+c.excluded+' exclues, '+c.unsupported+' non prises en charge, '+c.rejected+' non analysables et '+c.limited+' en analyse limitée.');
                if(c.pruned)out.appendLine(c.pruned+' dossier(s) techniques ignorés (nombre de fichiers non connu).');
            }else out.appendLine('Couverture globale non fournie par cette ancienne version du moteur.');
            const warningText={ARCH_SAME_SOURCE:'Référence identique : aucun nouveau code comparé.',ARCH_LOCAL_MAIN_BEHIND:'Code en retard sur main locale.',ARCH_LOCAL_MAIN_DIVERGENCE:'Code divergent de main locale.'};
            for(const code of report.advisories)out.appendLine('ATTENTION : '+warningText[code]);
            out.appendLine('Fichiers : '+report.checked+' | Préexistants : '+report.existing+' | Nouveaux : '+report.added+' | Résolus : '+report.resolved);
            out.appendLine('Les signalements préexistants restent à examiner. Ce rapport est un instantané, pas une certification métier.');
            for(const a of report.actions){
                const [title,advice]=core.explain(a.code);
                const message=title+' '+advice;
                out.appendLine([a.file,a.line?'ligne '+a.line:'',title,advice].filter(Boolean).join(' | '));
                const file=await core.safeLocation(p.project,a.file);
                if(file&&a.line){
                    const uri=vscode.Uri.file(file);
                    const range=new vscode.Range(a.line-1,0,a.line-1,1);
                    const issue=new vscode.Diagnostic(range,message,vscode.DiagnosticSeverity.Error);
                    issue.source='DevDoctor';issue.code=a.code;
                    if(!grouped.has(file))grouped.set(file,{uri,issues:[]});
                    grouped.get(file).issues.push(issue);
                }
            }
            if(current!==epoch){clear();out.appendLine('Résultat périmé : des modifications ont été détectées.');vscode.window.showWarningMessage('Le projet a changé : relancez DevDoctor.');return;}
            for(const {uri,issues} of grouped.values())diagnostics.set(uri,issues);
            out.show(true);
            const uncertain=!report.coverage||report.coverage.status==='partial'||report.advisories.length>0;
            const msg=report.status==='pass'?(uncertain?'DevDoctor : aucune nouvelle violation dans le périmètre analysé, voir les limites dans Sortie.':'DevDoctor : aucune nouvelle violation.'): 'DevDoctor : '+report.added+' nouvelle(s) violation(s). Consultez Problèmes.';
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
