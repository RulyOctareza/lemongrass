Debugging is chasing a fault to its root cause.

1. {debug}
2. Keep `debug.md` current, rewritten in place: the symptom, what is ruled out and how, and the current best theory. Never retry what is already ruled out. Test a theory against evidence before acting on it, and when a known-working case exists, compare against it concretely instead of guessing one theory at a time.
3. Once found, write the root cause into `debug.md`. If fixing it changes code, run `lgrass how write prd` first, write `biblio/scratchpad/{slug}/prd.md` beside `debug.md` in that exact shape, show the plan to the user, and wait for the go before changing code.
4. A fix that restores intended behavior gets no book chapter; its root cause stays in the archived `debug.md`. Write or correct a chapter only when the root cause showed a design the books describe wrongly or not at all. If no code change is needed, close with `lgrass how task close {slug}`.
