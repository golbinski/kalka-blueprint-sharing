// Adoption in the app (spec 6.21): a domain's proposals with their states,
// Decide… for the owner only, and the decision sent per item.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, type Doc, type ProposalView } from './api'
import { Foundings, proposalState, Proposals } from './Proposals'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLDivElement
let root: Root
beforeEach(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false
  }
  host = document.createElement('div')
  document.body.appendChild(host)
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.restoreAllMocks()
})

const open: ProposalView = {
  id: 'a'.repeat(32),
  author: 'courier@parcels.example',
  at: '2026-12-01T10:00:00Z',
  proposal: {
    target: 'loans',
    source_team: 'parcels',
    source_id: 'b'.repeat(32),
    source_version: 2,
    items: [
      { kind: 'invariant', name: 'N1', case: 'new', hash: '1', text: 'invariant N1: Online and desk renewals give the same due date' },
      { kind: 'invariant', name: 'loans#L3', case: 'retire', hash: '2', text: 'retires loans#L3' },
    ],
  },
  outcome: '',
  open: true,
  source_rel: 'parcels/renewals.md',
  source_title: 'Online renewals',
}
const decided: ProposalView = { ...open, id: 'c'.repeat(32), open: false, outcome: 'partial', stamped: 3, decision: { re: open.id, on: 2, items: [{ name: 'N1', adopted: true, as: 'L4' }, { name: 'loans#L3', adopted: false, reason: 'the desk still uses it' }] } }

const doc = (canAdopt: boolean): Doc =>
  ({ rel: 'parcels/loans-domain.md', domain: { name: 'loans', team: 'parcels', version: 2, versions: [], proposals: [decided, open], can_adopt: canAdopt } }) as unknown as Doc

it('words the states', () => {
  expect(proposalState(open)).toBe('open')
  expect(proposalState(decided)).toBe('partial, released in v3')
  expect(proposalState({ ...decided, stamped: undefined })).toBe('partial, not released yet')
  expect(proposalState({ ...open, open: false, superseded: 'x' })).toBe('superseded')
})

it('lists the proposals; only the owner decides', async () => {
  await act(async () => root.render(<Proposals doc={doc(false)} reload={() => {}} />))
  expect(host.textContent).toContain('1 open')
  expect(host.textContent).toContain('adopted as L4')
  expect(host.textContent).toContain('declined: the desk still uses it')
  expect(host.querySelector('[data-action="domain.adopt"]')).toBeNull()
  await act(async () => root.render(<Proposals doc={doc(true)} reload={() => {}} />))
  const spy = vi.spyOn(api, 'adopt').mockResolvedValue({ path: '', decision: 'd', outcome: 'partial', adopted: {}, declined: [] })
  await act(async () => (host.querySelector('[data-action="domain.adopt"]') as HTMLButtonElement).click())
  const decline = [...document.querySelectorAll('fieldset')][1].querySelectorAll('input[type=radio]')[1] as HTMLInputElement
  await act(async () => decline.click())
  await act(async () => (document.querySelector('form button[type=submit]') as HTMLButtonElement).click())
  expect(spy).toHaveBeenCalledWith('parcels/loans-domain.md', open.id, { N1: '' }, { 'loans#L3': '' })
})

it('lists founding requests; only an owner of the target team answers', async () => {
  const req = { ...open, proposal: { ...open.proposal, target: 'parcels/loans.night', found: 'parcels/loans@v2' } }
  const d = (can: boolean) => ({ rel: 'parcels/night.md', foundings: [{ ...req, can_answer: can }] }) as unknown as Doc
  await act(async () => root.render(<Foundings doc={d(false)} reload={() => {}} />))
  expect(host.textContent).toContain('parcels/loans.night extending parcels/loans@v2')
  expect(host.querySelector('[data-action="domain.found"]')).toBeNull()
  const spy = vi.spyOn(api, 'found').mockResolvedValue({ decision: 'd', domain: 'loans.night', team: 'parcels', path: '/f/Personal/loans.night-domain.md' })
  await act(async () => root.render(<Foundings doc={d(true)} reload={() => {}} />))
  await act(async () => (host.querySelector('[data-action="domain.found"]') as HTMLButtonElement).click())
  expect(spy).toHaveBeenCalledWith('parcels/night.md', open.id, false)
  expect(host.textContent).toContain('is in Personal, unpublished')
})
