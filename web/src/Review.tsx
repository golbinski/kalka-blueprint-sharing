import { useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { act } from './actions'
import { api, type Doc, type DomainRefView, type Entry, type Section } from './api'
import { render, renderParts } from './markdown'
import { Mermaid } from './Mermaid'
import { RefLayer } from './refs'
import { TraceInline } from './Trace'
import { WalkthroughBlock } from './Walkthrough'
import { groupEntries, oldThread, thread, versionAt } from './entries'
import { attestedBadge, shortName } from './scope'
import { DiagnosticsPanel } from './Diagnostics'
import { DocHeader } from './DocHeader'
import { GoalsBlock, ownNodes } from './Goals'
import { CommentButton, GlossaryBlock, InvariantBlock, InvariantsPanel, LinkContext, linkerOf, showItem, TermsPanel, UsedByPanel, useLink } from './Aids'
import { KindIcon } from './icons'
import { docHref, localTime, plural } from './util'
import { inProject, readOnly as isReadOnly } from './readonly'

export function Markdown({ src, className }: { src: string; className?: string }) {
  // render() escapes raw HTML and filters links (markdown.ts), so its output
  // is safe to insert.
  // Comments link item references, not terms (spec 6.16).
  const link = useLink()
  const html = useMemo(() => render(src, link && { items: link.items }), [src, link])
  return <div className={'md ' + (className ?? '')} dangerouslySetInnerHTML={{ __html: html }} />
}

// Notice dismissals are per viewer and per document, kept in localStorage
// (which may be missing or throw: then the notice simply comes back).
const hintKey = (id: string, code: string) => `kalka.hint-dismissed.${id}.${code}`

function hintDismissed(id: string, code: string): boolean {
  try {
    return localStorage.getItem(hintKey(id, code)) === '1'
  } catch {
    return false
  }
}

function setHintDismissed(id: string, code: string, on: boolean) {
  try {
    if (on) localStorage.setItem(hintKey(id, code), '1')
    else localStorage.removeItem(hintKey(id, code))
  } catch {
    /* not persisted */
  }
}

// SeedStrip heads a seed (spec 6.11): where it came from (the parent whose
// budded entry names it), and Promote for its owner.
function SeedStrip({ doc, reload }: { doc: Doc; reload: () => void }) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  if (!doc.seed) return null
  const s = doc.seed
  const run = async (f: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try {
      await f()
      reload()
    } catch (e) {
      setErr((e as Error).message)
    }
    setBusy(false)
  }
  return (
    <div className="doc-state seed-strip">
      <div className="row center">
        <KindIcon kind="seed" />
        <span>
          {s.parent_rel ? (
            <>
              Split off from <a href={docHref(s.parent_rel)}>{s.parent_title || s.parent_rel}</a>.
            </>
          ) : (
            <>A seed: an idea kept small until someone takes it up.</>
          )}
        </span>
        {/* In Personal every seed is yours, sent or not (spec 7.1). */}
        {(doc.role === 'owner' || doc.scope === 'personal') && (
          <button type="button" className="link" {...act('seed.promote')} disabled={busy} onClick={() => run(() => api.promote(doc.rel))}>
            Turn into a blueprint
          </button>
        )}
      </div>
      {err && <div className="error-text">{err}</div>}
    </div>
  )
}

// DomainRefStrip shows what a domain the blueprint names resolves to
// (spec 6.12): a newer version held here, dismissible; a version not kept
// here; an ambiguous team name. It never blocks anything.
function DomainRefStrip({ doc, r }: { doc: Doc; r: DomainRefView }) {
  const [, bump] = useState(0)
  const id = doc.kalka_id || doc.rel
  const newer = r.version > 0 && (r.latest ?? 0) > r.version
  const code = `domain-newer-${r.team}/${r.domain}-v${r.latest}`
  const lines: { key: string; text: React.ReactNode; dismiss?: boolean }[] = []
  if (r.ambiguous) lines.push({ key: 'amb', text: <>Two of your teams are named {r.team}, so kalka cannot tell which {r.ref} is meant.</> })
  if (!r.held) lines.push({ key: 'none', text: <>Written against {r.ref}; that domain is not on this computer.</> })
  if (r.held && r.missing)
    lines.push({ key: 'miss', text: r.version > 0 ? <>Written against version {r.version} of {r.team}/{r.domain}, which is not on this computer.</> : <>Written against {r.domain} without a version, but its document here has versions.</> })
  if (r.held && newer && !hintDismissed(id, code))
    lines.push({
      key: 'newer',
      dismiss: true,
      text: (
        <>
          The {r.domain} domain has a newer version, <a href={docHref(r.rel!)}>version {r.latest}</a>.
          {!r.missing && (
            <>
              {' '}
              This blueprint was written against <a href={docHref(r.rel!, r.version)}>version {r.version}</a>.
            </>
          )}
        </>
      ),
    })
  if (lines.length === 0) return null
  return (
    <div aria-label={`Domain ${r.ref}`}>
      {lines.map((l) => (
        <div key={l.key} className="side-note">
          <KindIcon kind="domain" />
          <span>{l.text}</span>
          {l.dismiss && (
            <button
              type="button"
              className="link"
              onClick={() => {
                setHintDismissed(id, code, true)
                bump((n) => n + 1)
              }}
            >
              Dismiss
            </button>
          )}
        </div>
      ))}
    </div>
  )
}

export interface Draft {
  anchor: string
  re?: string
  quote?: string
}

// ReleaseBody renders a release entry (spec 20.4) in words; a body that is
// not a release is shown as written.
interface Badge {
  label: string
  why: string
  warn?: boolean
}

// badges are what is unusual about an entry, each with its explanation,
// shown when the badge is clicked.
function badges(e: Entry, version: number): Badge[] {
  const out: Badge[] = []
  if (e.orphaned)
    out.push({
      label: 'section removed',
      warn: true,
      // What is gone cannot say whether it was a step or a condition.
      why: e.node ? `Nothing named ${e.node} is under that heading any more.` : 'The section it was written on is no longer in the plan.',
    })
  if (e.outdated && !e.orphaned)
    out.push({
      label: version > 0 ? `on v${version}` : 'on an earlier version',
      why: 'Written on an earlier text of the plan; the plan has changed since.',
    })
  if (!e.valid) out.push({ label: 'damaged', warn: true, why: 'Its text was changed after it was written, so kalka ignores it.' })
  if (e.valid && e.sig === 'unsigned')
    out.push({ label: 'not signed', why: 'Written by hand, not by kalka. It stays in your copy and is not shared with the team.' })
  if (e.valid && e.sig === 'invalid')
    out.push({ label: 'signature invalid: ignored', warn: true, why: `The signature does not match ${e.author}'s key, so it has no effect.` })
  if (e.valid && e.team_state === 'local-only' && e.sig !== 'unsigned' && e.sig !== 'invalid')
    out.push({ label: 'only in your copy', why: 'Signed by someone who is not in the team, so it is not shared with the team.' })
  if (e.valid && e.sig === 'attested') out.push({ label: 'carried over', why: cap(attestedBadge(e.author)) + '.' })
  if (e.incorporated_in) out.push({ label: `incorporated in v${e.incorporated_in}`, why: `The release of version ${e.incorporated_in} incorporates this.` })
  if (e.valid && e.team_state === 'removed-member')
    out.push({ label: 'former member', why: `${e.author} is no longer in the team. They wrote this while they were, so it stays.` })
  return out
}

const cap = (s: string) => (s ? s[0].toUpperCase() + s.slice(1) : s)

// VersionLine is a release in the review log: history, not conversation.
function VersionLine({ e }: { e: Entry }) {
  const r = e.release
  if (!r) return <Markdown src={e.body} className="entry-body" />
  return (
    <div className="version-line" id={'e-' + e.id} title={`plan ${r.plan}`}>
      <b>{r.deleted ? `Deleted for the team at v${r.version}` : `v${r.version}`}</b> · {localTime(e.timestamp)} · {shortName(r.owner)}
      {r.note && <> · {r.note.replace(/\s+/g, ' ')}</>}
      {!!r.incorporates && <span className="muted"> · incorporates {plural(r.incorporates, 'comment')}</span>}
    </div>
  )
}

// ExportLine is an export of a released version to its issue (spec 10.5).
function ExportLine({ e }: { e: Entry }) {
  const x = e.exported!
  return (
    <div className="version-line" id={'e-' + e.id}>
      <b>Exported v{x.version}</b> to{' '}
      {x.url ? (
        <a href={x.url} target="_blank" rel="noopener noreferrer">
          {x.issue}
        </a>
      ) : (
        x.issue
      )}{' '}
      · {localTime(e.timestamp)} · {shortName(e.author)}
    </div>
  )
}

// ApprovalLine is an approval of a released version (spec 6.18): history,
// like a release. One that does not count says why, the same on every
// peer.
function ApprovalLine({ e }: { e: Entry }) {
  const x = e.approved!
  return (
    <div className={'version-line approval-line' + (x.ignored ? ' ignored' : '')} id={'e-' + e.id}>
      <b>Approved v{x.version}</b> · {localTime(e.timestamp)} · {shortName(e.author)}
      {x.note && <> · {x.note.replace(/\s+/g, ' ')}</>}
      {x.ignored && <span className="warn-text"> · ignored: {x.ignored}</span>}
    </div>
  )
}

// ProposalLine is a proposal in the review log, and DecisionLine its
// answer (spec 6.21): history too, in words; the items are in the header.
function ProposalLine({ e }: { e: Entry }) {
  const p = e.proposal!
  const title = p.source_title ?? p.source_id?.slice(0, 8)
  return (
    <div className="version-line" id={'e-' + e.id}>
      <b>{p.found ? `Asked to found ${p.target}` : 'Proposed'}</b> {p.found ? 'with ' : ''}
      {plural(p.items.length, 'item')}
      {!p.direct && title && (
        <>
          {' '}
          from {p.source_rel ? <a href={docHref(p.source_rel)}>{title}</a> : title} v{p.source_version}
        </>
      )}
      : {p.items.map((i) => i.name).join(', ')} · {localTime(e.timestamp)} · {shortName(e.author)}
    </div>
  )
}

function DecisionLine({ e }: { e: Entry }) {
  const d = e.decision!
  const yes = d.items.filter((i) => i.adopted)
  const no = d.items.filter((i) => !i.adopted)
  const reasons = new Set(no.map((i) => i.reason ?? ''))
  const parts = []
  if (d.founded && d.founded !== '-') parts.push('founded the subdomain')
  if (yes.length > 0) parts.push('adopted ' + yes.map((i) => (i.as && i.as !== i.name ? `${i.name} as ${i.as}` : i.name)).join(', '))
  if (no.length > 0) {
    // One reason for all is said once, as for a founding declined whole.
    const one = reasons.size === 1 ? [...reasons][0] : ''
    parts.push('declined ' + no.map((i) => i.name + (i.reason && !one ? ` (${i.reason})` : '')).join(', ') + (one ? `: ${one}` : ''))
  }
  return (
    <div className="version-line" id={'e-' + e.id}>
      <b>Decided:</b> {parts.join(' · ')} · {localTime(e.timestamp)} · {shortName(e.author)}
    </div>
  )
}

// SeedLine is a seed split off from an entry, under the entry.
function SeedLine({ e }: { e: Entry }) {
  return (
    <div className="seed-line" id={'e-' + e.id}>
      ↳ {shortName(e.author)} split off a seed:{' '}
      {e.budded_rel ? (
        <a className="seed-link" href={docHref(e.budded_rel)}>
          {e.budded_title || e.budded_seed}
        </a>
      ) : (
        <span className="seed-link" title="not in your folder">
          {e.budded_title || e.budded_seed}
        </span>
      )}
    </div>
  )
}

export function EntryCard({
  e,
  replies,
  byId,
  onReply,
  onSeed,
  all,
}: {
  e: Entry
  replies: Map<string, Entry[]>
  byId: Map<string, Entry>
  onReply?: (e: Entry) => void
  onSeed?: (e: Entry) => void
  /** Every entry of the document, to tell which version one was written on. */
  all?: Entry[]
}) {
  const kids = replies.get(e.id) ?? []
  const [unfolded, setUnfolded] = useState(false)
  const [why, setWhy] = useState('')
  const named = useLink()?.items?.get(e.node ?? '')?.kind ?? 'step'
  if (e.kind === 'release') return <VersionLine e={e} />
  if (e.kind === 'exported' && e.exported) return <ExportLine e={e} />
  if (e.kind === 'approved' && e.approved) return <ApprovalLine e={e} />
  if (e.valid && e.proposal) return <ProposalLine e={e} />
  if (e.valid && e.decision) return <DecisionLine e={e} />
  if (e.kind === 'budded' && e.budded_seed) return <SeedLine e={e} />
  if (e.incorporated_in && !unfolded) {
    return (
      <div className={'entry folded kind-' + e.kind} id={'e-' + e.id}>
        <button type="button" className="link" onClick={() => setUnfolded(true)}>
          {e.kind === 'deviation' ? 'Deviation' : 'Comment'} by {shortName(e.author)} · incorporated in v{e.incorporated_in}
          {kids.length > 0 ? ` · ${plural(kids.length, 'reply', 'replies')}` : ''}
        </button>
      </div>
    )
  }
  const bs = badges(e, e.outdated && all ? versionAt(all, e.timestamp) : 0)
  const seeds = kids.filter((k) => k.kind === 'budded' && k.budded_seed)
  const talk = kids.filter((k) => !seeds.includes(k))
  return (
    <div className={'entry kind-' + e.kind} id={'e-' + e.id}>
      <div className="entry-head">
        {e.kind !== 'comment' && <span className={'kind kind-' + e.kind}>{e.kind}</span>}
        <span className="author" title={e.author}>
          {shortName(e.author)}
        </span>
        {e.node && (
          <span className="mono small muted" title={`on ${named === 'step' ? 'trace step' : named} ${e.node}`}>
            {named === 'condition' && !e.orphaned ? 'on condition ' : '#'}
            {e.node}
          </span>
        )}
        <time dateTime={e.timestamp} title={e.timestamp}>
          {localTime(e.timestamp)}
        </time>
        {(e.ext ?? []).map((x) => (
          <span key={x} className="mono small muted" title="a header field this kalka does not use">
            {x}
          </span>
        ))}
        {bs.map((b) => (
          <button
            key={b.label}
            type="button"
            className={'badge' + (b.warn ? ' warn' : '')}
            aria-expanded={why === b.why}
            onClick={() => setWhy(why === b.why ? '' : b.why)}
          >
            {b.label}
          </button>
        ))}
      </div>
      {why && <div className="badge-why">{why}</div>}
      <Markdown src={e.body} className="entry-body" />
      {e.reply_to && !byId.has(e.reply_to) && <div className="muted small">A reply to a comment that is not in this copy.</div>}
      {e.unparsed && (
        <details className="unparsed">
          <summary>text in the comments that kalka cannot read</summary>
          <pre>{e.unparsed}</pre>
        </details>
      )}
      {seeds.map((k) => (
        <SeedLine key={k.id} e={k} />
      ))}
      <div className="entry-actions">
        {onReply && (
          <button type="button" className="link" onClick={() => onReply(e)}>
            Reply
          </button>
        )}
        {onSeed && e.kind === 'deviation' && e.valid && (
          <button type="button" className="link" onClick={() => onSeed(e)}>
            Split off a seed
          </button>
        )}
      </div>
      {talk.length > 0 && (
        <div className="replies">
          {talk.map((k) => (
            <EntryCard key={k.id} e={k} replies={replies} byId={byId} onReply={onReply} onSeed={onSeed} all={all} />
          ))}
        </div>
      )}
    </div>
  )
}

// anchorKind is what the part after # in an anchor names.
function anchorKind(doc: Doc, anchor: string): 'goal' | 'invariant' | 'condition' | 'step' | 'stop' {
  if (ownNodes(doc).some((g) => `${g.section}#${g.id}` === anchor)) return 'goal'
  if (doc.invariants.some((r) => !r.domain && `${r.section}#${r.id}` === anchor)) return 'invariant'
  if (doc.walkthroughs?.some((w) => w.stops.some((s) => `${w.section}#${s.id}` === anchor))) return 'stop'
  return doc.traces.some((t) => (t.conditions ?? []).some((c) => `${t.section}#${c.name}` === anchor)) ? 'condition' : 'step'
}

export function Composer({
  doc,
  draft,
  onCancel,
  onSaved,
  lockAnchor,
}: {
  doc: Doc
  draft: Draft
  onCancel: () => void
  onSaved: () => void
  // lockAnchor shows the anchor instead of offering a choice (trace steps).
  lockAnchor?: boolean
}) {
  const [kind, setKind] = useState('comment')
  const [anchor, setAnchor] = useState(draft.anchor)
  const [quote, setQuote] = useState(draft.quote ?? '')
  const [body, setBody] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const text = useRef<HTMLTextAreaElement>(null)
  useEffect(() => text.current?.focus(), [])
  const target = draft.re ? doc.entries.find((e) => e.id === draft.re) : undefined

  const save = async () => {
    if (!body.trim()) return
    setBusy(true)
    setErr('')
    try {
      await api.addEntry({ path: doc.rel, kind, anchor, re: draft.re, quote, body })
      onSaved()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <form
      className="composer"
      onSubmit={(e) => {
        e.preventDefault()
        save()
      }}
    >
      {target && (
        <div className="muted small">
          Replying to {shortName(target.author)}, {localTime(target.timestamp)}
        </div>
      )}
      <div className="row">
        <select value={kind} onChange={(e) => setKind(e.target.value)} aria-label="Kind">
          <option value="comment">Comment</option>
          <option value="deviation">Deviation</option>
        </select>
        {lockAnchor ? (
          <span className="small muted anchor-fixed">on {anchorKind(doc, anchor)} {anchor.split('#')[1] ?? anchor}</span>
        ) : (
          <select value={anchor} onChange={(e) => setAnchor(e.target.value)} aria-label="Section">
            <option value="">The whole blueprint</option>
            {anchor.includes('#') && (
              <option value={anchor}>
                {anchorKind(doc, anchor)} {anchor.split('#')[1]}
              </option>
            )}
            {doc.headings.map((h) => (
              <option key={h.slug} value={h.slug}>
                {'\u00a0\u00a0'.repeat(Math.max(0, h.level - 1))}
                {h.text}
              </option>
            ))}
          </select>
        )}
      </div>
      <div className="muted small">
        {kind === 'deviation'
          ? 'A deviation records what was done differently from the plan, and why. It stands out for the owner.'
          : 'A comment asks, suggests or agrees. Choose Deviation to record that the work went differently from the plan.'}
      </div>
      {quote && (
        <div className="quote-edit">
          <blockquote>{quote}</blockquote>
          <button type="button" className="link" onClick={() => setQuote('')}>
            Remove quote
          </button>
        </div>
      )}
      <textarea
        ref={text}
        rows={4}
        value={body}
        onChange={(e) => setBody(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) save()
          if (e.key === 'Escape') onCancel()
        }}
        placeholder={kind === 'deviation' ? 'What was done differently from the plan, and why' : 'Your comment (Markdown)'}
        aria-label="Entry text"
      />
      <div className="muted small">Markdown works. Ctrl/⌘+Enter to add.</div>
      {err && <div className="error-text">{err}</div>}
      <div className="row end">
        <button type="button" onClick={onCancel} disabled={busy}>
          Cancel
        </button>
        <button type="submit" className="primary" {...act('entry.add')} disabled={busy || !body.trim()}>
          Add {kind}
        </button>
      </div>
    </form>
  )
}

// SectionBody renders a section with its trace and mermaid blocks drawn,
// not shown as code. title: it starts with the document's title, which the
// header shows.
function SectionBody({ s, doc, title, onComment }: { s: Section; doc: Doc; title: boolean; onComment?: (anchor: string) => void }) {
  const link = useLink()
  const parts = useMemo(() => renderParts(s.markdown, s.line, link, title), [s.markdown, s.line, link, title])
  return (
    <>
      {parts.map((p, i) => {
        if (p.kind === 'html') return <div key={i} className="md" dangerouslySetInnerHTML={{ __html: p.html }} />
        if (p.kind === 'mermaid') return <Mermaid key={i} source={p.source} />
        if (p.kind === 'invariants') return <InvariantBlock key={i} doc={doc} line={p.line} end={p.end} source={p.source} onComment={onComment} />
        if (p.kind === 'glossary') return <GlossaryBlock key={i} doc={doc} line={p.line} end={p.end} source={p.source} />
        if (p.kind === 'goals') return <GoalsBlock key={i} doc={doc} line={p.line} end={p.end} source={p.source} onComment={onComment} />
        if (p.kind === 'walkthrough') return <WalkthroughBlock key={i} doc={doc} line={p.line} source={p.source} />
        const t = doc.traces.find((x) => x.line === p.line)
        if (!t)
          return (
            <pre key={i} className="md-pre">
              <code>{p.source}</code>
            </pre>
          )
        return <TraceInline key={i} t={t} doc={doc} />
      })}
    </>
  )
}

// Below this width the notes go under the header, folded.
const NOTES_BESIDE = 780

// useWidth is an element's width, 0 until it is known.
function useWidth(el: React.RefObject<HTMLElement | null>): number {
  const [w, setW] = useState(0)
  useLayoutEffect(() => {
    const e = el.current
    if (!e) return
    const f = () => setW(e.clientWidth)
    f()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(f)
    ro.observe(e)
    return () => ro.disconnect()
  }, [el])
  return w
}

// Review is the document page (spec 11.1): the header, the text with the
// comments under the sections they are on, and beside it the notes.
export function Review({
  doc,
  reload,
  onSeed,
  onPublish,
}: {
  doc: Doc
  reload: () => void
  onSeed?: (e?: Entry) => void
  onPublish?: () => void
}) {
  const [draft, setDraft] = useState<Draft | null>(null)
  const [selection, setSelection] = useState<{ slug: string; text: string; x: number; y: number } | null>(null)
  const [unfold, setUnfold] = useState<Set<string>>(new Set())

  const { bySlug, general, orphaned, replies, byId } = useMemo(() => groupEntries(doc), [doc])
  const link = useMemo(() => linkerOf(doc), [doc])
  const page = useRef<HTMLDivElement>(null)
  const width = useWidth(page)
  const narrow = width > 0 && width < NOTES_BESIDE
  const titled = doc.sections.findIndex((s) => s.heading?.level === 1)
  // A linked reference goes to its item, by click or keyboard.
  const followItem = (e: React.MouseEvent | React.KeyboardEvent) => {
    if ('key' in e && e.key !== 'Enter') return
    const el = (e.target as HTMLElement).closest('[data-item]')
    if (el) showItem(el.getAttribute('data-item') ?? '', link)
  }

  // Scroll to a section or entry named in the location, once.
  useEffect(() => {
    const id = new URLSearchParams(location.hash.split('?')[1] ?? '').get('at')
    const el = id ? document.getElementById(id) : null
    if (!el) return
    const fold = el.closest('details')
    if (fold) fold.open = true
    el.scrollIntoView({ block: 'center' })
    // Show which one was meant (from the graph, say).
    el.classList.add('flash')
    const t = setTimeout(() => el.classList.remove('flash'), 2000)
    return () => clearTimeout(t)
  }, [])

  const captureSelection = (slug: string) => {
    const s = window.getSelection()
    const t = s?.toString().trim() ?? ''
    if (!t || !s || s.rangeCount === 0) {
      setSelection(null)
      return
    }
    const r = s.getRangeAt(0).getBoundingClientRect()
    setSelection({ slug, text: t.slice(0, 2000), x: r.left + r.width / 2, y: r.top })
  }
  // The popover is placed where the selection was; it goes when the page moves.
  useEffect(() => {
    if (!selection) return
    const off = () => setSelection(null)
    window.addEventListener('scroll', off, true)
    window.addEventListener('resize', off)
    return () => {
      window.removeEventListener('scroll', off, true)
      window.removeEventListener('resize', off)
    }
  }, [selection])

  const open = (anchor: string, quote?: string) => setDraft({ anchor, quote })
  // A kept domain version is read only (spec 6.12): comments go to the
  // current document. A project folder's document has none (spec 14.1).
  const readOnly = isReadOnly(doc)
  const onReply = readOnly ? undefined : (e: Entry) => setDraft({ anchor: e.anchor, re: e.id })
  const saved = () => {
    setDraft(null)
    setSelection(null)
    reload()
  }

  // A section's composer also takes comments on its trace steps, conditions and invariants.
  const composerFor = (anchor: string) =>
    draft && (draft.anchor === anchor || (anchor !== '' && draft.anchor.startsWith(anchor + '#'))) ? <Composer doc={doc} draft={draft} onCancel={() => setDraft(null)} onSaved={saved} /> : null

  const sectionView = (s: Section, i: number) => {
    const slug = s.heading?.slug ?? ''
    const all = s.heading ? bySlug.get(slug) ?? [] : []
    const old = unfold.has(slug) ? [] : all.filter((e) => oldThread(e, replies))
    const notes = all.filter((e) => !old.includes(e))
    const writing = s.heading && !readOnly ? composerFor(slug) : null
    return (
      <section className="sec" key={i} id={s.heading ? 's-' + slug : undefined}>
        <div className="sec-body" onMouseUp={() => s.heading && captureSelection(slug)}>
          <SectionBody s={s} doc={doc} title={i === titled} onComment={readOnly ? undefined : (a) => open(a)} />
        </div>
        {s.heading && !readOnly && !writing && (
          <CommentButton what={`“${s.heading.text}”`} onClick={() => open(slug)} />
        )}
        {(all.length > 0 || writing) && (
          <div className="sec-notes">
            {old.length > 0 && (
              <button type="button" className="link old-threads" onClick={() => setUnfold(new Set([...unfold, slug]))}>
                {plural(old.length, 'comment')} on an earlier version
              </button>
            )}
            {notes.map((e) => (
              <EntryCard key={e.id} e={e} replies={replies} byId={byId} onReply={onReply} onSeed={onSeed} all={doc.entries} />
            ))}
            {writing}
          </div>
        )}
      </section>
    )
  }

  return (
    <LinkContext.Provider value={link}>
    <div className="review-wrap" onClick={followItem} onKeyDown={followItem}>
    <RefLayer doc={doc} className="review">
      <div ref={page} className={'doc-page' + (narrow ? ' narrow' : '')} style={{ '--page-w': width ? width + 'px' : '100%' } as CSSProperties}>
      <div className="doc-top">
        <DocHeader doc={doc} reload={reload} onSeed={onSeed && (() => onSeed())} onPublish={onPublish} />
        <SeedStrip doc={doc} reload={reload} />
      </div>
      <aside className="doc-side" aria-label="Notes on this document">
        {/* Folded and unfolded anew when the notes change their place. */}
        <div key={String(narrow)}>
          {doc.domain_refs?.map((r) => <DomainRefStrip key={r.ref} doc={doc} r={r} />)}
          {!narrow && <Contents doc={doc} bySlug={bySlug} replies={replies} general={general.filter((e) => e.kind === 'comment' || e.kind === 'deviation').length} orphaned={orphaned.length} />}
          <DiagnosticsPanel doc={doc} open={!narrow} />
          <InvariantsPanel doc={doc} open={!narrow} />
          <TermsPanel doc={doc} open={!narrow} />
          <UsedByPanel doc={doc} open={!narrow} />
        </div>
      </aside>
      <div className="doc-text">
      {doc.sections.length === 0 && <p className="muted">This blueprint has no text yet.</p>}
      {selection && !readOnly && !draft && (
        <button
          type="button"
          className="sel-pop primary"
          style={{ left: selection.x, top: Math.max(8, selection.y - 44) }}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => open(selection.slug, selection.text)}
        >
          Comment
        </button>
      )}
      {doc.sections.map(sectionView)}
      {!inProject(doc) && (
        <section className="sec general" id="general">
          <div className="sec-body">
            <h2 className="log-title">General</h2>
            <p className="muted">Comments about the whole blueprint, and its versions.</p>
            {doc.log_lead && (
              <details className="unparsed">
                <summary>text at the start of the comments that kalka cannot read</summary>
                <pre>{doc.log_lead}</pre>
              </details>
            )}
          </div>
          <div className="sec-notes">
            {general.map((e) => (
              <EntryCard key={e.id} e={e} replies={replies} byId={byId} onReply={onReply} onSeed={onSeed} all={doc.entries} />
            ))}
            {!readOnly &&
              (composerFor('') ?? (
                <button type="button" className="add" onClick={() => open('')}>
                  + General comment
                </button>
              ))}
          </div>
        </section>
      )}
      {orphaned.length > 0 && (
        <section className="sec" id="orphaned">
          <div className="sec-body">
            <h2 className="log-title">On removed sections</h2>
            <p className="muted">These were written on sections that are no longer in the plan.</p>
          </div>
          <div className="sec-notes">
            {orphaned.map((e) => (
              <EntryCard key={e.id} e={e} replies={replies} byId={byId} onReply={onReply} onSeed={onSeed} all={doc.entries} />
            ))}
          </div>
        </section>
      )}
      </div>
      </div>
    </RefLayer>
    </div>
    </LinkContext.Provider>
  )
}

// useCurrent is the id of the part being read: the last one whose start is
// above the upper part of the window.
function useCurrent(ids: string[]): string {
  const [at, setAt] = useState('')
  const key = ids.join(' ')
  useEffect(() => {
    const f = () => {
      let on = ''
      for (const id of key.split(' ')) {
        const el = document.getElementById(id)
        if (el && el.getBoundingClientRect().top < 180) on = id
      }
      setAt(on)
    }
    f()
    window.addEventListener('scroll', f, { passive: true })
    return () => window.removeEventListener('scroll', f)
  }, [key])
  return at
}

// Contents lists the sections beside the text (spec 11.1), with how many
// comments each has and a dot where there is a deviation, and marks the
// one being read.
function Contents({
  doc,
  bySlug,
  replies,
  general,
  orphaned,
}: {
  doc: Doc
  bySlug: Map<string, Entry[]>
  replies: Map<string, Entry[]>
  general: number
  orphaned: number
}) {
  const rows = doc.sections.flatMap((s) => {
    if (!s.heading || s.heading.level < 2 || s.heading.level > 3) return []
    const all = (bySlug.get(s.heading.slug) ?? []).flatMap((e) => thread(e, replies).map((x) => x.e))
    const notes = all.filter((e) => e.kind !== 'release' && e.kind !== 'budded')
    return [{ id: 's-' + s.heading.slug, text: s.heading.text, level: s.heading.level, notes: notes.length, dev: notes.some((e) => e.kind === 'deviation') }]
  })
  if (!inProject(doc)) rows.push({ id: 'general', text: 'General', level: 2, notes: general, dev: false })
  if (orphaned > 0) rows.push({ id: 'orphaned', text: 'On removed sections', level: 2, notes: orphaned, dev: false })
  const at = useCurrent(rows.map((x) => x.id))
  if (rows.length < 2) return null
  return (
    <nav className="doc-contents" aria-label="Contents">
      {rows.map((x) => (
        <a
          key={x.id}
          href={'#' + x.id}
          className={'lv' + x.level}
          aria-current={x.id === at ? 'location' : undefined}
          onClick={(e) => {
            e.preventDefault()
            document.getElementById(x.id)?.scrollIntoView({ block: 'start', behavior: 'smooth' })
          }}
        >
          <span>{x.text}</span>
          {x.dev && <span className="doc-contents-dev" title="has a deviation" aria-label="has a deviation" />}
          {x.notes > 0 && (
            <span className="side-count" title={plural(x.notes, 'comment')}>
              {x.notes}
            </span>
          )}
        </a>
      ))}
    </nav>
  )
}
