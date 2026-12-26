// Project folders (spec 14.1): documents kept with the code, read here and
// reviewed in the repository. The daemon's switcher lists the folders
// opened before and opens another; a project's page shows which folder it
// is, and the way back to the kalka it was opened from.
import { useEffect, useState } from 'react'
import { api, type Project, type ProjectEntry } from './api'

/** ProjectBar names the project folder in the top bar of its page. */
export function ProjectBar({ project }: { project: Project }) {
  return (
    <div className="project-bar">
      {project.home ? (
        <a className="brand" href={project.home} title="Back to your teams">
          kalka
        </a>
      ) : (
        <span className="brand">kalka</span>
      )}
      <span className="switcher-scope" title={project.source ? undefined : project.dir}>
        {project.name}
      </span>
      <span className="badge">read only</span>
    </div>
  )
}

/** openProject serves the folder's page from the daemon and goes there. */
async function go(dir: string): Promise<void> {
  const url = await api.openProject(dir)
  location.assign(url)
}

/** ProjectRows is the switcher's part for project folders: those opened
 * before, and Open project folder…, with a typed path where the system
 * has no folder picker. */
export function ProjectRows({ open }: { open: boolean }) {
  const [list, setList] = useState<ProjectEntry[]>([])
  const [typing, setTyping] = useState(false)
  const [path, setPath] = useState('')
  const [err, setErr] = useState('')
  useEffect(() => {
    if (!open) return
    setErr('')
    setTyping(false)
    api.projects().then(setList, () => setList([]))
  }, [open])
  const run = (dir: string) => go(dir).catch((e: Error) => setErr(e.message))
  const pick = async () => {
    setErr('')
    let dir = ''
    try {
      dir = await api.pickFolder('')
    } catch {
      setTyping(true) // no picker here: type the path
      return
    }
    if (dir) await run(dir)
  }
  return (
    <>
      {list.length > 0 && <div className="switcher-head muted small">Project folders</div>}
      {list.map((p) => (
        <div key={p.dir} className="switcher-row">
          <button type="button" data-item className="link switcher-item" title={p.dir} disabled={p.missing} onClick={() => run(p.dir)}>
            {p.name}
            {p.missing && <span className="muted small"> · not found</span>}
          </button>
          <button
            type="button"
            className="link small muted"
            aria-label={`Forget ${p.name}`}
            title="Forget this folder"
            onClick={() => api.forgetProject(p.dir).then(setList, (e: Error) => setErr(e.message))}
          >
            ×
          </button>
        </div>
      ))}
      {typing ? (
        <form
          className="switcher-create"
          onSubmit={(e) => {
            e.preventDefault()
            if (path.trim()) run(path.trim())
          }}
        >
          <p className="muted small">The folder that holds the project's documents, often one inside a repository.</p>
          <div className="row">
            <input autoFocus value={path} onChange={(e) => setPath(e.target.value)} placeholder="/path/to/repo/docs" aria-label="Project folder" />
            <button type="submit" disabled={!path.trim()}>
              Open
            </button>
          </div>
        </form>
      ) : (
        <button type="button" data-item className="link switcher-item" onClick={pick} title="Read a folder of documents kept with the code; it is not shared">
          Open project folder…
        </button>
      )}
      {err && <div className="error-text small">{err}</div>}
    </>
  )
}
