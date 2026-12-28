// Unit tests for the send-history helpers embedded in ui/index.html.
// The block is extracted verbatim from the shipped UI (markers below), so the
// tests exercise the real code rather than a copy.
//
//   node --test tests/
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const html = fs.readFileSync(path.join(__dirname, "..", "ui", "index.html"), "utf8");
const block = html.match(/\/\/ ==== SendHistory BEGIN[\s\S]*?\/\/ ==== SendHistory END/);
assert.ok(block, "SendHistory block not found in ui/index.html");
const SendHistory = vm.runInNewContext(`${block[0]}\n; SendHistory;`);

const entry = (overrides = {}) => ({
  at: "2026-12-26T11:05:00.000Z",
  connectionId: "conn-1",
  kind: "Queue",
  destination: "orders",
  type: "text",
  encoding: "utf8",
  body: "hello",
  properties: { prio: "high" },
  ...overrides,
});

test("push prepends the newest entry", () => {
  const list = SendHistory.push([], entry());
  assert.equal(list.length, 1);
  assert.equal(list[0].destination, "orders");
});

test("push is deduplicated by content and moves the duplicate to the front", () => {
  const first = entry({ body: "one" });
  const second = entry({ body: "two" });
  let list = SendHistory.push([], first);
  list = SendHistory.push(list, second);
  list = SendHistory.push(list, entry({ body: "one" })); // resend of the first
  // Array.from (not .map): the list comes from a vm realm, and strict deep
  // equality rejects arrays whose prototype is another realm's Array.prototype.
  assert.deepEqual(Array.from(list, (e) => e.body), ["one", "two"]);
});

test("push keeps at most MAX_ENTRIES entries", () => {
  let list = [];
  for (let i = 0; i < SendHistory.MAX_ENTRIES + 5; i += 1) {
    list = SendHistory.push(list, entry({ body: `body-${i}` }));
  }
  assert.equal(list.length, SendHistory.MAX_ENTRIES);
  assert.equal(list[0].body, `body-${SendHistory.MAX_ENTRIES + 4}`); // newest first
  assert.equal(list[list.length - 1].body, "body-5"); // oldest survivors
});

test("push drops bodies too large to resend faithfully", () => {
  const huge = entry({ body: "x".repeat(SendHistory.MAX_BODY + 1) });
  const list = SendHistory.push([entry()], huge);
  assert.equal(list.length, 1);
  assert.equal(list[0].body, "hello");
});

test("push does not mutate the input list", () => {
  const original = [entry({ body: "one" })];
  const snapshot = [...original];
  const next = SendHistory.push(original, entry({ body: "two" }));
  assert.deepEqual(original, snapshot);
  assert.notEqual(next, original);
});

test("push tolerates a corrupted stored value", () => {
  assert.deepEqual(SendHistory.push(null, entry()).length, 1);
  assert.deepEqual(SendHistory.push(undefined, entry()).length, 1);
  assert.deepEqual(SendHistory.push([entry()], null), [entry()]);
  assert.deepEqual(SendHistory.push([entry()], { body: 42 }), [entry()]);
});

test("key separates entries that differ in type, encoding, destination or properties", () => {
  const base = entry();
  assert.notEqual(SendHistory.key(base), SendHistory.key(entry({ type: "bytes" })));
  assert.notEqual(SendHistory.key(base), SendHistory.key(entry({ encoding: "base64" })));
  assert.notEqual(SendHistory.key(base), SendHistory.key({ ...base, destination: "other" }));
  assert.notEqual(SendHistory.key(base), SendHistory.key({ ...base, properties: { prio: "low" } }));
  assert.equal(SendHistory.key(base), SendHistory.key(entry()));
});

test("preview renders a status mark, date-time, destination, type and a bounded body", () => {
  const at = new Date("2026-12-26T11:05:00.000Z");
  const p = (n) => String(n).padStart(2, "0");
  const stamp = `${p(at.getMonth() + 1)}-${p(at.getDate())} ${p(at.getHours())}:${p(at.getMinutes())}`;
  const short = SendHistory.preview(entry({ type: "bytes", body: "line1\nline2" }));
  assert.equal(short, `✓ ${stamp} · orders · bytes · line1 line2`);
  const failed = SendHistory.preview(entry({ status: "failed" }));
  assert.ok(failed.startsWith("✗ "), "failed entry must be marked");
  const noDest = SendHistory.preview(entry(), 80, false);
  assert.ok(!noDest.includes("orders"), "destination must be droppable for the sidebar preview");
  assert.ok(noDest.includes("hello"), "body lost when the destination is dropped");
  const compact = SendHistory.compact(entry({ body: "y".repeat(100) }));
  assert.ok(compact.length < 40, `compact preview must stay short, got ${compact.length}`);
  assert.ok(compact.endsWith("…"), "long body must be ellipsised in the sidebar");
  assert.ok(!compact.includes("orders"), "compact preview must not repeat the destination");
  assert.ok(SendHistory.compact(entry({ status: "failed" })).startsWith("✗ "), "compact must carry the status mark");

  const long = SendHistory.preview(entry({ body: "y".repeat(100) }), 10);
  assert.ok(long.endsWith("…"));
  assert.ok(long.includes("yyyyyyyyyy"));
  assert.ok(!long.includes("y".repeat(11)));
});

test("preview survives a missing timestamp or body", () => {
  assert.ok(SendHistory.preview({ destination: "q", body: "" }).includes("--:--"));
  assert.ok(SendHistory.preview({ destination: "q", body: "" }).endsWith("· text ·"));
});
test("status is not part of the dedupe key: a retry flips failed to ok", () => {
  const failed = entry({ status: "failed" });
  const ok = entry({ status: "ok", at: "2026-12-26T12:00:00.000Z" });
  assert.equal(SendHistory.key(failed), SendHistory.key(ok), "status must not split dedupe");
  const list = SendHistory.push([failed], ok);
  assert.equal(list.length, 1, "retry of the same payload must replace, not duplicate");
  assert.equal(list[0].status, "ok");
  assert.equal(list[0].at, "2026-12-26T12:00:00.000Z");
});
test("scope filters by connection, kind and destination independently", () => {
  const list = [
    entry({ destination: "orders" }),
    entry({ destination: "payments", connectionId: "conn-2" }),
    entry({ destination: "orders", kind: "Topic" }),
    entry({ destination: "other" }),
  ];
  const byDest = SendHistory.scope(list, { connectionId: "conn-1", kind: "Queue", destination: "orders" });
  assert.deepEqual(Array.from(byDest, (e) => e.destination), ["orders"]);
  const byConn = SendHistory.scope(list, { connectionId: "conn-1" });
  assert.equal(byConn.length, 3, "conn-2 entry must be excluded");
  const all = SendHistory.scope(list, {});
  assert.equal(all.length, 4);
  assert.equal(SendHistory.scope(null, {}).length, 0);
});
