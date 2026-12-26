---
name: kalka-review
description: Review a kalka blueprint - what kalka finds, whether the code references hold, and what the plan forgot. Use only when the user asks for a review of a plan or blueprint.
---

# Review a kalka plan

Review the plan the user names. If they name none, ask which one. Do not edit the plan.

1. **Read.** The whole file, then `kalka context <file>` for the goals and invariants that bind it.
2. **Check.** `kalka check <file>`. If there are errors, report them first: kalka does not read a trace with an error.
3. **Compare with the code.** Open every `ref` that exists. Does the code do what the step says? Is there a retry, guard or clean-up that the plan does not mention? For each `stop` of a walkthrough, compare `says` and `how` with the step and its code: kalka cannot tell whether a story is true.
4. **Judge each divergence.** Is it true, and does the plan explain it? Report only those that need a change or an answer.
5. **Ask what if.** `kalka what-if <file>`, every step and every question. Most answers are "nothing" or "the plan covers it": leave them out.

**Report** at most ten points, the most serious first. For each: the step, goal or invariant; what would go wrong, and for whom; and one question or one proposed change. Say what you could not check. "No problems found" is a good result, and does not prove the plan complete.

**Comments.** Offer to leave the points as comments, and wait for a yes. Then write one comment for each point:

```sh
kalka comment <file> --anchor '<heading-slug>#<step>' -m "…"
```

In a repository kalka does not write comments. There the report is the review; offer to put it in the pull request.
