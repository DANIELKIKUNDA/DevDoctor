"use strict";
const $ = id => document.getElementById(id);
let lang = "", picker = true, native = false, alive = true, detected = [];
let view = home; // draws the current page again, with what the user already chose
const t = (fr, en) => lang === "en" ? en : fr;
const tx = pair => pair[lang === "en" ? 1 : 0];

// A line never breaks inside « … » or before a French colon.
const tidy = text => lang === "en" ? text : text.replace(/« /g, "«\u00a0").replace(/ ([»:;?!])/g, "\u00a0$1");

function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === "class") node.className = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node[key] = value;
  }
  node.append(...children.flat().filter(c => c !== null && c !== undefined && c !== false).map(c => typeof c === "string" ? tidy(c) : c));
  return node;
}
const drawings = {
  create: "M4 4h16v16H4zM12 8.5v7M8.5 12h7", shield: "M12 3l7.5 2.8v5.7c0 4.6-3.1 7.9-7.5 9.5-4.4-1.6-7.5-4.9-7.5-9.5V5.8zM8.8 12l2.3 2.3 4.3-4.6",
  again: "M19.5 12a7.5 7.5 0 1 1-2.2-5.3M19.5 3.5v4h-4", copy: "M9 9h10.5v11.5H9zM5.5 15H4V3.5h11V5", ok: "M5 12.5l4.5 4.5L19.5 7",
  warn: "M12 4l9 16H3zM12 10v4.5M12 17v.1", info: "M12 3.5a8.5 8.5 0 1 0 0 17 8.5 8.5 0 0 0 0-17zM12 11v5M12 8v.1", folder: "M3.5 6.5h6l2 2.5h9v10h-17z", tune: "M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4",
};
function icon(name) {
  const ns = "http://www.w3.org/2000/svg", node = document.createElementNS(ns, "svg"), path = document.createElementNS(ns, "path");
  node.setAttribute("viewBox", "0 0 24 24"); node.setAttribute("class", "icon"); node.setAttribute("aria-hidden", "true");
  path.setAttribute("d", drawings[name]); node.append(path);
  return node;
}
function show(...nodes) {
  const actions = nodes.some(n => n && n.classList?.contains("actions"));
  $("main").replaceChildren(...nodes.filter(Boolean), ...(actions ? [] : [el("div", {class: "end"})]));
}
function enter(draw) {
  view = draw; draw();
  window.scrollTo(0, 0); $("main").focus({preventScroll: true});
}
function say(text, good = false) { $("message").textContent = text; $("message").hidden = !text; $("message").classList.toggle("good", good); }
const button = (kind, label, onclick, props = {}, picture = "") => el("button", {type: "button", class: kind, onclick, ...props}, picture && icon(picture), label);

async function call(name, data = {}, waiting = "") {
  say("");
  const controls = [...document.querySelectorAll("button,input")].filter(c => !c.disabled);
  controls.forEach(c => c.disabled = true);
  $("wait").lastElementChild.textContent = waiting; $("wait").hidden = !waiting;
  try {
    const reply = await fetch("api/" + name, {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify({lang, ...data})});
    if (!reply.ok) throw Error((await reply.text()).trim().replace(/^./, c => c.toUpperCase()));
    return reply.status === 204 ? {} : await reply.json();
  } catch (e) {
    say(e instanceof TypeError ? t("DevDoctor est fermé. Lancez-le de nouveau, puis utilisez la nouvelle page.", "DevDoctor is closed. Start it again, then use the new page.") : e.message);
    return null;
  } finally {
    controls.forEach(c => c.disabled = false);
    $("wait").hidden = true;
  }
}
const asking = () => native ? t("Répondez dans la fenêtre qui vient de s’ouvrir.", "Answer in the window that just opened.") : t("Un instant…", "One moment…");
const choosing = () => picker ? t("Choisissez le dossier dans la fenêtre qui vient de s’ouvrir.", "Choose the folder in the window that just opened.") : t("Lecture du dossier…", "Reading the folder…");

function when(time) {
  const date = new Date(time), day = d => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const hour = date.toLocaleTimeString(lang, {hour: "2-digit", minute: "2-digit"}), days = Math.round((day(new Date()) - day(date)) / 864e5);
  if (days === 0) return t("aujourd’hui à ", "today at ") + hour;
  if (days === 1) return t("hier à ", "yesterday at ") + hour;
  return date.toLocaleDateString(lang, {day: "numeric", month: "long", year: "numeric"}) + t(" à ", " at ") + hour;
}
const headline = state => ({green: t("Aucun nouveau problème dans les fichiers contrôlés.", "No new problem in the checked files."),
  orange: t("Certains éléments nécessitent votre attention.", "Some points need your attention."), red: t("Des règles de votre projet ne sont pas respectées.", "Some rules of your project are not respected.")})[state];
const colour = state => ({green: t("Vert", "Green"), orange: "Orange", red: t("Rouge", "Red")})[state];

function chrome() {
  document.documentElement.lang = lang;
  $("lang").textContent = t("English", "Français");
  $("quit").textContent = t("Fermer", "Close");
}

/* Home */
async function home() {
  const data = await call("home");
  if (!data) return;
  const licence = data.licence;
  lang = data.lang; picker = data.picker; native = data.native; detected = data.detected;
  chrome();
  // Said before a form is filled in, not after.
  const unlocked = act => () => {
    if (!licence || licence.state === "active" || licence.days > 0) return act();
    say(t("L’essai gratuit est terminé. Entrez d’abord votre clé.", "The free trial is over. Enter your key first."));
    window.scrollTo(0, 0); $("licence").querySelector("details").open = true; $("key").focus();
  };
  enter(() => {
    show(
      licence && licence.state !== "active" && licencePanel(licence),
      el("h1", {}, t("Que voulez-vous faire ?", "What do you want to do?")),
      !data.projects.length && el("p", {class: "lead"}, t("Vous décidez de l’architecture. Votre assistant IA programme. DevDoctor contrôle que vos décisions sont respectées.", "You decide the architecture. Your AI assistant writes the code. DevDoctor checks that your decisions are respected.")),
      el("div", {class: "start"},
        el("button", {type: "button", id: "new", onclick: unlocked(() => create({}))}, icon("create"), el("span", {class: "big"}, t("Créer un projet", "Create a project")), el("span", {}, t("Définissez votre architecture et vos règles avant de commencer à programmer.", "Define your architecture and your rules before you start programming."))),
        el("button", {type: "button", id: "existing", onclick: unlocked(existing)}, icon("shield"), el("span", {class: "big"}, t("Protéger un projet existant", "Protect an existing project")), el("span", {}, t("Analysez votre code et protégez votre architecture contre les nouvelles erreurs.", "Analyze your code and protect your architecture against new mistakes.")))),
      data.projects.length > 0 && el("h2", {}, t("Vos projets", "Your projects")),
      data.projects.length > 0 && el("ul", {class: "projects"}, ...data.projects.map(p => el("li", {},
        el("div", {}, el("strong", {}, p.name), el("small", {}, p.path)),
        el("div", {class: "state"}, el("i", {class: "lamp " + (p.last?.state || "")}),
          el("span", {}, p.last ? colour(p.last.state) + ", " + when(p.last.time) : t("Jamais contrôlé", "Never checked")),
          el("small", {}, protectionLine(p))),
        el("div", {class: "row"},
          button("second small open", t("Ouvrir", "Open"), () => open(p.id)),
          button("primary small check", t("Contrôler", "Check"), unlocked(() => check(p.id)), {}, "again"))))),
      el("div", {class: "about", id: "about"}, el("small", {}, "DevDoctor " + data.version + (licence?.state === "active" ? t(". Clé active pour ", ". Key active for ") + licence.holder + "." : ".")), button("link small", t("Chercher une mise à jour", "Look for an update"), update, {id: "update"}))
    );
  });
  return data.projects;
}
// The key is asked on the page, and is open from the start only when nothing works without it.
function licencePanel(s) {
  const over = s.days === 0, day = n => t(`${n} jour${n > 1 ? "s" : ""}`, `${n} day${n > 1 ? "s" : ""}`);
  const title = {
    other_machine: t("Cette clé appartient à un autre ordinateur.", "This key belongs to another computer."),
    outdated: t("Votre clé ne couvre pas cette version. Renouvelez-la, ou gardez la version précédente.", "Your key does not cover this version. Renew it, or keep the earlier version."),
  }[s.state] || (over ? t("L’essai gratuit est terminé.", "The free trial is over.") : t("Essai gratuit : ", "Free trial: ") + day(s.days) + t(s.days > 1 ? " restants." : " restant.", " left."));
  const input = el("textarea", {id: "key", rows: 3, spellcheck: false, autocomplete: "off"});
  const send = async () => {
    const next = await call("activate-key", {key: input.value.trim()}, t("Vérification de la clé…", "Checking the key…"));
    if (!next) return;
    await home();
    say(t("Merci ! Votre clé est active sur cet ordinateur.", "Thank you! Your key is active on this computer."), true);
  };
  return el("section", {class: "licence" + (over ? " over" : ""), id: "licence"},
    el("p", {class: "state"}, icon(over ? "warn" : "info"), el("b", {}, title)),
    over && el("p", {}, t("Rien n’est contrôlé pour le moment. Vos projets et vos commits ne sont pas bloqués.", "Nothing is checked for now. Your projects and your commits are not blocked.")),
    el("details", {open: over}, el("summary", {}, t("Entrer ma clé", "Enter my key")),
      s.machine && el("p", {}, t("Code de cet ordinateur, à envoyer pour recevoir votre clé : ", "Code of this computer, to send to get your key: "), el("code", {id: "machine"}, s.machine)),
      s.machine && button("second small", t("Copier le code", "Copy the code"), e => copy(e.currentTarget, s.machine, t("Le code est copié. Envoyez-le à votre vendeur.", "The code is copied. Send it to your seller.")), {id: "copy-machine"}, "copy"),
      el("p", {}, el("small", {}, t("Pas encore de clé ? Écrivez-nous depuis ", "No key yet? Write to us from "), el("a", {href: "https://volcanotech.app", target: "_blank", rel: "noopener noreferrer"}, "volcanotech.app"), ".")),
      el("label", {htmlFor: "key"}, t("Collez votre clé complète", "Paste your complete key")), input,
      button("primary", t("Activer DevDoctor", "Activate DevDoctor"), send, {id: "activate-key"})));
}
async function update() {
  const a = await call("update", {}, t("Question à GitHub…", "Asking GitHub…"));
  if (!a) return;
  if (!a.newer) return say(a.latest ? t("Vous avez la dernière version.", "You have the latest version.") : t("Aucune version n’est encore publiée.", "No version is published yet."), true);
  $("about").replaceChildren(el("span", {}, t("Nouvelle version : ", "New version: ") + a.latest), el("a", {href: a.page, target: "_blank", rel: "noopener noreferrer"}, t("Ouvrir la page de téléchargement", "Open the download page")));
}
function protectionLine(p) {
  const parts = [];
  if (p.agents) parts.push(t(`contrôle installé pour ${p.agents} assistant${p.agents > 1 ? "s" : ""}`, `check installed for ${p.agents} assistant${p.agents > 1 ? "s" : ""}`));
  if (p.commits) parts.push(t("commits Git contrôlés", "Git commits checked"));
  return parts.length ? parts.join(", ").replace(/^./, c => c.toUpperCase()) : t("Aucun contrôle automatique", "No automatic check");
}

function pathField(id, value, onenter, onchange) {
  return el("input", {type: "text", id, value, oninput: e => onchange(e.target.value), placeholder: t("/home/moi/mon-projet", "/home/me/my-project"), autocomplete: "off", spellcheck: false, onkeydown: e => e.key === "Enter" && onenter()});
}

/* Existing project */
function existing() {
  if (picker) return pick("");
  let path = "";
  enter(() => {
    const go = () => { path = $("path").value; pick(path); };
    show(el("h1", {}, t("Protéger un projet existant", "Protect an existing project")),
      el("label", {class: "field", htmlFor: "path"}, t("Chemin complet du dossier", "Full path of the folder")), pathField("path", path, go, v => path = v),
      actions(button("primary", t("Analyser ce dossier", "Analyze this folder"), go, {id: "analyze"}), button("link", t("Annuler", "Cancel"), home)));
    $("path").focus();
  });
}
const actions = (...nodes) => el("div", {class: "actions"}, ...nodes);

async function pick(path) { route(await call("pick", {path}, choosing())); }

function route(data) {
  if (!data || data.cancelled) return;
  if (data.configured) return open(data.id);
  if (data.shared) return shared(data.id, data.name);
  if (data.project.new) return create({id: data.id, project: data.project, previous: data.previous, name: data.project.name, path: data.project.path, step: 1});
  recommend({id: data.id, project: data.project, previous: data.previous});
}

function shared(id, name) {
  const accept = async () => {
    if (!native && !confirm(t("Approuver les règles déjà présentes dans ce projet ?", "Approve the rules already present in this project?"))) return;
    const data = await call("adopt", {id, confirm: true, options: {assistants: true, agents: usual(), commits: true, github: false}}, asking());
    if (data && !data.cancelled) dashboard(data);
  };
  enter(() => show(
    el("h1", {}, t("Ce projet a déjà ses règles", "This project already has its rules")),
    el("p", {class: "lead"}, el("strong", {}, name), t(" : elles se trouvent dans .devdoctor/guard.json.", ": they are in .devdoctor/guard.json.")),
    el("p", {}, t("Approuvez-les seulement si vous êtes responsable du projet ou si vous faites confiance à la personne qui les a écrites. Aucun problème nouveau ne sera toléré.", "Approve them only if you are in charge of the project or trust the person who wrote them. No new problem will be tolerated.")),
    actions(button("primary", t("Approuver et activer", "Approve and enable"), accept, {id: "adopt"}), button("link", t("Annuler", "Cancel"), home))));
}

const assistants = [["claude", "Claude Code"], ["codex", "Codex"], ["cursor", "Cursor"], ["copilot", "GitHub Copilot"]];
const usual = () => assistants.map(a => a[0]).filter(id => id === "claude" || detected.includes(id));

function choices(name, legend, list, value, change, wide = "") {
  return el("fieldset", {}, legend && el("legend", {}, legend), el("div", {class: "options " + wide}, ...list.map(c =>
    el("label", {class: "option"}, el("input", {type: "radio", name, value: c.id, checked: c.id === value, onchange: () => change(c.id)}), el("span", {}, c.title), c.detail && el("small", {}, c.detail)))));
}
function tick(id, checked, title, detail, change, props = {}) {
  return el("label", {class: "option"}, el("input", {type: "checkbox", id, checked, onchange: e => change(e.target.checked), ...props}), el("span", {}, title), detail && el("small", {}, detail));
}
const levels = () => [
  {id: "standard", title: t("Normal", "Standard"), detail: t("Bloque les dépendances interdites et les boucles.", "Blocks forbidden dependencies and loops.")},
  {id: "strict", title: t("Strict", "Strict"), detail: t("Bloque aussi les détours par un autre fichier et les imports calculés.", "Also blocks detours through another file and computed imports.")}];

const layerNames = {domain: ["Métier", "Business rules"], application: ["Cas d’utilisation", "Use cases"], infrastructure: ["Technique : base de données, services", "Technical: database, services"], api: ["Entrées : routes, écrans", "Entry points: routes, screens"],
  views: ["Écrans", "Screens"], controllers: ["Actions de l’utilisateur", "User actions"], models: ["Données et règles", "Data and rules"], repositories: ["Accès aux données", "Data access"], viewmodels: ["État des écrans", "Screen state"],
  services: ["Appels au serveur", "Server calls"], pages: ["Pages", "Pages"], components: ["Éléments d’interface", "Interface elements"], hooks: ["Logique partagée", "Shared logic"]};
function strata(layers) {
  return el("ul", {class: "strata"}, ...layers.map(l => el("li", {}, el("b", {}, l.name), el("small", {},
    (layerNames[l.name] ? tx(layerNames[l.name]) + ". " : "") + (l.deny.length ? t("N’utilise jamais : ", "Never uses: ") + l.deny.join(", ") + "." : t("Aucune interdiction.", "Nothing forbidden."))))));
}
const line = (kind, picture, ...content) => el("li", {class: kind}, icon(picture), el("span", {}, ...content));

function automation(s, p) {
  const git = p.git || p.new;
  return [
    el("fieldset", {}, el("legend", {}, t("Assistants IA", "AI assistants")),
      el("p", {}, el("small", {}, t("Les consignes sont lues par l’assistant, qui peut les oublier. Le contrôle en fin de travail se lance tout seul.", "The assistant reads the instructions and may forget them. The end-of-work check runs on its own."))),
      el("div", {class: "options two"},
        tick("assistants", s.assistants, t("Consignes et compétence DevDoctor", "Instructions and DevDoctor skill"), t("Pour Codex, Claude Code, Cursor et Copilot. Vos textes sont gardés.", "For Codex, Claude Code, Cursor and Copilot. Your text is kept."), v => s.assistants = v),
        ...assistants.map(([id, name]) => tick("agent-" + id, s.agents.includes(id), t("Contrôle en fin de travail : ", "End-of-work check: ") + name,
          (detected.includes(id) ? t("Trouvé sur cet ordinateur. ", "Found on this computer. ") : t("Non trouvé sur cet ordinateur. ", "Not found on this computer. ")) + (id === "codex" ? t("Codex demandera votre accord une fois.", "Codex will ask for your approval once.") : ""),
          v => s.agents = assistants.map(a => a[0]).filter(a => a === id ? v : s.agents.includes(a)))))),
    el("fieldset", {}, el("legend", {}, "Git"),
      el("div", {class: "options two"},
        p.new && !p.git && tick("git", s.git, t("Préparer Git", "Prepare Git"), t("Permet de contrôler chaque commit et de revenir en arrière.", "Lets DevDoctor check each commit and lets you go back."), v => { s.git = v; if (!v) s.commits = false; view(); }),
        git ? tick("commits", s.commits, t("Bloquer un commit qui casse une règle", "Block a commit that breaks a rule"), t("Contrôle le contenu exact de chaque commit.", "Checks the exact content of each commit."), v => s.commits = v, {disabled: p.new && !p.git && !s.git})
          : el("p", {}, el("small", {}, t("Ce dossier n’utilise pas Git : aucun commit à contrôler.", "This folder does not use Git: there is no commit to check."))),
        p.github && tick("github", s.github, t("Contrôler aussi sur GitHub", "Check on GitHub too"), t("Ajoute un fichier de workflow. Il s’active quand vous l’envoyez sur GitHub.", "Adds a workflow file. It starts working once you push it to GitHub."), v => s.github = v))),
  ];
}
const settings = s => ({assistants: s.assistants, agents: s.agents, commits: s.commits, github: s.github});

async function activate(s, setup) {
  if (s.previous && !native && !confirm(t("Ce projet avait déjà des règles DevDoctor dans Git. Les remplacer ?", "This project already had DevDoctor rules in Git. Replace them?"))) return;
  const data = await call("setup", {id: s.id, confirm: true, git: s.git, setup, options: settings(s)}, t("Installation et premier contrôle…", "Setting up and running the first check…"));
  if (data && !data.cancelled) dashboard(data);
}

/* Existing project: one recommendation, one click */
function recommend(s) {
  const p = s.project, models = p.models;
  Object.assign(s, {model: models[0].id, level: "standard", assistants: true, agents: usual(), git: false, commits: p.git, github: false, ...s});
  const model = () => models.find(m => m.id === s.model);
  const go = () => activate(s, {model: s.model, level: s.level});
  const summary = () => {
    s.page = "summary";
    const recommended = s.model === models[0].id && s.level === "standard";
    enter(() => show(
      el("h1", {}, p.name),
      el("dl", {class: "facts"},
        ...[[t("Langages trouvés", "Languages found"), p.languages.join(", ")], [t("Fichiers de code", "Source files"), p.files], ["Git", p.git ? (p.github ? t("Oui, avec GitHub", "Yes, with GitHub") : t("Oui", "Yes")) : t("Non", "No")]]
          .map(([k, v]) => el("div", {}, el("dt", {}, k), el("dd", {}, String(v))))),
      el("div", {class: "split"},
        el("div", {},
          el("h2", {}, p.uncertain && s.model === "basic" ? t("Aucune couche reconnue dans ce projet", "No layer recognized in this project") : (recommended ? t("Organisation recommandée : ", "Recommended organization: ") : t("Organisation choisie : ", "Chosen organization: ")) + tx(model().titles)),
          p.uncertain && s.model === "basic" && el("p", {}, t("DevDoctor ne devine pas votre architecture. Deux possibilités : commencer par la protection de base, ou décrire vos couches dans le Studio après l’activation.", "DevDoctor does not guess your architecture. Two options: start with the basic protection, or describe your layers in the Studio after enabling it.")),
          model().layers ? strata(model().layers) : el("p", {}, tx(model().details)),
          el("p", {}, t("Niveau : ", "Level: ") + levels().find(l => l.id === s.level).title + ". " + levels().find(l => l.id === s.level).detail),
          el("p", {}, el("small", {}, t("Les problèmes déjà présents sont notés et tolérés. Seuls les nouveaux bloqueront.", "Problems already present are recorded and tolerated. Only new ones will block.")))),
        el("div", {class: "sheet"},
          el("h2", {}, t("Contrôles automatiques", "Automatic checks")),
          el("ul", {class: "plain-list"},
            s.assistants && line("", "ok", t("Consignes et compétence pour les assistants IA", "Instructions and skill for the AI assistants")),
            s.agents.length > 0 && line("", "ok", t("Fin de travail : ", "End of work: ") + assistants.filter(a => s.agents.includes(a[0])).map(a => a[1]).join(", ")),
            s.commits && line("", "ok", t("Avant chaque commit Git", "Before each Git commit")),
            s.github && line("", "ok", "GitHub"),
            !p.git && line("note", "info", t("Pas de Git ici : les commits ne peuvent pas être contrôlés.", "No Git here: commits cannot be checked."))),
          (p.missing.length > 0 || p.unknown.length > 0) && el("h2", {class: "gap"}, t("À savoir", "Good to know")),
          (p.missing.length > 0 || p.unknown.length > 0) && el("ul", {class: "plain-list", id: "missing"},
            ...p.missing.map(m => line("warn", "warn", el("b", {}, m.language + t(" : outil manquant. ", ": missing tool. ")), tx(m.fix))),
            p.unknown.length > 0 && line("warn", "warn", t("Non contrôlé par DevDoctor : ", "Not checked by DevDoctor: ") + p.unknown.join(", ") + ".")))),
      actions(
        button("primary", p.uncertain && s.model === "basic" ? t("Activer la protection de base", "Enable the basic protection") : recommended ? t("Activer la protection recommandée", "Enable the recommended protection") : t("Activer la protection", "Enable the protection"), go, {id: "accept"}, "shield"),
        button("second", t("Personnaliser les réglages", "Customize the settings"), custom, {id: "customize"}, "tune"),
        button("link", t("Annuler", "Cancel"), home))));
  };
  const custom = () => {
    s.page = "custom";
    enter(() => show(
      el("h1", {}, t("Personnaliser : ", "Customize: ") + p.name),
      choices("model", t("Organisation du code", "Code organization"), models.map(m => ({id: m.id, title: tx(m.titles), detail: tx(m.details)})), s.model, v => s.model = v, "two"),
      choices("level", t("Niveau de contrôle", "Level of control"), levels(), s.level, v => s.level = v, "two"),
      ...automation(s, p),
      actions(button("primary", t("Activer la protection", "Enable the protection"), go, {id: "accept"}, "shield"), button("second", t("Retour au résumé", "Back to the summary"), summary, {id: "back"}), button("link", t("Annuler", "Cancel"), home))));
  };
  s.page === "custom" ? custom() : summary();
}

/* New project: four short steps, then a summary */
const languages = [["web", "JavaScript / TypeScript"], ["python", "Python"], ["java", "Java"], ["csharp", "C#"], ["php", "PHP"], ["dart", "Dart / Flutter"]];
const kinds = () => [
  {id: "business", title: t("Logiciel de gestion ou API", "Business software or API"), model: "clean"},
  {id: "web", title: t("Site ou interface web", "Website or web interface"), model: "components"},
  {id: "app", title: t("Application mobile ou de bureau", "Mobile or desktop application"), model: "mvvm"}];
const extras = () => [
  ["cycles", t("Dépendances en boucle", "Dependency loops"), t("Deux fichiers ne peuvent pas dépendre l’un de l’autre.", "Two files cannot depend on each other."), () => true],
  ["sql", t("SQL au bon endroit", "SQL in its place"), t("Pas de SQL en dehors de la couche des données.", "No SQL outside the data layer."), s => s.language === "python"],
  ["http", t("Appels réseau au bon endroit", "Network calls in their place"), t("Pas de fetch ni d’axios dans les deux premières couches.", "No fetch or axios in the first two layers."), s => s.language === "web"],
  ["reachable", t("Détours interdits", "No detours"), t("Une couche interdite ne peut pas être atteinte par un autre fichier.", "A forbidden layer cannot be reached through another file."), () => true],
  ["dynamic", t("Bloquer les imports calculés non résolus", "Block unresolved computed imports"), t("Sans cette option, DevDoctor affiche un avertissement.", "When off, DevDoctor shows a warning."), () => true],
  ["coverage", t("Fichiers hors des couches signalés", "Files outside the layers reported"), t("Chaque fichier de code doit appartenir à une couche.", "Each source file must belong to a layer."), () => true]];

function create(s) {
  Object.assign(s, {step: 0, name: "", place: null, inside: false, kind: "business", language: "web", model: "clean", touched: false, level: "standard", rules: null, assistants: true, agents: usual(), git: true, commits: true, github: false, project: null, ...s});
  const preset = level => ({cycles: true, sql: true, http: true, reachable: level === "strict", dynamic: level === "strict", coverage: level === "strict"});
  s.rules ||= preset(s.level);
  const names = () => [t("Projet", "Project"), t("Architecture", "Architecture"), t("Règles", "Rules"), t("Automatisation", "Automation"), t("Résumé", "Summary")];
  const setup = () => ({model: s.model, level: s.level, language: s.language, rules: Object.fromEntries(extras().filter(x => x[3](s)).map(x => [x[0], s.rules[x[0]]]))});
  const head = title => [el("ol", {class: "steps"}, ...names().map((n, i) => el("li", {class: i === s.step ? "now" : i < s.step ? "past" : "", ariaCurrent: i === s.step ? "step" : null}, el("b", {}, i + 1), n))), el("h1", {}, title)];
  const summary = async () => {
    const data = await call("plan", {id: s.id, setup: setup(), options: settings(s)});
    if (data) { s.plan = data; s.step = 4; draw(); }
  };
  const foot = (label, next, id = "next", picture = "") => actions(button("primary", label, next, {id}, picture), s.step === 1 && button("second", t("Garder les réglages conseillés", "Keep the recommended settings"), summary, {id: "skip"}), s.step > (s.fixed ? 1 : 0) && button("second", t("Retour", "Back"), () => { s.step--; draw(); }, {id: "back"}), button("link", t("Annuler", "Cancel"), home));
  const models = () => s.project.models.filter(m => m.id !== "components" || s.language === "web");
  const suggest = () => {
    if (s.touched) return;
    s.model = kinds().find(k => k.id === s.kind).model;
    if (s.model === "components" && s.language !== "web") s.model = "mvc";
  };
  const place = async () => {
    const data = await call("place", {path: $("place")?.value || ""}, picker ? choosing() : "");
    if (!data || data.cancelled) return false;
    s.draftPath = data.path; s.place = data; s.inside = data.empty && !s.name;
    if (s.inside) s.name = data.name;
    draw(); return true;
  };
  const where = () => !s.place ? "" : s.inside ? s.place.path : s.place.path.replace(/[\\/]+$/, "") + (s.place.path.includes("\\") ? "\\" : "/") + (s.name || "…");
  const pages = [
    () => show(...head(t("Votre nouveau projet", "Your new project")),
      el("div", {class: "options two"},
        el("div", {}, el("label", {class: "field", htmlFor: "name"}, t("Nom du projet", "Project name")),
          el("input", {type: "text", id: "name", value: s.name, placeholder: t("gestion-ecole", "school-manager"), autocomplete: "off", spellcheck: false, disabled: s.inside, oninput: e => { s.name = e.target.value.trim(); if ($("target")) $("target").textContent = where(); }})),
        el("div", {}, picker ? el("span", {class: "field"}, t("Emplacement", "Location")) : el("label", {class: "field", htmlFor: "place"}, t("Emplacement", "Location")),
          el("div", {class: "place"}, picker ? el("output", {id: "target"}, where() || t("Aucun dossier choisi", "No folder chosen")) : pathField("place", s.draftPath ?? s.place?.path ?? "", place, v => {
            s.draftPath = v;
            if (s.inside) { s.name = ""; $("name").disabled = false; $("name").value = ""; }
            s.place = null; s.inside = false; $("destination")?.remove();
          }),
            button("second", picker ? t("Choisir…", "Choose…") : t("Vérifier", "Check"), place, {id: "choose"}, "folder")))),
      s.place && el("p", {id: "destination"}, s.inside ? t("Ce dossier est vide : il devient votre projet.", "This folder is empty: it becomes your project.") : [t("Dossier du projet : ", "Project folder: "), el("strong", {id: picker ? "" : "target"}, where())], ...(s.inside ? [" ", button("link", t("Créer un sous-dossier à la place", "Create a subfolder instead"), () => { s.inside = false; s.name = ""; draw(); })] : [])),
      choices("kind", t("Type d’application", "Kind of application"), kinds(), s.kind, v => { s.kind = v; suggest(); }, "three"),
      choices("language", t("Langage principal", "Main language"), languages.map(([id, title]) => ({id, title})), s.language, v => { s.language = v; suggest(); }, "three"),
      foot(t("Continuer", "Continue"), async () => {
        if (!s.place && !(await place())) return s.place || say($("message").textContent || t("Choisissez d’abord un emplacement.", "Choose a location first."));
        if (!s.inside && !s.name) { say(t("Donnez un nom au projet.", "Give the project a name.")); return $("name").focus(); }
        const data = await call("new", {id: s.place.id, name: s.name, inside: s.inside});
        if (!data) return;
        if (data.existing) return taken(data);
        Object.assign(s, {id: data.id, project: data.project, previous: data.previous, step: 1}); draw();
      })),
    () => {
      const list = models(); if (!list.some(m => m.id === s.model)) s.model = list[0].id;
      show(...head(t("Quelle architecture ?", "Which architecture?")),
        s.fixed && choices("language", t("Langage principal", "Main language"), languages.map(([id, title]) => ({id, title})), s.language, v => { s.language = v; suggest(); draw(); }, "three"),
        el("div", {class: "split"},
          choices("model", "", list.map(m => ({id: m.id, title: tx(m.titles) + (kinds().find(k => k.id === s.kind).model === m.id ? t(" (conseillée)", " (recommended)") : ""), detail: tx(m.details)})), s.model, v => { s.model = v; s.touched = true; draw(); document.querySelector(`input[name=model][value=${v}]`).focus(); }),
          el("div", {class: "sheet"}, el("h2", {}, t("Ce qui sera contrôlé", "What will be checked")), strata(list.find(m => m.id === s.model).layers),
            el("p", {}, el("small", {}, t("DevDoctor crée ces dossiers vides et bloque les liens interdits entre eux.", "DevDoctor creates these empty folders and blocks the forbidden links between them."))))),
        foot(t("Continuer", "Continue"), () => { s.step = 2; draw(); }));
    },
    () => show(...head(t("Quelles règles ?", "Which rules?")),
      choices("level", "", levels(), s.level, v => { s.level = v; s.rules = preset(v); draw(); document.querySelector(`input[name=level][value=${v}]`).focus(); }, "two"),
      el("div", {class: "split"},
        el("fieldset", {}, el("legend", {}, t("Vérifié automatiquement", "Checked automatically")), el("div", {class: "options"},
          tick("rule-frontiers", true, t("Frontières entre les couches", "Boundaries between layers"), t("Toujours actif : c’est le cœur de votre architecture.", "Always on: this is the heart of your architecture."), () => {}, {disabled: true}),
          ...extras().filter(x => x[3](s)).map(([id, title, detail]) => tick("rule-" + id, s.rules[id], title, detail, v => s.rules[id] = v)))),
        el("div", {class: "sheet"}, el("h2", {}, t("Seulement demandé à l’IA", "Only asked of the AI")),
          el("p", {}, t("Ces consignes sont écrites pour l’assistant. DevDoctor ne peut pas vérifier qu’il les suit.", "These instructions are written for the assistant. DevDoctor cannot verify that it follows them.")),
          el("ul", {class: "plain-list"}, line("note", "info", t("Lire les règles avant de coder.", "Read the rules before coding.")), line("note", "info", t("Lancer les tests du projet.", "Run the project tests.")), line("note", "info", t("Dire honnêtement ce qui reste orange ou rouge.", "Report honestly what is still orange or red."))),
          el("p", {}, el("small", {}, t("Contrats d’API et bases de données : des audits existent dans le Studio complet, à lancer vous-même.", "API contracts and databases: audits are available in the full Studio, to run yourself."))))),
      foot(t("Continuer", "Continue"), () => { s.step = 3; draw(); })),
    () => show(...head(t("Quels contrôles automatiques ?", "Which automatic checks?")), ...automation(s, s.project), foot(t("Voir le résumé", "See the summary"), summary)),
    () => {
      const words = {create: t("créé", "created"), complete: t("complété", "completed"), keep: t("gardé tel quel", "kept as it is")};
      show(...head(t("Vérifiez, puis activez", "Review, then enable")),
        el("dl", {class: "facts"}, ...[[t("Projet", "Project"), s.name || s.project.name], [t("Langage", "Language"), languages.find(l => l[0] === s.language)[1]], [t("Architecture", "Architecture"), tx(s.project.models.find(m => m.id === s.model).titles)], [t("Niveau", "Level"), levels().find(l => l.id === s.level).title]]
          .map(([k, v]) => el("div", {}, el("dt", {}, k), el("dd", {}, v)))),
        el("p", {}, t("Dossier : ", "Folder: "), el("strong", {}, s.project.path)),
        el("div", {class: "split"},
          el("div", {}, el("h2", {}, t("Fichiers DevDoctor", "DevDoctor files")), el("ul", {class: "plain-list", id: "plan"}, ...s.plan.changes.map(c => line(c.action === "keep" ? "note" : "", c.action === "keep" ? "info" : "ok", el("code", {}, c.path), " ", el("small", {}, words[c.action]))))),
          el("div", {class: "sheet"}, el("h2", {}, t("Dossiers créés", "Folders created")), el("ul", {class: "plain-list"}, s.plan.create && line("", "folder", el("code", {}, s.name + "/")), ...s.plan.folders.map(f => line("", "folder", el("code", {}, f + "/")))),
            s.git && !s.project.git && el("p", {}, t("Git est préparé dans ce dossier.", "Git is prepared in this folder.")),
            el("p", {}, el("small", {}, t("Rien n’est envoyé. Tout reste sur cet ordinateur.", "Nothing is sent. Everything stays on this computer."))))),
        foot(t("Activer", "Enable"), () => activate(s, setup()), "accept", "shield"));
    }];
  const draw = () => enter(() => pages[s.step]());
  if (s.step === 1) s.fixed = true;
  draw();
}
function taken(data) {
  enter(() => show(
    el("h1", {}, t("Ce dossier contient déjà un projet", "This folder already contains a project")),
    el("p", {class: "lead"}, el("strong", {}, data.name), t(" n’est pas vide. DevDoctor ne remplace jamais un travail existant.", " is not empty. DevDoctor never replaces existing work.")),
    actions(button("primary", t("Protéger ce projet existant", "Protect this existing project"), async () => route(await call("existing", {id: data.id}, t("Lecture du projet…", "Reading the project…"))), {id: "switch"}, "shield"), button("link", t("Annuler", "Cancel"), home))));
}

/* Dashboard */
async function check(id) {
  const data = await call("check", {id}, t("Contrôle en cours…", "Checking…"));
  if (data) dashboard(data);
}
async function open(id) {
  const data = await call("open", {id});
  if (data) dashboard(data);
}
async function copy(node, text, done) {
  try { await navigator.clipboard.writeText(text); }
  catch {
    const area = el("textarea", {value: text}); document.body.append(area); area.select(); document.execCommand("copy"); area.remove();
  }
  node.replaceChildren(icon("ok"), t("Copié", "Copied")); node.classList.add("done");
  say(done, true);
}

function dashboard(data) {
  // Another language keeps the same result: nothing runs again.
  const refresh = async () => {
    const next = await call("open", {id: data.id});
    if (next) { data = {...next, ready: data.ready, fresh: data.fresh && !!next.result, notes: []}; enter(draw); }
  };
  const draw = () => {
    const r = data.result, last = data.last, state = r?.state || last?.state, changed = r?.issues.some(i => i.code === "RULES_CHANGED");
    const act = async (name, question, waiting) => {
      if (question && !native && !confirm(question)) return;
      const next = await call(name, {id: data.id, confirm: true}, question ? asking() : waiting);
      if (!next || next.cancelled) return;
      if (!next.removed) {
        dashboard(next);
        if (name === "restore") say(t("Les règles approuvées sont rétablies. La version modifiée est gardée dans le dossier .devdoctor.", "The approved rules are back. The changed version is kept in the .devdoctor folder."), true);
        return;
      }
      await home();
      if (next.kept?.length) say(t("DevDoctor est retiré. Ces fichiers contiennent vos modifications et sont gardés : ", "DevDoctor is removed. These files contain your changes and are kept: ") + next.kept.join(", "));
    };
    const facts = !last ? [] : [
      [t("Contrôlé", "Checked"), when(last.time)], [t("Fichiers contrôlés", "Files checked"), last.files],
      [t("Hors des couches", "Outside the layers"), last.outside], [state === "orange" ? t("Points à vérifier", "Points to review") : t("Nouveaux problèmes", "New problems"), last.problems],
      [t("Anciens tolérés", "Earlier, tolerated"), last.known], [t("Durée", "Duration"), last.duration_ms < 100 ? t("moins de 0,1 s", "under 0.1 s") : (last.duration_ms / 1000).toLocaleString(lang, {maximumFractionDigits: 1}) + " s"]];
    if (r?.unchecked?.length) facts.push([t("Non contrôlé", "Not checked"), r.unchecked.join(", ")]);
    if (r?.generated) facts.push([t("Générés, non lus", "Generated, not read"), r.generated]);
    const again = button(r?.issues.length && data.fresh ? "second" : "primary", data.fresh ? t("Contrôler de nouveau", "Check again") : t("Contrôler maintenant", "Check now"), () => check(data.id), {id: "again"}, "again");
    const scopeOnly = r?.issues.length === 1 && r.issues[0].code === "ARCH_PARTIAL_SCOPE";
    const advanced = async () => {
      const a = await call("advanced", {id: data.id});
      if (a) location.assign(a.url);
    };
    const fix = scopeOnly
      ? button("primary", t("Ouvrir le Studio complet", "Open the full Studio"), advanced, {id: "scope-studio"})
      : r?.issues.length > 0 && !changed && button("primary", t("Copier les consignes de correction", "Copy fix instructions"), e => copy(e.currentTarget, data.prompt, t("Collez ces consignes dans votre assistant IA. Aucun message n’a été envoyé.", "Paste these instructions into your AI assistant. No message was sent.")), {id: "copy"}, "copy");
    const brief = kind => button(kind, t("Copier les instructions de départ", "Copy the starting instructions"), e => copy(e.currentTarget, data.brief, t("Les instructions sont copiées. Collez-les dans votre assistant IA au début du travail.", "The instructions are copied. Paste them into your AI assistant when you start.")), {id: "brief"}, "copy");
    show(
      el("div", {class: "title"}, el("h1", {}, data.name), el("small", {}, tx(data.model) + ", " + (data.level === "strict" ? "strict" : t("niveau normal", "standard level")))),
      data.ready && el("div", {class: "banner", id: "ready"}, icon("ok"), el("p", {}, el("b", {}, t("Votre projet est protégé. ", "Your project is protected. ")), t("Ouvrez ce dossier dans votre assistant et travaillez normalement.", "Open this folder in your assistant and work as usual.")), brief("second small")),
      data.notes?.length > 0 && el("ul", {class: "plain-list notes"}, ...data.notes.map(n => line("warn", "warn", n))),
      el("div", {class: "dash"},
        el("div", {},
          el("section", {class: `verdict ${state || ""}${data.fresh ? "" : " old"}`, id: "verdict"},
            el("div", {class: "lamps", role: "img", ariaLabel: state ? colour(state) : t("Jamais contrôlé", "Never checked")}, el("i"), el("i"), el("i")),
            el("div", {},
              el("p", {class: "headline"}, !state ? t("Ce projet n’a pas encore été contrôlé.", "This project has not been checked yet.") : data.fresh ? (r.state === "green" && !r.files ? r.summary : headline(state)) : t("Dernier résultat : ", "Last result: ") + colour(state)),
              el("small", {}, data.fresh ? (r.summary === headline(state) || !r.files && state === "green" ? "" : r.summary) : last ? t("Ce résultat date de ", "This result is from ") + when(last.time) + t(". Le code a pu changer depuis.", ". The code may have changed since.") : ""),
              el("div", {class: "row"}, changed && button("primary", t("Rétablir les règles approuvées", "Restore the approved rules"), () => act("restore", "", t("Contrôle en cours…", "Checking…")), {id: "restore"}), fix, again))),
          r?.issues.length > 0 && el("ul", {class: "issues"}, ...r.issues.map(i => el("li", {class: i.level},
            i.file && el("code", {}, i.file + (i.line ? ":" + i.line : "")), el("h3", {}, i.title),
            i.why && el("p", {}, el("b", {}, t("Pourquoi ? ", "Why? ")), i.why), el("p", {}, el("b", {}, t("Comment corriger ? ", "How to fix it? ")), scopeOnly ? t("Dans Architecture, vérifiez les répertoires de chaque couche. Ce nombre ne correspond pas à des erreurs de code.", "Under Architecture, check each layer’s directories. This count does not indicate code errors.") : i.fix),
            el("details", {}, el("summary", {}, t("Détails techniques", "Technical details")), el("dl", {class: "tech"}, ...[["Code", i.code], [t("Fichier", "File"), i.file], [t("Ligne", "Line"), i.line], [t("Dépendance", "Dependency"), i.from && i.to ? i.from + " → " + i.to : ""], ["Import", i.import], [t("Règle", "Rule"), i.rule]]
              .filter(x => x[1]).flatMap(([k, v]) => [el("dt", {}, k), el("dd", {}, String(v))])))))),
          r?.omitted > 0 && el("p", {}, t(`${r.omitted} autres points apparaîtront après ces corrections.`, `${r.omitted} more points will appear after these fixes.`)),
          facts.length > 0 && el("dl", {class: "facts", id: "facts"}, ...facts.map(([k, v]) => el("div", {}, el("dt", {}, k), el("dd", {}, String(v))))),
          last?.outside > 0 && el("small", {}, t("Hors des couches : aucune règle de couche ne s’applique à ces fichiers. Vous pouvez les classer dans le Studio complet.", "Outside the layers: no layer rule applies to these files. You can assign them in the full Studio.")),
          el("details", {id: "more"}, el("summary", {}, t("Options avancées", "Advanced options")),
            el("div", {class: "row"},
              button("second", t("Ouvrir le Studio complet", "Open the full Studio"), advanced, {id: "advanced"}),
              !data.ready && brief("second"),
              r?.issues.length > 0 && !changed && !scopeOnly && button("second", t("Accepter les problèmes actuels", "Accept the current problems"), () => act("accept", t("Accepter tous les problèmes actuels ? Ils ne seront plus signalés.", "Accept every current problem? They will no longer be reported.")), {id: "tolerate"}),
              button("second", t("Retirer DevDoctor de ce projet", "Remove DevDoctor from this project"), () => act("remove", t("Retirer DevDoctor de ce projet ? Votre code ne change pas.", "Remove DevDoctor from this project? Your code does not change.")), {id: "remove"})))),
        el("aside", {class: "sheet", id: "shields"}, el("h2", {}, t("Mes protections", "My protections")), el("ul", {class: "shields"}, ...data.protections.map(p => shield(data, p))))),
      actions(button("link", t("Tous les projets", "All projects"), home, {id: "all"})));
  };
  enter(draw);
  view = refresh;
}

const states = () => ({available: t("Disponible", "Available"), installed: t("Installé", "Installed"), active: t("Activé", "Enabled"), verified: t("Vérifié", "Verified"), todo: t("À configurer", "To set up"), unsupported: t("Non pris en charge", "Not supported"), error: t("En erreur", "Error")});
function shield(data, p) {
  const names = {guides: t("Consignes IA", "AI instructions"), skill: t("Compétence DevDoctor", "DevDoctor skill"), claude: "Claude Code", codex: "Codex", cursor: "Cursor", copilot: "GitHub Copilot", git: t("Contrôle Git", "Git check"), github: t("Contrôle GitHub", "GitHub check")};
  const agent = assistants.some(a => a[0] === p.id);
  const seen = p.seen ? t("Vu en action ", "Seen in action ") + when(p.seen) + ". " : "";
  const reasons = {
    unreadable: t("Le fichier ne peut pas être lu : ", "The file cannot be read: ") + p.file, edited: t("Le texte de DevDoctor a été modifié ou est incomplet.", "The DevDoctor text was changed or is incomplete."),
    foreign: t("Un fichier du même nom existe déjà. Il a été gardé.", "A file with the same name already exists. It was kept."), disabled: t("Tous les contrôles sont coupés dans les réglages de Claude Code (disableAllHooks).", "All hooks are turned off in the Claude Code settings (disableAllHooks)."),
    moved: t("DevDoctor a changé de place. Réinstallez ce contrôle.", "DevDoctor was moved. Install this check again."), trust: t("Dernière étape : ouvrez Codex dans ce dossier, tapez /hooks et approuvez DevDoctor.", "Last step: open Codex in this folder, type /hooks and approve DevDoctor."),
    outdated: t("Ce contrôle vient d’une ancienne version et ne fonctionne plus. Réparez-le.", "This check comes from an earlier version and no longer works. Repair it."),
    nogit: t("Ce dossier n’utilise pas Git.", "This folder does not use Git."), elsewhere: t("La racine Git est un autre dossier, ou Git utilise des contrôles communs.", "The Git root is another folder, or Git uses shared hooks."), notexecutable: t("Le contrôle n’a pas le droit de s’exécuter.", "The hook is not allowed to run."),
    noremote: t("Aucune adresse GitHub dans ce projet.", "No GitHub address in this project."), push: t("Fichier installé, pas encore enregistré dans Git. Faites un commit, puis envoyez-le sur GitHub.", "File installed, not recorded in Git yet. Commit it, then push it to GitHub."),
    unchecked: t("Fichier enregistré. Son fonctionnement sur GitHub n’est pas vérifié ici.", "File recorded. Whether it works on GitHub is not verified here."),
  };
  const texts = {
    guides: t("Textes lus par les assistants avant de travailler. Ils peuvent les oublier.", "Texts read by the assistants before working. They may forget them."),
    skill: t("Mode d’emploi de DevDoctor pour l’IA. Elle choisit quand le lire.", "The DevDoctor manual for the AI. It chooses when to read it."),
    git: t("Refuse un commit qui casse une règle.", "Refuses a commit that breaks a rule."), github: t("Contrôle chaque pull request avec les règles de la branche cible.", "Checks each pull request with the rules of the target branch."),
  };
  const ready = ["installed", "active"].includes(p.state);
  const detail = p.reason ? reasons[p.reason] || p.reason
    : agent ? (seen || (ready ? t("Se lance à la fin de chaque travail. Pas encore vu en action.", "Runs at the end of each piece of work. Not seen in action yet.") + (p.id === "cursor" || p.id === "copilot" ? t(" Le dossier doit être marqué comme fiable dans l’assistant.", " The folder must be trusted in the assistant.") : "") : t("Contrôle à la fin de chaque travail.", "Check at the end of each piece of work.")))
    : texts[p.id] + (seen ? " " + seen : "");
  const change = async (name, question = "") => {
    if (question && !native && !confirm(question)) return;
    const next = await call(name, {id: data.id, what: p.id, confirm: true}, question ? asking() : t("Installation…", "Installing…"));
    if (!next || next.cancelled) return;
    dashboard({...next, ready: data.ready, fresh: data.fresh && !!next.result});
    if (next.note) say(next.note, true);
  };
  const online = async e => {
    const box = e.currentTarget.closest("li").querySelector(".remote"), r = await call("github", {id: data.id}, t("Question à GitHub…", "Asking GitHub…"));
    if (!r) return;
    box.replaceChildren(...(r.offline ? [t("GitHub n’a pas donné de réponse. Vérifiez votre connexion ou réessayez plus tard.", "GitHub gave no answer. Check your connection or try again later.")] : !r.visible ? [t("Dépôt privé ou introuvable : regardez l’onglet Actions sur GitHub.", "Private or unknown repository: look at the Actions tab on GitHub.")] : [
      r.run ? t("Dernier contrôle connu : ", "Last known check: ") + ({success: t("réussi", "passed"), failure: t("échoué", "failed")}[r.run] || r.run) + ", " + when(r.time) + ". " : t("Aucun contrôle connu sur GitHub. ", "No known check on GitHub. "),
      {yes: t("Il est obligatoire avant une fusion.", "It is required before a merge."), no: t("Il n’est pas obligatoire : activez « Require status checks » pour la branche ", "It is not required: enable “Require status checks” for the branch ") + r.branch + ".", unknown: t("Caractère obligatoire non vérifiable.", "Whether it is required cannot be verified.")}[r.required]]));
  };
  const can = !["unsupported"].includes(p.state) && !["foreign", "elsewhere", "disabled", "push", "trust", "unchecked"].includes(p.reason);
  const off = agent || p.id === "git" || p.id === "github";
  return el("li", {id: "shield-" + p.id}, el("div", {class: "head"}, el("h3", {}, names[p.id]), el("span", {class: "badge " + p.state}, states()[p.state])),
    el("p", {}, detail), el("p", {class: "remote"}),
    el("div", {class: "row"},
      p.state === "available" && button("second small", t("Activer", "Enable"), () => change("protect"), {class: "second small on"}),
      (p.state === "error" || ["edited", "outdated"].includes(p.reason)) && can && button("second small", t("Réparer", "Repair"), () => change("protect"), {class: "second small on"}),
      p.id === "github" && ["installed", "todo"].includes(p.state) && button("second small", t("Vérifier sur GitHub", "Check on GitHub"), online, {class: "second small online"}),
      off && ["installed", "active", "verified", "todo"].includes(p.state) && !["foreign", "elsewhere"].includes(p.reason) && button("link small", t("Désactiver", "Turn off"), () => change("unprotect", t("Désactiver ce contrôle automatique ?", "Turn this automatic check off?")), {class: "link small off"})));
}

$("brand").addEventListener("click", () => home());
$("lang").addEventListener("click", async () => {
  lang = t("en", "fr"); chrome();
  const focus = document.scrollingElement.scrollTop;
  if (await call("lang")) { await view(); window.scrollTo(0, focus); }
});
$("quit").addEventListener("click", async () => {
  if (await call("quit")) { alive = false; enter(() => show(el("h1", {}, t("DevDoctor est fermé", "DevDoctor is closed")), el("p", {}, t("Vos projets restent protégés par les contrôles automatiques. Vous pouvez fermer cet onglet.", "The automatic checks still protect your projects. You can close this tab.")))); $("quit").hidden = $("lang").hidden = true; }
});
setInterval(() => alive && fetch("api/ping", {method: "POST", headers: {"Content-Type": "application/json"}, body: "{}"}).catch(() => {}), 60000);
async function startDashboard() {
  const back = location.hash.match(/^#project=(\d+)&lang=(fr|en)$/);
  if (back) {
    lang = back[2];
    history.replaceState(null, "", location.pathname);
  }
  const projects = await home();
  if (back && projects?.some(p => p.id === Number(back[1]))) await open(Number(back[1]));
}
startDashboard();
