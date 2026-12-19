# Changelog

What changed in each Phat release, newest first, kept to what a user would
notice or needs to act on. Longer notes for each version are on the
[releases page](https://github.com/denmojo/phat/releases). Phat is a fork of
[Pat](https://github.com/la5nta/pat); Pat's own history is in
`debian/changelog`.

## Unreleased

- Added: the running version shows at the foot of the mailbox sidebar and
  opens the About box.

## 0.1.10 (2026-12-14)

- Fixed: with Connect through Pat (`connect_via`) set, a scheduled connect
  now goes through Pat, the same as a connect from the Connect dialog.
  Before, every scheduled connect ran in Phat, which Winlink's production
  servers refuse. A connect alias the job names is looked up in Phat's
  aliases first. If Pat isn't running, the job is skipped and the log
  says so; it never falls back to a direct connect. With the setting
  empty, scheduled connects run in Phat as before. Settings, Schedule
  says which way they go.

## 0.1.9 (2026-12-12)

- Added: the new-version dialog shows the release's "Before you upgrade"
  notes, when a release has them.
- Changed: golang.org/x/net moves to v0.65.0, which fixes GO-2026-7051 and
  GO-2026-7052. Phat does not use either affected package from that module.
- Security: Phat is built with Go 1.27.5, which fixes six known
  vulnerabilities in the Go 1.27.4 standard library.
- Fixed: connect through Pat (`connect_via`) works with Pat v1.1.0, which
  refused Phat's connect and disconnect with 405. Phat now sends them as
  POST, which Pat v1.1.0 and every earlier Pat release accept.
- Security: a Winlink form, an attached HTML file or another web page open
  in the browser can no longer post mail, delete or move messages, save
  settings or make other changes through Phat's web port. Phat refuses
  such cross-site requests. Forms still post their data. Ported from Pat
  v1.1.0.
- Changed: `/api/connect` and `/api/disconnect` still accept GET. A request
  to either, of any method, that the browser marks as coming from another
  website is now refused: a link, an image or a script there can no longer
  start or stop a session. Bookmarks, curl, scripts and an older Phat
  relaying through this one send no such mark and are unaffected.
- Security: a form submits only when it was opened from Phat's composer,
  so another website cannot post forms to Phat. A form left open across a
  restart of Phat has to be reopened.
- Changed: at most 16 forms can be open at once. Each one can be submitted
  for 24 hours after it was opened.
- Fixed: text such as `<var name>` typed into a form field stays as typed
  in the message.
- Security: Phat keeps at most the last eight submitted forms. It refuses
  a form larger than 1 MB, or one whose message would be kept as more than
  4 MB, so submitted forms hold at most 32 MB.
- Security: a form or an attached HTML file can no longer read Phat's
  answers to its requests. Ported from Pat v1.1.0.
- Fixed: a form that took more than about two minutes to fill in failed on
  submit with "named cookie not present". Phat no longer uses a cookie to
  match the form to the message being written. Ported from Pat v1.1.0.
- Fixed: forms can save their data again, such as the "Save form data"
  button on ICS-214A. Ported from Pat v1.1.0.
- Fixed: forms that keep values in the browser's storage, such as the
  Field Situation Report, stopped filling in position, date and time. They
  work again, though the stored values last only while the form is open.
  Ported from Pat v1.1.0.
- Fixed: the ICS-213 form and others put the text `{var MsgSender}` into
  the message instead of your call sign. Ported from Pat v1.1.0.
- Fixed: forms that name the form server's address in a way other than the
  two usual spellings now post back to Phat. Ported from Pat v1.1.0.
- Fixed: when saving settings failed, the error came with a stray "OK"
  after it. A failed connect had the same fault. Ported from Pat v1.1.0.
- Fixed: the size up to which an outgoing message's form data is held in
  memory was 10 KB, not the intended 10 MB. Ported from Pat v1.1.0.
- Checked, with no change needed: Pat v1.1.0 stopped sending a message
  whose attachment failed. Phat already refused it.
- Checked, with no change needed: Pat v1.1.0 fixed replies built from a
  text-only form, which lost the message being answered. Phat's template
  page already finds it. A test now holds it to that.
- Checked, with no change needed: Pat v1.1.0 fixed how its message list
  escapes a message ID. Phat's list shows it as text.

## 0.1.8 (2026-12-05)

- Added: an About button at the foot of Settings. It opens a box that says
  what Phat is and which version is running, with links to that version's
  release notes, to all releases, to the source, the issue tracker, the
  changelog and the license. The version comes from the running server.
- Added: Settings, Schedule builds a job in plain words. Pick when it runs
  (every 15 or 30 minutes, hourly, every few hours, daily, or chosen days at
  a time) and how it connects (telnet, AX.25, VARA, ARDOP, PACTOR, or a saved
  connection), and the page shows what will run and the next three times.
  The raw cron and command boxes are still there under Custom, and existing
  jobs save back unchanged.
- Fixed: the Schedule hint suggested `@every 1h`, which the scheduler never
  accepted and skipped. Custom now flags a schedule the scheduler would skip,
  and two jobs on the same schedule, before saving.
- Changed: the WebSocket library moves to a gorilla/websocket commit that
  fixes GO-2026-6278, a weak random source for the WebSocket mask key.

## 0.1.7 (2026-11-18)

A security release. By default Phat's web port answers only on the machine it
runs on. If you set `http_addr` so other devices can reach it, update now.

- Fixed: a request to the web port could read a message file from outside
  the mailbox. The attachment route and both form routes took the
  `in-reply-to` value as a path under the mailbox without checking it, so a
  value containing `../` reached other folders. Each route now refuses a path
  that leaves the mailbox. Ported from Pat v1.0.1.
- Changed: the routes that serve HTML forms and attachments send a
  `Content-Security-Policy: sandbox` header, so a form or an attached HTML
  file can't act as Phat's own page in the browser. Ported from Pat v1.0.1.
- Changed: Go libraries updated to the versions Pat v1.0.1 uses.
- Checked, with no change needed: Pat v1.0.1 also sandboxed its template
  editor, which placed template text into the page as HTML. Phat's editor
  writes that text as text. A test now holds it to that.

## 0.1.6 (2026-11-08)

- Added: a Drafts folder. Save draft keeps unfinished mail where nothing
  ever sends it.
- Added: the composer minimizes to a bar so you can read the mailbox behind
  it.

## 0.1.5 (2026-10-19)

- Added: capital `C` connects again with the last connection, same mode and
  same route. Lowercase `c` still opens Connect.
- Changed: the macOS downloads are signed, notarized disk images.
- Fixed: typing a position by hand in Position report sent the cursor to
  Close after every keystroke, and a browser location that arrived late
  overwrote what you typed.
- Fixed: Caps Lock turned `c` into a quick connect and `r` into Reply all.
- Security: `golang.org/x/net` updated and the release built with current
  Go, which fixed 13 known vulnerabilities the 0.1.4 builds carried.

## 0.1.4 (2026-10-07)

- Added: download a message as B2F, EML or plain text, from the toolbar or
  with `d`. Several selected messages download as one zip.
- Added: the first downloadable builds. Linux on amd64 and arm64, Windows on
  amd64, macOS on Apple silicon and Intel, and a Docker image at
  `ghcr.io/denmojo/phat`.
- Added: Phat's own logo, in the browser tab and in notifications.

## 0.1.3 (2026-10-06)

- Removed: Pat's Winlink API key, at the request of Pat's maintainer. Until
  Phat has a key of its own it can't download the RMS gateway list, create a
  Winlink account or set a password recovery email. The README says what to
  use instead.
- Added: connect through a running Pat, with Pat's session shown in Phat's
  own page. On first run beside a Pat install, Phat asks whether to do so.
- Added: `phat templates from-pat` and `phat rmslist --from-pat` copy Pat's
  current forms and RMS list.
- Changed: the web port is 8081, so Phat starts beside Pat with no flags.
- Changed: Update forms runs in Pat when Phat uses Pat's forms.

## 0.1.2 (2026-10-05)

- Added: an Edit button on a message waiting in the Outbox. Send replaces
  the queued copy, and a refused send or a Discard leaves the original as it
  was.
- Added: `n` starts a new message from an open message, as it did from the
  list.

## 0.1.1 (2026-10-01)

- Added: keyboard shortcuts across the mailbox. Press `?` for the list.
- Added: the up and down arrows in an open message step to the previous and
  next message.

## 0.1.0 (2026-10-01)

- First release.
