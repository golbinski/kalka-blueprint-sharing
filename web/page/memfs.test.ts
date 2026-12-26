import { describe, expect, it } from 'vitest'
import { memoryFS } from './memfs'

type FS = ReturnType<typeof memoryFS>
/** run calls a function of the filesystem and answers with its value, or throws its error. */
function run(fs: FS, name: keyof FS, ...args: unknown[]): any {
  let out: [Error | null, unknown] | undefined
  ;(fs[name] as (...a: unknown[]) => void)(...args, (e: Error | null, v: unknown) => (out = [e, v]))
  if (!out) throw new Error('no answer')
  if (out[0]) throw out[0]
  return out[1]
}
const code = (f: () => unknown): string => {
  try {
    f()
  } catch (e) {
    return (e as { code: string }).code
  }
  return ''
}
const O = memoryFS().constants
const bytes = (s: string) => new TextEncoder().encode(s)
function put(fs: FS, path: string, s: string) {
  const fd = run(fs, 'open', path, O.O_WRONLY | O.O_CREAT | O.O_TRUNC, 0o644)
  expect(run(fs, 'write', fd, bytes(s), 0, bytes(s).length, null)).toBe(bytes(s).length)
  run(fs, 'close', fd)
}
function text(fs: FS, path: string): string {
  const fd = run(fs, 'open', path, O.O_RDONLY, 0)
  let out = ''
  for (;;) {
    const b = new Uint8Array(4)
    const n = run(fs, 'read', fd, b, 0, 4, null)
    if (!n) break
    out += new TextDecoder().decode(b.subarray(0, n))
  }
  run(fs, 'close', fd)
  return out
}

describe('the filesystem of the page', () => {
  it('keeps files in folders', () => {
    const fs = memoryFS()
    run(fs, 'mkdir', '/a', 0o755)
    run(fs, 'mkdir', '/a/b', 0o755)
    put(fs, '/a/one.md', 'the first plan')
    put(fs, '/a/b/../two.md', 'x')
    expect(text(fs, '/a//./one.md')).toBe('the first plan')
    expect(run(fs, 'readdir', '/a')).toEqual(['b', 'one.md', 'two.md'])
    expect(run(fs, 'readdir', '/')).toEqual(['a'])
    expect(run(fs, 'stat', '/a').isDirectory()).toBe(true)
    const st = run(fs, 'lstat', '/a/one.md')
    expect([st.isDirectory(), st.size, st.mode & 0o170000]).toEqual([false, 14, 0o100000])
    put(fs, '/a/one.md', 'new')
    expect(text(fs, '/a/one.md')).toBe('new')
  })

  it('writes at a place, at the end, and shortens', () => {
    const fs = memoryFS()
    put(fs, '/f', 'abcdef')
    const fd = run(fs, 'open', '/f', O.O_RDWR, 0)
    run(fs, 'write', fd, bytes('XY'), 0, 2, 2)
    run(fs, 'write', fd, bytes('Z'), 0, 1, null)
    expect(text(fs, '/f')).toBe('ZbXYef')
    run(fs, 'ftruncate', fd, 3)
    run(fs, 'truncate', '/f', 4)
    expect(text(fs, '/f')).toBe('ZbX\0')
    const end = run(fs, 'open', '/f', O.O_WRONLY | O.O_APPEND, 0)
    run(fs, 'write', end, bytes('!'), 0, 1, null)
    expect(run(fs, 'fstat', end).size).toBe(5)
  })

  it('renames over a file, and a folder with all in it', () => {
    const fs = memoryFS()
    put(fs, '/new', 'n')
    put(fs, '/old', 'o')
    run(fs, 'rename', '/new', '/old')
    expect(text(fs, '/old')).toBe('n')
    run(fs, 'mkdir', '/d', 0)
    put(fs, '/d/x', 'x')
    put(fs, '/dx', 'beside')
    run(fs, 'rename', '/d', '/e')
    expect(run(fs, 'readdir', '/')).toEqual(['dx', 'e', 'old'])
    expect(text(fs, '/e/x')).toBe('x')
    expect(code(() => run(fs, 'rename', '/e', '/e/in'))).toBe('EINVAL')
  })

  it('refuses with the codes Go knows', () => {
    const fs = memoryFS()
    put(fs, '/f', '')
    run(fs, 'mkdir', '/d', 0)
    put(fs, '/d/x', '')
    expect(code(() => run(fs, 'open', '/none', O.O_RDONLY, 0))).toBe('ENOENT')
    expect(code(() => put(fs, '/none/x', ''))).toBe('ENOENT')
    expect(code(() => put(fs, '/f/x', ''))).toBe('ENOTDIR')
    expect(code(() => put(fs, '/d', ''))).toBe('EISDIR')
    expect(code(() => run(fs, 'open', '/f', O.O_CREAT | O.O_EXCL, 0))).toBe('EEXIST')
    expect(code(() => run(fs, 'mkdir', '/d', 0))).toBe('EEXIST')
    expect(code(() => run(fs, 'rmdir', '/d'))).toBe('ENOTEMPTY')
    expect(code(() => run(fs, 'unlink', '/d'))).toBe('EISDIR')
    expect(code(() => run(fs, 'readdir', '/f'))).toBe('ENOTDIR')
    expect(code(() => run(fs, 'close', 99))).toBe('EBADF')
    expect(code(() => run(fs, 'readlink', '/f'))).toBe('EINVAL')
    expect(code(() => run(fs, 'symlink', '/f', '/g'))).toBe('ENOSYS')
    run(fs, 'unlink', '/d/x')
    run(fs, 'rmdir', '/d')
    expect(run(fs, 'readdir', '/')).toEqual(['f'])
  })

  it('hands on what the program prints, by line', () => {
    const lines: string[] = []
    const fs = memoryFS((l) => lines.push(l))
    run(fs, 'write', 2, bytes('one\ntw'), 0, 6, null)
    fs.writeSync(2, bytes('o\n'))
    expect(lines).toEqual(['one', 'two'])
  })
})
