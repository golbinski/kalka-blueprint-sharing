-- The properties of docs/core-model.md, section 8, as commands. Each
-- command states its scope and, with `expect`, the answer: 1 where an
-- instance must exist, 0 where none may. `make formal` runs them all.
module props
open contracts

-- The rules of severity error, as things, so that a command can say which
-- ones a structure breaks. too_many_steps is only a count and is left out.
abstract sig Rule {}
one sig r_subdomain_name_mismatch, r_parent_cycle_domain, r_parent_cycle_plan, r_word_used_twice, r_term_redefined, r_unknown_goal, r_goal_cycle, r_inherited_item_redefined, r_for_off_path, r_retires_unknown_item, r_too_many_lanes, r_lane_name_invalid, r_step_before_lane, r_no_steps, r_name_used_twice_step, r_edge_across_lanes, r_next_to_itself, r_next_cycle, r_back_goes_forward, r_realizes_not_above, r_unknown_invariant, r_name_used_twice_item extends Rule {}
fun broken: set Rule {
  { r: r_subdomain_name_mismatch | not (subdomain_name_mismatch) } +
  { r: r_parent_cycle_domain | not (parent_cycle_domain) } +
  { r: r_parent_cycle_plan | not (parent_cycle_plan) } +
  { r: r_word_used_twice | not (word_used_twice) } +
  { r: r_term_redefined | not (term_redefined) } +
  { r: r_unknown_goal | not (unknown_goal and unknown_goal_step) } +
  { r: r_goal_cycle | not (goal_cycle) } +
  { r: r_inherited_item_redefined | not (inherited_item_redefined) } +
  { r: r_for_off_path | not (for_off_path) } +
  { r: r_retires_unknown_item | not (retires_unknown_item) } +
  { r: r_too_many_lanes | not (too_many_lanes) } +
  { r: r_lane_name_invalid | not (lane_name_invalid) } +
  { r: r_step_before_lane | not (step_before_lane) } +
  { r: r_no_steps | not (no_steps) } +
  { r: r_name_used_twice_step | not (name_used_twice_step) } +
  { r: r_edge_across_lanes | not (edge_across_lanes) } +
  { r: r_next_to_itself | not (next_to_itself) } +
  { r: r_next_cycle | not (next_cycle) } +
  { r: r_back_goes_forward | not (back_goes_forward) } +
  { r: r_realizes_not_above | not (realizes_not_above) } +
  { r: r_unknown_invariant | not (unknown_invariant) } +
  { r: r_name_used_twice_item | not (name_used_twice_item) }
}
pred valid { no broken }
-- No warning and no note. many_steps, more than 20 steps, is left out: the
-- scopes below hold fewer, and 20 is past what their numbers reach.
pred quiet {
  no ancestor_versions_differ and no parent_domain_newer and no domain_needs_team and no unknown_term and no alias_used and no term_repeated and no term_shared_by_siblings and no word_ambiguous
  no for_item_effect and no goal_unclaimed and no invariant_unguarded and no ref_in_domain
  no lane_empty and no lane_disconnected and no step_without_why and no next_unlabelled and no realizes_redundant[R] and no back_unlabelled
  no condition_without_text and no condition_required_and_ensured and no condition_ended_and_ensured
}
pred noDivergence {
  no implementation_only[R] and no unrealized[R] and no merged[R] and no expanded[R]
  no scattered[R] and no reordered[R] and no skipped[R]
  no unestablished and no dropped[R] and no unguarded_change and no partly_reached
}

---- K5: every rule can fire, and can stay silent ----

-- Silent: one structure with something of every kind and no finding.
run K5_silent {
  valid and quiet and noDivergence
  some Story and some pin and some see and some Step <: realizes and some Goal <: realizes and some back
  some mentions and some changes and some requires and some ends and some guards and some reachesGoal and some Use
} for 4 but 6 Step, 6 Id, 8 Word, 8 Text, 5 Int, 3 seq expect 1

-- An error fires with every other error rule kept: no rule only repeats others.
run K5_subdomain_name_mismatch_alone { broken = r_subdomain_name_mismatch } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_parent_cycle_domain { not parent_cycle_domain } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_parent_cycle_domain_alone { broken = r_parent_cycle_domain } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 0
run K5_parent_cycle_plan_alone { broken = r_parent_cycle_plan } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_word_used_twice_alone { broken = r_word_used_twice } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_term_redefined_alone { broken = r_term_redefined } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unknown_goal_alone { broken = r_unknown_goal } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_goal_cycle_alone { broken = r_goal_cycle } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_inherited_item_redefined_alone { broken = r_inherited_item_redefined } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_for_off_path_alone { broken = r_for_off_path } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_retires_unknown_item_alone { broken = r_retires_unknown_item } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_too_many_lanes_alone { broken = r_too_many_lanes } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 6 seq, 6 Lane expect 1
run K5_lane_name_invalid_alone { broken = r_lane_name_invalid } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_step_before_lane_alone { broken = r_step_before_lane } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_no_steps_alone { broken = r_no_steps } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_name_used_twice_step_alone { broken = r_name_used_twice_step } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_edge_across_lanes_alone { broken = r_edge_across_lanes } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_next_to_itself { not next_to_itself } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_next_to_itself_alone { broken = r_next_to_itself } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 0
run K5_next_cycle_alone { broken = r_next_cycle } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_back_goes_forward_alone { broken = r_back_goes_forward } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_realizes_not_above_alone { broken = r_realizes_not_above } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unknown_invariant_alone { broken = r_unknown_invariant } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_name_used_twice_item_alone { broken = r_name_used_twice_item } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1

-- A warning, a note or a divergence fires in a valid structure.
run K5_ancestor_versions_differ { valid and some ancestor_versions_differ } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_parent_domain_newer { valid and some parent_domain_newer } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_domain_needs_team { valid and some domain_needs_team } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unknown_term { valid and some unknown_term } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_alias_used { valid and some alias_used } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_term_repeated { valid and some term_repeated } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_term_shared_by_siblings { valid and some term_shared_by_siblings } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_word_ambiguous { valid and some word_ambiguous } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_for_item_effect { valid and some for_item_effect } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_goal_unclaimed { valid and some goal_unclaimed } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_invariant_unguarded { valid and some invariant_unguarded } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_ref_in_domain { valid and some ref_in_domain } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_lane_empty { valid and some lane_empty } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_lane_disconnected { valid and some lane_disconnected } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_step_without_why { valid and some step_without_why } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_next_unlabelled { valid and some next_unlabelled } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_realizes_redundant { valid and some realizes_redundant[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_back_unlabelled { valid and some back_unlabelled } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_condition_without_text { valid and some condition_without_text } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_condition_required_and_ensured { valid and some condition_required_and_ensured } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_condition_ended_and_ensured { valid and some condition_ended_and_ensured } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_implementation_only { valid and some implementation_only[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unrealized { valid and some unrealized[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_merged { valid and some merged[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_expanded { valid and some expanded[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_scattered { valid and some scattered[R] } for 3 but 5 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_reordered { valid and some reordered[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_skipped { valid and some skipped[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unestablished { valid and some unestablished } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_dropped { valid and some dropped[R] } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_unguarded_change { valid and some unguarded_change } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_partly_reached { valid and some partly_reached } for 3 but 4 Step, 6 Id, 6 Word, 4 Int, 3 seq expect 1
run K5_many_steps { valid and some many_steps } for 1 but 21 Step, 21 Id, 6 Int, 1 seq expect 1

---- K6: a trace without a warning, for each number of lanes ----

run K6_1 {
  valid and quiet and noDivergence and one Block and #Block.lanes = 1
  all l: Block.lanes.elems | not lone lane.l
} for 1 but 2 Step, 2 Id, 1 Lane, 4 Int, 5 seq expect 1
run K6_2 {
  valid and quiet and noDivergence and one Block and #Block.lanes = 2
  all l: Block.lanes.elems | not lone lane.l
} for 1 but 4 Step, 4 Id, 2 Lane, 4 Int, 5 seq expect 1
run K6_3 {
  valid and quiet and noDivergence and one Block and #Block.lanes = 3
  all l: Block.lanes.elems | not lone lane.l
} for 1 but 6 Step, 6 Id, 3 Lane, 4 Int, 5 seq expect 1
run K6_4 {
  valid and quiet and noDivergence and one Block and #Block.lanes = 4
  all l: Block.lanes.elems | not lone lane.l
} for 1 but 8 Step, 8 Id, 4 Lane, 4 Int, 5 seq expect 1
run K6_5 {
  valid and quiet and noDivergence and one Block and #Block.lanes = 5
  all l: Block.lanes.elems | not lone lane.l
} for 1 but 10 Step, 10 Id, 5 Lane, 4 Int, 5 seq expect 1

---- K7: doing what a warning says ----

-- (a) realizes_redundant: without the direct link from s to m.
check K7a {
  valid implies all s, m: Step | s->m in realizes_redundant[R] implies let q = R - s->m {
    skipped[q] in skipped[R]
    unrealized[q] in unrealized[R]
    implementation_only[q] in implementation_only[R]
  }
} for 1 but 6 Step, 6 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 0
-- The property names three classes, because a reordered record can appear.
run K7a_reordered {
  valid and some s, m: Step | s->m in realizes_redundant[R] and some reordered[R - s->m] - reordered[R]
} for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
-- (b), (c) step_without_why, next_unlabelled, back_unlabelled: two blocks alike but for why and labels.
pred alike[b, c: Block, f: Step -> Step] {
  b.lanes = c.lanes and f in stepsOf[b] one -> one stepsOf[c]
  all s: stepsOf[b] {
    s.f.lane = s.lane and s.f.change = s.change
    s.f.next = s.next.f and s.f.back = s.back.f and s.f.realizes = s.realizes.f
  }
}
check K7bc {
  all disj b, c: Block, f: Step -> Step | valid and alike[b, c, f] implies {
    all s: stepsOf[b] {
      s in implementation_only[R] iff s.f in implementation_only[R]
      s in unrealized[R] iff s.f in unrealized[R]
      s.(merged[R]) = s.f.(merged[R])
      s.(expanded[R]) = s.f.(expanded[R])
      s.(scattered[R]) = s.f.(scattered[R])
      s.(skipped[R]) = s.f.(skipped[R])
      all t: stepsOf[b] | t.(s.(reordered[R])) = t.f.(s.f.(reordered[R]))
    }
  }
} for 1 but 2 Block, 8 Step, 8 Id, 3 Lane, 4 Int, 3 seq expect 0
run K7bc_not_empty {
  some disj b, c: Block, f: Step -> Step | valid and alike[b, c, f]
    and some reordered[R] and some s: stepsOf[b] | s.why != s.f.why
} for 1 but 2 Block, 8 Step, 8 Id, 3 Lane, 4 Int, 3 seq expect 1

---- K8: one more realizes link ----

pred newLink[n, m: Step] { valid and n + m in live and n.lane in m.lower and n->m not in R }
check K8_only {
  all n, m: Step | newLink[n, m] implies let q = R + n->m {
    implementation_only[q] in implementation_only[R]
    unrealized[q] in unrealized[R]
    merged[R] in merged[q]
    expanded[R] in expanded[q]
  }
} for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 0
run K8_scattered_added { some n, m: Step | newLink[n, m] and some scattered[R + n->m] - scattered[R] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_scattered_removed { some n, m: Step | newLink[n, m] and some scattered[R] - scattered[R + n->m] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_reordered_added { some n, m: Step | newLink[n, m] and some reordered[R + n->m] - reordered[R] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_reordered_removed { some n, m: Step | newLink[n, m] and some reordered[R] - reordered[R + n->m] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_skipped_added { some n, m: Step | newLink[n, m] and some skipped[R + n->m] - skipped[R] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_skipped_removed { some n, m: Step | newLink[n, m] and some skipped[R] - skipped[R + n->m] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_dropped_added { some n, m: Step | newLink[n, m] and some dropped[R + n->m] - dropped[R] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1
run K8_dropped_removed { some n, m: Step | newLink[n, m] and some dropped[R] - dropped[R + n->m] } for 1 but 7 Step, 7 Id, 4 Lane, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 4 Int, 4 seq expect 1

---- K11: the greatest solution equals all routes ----

-- IN and OUT as docs/trace.md, section 3, relates them. With loops they can
-- have several solutions. Alloy cannot ask for the greatest one, so two
-- checks do: the definition by routes is a solution, and holds every other.
one sig Sol { IN: Step -> Cond }
pred stillAfter[p: Step, c: Cond, i: Step -> Cond] {
  (p->c in i and not (p in live and c in p.ends)) or (p in live and c in p.ensures)
}
pred solves[i: Step -> Cond] {
  all s: Step, c: Cond |
    s->c in i iff (c.block = s.block and (no next.s implies c in assumed[s]) and all p: flow.s | stillAfter[p, c, i])
}
check K11_solution { valid implies solves[established] }
  for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 0
check K11_greatest { valid and solves[Sol.IN] implies Sol.IN in established }
  for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 0
run K11_not_empty { valid and solves[Sol.IN] and some Sol.IN and some back and some Step - live and some c: Cond | some ended[c] and some s: Step | not lone flow.s }
  for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 1
-- Why the greatest: a smaller one misses what holds all the way round a loop.
run K11_smaller { valid and solves[Sol.IN] and Sol.IN != established }
  for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 1

---- K16: loops only add findings ----

fun straight: Step -> Step { Step <: next }  -- the routes without back
check K16_unestablished {
  valid implies unestablishedBy[straight] in unestablished
} for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 0
check K16_partly_reached {
  valid implies partlyReachedBy[straight] in partly_reached
} for 1 but 6 Step, 7 Id, 1 Lane, 0 Cond, 0 Term, 0 Invariant, 1 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 0
check K16_without_back {
  valid and no back implies unestablishedBy[straight] = unestablished and partlyReachedBy[straight] = partly_reached
} for 1 but 6 Step, 8 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 1 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 0
run K16_unestablished_added { valid and some unestablished - unestablishedBy[straight] }
  for 1 but 6 Step, 7 Id, 1 Lane, 1 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 1
run K16_partly_reached_added { valid and some partly_reached - partlyReachedBy[straight] }
  for 1 but 6 Step, 7 Id, 1 Lane, 0 Cond, 0 Term, 0 Invariant, 1 Goal, 0 Retire, 0 Use, 0 BareRef, 0 Stop, 4 Int, 1 seq expect 1

---- K12 to K14: the hierarchy ----

check K12 {
  valid implies {
    no h: Holder | h in h.^(pin + epic + pins)
    all s: Story | domainPath[s] = domainPath[s.epic]
  }
} for 5 but 0 Block, 0 Step, 0 Cond, 0 Term, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 4 Int, 1 seq expect 0
check K13 {
  valid implies all d: DomainVersion {
    visibleTerms[d.pin] in visibleTerms[d]
    no t: holder.d & Term, s: visibleTerms[d.pin] | some s.words & t.words and s.def != t.def
  }
} for 5 but 0 Block, 0 Step, 0 Cond, 0 Invariant, 0 Goal, 0 Retire, 0 Use, 4 Int, 1 seq expect 0
check K14 {
  valid implies all p: Plan, x: saidIn[p] | some aboutNode[x] implies
    some m: domainPath[p].node | aboutNode[x] = m or aboutNode[x].name.up = m.name
} for 5 but 0 Block, 0 Step, 0 Cond, 0 Goal, 0 Use, 4 Int, 1 seq expect 0
