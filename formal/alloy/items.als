-- Layer 2 of docs/core-model.md (section 4): items. The rules that also
-- read a trace are in trace.als and contracts.als.
module items
open graph

-- forNode is the document's `for`, a word Alloy keeps for itself.
sig Term { holder: one Holder, words: some Word, aliases: set Word,
           def: one Text, forNode: lone Node, see: set Word }
sig Invariant { holder: one Holder, id: one Id, stmt: one Text, forNode: lone Node,
                mentions: set Term }
sig Goal { holder: one Plan, id: one Id, realizes: set Goal }
sig Retire { holder: one Plan, target: one Node, item: one (Term + Invariant) }
sig Stop { holder: one Holder, id: one Id }  -- of a walkthrough; nothing else reads it
sig Use { holder: one Holder, term: one Term, word: one Word }  -- use[p]: what the matcher found
sig qualified in Use {}

fact items {
  all t: Term | t.aliases in t.words
  (Term <: forNode).Node.holder + (Invariant <: forNode).Node.holder in Plan  -- only a plan has `for` blocks
  all u: Use | u.term in visibleTerms[u.holder] and u.word in u.term.words
}

fun visibleTerms[h: Holder]: set Term { { t: Term | t.holder in knowledge[h] } }
fun visibleInvariants[h: Holder]: set Invariant { { i: Invariant | i.holder in knowledge[h] } }
fun effective[p: Holder]: set Invariant {
  visibleInvariants[p]
    - { i: Invariant | some r: Retire | r.holder in planAbove[p] + p and r.item = i }
    - { i: Invariant | some j: visibleInvariants[p] |
          j.holder in Plan and j.forNode = i.holder.node and j.id = i.id and j != i }
}
pred repeats[t, s: Term] { s.def = t.def and t.words in s.words and t.see in s.see }

-- What a document says of domain nodes, and what an item with a `for`, or
-- a retire, is about. (Alloy needs a field shared by several signatures
-- taken from each.)
fun saidIn[h: set Holder]: set Term + Invariant + Retire {
  (Term <: holder).h + (Invariant <: holder).h + (Retire <: holder).h
}
fun saidBy[x: Term + Invariant]: set Holder { x.(Term <: holder) + x.(Invariant <: holder) }
fun aboutNode[x: Term + Invariant + Retire]: set Node {
  x.(Term <: forNode) + x.(Invariant <: forNode) + x.target
}
fun aboutItem[x: Term + Invariant + Retire]: set Term + Invariant { x.item + (x - Retire) }
pred sameItem[x, y: Term + Invariant] { x.id = y.id and some x.id or some x.words & y.words }

pred word_used_twice { all disj s, t: Term | s.holder = t.holder implies no s.words & t.words }
pred term_redefined {
  all t: Term | no t.forNode implies
    no s: visibleTerms[t.holder] - t |
      s.holder != t.holder and some s.words & t.words and not repeats[t, s]
}
pred unknown_goal { all g: Goal | g.realizes.holder in g.holder + planAbove[g.holder] }
pred goal_cycle { no g: Goal | g in g.^(realizes & { a, b: Goal | a.holder = b.holder }) }
pred inherited_item_redefined {
  all p: Plan {
    no i, j: Invariant |
      i.holder = p and j.holder in planAbove[p] and i.id = j.id and no i.forNode
    no x: saidIn[p], y: saidIn[planAbove[p]] | some aboutNode[x] & aboutNode[y]
      and sameItem[aboutItem[x], aboutItem[y]]
  }
}
pred for_off_path {
  all p: Plan, k: aboutNode[saidIn[p]] |
    k in domainPath[p].node or
    (k not in Reader.held.node and some m: domainPath[p].node | m.name = k.name.up)
}
pred retires_unknown_item {
  all r: Retire | let h = saidBy[r.item] | h in domainPath[r.holder] and h.node = r.target
}

fun unknown_term: set Term { { t: Term | t.see not in visibleTerms[t.holder].words } }
fun alias_used: set Use { { u: Use | u.word in u.term.aliases } }
fun term_repeated: set Term {
  { t: Term | no t.forNode and some s: visibleTerms[t.holder] - t |
      s.holder != t.holder and repeats[t, s] }
}
fun term_shared_by_siblings: set Term {
  { t: Term | some s: Term | some t.holder.pin and s.holder.pin.node = t.holder.pin.node
      and s.holder.node != t.holder.node and some s.words & t.words and s.def = t.def }
}
fun word_ambiguous: set Use {
  { u: Use - qualified | some disj s, t: visibleTerms[u.holder] |
      u.word in s.words & t.words and s.def != t.def }
}
fun for_item_effect: set Term + Invariant + Retire { { x: Term + Invariant + Retire | some aboutNode[x] } }
