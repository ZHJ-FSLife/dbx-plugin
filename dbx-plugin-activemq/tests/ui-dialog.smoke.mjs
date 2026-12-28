// Send-dialog smoke test (needs jsdom, which is deliberately not a repo
// dependency — install it next to this file to run it):
//
//   npm i --no-save jsdom && node tests/ui-dialog.smoke.mjs
//
// Covers what the pure helper tests cannot: the dialog actually opens, a send
// carries the custom properties and the untrimmed body, the history entry is
// recorded, and refill + one-click resend round-trip the same payload.
import fs from "node:fs";
import path from "node:path";
import assert from "node:assert/strict";

let JSDOM;
try {
  ({ JSDOM } = await import("jsdom"));
} catch {
  console.log("SKIP: jsdom not installed (npm i --no-save jsdom)");
  process.exit(0);
}

const html = fs.readFileSync(path.join(import.meta.dirname, "..", "ui", "index.html"), "utf8");

const rpcCalls = [];
const storageWrites = [];
let storedHistory = null;

const dbxPlugin = {
  ready: Promise.resolve(),
  locale: "zh-CN",
  context: { connectionId: "conn-1" },
  capabilities: { storage: true },
  storage: {
    get: async (key) => (key === "sendHistory" ? storedHistory : null),
    set: async (key, value) => { if (key === "sendHistory") { storedHistory = value; storageWrites.push(value); } },
  },
  onContext: () => {},
  copy: async () => {},
  invoke: async (method, params) => {
    rpcCalls.push({ method, params });
    if (method === "activemq/overview") return { broker: { BrokerName: "smoke" } };
    if (method === "activemq/destinations") return { items: [] };
    if (method === "activemq/browse") return { messages: [], truncated: false, total: 0 };
    if (method === "activemq/send") return { success: true };
    throw new Error(`unexpected invoke ${method}`);
  },
};

const dom = new JSDOM(html, {
  url: "http://localhost/",
  runScripts: "dangerously",
  beforeParse(window) { window.dbxPlugin = dbxPlugin; },
});
const { window } = dom;
const { document } = window;
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const $ = (sel) => document.querySelector(sel);

await sleep(80);
assert.ok(!$(".error-banner"), `boot failed: ${$(".error-banner")?.textContent}`);

// ---- 1. first send (text + property + trailing newline in the body) ----
const body = "hello history\n";
window.sendDialog({ name: "orders" });
await sleep(30);
assert.ok($(".modal-mask"), "send dialog did not open");
assert.equal($("#send-history").options.length, 1, "expected an empty history dropdown");
assert.ok($("#history-resend").disabled, "resend must start disabled");

$("[data-field=destination]").value = "orders";
$("[data-field=body]").value = body;
$("#add-prop").click();
const row = $("#prop-rows .prop-row");
row.querySelectorAll("input")[0].value = "prio";
row.querySelectorAll("input")[1].value = "high";
$('.modal-mask [data-act="ok"]').click();
await sleep(60);

const first = rpcCalls.filter((c) => c.method === "activemq/send");
assert.equal(first.length, 1, "first send did not reach the sidecar");
assert.equal(first[0].params.body, body, "body was altered before sending");
assert.equal(JSON.stringify(first[0].params.properties), JSON.stringify({ prio: "high" }), "custom properties were dropped");
assert.equal(storedHistory?.length, 1, "history entry was not recorded");
assert.equal(storedHistory[0].body, body, "history stored a different body");

// ---- 2. reopen: history present, refill + resend ----
window.sendDialog({ name: "orders" });
await sleep(30);
const select = $("#send-history");
assert.equal(select.options.length, 2, "history entry missing from the dropdown");
assert.ok(select.options[1].textContent.includes("orders"), "option preview lacks destination");

select.value = "0";
select.dispatchEvent(new window.Event("change"));
assert.equal($("[data-field=destination]").value, "orders", "destination not refilled");
assert.equal($("[data-field=body]").value, body, "body not refilled");
assert.equal($("#prop-rows .prop-row").querySelectorAll("input")[0].value, "prio", "properties not refilled");
assert.equal($("#encoding-field").hidden, true, "encoding must stay hidden for a text entry");

// switch the refilled entry to bytes: encoding block must appear
$("[data-field=type]").value = "bytes";
$("[data-field=type]").dispatchEvent(new window.Event("change"));
assert.equal($("#encoding-field").hidden, false, "encoding block did not appear for bytes");
$("[data-field=type]").value = "text";
$("[data-field=type]").dispatchEvent(new window.Event("change"));

assert.equal($("#history-resend").disabled, false, "resend stayed disabled after selection");
$("#history-resend").click();
await sleep(60);

const all = rpcCalls.filter((c) => c.method === "activemq/send");
assert.equal(all.length, 2, "resend did not send");
assert.equal(JSON.stringify(all[1].params), JSON.stringify(all[0].params), "resend payload differs from the original send");
assert.equal(storedHistory.length, 1, "identical resend must dedupe, not duplicate");
assert.equal(window.document.querySelector(".modal-mask"), null, "dialog stayed open after resend");

console.log("SMOKE OK — sends:", all.length, "| history entries:", storedHistory.length);
