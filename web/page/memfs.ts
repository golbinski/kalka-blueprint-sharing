// The files the page read from GitHub, kept in its memory. Go's program
// expects Node's fs where it runs and takes another one from globalThis.fs
// (wasm_exec.js); this is the part of it that reading a project folder
// needs. Nothing of it outlives the page.

type Callback<T = void> = (err: Error | null, value?: T) => void

interface File {
  data: Uint8Array
  size: number
}
interface Node {
  /** A file, or undefined for a folder. */
  file?: File
  mtimeMs: number
  ino: number
}

const O = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 0o100, O_EXCL: 0o200, O_TRUNC: 0o1000, O_APPEND: 0o2000, O_DIRECTORY: 0o200000 }

const problems: Record<string, string> = {
  ENOENT: 'no such file or directory',
  EEXIST: 'file already exists',
  ENOTDIR: 'not a directory',
  EISDIR: 'is a directory',
  ENOTEMPTY: 'directory not empty',
  EBADF: 'bad file descriptor',
  EINVAL: 'invalid argument',
  ENOSYS: 'not implemented',
}
function problem(code: string): Error {
  return Object.assign(new Error(problems[code]), { code })
}

/** clean is an absolute path without . and .. and doubled slashes. */
function clean(path: string): string {
  const out: string[] = []
  for (const p of path.split('/')) {
    if (p === '..') out.pop()
    else if (p && p !== '.') out.push(p)
  }
  return '/' + out.join('/')
}
const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'

/** memoryFS is an empty filesystem. print gets what the program writes to
 * its output, a line at a time. */
export function memoryFS(print: (line: string) => void = () => {}) {
  let made = 0
  const now = () => Date.now()
  const nodes = new Map<string, Node>([['/', { mtimeMs: now(), ino: ++made }]])
  const open = new Map<number, { node: Node; path: string; at: number; append: boolean }>()
  let next = 3
  let said = ''
  const decoder = new TextDecoder()

  const get = (path: string): Node => {
    const n = nodes.get(clean(path))
    if (!n) throw problem('ENOENT')
    return n
  }
  const handle = (fd: number) => {
    const h = open.get(fd)
    if (!h) throw problem('EBADF')
    return h
  }
  const folder = (path: string) => {
    const n = get(path)
    if (n.file) throw problem('ENOTDIR')
    return n
  }
  const within = (path: string) => [...nodes.keys()].filter((k) => k !== '/' && k.startsWith(path === '/' ? '/' : path + '/'))
  const touch = (path: string) => {
    const p = nodes.get(parent(path))
    if (p) p.mtimeMs = now()
  }
  const resize = (f: File, size: number) => {
    if (size > f.data.length) {
      const bigger = new Uint8Array(Math.max(size, 2 * f.data.length))
      bigger.set(f.data.subarray(0, f.size))
      f.data = bigger
    } else if (size < f.size) f.data.fill(0, size, f.size)
    f.size = size
  }
  const stat = (n: Node) => {
    const dir = !n.file
    const size = n.file?.size ?? 0
    return {
      dev: 1,
      ino: n.ino,
      mode: dir ? 0o40755 : 0o100644,
      nlink: 1,
      uid: 0,
      gid: 0,
      rdev: 0,
      size,
      blksize: 4096,
      blocks: Math.ceil(size / 512),
      atimeMs: n.mtimeMs,
      mtimeMs: n.mtimeMs,
      ctimeMs: n.mtimeMs,
      isDirectory: () => dir,
    }
  }
  const remove = (path: string, dir: boolean) => {
    const p = clean(path)
    const n = get(p)
    if (dir && n.file) throw problem('ENOTDIR')
    if (!dir && !n.file) throw problem('EISDIR')
    if (dir && within(p).length) throw problem('ENOTEMPTY')
    nodes.delete(p)
    touch(p)
  }

  // answer runs f and tells the callback, as every function of fs does.
  function answer<T>(cb: Callback<T>, f: () => T): void {
    let v: T
    try {
      v = f()
    } catch (e) {
      cb(e as Error)
      return
    }
    cb(null, v)
  }
  // fine is for what has no meaning here and need not fail: who owns a file,
  // what it may be used for, that it is on the disk.
  const fine = (...args: unknown[]) => (args[args.length - 1] as Callback)(null)
  const cannot = (...args: unknown[]) => (args[args.length - 1] as Callback)(problem('ENOSYS'))

  const writeSync = (_fd: number, buf: Uint8Array): number => {
    const lines = (said + decoder.decode(buf, { stream: true })).split('\n')
    said = lines.pop() ?? ''
    lines.forEach(print)
    return buf.length
  }

  return {
    constants: O,
    writeSync,
    open: (path: string, flags: number, _mode: number, cb: Callback<number>) =>
      answer(cb, () => {
        const p = clean(path)
        let n = nodes.get(p)
        if (n && flags & O.O_CREAT && flags & O.O_EXCL) throw problem('EEXIST')
        if (!n) {
          if (!(flags & O.O_CREAT)) throw problem('ENOENT')
          folder(parent(p))
          n = { file: { data: new Uint8Array(0), size: 0 }, mtimeMs: now(), ino: ++made }
          nodes.set(p, n)
          touch(p)
        }
        if (n.file && flags & O.O_DIRECTORY) throw problem('ENOTDIR')
        if (!n.file && flags & (O.O_WRONLY | O.O_RDWR)) throw problem('EISDIR')
        if (n.file && flags & O.O_TRUNC) resize(n.file, 0)
        open.set(next, { node: n, path: p, at: 0, append: !!(flags & O.O_APPEND) })
        return next++
      }),
    close: (fd: number, cb: Callback) =>
      answer(cb, () => {
        handle(fd)
        open.delete(fd)
      }),
    read: (fd: number, buf: Uint8Array, offset: number, length: number, position: number | null, cb: Callback<number>) =>
      answer(cb, () => {
        const h = handle(fd)
        const f = h.node.file
        if (!f) throw problem('EISDIR')
        const from = position ?? h.at
        const part = f.data.subarray(Math.min(from, f.size), Math.min(from + length, f.size))
        buf.set(part, offset)
        if (position === null) h.at = from + part.length
        return part.length
      }),
    write: (fd: number, buf: Uint8Array, offset: number, length: number, position: number | null, cb: Callback<number>) =>
      answer(cb, () => {
        const part = buf.subarray(offset, offset + length)
        if (fd === 1 || fd === 2) return writeSync(fd, part)
        const h = handle(fd)
        const f = h.node.file
        if (!f) throw problem('EISDIR')
        const at = position ?? (h.append ? f.size : h.at)
        if (at + length > f.size) resize(f, at + length)
        f.data.set(part, at)
        if (position === null) h.at = at + length
        h.node.mtimeMs = now()
        return length
      }),
    fstat: (fd: number, cb: Callback<ReturnType<typeof stat>>) => answer(cb, () => stat(handle(fd).node)),
    stat: (path: string, cb: Callback<ReturnType<typeof stat>>) => answer(cb, () => stat(get(path))),
    lstat: (path: string, cb: Callback<ReturnType<typeof stat>>) => answer(cb, () => stat(get(path))),
    mkdir: (path: string, _perm: number, cb: Callback) =>
      answer(cb, () => {
        const p = clean(path)
        if (nodes.has(p)) throw problem('EEXIST')
        folder(parent(p))
        nodes.set(p, { mtimeMs: now(), ino: ++made })
        touch(p)
      }),
    readdir: (path: string, cb: Callback<string[]>) =>
      answer(cb, () => {
        const p = clean(path)
        folder(p)
        const from = p === '/' ? 1 : p.length + 1
        return within(p)
          .map((k) => k.slice(from))
          .filter((k) => !k.includes('/'))
          .sort()
      }),
    rename: (from: string, to: string, cb: Callback) =>
      answer(cb, () => {
        const a = clean(from)
        const b = clean(to)
        const n = get(a)
        folder(parent(b))
        if (a === b) return
        if (b.startsWith(a + '/')) throw problem('EINVAL')
        const old = nodes.get(b)
        if (old) {
          if (!n.file && old.file) throw problem('ENOTDIR')
          remove(b, !n.file)
        }
        for (const k of [a, ...within(a)]) {
          nodes.set(b + k.slice(a.length), nodes.get(k)!)
          nodes.delete(k)
        }
        touch(a)
        touch(b)
      }),
    unlink: (path: string, cb: Callback) => answer(cb, () => remove(path, false)),
    rmdir: (path: string, cb: Callback) => answer(cb, () => remove(path, true)),
    truncate: (path: string, size: number, cb: Callback) =>
      answer(cb, () => {
        const f = get(path).file
        if (!f) throw problem('EISDIR')
        resize(f, size)
      }),
    ftruncate: (fd: number, size: number, cb: Callback) =>
      answer(cb, () => {
        const f = handle(fd).node.file
        if (!f) throw problem('EISDIR')
        resize(f, size)
      }),
    utimes: (path: string, _atime: number, mtime: number, cb: Callback) =>
      answer(cb, () => {
        get(path).mtimeMs = mtime * 1000
      }),
    fsync: fine,
    chmod: fine,
    fchmod: fine,
    chown: fine,
    fchown: fine,
    lchown: fine,
    // There are no links: asked of a file, readlink says it is none.
    readlink: (path: string, cb: Callback<string>) =>
      answer(cb, () => {
        get(path)
        throw problem('EINVAL')
      }),
    link: cannot,
    symlink: cannot,
  }
}
