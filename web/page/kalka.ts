// kalka in the page: its own Go program, compiled to WebAssembly
// (tools/site/view), which reads the folder from GitHub and answers the
// requests the web UI would send to a kalka on the machine.
import type { Backend } from '../src/api'
import { memoryFS } from './memfs'

interface Program {
  /** The page's own query for an address on GitHub. */
  locate: (address: string) => Promise<{ query: string }>
  open: (query: string) => Promise<Opened>
  call: (method: string, path: string, body: string) => Promise<{ status: number; text: string }>
  events: (on: (type: string, data: string) => void) => void
}

/** Opened: the file the address names, "" for a folder; or why it could not
 * be read, with a link to look at. */
export interface Opened {
  file?: string
  error?: string
  link?: string
}

interface GoRuntime {
  importObject: WebAssembly.Imports
  run: (i: WebAssembly.Instance) => Promise<void>
}
declare global {
  var Go: new () => GoRuntime
  var kalkaReady: ((p: Program) => void) | undefined
}

/** NoWebAssembly: the browser cannot run the program. */
export class NoWebAssembly extends Error {}

const here = (file: string) => import.meta.env.BASE_URL + file

function script(src: string): Promise<void> {
  return new Promise((done, failed) => {
    const s = document.createElement('script')
    s.src = src
    s.onload = () => done()
    s.onerror = () => failed(new Error(src + ' did not load'))
    document.head.append(s)
  })
}

let stopped = false
let program: Promise<Program> | undefined

/** kalka starts the program, once. A start that failed can be tried again. */
export function kalka(): Promise<Program> {
  program ??= load().catch((e) => {
    program = undefined
    throw e
  })
  return program
}

async function load(): Promise<Program> {
  if (typeof WebAssembly !== 'object' || typeof DecompressionStream !== 'function') throw new NoWebAssembly()
  // Go's files: its glue takes this filesystem, and has none of its own.
  ;(globalThis as { fs?: unknown }).fs = memoryFS((line) => console.log(line))
  const [bytes] = await Promise.all([unpacked(), script(here('wasm_exec.js'))])
  const go = new Go()
  let instance: WebAssembly.Instance
  try {
    instance = (await WebAssembly.instantiate(bytes, go.importObject)).instance
  } catch {
    throw new NoWebAssembly()
  }
  return new Promise((ready, failed) => {
    globalThis.kalkaReady = ready
    go.run(instance).then(() => {
      stopped = true
      failed(new Error('kalka stopped'))
    }, failed)
  })
}

// The program is packed at build time: no server has to do it.
async function unpacked(): Promise<ArrayBuffer> {
  const r = await fetch(here('kalka.wasm.gz'))
  if (!r.ok || !r.body) throw new Error('kalka.wasm.gz did not load')
  const bytes = await r.arrayBuffer()
  const head = new Uint8Array(bytes, 0, 2)
  // Some servers unpack a .gz on the way.
  if (head[0] !== 0x1f || head[1] !== 0x8b) return bytes
  return new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()
}

/** inPage answers the web UI from the program. */
export function inPage(p: Program): Backend {
  const listening = new Set<(type: string, data: string) => void>()
  p.events((type, data) => listening.forEach((on) => on(type, data)))
  return {
    send: (method, path, body) =>
      stopped ? Promise.resolve({ status: 500, text: 'kalka stopped in this page. Load the page again.' }) : p.call(method, path, body ?? ''),
    events: (on) => {
      // One function a subscription, so that ending one leaves the others.
      const mine = (type: string, data: string) => on(type, data)
      listening.add(mine)
      return () => listening.delete(mine)
    },
  }
}
