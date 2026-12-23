printqueue is one list, two forms and a set of short message pages. It is small, says plainly what went wrong, and uses the platform's colours, corners and type sizes. The weak part is what happens around an action.

All 27 findings are fixed. The text below, like each finding's "Seen", describes the page before that; the screenshots show both. One thing is still to try: whether the real sign-in server lets another person in after "Sign in as someone else" (PQ-04).

What mattered most:

- The list reloads every ten seconds. It closes the finished jobs, clears a selected address and takes focus away. PQ-01 has one table for every state of the list; PQ-03 and PQ-20 follow it.
- The queue and the printer that needs a hand sit below addresses and ink levels (PQ-02).
- Signing out does not hold: a second tab with the list open signs the person in again within ten seconds (PQ-23).
- A person outside the group is sent round in a circle (PQ-04).
- Refusals are not shown at their field (PQ-05, PQ-06), and a second press on Add can end in wrong advice (PQ-15).

Keep: no script, one stylesheet, the strict content policy, the confirm page that names the loss first, and values that survive a refused form. No fix needs script or a new route. The system font stays, because the policy allows no font file.

Not covered: "Can't reach the sign-in server" and "Something went wrong" need a restart or a broken setting. There are no uploads and no toasts. The bench's print agent answers at once, also when it is "down", and keeps no changes. So the two minute wait, the list after an add, and the up to 15 seconds that a page loads when the print server does not answer were judged from the code. The real sign-in server, real printers, phones, screen readers and Safari were not tried.
