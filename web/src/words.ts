// One name for one thing (spec 11.1): the keywords of the kalka language and
// the classes of divergence, as the markdown and `kalka check` write them.
// Components take the names and their help from here and invent no others.
// testdata/language/words.json holds the program's own list; the tests on
// both sides compare with it.

/** KEYWORDS are the words of the typed blocks (docs/language.md, 4), each
 * with its help in a sentence. */
export const KEYWORDS = {
  goal: 'What the document is to achieve.',
  invariant: 'What must always hold.',
  term: 'A word with one meaning here.',
  lane: 'One level of the process, the most abstract first.',
  step: 'One thing that happens, in one lane.',
  for: 'The domain that these items are for.',
  retires: 'An item of the domain that the plan takes out.',
  realizes: 'What this puts into effect: a goal, or a step in a lane above.',
  why: 'Why it holds, or why the step exists.',
  form: 'Another form of the term, such as its plural.',
  alias: 'A word people also use, and the plan should not.',
  see: 'A related term.',
  next: 'The step that follows.',
  back: 'An earlier step the flow returns to.',
  ref: 'Where the step is: in the code, or anywhere a plugin can open.',
  guards: 'An invariant this step keeps true.',
  requires: 'Must be true before this step runs.',
  ensures: 'True once this step is done.',
  ends: 'No longer true once this step is done.',
  changes: 'A glossary term this step modifies.',
  change: 'What the plan does to this step.',
  stop: 'One place on a walkthrough, with a line of the story.',
  says: 'The story at this stop.',
  shows: 'What the stop is about: a step, a goal or an invariant.',
  how: 'A sentence to read beside the code.',
  without: 'A step taken away, to show what then goes wrong.',
} as const
export type Keyword = keyof typeof KEYWORDS

/** BLOCKS are the kinds of block that the language has. */
export const BLOCKS = ['goals', 'invariants', 'glossary', 'trace', 'walkthrough'] as const

/** CHANGE is what each value of `change` says. */
export const CHANGE = {
  new: 'The plan adds this step.',
  modified: 'The plan changes this step.',
  removed: 'The plan deletes this step. It is kept where it is today, and takes no part in the differences.',
} as const

/** CLASSES are the classes of divergence (docs/trace.md, 5). */
export const CLASSES = {
  'implementation-only': 'A step below the first lane that `realizes` no step.',
  unrealized: 'A step above the last lane that no step `realizes`.',
  merged: 'One step `realizes` several steps of one lane.',
  expanded: 'One step is realized by several steps of one lane.',
  scattered: 'Another step runs between the steps that realize this one.',
  reordered: 'Two steps come in one order here, and the steps that realize them in the other.',
  skipped: 'A step `realizes` this one past a lane between them.',
  unestablished: 'A step `requires` a condition that is not true on every route to it.',
  dropped: 'A step `ensures` a condition that no step below that `realizes` it `ensures`.',
  'unguarded-change': 'A step `changes` a term that an invariant mentions, and does not name it in `guards`.',
  'partly-reached': 'A route ends without passing a step that `realizes` a goal. A question, not a fault.',
  unresolved: 'The `ref` of the step is missing or could not be opened.',
  stale: 'What the `ref` points at changed since the plan was written.',
} as const
export type DivergenceClass = keyof typeof CLASSES

/** The class that asks and finds no fault. */
export const QUESTION: DivergenceClass = 'partly-reached'

/** The class that is no finding: a lane with more detail is what it is for.
 * It is said where its step is selected, and nowhere else. */
export const QUIET: DivergenceClass = 'expanded'

/** What "used by" and "parent" stand for in the file. */
export const USED_BY = 'kalka_parent, read from the other end: the document names this domain version there.'
export const PARENT = 'What kalka_parent in the file names.'

/** plain is a text without the marks round its keywords. */
export const plain = (text: string) => text.replaceAll('`', '')

const several = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** attentionText counts what needs a person, and the questions apart. */
export function attentionText(places: number, questions: number): string {
  return [places > 0 && several(places, 'place needs', 'places need') + ' attention', questions > 0 && several(questions, 'question', 'questions')].filter(Boolean).join(' · ')
}

/** Five things that are enough to start reading a trace, as the guide has
 * them (docs/guide/read-a-trace.md), each with the keywords that the picture shows it by. */
export const READING: { lead: string; text: string; shows: ('next' | 'back' | 'realizes' | 'requires' | 'ensures' | 'finding')[] }[] = [
  { lead: 'Read the first `lane` from top to bottom.', text: 'It is the whole process in the words of the business.', shows: ['next'] },
  { lead: 'Follow `realizes` across.', text: 'It shows which steps below put a step above into effect.', shows: ['realizes'] },
  { lead: '`requires` and `ensures` are the promises between steps.', text: 'What one step requires, a step before it has to ensure.', shows: ['ensures', 'requires'] },
  { lead: '`back` is a loop.', text: 'Ask what is still true the second time round.', shows: ['back'] },
  { lead: 'Findings are questions for you.', text: 'kalka compares names. You judge whether the plan is right.', shows: ['finding'] },
]

/** What is said where there is nothing to report: never that the plan is
 * right. */
export const NO_FINDINGS = 'No findings'
export const JUDGE = 'Whether the plan is right is for you to judge.'
export const COMPARES = 'kalka compares names and follows the arrows. ' + JUDGE

/** tally counts findings, by their class. */
export function tally(classes: string[]): { places: number; questions: number } {
  const found = classes.filter((c) => c !== QUIET)
  const questions = found.filter((c) => c === QUESTION).length
  return { places: found.length - questions, questions }
}
