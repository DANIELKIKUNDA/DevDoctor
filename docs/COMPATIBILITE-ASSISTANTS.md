# Compatibilité avec les assistants IA

État au 31 décembre 2026. Les assistants changent souvent : cette page donne la version testée.

| | Claude Code | Codex | Cursor | Copilot |
|---|---|---|---|---|
| Version testée | 2.1.358 | 0.180.0 | Aucune | 1.0.129 (CLI) |
| Consignes | Oui | Oui | Oui | Oui |
| Compétence | Oui | Oui | Oui | Oui |
| Contrôle en fin de travail | Vrai programme | Vrai programme | Protocole simulé | Vrai programme |
| Faute renvoyée une seule fois | Vérifié | Vérifié | Simulé | Vérifié |
| Accord de l'utilisateur | Dossier fiable | Dossier fiable et `/hooks` | Dossier fiable | Dossier fiable |

**Vrai programme** : la version publiée sur npm, avec un modèle remplacé par un faux serveur local. L'essai prouve que le contrôle se lance et que les fautes reviennent. Il ne prouve pas que l'IA corrige bien.

**Protocole simulé** : DevDoctor reçoit les messages décrits par la documentation, dans le terminal que Cursor utilise. L'application Cursor n'a pas pu être lancée ici.

## Limites par assistant

**Claude Code**
- `disableAllHooks` coupe tous les contrôles. DevDoctor le signale.

**Codex**
- Un contrôle non approuvé est ignoré sans bruit. DevDoctor affiche donc « À configurer » jusqu'au premier contrôle réel. L'essai confirme les deux cas.
- L'essai automatique utilise l'option `--dangerously-bypass-hook-trust` pour simuler l'accord. DevDoctor ne l'utilise jamais chez l'utilisateur.
- Les contrôles locaux ne s'appliquent pas à Codex dans le cloud.

**Cursor**
- Des utilisateurs signalent sur le forum que le renvoi des fautes est instable, surtout sous Windows. Les commits restent contrôlés par Git.
- Cursor lit aussi les réglages de Claude Code. DevDoctor reconnaît qui l'appelle et n'annonce pas un faux Claude Code.

**Copilot**
- L'agent dans le cloud lit le fichier partagé, mais DevDoctor n'y est pas installé : le contrôle ne fait alors rien. Le contrôle GitHub prend le relais.
- L'extension VS Code suit le même format d'après sa documentation. Elle n'a pas été essayée.

**Autres assistants** : ils peuvent lire `AGENTS.md`. Git et GitHub restent la protection.

## Rejouer l'essai

```bash
npm install @anthropic-ai/claude-code@2.1.358 @openai/codex@0.180.0 @github/copilot@1.0.129
export PATH="$PWD/node_modules/.bin:$PATH"
python scripts/test-real-assistants.py DOSSIER_DEVDOCTOR
```

## Sources officielles

- Claude Code : https://code.claude.com/docs/en/hooks
- Codex : https://learn.chatgpt.com/docs/hooks.md
- Cursor : https://cursor.com/docs/hooks.md
- Copilot : https://docs.github.com/en/copilot/reference/hooks-reference et https://code.visualstudio.com/docs/copilot/customization/hooks
