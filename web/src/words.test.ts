// The app's words are the program's (testdata/language/words.json, which
// internal/blueprint/words_test.go compares with the keyword table).
import { describe, expect, it } from 'vitest'
import findings from '../../testdata/language/findings.json'
import words from '../../testdata/language/words.json'
import type { Divergence } from './api'
import page from '../../docs/guide/read-a-trace.md?raw'
import { findingText } from './traceCard'
import { attentionText, BLOCKS, CHANGE, CLASSES, KEYWORDS, READING, tally } from './words'

describe('the words of the language', () => {
  it('has every keyword and class of the program, and no other', () => {
    expect(Object.keys(KEYWORDS).sort()).toEqual([...words.keywords].sort())
    expect(Object.keys(CHANGE).sort()).toEqual([...words.change].sort())
    expect(CLASSES).toEqual(words.classes)
    expect([...BLOCKS].sort()).toEqual([...words.blocks].sort())
  })

  it('says a finding as kalka check does', () => {
    for (const c of findings) expect(findingText(c.divergence as Divergence)).toBe(c.text)
    // Every class of the files has a case; the other two depend on the reader.
    expect([...new Set(findings.map((c) => c.divergence.class)), 'unresolved', 'stale'].sort()).toEqual(Object.keys(words.classes).sort())
  })

  it('teaches a trace as the guide does', () => {
    const section = page.split('\n## Five things to start with\n')[1].split('\n## ')[0]
    const points = section.replace(/\n {3}/g, ' ').split('\n').filter((l) => /^\d\. /.test(l))
    expect(points).toEqual(READING.map((p, i) => `${i + 1}. **${p.lead}** ${p.text}`))
  })

  it('counts questions apart', () => {
    expect(attentionText(4, 1)).toBe('4 places need attention · 1 question')
    expect(attentionText(1, 0)).toBe('1 place needs attention')
    expect(attentionText(0, 2)).toBe('2 questions')
    expect(attentionText(0, 0)).toBe('')
    expect(tally(['dropped', 'partly-reached', 'merged', 'expanded'])).toEqual({ places: 2, questions: 1 })
  })
})
