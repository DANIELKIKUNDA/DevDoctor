# Installing DevDoctor

DevDoctor runs on the user's computer. Ask before installing or downloading anything.

1. Open the public page of the project, DANIELKIKUNDA/DevDoctor on GitHub, and download the package for the user's system from its releases.
2. Extract the whole archive in a permanent folder, outside the project. Keep the `providers` folder next to the program.
3. Windows: double-click `devdoctor.exe`. The window opens in the browser. Linux and macOS: run `./devdoctor home`.
4. Choose the project, accept the proposed settings, and the automatic checks are ready.

If no release is available, build it from the source with Go 1.23 or later:

```bash
git clone https://github.com/DANIELKIKUNDA/DevDoctor
cd DevDoctor
bash scripts/prepare-providers.sh "$HOME/devdoctor"
```

## Free tools needed for some languages

| Language | Tool |
|---|---|
| Go | None |
| Python | Python 3 |
| JavaScript, TypeScript, Vue, Svelte | Node.js 22 or later |
| Java | JDK 21 |
| PHP, C#, Dart | Python 3.13, 64-bit |

DevDoctor finds these tools by itself. When one is missing, it names the language that is not checked instead of reporting a pass.
