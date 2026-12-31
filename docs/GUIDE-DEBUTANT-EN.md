# Beginner's guide

You decide the architecture. Your AI assistant writes the code. DevDoctor checks that your decisions are respected.

## 1. Install

1. Extract the `DevDoctor` folder to a permanent place, such as `Documents`.
2. Double-click `devdoctor.exe`. The page opens in your browser. Click “English” at the top if needed.

Windows may show a warning because the program is not signed yet. Never turn off your antivirus.

To get it on the desktop: right-click `devdoctor.exe`, “Show more options” on Windows 11, “Send to”, “Desktop (create shortcut)”.

## 2. Start a project

**From scratch:** click “Create a project”. Give a name, choose a location and a language. At the “Architecture” step, click “Keep the recommended settings”, then “Enable”.

**With existing code:** click “Protect an existing project”, choose the folder, then “Enable the recommended protection”. Problems already present are tolerated. Only new ones block.

For a first try, use a copy of your project.

## 3. Work with your assistant

Open the folder in Claude Code, Codex, Cursor or Copilot. Click “Copy the starting instructions” and paste them when you start.

**One more step with Codex:** open Codex in the folder, type `/hooks` and approve DevDoctor.

## 4. Read the light

| Light | Meaning | What to do |
|---|---|---|
| Green | No new problem in the checked files | Continue |
| Orange | A point needs your attention | Read the explanation |
| Red | A rule is not respected | Click “Copy the fix for my AI” |

Paste the instructions into your assistant. After its fix, click “Check again”.

Green does not mean the software has no bugs. DevDoctor checks the architecture. Run your tests too.

## 5. My protections

This panel shows what really works. “Verified” means that DevDoctor saw this check in action. “To set up” tells you what to do.

## Common questions

**Is my code sent over the internet?** No. Everything stays on your computer.

**I moved the DevDoctor folder.** Open it once. The checks are repaired.

**A tool is missing.** The page gives its name and where to find it. Python for Python, Node.js 22 for JavaScript and TypeScript, JDK 21 for Java, Python 3.13 for PHP, C# and Dart.

**How do I remove DevDoctor?** Open the project, “Advanced options”, “Remove DevDoctor from this project”. Your files are restored.
