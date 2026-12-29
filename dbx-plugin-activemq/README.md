# ActiveMQ Console

Browse, send, move and purge ActiveMQ Classic (5.x/6.x) queues and topics from DBX.

The plugin talks to the broker's embedded **web console over HTTP** (Jolokia,
`/api/jolokia/` by default) through a Go sidecar — no JMX-RMI required. Text
messages, browsing and all management operations go over Jolokia; **BytesMessage
sends take the broker's STOMP connector** (see below), because Jolokia has no
byte-message operation.

## Features (P0 baseline)

| Area | Features |
|------|----------|
| Overview | uptime, memory/store usage bars, queue/topic/connection/consumer counts, health |
| Destinations | queue & topic lists with pending / consumers / enqueued / dequeued / memory %, search, DLQ badge |
| Messages | browse (read-only, **newest first**) with JMS selector filter, closable bottom panel, detail drawer (body / JMS headers / properties), copy body — **BytesMessage bodies render too**: UTF-8-decodable previews show as text, anything else as a hex dump (offset / hex / ASCII) with total length and the 255-byte preview cap labeled |
| Operations | send text (Jolokia) or **BytesMessage** (STOMP, UTF-8 or Base64 body) with custom properties, **send history with one-click resend**, **bulk delete** (checkbox multi-select + gated Delete button, one confirmation for the whole selection), move (DLQ recovery), purge, single-message delete, create/delete destination |
| Safety | every destructive action shows a confirmation dialog with the impact (message count / destination) |

Evidence for each capability, the protocol decisions, and known degradations are
tracked in `.pi/skills/activemq-web-console/` (function matrix + protocol appendix).

## Verified behaviour (2026-12, ActiveMQ 5.19.9 default config + 6.2.0)

- Jolokia endpoint: `POST http://<host>:8161/api/jolokia/` with **Basic auth**.
- An **`Origin` header is required** (`<cors><strict-checking/>` in the stock
  `jolokia-access.xml`); GET is rejected by default — the sidecar always POSTs
  with an `Origin`/`Referer` header.
- Stock `jolokia-access.xml` denies `terminateJVM`, `gc`, `stop`, etc.; the
  plugin only uses `read`/`search`/`browse`/`sendTextMessage`/`purge`/
  `removeMessage`/`moveMessageTo`/`addQueue`/`removeQueue`/`addTopic`/`removeTopic`.
- The REST `MessageServlet` (`/api/message/*`) is **commented out by default** in
  5.19.9 — the plugin does not depend on it.
- Overloaded MBean operations (`browse`, `sendTextMessage`) must be called with a
  qualified signature (`browse()`, `sendTextMessage(java.lang.String)`).
- Jolokia `search` only pattern-matches when the pattern contains a wildcard
  (`…,destinationType=Queue,*`); plain patterns return an empty list.
- Sending to a non-existent destination creates it (mirrors JMS producer
  semantics); browsing one returns an empty list instead of an error.
- **BytesMessage send**: `DestinationViewMBean` only offers `sendTextMessage`
  (AMQ-3889 is still open), so the sidecar publishes over the broker's STOMP
  transport connector — a `SEND` frame with `content-length` is what ActiveMQ's
  `LegacyFrameTranslator` turns into an `ActiveMQBytesMessage`. The send waits
  for the broker's `RECEIPT`, so a rejected send surfaces as an error.
- Both send paths take the broker's default delivery mode (NON-PERSISTENT on
  6.2.0) and auto-create the destination; JMS properties become STOMP headers
  (reserved frame fields such as `destination`/`content-length`/`receipt` are
  dropped from user properties).
- The STOMP connector must be enabled on the broker (stock config:
  `stomp://0.0.0.0:61613`, configurable as `stomp_port`/`stomp_ssl` in the
  connection's advanced settings). If it is unreachable the send **fails with an
  explicit error** — it never silently degrades to a text message.
- **BytesMessage browse content**: JMX `browse()` reports no `Text` for a
  BytesMessage — only `BodyLength` + `BodyPreview` (first **255 bytes**,
  broker-imposed). The drawer decodes the preview as UTF-8 when it is clean
  text, otherwise renders an xxd-style hex dump; the copy button switches
  between text and base64. The full payload is still not available via JMX;
  consumers receive the complete bytes.
- **Send history**: recorded after **every** send (success *and* failure — a
  failed send keeps the payload so it can be fixed and retried without
  retyping), through the host `storage` KV (`plugin-data/<id>` — the sandbox
  forbids `localStorage`; needs the `host.storage` permission, without it no
  history is ever kept). Entries carry destination, kind, type, encoding,
  body, properties and an `ok`/`failed` status (shown as ✓/✗ in previews;
  the dedupe key ignores status, so retrying the same payload flips failed →
  ok instead of duplicating). Capped at 20 (a body over 128 KB is not
  recorded because it could not be resent faithfully). Two surfaces:
  - the **send dialog** lists sends to *that* destination (connection + kind
    + destination scoped) and **refills the newest entry by default**, so a
    repeat send is open → Send; the picker refills for editing and *Resend*
    sends the stored payload as-is. Picking the first option (the blank
    template, labelled “默认”) restores the default body `{}` — the same
    value the form starts with — instead of leaving it empty. Sends are
    **sticky**: OK runs the send
    and shows a ✓/✗ status line inside the dialog — only Cancel or an
    outside click closes it;
  - the **list view** has a global *Send history* dialog (wide, newest
    first) with every recorded send on the connection, each row showing its
    status badge and offering *Refill* (open the dialog with the entry
    loaded) or one-click *Resend*, which updates the row in place — no need
    to find the queue first.
- **Bulk delete**: the destination lists have a checkbox column (header
  select-all with an indeterminate state, scoped to the currently filtered
  rows) and a Delete button that stays disabled until something is checked.
  One confirmation covers the whole selection (count + first names), then
  one `deleteDestination` call per item; a partial failure does not abort the
  rest — failed destinations stay checked and are surfaced in a toast so
  they can be retried directly.
- **Bottom message panel**: a *Close* button dismisses it entirely (drop the
  selection); clicking a queue row again reopens it with a fresh browse — the
  resized height persists across close/reopen. The browse list is **sorted
  newest-first by JMSTimestamp before the 200-row truncation**, so the view
  keeps the newest messages instead of the oldest 200. Jolokia returns
  `JMSTimestamp` as an ISO-8601 instant (not a number), which the sort
  parser handles explicitly.
- Two bugs surfaced while adding it and are fixed here: custom properties were
  always dropped (they were read from the modal *after* `close()` detached it,
  so the list was always empty), and the body was `.trim()`ed, which silently
  changed a bytes payload that legitimately ends in whitespace.
- **Sticky header paint order**: the message-panel header cells overlap row
  content unless the sticky `th` has its own `z-index` — row cells with
  `opacity < 1` (the `.muted` timestamp/correlation columns) create stacking
  contexts and, at `z-index: auto`, paint over the header in tree order.
  Fixed with `z-index: 1` on `th`; `tests/header-overlap.check.mjs` guards it
  by asserting `elementFromPoint` at every header cell resolves to the `th`.

## Develop

```bash
npm install --global @dbx-app/plugin-cli
dbx-plugin dev --path . --port 5190     # dev host, no DBX desktop needed
GOARCH=amd64 dbx-plugin package .       # windows-x64 .dbxp candidate
```

Backend tests (unit tests are hermetic; the integration suite needs a broker
and is skipped unless asked for):

```bash
cd backend
go test ./                                 # frame codec, version resolution
ACTIVEMQ_IT=1 go test -run Integration ./   # + live broker (STOMP + Jolokia)
# ACTIVEMQ_HOST/PORT/STOMP_PORT/USER/PASS override 127.0.0.1:8161/61613 admin
cd ..
node --test                                 # UI send-history helpers (extracted
                                            # from ui/index.html, no DOM needed)
node tests/ui-dialog.smoke.mjs              # full dialog flows (needs jsdom:
                                            # npm i --no-save jsdom)
node tests/header-overlap.check.mjs         # sticky-header paint-order guard
                                            # (needs puppeteer-core + Chrome:
                                            # npm i --no-save puppeteer-core)
```

> On a 32-bit Go toolchain, set `GOARCH=amd64`: the bundled Go SDK does not
> build for `386` (`constant 4294967295 overflows int`).

### Linux (DBX Docker/web host) package

`dbx-plugin package` refuses cross-target builds ("Native plugin target does
not match build host"). The `.dbxp` format itself is target-agnostic (zip +
per-file sha256 `checksums.json`), so build the sidecar with Go's native
cross-compilation and assemble the candidate with the bundled script:

```bash
cd backend
# point GOWORK at the CLI's bundled SDK (same trick the CLI uses)
GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /tmp/activemq .
cd ..
python3 scripts/package-linux.py /tmp/activemq --target linux-x64
# → dist/com.zhjfs.activemq-<version>-linux-x64.dbxp (+ .artifact.json)

# linux-arm64 (e.g. DBX container on an ARM host): same flow, GOARCH=arm64
cd backend
GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o /tmp/activemq-arm64 .
cd ..
python3 scripts/package-linux.py /tmp/activemq-arm64 --target linux-arm64
# → dist/com.zhjfs.activemq-<version>-linux-arm64.dbxp (+ .artifact.json)
```

`--target` defaults to `linux-x64`; the script validates the ELF `e_machine`
against the requested target (62 = x86-64, 183 = aarch64), so a mismatched
binary is rejected instead of shipped under the wrong name.

The script mirrors the CLI's packaging exactly: same whitelist, same
manifest rewrite (`entrypoints.backend.executable` → `bin/<target>/<name>`,
obsolete `protocol_versions`/`transport` dropped), same `checksums.json` and
`artifact.json` schemas — verified byte-level against a CLI-built package.
The binary is a static ELF (x86-64 or aarch64 per target), so it runs in any
matching DBX container.

Credentials are stored by DBX (password field uses `binding: "secret"` →
Secret Store) and never written to config, context, events or logs; sidecar
stdout carries only JSON-RPC frames (logs go to stderr).

## Layout

```
manifest.json        # identity, version (sidecar reports it at startup), permissions, contributions
dbx-plugin.toml      # packaging whitelist + backend binary name
backend/             # Go sidecar: Jolokia client + STOMP publisher + activemq/* RPC methods
ui/index.html        # workbench UI (vanilla, DBX theme tokens, zh-CN/en)
.pi/skills/activemq-web-console/   # requirement baseline: function matrix + protocol evidence
```

## Release

1. Tag + GitHub Release; the generated workflow builds unsigned candidates.
2. Open a candidate PR against `t8y2/dbx-store:main` (see the plugin dev guide).
3. Source stays in this repository; `.dbxp` artifacts are not committed.
