// Navigation inside a document (spec 11.1): the document bar with the
// breadcrumb and the Document / Trace tabs, and the rail with the scope's
// documents: the blueprints, each under the plan above it, then the
// domains.
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { api, type BlueprintInfo, type Crumb, type Doc, type DomainRow, type IssuesView, type SeedRow, type WaitingItem } from './api'
import { groupRows, levels, loadGroupBy, loadShowArchived, usable, type Group } from './groups'
import { KindIcon } from './icons'
import { ExportButton, IssueChip, IssueParents } from './Issue'
import { loadCollapsed, NARROW, railHref, saveCollapsed, type DocView } from './rail'
import { blueprintRows, SECTION_KIND, SECTION_LABEL, sectionOf, type Section } from './section'
import { PERSONAL, PROJECT } from './scope'
import { docHref, graphHref, scopeHref, scrollWithin, traceHref, walkthroughHref, type ScopedView } from './util'

/** SectionsNav is the top bar's sections; active is activeSection's answer. */
export function SectionsNav({ scope, personal, active, needs, project = false }: { scope: string; personal: boolean; active: string; needs: number; project?: boolean }) {
  const link = (view: ScopedView, label: string) => (
    <a href={scopeHref(scope, view)} className={active === view ? 'active' : ''} aria-current={active === view ? 'page' : undefined}>
      {label}
    </a>
  )
  return (
    <nav className="nav" aria-label="Sections">
      {!project && (
        <a href="#/needs" className={active === 'needs' ? 'active' : ''} aria-current={active === 'needs' ? 'page' : undefined}>
          Needs you{needs > 0 && <span className="count">{needs}</span>}
        </a>
      )}
      {link('list', 'Blueprints')}
      {link('seeds', 'Seeds')}
      {(project || !personal) && link('domains', 'Domains')}
      {!personal && link('team', 'Team')}
    </nav>
  )
}

/** crumbText is a plan node in the breadcrumb: its issue key and title. */
const crumbText = (c: Crumb) => (c.issue ? c.issue.replace(/^[a-z]+:/, '') + ' ' : '') + c.title

/** DocBar is the bar under the top bar while a document is open: the
 * breadcrumb, the issue it addresses (spec 10.5) and the view tabs. */
export function DocBar({ doc, scope, view, traceIndex, reload }: { doc: Doc; scope: string; view: DocView; traceIndex: number; reload?: () => void }) {
  const section = sectionOf(doc)
  return (
    <nav className="docbar" aria-label="Document">
      <ol className="crumbs">
        <li>
          <a href={scopeHref(scope, section)}>{SECTION_LABEL[section]}</a>
        </li>
        {(doc.plan?.path ?? []).map((c) => (
          <li key={c.kalka_id} title={c.title}>
            {c.rel ? <a href={docHref(c.rel)}>{crumbText(c)}</a> : crumbText(c)}
          </li>
        ))}
        {doc.plan?.missing && (
          <li className="muted" title={'kalka_parent names ' + doc.plan.missing + ', which is not on this computer'}>
            parent not here
          </li>
        )}
        <li aria-current="page" title={doc.title}>
          <KindIcon kind={SECTION_KIND[section]} />
          {doc.issue_key ? (
            <>
              <span className="mono crumb-key">{doc.issue_key}</span> {doc.title}
            </>
          ) : (
            doc.title
          )}
        </li>
      </ol>
      {doc.issue && (
        <div className="docbar-issue">
          <IssueParents issue={doc.issue} />
          <IssueChip issue={doc.issue} />
        </div>
      )}
      <span className="grow" />
      {reload && <ExportButton doc={doc} reload={reload} />}
      <div className="tabs" role="group" aria-label="Views">
        <a className={view === 'doc' ? 'active' : ''} href={docHref(doc.rel)}>
          Document
        </a>
        {doc.traces.length > 0 ? (
          <a className={view === 'trace' ? 'active' : ''} href={traceHref(doc.rel, view === 'trace' ? traceIndex : 0)}>
            Trace
          </a>
        ) : (
          <span className="disabled" title="This blueprint has no trace blocks">
            Trace
          </span>
        )}
        <a className={view === 'graph' ? 'active' : ''} href={graphHref(doc)}>
          Graph
        </a>
        {!!doc.walkthroughs?.length && (
          <a className={view === 'walkthrough' ? 'active' : ''} href={view === 'walkthrough' ? location.hash : walkthroughHref(doc.rel, 0)}>
            Walkthrough
          </a>
        )}
      </div>
    </nav>
  )
}

/** A row of the rail, with what lies under it. */
export interface RailRow {
  rel: string
  title: string
  traces?: number
  /** Unread comments by others, or something waiting on you. */
  needs: boolean
  issue?: string
  archived?: boolean
  under: RailRow[]
}

/** One part of the rail: a kind of document, as a tree. */
export interface RailPart {
  section: Section
  rows: RailRow[]
}

// tree puts each row under the one parent names, and keeps the order. A row
// whose parent is not listed, or that leads back to itself, is at the top.
function tree<T>(items: T[], row: (x: T) => RailRow, parent: (x: T) => T | undefined): RailRow[] {
  const rows = new Map(items.map((x) => [x, row(x)]))
  const out: RailRow[] = []
  for (const x of items) {
    const seen = new Set([x])
    let up = parent(x)
    for (let p = up; p; p = parent(p)) {
      if (seen.has(p)) {
        up = undefined
        break
      }
      seen.add(p)
    }
    const to = up && rows.get(up)
    ;(to ? to.under : out).push(rows.get(x)!)
  }
  return out
}

/** railParts are the documents beside an open one: the blueprints and the
 * domains, in the order of their list pages, or the seeds beside a seed.
 * A row needs you when it has comments not seen yet or something waiting. */
export function railParts(
  open: Doc,
  scope: string,
  list: BlueprintInfo[],
  waiting: WaitingItem[],
  seeds: SeedRow[] | null,
  domains: DomainRow[] | null,
  archived = false,
): RailPart[] {
  const byRel = new Map(list.map((b) => [b.rel, b]))
  const waits = new Set(waiting.flatMap((w) => (w.path ? [w.path] : [])))
  const row = (x: { rel: string; title?: string }): RailRow => {
    const b = byRel.get(x.rel)
    return {
      rel: x.rel,
      title: x.title || b?.title || x.rel,
      traces: b?.traces,
      needs: (b?.new ?? 0) > 0 || (!!b && waits.has(b.path)),
      issue: b?.issue,
      archived: b?.archived,
      under: [],
    }
  }
  const shown = (x: { rel: string }) => archived || !byRel.get(x.rel)?.archived || x.rel === open.rel
  if (sectionOf(open) === 'seeds') return [{ section: 'seeds', rows: (seeds ?? []).filter(shown).map(row) }]
  const plans = blueprintRows(list, scope).filter(shown)
  const byID = new Map(plans.flatMap((b) => (b.kalka_id && !b.duplicate ? [[b.kalka_id.toLowerCase(), b] as const] : [])))
  const doms = (domains ?? []).filter(shown)
  // Outside a team a domain names none, and answers for any.
  const node = (name: string) => doms.find((d) => name === (d.team ? d.team + '/' : '') + d.domain) ?? doms.find((d) => !d.team && name.slice(name.indexOf('/') + 1) === d.domain)
  const out: RailPart[] = [
    { section: 'list', rows: tree(plans, row, (b) => (b.parent ? byID.get(b.parent.toLowerCase()) : undefined)) },
    { section: 'domains', rows: tree(doms, row, (d) => (d.extends ? node(d.extends) : undefined)) },
  ]
  return out.filter((p) => p.rows.length > 0)
}

// useCollapsed: the remembered choice, and whether the window is wide
// enough for the rail; a narrow one has a picker in its place.
function useCollapsed(): { wide: boolean; collapsed: boolean; toggle: () => void } {
  const [wide, setWide] = useState(() => window.innerWidth >= NARROW)
  const [collapsed, setCollapsed] = useState(loadCollapsed)
  useEffect(() => {
    const f = () => setWide(window.innerWidth >= NARROW)
    window.addEventListener('resize', f)
    return () => window.removeEventListener('resize', f)
  }, [])
  const toggle = () => {
    saveCollapsed(!collapsed)
    setCollapsed(!collapsed)
  }
  return { wide, collapsed, toggle }
}

/** flat is a tree in reading order, each row with its depth. */
function flat(rows: RailRow[], depth = 0): { r: RailRow; depth: number }[] {
  return rows.flatMap((r) => [{ r, depth }, ...flat(r.under, depth + 1)])
}

/** DocRail lists the documents beside the open one (spec 11.1). A grouping
 * by the tracker, chosen on the Blueprints page, groups the top ones. */
export function DocRail({
  doc,
  scope,
  where,
  list,
  view,
  reloadKey,
  issues,
}: {
  doc: Doc
  scope: string
  where: string
  list: BlueprintInfo[]
  view: DocView
  reloadKey: number
  issues?: IssuesView
}) {
  const seed = sectionOf(doc) === 'seeds'
  const { wide, collapsed, toggle } = useCollapsed()
  const [seeds, setSeeds] = useState<SeedRow[] | null>(null)
  const [domains, setDomains] = useState<DomainRow[] | null>(null)
  const [waiting, setWaiting] = useState<WaitingItem[]>([])
  useEffect(() => {
    let live = true
    if (seed)
      api.seeds(scope).then(
        (l) => live && setSeeds(l),
        () => {},
      )
    else if (scope !== PERSONAL)
      api.domains(scope).then(
        (l) => live && setDomains(l),
        () => {},
      )
    // Nothing waits in a project folder.
    if (scope !== PROJECT)
      api.waiting(scope).then(
        (l) => live && setWaiting(l),
        () => {},
      )
    return () => {
      live = false
    }
  }, [seed, scope, reloadKey, list])
  // Archived documents stay out unless the list shows them; the open one
  // is always listed.
  const parts = railParts(doc, scope, list, waiting, seeds, domains, loadShowArchived(scope))
  const all = parts.map((p) => flat(p.rows))
  const count = all.reduce((n, l) => n + l.length, 0)
  const choice = usable(loadGroupBy(scope), issues?.caps, scope === PERSONAL || scope === PROJECT)
  const grouped = choice.by === 'parent' || choice.by === 'status'
  const lv = levels(issues?.issues ?? {})
  const current = useRef<HTMLAnchorElement>(null)
  const listed = useRef<HTMLDivElement>(null)
  // Keep the open document in sight when the list is long. Only the list
  // scrolls: the window has the document.
  useLayoutEffect(() => {
    if (listed.current && current.current) scrollWithin(listed.current, current.current)
  }, [doc.rel, collapsed, count])
  const label = `Documents in ${where}`

  if (!wide)
    return (
      <nav className="doc-pick" aria-label={label}>
        <select
          aria-label="Open document"
          value={doc.rel}
          onChange={(e) => {
            const x = all.flat().find((y) => y.r.rel === e.target.value)
            if (x) location.hash = railHref(x.r, view)
          }}
        >
          {!all.some((l) => l.some((x) => x.r.rel === doc.rel)) && <option value={doc.rel}>{doc.title || doc.rel}</option>}
          {parts.map((p, i) => (
            <optgroup key={p.section} label={SECTION_LABEL[p.section]}>
              {all[i].map(({ r, depth }) => (
                <option key={r.rel} value={r.rel}>
                  {'\u00a0\u00a0\u00a0'.repeat(depth) + r.title}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </nav>
    )

  const rows = (section: Section, l: RailRow[]) =>
    l.map((r) => {
      const open = r.rel === doc.rel
      return (
        <li key={r.rel}>
          <a ref={open ? current : undefined} href={railHref(r, view)} aria-current={open ? 'page' : undefined} className={(open ? 'open' : '') + (r.archived ? ' archived' : '')}>
            <KindIcon kind={SECTION_KIND[section]} />
            <span className="doc-rail-name">{r.title}</span>
            {r.archived && <span className="sr-only"> (archived)</span>}
            {r.needs && (
              <span className="doc-rail-needs" title="Needs you">
                <span className="sr-only">needs you</span>
              </span>
            )}
          </a>
          {r.under.length > 0 && <ul className="plain">{rows(section, r.under)}</ul>}
        </li>
      )
    })
  return (
    <nav className={'doc-rail' + (collapsed ? ' collapsed' : '')} aria-label={label}>
      <button
        type="button"
        className="icon doc-rail-toggle"
        aria-expanded={!collapsed}
        aria-controls="doc-rail-list"
        aria-label={collapsed ? 'Show the documents' : 'Hide the documents'}
        title={collapsed ? 'Show the documents' : 'Hide the documents'}
        onClick={toggle}
      >
        {collapsed ? '»' : '«'}
      </button>
      {!collapsed && (
        <div id="doc-rail-list" className="doc-rail-list" ref={listed}>
          {parts.map((p) => {
            const groups: Group<RailRow>[] =
              grouped && p.section === 'list' ? groupRows(p.rows, choice, issues?.issues ?? {}, lv[choice.level - 1]?.label) : [{ key: 'all', kind: 'parent', label: '', rows: p.rows }]
            return (
              <section key={p.section} aria-label={SECTION_LABEL[p.section]}>
                <h2>
                  <a href={scopeHref(scope, p.section)}>{SECTION_LABEL[p.section]}</a>
                </h2>
                <ul className="plain">
                  {groups.flatMap((g) => [
                    ...(g.label
                      ? [
                          <li key={'g:' + g.key} className={'doc-rail-group ' + g.kind}>
                            {g.url ? (
                              <a href={g.url} target="_blank" rel="noopener noreferrer" title={g.title}>
                                {g.label}
                              </a>
                            ) : (
                              g.label
                            )}
                          </li>,
                        ]
                      : []),
                    ...rows(p.section, g.rows),
                  ])}
                </ul>
              </section>
            )
          })}
          {count === 0 && <p className="muted small doc-rail-empty">Nothing else here.</p>}
        </div>
      )}
    </nav>
  )
}
