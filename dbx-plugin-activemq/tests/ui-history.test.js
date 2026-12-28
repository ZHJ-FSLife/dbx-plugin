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

test("preview renders time, destination, type and a bounded single-line body", () => {
  const at = new Date("2026-12-26T11:05:00.000Z");
  const time = `${String(at.getHours()).padStart(2, "0")}:${String(at.getMinutes()).padStart(2, "0")}`;
  const short = SendHistory.preview(entry({ type: "bytes", body: "line1\nline2" }));
  assert.equal(short, `${time} · orders · bytes · line1 line2`);

  const long = SendHistory.preview(entry({ body: "y".repeat(100) }), 10);
  assert.ok(long.endsWith("…"));
  assert.ok(long.includes("yyyyyyyyyy"));
  assert.ok(!long.includes("y".repeat(11)));
});

test("preview survives a missing timestamp or body", () => {
  assert.ok(SendHistory.preview({ destination: "q", body: "" }).includes("--:--"));
  assert.ok(SendHistory.preview({ destination: "q", body: "" }).endsWith("· text ·"));
});
