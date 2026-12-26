// Trace view (spec 11.1, 6.10): a trace block as lanes side by side, the
// divergences the daemon computed, on a canvas, and a panel over it with
// those differences or the details of a step. Layout is computed in
// traceLayout.ts; nothing is saved.
import { useCallback, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { GuardsList, invariantOf, Linked, LinkContext, linkerOf, showItem, termFor, useLink } from './Aids'
import { useCanvas, ZoomButtons } from './Canvas'
import { arrowHead, wirePath, type Box } from './graphLayout'
import { Icon } from './icons'
import { classHelp, Condition, FollowContext, Kw, Words, type Follow } from './Kw'
import type { Doc, Entry, RefView, Trace, TraceNode, TraceProblem } from './api'
import { Composer, EntryCard } from './Review'
import { inProject, readOnly } from './readonly'
import { clampWidth, DEFAULT_PANEL, loadWidth, saveWidth, widePreset } from './panelWidth'
import { RefBox, RefLayer } from './refs'
import { cardFinding, cardNeed, cardsOf, changed, commentSteps, finding, findingRows, findingText, hasContracts, lineRows, loud, NEUTRAL, routeStory, routeText, stepComments, titleRows, toldBy, type Card, type Line, shortRef } from './traceCard'
import { ASSUME_LINE, CARD_W, groupDivs, layout, type Edge, type Grouped, type Layout } from './traceLayout'
import { ruleText } from './diag'
import { termDef } from './markdown'
import { plural, scrollWithin, traceHref } from './util'
import { attentionText, CHANGE, COMPARES, JUDGE, KEYWORDS, NO_FINDINGS, QUESTION, QUIET, READING, tally, type Keyword } from './words'

// FindingText is a finding: its class, what it is about, and why, in the
// words of the file. A question and what depends on this reader are quiet.
// It has two lines at most, and the hover has all of it and what the
// invariants it names say. at is its place on the card.
function FindingText({ d, t, doc, at }: { d: Grouped; t: Trace; doc: Doc; at: number }) {
  const f = cardFinding(d, t)
  const says = itemsOf(d, doc).map((x) => `${x.ref}${x.statement ? ': ' + x.statement : ''}`)
  return (
    <span className={'tfinding' + (loud(d) ? '' : ' quiet')} data-finding={at} title={[findingText(d, t), ...says, classHelp(f.name)].filter(Boolean).join('\n')}>
      {loud(d) && <Icon name="attention" />}
      <span className="cut" style={{ WebkitLineClamp: findingRows(f) }}>
        <b>{f.name}</b>
        {f.about && <span className="kw"> {f.about}</span>}: <Words text={f.says} />
      </span>
    </span>
  )
}

// refLabel is how a node shows its reference: the plugin's title when it
// resolved, else the payload.
function refLabel(ref: string, r?: RefView): string {
  if (r?.ok && r.title) return r.title
  return r?.payload || ref
}

// nodeEntries are the top-level entries anchored to a step or a condition
// of this block; one on a condition counts at the step that first names it.
export function nodeEntries(doc: Doc, t: Trace, id?: string): Entry[] {
  if (!t.section) return []
  const at = commentSteps(t)
  return doc.entries.filter((e) => e.section === t.section && e.node && at.has(e.node) && (!id || at.get(e.node) === id) && !e.reply_to)
}

type Tag = Extract<Keyword, 'ensures' | 'requires' | 'ends'>

/** What a picked difference lights up: its steps and its conditions. For one
 * about a route, the steps and edges on it; the rest is dimmed, but for the
 * steps with a tag, which say what they do to the condition. */
export interface Highlight {
  nodes: Set<string>
  conditions: Set<string>
  tags: Map<string, Tag[]>
  /** A condition is followed: nothing here needs attention. */
  follow?: boolean
  route?: { edges: Set<string>; question: boolean }
}

const edgeKey = (from: string, to: string, back: boolean) => [from, back ? 'back' : 'next', to].join(' ')

export function highlightOf(t: Trace, d: Grouped): Highlight {
  const about = d.class === 'unestablished' || d.class === 'dropped' ? (d.names ?? []) : []
  const lit: Highlight = { nodes: new Set([d.node, ...(d.nodes ?? [])]), conditions: new Set(about), tags: new Map() }
  if (!d.route) return lit
  const tag = (id: string, k: Tag) => lit.tags.set(id, [...(lit.tags.get(id) ?? []), k])
  if (d.class === 'unestablished') {
    const { ended, elsewhere } = routeStory(t, d)
    tag(d.node, 'requires')
    if (ended) tag(ended, 'ends')
    else for (const id of elsewhere) tag(id, 'ensures')
  }
  lit.nodes = new Set(d.route.map((s) => s.step))
  lit.route = { edges: new Set(d.route.slice(1).map((s, i) => edgeKey(d.route![i].step, s.step, s.by === 'back'))), question: d.class === QUESTION }
  return lit
}

/** routeBox is the box round the steps and the arrows of a route. */
export function routeBox(l: Layout, lit?: Highlight): Box | null {
  if (!lit?.route) return null
  const [xs, ys]: [number[], number[]] = [[], []]
  for (const id of lit.nodes) {
    const p = l.placed.get(id)
    if (p) (xs.push(p.x, p.x + CARD_W), ys.push(p.y, p.y + p.h))
  }
  for (const e of l.edges) {
    if (e.kind === 'realizes' || !lit.route.edges.has(edgeKey(e.from, e.to, e.kind === 'back'))) continue
    for (const [x, y] of e.points) (xs.push(x), ys.push(y))
  }
  if (xs.length === 0) return null
  const [x, y] = [Math.min(...xs), Math.min(...ys)]
  return { x, y, w: Math.max(...xs) - x, h: Math.max(...ys) - y }
}

/** followed lights up the steps that name a condition. */
export function followed(t: Trace, name: string): Highlight {
  const tags = new Map<string, Tag[]>()
  for (const { keyword, steps } of toldBy(t, name)) for (const id of steps) tags.set(id, [...(tags.get(id) ?? []), keyword])
  return { nodes: new Set(tags.keys()), conditions: new Set([name]), tags, follow: true }
}

// TermChip is a term a step changes, with its definition on hover and, in
// the panel, on focus.
function TermChip({ value, focusable, className, children }: { value: string; focusable?: boolean; className?: string; children: React.ReactNode }) {
  const found = termFor(useLink(), value)
  const cls = [className, found ? 'term' : '', found?.alias ? 'alias' : ''].filter(Boolean).join(' ')
  return (
    <span
      className={cls}
      tabIndex={found && focusable ? 0 : undefined}
      data-term={found?.term.term}
      data-def={found && termDef(found.term, found.alias)}
      title={found ? undefined : `${value}: not in the glossary`}
    >
      {children}
    </span>
  )
}

// ContractLine is a line of the block on a card: a quotation of the file.
function ContractLine({ l, doc, lit }: { l: Line; doc: Doc; lit?: Highlight }) {
  const cond = l.keyword !== 'changes' && l.keyword !== 'guards'
  return (
    <span className={'tline' + (cond && lit?.conditions.has(l.value) ? (lit.follow ? ' hl follow' : ' hl') : '')}>
      <span className="cut" style={{ WebkitLineClamp: lineRows(l) }}>
        <Kw k={l.keyword} />{' '}
        {cond ? (
          <Condition name={l.value} title={l.help} />
        ) : l.keyword === 'changes' ? (
          <TermChip value={l.value} className="mono">
            {l.value}
          </TermChip>
        ) : (
          <span className="mono" title={statementOf(doc, l.value)}>
            {l.value}
          </span>
        )}
        {l.text && <span title={l.help}>: {l.text}</span>}
      </span>
    </span>
  )
}

function NodeCard({
  t,
  p,
  doc,
  card,
  selected,
  onSelect,
  lit,
  dim,
}: {
  t: Trace
  p: Layout['placed'] extends Map<string, infer V> ? V : never
  doc: Doc
  card: Card
  selected: boolean
  lit?: Highlight
  dim: boolean
  onSelect: Pick
}) {
  const n = p.node
  const ref = n.ref ? doc.refs[n.ref] : undefined
  const tags = lit?.tags.get(n.id) ?? []
  const cls = ['tnode', card.findings.some(loud) ? 'div' : '', n.change ? 'chg-' + n.change : '', selected ? 'selected' : '', lit?.nodes.has(n.id) ? 'hl' + (lit.follow ? ' follow' : lit.route?.question ? ' question' : '') : '', dim ? 'dim' : '']
    .filter(Boolean)
    .join(' ')
  // The whole card can be clicked, a finding on it for that finding; the
  // button in it is what the keyboard reaches, beside the conditions, which
  // are buttons of their own. The step's panel has its findings as buttons.
  const click = (e: React.MouseEvent) => {
    const at = (e.target as Element).closest<HTMLElement>('[data-finding]')?.dataset.finding
    onSelect(n.id, at === undefined ? undefined : card.findings[+at])
  }
  return (
    <div className={cls} data-node={n.id} style={{ left: p.x, top: p.y, width: CARD_W, height: p.h }} onClick={click}>
      {tags.length > 0 && (
        <span className={'ttags' + (lit?.follow ? ' follow' : tags.includes('ends') ? ' ends' : '')}>
          {tags.map((k) => (
            <Kw key={k} k={k} />
          ))}
        </span>
      )}
      <button type="button" data-node={n.id} className="tnode-main" aria-pressed={selected}>
        <span className="tnode-title" style={{ WebkitLineClamp: titleRows(n) }}>
          <span className="tid">{n.id}</span> <b>{n.text}</b>
        </span>
        {n.ref && (
          <span className={'tref' + (ref?.ok ? '' : ' unresolved')} title={ref?.ok ? n.ref : `${n.ref}: ${ref?.error ?? 'not resolved'}`}>
            {shortRef(refLabel(n.ref, ref))}
          </span>
        )}
        {(n.change || card.comments > 0) && (
          <span className="tbadges">
            {n.change && (
              <span className={'tbadge chg chg-' + n.change} title={CHANGE[n.change]}>
                change {n.change}
              </span>
            )}
            {card.comments > 0 && <span className="tbadge count">{plural(card.comments, 'comment')}</span>}
          </span>
        )}
        {card.findings.map((d, i) => (
          <FindingText key={i} d={d} t={t} doc={doc} at={i} />
        ))}
      </button>
      {card.lines.map((l) => (
        <ContractLine key={l.keyword + ' ' + l.value} l={l} doc={doc} lit={lit} />
      ))}
    </div>
  )
}

/** Pick selects a step, with a finding on it when that was picked. */
type Pick = (id: string, d?: Grouped) => void

/** drawing is what every card says and where it stands. all shows every
 * contract line. */
interface Drawing {
  cards: Map<string, Card>
  l: Layout
}
function useDrawing(t: Trace | undefined, doc: Doc, all: boolean): Drawing | undefined {
  return useMemo(() => {
    if (!t?.nodes) return undefined
    const link = linkerOf(doc)
    const cards = cardsOf(t, all, stepComments(doc, t), (v) => termFor(link, v)?.term.term)
    return { cards, l: layout(t, (n) => cardNeed(t, n, cards.get(n.id)!)) }
  }, [t, doc, all])
}

/** chain is a step, what it realizes and what it is realized by, all the way
 * up and down. */
export function chain(t: Trace, id: string): Set<string> {
  const nodes = t.nodes ?? []
  const out = new Set([id])
  const walk = (x: string, next: (x: string) => string[]) => {
    for (const y of next(x)) {
      if (out.has(y)) continue
      out.add(y)
      walk(y, next)
    }
  }
  walk(id, (x) => nodes.find((n) => n.id === x)?.realizes ?? [])
  walk(id, (x) => nodes.filter((n) => n.realizes?.includes(x)).map((n) => n.id))
  return out
}

// TraceDiagram draws one valid block. scale shrinks it. The lines of active stand out, and what the selected step
// has nothing to do with is dimmed.
export function TraceDiagram({
  t,
  doc,
  drawing: { cards, l },
  scale = 1,
  selected,
  active,
  onSelect,
  lit,
}: {
  t: Trace
  doc: Doc
  drawing: Drawing
  scale?: number
  selected?: string
  active?: string
  lit?: Highlight
  onSelect: Pick
}) {
  const follow = !!useContext(FollowContext)?.name
  const on = useMemo(() => active && chain(t, active), [t, active])
  const near = useMemo(() => selected && chain(t, selected), [t, selected])
  const route = lit?.route
  const wire = (e: Edge) => {
    if (route) return 'twire is-' + e.kind + (e.kind !== 'realizes' && route.edges.has(edgeKey(e.from, e.to, e.kind === 'back')) ? ' route' + (route.question ? ' question' : '') : ' off')
    const lights = on && (e.kind === 'realizes' ? on.has(e.from) && on.has(e.to) : e.from === active || e.to === active)
    return 'twire is-' + e.kind + (lights ? ' on' : on ? ' off' : '')
  }
  const text = (name: string) => t.conditions?.find((c) => c.name === name)?.text
  return (
    <div className="tdiagram-outer" style={{ width: l.width * scale, height: l.height * scale }}>
      <div className="tdiagram" style={{ width: l.width, height: l.height, transform: `scale(${scale})` }}>
        {l.lanes.map((ln) => (
          <div key={ln.name} className="tlane" style={{ left: ln.x, width: ln.w, height: l.height }}>
            <div className="tlane-name">{ln.name.toUpperCase()}</div>
            {(t.assumes ?? [])
              .filter((a) => a.lane === ln.name)
              .map((a) => (
                <div key={a.lane} className="tassumes" role="group" aria-label={`The ${a.lane} lane assumes`} style={{ lineHeight: `${ASSUME_LINE}px` }}>
                  <b title={ASSUMES}>Assumes</b>
                  {a.conditions.map((c) => (
                    <div key={c} className="tassume" title={text(c) ? `${c}: ${text(c)}` : c}>
                      <Condition name={c} title={text(c) ? `${c}: ${text(c)}` : undefined} />
                      {text(c) && `: ${text(c)}`}
                    </div>
                  ))}
                </div>
              ))}
          </div>
        ))}
        <svg className="tedges" width={l.width} height={l.height} aria-hidden="true">
          {l.edges.map((e, i) => (
            <g key={i} className={wire(e)}>
              <path d={wirePath(e.points, e.kind !== 'realizes')} />
              {e.kind === 'realizes' ? <circle cx={e.points[e.points.length - 1][0]} cy={e.points[e.points.length - 1][1]} r={4} /> : <polygon points={arrowHead(e.points)} />}
            </g>
          ))}
        </svg>
        {[...l.placed.values()].map((p) => (
          <NodeCard
            key={p.node.id}
            t={t}
            p={p}
            doc={doc}
            card={cards.get(p.node.id)!}
            selected={selected === p.node.id}
            onSelect={onSelect}
            lit={lit}
            dim={!lit?.nodes.has(p.node.id) && (route ? !lit?.tags.has(p.node.id) && p.node.id !== selected : follow || (!!near && !near.has(p.node.id)))}
          />
        ))}
        {l.edges.map(
          (e, i) =>
            e.at && (
              <div key={i} className={'tedge-label ' + wire(e)} title={e.label} style={{ left: e.at.x, top: e.at.y, width: e.at.w, maxHeight: e.at.h }}>
                {e.label}
              </div>
            ),
        )}
      </div>
    </div>
  )
}

// TraceInvalid shows a block that failed validation as code with the
// errors beside it (spec 6.10).
export function TraceInvalid({ t }: { t: Trace }) {
  return (
    <div className="tinvalid">
      <pre>
        <code>{t.source}</code>
      </pre>
      <div className="tinvalid-errors">
        <b>This trace block is not valid</b>
        <ProblemList items={t.errors ?? []} />
        <span className="muted small">It is shown as code. It does not block syncing.</span>
      </div>
    </div>
  )
}

function ProblemList({ items }: { items: TraceProblem[] }) {
  return (
    <ul>
      {items.map((e, i) => (
        <li key={i}>
          <span className="mono">{ruleText(e)}</span> line {e.line}
          {e.node ? `, step ${e.node}` : ''}: {e.message}
        </li>
      ))}
    </ul>
  )
}

// TraceWarnings lists what looks wrong in a valid block.
export function TraceWarnings({ t }: { t: Trace }) {
  const w = t.warnings ?? []
  if (w.length === 0) return null
  return (
    <div className="twarnings">
      <b>{plural(w.length, 'warning')} on this trace</b>
      <ProblemList items={w} />
    </div>
  )
}

// TraceNotes are facts worth a look that are not mistakes.
export function TraceNotes({ t }: { t: Trace }) {
  const notes = t.notes ?? []
  if (notes.length === 0) return null
  return (
    <div className="tnotes muted small">
      <b>Notes</b>
      <ProblemList items={notes} />
    </div>
  )
}

/** The findings of a trace, those of a step about one thing taken together;
 * what depends on this reader's plugins and what is no finding are left
 * out. */
const findingsOf = (t: Trace): Grouped[] => groupDivs(t.divergences.filter((d) => !NEUTRAL.has(d.class) && d.class !== QUIET))

const ASSUMES = 'What the lane takes from outside: some step requires it, and none ensures it.'

/** counts is what a trace has, in a line; keywords are marked. */
function counts(t: Trace, doc: Doc): string {
  const nodes = t.nodes ?? []
  const links = nodes.reduce((a, n) => a + (n.realizes?.length ?? 0), 0)
  const stale = t.divergences.filter((d) => d.class === 'stale').length
  const c = nodeEntries(doc, t).length
  return [plural(nodes.length, 'step'), (t.lanes ?? []).length > 1 && `${links} \`realizes\` ${links === 1 ? 'link' : 'links'}`, stale > 0 && `${stale} stale`, c > 0 && plural(c, 'comment')].filter(Boolean).join(' · ')
}

/** useFollow keeps the condition being followed. */
function useFollow(): [Follow, () => void] {
  const [name, setName] = useState('')
  const toggle = useCallback((c: string) => setName((was) => (was === c ? '' : c)), [])
  const clear = useCallback(() => setName(''), [])
  return [useMemo(() => ({ name, toggle }), [name, toggle]), clear]
}

/** Following says which steps name the condition that is followed. */
function Following({ t, name }: { t: Trace; name: string }) {
  return (
    <span aria-live="polite">
      {name && (
        <>
          <span className="kw">{name}</span>
          {toldBy(t, name).map((x, i) => (
            <span key={x.keyword}>
              {i > 0 ? ' · ' : ': '}
              <Kw k={x.keyword} /> {x.steps.join(', ')}
            </span>
          ))}
          . Escape clears it.
        </>
      )}
    </span>
  )
}

// TraceInline is the block in the document, as wide as the page. A step
// under the pointer lights up its lines. alone: there is no trace view to
// open, as on the documentation site, so a step that is chosen opens none.
export function TraceInline({ t, doc, alone }: { t: Trace; doc: Doc; alone?: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  // Never so small that a step cannot be read: a wide trace scrolls.
  const [scale, setScale] = useState(0.75)
  const [active, setActive] = useState<string>()
  const drawing = useDrawing(t, doc, false)
  const [follow, clear] = useFollow()
  const lit = useMemo(() => (follow.name ? followed(t, follow.name) : undefined), [t, follow.name])
  const w = drawing?.l.width
  useEffect(() => {
    const el = box.current
    if (!el || !w) return
    const fit = () => setScale(Math.max(0.72, Math.min(1, (el.clientWidth - 24) / w)))
    fit()
    const ro = new ResizeObserver(fit)
    ro.observe(el)
    return () => ro.disconnect()
  }, [w])
  if (!drawing) return <TraceInvalid t={t} />
  const href = traceHref(doc.rel, t.index)
  const { places, questions } = tally(findingsOf(t).map((d) => d.class))
  return (
    <FollowContext.Provider value={follow}>
    <figure className="tinline" onKeyDown={(e) => e.key === 'Escape' && clear()}>
      <figcaption>
        <b>Trace</b>
        <span className="muted">
          <Words text={counts(t, doc)} />
        </span>
        {places > 0 && (
          <span className="flag">
            <Icon name="attention" /> {attentionText(places, 0)}
          </span>
        )}
        {questions > 0 && <span className="muted">{attentionText(0, questions)}</span>}
        {!alone && <a href={href}>Open trace view</a>}
      </figcaption>
      <div
        className="tinline-scroll"
        ref={box}
        onPointerOver={(e) => setActive((e.target as HTMLElement).closest<HTMLElement>('[data-node]')?.dataset.node)}
        onPointerLeave={() => setActive(undefined)}
      >
        <TraceDiagram t={t} doc={doc} drawing={drawing} scale={scale} active={active} lit={lit} onSelect={(id) => void (alone || (location.hash = href + '?node=' + encodeURIComponent(id)))} />
      </div>
      {follow.name && (
        <div className="small muted tfollow">
          <Following t={t} name={follow.name} />
        </div>
      )}
      <TraceWarnings t={t} />
      <TraceNotes t={t} />
    </figure>
    </FollowContext.Provider>
  )
}

function node(t: Trace, id: string): TraceNode | undefined {
  return t.nodes?.find((n) => n.id === id)
}

function nodeName(t: Trace, id: string): string {
  const n = node(t, id)
  return n ? `${id} ${n.text}` : id
}

// divCard explains one divergence at length: its class and step, and what it
// means here, in the keywords of the block and its own lane names (spec 6.10:
// nothing hard-coded about "business").
export function divCard(t: Trace, d: Grouped, doc?: Doc): { head: string; title: string; text: string; items?: { ref: string; statement?: string }[] } {
  const n = node(t, d.node)
  const lanes = t.lanes ?? []
  const li = lanes.indexOf(n?.lane ?? '')
  const why = n?.why ? ` \`why\` ${n.why}.` : ''
  const list = (ids?: string[]) => and((ids ?? []).map((x) => nodeName(t, x)))
  const id = d.node
  const about = finding(d, t).about
  const card = (text: string, title = n?.text ?? id) => ({ head: `${d.class}${about ? ' ' + about : ''} · ${id}`, title, text })
  switch (d.class) {
    case 'implementation-only':
      return card(`${id} \`realizes\` no step in ${lanes.slice(0, li).join(' or ')}.${why}`)
    case 'unrealized':
      return card(`No step in ${lanes.slice(li + 1).join(' or ')} \`realizes\` ${id} yet.${why}`)
    case 'merged':
      return card(`${id} \`realizes\` ${list(d.nodes)}. They are apart in ${d.lane} and one step in ${n?.lane}, so they cannot change independently.${why}`)
    case 'expanded':
      return card(`${id} is realized by ${plural((d.nodes ?? []).length, 'step')} in ${d.lane}: ${list(d.nodes)}.`)
    case 'scattered': {
      const r = d.nodes ?? []
      return card(`In ${d.lane}, ${nodeName(t, r[r.length - 1])} runs between the steps that realize ${id}: ${r.slice(0, -1).join(', ')}.`)
    }
    case 'skipped':
      return card(`${list(d.nodes)} \`realizes\` ${id} directly. No step in ${d.lane} stands between them.`)
    case 'reordered': {
      const [b, early, late] = d.nodes ?? []
      return card(`${id} comes before ${b} in ${n?.lane}. In ${d.lane}, ${early}, which \`realizes\` ${b}, runs before ${late}, which \`realizes\` ${id}.`, `${n?.text ?? id} / ${node(t, b)?.text ?? b}`)
    }
    case 'unestablished': {
      const c = (d.names ?? [])[0] ?? d.detail ?? ''
      const route = d.route ?? []
      const { ended, elsewhere } = routeStory(t, d)
      const needs = `${id} \`requires\` ${withText(t, c)}.`
      if (ended) return card(`${needs} On ${routeText(route)}, ${ended} \`ends\` it.`)
      const gets = route.length === 1 ? `${id} starts ${n?.lane} without it.` : `${routeText(route)} gets there without it.`
      const many = elsewhere.length > 1
      const who = elsewhere.length === 0 ? `Only ${id} itself \`ensures\` it, once it is done.` : `${and(elsewhere)} \`ensures\` it, and ${many ? 'are' : 'is'} not on this route.`
      return card(`${needs} ${gets} ${who}`)
    }
    case 'dropped':
      return card(`${id} \`ensures\` ${(d.names ?? []).map((c) => withText(t, c)).join(' and ')}. In ${d.lane}, ${id} is realized by ${list(d.nodes)}, and no step of these \`ensures\` ${(d.names ?? []).length > 1 ? 'them' : 'it'}.`)
    case 'unguarded-change': {
      const c = changed(d)
      const one = c.invariants.length === 1
      return {
        ...card(`${id} \`changes\` ${c.terms.join(', ')}. ${one ? 'An invariant mentions' : `${c.invariants.length} invariants mention`} it, and ${id} does not name ${one ? 'it' : 'them'} in \`guards\`.`),
        items: itemsOf(d, doc),
      }
    }
    case 'partly-reached':
      return card(`A question: on ${routeText(d.route ?? [])}, no step \`realizes\` a goal. Is that intended?`)
    case 'stale':
      return card(`What the \`ref\` points at changed since this plan was written.${d.detail ? ' ' + d.detail : ''}`)
    default:
      return card(d.detail ?? '')
  }
}

const and = (xs: string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`)

// withText is a condition with what it says, when the block says it.
function withText(t: Trace, name: string): string {
  const text = t.conditions?.find((c) => c.name === name)?.text
  return text ? `${name} (${text})` : name
}

/** itemsOf are the invariants a finding names, with what they say. */
function itemsOf(d: Grouped, doc?: Doc): { ref: string; statement?: string }[] {
  if (d.class !== 'unguarded-change') return []
  const all = d.merged ?? [d]
  return changed(d).invariants.map((ref) => ({ ref, statement: all.find((x) => x.names?.[0] === ref)?.statement ?? statementOf(doc, ref) }))
}

// statementOf is an invariant's statement: from the matrix, else from a
// glossary term's rules.
function statementOf(doc: Doc | undefined, ref: string): string | undefined {
  const own = invariantOf(doc, ref)?.statement
  if (own) return own
  for (const term of doc?.glossary.terms ?? []) {
    const r = term.rules?.find((x) => x.ref === ref)
    if (r) return r.statement
  }
  return undefined
}

const sameFinding = (a?: Grouped, b?: Grouped) => !!a && !!b && a.class === b.class && a.node === b.node && a.lane === b.lane && a.names?.[0] === b.names?.[0] && a.nodes?.[0] === b.nodes?.[0]

// DivCard is a finding of the list, of the links, or of the step it is on,
// whose name the panel has already; pressed says that it is lit up.
function DivCard({ t, d, doc, pressed, onClick }: { t: Trace; d: Grouped; doc: Doc; pressed?: boolean; onClick: () => void }) {
  const c = divCard(t, d, doc)
  return (
    <button type="button" className={'divcard' + (loud(d) ? '' : ' neutral')} aria-pressed={pressed} onClick={onClick}>
      <span className="divcard-head" title={classHelp(d.class)}>
        {c.head}
      </span>
      {pressed === undefined && <span className="divcard-title">{c.title}</span>}
      <span className="divcard-text">
        <Words text={c.text} />
      </span>
      {c.items?.map((x) => (
        <span key={x.ref} className="divcard-text">
          <span className="mono">{x.ref}</span>
          {x.statement && `: ${x.statement}`}
        </span>
      ))}
    </button>
  )
}

function Summary({ t, doc, onSelect }: { t: Trace; doc: Doc; onSelect: (id: string, d?: Grouped) => void }) {
  const lanes = t.lanes ?? []
  const first = lanes[0]
  const last = lanes[lanes.length - 1]
  const shown = findingsOf(t)
  const { places, questions } = tally(shown.map((d) => d.class))
  const links = t.divergences.filter((d) => d.class === 'stale')
  const unresolved = t.divergences.filter((d) => d.class === 'unresolved')
  // Steps expected to point at code: live steps of the last lane, except
  // new ones.
  const lastNodes = (t.nodes ?? []).filter((n) => n.lane === last && n.change !== 'removed' && n.change !== 'new')
  const reasons = new Map<string, string[]>()
  for (const d of unresolved) reasons.set(d.detail ?? '', [...(reasons.get(d.detail ?? '') ?? []), d.node])
  const by = [...new Set(Object.values(doc.refs).filter((r) => r.ok && r.plugin).map((r) => r.plugin))]
  // One lane tells a process once: there is nothing to compare.
  const one = lanes.length === 1
  const withRef = one ? 0 : lastNodes.length
  const comments = nodeEntries(doc, t).length
  return (
    <>
      <div>
        <div className="panel-title">{attentionText(places, questions) || NO_FINDINGS}</div>
        <div className="muted small">
          {shown.length > 0
            ? 'kalka worked these out from what the steps say; the author did not write them. They are for you to judge, not errors. Click one for the step.'
            : one
              ? `There is one lane, ${first}, and nothing to compare it with. Add a lane below it to compare it with the code.`
              : 'kalka compared the lanes and found nothing to point out.'}
        </div>
        {shown.length === 0 && <div className="muted small">{JUDGE}</div>}
      </div>
      <TraceWarnings t={t} />
      <TraceNotes t={t} />
      {(t.assumes ?? []).map((a) => (
        <div key={a.lane} className="tsummary-assumes">
          <b title={ASSUMES}>Assumes</b> <span className="muted">· {a.lane}</span>
          <ul>
            {a.conditions.map((name) => {
              const text = t.conditions?.find((c) => c.name === name)?.text
              return (
                <li key={name}>
                  <Condition name={name} />
                  {text && (
                    <>
                      : <Linked text={text} />
                    </>
                  )}
                </li>
              )
            })}
          </ul>
        </div>
      ))}
      {shown.map((d, i) => (
        <DivCard key={i} t={t} d={d} doc={doc} onClick={() => onSelect(d.node, d)} />
      ))}
      {(links.length > 0 || unresolved.length > 0) && (
        <div className="group-title">
          <Kw k="ref" />
        </div>
      )}
      {links.map((d, i) => (
        <DivCard key={'l' + i} t={t} d={d} doc={doc} onClick={() => onSelect(d.node)} />
      ))}
      {unresolved.length > 0 && (
        <div className="divcard neutral static">
          <span className="divcard-head" title={classHelp('unresolved')}>
            unresolved · {unresolved.map((d) => d.node).join(', ')}
          </span>
          {[...reasons].map(([why, ids]) => (
            <span key={why} className="divcard-text">
              {ids.join(', ')}: {why}
            </span>
          ))}
        </div>
      )}
      {(withRef > 0 || comments > 0) && (
        <>
          <div className="hr" />
          <dl className="summary">
            {withRef > 0 && (
              <div>
                <dt>
                  <Kw k="ref" /> resolved in {last}
                </dt>
                <dd>
                  {lastNodes.filter((n) => !unresolved.some((d) => d.node === n.id)).length} of {withRef}
                </dd>
              </div>
            )}
            {comments > 0 && (
              <div>
                <dt>Comments on this trace</dt>
                <dd>{comments}</dd>
              </div>
            )}
          </dl>
        </>
      )}
      <div className="grow" />
      {t.nodes?.some((n) => n.ref) && (
      <div className="muted small">
        {by.length > 0 ? (
          <>
            Each <Kw k="ref" /> was resolved on your machine by <span className="mono">{by.join(', ')}</span> with your own credentials.
          </>
        ) : (
          <>
            No plugin on this machine resolved a <Kw k="ref" />. They are shown as written.
          </>
        )}
      </div>
      )}
    </>
  )
}

/** Attr is a keyword of the selected step with what it names. */
function Attr({ k, label, children }: { k?: keyof typeof KEYWORDS; label?: string; children: React.ReactNode }) {
  return (
    <div className="tattr">
      <span className="tattr-name">{k ? <Kw k={k} /> : label}</span>
      <div>{children}</div>
    </div>
  )
}

function NodePanel({ t, doc, id, picked, onPick, reload }: { t: Trace; doc: Doc; id: string; picked?: Grouped; onPick: (d?: Grouped) => void; reload: () => void }) {
  const link = useLink()
  const n = node(t, id)
  const [replyTo, setReplyTo] = useState<Entry | null>(null)
  // The condition of this step a new comment is on, "" for the step.
  const [about, setAbout] = useState('')
  useEffect(() => {
    setAbout('')
    setReplyTo(null)
  }, [id])
  const [saves, setSaves] = useState(0)
  // The finding that was picked is in sight in the panel.
  const findings = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const el = findings.current?.querySelector<HTMLElement>('[aria-pressed="true"]')
    const panel = el?.closest<HTMLElement>('.trace-panel')
    if (el && panel) scrollWithin(panel, el)
  }, [id, picked])
  const byId = useMemo(() => new Map(doc.entries.map((e) => [e.id, e])), [doc])
  const replies = useMemo(() => {
    const m = new Map<string, Entry[]>()
    for (const e of doc.entries) if (e.reply_to) m.set(e.reply_to, [...(m.get(e.reply_to) ?? []), e])
    return m
  }, [doc])
  if (!n) return null
  const lanes = t.lanes ?? []
  const own = t.divergences.filter((d) => d.node === id)
  const divs = groupDivs(own.filter((d) => d.class !== QUIET))
  const detail = own.filter((d) => d.class === QUIET)
  const realizedBy = (t.nodes ?? []).filter((m) => m.realizes?.includes(id))
  const notes = nodeEntries(doc, t, id)
  // A reply stays on what its comment is on.
  const anchor = t.section ? `${t.section}#${replyTo?.node ?? (about || id)}` : ''
  const comment = anchor && !readOnly(doc)
  const conditions = (k: 'requires' | 'ensures' | 'ends', list?: string[]) =>
    list?.length ? (
      <Attr k={k}>
        <ul className="plain tconds">
          {list.map((name) => {
            const c = t.conditions?.find((x) => x.name === name)
            const elsewhere = c && c.node !== id ? doc.entries.filter((e) => e.section === t.section && e.node === name && !e.reply_to).length : 0
            return (
              <li key={name}>
                <Condition name={name} />
                {c?.text && (
                  <>
                    : <Linked text={c.text} />
                  </>
                )}
                {elsewhere > 0 && (
                  <span className="muted small">
                    {' '}
                    · {plural(elsewhere, 'comment')} at {c!.node}
                  </span>
                )}
                {comment && (
                  <button
                    type="button"
                    className="link small"
                    aria-label={`Comment on condition ${name}`}
                    aria-pressed={about === name}
                    onClick={() => {
                      setReplyTo(null)
                      setAbout(name)
                    }}
                  >
                    + Comment
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      </Attr>
    ) : null
  const steps = (ids: string[]) => ids.map((r) => nodeName(t, r))
  const lines = (xs: React.ReactNode[]) => (
    <ul className="plain">
      {xs.map((x, i) => (
        <li key={i}>{x}</li>
      ))}
    </ul>
  )
  const goals = (n.goals ?? []).map((c) => {
    const text = link?.items?.get(c)?.text
    return text ? `${c} ${text}` : c
  })
  const upper = [...steps(n.realizes ?? []), ...goals]
  const li = lanes.indexOf(n.lane)
  return (
    <>
      <div className="row center">
        <span className="mono muted">
          {id} · {n.lane}
        </span>
      </div>
      <div>
        <div className="panel-title big">
          <Linked text={n.text} />
        </div>
      </div>
      {divs.length > 0 && (
        <div className="tfindings" ref={findings}>
          {divs.map((d, i) => (
            <DivCard key={i} t={t} d={d} doc={doc} pressed={sameFinding(d, picked)} onClick={() => onPick(sameFinding(d, picked) ? undefined : d)} />
          ))}
        </div>
      )}
      {detail.map((d) => (
        <p key={d.lane} className="small muted">
          <Words text={divCard(t, d).text} />
        </p>
      ))}
      <div className="tattrs">
        {n.change && (
          <Attr k="change">
            <span className="kw">{n.change}</span> <span className="muted">{CHANGE[n.change]}</span>
          </Attr>
        )}
        {n.why && <Attr k="why">{n.why}</Attr>}
        {(li > 0 || upper.length > 0) && <Attr k="realizes">{upper.length > 0 ? lines(upper) : <span className="muted">no step in {lanes.slice(0, li).join(' or ')}</span>}</Attr>}
        {li < lanes.length - 1 && (
          <Attr label="realized by">{realizedBy.length > 0 ? lines(steps(realizedBy.map((m) => m.id))) : <span className="muted">no step in {lanes.slice(li + 1).join(' or ')}</span>}</Attr>
        )}
        {(['next', 'back'] as const).map((k) => (n[k] ?? []).length > 0 && <Attr key={k} k={k}>{lines(n[k]!.map((e) => nodeName(t, e.to) + (e.label ? `: ${e.label}` : '')))}</Attr>)}
        {conditions('requires', n.requires)}
        {conditions('ensures', n.ensures)}
        {conditions('ends', n.ends)}
        {(n.changes ?? []).length > 0 && (
          <Attr k="changes">
            {lines(
              n.changes!.map((v) => (
                <TermChip key={v} value={v} focusable className="mono">
                  {v}
                </TermChip>
              )),
            )}
          </Attr>
        )}
        {(n.guards ?? []).length > 0 && (
          <Attr k="guards">
            <GuardsList doc={doc} guards={n.guards!} />
          </Attr>
        )}
      </div>
      {n.ref && <RefBox info={doc.refs[n.ref]} raw={n.ref} />}
      {!inProject(doc) && <div className="hr" />}
      {!inProject(doc) && <div className="small b">{notes.length ? plural(notes.length, 'comment') + ' on this step' : 'No comments on this step yet'}</div>}
      {notes.map((e) => (
        <EntryCard key={e.id} e={e} replies={replies} byId={byId} onReply={readOnly(doc) ? undefined : setReplyTo} />
      ))}
      {readOnly(doc) ? null : anchor ? (
        <Composer
          key={`${anchor}/${replyTo?.id ?? ''}/${saves}`}
          doc={doc}
          draft={{ anchor, re: replyTo?.id }}
          lockAnchor
          onCancel={() => {
            setReplyTo(null)
            setAbout('')
          }}
          onSaved={() => {
            setReplyTo(null)
            setAbout('')
            setSaves((n) => n + 1)
            reload()
          }}
        />
      ) : (
        <div className="muted small">This block has no heading above it, so its steps cannot be commented on.</div>
      )}
    </>
  )
}

/** Sign is what stands for a keyword in the drawing: the line, the quoted
 * line on a card, or the mark of a finding. */
function Sign({ of }: { of: (typeof READING)[number]['shows'][number] }) {
  if (of === 'finding')
    return (
      <span className="tfinding">
        <Icon name="attention" /> <b>dropped</b>
      </span>
    )
  if (of === 'requires' || of === 'ensures')
    return (
      <span className="tline">
        <Kw k={of} />
      </span>
    )
  return (
    <>
      <span className={'legend-line is-' + of} /> <Kw k={of} />
    </>
  )
}

/** HowTo teaches the notation to who asks for it, and never opens by itself. */
function HowTo({ onClose }: { onClose: () => void }) {
  const box = useRef<HTMLElement>(null)
  useEffect(() => box.current?.focus({ preventScroll: true }), [])
  return (
    <section ref={box} id="howto" className="gfloat gpanel howto" tabIndex={-1} aria-labelledby="howto-title">
      <button type="button" className="icon gclose" aria-label="Close" onClick={onClose}>
        <Icon name="close" />
      </button>
      <h2 id="howto-title" className="gopen-title">
        How to read a trace
      </h2>
      <p>A trace takes a little practice, like any notation.</p>
      <ol>
        {READING.map((p) => (
          <li key={p.lead}>
            <b>
              <Words text={p.lead} />
            </b>{' '}
            <Words text={p.text} />
            <span className="howto-signs">
              {p.shows.map((s) => (
                <span key={s}>
                  <Sign of={s} />
                </span>
              ))}
            </span>
          </li>
        ))}
      </ol>
    </section>
  )
}

// Splitter is the drag handle on the left edge of the side panel; arrows
// resize it, a double click restores the default width.
function Splitter({ width, onSize }: { width: number; onSize: (w: number) => void }) {
  const max = Math.max(320, Math.floor(window.innerWidth * 0.75))
  return (
    <div
      className="trace-split"
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize the side panel"
      aria-valuemin={320}
      aria-valuemax={max}
      aria-valuenow={width}
      tabIndex={0}
      title="Drag to resize, double-click to reset"
      onPointerDown={(e) => {
        e.preventDefault()
        const el = e.currentTarget
        el.setPointerCapture(e.pointerId)
        const x0 = e.clientX
        const w0 = width
        const move = (m: PointerEvent) => onSize(w0 + x0 - m.clientX)
        const up = () => {
          el.removeEventListener('pointermove', move)
          el.removeEventListener('pointerup', up)
          el.removeEventListener('pointercancel', up)
        }
        el.addEventListener('pointermove', move)
        el.addEventListener('pointerup', up)
        el.addEventListener('pointercancel', up)
      }}
      onDoubleClick={() => onSize(DEFAULT_PANEL)}
      onKeyDown={(e) => {
        const step = e.shiftKey ? 100 : 20
        if (e.key === 'ArrowLeft') onSize(width + step)
        else if (e.key === 'ArrowRight') onSize(width - step)
        else if (e.key === 'Home') onSize(320)
        else if (e.key === 'End') onSize(max)
        else return
        e.preventDefault()
      }}
    />
  )
}

/** Whether the cards show every contract line, remembered on this computer. */
const CONTRACTS = 'kalka.trace.contracts'
function loadContracts(): boolean {
  try {
    return localStorage.getItem(CONTRACTS) === '1'
  } catch {
    return false
  }
}
function saveContracts(on: boolean) {
  try {
    localStorage.setItem(CONTRACTS, on ? '1' : '0')
  } catch {
    /* not remembered */
  }
}

/** The smallest scale a trace is opened at, so that a step can be read. */
const READABLE = 0.8
const EDGE = 12

// TracePage is the full trace view of block `index`.
export function TracePage({ doc, index, nodeId, reload }: { doc: Doc; index: number; nodeId?: string; reload: () => void }) {
  const t = doc.traces[index]
  const [mode, setMode] = useState<'diagram' | 'source'>('diagram')
  const [selected, setSelected] = useState<string | undefined>(nodeId)
  const [hovered, setHovered] = useState('')
  const [listing, setListing] = useState(false)
  const [howto, setHowto] = useState(false)
  const howtoLink = useRef<HTMLButtonElement>(null)
  const closeHowto = () => {
    setHowto(false)
    howtoLink.current?.focus()
  }
  // The difference picked in the list, lit up in the diagram.
  const [picked, setPicked] = useState<Grouped>()
  const [follow, clear] = useFollow()
  const lit = useMemo(() => (t && follow.name ? followed(t, follow.name) : picked && highlightOf(t, picked)), [t, follow.name, picked])
  const select = useCallback(
    (id?: string, d?: Grouped) => {
      setSelected(id)
      setPicked(d)
      clear()
      // The address names what is on the screen, so it can be passed on.
      history.replaceState(null, '', traceHref(doc.rel, index) + (id ? '?node=' + encodeURIComponent(id) : ''))
    },
    [clear, doc.rel, index],
  )
  const [all, setAll] = useState(loadContracts)
  useEffect(() => select(nodeId), [nodeId, index, select])
  const link = useMemo(() => linkerOf(doc), [doc])
  const [pw, setPw] = useState(() => clampWidth(loadWidth(), window.innerWidth))
  const sized = (w: number) => {
    const c = clampWidth(w, window.innerWidth)
    setPw(c)
    saveWidth(c)
  }
  // Keep the remembered width within the window as it shrinks.
  useEffect(() => {
    const f = () => setPw((w) => clampWidth(w, window.innerWidth))
    window.addEventListener('resize', f)
    return () => window.removeEventListener('resize', f)
  }, [])

  const drawing = useDrawing(t, doc, all)
  const l = drawing?.l
  const drawn = mode === 'diagram' && !!l
  const at = selected && t && node(t, selected) ? selected : ''
  const open = listing || !!at
  // The panel is beside the drawing where both can be read, else over it.
  const beside = (w: number) => (w - pw - 3 * EDGE) / (l?.width ?? 1)
  const { page, area, world, refit, zoom, show, dragged, handlers, onFocus } = useCanvas({
    ready: drawn,
    top: EDGE,
    keep: at,
    // Of a finding with a route, all of the route.
    keepBox: () => (l && picked ? routeBox(l, highlightOf(t, picked)) : null),
    bounds: () => ({ x: 0, y: 0, w: l?.width ?? 0, h: l?.height ?? 0 }),
    fit: (a, all) => {
      if (!l) return null
      const wide = (a.w - 2 * EDGE) / l.width
      const w = open && beside(a.w) >= (all ? 0.3 : READABLE) ? beside(a.w) : wide
      const high = (a.h - 2 * EDGE) / l.height
      const s = Math.min(1, all ? Math.max(0.15, Math.min(w, high)) : Math.max(w, READABLE))
      return { s, x: Math.max(EDGE, w === wide ? (a.w - l.width * s) / 2 : 0), y: EDGE }
    },
  })
  // A trace opens at its top, with the list where there is room beside it.
  useLayoutEffect(() => {
    setListing(!!area.current && beside(area.current.clientWidth) >= READABLE)
  }, [index, drawn]) // eslint-disable-line react-hooks/exhaustive-deps
  useLayoutEffect(() => refit(), [index, drawn, refit])
  useEffect(() => {
    show()
  }, [at, picked, show, drawn, all])

  if (!t) {
    return (
      <div className="page">
        <p className="muted">This blueprint has no trace block {index + 1}.</p>
      </div>
    )
  }
  const n = doc.traces.length
  // A linked reference goes to its item; one of this block opens here,
  // though the address already names it.
  const followItem = (e: React.MouseEvent | React.KeyboardEvent) => {
    if ('key' in e && e.key !== 'Enter') return
    const ref = (e.target as HTMLElement).closest('[data-item]')?.getAttribute('data-item')
    if (!ref) return
    const step = node(t, ref)?.id ?? t.conditions?.find((c) => c.name === ref)?.node
    if (step) select(step)
    else showItem(ref, link)
  }
  // A comment being written is not closed by a stray click or Escape.
  const writing = () => [...(area.current?.querySelectorAll('textarea') ?? [])].some((x) => x.value.trim() !== '')
  const { places, questions } = tally(findingsOf(t).map((d) => d.class))
  const warned = t.warnings?.length ?? 0
  const wide = pw >= widePreset(window.innerWidth)
  const says = [attentionText(places, questions) || NO_FINDINGS, warned > 0 && plural(warned, 'warning')].filter(Boolean)
  return (
    <LinkContext.Provider value={link}>
      <FollowContext.Provider value={follow}>
      <div
        className="graph-page"
        ref={page}
        onKeyDown={(e) => {
          if (e.key !== 'Escape' || writing()) return
          if (howto) closeHowto()
          else if (follow.name) clear()
          else if (at) select(undefined)
          else setListing(false)
        }}
      >
        <h1 className="sr-only">Trace of “{doc.title}”</h1>
        <div className="trace-head">
          <div>
            <div className="trace-title">
              {t.title ?? 'Trace'} <span className="muted normal">· trace {index + 1} of {n}</span>
              {n > 1 && (
                <span className="trace-nav">
                  <a href={index > 0 ? traceHref(doc.rel, index - 1) : undefined} aria-disabled={index === 0} aria-label="Previous trace">
                    ‹
                  </a>
                  <a href={index < n - 1 ? traceHref(doc.rel, index + 1) : undefined} aria-disabled={index === n - 1} aria-label="Next trace">
                    ›
                  </a>
                </span>
              )}
            </div>
            <div className="muted small">{l ? <Words text={counts(t, doc)} /> : 'not a valid trace'}</div>
          </div>
          <span className="grow" />
          {drawn && (
            <>
              <button
                type="button"
                className={'gopen' + (places + warned > 0 ? ' attention' : '')}
                title={places + questions > 0 ? undefined : COMPARES}
                aria-expanded={listing && !at}
                onClick={() => {
                  setListing(!listing || !!at)
                  select(undefined)
                }}
              >
                {places + warned > 0 && <Icon name="attention" />}
                {says.join(' · ')}
                <Icon name={listing && !at ? 'up' : 'down'} />
              </button>
              {hasContracts(t) && (
                <button
                  type="button"
                  className={'tcontracts' + (all ? ' on' : '')}
                  aria-pressed={all}
                  title="Every requires, ensures, ends, changes and guards line. Without it, a card has those that a finding is about."
                  onClick={() => {
                    setAll(!all)
                    saveContracts(!all)
                  }}
                >
                  Show contracts
                </button>
              )}
              <ZoomButtons zoom={zoom} fit={() => refit(true)} />
            </>
          )}
          <div className="seg" role="group" aria-label="Show">
            <button type="button" className={mode === 'diagram' ? 'on' : ''} aria-pressed={mode === 'diagram'} onClick={() => setMode('diagram')} disabled={!l}>
              Diagram
            </button>
            <button type="button" className={mode === 'source' ? 'on' : ''} aria-pressed={mode === 'source'} onClick={() => setMode('source')}>
              Source
            </button>
          </div>
        </div>
        {!drawn ? (
          <div className="trace-text">
            {!l ? (
              <TraceInvalid t={t} />
            ) : (
              <pre className="trace-source">
                <code>{t.source}</code>
              </pre>
            )}
          </div>
        ) : (
          <>
            <div
              className="graph-area"
              ref={area}
              {...handlers}
              onClick={(e) => {
                if (!dragged.current && !(e.target as Element).closest('.tnode, .gfloat') && !writing()) select(undefined)
              }}
            >
              <div
                className="graph-world"
                ref={world}
                onMouseOver={(e) => setHovered((e.target as Element).closest<HTMLElement>('.tnode')?.dataset.node ?? '')}
                onMouseLeave={() => setHovered('')}
                onFocus={onFocus}
              >
                <TraceDiagram t={t} doc={doc} drawing={drawing!} selected={at} active={hovered || at} lit={lit} onSelect={(id, d) => !dragged.current && (d && !sameFinding(d, picked) ? select(id, d) : select(id === selected ? undefined : id))} />
              </div>
              {open && (
                <aside className="gfloat gpanel trace-side" aria-label={at ? 'Selected step' : 'Findings'} style={{ '--trace-panel-w': `${pw}px` } as React.CSSProperties} onClick={followItem} onKeyDown={followItem}>
                  <Splitter width={pw} onSize={sized} />
                  <RefLayer doc={doc} className="trace-panel">
                    <div className="panel-bar">
                      <button type="button" className="small panel-wide" aria-pressed={wide} onClick={() => sized(wide ? DEFAULT_PANEL : widePreset(window.innerWidth))}>
                        {wide ? 'Narrow' : 'Widen'}
                      </button>
                      <button type="button" className="icon" aria-label="Close panel" onClick={() => (at ? select(undefined) : setListing(false))}>
                        <Icon name="close" />
                      </button>
                    </div>
                    {at ? <NodePanel t={t} doc={doc} id={at} picked={picked} onPick={(d) => select(at, d)} reload={reload} /> : <Summary t={t} doc={doc} onSelect={select} />}
                  </RefLayer>
                </aside>
              )}
              {howto && <HowTo onClose={closeHowto} />}
            </div>
            <div className="glegend">
              <span>
                <span className="legend-line" /> <Kw k="next" />
              </span>
              {t.nodes?.some((x) => x.back?.length) && (
                <span>
                  <span className="legend-line is-back" /> <Kw k="back" />
                </span>
              )}
              <span>
                <span className="legend-line is-realizes" /> <Kw k="realizes" />
              </span>
              <span className="attention">
                <Icon name="attention" /> needs attention
              </span>
              <button type="button" ref={howtoLink} className="link keep" aria-expanded={howto} aria-controls="howto" onClick={() => (howto ? closeHowto() : setHowto(true))}>
                How to read a trace
              </button>
              <span className="grow" />
              {follow.name ? <Following t={t} name={follow.name} /> : <span>Select a step for its details and comments.</span>}
            </div>
          </>
        )}
      </div>
      </FollowContext.Provider>
    </LinkContext.Provider>
  )
}
