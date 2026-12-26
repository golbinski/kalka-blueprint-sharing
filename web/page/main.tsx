// kalka view in the browser (spec 14.1): a folder of a repository on GitHub,
// shown by the web UI of kalka with kalka's own program in the page.
import { StrictMode, useEffect, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { setBackend } from '../src/api'
import { App } from '../src/App'
import { Boundary } from '../src/Boundary'
import '../src/styles.css'
import { docHref } from '../src/util'
import { About } from '../src/Viewer'
import './page.css'
import { NoWebAssembly, inPage, kalka } from './kalka'

const version = import.meta.env.VITE_KALKA_VERSION ?? ''

/** The real projects among kalka's samples. */
const samples = [
  ['seastar', 'Seastar: when a shard may sleep'],
  ['healthchecks', 'Healthchecks: a ping that is late'],
  ['certmagic', 'CertMagic: renewing a certificate'],
  ['agnesse', 'Agnesse: running tests in parallel'],
]

/** onGitHub is the folder an address of this page names, to look at when
 * kalka's program is not there to say; "" when it is no such address. */
export function onGitHub(q: URLSearchParams): string {
  const repo = q.get('repo') ?? ''
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo) || /(^|\/)\.\.?($|\/)/.test(repo)) return ''
  const parts = (s: string | null) => (s ?? '').split('/').filter((p) => p && p !== '.' && p !== '..').map(encodeURIComponent)
  const path = parts(q.get('path'))
  const ref = parts(q.get('ref'))
  return ['https://github.com', repo, ...(ref.length || path.length ? ['tree', ...(ref.length ? ref : ['HEAD']), ...path] : [])].join('/')
}

function Frame({ children }: { children: ReactNode }) {
  return (
    <main className="page narrow viewer">
      <div className="viewer-head">
        <a className="brand-big" href="./">
          kalka view
        </a>
        <About version={version} />
      </div>
      {children}
    </main>
  )
}

function Start() {
  const [address, setAddress] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const open = async () => {
    setBusy(true)
    setErr('')
    try {
      location.assign((await (await kalka()).locate(address)).query)
    } catch (e) {
      setErr(said(e))
      setBusy(false)
    }
  }
  return (
    <Frame>
      <h1>Read plans on GitHub</h1>
      <p>Open a folder of a public repository that holds plans written for kalka: with their checks, their graph and their traces. Nothing is installed, and only GitHub is asked.</p>
      <form
        className="viewer-form"
        onSubmit={(e) => {
          e.preventDefault()
          if (address.trim() && !busy) void open()
        }}
      >
        <label htmlFor="address">Address on GitHub</label>
        <div className="row">
          <input id="address" type="text" inputMode="url" autoCapitalize="none" autoCorrect="off" spellCheck={false} value={address} placeholder="https://github.com/owner/name/tree/main/docs" onChange={(e) => setAddress(e.target.value)} aria-describedby={err ? 'address-error' : undefined} />
          <button type="submit" className="primary" disabled={busy || !address.trim()}>
            Open
          </button>
        </div>
        {err && (
          <div id="address-error" className="error-text small" role="alert">
            {err}
          </div>
        )}
      </form>
      <h2>Samples of real projects</h2>
      <ul>
        {samples.map(([name, title]) => (
          <li key={name}>
            <a href={`?repo=golbinski/kalka&path=samples/${name}`}>{title}</a>
          </li>
        ))}
      </ul>
    </Frame>
  )
}

/** said is an error as a sentence for the reader. */
function said(e: unknown): string {
  if (e instanceof NoWebAssembly) return 'This browser cannot run WebAssembly, which kalka needs here. Use a newer browser, or one that does not switch it off.'
  if (e instanceof TypeError || !(e instanceof Error) || / did not load$/.test(e.message)) return 'The page did not load in full. Check your connection and load it again.'
  return e.message
}

type Shown = { reading: true } | { error: string; link: string } | { opened: true }

function View({ query }: { query: URLSearchParams }) {
  const [shown, setShown] = useState<Shown>({ reading: true })
  useEffect(() => {
    let gone = false
    const look = onGitHub(query)
    const show = (s: Shown) => gone || setShown(s)
    void (async () => {
      try {
        const program = await kalka()
        const at = await program.open(location.search)
        if (at.error) return show({ error: at.error, link: at.link ?? look })
        setBackend(inPage(program))
        if (at.file && location.hash.length < 2) history.replaceState(null, '', docHref(at.file))
        show({ opened: true })
      } catch (e) {
        show({ error: said(e), link: look })
      }
    })()
    return () => {
      gone = true
    }
  }, [query])
  if ('opened' in shown) return <App viewer={{ version }} />
  if ('reading' in shown) {
    return (
      <Frame>
        <p role="status">Reading {query.get('repo')}…</p>
      </Frame>
    )
  }
  return (
    <Frame>
      <p role="alert">{shown.error}</p>
      <p>
        {shown.link && (
          <>
            <a href={shown.link} target="_blank" rel="noopener noreferrer">
              Look at it on GitHub
            </a>
            {' · '}
          </>
        )}
        <a href="./">Open another address</a>
      </p>
    </Frame>
  )
}

const query = new URLSearchParams(location.search)
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Boundary>{query.get('repo') ? <View query={query} /> : <Start />}</Boundary>
  </StrictMode>,
)
