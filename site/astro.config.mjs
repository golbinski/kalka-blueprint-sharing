// The documentation site. tools/site writes its pages, its menu and its
// examples from the documents of the repository; nothing here repeats them.
import { readFileSync } from 'node:fs'
import { defineConfig } from 'astro/config'
import starlight from '@astrojs/starlight'

const words = JSON.parse(readFileSync(new URL('../testdata/language/words.json', import.meta.url), 'utf8'))
const menu = JSON.parse(readFileSync(new URL('./src/generated/menu.json', import.meta.url), 'utf8'))

export default defineConfig({
  site: 'https://golbinski.github.io',
  base: '/kalka',
  trailingSlash: 'always',
  integrations: [
    starlight({
      title: 'kalka',
      description: 'Plans you can check before anyone writes code.',
      sidebar: menu,
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/golbinski/kalka' }],
      components: { Footer: './src/components/Footer.astro' },
      // The highlighter does not know kalka's own blocks.
      expressiveCode: { shiki: { langAlias: Object.fromEntries([...words.blocks, 'for', 'ebnf'].map((l) => [l, 'text'])) } },
      customCss: ['./src/generated/colours.css', './src/site.css'],
    }),
  ],
  vite: {
    // The examples are drawn by the app's own components, in web/.
    server: { fs: { allow: ['..'] } },
  },
})
