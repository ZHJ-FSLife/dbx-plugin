// Send-dialog smoke test (needs jsdom, which is deliberately not a repo
// dependency — install it next to this file to run it):
//
//   npm i --no-save jsdom && node tests/ui-dialog.smoke.mjs
//
// Covers what the pure helper tests cannot: the dialog actually opens, a send
// carries the custom properties and the untrimmed body, sends are sticky
// (the dialog stays open until Cancel/outside click), both outcomes land in
// the history with an ok/failed status, refill + one-click resend round-trip
// the same payload, and the global history dialog resends in place.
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
let failNextSend = false;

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
    if (method === "activemq/destinations") return { items: [
      { name: "orders", pending: 3, consumers: 1, enqueued: 10, dequeued: 7 },
      { name: "payments", pending: 0, consumers: 0, enqueued: 2, dequeued: 2 },
      { name: "events", pending: 1, consumers: 1, enqueued: 5, dequeued: 4 },
    ] };
    if (method === "activemq/deleteDestination") {
      const name = params.destination;
      if (name === "events") throw new Error("broker refused");
      return { success: true };
    }
    if (method === "activemq/browse") return { messages: [], truncated: false, total: 0 };
    if (method === "activemq/send") {
      if (failNextSend) { failNextSend = false; throw new Error("boom: send refused"); }
      return { success: true };
    }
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
const closeMask = async () => {
  const mask = $(".modal-mask");
  if (mask) mask.dispatchEvent(new window.Event("click", { bubbles: true }));
  await sleep(10);
};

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
assert.equal(storedHistory[0].status, "ok", "successful send must be recorded as ok");
// sticky: success must NOT close the dialog; an outside click must.
assert.ok($(".modal-mask"), "dialog closed after a successful send");
assert.equal($("#send-status").hidden, false, "status line not shown after send");
assert.ok($("#send-status").textContent.includes("✓"), "success status missing");
await closeMask();
assert.equal(window.document.querySelector(".modal-mask"), null, "outside click did not close the dialog");

// ---- 2. reopen: history present, refill + resend (still sticky) ----
window.sendDialog({ name: "orders" });
await sleep(30);
const select = $("#send-history");
assert.equal(select.options.length, 2, "history entry missing from the dropdown");
assert.ok(!select.options[1].textContent.includes("orders"), "sidebar preview must not repeat the destination");
assert.ok(select.options[1].textContent.includes("hello history"), "option preview lacks the body");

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
assert.ok($(".modal-mask"), "dialog closed after resend (must stay sticky)");
await closeMask();

// ---- 3. reopen: the newest entry is refilled by default ----
window.sendDialog({ name: "orders" });
await sleep(30);
assert.equal($("[data-field=destination]").value, "orders", "destination not prefilled on open");
assert.equal($("[data-field=body]").value, body, "body not prefilled on open");
assert.equal($("#prop-rows .prop-row").querySelectorAll("input")[0].value, "prio", "properties not prefilled on open");
assert.equal($("#send-history").value, "0", "prefilled entry not selected in the dropdown");
assert.equal($("#history-resend").disabled, false, "resend disabled despite default refill");

// the first option is the blank template: picking it restores the default body
const histSel = $("#send-history");
histSel.value = "";
histSel.dispatchEvent(new window.Event("change"));
assert.equal($("[data-field=body]").value, "{}", "blank template must restore the default body {}");
assert.equal($("#prop-rows").children.length, 0, "blank template did not clear properties");
assert.equal($("[data-field=type]").value, "text", "blank template did not reset the type");
assert.equal($("[data-field=destination]").value, "orders", "blank template must keep the destination");
assert.ok($("#history-resend").disabled, "resend must be disabled on the blank template");
// restore the prefill for the failure test below
histSel.value = "0";
histSel.dispatchEvent(new window.Event("change"));

// ---- 4. a failed send is recorded too, with status=failed ----
$("[data-field=body]").value = "will fail\n";
failNextSend = true;
$('.modal-mask [data-act="ok"]').click();
await sleep(60);
assert.equal(storedHistory.length, 2, "failed send was not recorded");
const failedEntry = storedHistory.find((e) => e.status === "failed");
assert.ok(failedEntry, "no entry with status=failed");
assert.equal(failedEntry.body, "will fail\n", "failed entry stores a different payload");
assert.ok($("#send-status").textContent.includes("✗"), "failure status missing");
assert.ok($("#send-status").textContent.includes("boom"), "failure message not surfaced");
assert.ok($(".modal-mask"), "dialog closed after a failed send (must stay sticky)");
// retry the same payload → flips to ok, no duplicate
failNextSend = false;
$('.modal-mask [data-act="ok"]').click();
await sleep(60);
assert.equal(storedHistory.length, 2, "retry of a failed payload must dedupe");
assert.equal(storedHistory.filter((e) => e.status === "failed").length, 0, "retry did not flip failed → ok");
await closeMask();

// ---- 5. global history: open from the list view, one-click resend in place ----
const entryCount = storedHistory.length;
window.globalHistoryDialog();
await sleep(30);
const histItems = document.querySelectorAll(".hist-item");
assert.equal(histItems.length, entryCount, "global history rows do not match stored entries");
assert.ok(histItems[0].textContent.includes("orders"), "global history row lacks destination");
assert.ok(histItems[0].textContent.includes("成功"), "global history row lacks a status badge");
$('.hist-item [data-act="resend"]').click();
await sleep(60);

const all2 = rpcCalls.filter((c) => c.method === "activemq/send");
assert.equal(all2.length, 5, "global resend did not send");
assert.equal(JSON.stringify(all2[4].params.destination), JSON.stringify(all2[0].params.destination), "global resend went to another destination");
assert.equal(storedHistory.length, entryCount, "global resend must dedupe, not duplicate");
assert.ok($(".modal-mask"), "global history dialog closed after resend (must stay open)");
await closeMask();

console.log("SMOKE OK — sends:", all2.length, "| history entries:", storedHistory.length);

// ---- 6. bottom panel: queue row opens it, Close hides it, row opens it again ----
document.querySelector('nav button[data-view="queues"]').click();
await sleep(60);
assert.ok(!$(".msg-panel"), "panel must not be open before a queue is selected");
const queueRow = document.querySelector("#rows tr.selectable");
assert.ok(queueRow, "queue row missing");
queueRow.click();
await sleep(60);
assert.ok($(".msg-panel"), "queue click did not open the panel");
$("#panel-close").click();
await sleep(30);
assert.ok(!$(".msg-panel"), "Close did not hide the panel");
document.querySelector("#rows tr.selectable").click();
await sleep(60);
assert.ok($(".msg-panel"), "panel did not reopen from the queue row after Close");

console.log("SMOKE OK — panel close/reopen works");

// ---- 7. bulk delete: checkboxes, gated button, partial failure ----
const rows7 = document.querySelectorAll("#rows tr.selectable");
assert.equal(rows7.length, 3, "expected 3 destination rows");
const bulkBtn = $("#bulk-delete");
assert.ok(bulkBtn, "bulk delete button missing");
assert.ok(bulkBtn.disabled, "bulk delete must start disabled");

// select-all header checkbox checks every visible row
const checkAll = $("#check-all");
checkAll.checked = true;
checkAll.dispatchEvent(new window.Event("change"));
assert.equal(bulkBtn.disabled, false, "button must enable after select-all");
assert.equal(document.querySelectorAll("#rows [data-check]:checked").length, 3, "select-all did not check all rows");

// uncheck one row via its own checkbox → button stays on, header goes indeterminate
const eventsBox = document.querySelector('#rows [data-check="events"]');
eventsBox.checked = false;
eventsBox.dispatchEvent(new window.Event("click"));
assert.equal(bulkBtn.disabled, false, "button must stay enabled with 2 of 3 checked");
assert.equal(checkAll.indeterminate, true, "header must be indeterminate with a partial selection");

// uncheck the rest → button gates again
document.querySelectorAll("#rows [data-check]:checked").forEach((box) => {
  box.checked = false;
  box.dispatchEvent(new window.Event("click"));
});
assert.ok(bulkBtn.disabled, "button must disable when nothing is checked");

// select all three and delete: events fails on the broker, the rest must go through
checkAll.checked = true;
checkAll.dispatchEvent(new window.Event("change"));
assert.equal($("#bulk-delete").disabled, false, "button must enable with rows checked");
$("#bulk-delete").click();
await sleep(30);
assert.ok($(".modal-mask"), "bulk delete must ask for confirmation first");
assert.ok($(".modal-mask .impact").textContent.includes("3"), "confirmation must state the selection count");
$('.modal-mask [data-act="ok"]').click();
await sleep(60);

const dels = rpcCalls.filter((c) => c.method === "activemq/deleteDestination");
assert.deepEqual(dels.map((c) => c.params.destination).sort(), ["events", "orders", "payments"], "bulk delete did not issue one call per selection");
// orders + payments were deleted (selection dropped); events failed and stays checked
assert.equal(document.querySelectorAll("#rows [data-check]:checked").length, 1, "only the failed destination must stay checked");
assert.equal($("#bulk-delete").disabled, false, "button must stay enabled while the failed selection remains");
assert.ok($("#toast-root").textContent.includes("broker refused"), "partial failure must be surfaced");
console.log("SMOKE OK — bulk delete");
