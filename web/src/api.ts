// Client for the daemon's local API (spec 13). The browser holds the token
// as an HttpOnly cookie, so requests only need same-origin credentials.
// The interfaces repeat Go types by hand; internal/daemon/api_types_test.go
// names the type of each and compares the fields. Keep one field a line.

export interface Status {
  setup?: boolean
  defaults?: { folder: string; rendezvous: string }
  email: string
  /** The key id this node registers (spec 9.2). */
  peer_id: string
  fingerprint?: string
  rendezvous: string
  folder: string
  online: boolean
  paused?: boolean
  error?: string
  notice?: string
  /** Set when the page shows a project folder, read only (spec 14.1). */
  project?: Project
}

/** A project folder (spec 14.1): documents kept with the code, read here
 * and reviewed in the repository. */
export interface Project {
  name: string
  dir: string
  /** The kalka the project was opened from, for the way back. */
  home?: string
  /** Where the folder was read from, when that is GitHub. */
  source?: ProjectSource
}

/** A folder of a repository on GitHub. */
export interface ProjectSource {
  repo: string
  path?: string
  /** The full commit the files were read at. */
  commit: string
  /** The folder at that commit, on GitHub. */
  url: string
  /** The files that were left out, each with the reason. */
  left?: string[]
  /** GitHub did not list all of the folder. */
  truncated?: boolean
}

/** A project folder the switcher remembers. */
export interface ProjectEntry {
  dir: string
  name: string
  missing?: boolean
}

/** ?team= of a list (spec 13): '' is everything, 'personal' is Personal. */
export function scope(team: string): string {
  return team ? '?team=' + encodeURIComponent(team) : ''
}

// Summary is the one-line state (spec 22.1).
export interface Summary {
  online: boolean
  paused: boolean
  error?: string
  peers_online: number
  peers_known: number
  last_sync?: string
  /** What waits for the user over every team (spec 11.3). */
  waiting: WaitingSummary
  /** Joins in progress and queued pushes: not waiting items. */
  joins: number
  pushes: number
  shell?: 'desktop'
}

export interface WaitingSummary {
  total: number
  /** The oldest item; target is its team's waiting list. */
  oldest?: { team: string; at: string; target: string }
  teams: { team: string; name: string; count: number }[]
}

// WaitingItem is one waiting item (spec 11.3).
export interface WaitingItem {
  kind: 'transfer' | 'handed' | 'disputed' | 'owner-gone' | 'proposal' | 'founding'
  team: string
  team_name: string
  at: string
  /** The page route: the document, or the team's waiting list. */
  target: string
  title: string
  path?: string
  kalka_id?: string
  transfer?: string
  /** A proposal, or a request to found a subdomain: its entry. */
  proposal?: string
  by?: string
  /** A dispute: the members whose releases compete. */
  candidates?: string[]
  /** A transfer: copy or move, and the team it comes from. */
  mode?: 'copy' | 'move'
  from?: string
  message: string
}

/** A team blueprint with comments the user has not seen (GET /api/unread). */
export interface Unread {
  path: string
  rel: string
  kalka_id: string
  title: string
  team: string
  owner?: string
  mine?: boolean
  comments: number
  deviations: number
  /** Approvals by the owner (spec 6.18). */
  approvals?: number
  authors: string[]
  /** Someone else's blueprint that arrived and was never opened here. */
  never?: boolean
  since?: string
}

// Settings are the daemon's own settings (spec 22.2).
export interface Settings {
  paused?: boolean
  notifications?: boolean
  keep_running_on_close?: boolean
  auto_update?: boolean
  /** Released versions as one zip per document (default) or plain files (spec 6.19). */
  snapshot_zip?: boolean
  start_at_login?: boolean
  start_at_login_available?: boolean
  start_at_login_error?: string
}

/** The update state (GET /api/update, spec 24). */
export interface UpdateStatus {
  current: string
  checks: boolean
  latest?: string
  state: 'none' | 'available' | 'downloading' | 'ready' | 'error'
  compatible: boolean
  notes_url?: string
  can_install: boolean
  checked_at?: string
  error?: string
}

// Notice is a notification the daemon decided on (spec 22.4).
export interface Notice {
  kind: string
  title: string
  message: string
  path?: string
  team?: string
}

export interface BlueprintInfo {
  path: string
  rel: string
  kalka_id?: string
  title?: string
  owner?: string
  rev?: string
  entries: number
  errors: number
  parse_error?: string
  duplicate?: boolean
  modified: string
  /** Comments and deviations by others not seen yet. */
  new?: number
  /** The newest entry's time, or the file's. */
  activity?: string
  /** The team's released version, and whether this copy has edits not released. */
  version?: number
  unreleased?: boolean
  /** A domain document's valid domain name (spec 6.12). */
  domain?: string
  /** kalka_kind is seed (spec 6.11). */
  seed?: boolean
  /** The kalka_id of the parent plan node. */
  parent?: string
  /** How many trace blocks it has. */
  traces?: number
  /** The kalka_issue it names, such as jira:DEV-123 (spec 10.5). */
  issue?: string
  /** Archived: lists hide it unless asked to show archived ones. */
  archived?: boolean
  /** A team document's approval state (spec 6.18), and the version approved. */
  approval?: Approval['state']
  approved_version?: number
}

/** What a tracker says about an issue, through the reader's plugin (spec 10.5). */
export interface IssueMeta {
  issue: string
  ok: boolean
  error?: string
  title?: string
  url?: string
  type?: string
  status?: { name: string; category: 'todo' | 'in_progress' | 'done' }
  assignee?: string
  labels?: string[]
  sprint?: string
  /** Nearest first. */
  parents?: { issue: string; title?: string; type?: string; url?: string }[]
  updated?: string
}

export interface IssueCaps {
  meta?: boolean
  hierarchy?: boolean
  fields?: string[]
  export?: { attachment?: boolean; comment?: boolean }
}

/** A blueprint's issue as the reader knows it. */
export interface IssueView {
  issue: string
  scheme: string
  payload: string
  caps?: IssueCaps
  meta?: IssueMeta
  as_of?: string
  stale?: boolean
  pending?: boolean
  error?: string
}

/** GET /api/issues: what the installed plugins allow, and the scope's issues. */
export interface IssuesView {
  caps: { meta: boolean; hierarchy: boolean; export: boolean }
  issues: Record<string, IssueView>
}

export interface Exported {
  issue: string
  version: number
  url?: string
  attachment_id?: string
  comment_id?: string
}

/** A team document's approval state (spec 6.18), computed from its review log. */
export interface Approval {
  state: 'draft' | 'approved' | 'changed'
  /** The approved version, for approved and changed. */
  version?: number
  /** The approved entry that applies. */
  entry?: string
}

export interface ApproveResult {
  path: string
  team?: string
  version: number
  /** Unreleased edits were released first. */
  released: boolean
  /** False when nothing was appended: approved already. */
  changed: boolean
  entry?: string
  state: string
  /** What approving proposed to each domain its for blocks name (spec 6.21). */
  proposed?: ProposeLine[]
}

/** What became of one for node of a blueprint: its proposal, or why there is none. */
export interface ProposeLine {
  node: string
  domain?: string
  proposal?: string
  items?: number
  re?: string
  skipped?: string
  up_to_date?: boolean
}

export interface ExportState {
  can: boolean
  why?: string
  version?: number
  /** The approval state of what is exported, in words. */
  approval?: string
  last?: Exported
  last_at?: string
  last_by?: string
}

export interface ExportResult {
  path: string
  issue: string
  version: number
  url?: string
  updated?: boolean
  approved?: boolean
  approval?: string
}

export interface Heading {
  level: number
  text: string
  slug: string
  line: number
  nested?: boolean
}

export interface Section {
  heading?: Heading
  slugs: string[]
  markdown: string
  line: number
}

export interface Entry {
  id: string
  kind: string
  author: string
  timestamp: string
  anchor: string
  section?: string
  node?: string
  rev: string
  reply_to?: string
  // ext are header fields a later kalka added, as written.
  ext?: string[]
  body: string
  outdated?: boolean
  orphaned?: boolean
  valid: boolean
  /** Signature state (spec 6.5). */
  sig?: 'unsigned' | 'invalid' | 'unknown' | 'verified' | 'attested'
  budded_seed?: string
  budded_title?: string
  budded_rel?: string
  unparsed?: string
  /** For a published document: signed by a member, a removed member, or only in this file (spec 11.1). */
  team_state?: 'member' | 'removed-member' | 'local-only' | 'attested'
  /** The domain version whose release took this comment up (spec 6.12). */
  incorporated_in?: number
  /** A release entry as the daemon read it (spec 20.4). */
  release?: { version: number; plan: string; owner: string; deleted?: boolean; incorporates?: number; note?: string }
  /** An exported entry as the daemon read it (spec 10.5). */
  exported?: Exported
  /** An approved entry as the daemon read it (spec 6.18); ignored says why it does not count. */
  approved?: { version: number; note?: string; ignored?: string }
  /** A proposal and its answer, as the daemon read them (spec 6.21). */
  proposal?: ProposalView['proposal'] & { source_rel?: string; source_title?: string }
  decision?: NonNullable<ProposalView['decision']>
}

/** What a diagnostic asks of the reader (spec 6.17): blocking refuses
 * publishing, an error asks first, a warning is most likely a mistake,
 * unchecked says a rule could not run, a note is a fact, not a problem. */
export type Severity = 'blocking' | 'error' | 'warning' | 'unchecked' | 'note'

/** A diagnostic (spec 6.17), as kalka check reports it. */
export interface Problem {
  /** The rule's name, and its id. */
  rule: string
  id: string
  severity: Severity
  line?: number
  column?: number
  end_line?: number
  end_column?: number
  message: string
  node?: string
  fix?: { text: string; line: number; column: number; end_line: number; end_column: number }
}

/** A rule of the registry (spec 6.17). */
export interface Rule {
  name: string
  id: string
  severity: Severity
  meaning: string
  why: string
  wrong?: string
  right?: string
}

export type Role = 'owner' | 'reviewer' | 'local' | 'reader'

export interface TraceEdge {
  to: string
  label?: string
}

export interface TraceNode {
  id: string
  lane: string
  text: string
  next?: TraceEdge[]
  back?: TraceEdge[]
  realizes?: string[]
  ref?: string
  why?: string
  change?: 'new' | 'modified' | 'removed'
  /** Invariants the step keeps true: an id, parent#<id> or <domain>#<id> (spec 6.15). */
  guards?: string[]
  /** Goals of the document a step of the first lane realizes (spec 6.18). */
  goals?: string[]
  /** Conditions that must hold before the step runs, that hold once it is done, and that no longer do. */
  requires?: string[]
  ensures?: string[]
  ends?: string[]
  /** Glossary words the step modifies, possibly qualified: library.reservations#hold. */
  changes?: string[]
  line: number
}

/** One entry of a domain glossary (spec 6.16). */
export interface Term {
  term: string
  definition: string
  aliases?: string[]
  forms?: string[]
  /** In a blueprint: the domain node a for block changes with it. */
  for?: string
  see?: string[]
  line: number
  /** The domain node that defines it, in a glossary put together from a domain path: its name, or <team>/<name> where two teams share it. */
  domain?: string
  /** Invariants on the path whose statements mention it, named as the document names them: a domain's, a plan's above (parent#), its own. changed: the plan's text of a domain's. */
  rules?: { ref: string; statement: string; changed?: boolean }[]
}

/** The glossary a document is linked against. */
export interface Glossary {
  /** The domain version, such as parcels/delivery@v3; absent for a blueprint's own. */
  ref?: string
  state: 'held' | 'not-kept' | 'none'
  terms: Term[]
  /** The terms are the document's own blocks: a domain document's, or a blueprint's that names no domain. */
  own?: boolean
}

/** A step that guards an invariant. One of another plan says where that plan
 * is: doc and what follows are set for it alone. */
export interface Guard {
  trace: number
  node: string
  section?: string
  /** The plan removes the step, so it guards nothing in the end. */
  removed?: boolean
  text?: string
  doc?: string
  kalka_id?: string
  title?: string
  /** The trace, where the plan has several: trace 2 (Returns). */
  in?: string
  /** The version of the domain that plan reads, when it is not this one. */
  pinned?: string
}

/** One row of the invariants matrix (spec 6.15, 12.4). */
export interface InvariantRow {
  /** The id, or <domain>#<id> for a domain invariant. */
  ref: string
  id: string
  domain?: string
  statement?: string
  why?: string
  /** In a blueprint: local (the plan's own), or new to / changing the domain node `for` names. */
  kind?: 'local' | 'new' | 'changed'
  for?: string
  /** For a changed one: the text the domain has, and the names it has there, which guards may use. */
  was?: string
  also?: string[]
  /** The title of the plan node above that changes a domain invariant. */
  by?: string
  /** The heading it is under; its comment anchor is section#id. */
  section?: string
  line: number
  resolved: boolean
  /** The document's own steps, then those of the other plans held. */
  guarded_by: Guard[]
  gaps: 'unguarded'[]
}

/** One check of kalka doctor (spec 12.5). */
export interface DoctorResult {
  check: string
  state: 'ok' | 'warn' | 'fail' | 'skip'
  detail: string
  fix?: string
}

export interface DoctorReport {
  results: DoctorResult[]
  summary: { ok: number; warn: number; fail: number }
}

/** A held blueprint a domain release would concern. */
export interface Affected {
  path: string
  title: string
  problems: Problem[]
}

export type DivClass =
  | 'implementation-only'
  | 'unrealized'
  | 'merged'
  | 'expanded'
  | 'scattered'
  | 'reordered'
  | 'skipped'
  | 'unresolved'
  | 'stale'
  | 'unestablished'
  | 'dropped'
  | 'unguarded-change'
  | 'partly-reached'

/** A step on a route, and the keyword of the edge that leads to it. */
export interface RouteStep {
  step: string
  by?: 'next' | 'back'
}

export interface Divergence {
  class: DivClass
  node: string
  nodes?: string[]
  lane?: string
  detail?: string
  /** What a contract class is about: conditions, the goal, or the invariant then the terms changed. */
  names?: string[]
  /** What the invariant of an unguarded change says. */
  statement?: string
  /** Where unestablished and partly-reached happen: one route, as an example. */
  route?: RouteStep[]
}

/** A fact a trace block's steps name in requires, ensures and ends; node is the first step that names it. */
export interface Condition {
  name: string
  text?: string
  /** The line that gives the text: its step and keyword. */
  text_node?: string
  text_by?: string
  node: string
  line: number
}

/** What one lane takes from outside: conditions it needs and never establishes. */
export interface Assumption {
  lane: string
  conditions: string[]
}

// TraceProblem is an error or a warning of a trace block, by its rule.
export interface TraceProblem {
  rule: string
  id: string
  node?: string
  line: number
  message: string
}

export interface Trace {
  index: number
  line: number
  section?: string
  title?: string
  nested?: boolean
  source: string
  lanes?: string[]
  nodes?: TraceNode[]
  errors?: TraceProblem[]
  warnings?: TraceProblem[]
  /** Facts worth a look that are not mistakes (condition-without-text). */
  notes?: TraceProblem[]
  conditions?: Condition[]
  assumes?: Assumption[]
  divergences: Divergence[]
  // graph is how many of divergences come from the graph alone.
  graph: number
}

/** A walkthrough with what its stops name resolved (spec 6.23). */
export interface Walkthrough {
  index: number
  line: number
  section?: string
  title?: string
  stops: Stop[]
  /** The steps of the lane it tells, by the step of the first lane they realize. */
  picture?: PictureGroup[]
  /** The steps of the picture that no walkthrough of the document tells. */
  not_told?: StepName[]
}

export interface Stop {
  id: string
  text: string
  line: number
  says?: string
  how?: string
  shows: Shown[]
  /** The steps it takes away, and what the trace then has. */
  without?: Shown[]
  finds?: StopFind[]
}

export interface Shown {
  ref: string
  /** Absent for a reference that names nothing known here. */
  kind?: 'step' | 'goal' | 'invariant'
  id: string
  text?: string
  trace?: number
  /** The steps below that realize it, and the steps of the picture it tells. */
  realized?: string[]
  tells?: string[]
  section?: string
  from?: string
}

export interface StopFind {
  name: string
  item: string
  text: string
  meaning: string
}

export interface PictureGroup {
  trace: number
  id?: string
  text?: string
  steps: StepName[]
}

export interface StepName {
  id: string
  text: string
}

export interface RefView {
  ref: string
  scheme?: string
  payload?: string
  plugin?: string
  /** kalka reads it itself; plugin then says where. */
  direct?: boolean
  pending?: boolean
  ok: boolean
  error?: string
  title?: string
  url?: string
  status?: string
  /** before and after are a few lines around the text. */
  snippet?: { lang?: string; start_line?: number; text: string; before?: string; after?: string }
  warnings?: { text: string }[]
}

export interface Doc {
  path: string
  rel: string
  kalka_id?: string
  title: string
  owner?: string
  role: Role
  self: string
  rev: string
  frontmatter?: string
  sections: Section[]
  headings: Heading[]
  entries: Entry[]
  log_lead?: string
  /** Diagnostics (spec 6.17). */
  problems: Problem[]
  invariants: InvariantRow[]
  glossary: Glossary
  /** The terms its own glossary blocks define, by line. */
  block_terms?: Term[]
  duplicate?: boolean
  /** "personal" or the name of the team whose folder holds the file. */
  scope: string
  mismatch?: string
  /** blueprint, seed or domain. */
  kind: string
  /** The kalka_ keys as the file holds them (spec 6.20). */
  keys: Record<string, string>
  /** kalka_ keys changed by hand since the release: a release refuses them. */
  key_edits?: string[]
  traces: Trace[]
  walkthroughs?: Walkthrough[]
  refs: Record<string, RefView>
  seed?: { parent?: string; parent_rel?: string; parent_title?: string }
  team?: TeamDocState
  domain?: DomainInfo
  domain_refs?: DomainRefView[]
  /** A document that came by a copy or a move, or is being moved away (spec 20.7). */
  transfer?: TransferInfo
  /** The issue kalka_issue names, and whether you can export to it (spec 10.5). */
  issue?: IssueView
  export?: ExportState
  /** When it was archived. */
  archived?: string
  /** A team document's approval state (spec 6.18). */
  approval?: Approval
  /** The document's place in the plan graph (spec 6.18); absent outside it. */
  plan?: PlanView
  /** kalka_issue's key, such as DEV-123, shown in the title. */
  issue_key?: string
  /** Requests to found a subdomain that this document's log carries (spec 6.21). */
  foundings?: (ProposalView & { can_answer?: boolean })[]
  /** An approved blueprint of yours: what its domains were not asked yet, or could not be. */
  unproposed?: ProposeLine[]
  /** The reader's lines about teams on its paths (spec 19.8). */
  gaps?: string[]
}

/** A plan node on the way to a document, or one of its children. */
export interface Crumb {
  kalka_id: string
  rel?: string
  title: string
  issue?: string
}

/** Goals are unclaimed or claimed (spec 6.18). */
export type GoalState = 'unclaimed' | 'claimed'

/** A goal in the goal tree, with what claims it: goals, or trace steps of
 * the first lane. */
export interface GoalNode {
  kind: 'goal' | 'step'
  id: string
  text: string
  state?: GoalState
  /** Its document's kalka_id, or file:<path> for one without. */
  doc?: string
  title?: string
  issue?: string
  own?: boolean
  section?: string
  line?: number
  realizes?: string[]
  /** The trace of a step. */
  trace?: number
  claimants?: GoalNode[]
  /** The goal is in the tree before, and its claimants are listed there. */
  repeat?: boolean
}

export interface PlanView {
  /** Children that moved to teams not held here. */
  moved?: { team: string; count: number }[]
  path: Crumb[]
  missing?: string
  cycle?: boolean
  goals: GoalNode[]
  children: Crumb[]
}

/** A card or an item of the graph canvas (spec 6.18, 11.1; kalka graph). */
export interface GraphNode {
  id: string
  kind: 'domain' | 'plan' | 'goal' | 'invariant' | 'term' | 'step'
  /** The card an item belongs to; absent for a card. */
  card?: string
  band?: 'domain' | 'plan'
  kalka_id?: string
  rel?: string
  /** A kept domain version: open it with ?v=. */
  kept?: boolean
  /** Where it is held: personal, or a team's name. */
  scope?: string
  title?: string
  issue?: string
  owner?: string
  domain?: string
  version?: number
  /** A team document's approval state, as kalka graph computes it. */
  approval?: Approval
  focus?: boolean
  child?: boolean
  placeholder?: boolean
  errors?: number
  warnings?: number
  prose?: number
  general?: number
  orphaned?: number
  item?: string
  text?: string
  state?: string
  anchor?: string
  threads?: number
  trace?: number
  lane?: string
  ref?: string
  lanes?: string[]
  divergences?: Divergence[]
  /** An invariant's guarding steps of plans the graph does not draw. */
  guarded_by?: Guard[]
  markers?: string[]
  open?: number
  new?: number
}

export interface GraphEdge {
  from: string
  to: string
  kind: 'parent' | 'domain-parent' | 'pin' | 'realizes' | 'step-realizes' | 'guards'
  label?: string
  dashed?: boolean
  marker?: string
}

export interface OpenItem {
  node: string
  card: string
  kind: string
  text: string
}

/** The lens around a document, as the graph canvas draws it. */
export interface Graph {
  focus: string
  title: string
  nodes: GraphNode[]
  edges: GraphEdge[]
  open: OpenItem[]
  alone?: boolean
}

/** The context of a document for an agent (kalka context): focused, or
 * with full every goal, invariant and term on the paths (--full). */
export interface AgentContextResult {
  context: unknown
  markdown: string
}

export interface TransferInfo {
  mode?: 'copy' | 'move'
  /** <team>/<kalka_id> of the source. */
  from?: string
  /** Who offered it and who accepted it: the two who attest its history. */
  actor?: string
  by?: string
  moving_to?: string
}

/** A pending or decided transfer into a team (spec 20.7). */
export interface TransferView {
  id: string
  team: string
  mode: 'copy' | 'move'
  from: string
  title: string
  actor: string
  at: string
  status: 'pending' | 'accepted' | 'withdrawn'
  mine?: boolean
  can_decide?: boolean
  owner?: string
  path?: string
  /** The attested entries the offer brings. */
  entries: number
}

/** The version line of Settings (GET /api/about). */
export interface About {
  version: string
  wire_protocol: number
  plugin_protocol: number
}

/** A tool that agents run in, as kalka finds it (GET /api/agents). */
export interface AgentTool {
  id: string
  name: string
  state: 'not-found' | 'not-connected' | 'connected' | 'unknown'
  problem?: string
  /** The commands kalka runs, as a person types them. */
  connect: string[]
  disconnect: string[]
}
export interface Agents {
  tools: AgentTool[]
  folder: string
  folder_version?: string
  check_after_edit: boolean
  on_path: boolean
  problem?: string
  fix?: string
}

/** A domain document in the document view (spec 6.12). */
export interface DomainInfo {
  name: string
  team: string
  version: number
  versions: number[]
  viewing?: number
  owner?: string
  /** The parent version the node pins, such as team-lending/library@v2. */
  parent?: string
  /** The newest version of the parent held here: newer than the pin is "newer parent". */
  parent_latest?: number
  parent_rel?: string
  /** Subdomains held here. */
  children?: string[]
  /** The blueprints held here that pin this domain, by title. */
  used_by?: Crumb[]
  /** Proposals filed on this domain, oldest first (spec 6.21). */
  proposals?: ProposalView[]
  can_propose?: boolean
  can_adopt?: boolean
}

/** One item a proposal carries: new, a change of a domain item, or its retirement. */
export interface ProposalItem {
  kind: 'invariant' | 'term'
  name: string
  case: 'new' | 'change' | 'retire'
  base?: number
  hash: string
  text: string
}

export interface DecisionItem {
  name: string
  adopted: boolean
  as?: string
  reason?: string
}

/** A proposal on a domain and what became of it (spec 6.21). */
export interface ProposalView {
  id: string
  author: string
  at: string
  proposal: {
    target: string
    direct?: boolean
    source_team?: string
    source_id?: string
    source_version?: number
    re?: string
    /** A request to found target (<team>/<domain>), extending this parent version. */
    found?: string
    items: ProposalItem[]
  }
  decision?: { re: string; on?: number; founded?: string; items: DecisionItem[] }
  decided_by?: string
  decision_id?: string
  /** The domain release that carries the adopted items. */
  stamped?: number
  superseded?: string
  outcome: '' | 'accepted' | 'partial' | 'declined' | 'founded'
  open: boolean
  source_rel?: string
  source_title?: string
}

/** An approved blueprint with items for a domain that were not proposed. */
export interface AdoptSource {
  kalka_id: string
  rel: string
  title: string
  version: number
  items: ProposalItem[]
}
export interface AdoptResult {
  path: string
  decision: string
  outcome: string
  adopted: Record<string, string>
  declined: string[]
  stale?: string[]
}
/** One domain a blueprint names in kalka_parent (spec 6.12). */
export interface DomainRefView {
  ref: string
  team: string
  domain: string
  version: number
  latest?: number
  rel?: string
  held: boolean
  missing?: boolean
  ambiguous?: boolean
}
export interface DomainRow {
  team: string
  domain: string
  title: string
  path: string
  rel: string
  version: number
  owner?: string
  you?: boolean
  unreleased?: boolean
  open: number
  versions: number[]
  /** The parent node, <team>/<domain> (spec 6.21). */
  extends?: string
}

/** A team's dependencies (spec 19.8). */
export interface TeamDep {
  team: string
  held: boolean
  direct: boolean
  via?: string[]
  missing?: string[]
}

export interface DepsView {
  team: string
  depends_on: TeamDep[]
  dependents: TeamDep[]
  cycles?: string[][]
  lines: { text: string; team?: string; invite?: string[] }[]
}

/** What the document view shows about a published document (spec 11.1, 19.5). */
export interface TeamDocState {
  team: string
  held: boolean
  version: number
  releaser?: string
  can_act?: boolean
  unreleased?: boolean
  disputed?: boolean
  reassigned_to?: string
  owner_not_member?: boolean
  local_only?: number
  void_releases?: number
  /** The latest version's text has not arrived here; the file shows another. */
  text_missing?: boolean
  /** You are a team owner: you may reassign, or take the document over (spec 7.4). */
  team_owner?: boolean
  domain?: string
  /** Another published document of the team claims the same domain. */
  domain_clash?: string
}
export interface ReassignResult {
  path: string
  team: string
  from: string
  owner: string
  after: number
  version?: number
  /** Set when no other member was reached before signing. */
  warning?: string
}
/** What Publish to team asks of a Personal document (spec 6.20). */
export interface PublishAs {
  kind?: 'blueprint' | 'domain'
  name?: string
  parents?: string[]
}

/** A change of kalka_ keys (spec 6.20); a field left out is kept. */
export interface MetaChange {
  parents?: string[]
  set_parent?: boolean
  issue?: string
}

export interface MetaResult {
  path: string
  /** The release carrying the change; absent in Personal. */
  version?: number
  keys: string[]
}

export interface PublishResult {
  path: string
  team: string
  version: number
  local_only: number
}
export interface Refusal {
  kalka_id: string
  title?: string
  from: string
  reason: string
  at: string
}
export interface ReplicationStatus {
  last_round?: string
  reached: string[]
  tried: number
  error?: string
  refused: Refusal[]
  received: number
}

export interface SeedRow {
  rel: string
  kalka_id: string
  title: string
  owner: string
  mine: boolean
  parent?: string
  parent_rel?: string
  parent_title?: string
  created?: string
  active?: string
  archived?: boolean
}

export interface BudResult {
  seed: string
  seed_id: string
  /** The parent, relative to the folder: the retry of the backlink names it. */
  parent: string
  entry?: string
  backlink_error?: string
}

export class ApiError extends Error {
  status: number
  kind?: string
  /** Messages per field of a plugin's settings (plugin-value, plugin-rejected). */
  fields?: Record<string, string>
  constructor(message: string, status: number, kind?: string, fields?: Record<string, string>) {
    super(message)
    this.status = status
    this.kind = kind
    this.fields = fields
  }
}

/** Backend is where the page sends its requests, and what tells it that
 * something changed. */
export interface Backend {
  /** body is JSON. A backend that cannot be reached throws. */
  send: (method: string, path: string, body?: string) => Promise<{ status: number; text: string }>
  /** Calls on with each event's type and its data as JSON, and onState when
   * the connection opens or is lost. The result ends it. */
  events: (on: (type: string, data: string) => void, onState: (open: boolean) => void) => () => void
}

const busTypes = ['folder', 'status', 'refs', 'issues', 'plugins', 'teams', 'waiting', 'notice', 'settings'] as const
export type BusType = (typeof busTypes)[number]

// The kalka that served the page.
const served: Backend = {
  send: async (method, path, body) => {
    const r = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body,
    })
    return { status: r.status, text: (await r.text()) || (r.ok ? '' : r.statusText) }
  },
  // EventSource reconnects by itself after a restart of the daemon.
  events: (on, onState) => {
    const es = new EventSource('/api/events')
    for (const t of busTypes) es.addEventListener(t, (ev) => on(t, (ev as MessageEvent).data))
    es.onopen = () => onState(true)
    es.onerror = () => onState(false)
    return () => es.close()
  },
}

let backend = served

/** setBackend is for the page that has kalka in it (web/page). */
export function setBackend(b: Backend) {
  backend = b
}

async function ask(method: string, path: string, body?: unknown): Promise<string> {
  let r: { status: number; text: string }
  try {
    r = await backend.send(method, path, body === undefined ? undefined : JSON.stringify(body))
  } catch {
    throw new ApiError('kalka is not reachable. Is it still running?', 0, 'down')
  }
  if (r.status >= 200 && r.status < 300) return r.text
  const e = parsed(r.text) as { error?: string; kind?: string; fields?: Record<string, string> } | undefined
  throw new ApiError(e?.error ?? r.text, r.status, e?.kind, e?.fields)
}

function parsed(text: string): unknown {
  try {
    return text ? JSON.parse(text) : undefined
  } catch {
    return undefined
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  return parsed(await ask(method, path, body)) as T
}

const enc = encodeURIComponent

/** GET /api/agents/guide downloads the agent guide. */
export const guideURL = '/api/agents/guide'

// openExternal asks the daemon to open an http(s) address in the system
// browser (the desktop window, spec 22).
export function openExternal(url: string): Promise<object> {
  return call<object>('POST', '/api/open-external', { url })
}

// Teams (spec 19).
export interface TeamMember {
  email: string
  owner?: boolean
  fingerprint: string
  since?: string
  you?: boolean
  /** What this kalka last saw of the member (spec 9.3); absent for you. */
  presence?: 'online' | 'offline' | 'unknown'
  /** When this kalka last found the member online, since it started. */
  last_seen?: string
}
export interface TeamInvite {
  id: string
  email: string
  expires: string
  state: 'open' | 'used' | 'expired' | 'canceled'
  used_at?: string
  /** Only while open: the invite can be passed on again. */
  token?: string
  link?: string
}
export interface TeamHistory {
  hash: string
  at: string
  signer: string
  op: string
  text: string
  effective: boolean
  reason?: string
}
export interface Team {
  team: string
  name: string
  dir: string
  log: string
  me: 'owner' | 'member' | 'none'
  error?: string
  /** After a removal or demotion: no other member was reached first. */
  warning?: string
  /** The team's waiting items (spec 11.3). */
  waiting: number
  members: TeamMember[]
  owners: string[]
  invites: TeamInvite[]
  history: TeamHistory[]
  bad_lines?: { line: number; error: string }[]
  rejected?: number
  pending?: number
  replication?: ReplicationStatus
  published: number
  deleted: { kalka_id: string; title: string; version: number; by: string }[]
  /** Files whose location and team: disagree: listed, never replicated (spec 14). */
  not_shared: { rel: string; title: string; kalka_id?: string; reason: string }[]
}
export interface InviteResult {
  token: string
  /** kalka://join/<token> */
  link: string
  id: string
  team: string
  name: string
  email: string
  expires: string
}
export interface Join {
  id: string
  team: string
  name: string
  owner?: string
  created: string
  expires: string
  state: 'pending' | 'joined' | 'failed'
  detail?: string
  /** The error kind of a failed join. */
  kind?: string
  tries: number
  last_try?: string
  inviter?: string
}
/** What the join screen shows (spec 11.1, 19.7). The team name and the
 * inviter are claims until the join completes: render them as text. */
export interface JoinPreview {
  token: string
  team: string
  name: string
  inviter: string
  email: string
  expires: string
  rendezvous: string
  /** What stops the join; absent when Join can go ahead. */
  problem?: 'invite-email' | 'invite-expired' | 'already-member' | 'own-invite' | 'rendezvous-mismatch'
  message?: string
  joining?: Join
}
export interface Reassigned {
  kalka_id: string
  title: string
  path: string
  after: number
  /** Set for a domain document: the domain moves with the document. */
  domain?: string
}

export const api = {
  summary: () => call<Summary>('GET', '/api/summary'),
  settings: () => call<Settings>('GET', '/api/settings'),
  applySettings: (s: Settings) => call<Settings>('PUT', '/api/settings', s),
  update: () => call<UpdateStatus>('GET', '/api/update'),
  checkUpdate: () => call<UpdateStatus>('POST', '/api/update/check', {}),
  installUpdate: () => call<object>('POST', '/api/update/install', {}),
  setPaused: (paused: boolean) => call<Settings>('POST', paused ? '/api/pause' : '/api/resume', {}),
  teams: () => call<Team[]>('GET', '/api/teams'),
  waiting: (team = '') =>
    call<WaitingItem[]>('GET', '/api/waiting' + scope(team)),
  markSeen: (path: string) => call<{ cleared: boolean }>('POST', '/api/waiting/seen', { path }),
  createTeam: (name: string) => call<Team>('POST', '/api/teams', { name }),
  /** A team's dependencies on other teams, for the reader (spec 19.8). */
  teamDeps: (team: string) => call<DepsView>('GET', `/api/teams/${enc(team)}/deps`),
  invite: (team: string, email: string, expires: string) => call<InviteResult>('POST', `/api/teams/${enc(team)}/invites`, { email, expires }),
  cancelInvite: (id: string) => call<object>('DELETE', '/api/invites/' + enc(id)),
  removalPreview: (team: string, email: string) =>
    call<Reassigned[]>('GET', `/api/teams/${enc(team)}/removal?email=${enc(email)}`),
  removeMember: (team: string, email: string) => call<Team>('POST', `/api/teams/${enc(team)}/remove`, { email }),
  setOwner: (team: string, email: string, owner: boolean) => call<Team>('POST', `/api/teams/${enc(team)}/owners`, { email, owner }),
  publish: (path: string, note = '', team = '', as: PublishAs = {}) => call<PublishResult>('POST', '/api/publish', { path, team, note, as }),
  meta: (path: string, change: MetaChange) => call<MetaResult>('POST', '/api/meta', { path, ...change }),
  undoKeys: (path: string) => call<MetaResult>('POST', '/api/meta', { path, undo: true }),
  track: (path: string, kind: 'blueprint' | 'domain', name: string, parents: string[]) =>
    call<MetaResult>('POST', '/api/track', { path, kind, name, parents }),
  release: (path: string, note: string, incorporates: string[], takeOver = false) =>
    call<PublishResult>('POST', '/api/release', { path, note, incorporates, take_over: takeOver }),
  handoff: (path: string, email: string) => call<PublishResult>('POST', '/api/handoff', { path, email }),
  reassign: (path: string, email: string) => call<ReassignResult>('POST', '/api/reassign', { path, email }),
  domains: (team = '') => call<DomainRow[]>('GET', '/api/domains' + scope(team)),
  deleteForTeam: (path: string, takeOver = false) => call<object>('POST', '/api/delete', { path, take_over: takeOver }),
  replicate: (team: string) => call<ReplicationStatus>('POST', `/api/teams/${enc(team)}/replicate`, {}),
  joins: () => call<Join[]>('GET', '/api/joins'),
  forgetJoin: (id: string) => call<object>('DELETE', '/api/joins/' + enc(id)),
  unread: () => call<Unread[]>('GET', '/api/unread'),
  markRead: (path: string) => call<object>('POST', '/api/read', { path }),
  /** The system's folder dialog; '' when canceled. */
  pickFolder: (start: string) => call<{ folder: string }>('POST', '/api/pick-folder', { start }).then((r) => r.folder),
  projects: () => call<ProjectEntry[]>('GET', '/api/projects'),
  openProject: (dir: string) => call<{ url: string }>('POST', '/api/projects', { dir }).then((r) => r.url),
  forgetProject: (dir: string) => call<ProjectEntry[]>('POST', '/api/projects', { dir, forget: true }),
  openFolder: (rel: string) => call<unknown>('POST', '/api/open-folder', { path: rel }),
  join: (token: string) => call<Join>('POST', '/api/joins', { token }),
  joinPreview: (token: string) => call<JoinPreview>('POST', '/api/joins/preview', { token }),
  seeds: (team = '') => call<SeedRow[]>('GET', '/api/seeds' + scope(team)),
  bud: (r: { path: string; from?: string; title: string; problem?: string; why?: string }) => call<BudResult>('POST', '/api/seeds', r),
  backlink: (seed: string, parent: string, from?: string) => call<{ entry: string }>('POST', '/api/backlink', { seed, parent, from }),
  promote: (path: string) => call<{ ok: boolean }>('POST', '/api/promote', { path }),
  /** A direct proposal on a domain document (spec 6.21). */
  /** Asks the domains of an approved blueprint again: what was not proposed yet. */
  proposeBlueprint: (path: string) => call<{ proposed: ProposeLine[] }>('POST', '/api/propose', { blueprint: path }).then((r) => r.proposed),
  propose: (path: string, text: string) => call<{ proposal: string; items: number }>('POST', '/api/propose', { domain: path, text }),
  /** A target team owner's answer to a request to found a subdomain. */
  found: (path: string, request: string, decline: boolean, reason = '') =>
    call<{ decision: string; domain: string; team: string; path?: string; kalka_id?: string }>('POST', '/api/found', { path, request, decline, reason }),
  /** The domain owner's decision on a proposal. */
  adopt: (path: string, proposal: string, adopt: Record<string, string>, decline: Record<string, string>) =>
    call<AdoptResult>('POST', '/api/adopt', { path, proposal, adopt, decline }),
  adoptSources: (path: string) => call<AdoptSource[]>('GET', '/api/adopt/sources?path=' + encodeURIComponent(path)),
  /** The proposal and the owner's decision together, from a blueprint that was not proposed. */
  adoptFrom: (path: string, from: string, adopt: Record<string, string>, decline: Record<string, string>) =>
    call<AdoptResult>('POST', '/api/adopt', { path, from, adopt, decline }),
  approve: (path: string, note: string, incorporates: string[], takeOver = false) =>
    call<ApproveResult>('POST', '/api/approve', { path, note, incorporates, take_over: takeOver }),
  /** The graph, and the reader's tracker status of its cards' issues: an overlay, never in kalka graph. */
  graph: (where: { path: string } | { team: string; id: string }) =>
    call<{ graph: Graph; rel: string; issues?: Record<string, IssueView> }>(
      'GET',
      '/api/graph?' + ('path' in where ? 'path=' + encodeURIComponent(where.path) : 'team=' + encodeURIComponent(where.team) + '&id=' + encodeURIComponent(where.id)),
    ),
  whatIf: (path: string) => call<{ markdown: string }>('GET', '/api/what-if?path=' + encodeURIComponent(path)),
  agentContext: (path: string, full = false) =>
    call<AgentContextResult>('GET', '/api/context?path=' + encodeURIComponent(path) + (full ? '&full=1' : '')),
  issues: (team = '') => call<IssuesView>('GET', '/api/issues' + scope(team)),
  exportDoc: (path: string) => call<ExportResult>('POST', '/api/export', { path }),
  archive: (path: string, archived: boolean, takeOver = false) => call<{ archived: boolean }>('POST', '/api/archive', { path, archived, take_over: takeOver }),
  transfers: (team = '') => call<TransferView[]>('GET', '/api/transfers' + scope(team)),
  startTransfer: (path: string, team: string, mode: 'copy' | 'move', takeOver = false) =>
    call<{ id: string; team: string }>('POST', '/api/transfers', { path, team, mode, take_over: takeOver }),
  decideTransfer: (id: string, action: 'accept' | 'decline' | 'withdraw', owner = '') =>
    call<TransferView | { id: string }>('POST', `/api/transfers/${enc(id)}/${action}`, { owner }),
  about: () => call<About>('GET', '/api/about'),
  rules: () => call<Rule[]>('GET', '/api/rules'),
  doctor: () => call<DoctorReport>('GET', '/api/doctor'),
  plugins: () => call<PluginList>('GET', '/api/plugins'),
  pluginSettings: (scheme: string, check = false) =>
    call<PluginSettings>('GET', `/api/plugins/${enc(scheme)}/settings${check ? '?check=1' : ''}`),
  // A secret goes only here, once, under secrets; it never comes back.
  applyPluginSettings: (scheme: string, values: Record<string, string | boolean>, secrets: Record<string, string>) =>
    call<PluginSettings>('PUT', `/api/plugins/${enc(scheme)}/settings`, { values, secrets }),
  clearPluginSettings: (scheme: string) => call<PluginSettings>('DELETE', `/api/plugins/${enc(scheme)}/settings`),
  samples: () => call<{ written: string[] }>('POST', '/api/samples'),
  domainImpact: (path: string) => call<Affected[]>('GET', '/api/domain-impact?path=' + enc(path)),
  agents: () => call<Agents>('GET', '/api/agents'),
  connectAgent: (id: string) => call<Agents>('POST', `/api/agents/${enc(id)}/connect`),
  disconnectAgent: (id: string) => call<Agents>('POST', `/api/agents/${enc(id)}/disconnect`),
  checkAfterEdit: (on: boolean) => call<Agents>('PUT', '/api/agents', { check_after_edit: on }),
  /** The agent guide as text (spec 6.13). */
  agentGuide: () => ask('GET', guideURL),
  status: () => call<Status>('GET', '/api/status'),
  setRendezvous: (rendezvous: string, force = false) => call<Status>('POST', '/api/rendezvous', { rendezvous, force }),
  setup: (c: { email: string; rendezvous: string; folder: string }) => call<{ saved: boolean }>('POST', '/api/setup', c),
  blueprints: (team = '') => call<BlueprintInfo[]>('GET', '/api/blueprints' + scope(team)),
  doc: (path: string, version?: number) =>
    call<Doc>('GET', '/api/doc?path=' + enc(path) + (version ? '&v=' + version : '')),
  addEntry: (e: { path: string; kind: string; anchor: string; re?: string; quote?: string; body: string }) =>
    call<{ id: string }>('POST', '/api/entries', e),
}

/** events subscribes to live updates. */
export function events(on: (type: BusType, data: unknown) => void, onState?: (open: boolean) => void): () => void {
  return backend.events(
    (t, data) => on(t as BusType, parsed(data)),
    (open) => onState?.(open),
  )
}

// Plugins (spec 10.2, 10.6): what is installed, and each plugin's state
// and form. kalka keeps none of the values; the plugin stores them.
export interface PluginCaps {
  resolve?: boolean
  issue?: { meta?: boolean; hierarchy?: boolean; fields?: string[]; export?: { attachment?: boolean; comment?: boolean } }
  settings?: { apply?: boolean; clear?: boolean }
}

export interface PluginListed {
  scheme: string
  name?: string
  version?: string
  file: string
  source: 'config' | 'bundled' | 'path'
  shadowed: string[]
  capabilities?: PluginCaps
  problem?: string
}

export interface PluginList {
  dirs: { config: string; bundled: string }
  plugins: PluginListed[]
}

export interface PluginStatus {
  state: 'ready' | 'needs-setup' | 'error'
  message: string
  detail?: string
  checked: boolean
}

export interface PluginField {
  id: string
  kind: 'text' | 'url' | 'email' | 'secret' | 'choice' | 'bool'
  label: string
  help?: string
  placeholder?: string
  required?: boolean
  /** Never present on a secret: only set says whether one is stored. */
  value?: string | boolean
  set?: boolean
  choices?: { value: string; label: string }[]
  when?: { field: string; is: (string | boolean)[] }
}

export interface PluginSettings {
  scheme: string
  status: PluginStatus
  fields: PluginField[]
  hint: { text: string; command?: string; url?: string } | null
  incomplete: boolean
  can: { apply: boolean; clear: boolean }
}
