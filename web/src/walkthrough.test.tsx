// @vitest-environment jsdom
// A walkthrough: its stops in the document, and the page that tells it
// (spec 6.23, 11.1).
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Doc, Entry, Shown, Walkthrough } from './api'
import { DocBar } from './DocNav'
import { renderParts } from './markdown'
import { moveTo, parseRoute, useRoute, walkthroughHref } from './util'
import { pictureOf, WalkthroughBlock, WalkthroughPage } from './Walkthrough'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const show = (id: string, text: string, more: Partial<Shown> = {}): Shown => ({ ref: id, kind: 'step', id, text, tells: [id], ...more })
const node = (id: string, text: string, ref?: string) => ({ id, lane: id[0], text, ref })
const picture = [
  { trace: 0, id: 'B1', text: 'Remind the member', steps: [{ id: 'C1', text: 'Find loans' }, { id: 'C2', text: 'Send' }] },
  { trace: 0, id: 'B2', text: 'Write it down', steps: [{ id: 'C3', text: 'Mark the loan' }, { id: 'C4', text: 'Count' }] },
]
const not_told = [{ id: 'C4', text: 'Count' }]
const walks: Walkthrough[] = [
  {
    index: 0, line: 10, section: 'night', title: 'A night', picture, not_told,
    stops: [
      { id: 'W1', text: 'The night begins', line: 11, says: 'A hold is due `today` <b>.', shows: [show('B1', 'Remind the member', { realized: ['C1', 'C2'], tells: ['C1', 'C2'] })] },
      { id: 'W2', text: 'A letter goes out', line: 14, says: 'It is sent.', how: 'Look at `send`.', shows: [show('C2', 'Send')] },
      { id: 'W3', text: 'Nobody waits', line: 17, shows: [show('I1', 'One reminder a day', { kind: 'invariant', tells: undefined, from: 'library' })] },
      { id: 'W4', text: 'It is written down', line: 20, shows: [show('C3', 'Mark the loan')] },
    ],
  },
  {
    index: 1, line: 30, section: 'what-if', title: 'What if?', picture, not_told,
    stops: [
      {
        id: 'V1', text: 'Without the mark', line: 31, shows: [show('C1', 'Find loans')], without: [show('C3', 'Mark the loan')],
        finds: [{ name: 'unestablished', item: 'C1', text: 'unestablished marked: not true on C1', meaning: 'A step `requires` a condition.' }],
      },
    ],
  },
]
const doc = (more: Partial<Doc> = {}) =>
  ({
    path: 'plans/a b.md', rel: 'plans/a b.md', title: 'Reminders', role: 'owner', self: '', rev: '', scope: 'team/lib', kind: 'blueprint', keys: {},
    sections: [], headings: [], entries: [], problems: [], invariants: [], glossary: { state: 'none', terms: [] },
    traces: [{ index: 0, line: 1, source: '', divergences: [], graph: 0, nodes: [node('B1', 'Remind the member'), node('C1', 'Find loans', 'gh:a.go#L5-L6'), node('C2', 'Send', 'gh:b.go#L1'), node('C3', 'Mark the loan')] }],
    refs: {
      'gh:a.go#L5-L6': { ref: 'gh:a.go#L5-L6', plugin: 'github', ok: true, title: 'a.go · L5–6', url: 'https://github.com/x/y/blob/z/a.go#L5-L6', snippet: { lang: 'go', start_line: 5, text: 'five\nsix\n', before: 'three\nfour\n', after: 'seven\n' } },
      'gh:b.go#L1': { ref: 'gh:b.go#L1', plugin: 'github', ok: false, error: 'not found' },
    },
    walkthroughs: walks,
    ...more,
  }) as unknown as Doc

let host: HTMLElement
let root: Root
beforeEach(() => {
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
  vi.stubGlobal('matchMedia', () => ({ matches: true }))
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  history.replaceState(null, '', '#')
  vi.unstubAllGlobals()
})

function Page({ d }: { d: Doc }) {
  const r = useRoute()
  return r.view === 'walkthrough' ? <WalkthroughPage doc={d} index={r.index} stop={r.stop} reload={() => {}} /> : null
}
const at = (index: number, stop?: string, d = doc()) => {
  return act(async () => {
    root.render(<Page d={d} />)
    moveTo(walkthroughHref(d.rel, index, stop))
  })
}
const button = (name: string) => [...host.querySelectorAll('button')].find((b) => b.textContent === name)
const click = (name: string) => act(async () => button(name)!.click())
const press = (key: string, on: Element = document.body, more: KeyboardEventInit = {}) => act(async () => void on.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, ...more })))
const title = () => host.querySelector('h1')!.textContent
const path = () => [...host.querySelectorAll('.walk-past')].map((b) => b.textContent)

describe('a walkthrough', () => {
  it('has an address that counts from 1, with the stop', () => {
    expect(walkthroughHref('plans/a b.md', 0, 'W2')).toBe('#/walkthrough/plans%2Fa%20b.md/1/W2')
    expect(parseRoute('#/walkthrough/plans%2Fa%20b.md/2')).toEqual({ view: 'walkthrough', path: 'plans/a b.md', index: 1, stop: undefined })
    expect(parseRoute('#/walkthrough/plans%2Fa%20b.md/1/W2')).toEqual({ view: 'walkthrough', path: 'plans/a b.md', index: 0, stop: 'W2' })
  })

  it('is a view only where the document has one', async () => {
    const bar = (d: Doc) => act(async () => root.render(<DocBar doc={d} scope="team/lib" view="doc" traceIndex={0} />))
    await bar(doc({ walkthroughs: undefined }))
    expect(host.querySelector('.tabs')!.textContent).toBe('DocumentTraceGraph')
    await bar(doc())
    expect(host.querySelector('.tabs a:last-child')!.getAttribute('href')).toBe('#/walkthrough/plans%2Fa%20b.md/1')
  })

  it('stands in the document as the list of its stops', async () => {
    expect(renderParts('# A\n\n```walkthrough\nstop W1: x\n```\n', 1).find((p) => p.kind === 'walkthrough')).toMatchObject({ line: 3 })
    await act(async () => root.render(<WalkthroughBlock doc={doc()} line={10} source="" />))
    const links = [...host.querySelectorAll('li a')]
    expect(links.map((a) => a.textContent)).toEqual(walks[0].stops.map((s) => s.text))
    expect(links[1].getAttribute('href')).toBe('#/walkthrough/plans%2Fa%20b.md/1/W2')
    expect(host.querySelector('a.button')!.textContent).toBe('Start')
    await act(async () => root.render(<WalkthroughBlock doc={doc()} line={99} source="stop X" />))
    expect(host.querySelector('pre')!.textContent).toBe('stop X')
  })

  it('goes on and back without entries in the history, and folds what is long past', async () => {
    await at(0)
    const entries = history.length
    expect(title()).toBe('The night begins W1')
    expect(host.querySelector('.walk-says')!.innerHTML).toBe('A hold is due <code>today</code> &lt;b&gt;.')
    expect(host.textContent).not.toContain('A letter goes out')
    expect(button('Back')!.disabled).toBe(true)
    await click('Next')
    expect(location.hash).toBe('#/walkthrough/plans%2Fa%20b.md/1/W2')
    expect(document.activeElement).toBe(host.querySelector('h1'))
    await press('ArrowRight')
    await press('ArrowRight')
    await press('ArrowRight')
    expect(title()).toBe('It is written down W4')
    expect(path()).toEqual(['1 earlier stop', 'A letter goes out', 'Nobody waits'])
    await click('1 earlier stop')
    expect(path()).toEqual(['The night begins', 'A letter goes out', 'Nobody waits'])
    await click('A letter goes out')
    expect(title()).toBe('A letter goes out W2')
    await press('ArrowLeft')
    expect(title()).toBe('The night begins W1')
    expect(history.length).toBe(entries)
  })

  it('leaves the arrow keys to who writes or scrolls code', async () => {
    await at(0, 'W1')
    await press('ArrowRight', document.body, { altKey: true })
    await click('Show me how')
    await press('ArrowRight', host.querySelector('.snippet')!)
    expect(title()).toBe('The night begins W1')
    await click('Comment on this stop')
    await press('ArrowRight', host.querySelector('textarea')!)
    expect(title()).toBe('The night begins W1')
    expect(host.querySelector('.anchor-fixed')!.textContent).toBe('on stop W1')
  })

  it('shows the code of a step, and of the steps that realize it', async () => {
    await at(0, 'W1')
    expect(host.querySelector('.walk-code')).toBeNull()
    await click('Show me how')
    const lines = [...host.querySelectorAll('.walk-code .snippet-line')]
    expect(lines.map((l) => [l.querySelector('.ln')!.textContent, l.classList.contains('on')])).toEqual([['3', false], ['4', false], ['5', true], ['6', true], ['7', false]])
    expect(host.querySelector('.walk-ref a')!.getAttribute('href')).toBe('https://github.com/x/y/blob/z/a.go#L5-L6')
    expect([...host.querySelectorAll('.walk-step')].map((p) => p.textContent)).toEqual(['C1 Find loans', 'C2 Send'])
    expect(host.querySelector('.refbox')!.textContent).toContain('Not resolved: not found')
    await click('Next')
    expect(button('Show me how')!.getAttribute('aria-expanded')).toBe('false')
    await click('Show me how')
    expect(host.querySelector('.walk-how-text')!.innerHTML).toBe('Look at <code>send</code>.')
    await at(0, 'W4')
    expect(button('Show me how')).toBeUndefined()
  })

  it('takes a step away and says what that finds', async () => {
    await at(1)
    expect([...host.querySelectorAll('.walk-item')].map((x) => [x.classList.contains('gone'), x.getAttribute('href')])).toEqual([
      [true, '#/trace/plans%2Fa%20b.md/1?node=C3'],
      [false, '#/trace/plans%2Fa%20b.md/1?node=C1'],
    ])
    expect(host.querySelector('.walk-find')!.textContent).toBe('C1: unestablished marked: not true on C1A step requires a condition.')
    expect(host.querySelector('.walk-picture li.gone')!.textContent).toContain('Mark the loan')
  })

  it('draws the steps told, and at a what-if those told before', async () => {
    expect([...pictureOf(walks, walks[0], 1).told]).toEqual(['C1', 'C2'])
    expect([...pictureOf(walks, walks[1], 0).told]).toEqual(['C1', 'C2', 'C3'])
    await at(0, 'W2')
    const steps = () => [...host.querySelectorAll('.walk-picture li')].map((l) => l.className)
    expect(steps()).toEqual(['told', 'told current'])
    await click('Show all steps')
    expect(steps()).toEqual(['told', 'told current', '', ''])
  })

  it('ends with what is not told, the next one, and after the last the trace', async () => {
    await at(0, 'W4')
    expect(host.querySelector('.walk-end p')!.textContent).toBe('Not told: C4 Count')
    expect(button('Next')!.disabled).toBe(true)
    await act(async () => host.querySelector<HTMLElement>('.walk-end button')!.click())
    expect(title()).toBe('Without the mark V1')
    expect(host.querySelector('.walk-end a')!.getAttribute('href')).toBe('#/trace/plans%2Fa%20b.md/1')
  })

  it('shows the comments of a stop, and none in a project folder', async () => {
    const e = { id: 'e1', kind: 'comment', author: 'Ada <ada@example.org>', timestamp: '2026-01-02T03:04:05Z', anchor: 'night#W2', section: 'night', node: 'W2', body: 'Which letter?' } as unknown as Entry
    await at(0, 'W2', doc({ entries: [e] }))
    expect(host.querySelector('.walk-notes')!.textContent).toMatch(/1 comment on this stop.*Which letter\?/s)
    await at(0, 'W1', doc({ entries: [e] }))
    expect(host.textContent).not.toContain('Which letter?')
    await at(0, 'W2', doc({ role: 'reader' }))
    expect(host.querySelector('.walk-notes')).toBeNull()
  })
})
