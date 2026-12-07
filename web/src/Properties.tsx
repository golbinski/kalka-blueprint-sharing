// The kalka_ keys are kalka's (spec 6.20): Properties… sets a document's
// parents, issue and reference; Track… gives a Personal note its kind and
// parents; a hand edit of a kalka_ key is flagged with Undo, since a
// release refuses it.
import { useState } from 'react'
import { act } from './actions'
import { api, type Doc } from './api'
import { Modal } from './Modal'

/** The parents written in kalka_parent: one, or a list [a, b]. */
export function parentsOf(keys: Record<string, string>): string[] {
  const v = (keys['kalka_parent'] ?? '').trim()
  if (!v) return []
  const inner = v.startsWith('[') && v.endsWith(']') ? v.slice(1, -1) : v
  return inner
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

const lines = (s: string) =>
  s
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)

/** Whether the local user may change the document's properties. */
export function canEditProperties(doc: Doc): boolean {
  if (doc.domain?.viewing) return false
  if (doc.scope === 'personal') return true
  return !!doc.team?.held && !!doc.team.can_act
}

/** A Personal note with no kalka_ keys, offered Track…. */
export function untracked(doc: Doc): boolean {
  return doc.scope === 'personal' && Object.keys(doc.keys ?? {}).length === 0
}

export function PropertiesDialog({ doc, onClose, onDone }: { doc: Doc; onClose: () => void; onDone: () => void }) {
  const keys = doc.keys ?? {}
  const [parents, setParents] = useState(parentsOf(keys).join('\n'))
  const [issue, setIssue] = useState(keys['kalka_issue'] ?? '')
  const [reference, setReference] = useState(keys['kalka_reference'] ?? '')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const team = doc.scope !== 'personal'
  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await api.meta(doc.rel, { parents: lines(parents), set_parent: true, issue: issue.trim(), reference: reference.trim() })
      onDone()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <Modal title="Properties" busy={busy} onClose={onClose}>
      <form onSubmit={submit} className="seed-form">
        <p className="muted">
          {team
            ? `Saved as version ${(doc.team?.version ?? 0) + 1} for every member of ${doc.scope}, together with any unreleased edits.`
            : 'Saved in this file; nothing is shared from Personal.'}
        </p>
        {!doc.domain && (
          <label>
            Parents <span className="muted">(one per line: a parent blueprint's id, or a domain pin like lending/loans@v3)</span>
            <textarea rows={3} value={parents} onChange={(e) => setParents(e.target.value)} />
          </label>
        )}
        <label>
          Issue <span className="muted">(optional, scheme:id)</span>
          <input value={issue} onChange={(e) => setIssue(e.target.value)} />
        </label>
        <label>
          Blueprint reference <span className="muted">(optional, for writing hints)</span>
          <input value={reference} placeholder="kalka-blueprint@v2" onChange={(e) => setReference(e.target.value)} />
        </label>
        {err && <p className="error-text">{err}</p>}
        <div className="row">
          <button type="submit" className="primary" {...act('doc.meta')} disabled={busy}>
            {team ? 'Save and release' : 'Save'}
          </button>
          <button type="button" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </Modal>
  )
}

export function TrackDialog({ doc, onClose, onDone }: { doc: Doc; onClose: () => void; onDone: () => void }) {
  const [kind, setKind] = useState<'blueprint' | 'domain'>('blueprint')
  const [name, setName] = useState('')
  const [parents, setParents] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const submit = async (ev: React.FormEvent) => {
    ev.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await api.track(doc.rel, kind, name.trim(), lines(parents))
      onDone()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <Modal title="Track this note" busy={busy} onClose={onClose}>
      <form onSubmit={submit} className="seed-form">
        <p className="muted">kalka checks it as a draft of the kind you choose. Nothing is shared until you publish it to a team.</p>
        <fieldset>
          <legend>It is</legend>
          <label className="check">
            <input type="radio" checked={kind === 'blueprint'} onChange={() => setKind('blueprint')} /> a blueprint: a plan of work
          </label>
          <label className="check">
            <input type="radio" checked={kind === 'domain'} onChange={() => setKind('domain')} /> a domain: shared terms and invariants
          </label>
        </fieldset>
        {kind === 'domain' && (
          <label>
            Domain name <span className="muted">(lower-case, dotted for a subdomain)</span>
            <input value={name} required onChange={(e) => setName(e.target.value)} />
          </label>
        )}
        <label>
          {kind === 'domain' ? 'Parent domain pin' : 'Parents'}{' '}
          <span className="muted">(optional, one per line: a parent blueprint's id, or a domain pin like lending/loans@v3)</span>
          <textarea rows={2} value={parents} onChange={(e) => setParents(e.target.value)} />
        </label>
        {err && <p className="error-text">{err}</p>}
        <div className="row">
          <button type="submit" className="primary" {...act('doc.track')} disabled={busy}>
            Track
          </button>
          <button type="button" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </Modal>
  )
}

/** KeyEditsNote flags kalka_ keys changed by hand, with Undo. */
export function KeyEditsNote({ doc, reload }: { doc: Doc; reload: () => void }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const edits = doc.key_edits ?? []
  if (edits.length === 0) return null
  return (
    <div className="doc-head-panel row warn">
      <span className="small">
        {edits.join(', ')} {edits.length === 1 ? 'was' : 'were'} changed by hand. kalka sets these keys, so the next release is
        refused until the edit is undone; change them with Properties….
      </span>
      <button
        type="button"
        {...act('doc.meta')}
        disabled={busy}
        onClick={async () => {
          setBusy(true)
          setErr('')
          try {
            await api.undoKeys(doc.rel)
            reload()
          } catch (e) {
            setErr((e as Error).message)
          }
          setBusy(false)
        }}
      >
        Undo
      </button>
      {err && <span className="error-text">{err}</span>}
    </div>
  )
}
