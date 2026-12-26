import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, events, setBackend, type Backend, type ProjectSource } from './api'
import { RefBox } from './refs'
import { Source, viewAddress } from './Viewer'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const source: ProjectSource = {
  repo: 'golbinski/kalka',
  path: 'samples/my plans',
  commit: '7f357a92ab35f4332851483584e1c4b77115cb9b',
  url: 'https://github.com/golbinski/kalka/tree/7f357a92ab35f4332851483584e1c4b77115cb9b/samples/my%20plans',
  left: ['big.md: larger than 2 MB'],
  truncated: true,
}

async function show(e: React.ReactNode): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.append(el)
  await act(async () => createRoot(el).render(e))
  return el
}
afterEach(() => document.body.replaceChildren())

describe('a folder read from GitHub', () => {
  it('names the full commit in the link', () => {
    expect(viewAddress('https://x.test/view/', source, '#/trace/a.md/1?node=C6')).toBe(
      'https://x.test/view/?repo=golbinski/kalka&path=samples/my%20plans&ref=7f357a92ab35f4332851483584e1c4b77115cb9b#/trace/a.md/1?node=C6',
    )
    expect(viewAddress('/view/', { ...source, path: undefined }, '')).toBe('/view/?repo=golbinski/kalka&ref=' + source.commit)
  })

  it('says where it is from and what is missing', async () => {
    const el = await show(<Source source={source} />)
    expect(el.textContent).toContain('Read from golbinski/kalka, samples/my plans at 7f357a9')
    expect(el.textContent).toContain('1 file was left out')
    expect(el.textContent).toContain('did not list all files')
    expect(el.querySelector('button')).toBeNull() // no Copy link outside the page in the browser
  })

  it('says Copied, or gives the address when the browser refuses', async () => {
    const write = vi.fn(() => Promise.resolve())
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: write } })
    const el = await show(<Source source={source} viewer={{ version: '1.2.3' }} />)
    await act(async () => el.querySelector('button')!.click())
    expect(el.querySelector('button')!.textContent).toBe('Copied')
    write.mockImplementation(() => Promise.reject(new Error('no')))
    await act(async () => el.querySelector('button')!.click())
    expect(el.querySelector('input')!.value).toContain('ref=' + source.commit)
  })

  it('says that the code was read from GitHub, not by a plugin', async () => {
    const r = { ref: 'gh:a.go', plugin: 'GitHub', direct: true }
    expect((await show(<RefBox raw="gh:a.go" info={{ ...r, ok: true, title: 'a.go' }} />)).textContent).toContain('Read from GitHub')
    expect((await show(<RefBox raw="gh:a.go" info={{ ...r, ok: false, pending: true }} />)).textContent).toContain('Reading from GitHub…')
  })
})

describe('the one place for requests and events', () => {
  it('sends to the backend that is set', async () => {
    const asked: unknown[] = []
    let tell: Parameters<Backend['events']>[0] = () => {}
    setBackend({
      send: async (...a) => {
        asked.push(a)
        return a[1] === '/api/about' ? { status: 200, text: '{"version":"9"}' } : { status: 403, text: '{"error":"read only","kind":"read-only"}' }
      },
      events: (on) => {
        tell = on
        return () => {}
      },
    })
    expect(await api.about()).toEqual({ version: '9' })
    const e = await api.markRead('a.md').catch((e: unknown) => e)
    expect(e).toBeInstanceOf(ApiError)
    expect([(e as ApiError).message, (e as ApiError).kind, (e as ApiError).status]).toEqual(['read only', 'read-only', 403])
    expect(asked).toEqual([
      ['GET', '/api/about', undefined],
      ['POST', '/api/read', '{"path":"a.md"}'],
    ])
    const got: unknown[] = []
    events((t, d) => got.push([t, d]))
    tell('refs', '{"path":"a.md"}')
    expect(got).toEqual([['refs', { path: 'a.md' }]])
  })
})
