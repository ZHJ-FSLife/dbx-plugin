// Regression guard for the sticky message-panel header: row cells with
// .muted (opacity<1) create stacking contexts and used to paint OVER the
// z-index:auto sticky th in tree order — the middle two headers visibly
// overlapped scrolling content. Loads the real UI in headless Chrome, scrolls
// rows under the header and asserts elementFromPoint at each header cell
// resolves to the th itself.
//
//   npm i --no-save puppeteer-core && node tests/header-overlap.check.mjs
import fs from "node:fs";
import path from "node:path";

let puppeteer;
try {
  ({ default: puppeteer } = await import("puppeteer-core"));
} catch {
  console.log("SKIP: puppeteer-core not installed (npm i --no-save puppeteer-core)");
  process.exit(0);
}
if (!fs.existsSync("C:/Program Files/Google/Chrome/Application/chrome.exe")) {
  console.log("SKIP: Chrome not found");
  process.exit(0);
}

const CHROME = "C:/Program Files/Google/Chrome/Application/chrome.exe";
const html = fs.readFileSync(path.join(import.meta.dirname, "..", "ui", "index.html"), "utf8");
const tmp = path.join(import.meta.dirname, "..", ".header-overlap.html");
fs.writeFileSync(tmp, html);
const url = "file:///" + tmp.replace(/\\/g, "/");

const browser = await puppeteer.launch({ executablePath: CHROME, headless: "new" });
const page = await browser.newPage();
await page.setViewport({ width: 1280, height: 800 });

await page.evaluateOnNewDocument(() => {
  const messages = Array.from({ length: 60 }, (_, i) => ({
    messageId: `ID:message-${i}:1:1`,
    timestamp: Date.now() - i * 60000,
    correlationId: `corr-${i}`,
    priority: 4,
    body: `payload body line ${i} — the quick brown fox jumps over the lazy dog`,
  }));
  window.dbxPlugin = {
    ready: Promise.resolve(),
    locale: "zh-CN",
    context: { connectionId: "conn-1" },
    capabilities: {},
    onContext: () => {},
    copy: async () => {},
    storage: { get: async () => null, set: async () => {} },
    invoke: async (method) => {
      if (method === "activemq/overview") return { broker: {} };
      if (method === "activemq/destinations") return { items: [{ name: "orders", pending: 60, consumers: 1, enqueued: 60, dequeued: 0 }] };
      if (method === "activemq/browse") return { messages, truncated: false, total: messages.length, exists: true };
      return {};
    },
  };
});

await page.goto(url, { waitUntil: "networkidle0" });
await new Promise((r) => setTimeout(r, 300));
await page.click('nav button[data-view="queues"]');
await new Promise((r) => setTimeout(r, 300));
await page.click("#rows tr.selectable");
await new Promise((r) => setTimeout(r, 300));

const results = await page.evaluate(() => {
  const scroll = document.querySelector(".msg-scroll");
  scroll.scrollTop = 300; // force rows under the sticky header
  return [...document.querySelectorAll(".msg-panel thead th")].map((th) => {
    const rect = th.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    return {
      th: th.textContent.trim().slice(0, 12),
      zIndex: getComputedStyle(th).zIndex,
      hitIsTh: hit === th || th.contains(hit),
      hit: hit?.tagName + "." + (hit?.className || ""),
    };
  });
});
console.log(JSON.stringify(results, null, 1));
await browser.close();
fs.rmSync(tmp, { force: true });

const broken = results.filter((r) => !r.hitIsTh);
if (broken.length) {
  console.error(`FAIL: ${broken.length}/${results.length} header cells are covered by row content:`);
  broken.forEach((r) => console.error(`  ${r.th} → hit ${r.hit}`));
  process.exit(1);
}
console.log(`OK — ${results.length}/${results.length} sticky header cells paint above rows`);
