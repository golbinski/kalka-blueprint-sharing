// Adoption (spec 6.21): the proposals filed on a domain, what became of
// each, and the owner's Decide… dialog. The daemon computes the states
// from the review log; the page lists them and never computes one.
import { useState } from 'react'
import { act } from './actions'
import { api, type Doc, type ProposalItem, type ProposalView } from './api'
import { Modal } from './Modal'
import { docHref, plural } from './util'

/** proposalState words where a proposal stands. */
export function proposalState(p: ProposalView): string {
  if (p.superseded) return 'superseded'
  if (p.open) return 'open'
  if (p.stamped) return `${p.outcome}, released in v${p.stamped}`
  if (p.outcome === 'declined') return 'declined'
  return `${p.outcome}, not released yet`
}

function itemLabel(it: ProposalItem): string {
  const what = it.case === 'new' ? 'new' : it.case === 'change' ? `change${it.base ? ' of v' + it.base : ''}` : 'retire'
  return `${it.kind} ${it.name} · ${what}`
}

function Source({ p }: { p: ProposalView }) {
  if (p.proposal.direct) return <>direct, by {p.author}</>
  const name = p.source_title ?? p.proposal.source_id?.slice(0, 12)
  return (
    <>
      from {p.source_rel ? <a href={docHref(p.source_rel)}>{name}</a> : name} v{p.proposal.source_version} ({p.proposal.source_team}), by {p.author}
    </>
  )
}

/** Proposals lists a domain's proposals, open ones first, with Decide… for its owner. */
export function Proposals({ doc, reload }: { doc: Doc; reload: () => void }) {
  const dm = doc.domain
  const [deciding, setDeciding] = useState<ProposalView | null>(null)
  const ps = dm?.proposals ?? []
  if (!dm || dm.viewing || ps.length === 0) return null
  const open = ps.filter((p) => p.open)
  const rest = ps.filter((p) => !p.open && !p.superseded).reverse()
  return (
    <section className="proposals" aria-label="Proposals">
      <h3>
        Proposals <span className="muted small">{open.length > 0 ? plural(open.length, 'open') : 'none open'}</span>
      </h3>
      {[...open, ...rest].map((p) => (
        <details key={p.id} open={p.open}>
          <summary>
            <span className={'tbadge ' + (p.open ? 'warn' : p.outcome === 'declined' ? 'outline' : 'ok')}>{proposalState(p)}</span> {plural(p.proposal.items.length, 'item')}{' '}
            <Source p={p} /> <span className="muted small">{p.at.slice(0, 10)}</span>
            {p.open && dm.can_adopt && (
              <button type="button" className="primary small" {...act('domain.adopt')} onClick={() => setDeciding(p)}>
                Decide…
              </button>
            )}
          </summary>
          <ul className="proposal-items">
            {p.proposal.items.map((it) => {
              const d = p.decision?.items.find((x) => x.name === it.name)
              return (
                <li key={it.name}>
                  <div className="small">
                    {itemLabel(it)}
                    {d && (d.adopted ? ` — adopted as ${d.as}` : ` — declined${d.reason ? ': ' + d.reason : ''}`)}
                  </div>
                  {it.case !== 'retire' && <pre className="small">{it.text}</pre>}
                </li>
              )
            })}
          </ul>
        </details>
      ))}
      {deciding && (
        <DecideDialog
          doc={doc}
          p={deciding}
          onClose={() => setDeciding(null)}
          onDone={() => {
            setDeciding(null)
            reload()
          }}
        />
      )}
    </section>
  )
}

/** DecideDialog is the owner's answer to one proposal: per item adopt,
 * with the id it gets for a new invariant, or decline with a reason. */
export function DecideDialog({ doc, p, onClose, onDone }: { doc: Doc; p: ProposalView; onClose: () => void; onDone: () => void }) {
  const [adopt, setAdopt] = useState<Record<string, boolean>>(() => Object.fromEntries(p.proposal.items.map((it) => [it.name, true])))
  const [ids, setIds] = useState<Record<string, string>>({})
  const [reasons, setReasons] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault()
    setBusy(true)
    setErr('')
    const a: Record<string, string> = {}
    const d: Record<string, string> = {}
    for (const it of p.proposal.items) {
      if (adopt[it.name]) a[it.name] = ids[it.name]?.trim() ?? ''
      else d[it.name] = reasons[it.name]?.trim() ?? ''
    }
    try {
      await api.adopt(doc.rel, p.id, a, d)
      onDone()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <Modal title="Decide on the proposal" busy={busy} wide onClose={onClose}>
      <form onSubmit={submit}>
        <p className="small muted">
          Adopted items are written into this domain as unreleased edits; review them, then release. The decision is final: a changed item comes back as a new proposal.
        </p>
        {p.proposal.items.map((it) => (
          <fieldset key={it.name} className="decide-item">
            <legend>{itemLabel(it)}</legend>
            {it.case !== 'retire' && <pre className="small">{it.text}</pre>}
            <label>
              <input type="radio" checked={!!adopt[it.name]} onChange={() => setAdopt({ ...adopt, [it.name]: true })} /> Adopt
            </label>
            {adopt[it.name] && it.kind === 'invariant' && it.case === 'new' && (
              <input placeholder="id (next free when empty)" aria-label={`Id for ${it.name}`} value={ids[it.name] ?? ''} onChange={(e) => setIds({ ...ids, [it.name]: e.target.value })} />
            )}
            <label>
              <input type="radio" checked={!adopt[it.name]} onChange={() => setAdopt({ ...adopt, [it.name]: false })} /> Decline
            </label>
            {!adopt[it.name] && (
              <input placeholder="Why (optional)" aria-label={`Reason for ${it.name}`} value={reasons[it.name] ?? ''} onChange={(e) => setReasons({ ...reasons, [it.name]: e.target.value })} />
            )}
          </fieldset>
        ))}
        {err && <p className="error-text">{err}</p>}
        <div className="row end">
          <button type="button" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className="primary" {...act('domain.adopt')} disabled={busy}>
            Decide
          </button>
        </div>
      </form>
    </Modal>
  )
}

/** ProposeDialog files a direct proposal: invariants and glossary blocks,
 * for this domain unless a block says otherwise. */
export function ProposeDialog({ doc, onClose, onDone }: { doc: Doc; onClose: () => void; onDone: () => void }) {
  const name = doc.domain!.name
  const [text, setText] = useState('```invariants v2\ninvariant N1: \n```\n')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await api.propose(doc.rel, text)
      onDone()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <Modal title={`Propose a change to ${name}`} busy={busy} wide onClose={onClose}>
      <form onSubmit={submit}>
        <p className="small muted">
          New items, changes written with the domain's id (invariant {name}#L3: …), and retires lines. Its owner adopts or declines each item. A remark without items is a comment.
        </p>
        <textarea rows={10} className="mono" aria-label="Items" value={text} onChange={(e) => setText(e.target.value)} />
        {err && <p className="error-text">{err}</p>}
        <div className="row end">
          <button type="button" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className="primary" {...act('domain.propose')} disabled={busy}>
            Propose
          </button>
        </div>
      </form>
    </Modal>
  )
}

/** Foundings lists the requests to found a subdomain carried by this
 * document's log, with Found it… and Decline for an owner of the target
 * team. Accepting writes the new domain document into Personal. */
export function Foundings({ doc, reload }: { doc: Doc; reload: () => void }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [made, setMade] = useState('')
  const fs = (doc.foundings ?? []).filter((f) => !f.superseded)
  if (fs.length === 0) return null
  const answer = async (id: string, decline: boolean) => {
    setBusy(true)
    setErr('')
    try {
      const r = await api.found(doc.rel, id, decline)
      if (r.path) setMade(`${r.team}/${r.domain} is in Personal, unpublished: add its prose, then publish it to ${r.team}.`)
      reload()
    } catch (e) {
      setErr((e as Error).message)
    }
    setBusy(false)
  }
  return (
    <section className="proposals" aria-label="Requests to found a subdomain">
      <h3>Requests to found a subdomain</h3>
      {fs.map((p) => (
        <details key={p.id} open={p.open}>
          <summary>
            <span className={'tbadge ' + (p.open ? 'warn' : p.outcome === 'declined' ? 'outline' : 'ok')}>{p.open ? 'open' : p.outcome}</span> {p.proposal.target} extending {p.proposal.found}, {plural(p.proposal.items.length, 'item')} <Source p={p} />
            {p.can_answer && (
              <>
                <button type="button" className="primary small" {...act('domain.found')} disabled={busy} onClick={() => answer(p.id, false)}>
                  Found it
                </button>
                <button type="button" className="small" disabled={busy} onClick={() => answer(p.id, true)}>
                  Decline
                </button>
              </>
            )}
          </summary>
          <ul className="proposal-items">
            {p.proposal.items.map((it) => (
              <li key={it.name}>
                <div className="small">{itemLabel(it)}</div>
                <pre className="small">{it.text}</pre>
              </li>
            ))}
          </ul>
        </details>
      ))}
      {made && <p className="small">{made}</p>}
      {err && <p className="error-text">{err}</p>}
    </section>
  )
}
