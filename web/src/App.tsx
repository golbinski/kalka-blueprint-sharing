import { useCallback, useEffect, useRef, useState } from 'react'
import { act } from './actions'
import {
  api,
  ApiError,
  events,
  type BlueprintInfo,
  type Doc,
  type Entry,
  type IssuesView,
  type Join,
  type Notice,
  type Status,
  type Summary,
  type Team,
} from './api'
import { PublishDialog, SeedDialog } from './Dialogs'
import { noticeHref, notifyNotice, permission, requestPermission } from './notify'
import { SettingsPage } from './Settings'
import { GraphPage } from './Graph'
import { blocking } from './diag'
import { Review } from './Review'
import { Blueprints, PreBacklog, Setup } from './Views'
import { JoinScreen } from './Join'
import { WalkthroughPage } from './Walkthrough'
import { TracePage } from './Trace'
import { DomainsPage, TeamPage } from './Team'
import { Switcher } from './Switcher'
import { NeedsPage } from './Needs'
import { SyncChip } from './Sync'
import { inDesktopWindow } from './shell'
import { findTeam, PERSONAL, PROJECT, rememberedScope, rememberScope, resolveScope } from './scope'
import { ProjectBar } from './Projects'
import { DocBar, DocRail, SectionsNav } from './DocNav'
import type { DocView } from './rail'
import { activeSection } from './section'
import { scopeHref, useRoute } from './util'
import { About, Source, type Viewer } from './Viewer'

type Toast = { id: number; text: string; href: string }

/** App is kalka's page. viewer is set where kalka itself runs in the browser. */
export function App({ viewer }: { viewer?: Viewer }) {
  const route = useRoute()
  const [status, setStatus] = useState<Status | null>(null)
  const [fatal, setFatal] = useState<ApiError | null>(null)
  const [list, setList] = useState<BlueprintInfo[]>([])
  const [doc, setDoc] = useState<Doc | null>(null)
  const [docErr, setDocErr] = useState('')
  const [publishing, setPublishing] = useState(false)
  const [seedFor, setSeedFor] = useState<{ from?: Entry } | null>(null)
  const [toasts, setToasts] = useState<Toast[]>([])
  const [live, setLive] = useState(true)
  const [teamTick, setTeamTick] = useState(0)
  const [teams, setTeams] = useState<Team[] | null>(null)
  const [joins, setJoins] = useState<Join[]>([])
  const [summary, setSummary] = useState<Summary | null>(null)
  const [unreadCount, setUnreadCount] = useState(0)
  const [notices, setNotices] = useState<(Notice & { at: string })[]>([])
  const [remembered, setRemembered] = useState(rememberedScope)
  const routeScope = 'scope' in route ? route.scope : ''
  // A project folder is one scope, read only (spec 14.1).
  const project = status?.project
  const scope = project ? PROJECT : resolveScope(routeScope, remembered, teams)
  const team = scope === PERSONAL || project || !teams ? undefined : findTeam(scope, teams)
  const projectRef = useRef(project)
  projectRef.current = project
  const scopeRef = useRef(scope)
  scopeRef.current = scope
  const [notifyPerm, setNotifyPerm] = useState(permission)
  const [notifyAsked, setNotifyAsked] = useState(() => {
    try {
      return localStorage.getItem('kalka.notify-dismissed') === '1'
    } catch {
      return false
    }
  })
  // The graph route names a document by kalka_id in a scope: where it is
  // held comes from the graph itself.
  const graphKey = route.view === 'graph' && route.id ? route.scope + '/' + route.id : ''
  const [graphRel, setGraphRel] = useState<{ key: string; rel: string } | null>(null)
  useEffect(() => {
    if (!graphKey || route.view !== 'graph' || !route.id) return
    api.graph({ team: route.scope, id: route.id }).then(
      (r) => setGraphRel({ key: graphKey, rel: r.rel }),
      (e: Error) => setDocErr(e.message),
    )
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [graphKey])
  const docPath =
    route.view === 'doc' || route.view === 'trace' || route.view === 'walkthrough'
      ? route.path
      : route.view === 'graph'
        ? (route.path ?? (graphRel?.key === graphKey ? graphRel.rel : ''))
        : ''
  const docVersion = route.view === 'doc' ? route.version : undefined
  const docPathRef = useRef(docPath)
  const docVersionRef = useRef(docVersion)
  docVersionRef.current = docVersion
  // A dialog belongs to the document it was opened on.
  useEffect(() => setSeedFor(null), [docPath])
  docPathRef.current = docPath

  const toast = (text: string, href = '') => {
    const id = Date.now() + Math.random()
    setToasts((t) => [...t, { id, text, href }])
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), 8000)
  }

  const loadStatus = useCallback(async () => {
    try {
      setStatus(await api.status())
      setFatal(null)
    } catch (e) {
      if (e instanceof ApiError) setFatal(e)
    }
  }, [])
  const loadList = useCallback(() => {
    const sc = scopeRef.current
    if (!sc) return
    api.blueprints(sc).then(
      (l) => scopeRef.current === sc && setList(l),
      () => {},
    )
  }, [])
  // What the reader's plugins say about the scope's issues (spec 10.5).
  const [issues, setIssues] = useState<IssuesView | undefined>(undefined)
  const loadIssues = useCallback(() => {
    const sc = scopeRef.current
    if (!sc) return
    api.issues(sc).then(
      (v) => scopeRef.current === sc && setIssues(v),
      () => {},
    )
  }, [])
  const loadTeams = useCallback(() => {
    api.teams().then(setTeams, () => {})
    api.joins().then(setJoins, () => {})
    api.summary().then(setSummary, () => {})
    api.unread().then(
      (l) => setUnreadCount(l.length),
      () => {},
    )
  }, [])
  const loadDoc = useCallback(async () => {
    const p = docPathRef.current
    const v = docVersionRef.current
    if (!p) return
    try {
      const d = await api.doc(p, v)
      if (docPathRef.current === p && docVersionRef.current === v) {
        setDoc(d)
        setDocErr('')
        // What is on screen is read (Needs you, spec 11.3).
        if (!v && !projectRef.current) api.markRead(p).catch(() => {})
      }
    } catch (e) {
      setDocErr((e as Error).message)
    }
  }, [])

  useEffect(() => {
    loadStatus()
  }, [loadStatus])

  const ready = status !== null && !status.setup
  // The route's scope is remembered; opening a document switches to the
  // document's scope (spec 11.1).
  useEffect(() => {
    if (routeScope && !projectRef.current) {
      rememberScope(routeScope)
      setRemembered(routeScope)
    }
  }, [routeScope])
  useEffect(() => {
    if (doc && !doc.domain?.viewing && doc.scope && !projectRef.current) {
      rememberScope(doc.scope)
      setRemembered(doc.scope)
    }
  }, [doc])
  useEffect(() => {
    if (ready && !project) loadTeams()
  }, [ready, project, teamTick, loadTeams])
  useEffect(() => {
    setList([])
    setIssues(undefined)
    if (ready) {
      loadList()
      loadIssues()
    }
  }, [ready, scope, loadList, loadIssues])
  useEffect(() => {
    if (!ready) return
    const stop = events(
      (type, data) => {
        switch (type) {
          case 'folder':
            loadList()
            loadIssues()
            loadDoc()
            api.unread().then(
              (l) => setUnreadCount(l.length),
              () => {},
            )
            break
          case 'status':
            loadStatus()
            setTeamTick((n) => n + 1)
            break
          case 'settings':
            loadStatus()
            setTeamTick((n) => n + 1)
            break
          case 'plugins':
            // A plugin's settings changed: Settings reloads its list.
            setTeamTick((n) => n + 1)
            break
          case 'notice': {
            const n = data as Notice
            if (!n) break
            setNotices((l) => [{ ...n, at: new Date().toISOString() }, ...l].slice(0, 10))
            if (!notifyNotice(n)) toast(n.message, noticeHref(n))
            break
          }
          case 'teams':
          case 'waiting':
            setTeamTick((n) => n + 1)
            break
          case 'issues': {
            // A plugin answered about issues: the lists and, for the open
            // document, its chip and export state.
            loadIssues()
            const p = (data as { path?: string } | undefined)?.path
            if (!p || p === docPathRef.current) loadDoc()
            break
          }
          case 'refs': {
            // Background resolution finished for a blueprint, or (no path)
            // a plugin's settings changed and every reference is asked again.
            const p = (data as { path?: string } | undefined)?.path
            if (!p || p === docPathRef.current) loadDoc()
            break
          }
        }
      },
      (open) => {
        setLive(open)
        // A restarted daemon has a new token: find out, so the page can
        // say how to get back in instead of going quiet.
        if (!open) loadStatus()
        if (open) {
          loadStatus()
          loadList()
          loadDoc()
        }
      },
    )
    return stop
  }, [ready, loadList, loadDoc, loadStatus, loadIssues])

  useEffect(() => {
    setDoc(null)
    setDocErr('')
    if (ready && docPath) loadDoc()
  }, [docPath, docVersion, ready, loadDoc])

  useEffect(() => {
    const view: Record<string, string> = {
      needs: 'Needs you',
      list: 'Blueprints',
      seeds: 'Seeds',
      team: 'Team',
      domains: 'Domains',
      settings: 'Settings',
      join: 'Join a team',
    }
    const what = doc && (route.view === 'doc' || route.view === 'trace' || route.view === 'walkthrough' || route.view === 'graph') ? doc.title : (view[route.view] ?? '')
    document.title = what ? `${what} · kalka` : 'kalka'
  }, [route.view, doc])

  if (fatal && (!status || fatal.kind === 'token')) {
    return (
      <div className="page narrow">
        <div className="brand-big">kalka</div>
        {fatal.kind === 'token' ? (
          <>
            <h1>{inDesktopWindow() ? 'kalka restarted' : 'Open kalka from its link'}</h1>
            {inDesktopWindow() ? (
              <p>Close this window and open kalka again from its icon.</p>
            ) : (
              <p>
                This page needs the one-time link that kalka opens when it starts. Run <code>kalka open</code> in a terminal, or open kalka from its icon.
              </p>
            )}
          </>
        ) : (
          <>
            <h1>kalka is not reachable</h1>
            <p>{fatal.message}</p>
          </>
        )}
      </div>
    )
  }
  if (!status) return <div className="page muted">Loading…</div>
  if (status.setup) return <Setup status={status} />

  const inDoc = route.view === 'doc' || route.view === 'trace' || route.view === 'walkthrough' || route.view === 'graph'
  const personal = scope === PERSONAL || !!project
  // In a document, the section it belongs to stays highlighted (sectionOf).
  const active = activeSection(route.view, doc)
  const where = personal ? 'Personal' : (team?.name ?? scope)
  const needs = (summary?.waiting.total ?? 0) + unreadCount

  return (
    <>
      <div className={'bars' + (inDoc ? ' in-doc' : '')}>
        <header className="top">
          {project ? <ProjectBar project={project} /> : <Switcher teams={teams ?? []} joins={joins} scope={scope} onCreated={loadTeams} />}
          <span className="sep" />
          <SectionsNav scope={scope} personal={personal} active={active} needs={needs} project={!!project} />
          <span className="grow" />
          {!project && <SyncChip summary={summary} teams={teams ?? []} onChange={loadTeams} />}
          {!project && (
            <a href="#/settings" className={'settings-link' + (active === 'settings' ? ' active' : '')} aria-current={active === 'settings' ? 'page' : undefined}>
              Settings
            </a>
          )}
          {viewer && <About {...viewer} />}
        </header>
        {inDoc && doc && <DocBar doc={doc} scope={scope} view={route.view as DocView} traceIndex={route.view === 'trace' ? route.index : 0} reload={loadDoc} />}
      </div>

      <div className="banners" role="status" aria-live="polite">
        {project && (
          <div className="banner notice">
            A project folder, read only: kalka shows what its documents say and checks them. Change them in the repository and review them in pull requests.
            {project.source && <Source source={project.source} viewer={viewer} />}
          </div>
        )}
        {status.notice && <div className="banner notice">{status.notice}</div>}
        {!project && status.paused && (
          <div className="banner warn">
            Sync is paused: kalka is offline and nothing reaches your teammates until you resume. Your own work is kept and sent then.{' '}
            <button type="button" className="link" {...act('sync.pause')} onClick={() => api.setPaused(false).then(loadStatus, (e: Error) => toast(e.message))}>
              Resume sync
            </button>
          </div>
        )}
        {!project && !status.online && !status.paused && (
          <div className="banner danger">
            Cannot reach your team's kalka server. Nothing is sent or received until it is back; kalka keeps trying.
            {status.error && (
              <details className="small">
                <summary>Details</summary>
                {status.error}
              </details>
            )}
          </div>
        )}
        {!project && notifyPerm === 'default' && !notifyAsked && (
          <div className="banner notice">
            Turn on desktop notifications so you hear of comments and team changes while this tab is in the background.{' '}
            <button type="button" className="link" onClick={() => requestPermission().then(setNotifyPerm)}>
              Turn on
            </button>{' '}
            ·{' '}
            <button
              type="button"
              className="link"
              onClick={() => {
                setNotifyAsked(true)
                try {
                  localStorage.setItem('kalka.notify-dismissed', '1')
                } catch {
                  /* private window */
                }
              }}
            >
              Not now
            </button>
          </div>
        )}
        {!live && (
          <div className="banner danger">
            Lost the connection to kalka. Live updates resume when it is back
            {inDesktopWindow() ? '; if it does not come back, open kalka again from its icon.' : '.'}
          </div>
        )}
        {inDoc && doc?.mismatch && !doc.duplicate && <div className="banner warn">Not shared: {doc.mismatch.replace(/^not shared: /, '')}.</div>}
        {inDoc && doc?.duplicate && (
          <div className="banner warn">Another file in the folder has the same kalka_id. Publishing is refused until one is removed.</div>
        )}
        {inDoc && doc && !project && blocking(doc).length > 0 && (
          <div className="banner warn">
            This blueprint has format errors and cannot be published:
            <ul>
              {blocking(doc).map((p, i) => (
                <li key={i}>
                  {p.line ? `line ${p.line}: ` : ''}
                  {p.message}
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>

      <main className={inDoc ? 'doc-layout' : undefined}>
        {inDoc && doc && <DocRail doc={doc} scope={scope} where={where} list={list} view={route.view as DocView} reloadKey={teamTick} issues={issues} />}
        {inDoc && (
          <div className="doc-main">
            {docErr && (
              <div className="page">
                <div className="error-box">{docErr}</div>
              </div>
            )}
            {route.view === 'doc' && doc && (
              <Review doc={doc} reload={loadDoc} onSeed={project ? undefined : (e) => setSeedFor({ from: e })} onPublish={project ? undefined : () => setPublishing(true)} />
            )}
            {route.view === 'graph' && doc && <GraphPage doc={doc} />}
            {route.view === 'trace' && doc && <TracePage doc={doc} index={route.index} nodeId={route.node} reload={loadDoc} />}
            {route.view === 'walkthrough' && doc && <WalkthroughPage doc={doc} index={route.index} stop={route.stop} reload={loadDoc} />}
          </div>
        )}
        {route.view === 'list' && scope && <Blueprints list={list} status={status} scope={scope} team={team} reload={loadList} issues={issues} />}
        {route.view === 'seeds' && scope && <PreBacklog scope={scope} list={list} reload={loadList} undated={!!project?.source} />}
        {project && (route.view === 'team' || route.view === 'needs' || route.view === 'settings' || route.view === 'join') && (
          <div className="page">
            <div className="empty">
              A project folder has no team, nothing waiting and no settings here: it is read only. <a href={scopeHref(PROJECT, 'list')}>Its blueprints</a>
            </div>
          </div>
        )}
        {route.view === 'team' && !personal && scope && <TeamPage self={status.email} team={scope} reloadKey={teamTick} list={list ?? []} />}
        {route.view === 'needs' && !project && <NeedsPage reloadKey={teamTick} notices={notices} />}
        {(route.view === 'team' || route.view === 'domains') && personal && !project && (
          <div className="page">
            <div className="empty">Personal is only on this computer: it has no team or domains. Choose a team in the switcher.</div>
          </div>
        )}
        {route.view === 'settings' && !project && <SettingsPage tick={teamTick} status={status} />}
        {route.view === 'join' && !project && (
          <JoinScreen
            token={route.token}
            status={status}
            reloadKey={teamTick}
            onResume={() => api.setPaused(false).then(loadStatus, (e: Error) => toast(e.message))}
          />
        )}
        {route.view === 'domains' && (!personal || project) && scope && <DomainsPage team={scope} project={!!project} reloadKey={teamTick} list={list} />}
      </main>

      {publishing && doc && (
        <PublishDialog
          doc={doc}
          onClose={() => setPublishing(false)}
          onDone={() => {
            loadDoc()
            loadList()
          }}
        />
      )}
      {seedFor && doc && (
        <SeedDialog
          doc={doc}
          from={seedFor.from}
          onClose={() => setSeedFor(null)}
          onDone={() => {
            loadDoc()
            loadList()
          }}
        />
      )}
      <div className="toasts" aria-live="polite">
        {toasts.map((t) =>
          t.href ? (
            <a className="toast" key={t.id} href={t.href} onClick={() => setToasts((l) => l.filter((x) => x.id !== t.id))}>
              {t.text}
            </a>
          ) : (
            <div className="toast" key={t.id}>
              {t.text}
            </div>
          ),
        )}
      </div>
    </>
  )
}
