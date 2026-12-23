# printqueue: UX/UI audit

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

## Tracker

| Severity | open | fixed | kit | deferred | rejected | total |
|---|---|---|---|---|---|---|
| critical | 0 | 0 | 0 | 0 | 0 | 0 |
| major | 0 | 4 | 0 | 0 | 0 | 4 |
| minor | 0 | 13 | 0 | 0 | 0 | 13 |
| polish | 0 | 10 | 0 | 0 | 0 | 10 |

## Consolidated: one cause, several screens

| Finding | Owner | Screens | Same cause as |
|---|---|---|---|
| [PQ-01](README.md#pq-01) The page restarts every ten seconds under the person's hands | tenant | 7 | - |
| [PQ-02](README.md#pq-02) The queue and the broken printer are below setup data | tenant | 5 | - |
| [PQ-05](README.md#pq-05) A refused field is not marked | tenant | 4 | - |
| [PQ-08](README.md#pq-08) A change that is done, or that nobody can judge, is shown as refused | tenant | 3 | - |
| [PQ-10](README.md#pq-10) Message pages drop the person and the Sign out button | tenant | 8 | - |
| [PQ-11](README.md#pq-11) On wide screens everything stays in one 640 px column | tenant | 32 | - |
| [PQ-12](README.md#pq-12) A warning and an error look the same | tenant | 5 | - |
| [PQ-13](README.md#pq-13) The address to type on a device breaks in the middle of a word | tenant | 5 | - |
| [PQ-14](README.md#pq-14) Buttons differ from those of the other apps | tenant | 33 | - |
| [PQ-15](README.md#pq-15) Nothing keeps people from pressing Add twice while it works | tenant | 9 | - |
| [PQ-16](README.md#pq-16) Hints sit nearer to the next field than to their own | tenant | 9 | - |
| [PQ-17](README.md#pq-17) Typed text is in another font than the page | tenant | 7 | - |
| [PQ-18](README.md#pq-18) The printer's own address is labelled "Printer" | tenant | 5 | - |
| [PQ-19](README.md#pq-19) The job that prints is counted as waiting | tenant | 6 | - |
| [PQ-20](README.md#pq-20) The refresh is announced twice when the print server is down | tenant | 1 | - |
| [PQ-21](README.md#pq-21) The link in the header is 23 px high | tenant | 33 | - |
| [PQ-24](README.md#pq-24) Low ink is called low toner | tenant | 5 | - |
| [PQ-25](README.md#pq-25) The Remove links all have the same name | tenant | 5 | - |
| [PQ-26](README.md#pq-26) The address field asks for a keypad that may have no dot | tenant | 9 | - |

## Major

### PQ-01

**The page restarts every ten seconds under the person's hands** · usability · this repository · **fixed**

- **Seen:** With the last jobs of "office" open, its address selected and focus on a Remove link, the page was read again 12 seconds later: the list was closed, the selection empty and focus back at the top of the document. Only the scroll position stays. axe reports meta-refresh (critical). There is no way to stop it, and the line that announces it is the last thing on the page, after eight tab stops.
- **Why it matters:** Six finished jobs cannot be read in peace, and a person who uses a keyboard or a screen reader starts again from the top every ten seconds. WCAG 2.2.2 asks for a way to stop what updates by itself.
- **Fix:** Keep the refresh in every state and add a link that stops it. The refresh line moves from the end of the page to under the title, so that the link is reached in time; the link is 44 px high. The finished jobs become a link, "Last 6 jobs", to `/?jobs=office#p-office`, which shows that list open with "Hide" and stays open through a refresh. This table is the rule for the whole page, for PQ-03 and PQ-20 too:

  | State | Address | Above the cards | Refresh line | Refresh goes to | What leaves, and when |
  |---|---|---|---|---|---|
  | Jobs running | `/` | nothing | Refreshes every 10 seconds. Stop refreshing | `/` | nothing |
  | Idle | `/` | nothing | the same | `/` | nothing; a new job appears within 10 seconds |
  | Print server down | any | "Can't reach the print server.", no Add button | the same | the same address, with `added` or `removed` | the error, at the first refresh that gets an answer; a message waiting behind it then shows for one refresh |
  | Just added | `/?added=office-2` | "office-2 is added.", only if the list has it | the same | `/` | the message, at the next refresh |
  | Just removed | `/?removed=photo` | "photo is removed.", only if the list no longer has it | the same | `/` | the message, at the next refresh |
  | Refresh stopped | the current address with `refresh=off` | what was there | Not refreshing. Start refreshing | nowhere | nothing until the person presses Start, which goes to where the refresh would |

  `jobs=office` can be added to any of these addresses, and the refresh, Stop and Start keep it. Stop also keeps `added` or `removed`, so a message stays while the page stands still. The refresh and Start drop them, but only once a list has been read: an add that worked just before the server went down is still told when it is back. The links that show and hide the last jobs keep `refresh=off`, `added` and `removed`. The address the refresh goes to has no `#p-office`, which would move the page every ten seconds. If the list cannot be read, only the error shows, with the refresh line. Stopping lasts until the person leaves the list. Tried in Chromium on the real page, rewritten on its way to the browser: the open list and the scroll position survive a refresh, a stopped page stays as it is with its focus, and the message leaves after ten seconds.
- **Code:** app.go (printers, view); web/layout.html (refresh); web/printers.html (details, last line)
- **Resolution:** Built as in the table. axe still reports meta-refresh as critical: the refresh stays, by decision, with a link that stops it.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md), [Printers, none yet](screens/printers-empty/README.md), [Printers, the print server is down](screens/printers-down/README.md)

### PQ-02

**The queue and the broken printer are below setup data** · hierarchy · this repository · **fixed**

- **Seen:** On a phone the first card opens with the address to add on a device, the printer's IP address and four ink levels of two lines each. Its queue starts at 597 px. The second printer is stopped, out of paper with its cover open, and that starts at 963 px, below the first screen. At 1280 px the queue starts at 575 px.
- **Why it matters:** People open this page to see whether their job prints and why not. The address is needed once per device.
- **Fix:** In a card: name and state, the reasons, the queue, then the supplies with name and number on one line each, and the two addresses last. Printers that are stopped or report an error come first, the rest after them, each group by name. A card then moves only when its printer changes group, not at every refresh.
- **Code:** web/printers.html; app.go (printers: order)
- **Resolution:** Built. Printers that need a hand come first.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-04

**A person outside the group is sent round in a circle** · usability · this repository · **fixed**

- **Seen:** "Not allowed" has one button, "Printers". It opens the list, which has no session, which starts a sign-in, which the sign-in server answers with the account it already knows: the same page again. The sign-in server can also refuse by itself (error=access_denied). Then the page is "Not signed in" with the button "Sign in", which ends the same way while the sign-in server remembers the person.
- **Why it matters:** Someone who is signed in with the wrong account, on a shared tablet for example, cannot get out from here. Neither page says whom to ask, and the first does not say which account it judged.
- **Fix:** "Not allowed": "You are signed in as morgan. Only members of the group printqueue can use this page. Ask the person who runs it to add you." "Not signed in", where no name reaches the app: "The sign-in server did not let this account in. Only members of the group printqueue can use this page. Ask the person who runs it to add you." Both get the button "Sign in as someone else", to `/auth/sign-in?other=1`, which adds prompt=login. The platform's other apps send it when they link accounts, but nobody has checked that the sign-in server then accepts another person. If it only asks for the same password, the button opens the sign-in server's own page (OIDC_ISSUER), to sign out there.
- **Code:** signin.go (callback: "Not allowed" and error; signIn); web/message.html
- **Resolution:** Built with prompt=login. Whether the real sign-in server then accepts another person has not been tried; if it does not, the button must open that server's own page instead.
- **Screens:** [Not allowed: a person outside the group](screens/not-allowed/README.md), [Sign-in refused by the sign-in server](screens/sign-in-refused/README.md)

### PQ-23

**Signing out can undo itself, and the page does not say what it leaves behind** · state · this repository · **fixed**

- **Seen:** Tried with two tabs: 10 seconds after Sign out in one, the other had signed the person in again with nobody pressing anything, and the first tab opened the list as well. `/sign-out` clears the session cookie that all tabs share; the refresh of the second tab finds no session, is sent to the sign-in server, which still knows the person, and comes back signed in. By the code, Back from "Signed out" takes the same way. The page shows only a heading and "Sign in", and whoever presses it next can come back as the person who has just left, without a password.
- **Why it matters:** On a shared computer the person believes they are signed out and are not.
- **Fix:** `/sign-out` also sets a marker cookie that lasts a year: a tab on a sleeping tablet may refresh much later. signedIn() answers a GET that has no session but has the marker with `/signed-out`, where nothing refreshes; callback() clears the marker, where it sets the new session, so that starting to sign in and going back does not remove it. The cost is that the next visit opens "Signed out", one press from the list, and an address opened then is passed on to that page's Sign in button (`to`, PQ-07). Without cookies `/` still goes to `/auth/sign-in`, as scripts/smoke.sh expects. The page says "You are signed out of Print queue. The sign-in server may still know you on this device." and has, beside Sign in, the button "Sign in as someone else" of PQ-04.
- **Code:** app.go:50-56 (/signed-out, /sign-out), app.go:102 (signedIn); signin.go (signIn); web/message.html
- **Resolution:** Built. The marker cookie is `__Host-signed-out`; it holds only "1".
- **Screens:** [Signed out](screens/signed-out/README.md)

## Minor

### PQ-03

**Nothing says that a printer was added or removed** · state · this repository · **fixed**

- **Seen:** Both forms answer with a redirect to the list and no message. The only sign is that a card has appeared or gone. The bench keeps its three printers, so the pictures show no change at all.
- **Why it matters:** Adding can take two minutes and removing cannot be undone, and the person has to find the result in the list. PATTERNS P1: without JavaScript the redirect leads to a page with the message.
- **Fix:** Redirect to `/?added=office-2` or `/?removed=photo`. The list opens with a line in a bordered box, role="status": "office-2 is added." or "photo is removed." When it shows and when it leaves is in the table of PQ-01. The name in the address is checked with validName.
- **Code:** app.go (add, remove, printers); web/printers.html
- **Resolution:** Built.
- **Screens:** [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md)

### PQ-05

**A refused field is not marked** · accessibility · this repository · **fixed**

- **Seen:** "A printer with that name exists" stands above the form. The Name field looks as before: no aria-invalid and no red border. Its aria-describedby names only the hint, not the error, and focus is at the top of the page. The same holds for a refused address.
- **Why it matters:** The person has to work out which field is meant, and a screen reader does not say it at the field. DESIGN 4.3 fixes how a refused field looks.
- **Fix:** explain() also returns the field. The message goes under that field in 12.5 px semibold --danger. The field gets aria-invalid, a --danger border, aria-describedby with the ids of the error and of the hint, and autofocus, which needs no script. Busy, failed and unknown stay above the form.
- **Code:** app.go (explain, add); web/add.html; web/style.css
- **Resolution:** Built.
- **Screens:** [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md)

### PQ-06

**Blank and malformed fields get the browser's own bubble** · state · this repository · **fixed**

- **Seen:** Sent blank, the form shows "Please fill out this field." in the browser's style and language, over the hint of the field, and only for the first of the two. For "Office 2" the bubble says "Please match the requested format." and not which format.
- **Why it matters:** The bubble hides the rule it is about and leaves by itself. The app already has a better sentence for each case and never gets to show it.
- **Fix:** novalidate on the form, and a check of both fields in add() before the agent is called: validName, and an IPv4 address with net/netip. A blank or malformed field gets the sentence that explain() has for it, both at once, shown as in PQ-05. Without the check in add() a blank form would wait for the agent and, with the print server down, be told that the change may have been made.
- **Code:** web/add.html (required, pattern); app.go (add)
- **Resolution:** Built. `required` stays, so that a screen reader still says it; `pattern` went, because novalidate switches it off.
- **Screens:** [Add a printer, sent blank](screens/add-err-blank/README.md)

### PQ-07

**A session that ends takes the typed values and the page with it** · state · this repository · **fixed**

- **Seen:** Send the add form after the session has ended: the page is headed "Signed out", with "Nothing was changed." Signing in from there opens the list, not the form, and the name and address are gone. An address like `/printers/office/remove` opened while signed out also ends at the list.
- **Why it matters:** A session lasts 8 hours, so this happens to a page left open. "Signed out" sounds like something the person did.
- **Fix:** "Your session ended, sign in again. Nothing was changed." The Sign in button carries the way back in its own address, `/auth/sign-in?to=…`, with the page to return to: `/`, `/add?name=office-2&address=192.168.1.30` or `/printers/office/remove`. signIn() checks it against these three and puts it in the sign-in cookie that it seals already, callback() redirects there, and GET `/add` fills its fields from the query. The redirect of a signed out GET passes the same `to`, but none for `/`, where scripts/smoke.sh expects the plain address; any other address, such as `/?jobs=office`, returns to `/`. app_test.go:257 changes for `/add` and `/printers/office/remove`.
- **Code:** app.go (signedIn, GET /add); signin.go (signIn, callback); session.go (login)
- **Resolution:** Built, with "Your session ended, sign in again." as the heading and "Nothing was changed." under it. The other sign-in failures carry the way back too. A typed printer name and address can now stand in an address, and so in a proxy's access log.
- **Screens:** [Add a printer, the session had ended](screens/add-session-over/README.md), [Remove a printer, the session had ended](screens/remove-err-session-over/README.md)

### PQ-08

**A change that is done, or that nobody can judge, is shown as refused** · content · this repository · **fixed**

- **Seen:** When someone else has removed the printer, the page says "Not removed" and "That printer is already gone." When the print server did not answer, it says "Not removed" and "It may or may not have made the change: look at the list before trying again." The add form gives the same advice, but its filled button is Add, and the only way to the list is called Cancel.
- **Why it matters:** The heading is what people read. In the first case what they wanted has happened, in the others nobody knows, and the way to find out is not offered.
- **Fix:** Already gone: redirect to `/?removed=office`, the message of PQ-03. No answer: the app reads the list again and lets it decide. The printer is gone (or, for an add, is there with the typed address): it worked, so the message of PQ-03. It is still there (or not there yet): the form or the confirm page with "The print server did not confirm it. Try again." The list cannot be read either: "It may or may not have made the change", with the link "Look at the list" after it, 44 px high. The add form keeps its values, and "Not removed" is no longer said.
- **Code:** app.go (remove, add, explain); web/add.html; web/remove.html
- **Resolution:** Built. The unknown outcome says "Can't reach the print server. It may or may not have made the change.", then the link.
- **Screens:** [Remove a printer, someone else already did](screens/remove-err-gone/README.md), [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md)

### PQ-09

**A refused removal says "Try again" without a way to do it** · usability · this repository · **fixed**

- **Seen:** "Not removed. Another change is running. Try again in a minute." does not name the printer, and its only button is Printers. To try again the person finds the printer, presses Remove and confirms again. The add form in the same case keeps everything.
- **Why it matters:** Four steps for one retry, on a page that does not say what it is about.
- **Fix:** Answer with the confirm page itself, "Remove office?", with the reason in an alert above the question. Remove and Cancel stay where they are. remove() reads the list again for the number of jobs, and what that read shows decides as in PQ-08: a printer that is not in it is gone. If the list cannot be read, the page shows the name and the sentence about devices, and no line about jobs.
- **Code:** app.go (remove); web/remove.html
- **Resolution:** Built. The alert stands above the question's heading.
- **Screens:** [Remove a printer, another change is running](screens/remove-failed/README.md), [Remove a printer, the print server failed](screens/remove-err-failed/README.md)

### PQ-10

**Message pages drop the person and the Sign out button** · consistency · this repository · **fixed**

- **Seen:** After signing in, "No such page", "No such printer" and "Not removed" show a header with only "Print queue", 56 px high instead of 77, as if nobody was signed in.
- **Why it matters:** It reads as having been signed out, next to an action that has just failed.
- **Fix:** message() reads the session, when there is a valid one, and passes the user on. `/signed-out` with a valid session goes to `/`, so that Back after signing in again does not show a name above "Signed out". The header then has the button, and with it its height.
- **Code:** app.go (message, routes)
- **Resolution:** Built.
- **Screens:** [Remove a printer, another change is running](screens/remove-failed/README.md), [Remove a printer, the print server failed](screens/remove-err-failed/README.md), [Remove a printer, someone else already did](screens/remove-err-gone/README.md), [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md), [Remove a printer, the print server is down](screens/remove-down/README.md), [Remove a printer that is gone](screens/remove-unknown/README.md), [A form sent from another site (origin changed in the test)](screens/refused-err-origin/README.md), [No such page](screens/not-found/README.md)

### PQ-11

**On wide screens everything stays in one 640 px column** · layout · this repository · **fixed**

- **Seen:** Cards, forms and messages are 640 px wide at 768, 1280 and 1920 px. Three printers are 1696 px tall at 1280 px, with 320 px empty on each side, and the stopped one starts at 918 px, below the first screen. The fields of the add form are 606 px wide for 32 and 15 characters. The line under the header ends 48 px short of each edge at 768 px and 304 px at 1280 px.
- **Why it matters:** Half of the window is empty while the printer that needs a hand is out of sight. DESIGN 2.1: a centred 920 px block with two columns of 448 px.
- **Fix:** From 80rem main and the header's content are 57.5rem wide, the cards a grid of two columns with a gap of 1.5rem and align-items: start, and the forms 28rem. The header's line runs across the window at every width: no max-width, and the side padding max(1rem, 50% - 20rem) below 80rem and 50% - 28.75rem from there. Tried in the browser: the list is 1321 px tall and the second printer starts beside the first. The third still starts under the taller of the two, so three printers need some scrolling.
- **Code:** web/style.css (header, main, .card); web/printers.html (one element around the cards)
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Printers, the last jobs open](screens/printers-history/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Printers, none yet](screens/printers-empty/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Printers, the print server is down](screens/printers-down/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md) (tablet-768-light, desktop-1280-light), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md) (tablet-768-light, desktop-1280-light), [Add a printer](screens/add/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, sent blank](screens/add-err-blank/README.md) (tablet-768-light, desktop-1280-light), [Add a printer, the name refused](screens/add-bad-name/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, the address refused](screens/add-bad-address/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, the name is taken](screens/add-name-in-use/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, nothing answered](screens/add-not-driverless/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, another change is running](screens/add-busy/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, the print server failed](screens/add-failed/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, the outcome is unknown](screens/add-unknown/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add a printer, the session had ended](screens/add-session-over/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Remove a printer with jobs waiting](screens/remove-waiting/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Remove a printer with nothing waiting](screens/remove-idle/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Remove a printer, another change is running](screens/remove-failed/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Remove a printer, the print server failed](screens/remove-err-failed/README.md) (tablet-768-light, desktop-1280-light), [Remove a printer, someone else already did](screens/remove-err-gone/README.md) (tablet-768-light, desktop-1280-light), [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md) (tablet-768-light, desktop-1280-light), [Remove a printer, the session had ended](screens/remove-err-session-over/README.md) (tablet-768-light, desktop-1280-light), [Remove a printer, the print server is down](screens/remove-down/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Remove a printer that is gone](screens/remove-unknown/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [A form sent from another site (origin changed in the test)](screens/refused-err-origin/README.md) (tablet-768-light, desktop-1280-light), [Signed out](screens/signed-out/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Not allowed: a person outside the group](screens/not-allowed/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sign-in refused by the sign-in server](screens/sign-in-refused/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sign-in failed](screens/sign-in-failed/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sign-in expired](screens/sign-in-expired/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [No such page](screens/not-found/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light)

### PQ-12

**A warning and an error look the same** · visual · this repository · **fixed**

- **Seen:** "toner low" on a printer that prints and "out of paper, cover open: Load A4 paper in tray 2" on one that stopped have the same red bar and the same text; only the pill beside the name differs. Two reasons and the printer's message run on in one line. The reasons arrive with their weight (-warning, -error) and words() cuts it off. Read in the code: a stopped printer with a message and no reason shows neither, because the message is printed inside the reasons.
- **Why it matters:** The reason that needs a hand does not stand out from the one that can wait.
- **Fix:** Each reason on its own line, errors first, and the message after them, when there is a reason or the printer is stopped. An error keeps the red bar, in semibold. A reason that ends in -warning or -report has a bar in --input, which is 3.2:1 on the card in light and 3.7:1 in dark. A reason with no ending, such as offline, counts as an error, except connecting-to-device, which a printer may report for a moment as a job starts and which must not move its card (PQ-02): it has the --input bar and says "Connecting", not "Not answering". Reasons and states start with a capital.
- **Code:** app.go (words); web/printers.html (.Warnings, .Message); web/style.css (.warning, .state)
- **Resolution:** Built. The printer's own message has the bar of its card: red when the printer needs a hand, otherwise grey.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-13

**The address to type on a device breaks in the middle of a word** · content · this repository · **fixed**

- **Seen:** At 390 px every address breaks inside the printer's name: "ipp://print.tailnet.example/printers/o" and "ffice", or "printers/p" and "hoto". At 360 px it breaks inside "printers".
- **Why it matters:** This value is read from the phone and typed on another device. A break inside a word invites a wrong copy.
- **Fix:** A `<wbr>` before "/printers/" and one after it, so that the lines break at the slashes. It is not copied with the text. Tried in the browser at 360 and 390 px.
- **Code:** web/printers.html (code)
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Printers, the last jobs open](screens/printers-history/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md) (phone-390-light, phone-390-dark), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md) (phone-390-light, phone-390-dark), [Printers, a person with a long user name](screens/printers-long-name/README.md) (phone-390-light, phone-360-light)

### PQ-14

**Buttons differ from those of the other apps** · consistency · this repository · **fixed**

- **Seen:** Buttons are 44 px high on every page, where the platform's are 48. Remove is a solid red button on the confirm page, where the design system has a card fill with a 1.5 px red border and red text. Cancel is an underlined word and not an outline button.
- **Why it matters:** The apps sit side by side on one home screen. DESIGN 4.5 and 5 fix these three.
- **Fix:** min-height: 3rem on button and .button. button.danger with --card fill and a 1.5 px --danger border and text; the Remove links on the cards (a.danger) stay as they are. Cancel gets the classes "button quiet", and the rule button.quiet becomes .quiet.
- **Code:** web/style.css (button, button.quiet, button.danger); web/add.html; web/remove.html
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, none yet](screens/printers-empty/README.md), [Printers, the print server is down](screens/printers-down/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Add a printer](screens/add/README.md), [Add a printer, sent blank](screens/add-err-blank/README.md), [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md), [Add a printer, another change is running](screens/add-busy/README.md), [Add a printer, the print server failed](screens/add-failed/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md), [Add a printer, the session had ended](screens/add-session-over/README.md), [Remove a printer with jobs waiting](screens/remove-waiting/README.md), [Remove a printer with nothing waiting](screens/remove-idle/README.md), [Remove a printer, another change is running](screens/remove-failed/README.md), [Remove a printer, the print server failed](screens/remove-err-failed/README.md), [Remove a printer, someone else already did](screens/remove-err-gone/README.md), [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md), [Remove a printer, the session had ended](screens/remove-err-session-over/README.md), [Remove a printer, the print server is down](screens/remove-down/README.md), [Remove a printer that is gone](screens/remove-unknown/README.md), [A form sent from another site (origin changed in the test)](screens/refused-err-origin/README.md), [Signed out](screens/signed-out/README.md), [Not allowed: a person outside the group](screens/not-allowed/README.md), [Sign-in refused by the sign-in server](screens/sign-in-refused/README.md), [Sign-in failed](screens/sign-in-failed/README.md), [Sign-in expired](screens/sign-in-expired/README.md), [No such page](screens/not-found/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-15

**Nothing keeps people from pressing Add twice while it works** · state · this repository · **fixed**

- **Seen:** "The print server asks the printer what it can do. That can take two minutes on slow Wi-Fi." is the last line of the form, in muted text below Add. The server waits up to 160 seconds, and without script the page does not change meanwhile. Read in the code: the call to the agent uses the request's context, so a second press or a closed tab cancels the first call, while the agent may go on. The second press can then answer "Another change is running", or "A printer with that name exists. Remove it first" about the printer that was just added. The agent's source is not in this repository, so what it does is inferred.
- **Why it matters:** Someone who presses Add before reading on sees a page that does nothing, presses again, and may be told to remove what they have just added.
- **Fix:** The sentence moves between the fields and the button: "Adding can take two minutes. Press Add once and keep this page open." The two calls that change something use context.WithoutCancel, so the first one is finished whatever the browser does. On name_in_use, as on no answer (PQ-08), add() reads the list: if that name has the typed address, the answer is `/?added=office-2`, the message of PQ-03.
- **Code:** web/add.html; app.go:133 (add, remove)
- **Resolution:** Built.
- **Screens:** [Add a printer](screens/add/README.md), [Add a printer, sent blank](screens/add-err-blank/README.md), [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md), [Add a printer, another change is running](screens/add-busy/README.md), [Add a printer, the print server failed](screens/add-failed/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md)

### PQ-22

**A long user name breaks the header on a phone** · layout · this repository · **fixed**

- **Seen:** With "alexandra.montgomery" the name and Sign out do not fit beside "Print queue" at 360 or 390 px. The name goes above the button and both start at the left of their block: at 390 px the button ends 157 px short of the edge that Add a printer ends at. The header grows from 77 to 100 px, and at 360 px "Print queue" breaks into two lines.
- **Why it matters:** The header is on every page, and for this person it looks like a fault. DESIGN 9.8: names wrap and are never cut, so an ellipsis is no way out.
- **Fix:** white-space: nowrap on .brand, text-align: right on the header's form and overflow-wrap: anywhere on the name. The name still stands above the button, at the right edge. No fixed height on the header. Tried in the browser at 320, 360 and 390 px.
- **Code:** web/style.css (header, .brand)
- **Resolution:** Built.
- **Screens:** [Printers, a person with a long user name](screens/printers-long-name/README.md)

## Polish

### PQ-16

**Hints sit nearer to the next field than to their own** · visual · this repository · **fixed**

- **Seen:** The label touches its field (0 px), the hint is 14 px below its field, and the next label is 14 px below the hint.
- **Why it matters:** Space should say what belongs together.
- **Fix:** 6 px between label, field and hint, 20 px between the two fields.
- **Code:** web/style.css (label, .meta)
- **Resolution:** Built.
- **Screens:** [Add a printer](screens/add/README.md), [Add a printer, sent blank](screens/add-err-blank/README.md), [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md), [Add a printer, another change is running](screens/add-busy/README.md), [Add a printer, the print server failed](screens/add-failed/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md)

### PQ-17

**Typed text is in another font than the page** · visual · this repository · **fixed**

- **Seen:** The page uses the system font, the two fields compute to Arial in Chromium on Linux: input sets a size and no family.
- **Why it matters:** It shows in every browser whose default for fields is not the system font.
- **Fix:** font: inherit; font-size: 1rem on input.
- **Code:** web/style.css (input)
- **Resolution:** Built.
- **Screens:** [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md), [Add a printer, another change is running](screens/add-busy/README.md), [Add a printer, the print server failed](screens/add-failed/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md)

### PQ-18

**The printer's own address is labelled "Printer"** · content · this repository · **fixed**

- **Seen:** The card says "Printer 192.168.1.20". The add form calls the same value "Address on the home network". The model, which the print agent sends, is not shown.
- **Why it matters:** Two addresses stand on one card and the second label does not say which it is.
- **Fix:** Use the form's label. Show the model beside it when there is one: "HP OfficeJet Pro 9010 series · 192.168.1.20".
- **Code:** web/printers.html
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-19

**The job that prints is counted as waiting** · content · this repository · **fixed**

- **Seen:** "3 jobs waiting" heads one job that is "printing" and two that are "waiting". The confirm page repeats "3 waiting jobs will be lost."
- **Why it matters:** The heading and the first row disagree.
- **Fix:** "1 printing, 2 waiting", and "3 jobs will be lost."
- **Code:** web/printers.html (h3); web/remove.html
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md), [Remove a printer with jobs waiting](screens/remove-waiting/README.md)

### PQ-20

**The refresh is announced twice when the print server is down** · redundancy · this repository · **fixed**

- **Seen:** "This page tries again every 10 seconds." is followed by "Refreshes every 10 seconds." Add a printer stays the filled button, although the form would be refused.
- **Why it matters:** Two sentences for one fact, and the strongest control on the page is the one that cannot work.
- **Fix:** The error is only "Can't reach the print server." The refresh line of PQ-01 says the rest, as in every state. No Add button while the error stands.
- **Code:** app.go (printers); web/printers.html
- **Resolution:** Built.
- **Screens:** [Printers, the print server is down](screens/printers-down/README.md)

### PQ-21

**The link in the header is 23 px high** · accessibility · this repository · **fixed**

- **Seen:** "Print queue" is a link of 83 by 23 px on every page. Every other control is 44 px or more.
- **Why it matters:** On message pages it is the way home that people know from other apps. DESIGN 5 asks for 44 px.
- **Fix:** display: inline-flex; align-items: center; min-height: 2.75rem on .brand.
- **Code:** web/style.css (.brand)
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, none yet](screens/printers-empty/README.md), [Printers, the print server is down](screens/printers-down/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Add a printer](screens/add/README.md), [Add a printer, sent blank](screens/add-err-blank/README.md), [Add a printer, the name refused](screens/add-bad-name/README.md), [Add a printer, the address refused](screens/add-bad-address/README.md), [Add a printer, the name is taken](screens/add-name-in-use/README.md), [Add a printer, nothing answered](screens/add-not-driverless/README.md), [Add a printer, another change is running](screens/add-busy/README.md), [Add a printer, the print server failed](screens/add-failed/README.md), [Add a printer, the outcome is unknown](screens/add-unknown/README.md), [Add a printer, the session had ended](screens/add-session-over/README.md), [Remove a printer with jobs waiting](screens/remove-waiting/README.md), [Remove a printer with nothing waiting](screens/remove-idle/README.md), [Remove a printer, another change is running](screens/remove-failed/README.md), [Remove a printer, the print server failed](screens/remove-err-failed/README.md), [Remove a printer, someone else already did](screens/remove-err-gone/README.md), [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md), [Remove a printer, the session had ended](screens/remove-err-session-over/README.md), [Remove a printer, the print server is down](screens/remove-down/README.md), [Remove a printer that is gone](screens/remove-unknown/README.md), [A form sent from another site (origin changed in the test)](screens/refused-err-origin/README.md), [Signed out](screens/signed-out/README.md), [Not allowed: a person outside the group](screens/not-allowed/README.md), [Sign-in refused by the sign-in server](screens/sign-in-refused/README.md), [Sign-in failed](screens/sign-in-failed/README.md), [Sign-in expired](screens/sign-in-expired/README.md), [No such page](screens/not-found/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-24

**Low ink is called low toner** · content · this repository · **fixed**

- **Seen:** words() turns the general reasons marker-supply-low and marker-supply-empty into "toner low" and "out of toner", for ink printers too. The pictures show how that reads: "toner low" above "Black ink 12%". There the bench sent the toner reason itself.
- **Why it matters:** The person looks for toner in a printer that has none.
- **Fix:** "ink or toner low" and "out of ink or toner" for these two. The two toner reasons stay.
- **Code:** app.go (words)
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-25

**The Remove links all have the same name** · accessibility · this repository · **fixed**

- **Seen:** Three links are called "Remove", one per card, with no label that names the printer.
- **Why it matters:** In a screen reader's list of links they cannot be told apart, and the action cannot be undone.
- **Fix:** aria-label="Remove {{.Name}}" on the link.
- **Code:** web/printers.html
- **Resolution:** Built.
- **Screens:** [Printers](screens/printers/README.md), [Printers, the last jobs open](screens/printers-history/README.md), [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md), [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md), [Printers, a person with a long user name](screens/printers-long-name/README.md)

### PQ-26

**The address field asks for a keypad that may have no dot** · usability · this repository · **fixed**

- **Seen:** The field has inputmode="decimal". On an iPhone that keypad shows the decimal sign of the phone's region, which can be a comma. An IPv4 address needs three dots. Not tried on a device.
- **Why it matters:** Where the keypad has a comma, the address cannot be typed.
- **Fix:** Remove the attribute.
- **Code:** web/add.html (address)
- **Resolution:** Built.
- **Screens:** [Add a printer](screens/add/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, sent blank](screens/add-err-blank/README.md) (phone-390-light, phone-390-dark), [Add a printer, the name refused](screens/add-bad-name/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, the address refused](screens/add-bad-address/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, the name is taken](screens/add-name-in-use/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, nothing answered](screens/add-not-driverless/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, another change is running](screens/add-busy/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, the print server failed](screens/add-failed/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add a printer, the outcome is unknown](screens/add-unknown/README.md) (phone-390-light, phone-390-dark, phone-360-light)

### PQ-27

**A failure sends people to a log they may not be able to open** · content · this repository · **fixed**

- **Seen:** "The print server could not do it. Try again; its log says why." is the answer to a failed add and to a failed removal.
- **Why it matters:** Members of the group use this page. The log is on the print server.
- **Fix:** "The print server could not do it. Try again in a minute." It fits both forms.
- **Code:** app.go (explain: cups_failed, cups_unreachable)
- **Resolution:** Built.
- **Screens:** [Add a printer, the print server failed](screens/add-failed/README.md), [Remove a printer, the print server failed](screens/remove-err-failed/README.md)

## Screens

| Screen | Route | Screenshots | critical | major | minor | polish |
|---|---|---|---|---|---|---|
| [Printers](screens/printers/README.md) | `/` | 7 | 0 | 2 | 4 | 5 |
| [Printers, the last jobs open](screens/printers-history/README.md) | `/` | 7 | 0 | 2 | 4 | 5 |
| [Printers, the refresh stopped](screens/printers-stopped-refresh/README.md) | `/?refresh=off` | 3 | 0 | 0 | 0 | 0 |
| [Printers, none yet](screens/printers-empty/README.md) | `/` | 7 | 0 | 1 | 2 | 1 |
| [Printers, the print server is down](screens/printers-down/README.md) | `/` | 7 | 0 | 1 | 2 | 2 |
| [Printers, right after a printer was added (the bench does not add the new one to the list)](screens/printers-after-add/README.md) | `/` | 4 | 0 | 2 | 5 | 5 |
| [Printers, right after a printer was removed (the bench keeps it in the list)](screens/printers-after-remove/README.md) | `/` | 4 | 0 | 2 | 5 | 5 |
| [Add a printer](screens/add/README.md) | `/add` | 7 | 0 | 0 | 3 | 3 |
| [Add a printer, sent blank](screens/add-err-blank/README.md) | `/add` | 4 | 0 | 0 | 4 | 3 |
| [Add a printer, the name refused](screens/add-bad-name/README.md) | `/add` | 7 | 0 | 0 | 4 | 4 |
| [Add a printer, the address refused](screens/add-bad-address/README.md) | `/add` | 7 | 0 | 0 | 4 | 4 |
| [Add a printer, the name is taken](screens/add-name-in-use/README.md) | `/add` | 7 | 0 | 0 | 4 | 4 |
| [Add a printer, nothing answered](screens/add-not-driverless/README.md) | `/add` | 7 | 0 | 0 | 4 | 4 |
| [Add a printer, another change is running](screens/add-busy/README.md) | `/add` | 7 | 0 | 0 | 3 | 4 |
| [Add a printer, the print server failed](screens/add-failed/README.md) | `/add` | 7 | 0 | 0 | 3 | 5 |
| [Add a printer, no answer and not in the list](screens/add-unconfirmed/README.md) | `POST /add` | 3 | 0 | 0 | 0 | 0 |
| [Add a printer, the outcome is unknown](screens/add-unknown/README.md) | `/add` | 7 | 0 | 0 | 4 | 4 |
| [Add a printer, the session had ended](screens/add-session-over/README.md) | `/add` | 7 | 0 | 0 | 3 | 1 |
| [Remove a printer with jobs waiting](screens/remove-waiting/README.md) | `/printers/[name]/remove` | 7 | 0 | 0 | 2 | 2 |
| [Remove a printer with nothing waiting](screens/remove-idle/README.md) | `/printers/[name]/remove` | 7 | 0 | 0 | 2 | 1 |
| [Remove a printer, another change is running](screens/remove-failed/README.md) | `/printers/[name]/remove` | 7 | 0 | 0 | 4 | 1 |
| [Remove a printer, the print server failed](screens/remove-err-failed/README.md) | `/printers/[name]/remove` | 4 | 0 | 0 | 4 | 2 |
| [Remove a printer, someone else already did](screens/remove-err-gone/README.md) | `/printers/[name]/remove` | 4 | 0 | 0 | 4 | 1 |
| [Remove a printer, no answer and still in the list](screens/remove-err-unconfirmed/README.md) | `POST /printers/office/remove` | 3 | 0 | 0 | 0 | 0 |
| [Remove a printer, the outcome is unknown](screens/remove-err-unknown/README.md) | `/printers/[name]/remove` | 4 | 0 | 0 | 4 | 1 |
| [Remove a printer, the session had ended](screens/remove-err-session-over/README.md) | `/printers/[name]/remove` | 4 | 0 | 0 | 3 | 1 |
| [Remove a printer, the print server is down](screens/remove-down/README.md) | `/printers/[name]/remove` | 7 | 0 | 0 | 3 | 1 |
| [Remove a printer that is gone](screens/remove-unknown/README.md) | `/printers/[name]/remove` | 7 | 0 | 0 | 3 | 1 |
| [A form sent from another site (origin changed in the test)](screens/refused-err-origin/README.md) | `/add` | 4 | 0 | 0 | 3 | 1 |
| [Signed out](screens/signed-out/README.md) | `/signed-out` | 7 | 0 | 1 | 2 | 1 |
| [Not allowed: a person outside the group](screens/not-allowed/README.md) | `/auth/callback` | 7 | 0 | 1 | 2 | 1 |
| [Sign-in refused by the sign-in server](screens/sign-in-refused/README.md) | `/auth/callback` | 7 | 0 | 1 | 2 | 1 |
| [Sign-in failed](screens/sign-in-failed/README.md) | `/auth/callback` | 7 | 0 | 0 | 2 | 1 |
| [Sign-in expired](screens/sign-in-expired/README.md) | `/auth/callback` | 7 | 0 | 0 | 2 | 1 |
| [No such page](screens/not-found/README.md) | `/no-such-page` | 7 | 0 | 0 | 3 | 1 |
| [Printers, a person with a long user name](screens/printers-long-name/README.md) | `/` | 4 | 0 | 2 | 4 | 5 |
