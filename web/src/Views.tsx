import { useCallback, useEffect, useState } from 'react'
import { act } from './actions'
import { api, type BlueprintInfo, type IssuesView, type JoinPreview, type SeedRow, type Status, type Team } from './api'
import { groupOptions, groupRows, levels, loadGroupBy, loadShowArchived, saveGroupBy, saveShowArchived, STATUS_LABEL, usable, type GroupChoice } from './groups'
import { ApprovalBadge } from './approval'
import { PublishDialog } from './Dialogs'
import { KindIcon } from './icons'
import { PERSONAL, shortName } from './scope'
import { blueprintRows, sectionOfRow } from './section'
import { AUTOJOIN_KEY } from './Join'
import { inDesktopWindow } from './shell'
import { ago, docHref, plural, scopeHref, setupFromInvite, useRoute } from './util'

// Setup asks for the three required settings (spec 5). Opened from an
// invite, the email and the server come from it and only the folder is
// asked; "Save and join" then joins without a second click (spec 11.1).
export function Setup({ status }: { status: Status }) {
  const [email, setEmail] = useState('')
  const [mode, setMode] = useState<'cloud' | 'server'>('cloud')
  const [server, setServer] = useState('')
  const [folder, setFolder] = useState(status.defaults?.folder ?? '')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [invite, setInvite] = useState<JoinPreview | null>(null)
  const [changing, setChanging] = useState(false)
  const route = useRoute()
  const token = route.view === 'join' ? route.token : ''

  useEffect(() => {
    if (!token) return
    let live = true
    api.joinPreview(token).then(
      (p) => {
        if (!live) return
        const f = setupFromInvite(p)
        setInvite(p)
        setEmail(f.email)
        setMode(f.mode)
        setServer(f.server)
      },
      () => {},
    )
    return () => {
      live = false
    }
  }, [token])

  const choose = async () => {
    setErr('')
    try {
      const dir = await api.pickFolder(folder)
      if (dir) setFolder(dir)
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await api.setup({ email: email.trim(), rendezvous: mode === 'cloud' ? 'peerjs-cloud' : server.trim(), folder: folder.trim() })
      if (invite) {
        try {
          sessionStorage.setItem(AUTOJOIN_KEY, invite.token)
        } catch {
          /* then the join screen asks once more */
        }
      }
      // The daemon starts on the same port; wait for it.
      for (let i = 0; i < 60; i++) {
        await new Promise((r) => setTimeout(r, 500))
        try {
          const s = await api.status()
          if (!s.setup) {
            location.reload()
            return
          }
        } catch {
          /* restarting */
        }
      }
      setErr(
        inDesktopWindow()
          ? 'kalka did not start with these settings. Open it again from its icon; what went wrong is in kalka.log in its configuration folder.'
          : 'kalka did not come back after saving. Check the terminal it runs in, or kalka.log in its configuration folder.',
      )
    } catch (e) {
      setErr((e as Error).message)
    }
    setBusy(false)
  }

  const serverName = mode === 'cloud' ? 'the public demo server' : server
  const fixed = invite && !changing
  return (
    <div className="page narrow">
      <h1>{invite ? `Join ${invite.name}` : 'Set up kalka'}</h1>
      {invite ? (
        <p>
          {invite.inviter} invited you to the team <b>{invite.name}</b>. Choose where kalka keeps your blueprints, and you are in as soon as{' '}
          {invite.inviter.split('@')[0]}'s kalka is running.
        </p>
      ) : (
        <p className="muted">
          Three settings. You can change them later with <code>kalka setup</code>.
        </p>
      )}
      <form className="form" onSubmit={save}>
        {fixed ? (
          <div className="facts">
            You join as <b>{email}</b>, through {serverName}.{' '}
            <button type="button" className="link" onClick={() => setChanging(true)}>
              Change
            </button>
          </div>
        ) : (
          <>
            <label>
              Your email
              <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@library.example" autoFocus={!invite} />
              <span className="muted small">
                {invite
                  ? `The invite is for ${invite.email}; another address cannot use it.`
                  : 'Teammates reach you by this address. It is how they find you, not an account.'}
              </span>
            </label>
            <fieldset>
              <legend>Your team's kalka server (rendezvous)</legend>
              <label className="inline">
                <input type="radio" checked={mode === 'server'} onChange={() => setMode('server')} /> Your team's server
              </label>
              {mode === 'server' && (
                <input type="url" required value={server} onChange={(e) => setServer(e.target.value)} placeholder="wss://kalka.example.org/" />
              )}
              <label className="inline">
                <input type="radio" checked={mode === 'cloud'} onChange={() => setMode('cloud')} /> Public demo server
              </label>
              {mode === 'cloud' && <span className="muted small">For trying kalka: community-run, no availability guarantee, not for confidential plans.</span>}
            </fieldset>
          </>
        )}
        <label>
          Blueprint folder
          <span className="row">
            <input type="text" className="grow" required value={folder} onChange={(e) => setFolder(e.target.value)} autoFocus={!!invite} />
            {inDesktopWindow() && (
              <button type="button" onClick={choose}>
                Choose…
              </button>
            )}
          </span>
          <span className="muted small">Created if it does not exist. The suggested folder is fine; your blueprints and your teams' are kept here.</span>
        </label>
        {err && <div className="error-box">{err}</div>}
        <button type="submit" className="primary" {...act('setup.save')} disabled={busy}>
          {busy ? 'Starting…' : invite ? `Save and join ${invite.name}` : 'Save and start'}
        </button>
      </form>
    </div>
  )
}

/** Blueprints lists the blueprints of the scope (spec 11.1), the most
 * recently active first. In Personal each offers Publish to team…; in a
 * team folder one that is not shared says why. */
export function Blueprints({
  list,
  status,
  scope,
  team,
  reload,
  issues,
}: {
  list: BlueprintInfo[]
  status: Status
  scope: string
  team?: Team
  reload: () => void
  issues?: IssuesView
}) {
  const [publishing, setPublishing] = useState<BlueprintInfo | null>(null)
  const [choice, setChoiceState] = useState<GroupChoice>(() => loadGroupBy(scope))
  const [showArchived, setShowArchivedState] = useState(() => loadShowArchived(scope))
  useEffect(() => {
    setChoiceState(loadGroupBy(scope))
    setShowArchivedState(loadShowArchived(scope))
  }, [scope])
  const setChoice = (c: GroupChoice) => {
    setChoiceState(c)
    saveGroupBy(scope, c)
  }
  const setShowArchived = (v: boolean) => {
    setShowArchivedState(v)
    saveShowArchived(scope, v)
  }
  // A project folder (spec 14.1) has no approval, versions or publishing.
  const project = status.project
  // The files of a folder on GitHub are as old as their download.
  const undated = !!project?.source
  const personal = scope === PERSONAL && !project
  const notShared = new Map((team?.not_shared ?? []).map((n) => [n.rel, n.reason]))
  const where = project ? project.name : personal ? 'Personal' : (team?.name ?? scope)
  // Seeds and domain documents have their own lists (sectionOf).
  const all = blueprintRows(list, scope)
  const archivedCount = all.filter((b) => b.archived).length
  const sorted = showArchived ? all : all.filter((b) => !b.archived)
  if (all.length === 0 && list.length > 0) {
    // Only seeds or domain documents here: say where they are.
    const seeds = list.filter((b) => sectionOfRow(b, scope) === 'seeds').length
    const domains = list.length - seeds
    return (
      <div className="page">
        <h1>Blueprints · {where}</h1>
        <div className="empty">
          <p>
            <b>No blueprints in {where} yet.</b>{' '}
            {seeds > 0 && (
              <>
                {plural(seeds, 'seed')} {seeds === 1 ? 'is' : 'are'} under <a href={scopeHref(scope, 'seeds')}>Seeds</a>.{' '}
              </>
            )}
            {domains > 0 && (
              <>
                {plural(domains, 'domain document')} {domains === 1 ? 'is' : 'are'} under <a href={scopeHref(scope, 'domains')}>Domains</a>.
              </>
            )}
          </p>
        </div>
      </div>
    )
  }
  if (list.length === 0) {
    return (
      <div className="page">
        <h1>Blueprints · {where}</h1>
        <div className="empty">
          {project ? (
            <p>
              <b>No kalka documents in this folder.</b> A document is one of kalka&apos;s when it has a <code>kalka_</code> key or a typed block; <code>kalka agents guide</code> tells an agent how to write one.
            </p>
          ) : personal ? (
            <>
              <p>
                <b>Nothing in Personal yet.</b> Personal is only on this computer: what you write here stays yours until you publish it to a team.
              </p>
              <p className="muted">
                Put a Markdown file into <code>{status.folder}/personal</code>, or ask an agent to write one (<code>kalka agents guide</code> tells it how).
              </p>
              <div className="row center">
                <OpenFolder rel="personal" />
                <AddSamples onAdded={reload} />
              </div>
            </>
          ) : (
            <>
              <p>
                <b>No blueprints in {where} yet.</b> They arrive as members publish them.
              </p>
              <div className="row">
                <a className="button" href={scopeHref(PERSONAL)}>
                  Publish one from Personal
                </a>
                <a href={scopeHref(scope, 'team')}>Invite a teammate</a>
              </div>
            </>
          )}
        </div>
      </div>
    )
  }
  const mine = (b: BlueprintInfo) => !!b.owner && b.owner.toLowerCase() === status.email.toLowerCase()
  const options = groupOptions(issues?.caps, personal || !!project)
  const by = usable(choice, issues?.caps, personal || !!project)
  const lv = levels(issues?.issues ?? {})
  const groups = groupRows(sorted, by, issues?.issues ?? {}, lv[by.level - 1]?.label)
  const cols = personal ? 5 : undated ? 1 : project ? 2 : 4
  return (
    <div className="page">
      <h1>Blueprints · {where}</h1>
      {(options.length > 1 || archivedCount > 0) && (
        <div className="list-controls row">
          {options.length > 1 && (
            <label className="row">
              Group by
              <select aria-label="Group by" value={by.by} onChange={(e) => setChoice({ by: e.target.value as GroupChoice['by'], level: by.level })}>
                <option value="none">nothing</option>
                {options.includes('approval') && <option value="approval">approval state</option>}
                {options.includes('parent') && <option value="parent">parent issue</option>}
                {options.includes('status') && <option value="status">issue status</option>}
              </select>
            </label>
          )}
          {by.by === 'parent' && lv.length > 1 && (
            <select aria-label="Parent level" value={by.level} onChange={(e) => setChoice({ by: 'parent', level: Number(e.target.value) })}>
              {lv.map((l) => (
                <option key={l.level} value={l.level}>
                  {l.label}
                </option>
              ))}
            </select>
          )}
          {archivedCount > 0 && (
            <label className="row">
              <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} />
              Show archived ({archivedCount})
            </label>
          )}
        </div>
      )}
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Blueprint</th>
              {!project && <th>Owner</th>}
              {!project && <th>Version</th>}
              {!undated && <th>Last activity</th>}
              {personal && <th />}
            </tr>
          </thead>
          <tbody>
            {groups.flatMap((g) => [
              ...(by.by === 'none'
                ? []
                : [
                    <tr key={'g:' + g.key} className={'group-row ' + g.kind}>
                      <th colSpan={cols} scope="colgroup">
                        {g.url ? (
                          <a href={g.url} target="_blank" rel="noopener noreferrer">
                            {g.label}
                          </a>
                        ) : (
                          g.label
                        )}
                        <span className="muted"> · {g.rows.length}</span>
                      </th>
                    </tr>,
                  ]),
              ...g.rows.map((b) => {
                const why = notShared.get(b.rel)
                const broken = b.errors > 0 || !!b.parse_error || !!b.duplicate
                const iv = b.issue ? issues?.issues[b.issue] : undefined
                return (
                  <tr key={b.path} className={b.archived ? 'archived' : undefined}>
                    <td>
                      <KindIcon kind="blueprint" />
                      <a href={docHref(b.rel)}>{b.title || b.rel}</a>
                      {b.approval && <ApprovalBadge a={{ state: b.approval, version: b.approved_version }} />}
                      {b.archived && <span className="badge">archived</span>}
                      {b.issue && (
                        <span className="badge issue" title={iv?.meta?.ok ? iv.meta.title : b.issue}>
                          {iv?.payload ?? b.issue}
                          {iv?.meta?.ok && iv.meta.status && by.by !== 'status' ? ' · ' + (iv.meta.status.name || STATUS_LABEL[iv.meta.status.category]) : ''}
                        </span>
                      )}
                      {(b.new ?? 0) > 0 && <span className="badge new">{b.new} new</span>}
                      {b.unreleased && <span className="badge">{mine(b) ? 'unreleased edits' : 'edited, not released'}</span>}
                      {b.parse_error && <span className="badge warn">{b.parse_error}</span>}
                      {b.errors > 0 && <span className="badge warn">{plural(b.errors, 'error')}</span>}
                      {b.duplicate && <span className="badge warn">same kalka_id as another file</span>}
                      {why && <div className="small warn-text">Not shared: {why.replace(/^not shared: /, '')}</div>}
                    </td>
                    {!project && <td title={b.owner}>{!b.owner ? <span className="muted">—</span> : mine(b) ? 'you' : shortName(b.owner)}</td>}
                    {!project && <td>{b.version ? `v${b.version}` : <span className="muted">{personal ? 'not shared' : '—'}</span>}</td>}
                    {!undated && <td title={b.activity ?? b.modified}>{ago(b.activity ?? b.modified)}</td>}
                    {personal && (
                      <td>
                        {!broken && (
                          <button type="button" className="link" {...act('doc.publish')} onClick={() => setPublishing(b)}>
                            Publish to team…
                          </button>
                        )}
                      </td>
                    )}
                  </tr>
                )
              }),
            ])}
          </tbody>
        </table>
      </div>
      {publishing && (
        <PublishDialog doc={{ rel: publishing.rel, title: publishing.title || publishing.rel }} onClose={() => setPublishing(null)} onDone={reload} />
      )}
    </div>
  )
}

/** OpenFolder opens a folder under the blueprint folder in the file
 * manager (spec 11.1). */
export function OpenFolder({ rel = '', label = 'Open folder' }: { rel?: string; label?: string }) {
  const [err, setErr] = useState('')
  return (
    <span className="row">
      <button
        type="button"
        onClick={() =>
          api.openFolder(rel).then(
            () => setErr(''),
            (e: Error) => setErr(e.message),
          )
        }
      >
        {label}
      </button>
      {err && <span className="error-text small">{err}</span>}
    </span>
  )
}

// PreBacklog is Seeds (spec 6.11): every seed in the scope, with its
// owner, where it was split off from and its last activity.
export function PreBacklog({ scope, list, reload, undated }: { undated?: boolean; scope: string; list: BlueprintInfo[]; reload: () => void }) {
  const [rows, setRows] = useState<SeedRow[] | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState('')
  const [publishing, setPublishing] = useState<SeedRow | null>(null)
  const [showArchived, setShowArchivedState] = useState(() => loadShowArchived(scope))
  useEffect(() => setShowArchivedState(loadShowArchived(scope)), [scope])
  const archivedCount = (rows ?? []).filter((r) => r.archived).length
  const shown = (rows ?? []).filter((r) => showArchived || !r.archived)
  // Seeds are listed here only (sectionOf), so a Personal one is published from here.
  const personal = scope === PERSONAL
  const broken = new Set(list.filter((b) => b.errors > 0 || !!b.parse_error || !!b.duplicate).map((b) => b.rel))
  const load = useCallback(() => api.seeds(scope).then(setRows, (e: Error) => setErr(e.message)), [scope])
  useEffect(() => {
    load()
  }, [load])
  const promote = async (rel: string) => {
    setBusy(rel)
    try {
      await api.promote(rel)
      await load()
    } catch (e) {
      setErr((e as Error).message)
    }
    setBusy('')
  }
  return (
    <div className="page">
      <h1>Seeds</h1>
      <p className="muted">
        Ideas split off from growing blueprints, kept small until someone takes them up. Split one off from a blueprint (More ▾ Split off a seed…) or from a
        deviation.
      </p>
      {err && <div className="error-box">{err}</div>}
      {archivedCount > 0 && (
        <div className="list-controls row">
          <label className="row">
            <input
              type="checkbox"
              checked={showArchived}
              onChange={(e) => {
                setShowArchivedState(e.target.checked)
                saveShowArchived(scope, e.target.checked)
              }}
            />
            Show archived ({archivedCount})
          </label>
        </div>
      )}
      {rows && rows.length === 0 && (
        <div className="empty">
          <p>
            <b>No seeds yet.</b> When a review turns up an idea that does not belong in the plan, split it off as a seed instead of letting the plan grow.
          </p>
        </div>
      )}
      {rows && rows.length > 0 && (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Seed</th>
                <th>Owner</th>
                <th>Split off from</th>
                {!undated && <th>Last activity</th>}
                <th />
              </tr>
            </thead>
            <tbody>
              {shown.map((r) => (
                <tr key={r.kalka_id + r.rel} className={r.archived ? 'archived' : undefined}>
                  <td>
                    <KindIcon kind="seed" />
                    <a href={docHref(r.rel)}>{r.title}</a>
                    {r.archived && <span className="badge">archived</span>}
                  </td>
                  <td title={r.owner}>{r.mine ? 'you' : shortName(r.owner)}</td>
                  <td>
                    {r.parent_rel ? (
                      <a href={docHref(r.parent_rel)}>{r.parent_title || r.parent_rel}</a>
                    ) : r.parent ? (
                      <span className="muted">not in your folder</span>
                    ) : (
                      '—'
                    )}
                  </td>
                  {!undated && <td title={r.active}>{ago(r.active)}</td>}
                  <td>
                    {r.mine && (
                      <button type="button" className="link" {...act('seed.promote')} disabled={busy === r.rel} onClick={() => promote(r.rel)}>
                        Turn into a blueprint
                      </button>
                    )}
                    {personal && !broken.has(r.rel) && (
                      <>
                        {r.mine && ' · '}
                        <button type="button" className="link" {...act('doc.publish')} onClick={() => setPublishing(r)}>
                          Publish to team…
                        </button>
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {publishing && (
        <PublishDialog
          doc={{ rel: publishing.rel, title: publishing.title || publishing.rel }}
          onClose={() => setPublishing(null)}
          onDone={() => {
            load()
            reload()
          }}
        />
      )}
    </div>
  )
}

/** AddSamples copies the sample blueprints into Personal/samples (kalka
 * samples, spec 12.1); files already there are kept. */
export function AddSamples({ onAdded }: { onAdded?: () => void }) {
  const [busy, setBusy] = useState(false)
  const [note, setNote] = useState('')
  const add = async () => {
    setBusy(true)
    try {
      const r = await api.samples()
      setNote(r.written.length ? `Added ${plural(r.written.length, 'sample')} to Personal/samples.` : 'The samples are already in Personal/samples.')
      onAdded?.()
    } catch (e) {
      setNote((e as Error).message)
    }
    setBusy(false)
  }
  return (
    <>
      <button type="button" onClick={add} disabled={busy} {...act('samples.add')}>
        {busy ? 'Adding…' : 'Add sample blueprints'}
      </button>
      {note && <span className="muted small">{note}</span>}
    </>
  )
}
