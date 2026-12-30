# Vue and Svelte optional provider
Use the bundled providers/components.cjs alongside the trusted TypeScript file.
For a reproducible rebuild from this directory, use Node 24 and the lock file.

    npm ci --ignore-scripts
    npx --no-install esbuild extract.cjs --bundle --platform=node --format=cjs --minify --legal-comments=inline --outfile=../../providers/components.cjs

The Go adapter checks the resulting SHA-256 against its pinned value. Review any
change before updating that value. The source patch excludes the generated
bundle, which is supplied separately inside the distribution. Include the
third-party notices with the binary. Set DEVDOCTOR_COMPONENTS=1 and
DEVDOCTOR_TYPESCRIPT_MODULE to the absolute path of providers/typescript.js.
