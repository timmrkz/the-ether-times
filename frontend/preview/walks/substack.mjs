// The walk of a brief handed to Substack against the real Go side,
// through the bridge in cmd/ethertimes-app/bridge_test.go, with the
// clipboard, the browser and the publication's feed stood in for: with
// Substack picked in Settings, Publish says Copy subject, then Copy
// email, then Mark sent, its arrow offers each again, and Mark sent,
// with no post on the feed, asks first and marks the brief sent only
// after the yes. Nothing goes through Kit. See The walks in
// docs/TESTING.md.
//
//   node preview/walks/substack.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, webkit } from "playwright";

const url = process.argv[2];
if (!url) throw new Error("the walk needs the bridge's address");
const browser = await (process.env.WALKBROWSER === "webkit" ? webkit : chromium).launch({
  executablePath: process.env.WALKEXECUTABLE || undefined,
});
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
const errors = [];
page.on("pageerror", (e) => errors.push(String(e)));
let step = "opening";
const say = (what) => {
  step = what;
  console.log(`walk: ${what}`);
};
const until = (fn, arg) => page.waitForFunction(fn, arg);
const settled = () => page.evaluate(() => window.__settled());
async function press(key) {
  await page.keyboard.press(key);
  await settled();
}
function expect(ok, what) {
  if (!ok) throw new Error(what);
}
const called = (name) => page.evaluate((name) => window.__calls.filter((c) => c.name === name && !c.failed).length, name);
const mainHalf = () => page.evaluate(() => document.querySelector(".pane .head .split > button:not(.pick)")?.textContent.trim() ?? "");

try {
  await page.addInitScript(() => {
    try {
      localStorage.setItem("sidebar", "closed");
    } catch {
      // The email's frame has no storage.
    }
  });
  await page.goto(url);
  await page.evaluate(() => window.__listening);

  say("Substack is picked in Settings under Send through, and its address typed beside it, and both are kept");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.getByRole("combobox", { name: "Send through", exact: true }).click();
  await page.locator('[role="option"]', { hasText: "Substack" }).click();
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "send_through" && c.args?.[1] === "substack" && !c.failed));
  await page.getByRole("textbox", { name: "Substack address", exact: true }).fill("theethertimes.substack.com");
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "substack_address" && !c.failed));
  await settled();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);

  say("Collect, and one story taken into the brief and drafted");
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).click();
  await until(() => Number(document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent) === 6);
  await page.locator('.today .tabs [data-tab="left out"]').click();
  const h = await page.locator(".today .rows .row .headline").first().textContent();
  await page.locator(".today .rows .row").first().click();
  await until((h) => document.querySelector(".pane .headline")?.textContent === h, h);
  await press("a");
  await press("Escape");
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await until(() => document.querySelectorAll('.today .rows .row[data-drafted="true"]').length === 1);

  say("The preview's Publish says Copy subject, its arrow offers Copy subject, Copy email and Mark sent, and nothing offers a test");
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("p");
  await until(() => document.querySelector(".pane .head .split > button:not(.pick)")?.textContent.trim() === "Copy subject");
  await page.getByRole("combobox", { name: "What to copy", exact: true }).click();
  const offered = await page.evaluate(() => [...document.querySelectorAll('[role="option"]')].map((o) => o.textContent.trim()));
  expect(
    ["Copy subject", "Copy email", "Mark sent"].every((w) => offered.some((o) => o.startsWith(w))) && !offered.some((o) => o.includes("test")),
    `the arrow offers ${offered.join(", ")}`,
  );
  await press("Escape");

  say("Copy subject copies it, the button goes on to Copy email, and the head says Subject copied");
  await page.locator(".pane .head .split > button:not(.pick)").click();
  await until(() => document.querySelector(".pane .head .split > button:not(.pick)")?.textContent.trim() === "Copy email");
  await until(() => document.querySelector(".pane .head .status")?.textContent.includes("Subject copied"));
  expect((await called("CopySubject")) === 1, "Copy subject was not asked once");

  say("Copy email, with a check failing (one story where Settings asks for 8 to 12), names it in the box first, and Cancel copies nothing");
  await page.locator(".pane .head .split > button:not(.pick)").click();
  await page.locator("dialog", { hasText: "Copy the email anyway?" }).waitFor();
  expect(await page.locator("dialog .failed li").count() === 1, "the box does not name the failing check");
  await page.locator("dialog button", { hasText: "Cancel" }).click();
  await until(() => !document.querySelector("dialog[open]"));
  expect((await called("CopyEmail")) === 0, "Cancel copied the email");

  say("Copy email, said yes to in the box, copies it, and the button goes on to Mark sent");
  await page.locator(".pane .head .split > button:not(.pick)").click();
  await page.locator("dialog button", { hasText: "Copy email" }).click();
  await until(() => document.querySelector(".pane .head .split > button:not(.pick)")?.textContent.trim() === "Mark sent");
  expect((await called("CopyEmail")) === 1, "Copy email was not asked once");

  say("Mark sent finds no post on the feed and asks first, and Cancel marks nothing");
  await page.locator(".pane .head .split > button:not(.pick)").click();
  await page.locator("dialog", { hasText: "Mark the brief sent?" }).waitFor();
  await page.locator("dialog button", { hasText: "Cancel" }).click();
  await until(() => !document.querySelector("dialog[open]"));
  expect((await mainHalf()) === "Mark sent", `after Cancel the button says ${await mainHalf()}`);

  say("Mark sent, said yes to in the box, marks the brief sent, read only, and nothing went through Kit");
  await page.locator(".pane .head .split > button:not(.pick)").click();
  await page.locator("dialog button.danger", { hasText: "Mark sent" }).click();
  await until(() => document.querySelector(".pane .head .split > button:not(.pick)")?.textContent.trim() === "Sent");
  await until(() => document.querySelector(".pane .head .status")?.textContent.startsWith("Sent"));
  expect((await called("Publish")) === 0 && (await called("TestEmail")) === 0, "something went through Kit");
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".pane .head button")].every((b) => b.textContent.trim() !== "On the web")),
    "On the web is offered for a brief marked sent without its page",
  );

  const failed = await page.evaluate(() => window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`));
  expect(failed.length === 0, `calls failed: ${failed.join("; ")}`);
  expect(errors.length === 0, `the page threw: ${errors.join("; ")}`);
  console.log("walk: done");
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shown = await page
    .evaluate(() => ({
      pane: document.querySelector(".pane")?.textContent.replace(/\s+/g, " ").trim().slice(0, 400) ?? null,
      calls: window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`),
    }))
    .catch((e) => String(e));
  console.error(`walk: the page showed ${JSON.stringify(shown)}`);
  if (errors.length > 0) console.error(`walk: the page threw: ${errors.join("; ")}`);
  const shot = join(tmpdir(), "substack-walk-failed.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
