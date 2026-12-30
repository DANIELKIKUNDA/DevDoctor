"use strict";
const $ = id => document.getElementById(id);
let lang = "", picker = true, native = false, alive = true;
const t = (fr, en) => lang === "en" ? en : fr;

function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === "class") node.className = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node[key] = value;
  }
  node.append(...children.filter(c => c !== null && c !== undefined && c !== false));
  return node;
}
function show(...nodes) {
  $("main").replaceChildren(...nodes.filter(Boolean));
  window.scrollTo(0, 0);
  $("main").focus({preventScroll: true});
}
function say(text) { $("message").textContent = text; $("message").hidden = !text; }

async function call(name, data = {}, waiting = "") {
  say("");
  const controls = [...document.querySelectorAll("button,input")].filter(c => !c.disabled);
  controls.forEach(c => c.disabled = true);
  $("wait").textContent = waiting; $("wait").hidden = !waiting;
  try {
    const reply = await fetch("api/" + name, {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify({lang, ...data})});
    if (!reply.ok) throw Error((await reply.text()).trim());
    return reply.status === 204 ? {} : await reply.json();
  } catch (e) {
    say(e instanceof TypeError ? t("DevDoctor est fermé. Lancez-le de nouveau, puis utilisez la nouvelle page.", "DevDoctor is closed. Start it again, then use the new page.") : e.message);
    return null;
  } finally {
    controls.forEach(c => c.disabled = false);
    $("wait").hidden = true;
  }
}

function chrome() {
  document.documentElement.lang = lang;
  $("lang").textContent = t("English", "Français");
  $("quit").textContent = t("Fermer", "Close");
}

async function home() {
  const data = await call("home");
  if (!data) return;
  lang = data.lang; picker = data.picker; native = data.native;
  chrome();
  const path = picker ? null : el("input", {type: "text", id: "path", placeholder: t("/home/moi/mon-projet", "/home/me/my-project"), autocomplete: "off", spellcheck: false});
  const choose = () => pick(path ? path.value : "");
  show(
    el("h1", {}, t("Que voulez-vous protéger ?", "What do you want to protect?")),
    el("p", {class: "lead"}, t("Choisissez un dossier. DevDoctor propose les réglages, puis votre assistant IA les suit tout seul.", "Choose a folder. DevDoctor suggests the settings, then your AI assistant follows them on its own.")),
    path && el("label", {class: "path", htmlFor: "path"}, t("Chemin complet du dossier", "Full path of the folder")), path,
    el("div", {class: "start"},
      el("button", {type: "button", id: "existing", onclick: choose}, el("span", {class: "big"}, t("Projet existant", "Existing project")), t("Le code est déjà commencé.", "The code is already started.")),
      el("button", {type: "button", id: "new", onclick: choose}, el("span", {class: "big"}, t("Nouveau projet", "New project")), t("Un dossier vide, avant le premier fichier.", "An empty folder, before the first file."))),
    data.projects.length > 0 && el("h2", {}, t("Vos projets", "Your projects")),
    data.projects.length > 0 && el("ul", {class: "projects"}, ...data.projects.map(p => el("li", {},
      el("div", {}, el("strong", {}, p.name), el("small", {}, p.path)),
      el("button", {type: "button", class: "second", onclick: () => check(p)}, t("Contrôler", "Check"))))));
}

async function pick(path) {
  const data = await call("pick", {path}, picker ? t("Choisissez le dossier dans la fenêtre qui vient de s’ouvrir.", "Choose the folder in the window that just opened.") : t("Lecture du projet…", "Reading the project…"));
  if (!data || data.cancelled) return;
  if (data.configured) return check({id: data.id});
  if (data.shared) return shared(data.id, data.name);
  setup(data.id, data.project, data.previous);
}

function shared(id, name) {
  const question = t("Approuver les règles déjà présentes dans ce projet ?", "Approve the rules already present in this project?");
  const accept = async () => {
    if (!native && !confirm(question)) return;
    const data = await call("adopt", {id, confirm: true, options: {assistants: true, commits: true, github: false}}, native ? t("Répondez dans la fenêtre qui vient de s’ouvrir.", "Answer in the window that just opened.") : t("Contrôle en cours…", "Checking…"));
    if (data && !data.cancelled) result({id, name}, data);
  };
  show(
    el("h1", {}, t("Ce projet a déjà ses règles", "This project already has its rules")),
    el("p", {class: "lead"}, el("strong", {}, name), t(" : elles se trouvent dans .devdoctor/guard.json.", ": they are in .devdoctor/guard.json.")),
    el("p", {}, t("Approuvez-les seulement si vous êtes responsable du projet ou si vous faites confiance à la personne qui les a écrites. Aucun problème nouveau ne sera toléré.", "Approve them only if you are in charge of the project or trust the person who wrote them. No new problem will be tolerated.")),
    el("div", {class: "row"},
      el("button", {type: "button", class: "primary", id: "adopt", onclick: accept}, t("Approuver et activer", "Approve and enable")),
      el("button", {type: "button", class: "link", onclick: home}, t("Annuler", "Cancel"))));
}

function options(name, legend, choices, wide = "") {
  return el("fieldset", {}, el("legend", {}, legend), el("div", {class: wide}, ...choices.map((c, i) =>
    el("label", {class: "option"}, el("input", {type: "radio", name, value: c.id, checked: i === 0}), el("span", {}, c.title), c.detail && el("small", {}, c.detail)))));
}
const chosen = name => document.querySelector(`input[name=${name}]:checked`)?.value || "";
function tick(id, checked, title, detail) {
  return el("label", {class: "option"}, el("input", {type: "checkbox", id, checked}), el("span", {}, title), el("small", {}, detail));
}

function setup(id, p, previous) {
  const languages = [["web", "JavaScript / TypeScript"], ["python", "Python"], ["java", "Java"], ["csharp", "C#"], ["php", "PHP"], ["dart", "Dart / Flutter"]].map(([id, title]) => ({id, title}));
  const activate = async () => {
    if (previous && !native && !confirm(t("Ce projet avait déjà des règles DevDoctor dans Git. Les remplacer ?", "This project already had DevDoctor rules in Git. Replace them?"))) return;
    const data = await call("setup", {
      id, confirm: true, git: $("git")?.checked || false,
      setup: {model: chosen("model"), level: chosen("level"), language: chosen("language")},
      options: {assistants: $("assistants").checked, commits: $("commits")?.checked || false, github: $("github")?.checked || false},
    }, t("Installation et premier contrôle…", "Setting up and running the first check…"));
    if (data && !data.cancelled) result({id, name: p.name}, data);
  };
  const git = p.git || p.new;
  show(
    el("h1", {}, p.new ? t("Fixez les règles avant le premier fichier", "Set the rules before the first file") : t("Vérifiez, puis acceptez", "Review, then accept")),
    el("p", {class: "lead"}, el("strong", {}, p.name), p.new ? "" : " : " + p.languages.join(", ") + t(`. ${p.files} fichiers trouvés.`, `. ${p.files} files found.`)),
    el("p", {}, t("Les réponses conseillées sont déjà cochées.", "The recommended answers are already selected.")),
    p.new && options("language", t("Quel langage ?", "Which language?"), languages, "languages"),
    options("model", t("Quelle organisation du code ?", "How is the code organized?"), p.models),
    options("level", t("Quel niveau de contrôle ?", "How strict?"), [
      {id: "standard", title: t("Normal", "Standard"), detail: t("Bloque les dépendances interdites et les boucles.", "Blocks forbidden dependencies and loops.")},
      {id: "strict", title: t("Strict", "Strict"), detail: t("Bloque aussi les détours par un autre fichier et les imports calculés.", "Also blocks detours through another file and computed imports.")}]),
    el("fieldset", {}, el("legend", {}, t("Contrôles automatiques", "Automatic checks")),
      tick("assistants", true, t("Mon assistant IA utilise DevDoctor tout seul", "My AI assistant uses DevDoctor on its own"), t("Ajoute des consignes et une compétence pour Codex, Claude Code, Cursor et Copilot. Vos textes existants sont gardés.", "Adds instructions and a skill for Codex, Claude Code, Cursor and Copilot. Your existing text is kept.")),
      p.new && !p.git && tick("git", true, t("Préparer Git", "Prepare Git"), t("Permet de contrôler chaque commit et de revenir en arrière.", "Lets DevDoctor check each commit and lets you go back.")),
      git && tick("commits", true, t("Bloquer un commit qui casse une règle", "Block a commit that breaks a rule"), t("Contrôle avant chaque enregistrement Git.", "Checks before each Git commit.")),
      p.github && tick("github", false, t("Contrôler aussi sur GitHub", "Check on GitHub too"), t("Fonctionne tant que le dépôt DevDoctor est public. Ajoute un fichier de workflow à votre projet.", "Works while the DevDoctor repository is public. Adds a workflow file to your project."))),
    el("div", {class: "row"},
      el("button", {type: "button", class: "primary", id: "accept", onclick: activate}, t("Accepter et activer", "Accept and enable")),
      el("button", {type: "button", class: "link", onclick: home}, t("Annuler", "Cancel"))),
    el("p", {}, el("small", {}, t("Votre code n’est ni modifié ni envoyé. Tout reste sur cet ordinateur.", "Your code is neither changed nor sent. Everything stays on this computer."))));
  if (p.new) {
    const sync = () => {
      const web = chosen("language") === "web", input = document.querySelector("input[name=model][value=components]");
      input.closest("label").hidden = !web;
      if (!web && input.checked) document.querySelector("input[name=model]").checked = true;
    };
    document.querySelectorAll("input[name=language]").forEach(i => i.addEventListener("change", sync));
    sync();
  }
}

async function check(p) {
  const data = await call("check", {id: p.id}, t("Contrôle en cours…", "Checking…"));
  if (data) result(p, data);
}

function result(p, data) {
  const r = data.result, changed = r.issues.some(i => i.code === "RULES_CHANGED");
  const facts = [t(`${r.files} fichiers contrôlés`, `${r.files} files checked`)];
  if (r.outside) facts.push(t(`${r.outside} hors des couches, non contrôlés`, `${r.outside} outside the layers, not checked`));
  if (r.libraries) facts.push(t(`${r.libraries} usages de bibliothèques`, `${r.libraries} library uses`));
  if (r.generated) facts.push(t(`${r.generated} fichiers générés absents, non lus`, `${r.generated} generated files absent, not read`));
  if (r.known) facts.push(t(`${r.known} anciens problèmes tolérés`, `${r.known} earlier problems tolerated`));
  facts.push((r.duration_ms / 1000).toLocaleString(lang, {maximumFractionDigits: 1}) + " s");
  const act = async (name, question, waiting) => {
    if (question && !native && !confirm(question)) return;
    const next = await call(name, {id: p.id, confirm: true}, native && question ? t("Répondez dans la fenêtre qui vient de s’ouvrir.", "Answer in the window that just opened.") : waiting);
    if (!next || next.cancelled) return;
    if (!next.removed) return result(p, next);
    await home();
    if (next.kept?.length) say(t("DevDoctor est retiré. Ces fichiers contiennent vos modifications et sont gardés : ", "DevDoctor is removed. These files contain your changes and are kept: ") + next.kept.join(", "));
  };
  const copy = el("button", {type: "button", class: "primary", id: "copy"}, t("Copier la correction pour mon IA", "Copy the fix for my AI"));
  copy.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(data.prompt); }
    catch {
      const area = el("textarea", {value: data.prompt}); document.body.append(area); area.select(); document.execCommand("copy"); area.remove();
    }
    copy.textContent = t("Copié. Collez-le dans votre assistant.", "Copied. Paste it into your assistant.");
  });
  show(
    el("h1", {}, p.name || t("Résultat", "Result")),
    el("section", {class: "verdict " + r.state, id: "verdict"},
      el("div", {class: "lamps", role: "img", ariaLabel: {green: t("Vert", "Green"), orange: "Orange", red: t("Rouge", "Red")}[r.state]}, el("i"), el("i"), el("i")),
      el("div", {}, el("p", {}, r.summary), el("small", {}, facts.join(", ") + "."))),
    r.issues.length > 0 && el("ul", {class: "issues"}, ...r.issues.map(i => el("li", {class: i.level},
      i.file && el("code", {}, i.file + (i.line ? ":" + i.line : "")), el("strong", {}, i.title), el("p", {}, i.fix)))),
    r.omitted > 0 && el("p", {}, t(`${r.omitted} autres points apparaîtront après ces corrections.`, `${r.omitted} more points will appear after these fixes.`)),
    data.steps && el("h2", {}, t("C’est prêt", "Ready")),
    data.steps && el("ul", {class: "steps"}, ...data.steps.map(s => el("li", {class: s.done ? "" : "kept"}, el("b", {ariaHidden: "true"}, s.done ? "✓" : "!"),
      el("span", {}, s.name, s.note && el("small", {}, el("br"), s.note))))),
    data.steps && el("p", {}, t("Ouvrez ce dossier dans votre assistant et travaillez normalement. Vous n’avez plus rien à lui demander.", "Open this folder in your assistant and work as usual. You no longer have to ask for anything.")),
    el("div", {class: "row"},
      r.issues.length > 0 && !changed && copy,
      changed && el("button", {type: "button", class: "primary", onclick: () => act("restore", "", t("Contrôle en cours…", "Checking…"))}, t("Rétablir les règles approuvées", "Restore the approved rules")),
      el("button", {type: "button", class: "second", id: "again", onclick: () => check(p)}, t("Contrôler de nouveau", "Check again")),
      el("button", {type: "button", class: "link", onclick: home}, t("Tous les projets", "All projects"))),
    el("details", {}, el("summary", {}, t("Options avancées", "Advanced options")),
      el("div", {class: "row"},
        el("button", {type: "button", class: "second", id: "advanced", onclick: async () => { const a = await call("advanced", {id: p.id}); if (a) location.assign(a.url); }}, t("Ouvrir le Studio complet", "Open the full Studio")),
        r.issues.length > 0 && !changed && el("button", {type: "button", class: "second", onclick: () => act("accept", t("Accepter tous les problèmes actuels ? Ils ne seront plus signalés.", "Accept every current problem? They will no longer be reported."), t("Contrôle en cours…", "Checking…"))}, t("Accepter les problèmes actuels", "Accept the current problems")),
        el("button", {type: "button", class: "second", onclick: () => act("remove", t("Retirer DevDoctor de ce projet ? Votre code ne change pas.", "Remove DevDoctor from this project? Your code does not change."), "")}, t("Retirer DevDoctor de ce projet", "Remove DevDoctor from this project")))));
}

$("brand").addEventListener("click", () => home());
$("lang").addEventListener("click", () => { lang = t("en", "fr"); home(); });
$("quit").addEventListener("click", async () => {
  if (await call("quit")) { alive = false; show(el("h1", {}, t("DevDoctor est fermé", "DevDoctor is closed")), el("p", {}, t("Vos projets restent protégés par les contrôles automatiques. Vous pouvez fermer cet onglet.", "The automatic checks still protect your projects. You can close this tab."))); }
});
setInterval(() => alive && fetch("api/ping", {method: "POST", headers: {"Content-Type": "application/json"}, body: "{}"}).catch(() => {}), 60000);
home();
