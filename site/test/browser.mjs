// The built site in a browser, served below /kalka/ as GitHub Pages does:
// what a reader sees without JavaScript, what Edit loads and does, the
// search, the keyboard, the dark switch and a narrow screen.
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { readFile, readdir } from 'node:fs/promises'
import { extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright'
import { view } from './view.mjs'

const dist = fileURLToPath(new URL('../dist/', import.meta.url))
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.svg': 'image/svg+xml', '.wasm': 'application/wasm' }
const server = createServer(async (req, res) => {
  let path = decodeURIComponent(new URL(req.url, 'http://x').pathname)
  try {
    if (!path.startsWith('/kalka/') || path.includes('..')) throw new Error('outside')
    path = path.slice('/kalka/'.length)
    if (path === '' || path.endsWith('/')) path += 'index.html'
    const body = await readFile(join(dist, path))
    res.writeHead(200, { 'Content-Type': types[extname(path)] ?? 'application/octet-stream' }).end(body)
  } catch {
    res.writeHead(404).end()
  }
})
await new Promise((done) => server.listen(0, '127.0.0.1', done))
const origin = `http://127.0.0.1:${server.address().port}`
const at = (page) => `${origin}/kalka/${page}`

const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : { channel: 'chrome' })
const asked = []
const trouble = []
async function open(path, options = {}) {
  const page = await (await browser.newContext({ viewport: { width: 1440, height: 900 }, ...options })).newPage()
  page.on('request', (r) => asked.push(r.url()))
  page.on('pageerror', (e) => trouble.push(`${path}: ${e.message}`))
  page.on('response', (r) => r.status() >= 400 && trouble.push(`${path}: ${r.status()} ${r.url()}`))
  await page.goto(at(path))
  return page
}

async function test(name, run) {
  await run()
  console.log('ok', name)
}

try {
  await test('without JavaScript a page shows the drawing and what kalka prints', async () => {
    const page = await open('', { javaScriptEnabled: false })
    const ex = page.locator('kalka-example').first()
    assert(await ex.locator('[data-node="B2"]').first().isVisible())
    assert.match(await ex.locator('.ex-lines').innerText(), /dropped told/)
    assert(!(await ex.locator('[data-edit]').isVisible()), 'there is nothing to edit with')
  })

  await test('Edit, a fix and Reset, with the keyboard', async () => {
    asked.length = 0
    const page = await open('start/first-plan/')
    await page.waitForLoadState('networkidle')
    assert(!asked.some((u) => u.includes('/checker/') || u.includes('ExampleClient')), 'reading a page loads the checker')
    const ex = page.locator('kalka-example').first()
    await ex.locator('[data-edit]').focus()
    await page.keyboard.press('Enter')
    const box = ex.locator('textarea')
    await box.waitFor()
    assert(asked.some((u) => u.endsWith('checker.wasm.gz')))
    const text = await box.inputValue()
    const last = text.lastIndexOf('  requires returned\n') + '  requires returned\n'.length
    await box.fill(text.slice(0, last) + '  ensures told\n' + text.slice(last))
    const live = ex.locator('.ex-live')
    await live.getByText('no problems').waitFor()
    assert.equal(await live.locator('.flag').count(), 0)
    assert.equal(await live.locator('[data-node="C2"]').count() > 0, true)
    // A mistake shows in the place of the drawing.
    await box.fill(text.replace('next B2', 'next B9'))
    await live.locator('.ex-lines').getByText('unknown-step').first().waitFor()
    assert.equal(await live.locator('[data-node]').count(), 0)
    await ex.getByRole('button', { name: 'Reset' }).click()
    assert.match(await ex.locator('.ex-drawn .ex-lines').innerText(), /dropped told/)
    // Edit starts from the example again.
    await ex.locator('[data-edit]').click()
    await box.waitFor()
    assert.equal(await box.inputValue(), text)
  })

  await test('a step that is chosen opens nothing', async () => {
    const page = await open('')
    const ex = page.locator('kalka-example').first()
    await ex.locator('[data-edit]').click()
    await ex.locator('textarea').waitFor()
    await ex.locator('.ex-live [data-node="B2"]').first().click()
    assert.equal(page.url(), at(''))
    assert.equal(await ex.getByText('Open trace view').count(), 0)
  })

  await test('the examples follow the dark switch', async () => {
    const page = await open('', { colorScheme: 'light' })
    const colour = () => page.locator('kalka-example .ex-text').first().evaluate((e) => getComputedStyle(e).backgroundColor)
    const light = await colour()
    await page.locator('starlight-theme-select select').first().selectOption('dark')
    assert.notEqual(await colour(), light)
  })

  await test('the icon is there, and the search leads to pages of the site', async () => {
    const page = await open('')
    // Not every browser asks for the icon by itself.
    assert.equal((await page.request.get(await page.locator('link[rel~="icon"]').first().evaluate((l) => l.href))).status(), 200)
    await page.locator('button[data-open-modal]').click()
    await page.locator('.pagefind-ui__search-input').fill('unguarded')
    const found = page.locator('.pagefind-ui__result-link')
    await found.first().waitFor()
    const links = await found.evaluateAll((all) => all.map((a) => a.href))
    for (const link of links) {
      assert(link.startsWith(at('')), link)
      assert.equal((await page.request.get(link)).status(), 200, link)
    }
  })

  await test('no page is wider than a screen of 360 pixels', async () => {
    const pages = (await readdir(dist, { recursive: true })).filter((f) => f.endsWith('index.html')).map((f) => f.replaceAll('\\', '/').replace(/index\.html$/, ''))
    assert(pages.length > 20)
    const page = await open('', { viewport: { width: 360, height: 740 } })
    for (const p of pages) {
      await page.goto(at(p))
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 360, p)
    }
  })

  await view({ browser, at, test, trouble })

  await test('nothing is asked of another host, and nothing fails', async () => {
    assert.deepEqual(asked.filter((u) => !u.startsWith(origin + '/') && !/^(data|blob):/.test(u)), [])
    assert.deepEqual(trouble, [])
  })
} finally {
  await browser.close()
  server.close()
}
