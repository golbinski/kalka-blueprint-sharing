import { copyFileSync, readFileSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// kalka view in the browser, a page of the documentation site: the web UI
// with its own entry (page/). `go run ./tools/site` puts kalka's program
// beside it.
const here = fileURLToPath(new URL('.', import.meta.url))
const outDir = resolve(here, '../site/public/view')

// The frame that draws diagrams is loaded with a policy of its own, sent as
// a header by the app (internal/daemon/web.go) and written into it here. Its
// origin is opaque, which some browsers do not match with 'self', so the
// site is named too.
const site = 'https://golbinski.github.io'
const framePolicy = `default-src 'none'; script-src 'self' ${site}; style-src 'self' 'unsafe-inline' ${site}; img-src data:; font-src 'self'; base-uri 'none'; form-action 'none'`

export default defineConfig({
  root: resolve(here, 'page'),
  // The page finds its files from where it is, below /kalka/view/.
  base: './',
  publicDir: resolve(here, 'public'),
  plugins: [
    react(),
    {
      name: 'frame',
      closeBundle() {
        const frame = resolve(outDir, 'mermaid/frame.html')
        const html = readFileSync(resolve(here, 'public/mermaid/frame.html'), 'utf8')
        writeFileSync(frame, html.replace('<meta charset="utf-8">', `$&\n<meta http-equiv="Content-Security-Policy" content="${framePolicy}">`))
        copyFileSync(resolve(here, 'node_modules/mermaid/dist/mermaid.min.js'), resolve(outDir, 'mermaid/mermaid.min.js'))
      },
    },
  ],
  build: {
    outDir,
    emptyOutDir: true,
    sourcemap: false,
    assetsInlineLimit: 0,
    chunkSizeWarningLimit: 700,
    // The policy allows no request a preload would need.
    modulePreload: { polyfill: false },
  },
})
