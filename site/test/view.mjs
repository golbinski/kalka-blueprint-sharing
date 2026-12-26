// kalka view in the browser, as it is built into the site. GitHub is never
// asked: every request to it is answered here, from the repository's own
// files. A request nobody foresaw is a failure.
import assert from 'node:assert/strict'
import { readFile, readdir } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../../', import.meta.url))
const commit = '0123456789abcdef0123456789abcdef01234567'
const other = 'feedfacefeedfacefeedfacefeedfacefeedface'

/** The folders the imitated repositories hold. */
const folders = {
  'golbinski/kalka': { 'samples/seastar': 'samples/seastar', checks: 'testdata/samples' },
}
const code = Array.from({ length: 5000 }, (_, i) => `line ${i + 1} of the file`).join('\n')

/** github answers the page's requests; asked collects them. */
async function github(context, asked) {
  const answer = (route, status, body = '', headers = {}) =>
    route.fulfill({ status, body, headers: { 'access-control-allow-origin': '*', 'access-control-expose-headers': 'x-ratelimit-reset', ...headers } })
  await context.route('https://api.github.com/**', async (route) => {
    const url = decodeURIComponent(route.request().url().slice('https://api.github.com/repos/'.length))
    asked.push('api ' + url)
    const [, repo, what, rest] = url.match(/^([^/]+\/[^/]+)\/(commits|git\/trees)\/(.*)$/) ?? []
    if (repo === 'busy/repo') return answer(route, 403, '{}', { 'x-ratelimit-reset': String(Math.floor(Date.now() / 1000) + 900) })
    if (repo === 'empty/repo') return what === 'commits' ? answer(route, 200, commit) : answer(route, 200, '{"tree":[{"path":"README.md","mode":"100644","type":"blob","size":9}]}')
    if (repo === 'huge/repo') return what === 'commits' ? answer(route, 200, commit) : answer(route, 200, '{"truncated":true,"tree":[{"path":"plan.md","mode":"100644","type":"blob","size":90},{"path":"big.md","mode":"100644","type":"blob","size":9000000}]}')
    if (!folders[repo]) return answer(route, 404, '{}')
    if (what === 'commits') return ['HEAD', 'main', 'fix/a-branch'].includes(rest) ? answer(route, 200, commit) : answer(route, 422, '{}')
    const [, sha, path] = rest.match(/^(\w+):(.*)\?recursive=1$/)
    const held = folders[repo][path]
    if (!held || sha !== commit) return answer(route, 404, '{}')
    const files = (await readdir(join(root, held), { recursive: true })).map((f) => f.replaceAll('\\', '/')).filter((f) => f.endsWith('.md'))
    answer(route, 200, JSON.stringify({ tree: files.map((path) => ({ path, mode: '100644', type: 'blob', size: 1000 })) }))
  })
  await context.route('https://raw.githubusercontent.com/**', async (route) => {
    const url = decodeURIComponent(route.request().url().slice('https://raw.githubusercontent.com/'.length))
    asked.push('raw ' + url)
    const own = Object.keys(await route.request().allHeaders()).filter((h) => /^(authorization|cookie|x-.*)$/.test(h))
    assert.deepEqual(own, [], 'headers to the host of the files')
    if (url.startsWith('empty/repo/')) return answer(route, 200, '# Hello')
    if (url.startsWith('huge/repo/')) return answer(route, 200, '# A plan\n\n```goals\ngoal G1: It works\n```\n')
    const [, , sha, ...path] = url.split('/')
    if (sha === commit)
      for (const [at, held] of Object.entries(folders['golbinski/kalka']))
        if (path.join('/').startsWith(at + '/')) return answer(route, 200, await readFile(join(root, held, path.join('/').slice(at.length + 1))))
    if (url.startsWith('gone/')) return answer(route, 404)
    answer(route, 200, code)
  })
}

/** view runs the checks; open and at come from browser.mjs. */
export async function view({ browser, at, test, trouble }) {
  const asked = []
  const outside = []
  async function open(address, options = {}) {
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, ...options })
    await github(context, asked)
    const page = await context.newPage()
    page.on('pageerror', (e) => trouble.push(`view ${address}: ${e.message}`))
    page.on('console', (m) => m.type() === 'error' && !/Failed to load resource/.test(m.text()) && trouble.push(`view ${address}: ${m.text()}`))
    page.on('request', (r) => {
      if (!/^(data|blob):/.test(r.url()) && !r.url().startsWith(at('view/')) && !/^https:\/\/(api\.github|raw\.githubusercontent)\.com\//.test(r.url())) outside.push(r.url())
    })
    await page.goto(at('view/' + address))
    return page
  }
  const seastar = '?repo=golbinski/kalka&path=samples/seastar'
  const says = async (address, ...texts) => {
    const page = await open(address)
    const alert = page.getByRole('alert')
    await alert.waitFor()
    const said = await alert.innerText()
    for (const t of texts) assert(said.includes(t), `${address}: ${said}`)
    return page
  }

  await test('view: a folder, its lists, its graph, and what is not there', async () => {
    asked.length = 0
    const page = await open(seastar)
    await page.locator('.source').getByText('golbinski/kalka, samples/seastar').waitFor()
    await page.getByText('read only', { exact: true }).waitFor()
    assert.equal(asked.filter((a) => a.startsWith('api')).length, 2)
    assert.equal(await page.locator('.source a').getAttribute('href'), `https://github.com/golbinski/kalka/tree/${commit}/samples/seastar`)
    assert.equal(await page.locator('.source a').getAttribute('rel'), 'noopener noreferrer')
    assert.equal(await page.getByRole('link', { name: 'Settings' }).count(), 0)
    assert.equal(await page.getByText('Open project folder').count(), 0)
    await page.getByRole('link', { name: /Sleep when idle|sleep/i }).first().click()
    await page.locator('.doc-main h1, .doc-main h2').first().waitFor()
    assert(page.url().includes('#/doc/'))
    await page.goto(at('view/' + seastar + '#/graph/shards-domain.md'))
    await page.locator('.gnode, [data-card]').first().waitFor()
  })

  await test('view: a link with a step, its code, and Copy link', async () => {
    asked.length = 0
    const page = await open(seastar + '&ref=main#/trace/sleep-when-idle.md/1?node=C4', { permissions: ['clipboard-read', 'clipboard-write'] })
    const side = page.locator('.trace-side')
    await side.getByText('Read from GitHub').first().waitFor()
    await side.locator('.snippet').first().getByText(/line \d+ of the file/).first().waitFor()
    assert.equal(await page.getByText(/Resolv/).count(), 0)
    const code = asked.filter((a) => a.startsWith('raw scylladb/'))
    assert(code.length > 0 && new Set(code).size === code.length, 'each file is read once')
    await page.locator('[data-node="C3"]').first().click()
    await page.getByRole('button', { name: 'Copy link' }).click()
    await page.getByRole('button', { name: 'Copied' }).waitFor()
    const link = await page.evaluate(() => navigator.clipboard.readText())
    assert.equal(link, at(`view/?repo=golbinski/kalka&path=samples/seastar&ref=${commit}#/trace/sleep-when-idle.md/1?node=C3`))
  })

  await test('view: a walkthrough, with the keyboard only, and a link to its stop', async () => {
    const page = await open(seastar + '&ref=main#/doc/sleep-when-idle.md', { permissions: ['clipboard-read', 'clipboard-write'], reducedMotion: 'reduce' })
    const start = page.locator('.walk-block').first().getByRole('link', { name: 'Start' })
    await start.focus()
    await page.keyboard.press('Enter')
    const heading = page.getByRole('heading', { level: 1 })
    await heading.getByText('A shard runs out of work').waitFor()
    const entries = await page.evaluate(() => history.length)
    for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight')
    await page.waitForFunction(() => document.activeElement?.tagName === 'H1' && location.hash.endsWith('/1/W4'))
    assert.equal(await page.evaluate(() => history.length), entries, 'a move is no entry in the history')
    // From the heading: the card, then the code.
    await page.keyboard.press('Tab')
    while (!(await page.evaluate(() => document.activeElement.textContent === 'Show me how'))) await page.keyboard.press('Tab')
    await page.keyboard.press('Enter')
    await page.locator('.walk-code .snippet-line.on').getByText('line 3076 of the file').waitFor()
    assert.equal(await page.locator('.walk-code .snippet-line').count(), 7)
    assert((await page.locator('.walk-nav').boundingBox()).y < 900, 'Next is on the screen')
    await page.getByRole('button', { name: 'Copy link' }).click()
    await page.getByRole('button', { name: 'Copied' }).waitFor()
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), at(`view/?repo=golbinski/kalka&path=samples/seastar&ref=${commit}#/walkthrough/sleep-when-idle.md/1/W4`))
    // The last look, taken away.
    const last = await open(seastar + '#/walkthrough/sleep-when-idle.md/2/V3')
    await last.locator('.walk-find').getByText('unestablished empty').waitFor()
    assert.equal(await last.locator('.walk-item.gone').innerText().then((t) => t.replace(/\s+/g, ' ')), 'C6 Taken away: Look for messages once more')
    await page.goBack()
    await page.locator('.walk-block').first().waitFor()
  })

  await test('view: a single file, and a ref with a slash', async () => {
    const page = await open('?repo=golbinski/kalka&ref=fix/a-branch&path=samples/seastar/sleep-when-idle.md')
    await page.locator('.doc-main').waitFor()
    assert.match(page.url(), /#\/doc\/sleep-when-idle\.md$/)
    await (await open('?repo=golbinski/kalka&ref=fix&path=a-branch/samples/seastar')).locator('.source').waitFor()
  })

  await test('view: the start page takes an address from GitHub', async () => {
    const page = await open('')
    assert.equal(await page.locator('.viewer li a').count(), 4)
    await page.getByLabel('Address on GitHub').fill('https://gitlab.com/a/b')
    await page.getByRole('button', { name: 'Open' }).click()
    await page.getByRole('alert').waitFor()
    await page.getByLabel('Address on GitHub').fill('https://github.com/golbinski/kalka/tree/main/samples/seastar')
    await page.keyboard.press('Enter')
    await page.locator('.source').waitFor()
    await page.getByRole('button', { name: 'About' }).click()
    assert.match(await page.locator('dialog').innerText(), /Version (dev|\d+\.\d+\.\d+)/)
  })

  await test('view: when it does not work it says why, and what to do', async () => {
    await says('?repo=no/repo&path=docs', 'does not exist, or it is private', 'kalka view https://github.com/no/repo')
    await says('?repo=golbinski/kalka&ref=nope', 'nope')
    await says('?repo=golbinski/kalka&path=nope', 'nope in golbinski/kalka does not exist')
    await says('?repo=busy/repo', 'limit for visitors who are not signed in', 'Try again after')
    const none = await says('?repo=empty/repo&path=docs', 'no plans', 'docs')
    assert.equal(await none.getByRole('link', { name: 'Look at it on GitHub' }).getAttribute('href'), 'https://github.com/empty/repo/tree/HEAD/docs')
    await says('?repo=../../etc&path=x', 'owner/name')
    // No network: to GitHub, and to the site itself.
    for (const lost of ['https://api.github.com/**', '**/kalka.wasm.gz']) {
      const context = await browser.newContext()
      const page = await context.newPage()
      await page.route(lost, (r) => r.abort())
      await page.goto(at('view/' + seastar))
      await page.getByRole('alert').getByText(/connection|reach/).waitFor()
      assert.equal(await page.getByRole('link', { name: 'Look at it on GitHub' }).getAttribute('href'), 'https://github.com/golbinski/kalka/tree/HEAD/samples/seastar')
    }
    const old = await (await browser.newContext()).newPage()
    await old.addInitScript(() => delete globalThis.WebAssembly)
    await old.goto(at('view/' + seastar))
    await old.getByRole('alert').getByText('cannot run WebAssembly').waitFor()
    await old.getByRole('link', { name: 'Look at it on GitHub' }).waitFor()
  })

  await test('view: it says what is not there of a large folder', async () => {
    const page = await open('?repo=huge/repo')
    await page.getByText('GitHub did not list all files').waitFor()
    await page.getByText('1 file was left out').click()
    await page.getByText('big.md: larger than').waitFor()
  })

  await test("view: a stranger's document runs nothing, and a diagram is drawn", async () => {
    const page = await open('?repo=golbinski/kalka&path=checks&ref=main#/doc/rendering-checks.md')
    await page.locator('.doc-main .md').first().waitFor()
    assert.equal(await page.locator('.doc-main script, .doc-main [onerror], .doc-main a[href^="javascript:"]').count(), 0)
    await page.frameLocator('iframe.mermaid-frame').first().locator('svg').first().waitFor()
    assert.equal(await page.locator('iframe.mermaid-frame').first().getAttribute('sandbox'), 'allow-scripts')
    assert.equal(await page.evaluate(() => Object.keys(localStorage).filter((k) => !k.startsWith('kalka.')).length), 0)
  })

  await test('view: it can be used on a phone', async () => {
    for (const address of ['', seastar, '?repo=no/repo', seastar + '#/doc/sleep-when-idle.md', seastar + '#/trace/sleep-when-idle.md/1?node=C4', seastar + '#/walkthrough/sleep-when-idle.md/2/V3', seastar + '#/graph/shards-domain.md']) {
      const page = await open(address, { viewport: { width: 360, height: 740 }, hasTouch: true })
      await page.locator('.source, .viewer-form, [role=alert]').first().waitFor()
      await page.waitForLoadState('networkidle')
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 360, address)
      // Fonts differ from system to system: a wide one has to fit too.
      await page.evaluate(() => document.querySelector('.docbar')?.style.setProperty('font-family', 'Verdana, "DejaVu Sans", sans-serif'))
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 360, address + ' in a wide font')
    }
  })

  await test('view: nobody but GitHub is asked', () => assert.deepEqual(outside, []))
}
