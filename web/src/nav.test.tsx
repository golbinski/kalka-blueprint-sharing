// Navigation in a document (spec 11.1): sectionOf, the top bar's highlight,
// the breadcrumb, the document rail and its remembered state.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type BlueprintInfo, type Doc, type DomainRow, type SeedRow } from './api'
import { DocBar, DocRail, railParts, SectionsNav, type RailRow } from './DocNav'
import { loadCollapsed, RAIL_KEY, railHref, saveCollapsed } from './rail'
import { activeSection, blueprintRows, sectionOf, sectionOfRow } from './section'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const TEAM = 'parcel-ops'

const doc = (rel: string, more: Partial<Doc> = {}): Doc =>
  ({
    path: '/f/parcel-ops/' + rel,
    rel,
    title: rel.replace(/\.md$/, ''),
    role: 'owner',
    self: 'ola@parcels.example',
    rev: '',
    sections: [],
    headings: [],
    entries: [],
    problems: [],
    invariants: [],
    glossary: { state: 'none', terms: [] },
    scope: TEAM,
    traces: [],
    refs: {},
    ...more,
  }) as Doc

const row = (rel: string, more: Partial<BlueprintInfo> = {}): BlueprintInfo => ({
  path: '/f/parcel-ops/' + rel,
  rel,
  title: rel.replace(/\.md$/, ''),
  entries: 0,
  errors: 0,
  modified: '2026-11-01T10:00:00Z',
  ...more,
})

const domainInfo = { name: 'delivery', team: TEAM, versions: [] } as unknown as Doc['domain']
const seedInfo = { parent: 'p' }

// The three kinds as an open document and as the list row the daemon sends.
const kinds = {
  blueprint: { doc: doc('redelivery.md'), row: row('redelivery.md') },
  seed: { doc: doc('lockers.md', { seed: seedInfo }), row: row('lockers.md', { seed: true }) },
  domain: { doc: doc('delivery-domain.md', { domain: domainInfo }), row: row('delivery-domain.md', { domain: 'delivery' }) },
}

describe('sectionOf', () => {
  it('puts a blueprint, a seed and a domain document in their sections', () => {
    expect(sectionOf(kinds.blueprint.doc)).toBe('list')
    expect(sectionOf(kinds.seed.doc)).toBe('seeds')
    expect(sectionOf(kinds.domain.doc)).toBe('domains')
  })
  it('agrees with the list rows, so a document is highlighted where its list holds it', () => {
    for (const k of Object.values(kinds)) expect(sectionOfRow(k.row, TEAM)).toBe(sectionOf(k.doc))
    // The Blueprints list holds the blueprint only; seeds and domains have their own lists.
    expect(blueprintRows(Object.values(kinds).map((k) => k.row), TEAM).map((b) => b.rel)).toEqual(['redelivery.md'])
  })
  it('keeps what has no Domains list in Blueprints: Personal, a duplicate, an invalid domain name', () => {
    expect(sectionOf(doc('d.md', { domain: domainInfo, scope: 'personal' }))).toBe('list')
    expect(sectionOfRow(row('d.md', { domain: 'delivery' }), 'personal')).toBe('list')
    expect(sectionOf(doc('d.md', { domain: domainInfo, duplicate: true }))).toBe('list')
    expect(sectionOfRow(row('d.md', { domain: 'delivery', duplicate: true }), TEAM)).toBe('list')
    // kalka_kind: domain with no valid kalka_domain: the daemon gives no name.
    expect(sectionOf(doc('d.md', { domain: { ...domainInfo!, name: '' } }))).toBe('list')
    expect(sectionOfRow(row('d.md'), TEAM)).toBe('list')
  })
  it('lists a seed in Personal under Seeds too', () => {
    expect(sectionOf(doc('s.md', { seed: seedInfo, scope: 'personal' }))).toBe('seeds')
    expect(blueprintRows([row('s.md', { seed: true })], 'personal')).toEqual([])
  })
})

// An in-memory Storage: newer Node versions put a localStorage of their
// own in front of jsdom's, without its methods unless given a file.
function memStorage(): Storage {
  const m = new Map<string, string>()
  return {
    get length() {
      return m.size
    },
    clear: () => m.clear(),
    getItem: (k) => m.get(k) ?? null,
    key: (i) => [...m.keys()][i] ?? null,
    removeItem: (k) => void m.delete(k),
    setItem: (k, v) => void m.set(k, String(v)),
  }
}

let host: HTMLDivElement
let root: Root
const render = async (el: React.ReactNode) => {
  await act(async () => root.render(el))
}

beforeEach(() => {
  host = document.createElement('div')
  document.body.appendChild(host)
  root = createRoot(host)
  vi.stubGlobal('localStorage', memStorage())
  window.innerWidth = 1200
  vi.spyOn(api, 'waiting').mockResolvedValue([])
  vi.spyOn(api, 'seeds').mockResolvedValue([])
  vi.spyOn(api, 'domains').mockResolvedValue([])
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('a domain document', () => {
  // The old back link said "‹ Blueprints" for a domain document and led to the wrong list.
  it('has a breadcrumb back to Domains', async () => {
    await render(<DocBar doc={kinds.domain.doc} scope={TEAM} view="doc" traceIndex={0} />)
    const crumb = host.querySelector<HTMLAnchorElement>('nav[aria-label="Document"] .crumbs a')!
    expect(crumb.textContent).toBe('Domains')
    expect(crumb.getAttribute('href')).toBe('#/t/parcel-ops/domains')
    expect(host.querySelector('[aria-current="page"]')!.textContent).toBe('delivery-domain')
  })
  it('keeps Domains highlighted in the top bar', async () => {
    const active = activeSection('doc', kinds.domain.doc)
    expect(active).toBe('domains')
    await render(<SectionsNav scope={TEAM} personal={false} active={active} needs={0} />)
    const current = [...host.querySelectorAll('nav[aria-label="Sections"] a[aria-current="page"]')]
    expect(current.map((a) => a.textContent)).toEqual(['Domains'])
  })
  it('also from its trace, and highlights nothing while the document loads', () => {
    expect(activeSection('trace', kinds.domain.doc)).toBe('domains')
    expect(activeSection('walkthrough', kinds.domain.doc)).toBe('domains')
    expect(activeSection('doc', null)).toBe('')
    expect(activeSection('seeds', null)).toBe('seeds')
  })
})

describe('the document rail', () => {
  const list = [
    row('redelivery.md', { activity: '2026-11-03T10:00:00Z', traces: 2 }),
    row('address-change.md', { activity: '2026-11-05T10:00:00Z', new: 2 }),
    row('lockers.md', { seed: true }),
    row('delivery-domain.md', { domain: 'delivery' }),
  ]
  const domains = [
    { team: TEAM, rel: 'delivery-domain.md', title: 'Delivery', domain: 'delivery' },
    { team: TEAM, rel: 'night.md', title: 'Night', domain: 'delivery.night', extends: 'parcel-ops/delivery' },
  ] as DomainRow[]
  const rail = (d: Doc, l = list, view: 'doc' | 'trace' = 'doc') => render(<DocRail doc={d} scope={TEAM} where="parcel-ops" list={l} view={view} reloadKey={0} />)
  const links = () => [...host.querySelectorAll<HTMLAnchorElement>('.doc-rail-list li > a')]
  const names = () => links().map((a) => a.textContent?.replace('needs you', ''))

  it('lists the blueprints in their list order and then the domains, from either kind, and marks the open one', async () => {
    vi.spyOn(api, 'domains').mockResolvedValue(domains)
    await rail(doc('redelivery.md'))
    expect(host.querySelector('nav')!.getAttribute('aria-label')).toBe('Documents in parcel-ops')
    expect([...host.querySelectorAll('h2 a')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['Blueprints', '#/t/parcel-ops/'],
      ['Domains', '#/t/parcel-ops/domains'],
    ])
    // Most recent activity first, as on the Blueprints page; no seed.
    expect(names()).toEqual(['address-change', 'redelivery', 'Delivery', 'Night'])
    const open = () => links().filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.textContent)
    expect(open()).toEqual(['redelivery'])
    // address-change has comments not seen yet.
    expect(links()[0].querySelector('.doc-rail-needs')).not.toBeNull()
    expect(links()[1].querySelector('.doc-rail-needs')).toBeNull()
    await rail(kinds.domain.doc)
    expect(names()).toEqual(['address-change', 'redelivery', 'Delivery', 'Night'])
    expect(open()).toEqual(['Delivery'])
  })
  it('puts a plan under the plan above it, and a subdomain under its domain', () => {
    const shape = (l: BlueprintInfo[], d: DomainRow[] = [], archived = false) => {
      const say = (r: RailRow): string => r.title + (r.under.length ? '(' + r.under.map(say).join(' ') + ')' : '')
      return railParts(doc('x.md'), TEAM, l, [], null, d, archived).map((p) => p.rows.map(say).join(' '))
    }
    const b = (id: string, parent?: string, more: Partial<BlueprintInfo> = {}) => row(id + '.md', { kalka_id: id, parent, ...more })
    expect(shape([b('leaf', 'story'), b('story', 'EPIC'), b('epic'), b('alone', 'not-here')], domains)).toEqual(['epic(story(leaf)) alone', 'Delivery(Night)'])
    // A loop hides nothing, and neither does an archived parent.
    expect(shape([b('a', 'b'), b('b', 'a'), b('c', 'c')])).toEqual(['a b c'])
    expect(shape([b('old', undefined, { archived: true }), b('kid', 'old')])).toEqual(['kid'])
    expect(shape([b('old', undefined, { archived: true }), b('kid', 'old')], [], true)).toEqual(['old(kid)'])
    // Two files with one id: neither is the parent.
    expect(shape([b('p', undefined, { duplicate: true }), b('kid', 'p')])).toEqual(['p kid'])
    // A project folder's domains name no team, and answer for any.
    expect(shape([], domains.map((d) => ({ ...d, team: '' })))).toEqual(['Delivery(Night)'])
  })
  it('lists seeds for a seed, in the Seeds page order, marking what is waiting', async () => {
    const seeds = [
      { rel: 'lockers.md', title: 'Lockers', kalka_id: 'a' },
      { rel: 'night-drop.md', title: 'Night drop', kalka_id: 'b' },
    ] as SeedRow[]
    vi.spyOn(api, 'seeds').mockResolvedValue(seeds)
    vi.spyOn(api, 'waiting').mockResolvedValue([{ kind: 'handed', team: TEAM, team_name: TEAM, at: '', target: '', title: '', message: '', path: '/f/parcel-ops/night-drop.md' }])
    await rail(kinds.seed.doc, [...list, row('night-drop.md', { seed: true })])
    expect(names()).toEqual(['Lockers', 'Night drop'])
    expect(links()[1].querySelector('.doc-rail-needs')).not.toBeNull()
  })
  it('asks a project folder for nothing that waits', async () => {
    await render(<DocRail doc={doc('returns.md', { scope: 'project' })} scope="project" where="the folder" list={[row('returns.md')]} view="doc" reloadKey={0} />)
    expect(api.domains).toHaveBeenCalledWith('project')
    expect(api.waiting).not.toHaveBeenCalled()
  })
  it('scrolls the list, never the window, to the open document', async () => {
    const into = vi.fn()
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { value: into, configurable: true })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      const [top, bottom] = this.id === 'doc-rail-list' ? [0, 200] : this.getAttribute('aria-current') === 'page' ? [300, 330] : [0, 0]
      return { top, bottom } as DOMRect
    })
    await rail(kinds.blueprint.doc, list)
    expect(host.querySelector('#doc-rail-list')!.scrollTop).toBe(138)
    expect(into).not.toHaveBeenCalled()
    Reflect.deleteProperty(HTMLElement.prototype, 'scrollIntoView')
  })
  it('opens the next document in the trace view when it has traces, else its document', async () => {
    expect(railHref({ rel: 'redelivery.md', traces: 2 }, 'trace')).toBe('#/trace/redelivery.md/1')
    expect(railHref({ rel: 'address-change.md' }, 'trace')).toBe('#/doc/address-change.md')
    expect(railHref({ rel: 'redelivery.md', traces: 2 }, 'doc')).toBe('#/doc/redelivery.md')
    expect(railHref({ rel: 'redelivery.md', traces: 2 }, 'graph')).toBe('#/doc/redelivery.md')
    await rail(doc('redelivery.md', { traces: [{}] as Doc['traces'] }), list, 'trace')
    expect(links().map((a) => a.getAttribute('href'))).toEqual(['#/doc/address-change.md', '#/trace/redelivery.md/1'])
  })
  it('collapses, says so to assistive technology, and remembers it', async () => {
    await rail(doc('redelivery.md'))
    const toggle = host.querySelector<HTMLButtonElement>('.doc-rail-toggle')!
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    expect(toggle.getAttribute('aria-label')).toBe('Hide the documents')
    await act(async () => toggle.click())
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    expect(links()).toEqual([])
    expect(localStorage.getItem(RAIL_KEY)).toBe('1')
    // A new page starts collapsed.
    act(() => root.unmount())
    root = createRoot(host)
    await rail(doc('redelivery.md'))
    expect(host.querySelector('.doc-rail-toggle')!.getAttribute('aria-expanded')).toBe('false')
  })
  it('is a picker on a narrow window', async () => {
    window.innerWidth = 800
    vi.spyOn(api, 'domains').mockResolvedValue(domains)
    await rail(doc('redelivery.md'))
    expect(host.querySelector('.doc-rail')).toBeNull()
    const pick = host.querySelector('select')!
    expect(pick.value).toBe('redelivery.md')
    expect([...pick.querySelectorAll('optgroup')].map((g) => [g.label, ...[...g.children].map((o) => o.textContent)])).toEqual([
      ['Blueprints', 'address-change', 'redelivery'],
      ['Domains', 'Delivery', '\u00a0\u00a0\u00a0Night'],
    ])
    await act(async () => {
      pick.value = 'night.md'
      pick.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(location.hash).toBe('#/doc/night.md')
    location.hash = ''
  })
})

describe('the remembered rail state', () => {
  it('round-trips through storage', () => {
    const m = new Map<string, string>()
    const st = { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k) }
    expect(loadCollapsed(st)).toBe(false)
    saveCollapsed(true, st)
    expect(loadCollapsed(st)).toBe(true)
    saveCollapsed(false, st)
    expect(loadCollapsed(st)).toBe(false)
  })
  it('falls back to open when storage throws', () => {
    const broken = {
      getItem: () => {
        throw new Error('SecurityError')
      },
      setItem: () => {
        throw new Error('QuotaExceededError')
      },
      removeItem: () => {
        throw new Error('SecurityError')
      },
    }
    expect(loadCollapsed(broken)).toBe(false)
    expect(() => saveCollapsed(true, broken)).not.toThrow()
  })
  it('falls back to open when reading localStorage itself throws', () => {
    const spy = vi.spyOn(globalThis, 'localStorage', 'get').mockImplementation(() => {
      throw new Error('SecurityError')
    })
    expect(loadCollapsed()).toBe(false)
    expect(() => saveCollapsed(true)).not.toThrow()
    spy.mockRestore()
  })
})
