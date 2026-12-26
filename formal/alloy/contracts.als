-- Layer 3b of docs/core-model.md (section 6): contracts.
module contracts
open trace

sig Cond { block: one Block, id: one Id, text: lone Text }
sig Contracted in Step { requires, ensures, ends: set Cond, changes: set Term }

fact contracts {
  Contracted = Step                         -- these are fields of every Step
  all s: Step | (s.requires + s.ensures + s.ends).block in s.block and s.changes in visibleTerms[s.block.holder]
}

-- name_used_twice_item reads conditions too, so it is here.
pred name_used_twice_item {
  no disj x, y: Goal + Invariant + Step + Cond + Stop |
    idOf[x] = idOf[y] and holderOf[x] = holderOf[y] and not (x + y in Step and x.(Step <: block) = y.(Step <: block))
  no x: Goal + Invariant + Step + Cond + Stop, t: Term |
    holderOf[x] = t.holder and idOf[x].word in t.words
}
fun holderOf[x: Goal + Invariant + Step + Cond + Stop]: set Holder {
  x.(Stop <: holder) + x.(Goal <: holder) + x.(Invariant <: holder) + (x.(Step <: block) + x.(Cond <: block)).holder
}
fun idOf[x: Goal + Invariant + Step + Cond + Stop]: set Id {
  x.(Stop <: id) + x.(Goal <: id) + x.(Invariant <: id) + x.(Step <: id) + x.(Cond <: id)
}

fun provides[c: Cond]: set Step { live & ensures.c }
fun start: set Step { { s: Step | no next.s } }
fun end: set Step { { s: Step | no s.next } }
-- A route is a path of `flow` (trace.als), next and back. props.als asks what
-- the loops add, so what reads routes takes the edges as `e`.
fun openEdges[e: Step -> Step, c: Cond]: Step -> Step { (Step - provides[c]) <: e }  -- the document's open[c]

fun ofLane[s: Step]: set Step { live & block.(s.block) & lane.(s.lane) }
fun assumed[s: Step]: set Cond { ofLane[s].requires - ofLane[s].ensures }  -- by the lane of s
fun without[c: Cond]: set Step { { s: start | c not in assumed[s] } }
fun ended[c: Cond]: set Step { { s: live | c in s.ends - s.ensures } }
fun establishedBy[e: Step -> Step]: Step -> Cond {
  { s: Step, c: Cond | c.block = s.block
      and no without[c] & s.*~(openEdges[e, c]) and no ended[c] & s.^~(openEdges[e, c]) }
}
fun established: Step -> Cond { establishedBy[flow] }
fun unestablishedBy[e: Step -> Step]: Step -> Cond { { s: live, c: s.requires - s.(establishedBy[e]) } }
fun unestablished: Step -> Cond { unestablishedBy[flow] }
fun dropped[r: Step -> Step]: Step -> Lane {
  { m: live, l: m.lower | some real[r, m, l] and some m.ensures - real[r, m, l].ensures }
}
fun unguarded_change: Step -> Invariant {
  { s: live, i: effective[s.block.holder] - s.guards | some i.mentions & s.changes }
}
fun reaching: set Step { { s: live | s.lane = first[s] and some s.reachesGoal } }  -- a goal, any one
fun partlyReachedBy[e: Step -> Step]: set Step {  -- the ends
  { x: end - reaching | some s: start - reaching | s.lane = first[s] and some reaching & block.(s.block)
      and x in s.*((Step - reaching) <: e :> (Step - reaching)) }
}
fun partly_reached: set Step { partlyReachedBy[flow] }
fun condition_without_text: set Cond { { c: Cond | no c.text } }
fun condition_required_and_ensured: set Step { { s: Step | some s.requires & s.ensures } }
fun condition_ended_and_ensured: set Step { { s: Step | some s.ends & s.ensures } }
