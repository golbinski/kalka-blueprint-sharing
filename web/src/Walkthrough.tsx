// Walkthrough view (spec 11.1, 6.23): a trace told as a story, stop by
// stop, with the code of a step one click away and the picture growing
// beside it. The daemon resolved what the stops name and what they find;
// nothing is saved.
import { useContext, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { CodeWithNote, invariantOf, invElementId, LinkContext, linkerOf, notesOn } from './Aids'
import type { Doc, Entry, InvariantRow, Shown, Stop, TraceNode, Walkthrough } from './api'
import { highlightLines, languageOf } from './highlight'
import { allowedLink, linkPlain } from './markdown'
import { Composer, EntryCard } from './Review'
import { inProject, readOnly } from './readonly'
import { RefBox } from './refs'
import { atHref, moveTo, plural, traceHref, walkthroughHref } from './util'
import { Words } from './Kw'

export const walkTitle = (w: Walkthrough) => w.title || `Walkthrough ${w.index + 1}`
const stopAnchor = (w: Walkthrough, s: Stop) => (w.section ? `${w.section}#${s.id}` : '')

/** Story is a text of the story: terms linked, and what stands between
 * backticks as code. */
function Story({ texts, className }: { texts: string[]; className: string }) {
  const link = useContext(LinkContext)
  const html = useMemo(() => {
    const seen = new Set<number>()
    return texts.map((t) =>
      t
        .split(/(`[^`]+`)/)
        .map((p) => (/^`[^`]+`$/.test(p) ? `<code>${linkPlain(p.slice(1, -1))}</code>` : linkPlain(p, link, seen)))
        .join(''),
    )
  }, [texts, link])
  // linkPlain escapes the text and what it inserts.
  return (
    <>
      {html.map((h, i) => (
        <p key={i} className={className} dangerouslySetInnerHTML={{ __html: h }} />
      ))}
    </>
  )
}

/** WalkthroughBlock draws the block in the document: its stops as a list,
 * each opening the walkthrough there. */
export function WalkthroughBlock({ doc, line, source }: { doc: Doc; line: number; source: string }) {
  const w = doc.walkthroughs?.find((x) => x.line === line)
  if (!w || w.stops.length === 0) return <CodeWithNote source={source} />
  return (
    <div className="walk-block">
      <ol>
        {w.stops.map((s) => {
          const n = notesOn(doc.entries, stopAnchor(w, s))
          return (
            <li key={s.id}>
              <a href={walkthroughHref(doc.rel, w.index, s.id)}>{s.text}</a> <span className="item-id">{s.id}</span>
              {n > 0 && <span className="muted small"> · {plural(n, 'comment')}</span>}
            </li>
          )
        })}
      </ol>
      <a className="button" href={walkthroughHref(doc.rel, w.index)}>
        Start
      </a>
    </div>
  )
}

const stepOf = (doc: Doc, id: string): TraceNode | undefined => doc.traces.flatMap((t) => t.nodes ?? []).find((n) => n.id === id)

/** shownHref is where a card leads: the trace with the step selected, or the
 * item in its document. */
function shownHref(doc: Doc, x: Shown, linked: ReturnType<typeof linkerOf>): string | undefined {
  if (x.kind === 'step') return traceHref(doc.rel, x.trace ?? 0) + '?node=' + encodeURIComponent(x.id)
  if (x.kind === 'goal') return linked.items?.get(x.ref)?.href ?? (x.section ? atHref(doc.rel, 'goal-' + x.id) : undefined)
  const row = x.kind === 'invariant' ? invariantOf(doc, x.ref) : undefined
  return row && rowHref(doc, row)
}

const rowHref = (doc: Doc, r: InvariantRow) => atHref(doc.rel, (r.domain || r.ref.startsWith('parent#') ? 'row-' : '') + invElementId(r.ref))

/** followItem goes to the item that a link in the story names: this page has
 * no cards of its own to scroll to. */
function followItem(doc: Doc, linked: ReturnType<typeof linkerOf>, e: React.MouseEvent | React.KeyboardEvent) {
  if ('key' in e && e.key !== 'Enter') return
  const ref = (e.target as HTMLElement).closest('[data-item]')?.getAttribute('data-item')
  if (!ref) return
  const item = linked.items?.get(ref)
  const row = item?.kind === 'invariant' ? invariantOf(doc, ref) : undefined
  const href = item?.href ?? (row ? rowHref(doc, row) : item?.kind === 'goal' ? atHref(doc.rel, 'goal-' + ref) : undefined)
  if (href) location.hash = href
}

function Card({ doc, x, gone }: { doc: Doc; x: Shown; gone?: boolean }) {
  const linked = useContext(LinkContext) ?? {}
  const href = shownHref(doc, x, linked)
  const inside = (
    <>
      <span className="mono walk-id">{x.id}</span>
      <span>
        {gone && <span className="sr-only">Taken away: </span>}
        {x.text ?? <span className="muted">not found</span>}
        {x.from && <small>{x.from}</small>}
      </span>
    </>
  )
  const cls = 'walk-item ' + (x.kind ?? '') + (gone ? ' gone' : '')
  return href ? (
    <a className={cls} href={href}>
      {inside}
    </a>
  ) : (
    <div className={cls}>{inside}</div>
  )
}

/** Code is a step's code in its place: the lines of its ref marked, with a
 * few around them. What has no lines to show is said as in the step's
 * panel. */
function Code({ doc, raw }: { doc: Doc; raw: string }) {
  const r = doc.refs[raw]
  const s = r?.ok ? r.snippet : undefined
  const lines = useMemo(() => {
    if (!s?.text) return []
    const count = (t?: string) => (t ? t.replace(/\n$/, '').split('\n').length : 0)
    const [before, named] = [count(s.before), count(s.text)]
    const first = (s.start_line || 1) - before
    const text = (s.before ?? '') + s.text.replace(/\n?$/, '\n') + (s.after ?? '')
    return highlightLines(text, languageOf(s.lang, r.title, r.url)).map((html, i) => ({ n: first + i, html, on: i >= before && i < before + named }))
  }, [r, s])
  if (!r || lines.length === 0) return <RefBox info={r} raw={raw} />
  const marked = !!(s!.before || s!.after)
  const url = r.url && allowedLink(r.url) && !r.url.startsWith('#') ? r.url : ''
  return (
    <div className="walk-code">
      <div className="snippet" role="figure" aria-label={`Code: ${r.title || raw}`} tabIndex={0}>
        {lines.map((l) => (
          <div key={l.n} className={'snippet-line' + (marked && l.on ? ' on' : '')}>
            <span className="ln">{l.n}</span>
            <span className="snippet-text" dangerouslySetInnerHTML={{ __html: l.html }} />
          </div>
        ))}
      </div>
      {(r.warnings ?? []).map((w, i) => (
        <div key={i} className="refbox-warn">
          {w.text}
        </div>
      ))}
      <div className="walk-ref">
        {url ? (
          <a href={url} target="_blank" rel="noopener noreferrer">
            {r.title || raw}
          </a>
        ) : (
          <span className="mono">{r.title || raw}</span>
        )}
        {r.status && <span className="muted"> · {r.status}</span>}
      </div>
    </div>
  )
}

/** codeSteps are the steps whose code a stop can show: those it shows, and
 * for one without a ref the steps that realize it. */
function codeSteps(doc: Doc, s: Stop): { step: TraceNode; shown: boolean }[] {
  const out: { step: TraceNode; shown: boolean }[] = []
  for (const x of s.shows) {
    if (x.kind !== 'step') continue
    const own = stepOf(doc, x.id)
    const steps = own?.ref || !x.realized?.length ? [own] : x.realized.map((id) => stepOf(doc, id))
    for (const step of steps) if (step?.ref && !out.some((o) => o.step.id === step.id)) out.push({ step, shown: step === own })
  }
  return out
}

function OpenStop({ doc, w, s, heading, reload }: { doc: Doc; w: Walkthrough; s: Stop; heading: React.Ref<HTMLHeadingElement>; reload: () => void }) {
  const [how, setHow] = useState(false)
  const code = codeSteps(doc, s)
  const says = useMemo(() => (s.says ? [s.says] : []), [s.says])
  const hows = useMemo(() => (s.how ? [s.how] : []), [s.how])
  return (
    <div className="walk-tell">
      <h1 ref={heading} tabIndex={-1}>
        {s.text} <span className="mono walk-sid">{s.id}</span>
      </h1>
      <Story texts={says} className="walk-says" />
      {(s.without ?? []).map((x) => (
        <Card key={'-' + x.ref} doc={doc} x={x} gone />
      ))}
      {s.shows.map((x) => (
        <Card key={x.ref} doc={doc} x={x} />
      ))}
      {(s.finds ?? []).map((f, i) => (
        <div key={i} className="walk-find">
          <b className="mono">
            {f.item}: {f.text}
          </b>
          <Words text={f.meaning} />
        </div>
      ))}
      {(s.how || code.length > 0) && (
        <>
          {how && (
            <div className="walk-how">
              <Story texts={hows} className="walk-how-text" />
              {code.map(({ step, shown }) => (
                <div key={step.id}>
                  {(!shown || code.length > 1) && (
                    <p className="walk-step">
                      <span className="mono walk-id">{step.id}</span> {step.text}
                    </p>
                  )}
                  <Code doc={doc} raw={step.ref!} />
                </div>
              ))}
            </div>
          )}
          <button type="button" className="walk-show" aria-expanded={how} onClick={() => setHow(!how)}>
            {how ? (code.length > 0 ? 'Hide the code' : 'Hide') : 'Show me how'}
          </button>
        </>
      )}
      <Comments doc={doc} w={w} s={s} reload={reload} />
    </div>
  )
}

function Comments({ doc, w, s, reload }: { doc: Doc; w: Walkthrough; s: Stop; reload: () => void }) {
  const [draft, setDraft] = useState<{ anchor: string; re?: string } | null>(null)
  const anchor = stopAnchor(w, s)
  const byId = useMemo(() => new Map(doc.entries.map((e) => [e.id, e])), [doc])
  const replies = useMemo(() => {
    const m = new Map<string, Entry[]>()
    for (const e of doc.entries) if (e.reply_to) m.set(e.reply_to, [...(m.get(e.reply_to) ?? []), e])
    return m
  }, [doc])
  if (inProject(doc) || !anchor) return null
  const notes = doc.entries.filter((e) => e.section === w.section && e.node === s.id && !e.reply_to)
  const may = !readOnly(doc)
  if (notes.length === 0 && !may) return null
  return (
    <div className="walk-notes">
      {notes.length > 0 && <div className="small b">{plural(notes.length, 'comment')} on this stop</div>}
      {notes.map((e) => (
        <EntryCard key={e.id} e={e} replies={replies} byId={byId} onReply={may ? (x) => setDraft({ anchor, re: x.id }) : undefined} />
      ))}
      {may &&
        (draft ? (
          <Composer
            key={draft.re ?? ''}
            doc={doc}
            draft={draft}
            lockAnchor
            onCancel={() => setDraft(null)}
            onSaved={() => {
              setDraft(null)
              reload()
            }}
          />
        ) : (
          <button type="button" className="link small" onClick={() => setDraft({ anchor })}>
            Comment on this stop
          </button>
        ))}
    </div>
  )
}

/** pictureOf is the picture at a stop: the steps told, the ones it is about
 * and the ones it takes away. A walkthrough that takes steps away asks "what
 * if", so what the earlier ones told is there from its start. */
export function pictureOf(all: Walkthrough[], w: Walkthrough, at: number) {
  const tells = (l?: Shown[]) => (l ?? []).flatMap((x) => x.tells ?? [])
  const whatIf = w.stops.some((s) => s.without?.length)
  const stops = [...(whatIf ? all.slice(0, w.index).flatMap((x) => x.stops) : []), ...w.stops.slice(0, at + 1)]
  return { told: new Set(stops.flatMap((s) => tells(s.shows))), current: new Set(tells(w.stops[at].shows)), gone: new Set(tells(w.stops[at].without)) }
}

function Picture({ all: walks, w, at, open }: { all: Walkthrough[]; w: Walkthrough; at: number; open: boolean }) {
  const [all, setAll] = useState(false)
  const { told, current, gone } = pictureOf(walks, w, at)
  const groups = (w.picture ?? [])
    .map((g) => ({ ...g, steps: g.steps.filter((s) => all || told.has(s.id) || gone.has(s.id)) }))
    .filter((g) => g.steps.length > 0)
  return (
    <aside id="walk-picture" className={'walk-picture' + (open ? ' open' : '')} aria-label="The picture so far">
      <h2>{all ? 'All steps' : 'The picture so far'}</h2>
      {groups.length === 0 && <p className="muted small">It starts with the first step.</p>}
      {groups.map((g) => (
        <section key={g.trace + ' ' + (g.id ?? '')}>
          {g.id && (
            <h3>
              <span className="mono walk-id">{g.id}</span> {g.text}
            </h3>
          )}
          <ul className="plain">
            {g.steps.map((s) => (
              <li
                key={s.id}
                className={[told.has(s.id) && 'told', current.has(s.id) && 'current', gone.has(s.id) && 'gone'].filter(Boolean).join(' ') || undefined}
                aria-current={current.has(s.id) ? 'step' : undefined}
              >
                <span className="mono walk-id">{s.id}</span>
                <span>
                  {gone.has(s.id) && <span className="sr-only">Taken away: </span>}
                  {s.text}
                  {all && !told.has(s.id) && !gone.has(s.id) && <span className="sr-only"> (not told yet)</span>}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ))}
      <button type="button" className="walk-show" aria-pressed={all} onClick={() => setAll(!all)}>
        {all ? 'Only what was told' : 'Show all steps'}
      </button>
    </aside>
  )
}

const SHOWN_BEFORE = 2
// Where the arrow keys belong to what has the focus.
const KEYS_TAKEN = 'input, textarea, select, [contenteditable="true"], .snippet, [role="dialog"], dialog'

export function WalkthroughPage({ doc, index, stop, reload }: { doc: Doc; index: number; stop?: string; reload: () => void }) {
  const linker = useMemo(() => linkerOf(doc), [doc])
  const walks = doc.walkthroughs ?? []
  const w = walks[index] ?? walks[0]
  const at = Math.max(0, w?.stops.findIndex((s) => s.id === stop) ?? 0)
  const here = w ? `${w.index}/${at}` : ''
  const [picture, setPicture] = useState(false)
  // The place whose earlier stops are unfolded.
  const [unfolded, setUnfolded] = useState('')
  const heading = useRef<HTMLHeadingElement>(null)
  const came = useRef(stop ? '' : here)
  useLayoutEffect(() => {
    if (came.current === here) return
    came.current = here
    const el = heading.current
    if (!el) return
    el.focus({ preventScroll: true })
    el.scrollIntoView?.({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
  }, [here])

  const go = (i: number) => {
    if (w?.stops[i]) moveTo(walkthroughHref(doc.rel, w.index, w.stops[i].id))
  }
  // On a narrow page the picture opens below the story: bring it in sight.
  useEffect(() => {
    if (picture) document.getElementById('walk-picture')?.scrollIntoView?.({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
  }, [picture])
  const goRef = useRef(go)
  goRef.current = go
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const by = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
      if (!by || e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
      if ((e.target instanceof Element && e.target.closest(KEYS_TAKEN)) || document.querySelector('[role="dialog"], dialog[open]')) return
      goRef.current(at + by)
    }
    window.addEventListener('keydown', on)
    return () => window.removeEventListener('keydown', on)
  }, [at])

  if (!w || w.stops.length === 0)
    return (
      <div className="page">
        <div className="empty">
          {w ? 'No stop of this walkthrough can be read. The document shows it as it is written.' : 'This document has no walkthrough.'} <a href={atHref(doc.rel, w?.section ?? '')}>Open the document</a>
        </div>
      </div>
    )
  const s = w.stops[at]
  const last = at === w.stops.length - 1
  const next = walks.slice(w.index + 1).find((x) => x.stops.length > 0)
  const folded = unfolded === here ? 0 : Math.max(0, at - SHOWN_BEFORE)
  const trace = s.shows.find((x) => x.kind === 'step')?.trace ?? w.picture?.[0]?.trace
  const open = (x: Walkthrough) => (e: React.MouseEvent) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return
    e.preventDefault()
    moveTo(walkthroughHref(doc.rel, x.index, x.stops[0]?.id))
  }
  return (
    <LinkContext.Provider value={linker}>
      <div className="walk" onClick={(e) => followItem(doc, linker, e)} onKeyDown={(e) => followItem(doc, linker, e)}>
        <div className="walk-body">
          {walks.length > 1 ? (
            <nav className="walk-which" aria-label="Walkthroughs of this document">
              {walks.map((x) => (
                <a key={x.index} href={walkthroughHref(doc.rel, x.index, x.stops[0]?.id)} aria-current={x === w ? 'true' : undefined} onClick={open(x)}>
                  {walkTitle(x)}
                </a>
              ))}
            </nav>
          ) : (
            <p className="walk-title">{walkTitle(w)}</p>
          )}
          <div className="walk-cols">
            <div>
              <ol className="walk-path">
                {folded > 0 && (
                  <li>
                    <button type="button" className="walk-past" aria-expanded={false} onClick={() => setUnfolded(here)}>
                      {plural(folded, 'earlier stop')}
                    </button>
                  </li>
                )}
                {w.stops.slice(folded, at).map((x, i) => (
                  <li key={x.id}>
                    <button type="button" className="walk-past" onClick={() => go(folded + i)}>
                      {x.text}
                    </button>
                  </li>
                ))}
                <li className="now" aria-current="step">
                  <OpenStop key={here} doc={doc} w={w} s={s} heading={heading} reload={reload} />
                </li>
              </ol>
              {last && (
                <div className="walk-end">
                  {!!w.not_told?.length && <p className="muted">Not told: {w.not_told.map((n) => `${n.id} ${n.text}`).join(', ')}</p>}
                  {next ? (
                    <button type="button" className="primary" onClick={() => moveTo(walkthroughHref(doc.rel, next.index, next.stops[0].id))}>
                      {walkTitle(next)}
                    </button>
                  ) : (
                    trace !== undefined && <a href={traceHref(doc.rel, trace)}>See the whole trace</a>
                  )}
                </div>
              )}
              <button type="button" className="link walk-picture-link" aria-expanded={picture} aria-controls="walk-picture" onClick={() => setPicture(!picture)}>
                {picture ? 'Hide the picture' : 'The picture so far'}
              </button>
            </div>
            <Picture all={walks} w={w} at={at} open={picture} />
          </div>
        </div>
        <nav className="walk-nav" aria-label="Stops">
          <button type="button" disabled={at === 0} onClick={() => go(at - 1)}>
            Back
          </button>
          <div className="walk-dots">
            <span className="sr-only">
              Stop {at + 1} of {w.stops.length}
            </span>
            {w.stops.map((x, i) => (
              <i key={x.id} className={i <= at ? 'on' : undefined} />
            ))}
          </div>
          <button type="button" className="primary" disabled={last} onClick={() => go(at + 1)}>
            Next
          </button>
        </nav>
      </div>
    </LinkContext.Provider>
  )
}
