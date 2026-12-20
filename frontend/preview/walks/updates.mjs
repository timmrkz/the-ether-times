// The walk of Updates against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which runs main's build and reads
// the channels from a server of signed builds of its own: Check says
// Checking at the click and then where the build stands, the channel
// list names main and the pull request open, a pick looks at once and
// the pull request's build comes in by itself until Relaunch is offered,
// with the dot on Updates in the sidebar saying so, and main picked
// again leaves nothing to relaunch. With GitHub's API down, the list
// still names the pull request and the line says GitHub did not answer.
// See The walks in docs/TESTING.md.
//
//   node preview/walks/updates.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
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
function expect(ok, what) {
  if (!ok) throw new Error(what);
}
// The line that says where the build stands, its head and what is under
// it, and the button at its end.
const standing = () =>
  page.evaluate(() => {
    const row = [...document.querySelectorAll("section .item")].find((r) => r.querySelector(".words .head"));
    return { head: row?.querySelector(".head")?.textContent.trim(), says: row?.querySelector(".words .small")?.textContent.trim(), act: row?.querySelector("button.act")?.textContent.trim() };
  });
const standsAs = (head, act) =>
  until(
    ([head, act]) => {
      const row = [...document.querySelectorAll("section .item")].find((r) => r.querySelector(".words .head"));
      return row?.querySelector(".head")?.textContent.trim() === head && row?.querySelector("button.act")?.textContent.trim() === act;
    },
    [head, act],
  );
// The dot on Updates in the sidebar, by its classes, "" with none.
const railDot = () => page.evaluate(() => document.querySelector('button[aria-label="Updates"] .dot')?.className ?? "");

try {
  await page.addInitScript(() => localStorage.setItem("sidebar", "closed"));
  await page.goto(url);
  await page.evaluate(() => window.__listening);

  say("Updates opens from the foot of the sidebar with the build running, the channel it follows and Check");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Updates", exact: true }).click();
  await page.mouse.move(700, 300);
  const channel = page.locator('button.pick[aria-label="Channel"]');
  await channel.waitFor();
  await settled();
  expect((await page.locator("section .version").textContent()).trim() === "0.4.0-main.1111111", "Updates does not name the build running");
  expect((await channel.textContent()).trim() === "Branch main", `the channel followed reads ${await channel.textContent()}`);

  say("Check says Checking at the click, before the Go side answers, and then that the build running is main's newest");
  await page.evaluate(() => window.__hold("CheckForUpdates"));
  const check = page.locator("section .item button.act");
  await check.click();
  expect((await check.textContent()).trim() === "Checking", `Check says ${await check.textContent()} at the click`);
  await page.evaluate(() => window.__release("CheckForUpdates"));
  await standsAs("Up to date", "Check");
  expect((await railDot()) === "", `up to date, the dot on Updates in the sidebar is ${await railDot()}`);

  say("The channel list names main and the pull request open, and the pull request picked shows at once and is looked under");
  await channel.click();
  const options = await page.locator('[role="option"]').allInnerTexts();
  expect(options.map((o) => o.trim()).join(" / ") === "Branch main / PR #20", `the channel list reads ${options.join(" / ")}`);
  await page.evaluate(() => window.__hold("FollowChannel"));
  await page.locator('[role="option"]', { hasText: "PR #20" }).click();
  await until(() => document.querySelector('button.pick[aria-label="Channel"]')?.textContent.trim() === "PR #20");
  expect((await check.textContent()).trim() === "Checking", `picked, the button says ${await check.textContent()} before the Go side answers`);
  await page.evaluate(() => window.__release("FollowChannel"));

  say("The pull request's build comes in by itself, the page offers Relaunch with its version, and the dot on Updates in the sidebar says a build is ready");
  await standsAs("A newer build is ready", "Relaunch");
  const ready = await standing();
  expect(ready.says.startsWith("0.4.0-pr20.2222222."), `ready, the page says ${JSON.stringify(ready)}`);
  await until(() => document.querySelector('button[aria-label="Updates"] .dot')?.classList.contains("ready"));

  say("Main picked again leaves nothing to relaunch, and the dot goes");
  await channel.click();
  await page.locator('[role="option"]', { hasText: "Branch main" }).click();
  await standsAs("Up to date", "Check");
  await until(() => !document.querySelector('button[aria-label="Updates"] .dot'));
  await settled();

  say("With GitHub's API down, Check still lists the pull request it named last, and the line says GitHub did not answer");
  await page.evaluate(() => fetch("/github/down", { method: "POST" }));
  await check.click();
  const unlisted = "GitHub did not answer which pull requests are open, so the list is from its last answer.";
  await until((unlisted) => [...document.querySelectorAll("section .item .words .small")].some((e) => e.textContent.includes(unlisted)), unlisted);
  await channel.click();
  const down = await page.locator('[role="option"]').allTextContents();
  expect(down.map((o) => o.trim()).join(" / ") === "Branch main / PR #20", `with GitHub down the channel list reads ${down.join(" / ")}`);
  await page.keyboard.press("Escape");

  say("GitHub up again, Check says nothing more of it");
  await page.evaluate(() => fetch("/github/up", { method: "POST" }));
  await check.click();
  await until((unlisted) => {
    const row = [...document.querySelectorAll("section .item")].find((r) => r.querySelector(".words .head"));
    return row?.querySelector(".head")?.textContent.trim() === "Up to date" && !row.textContent.includes(unlisted);
  }, unlisted);
  await settled();

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shown = await page.evaluate(() => document.querySelector("section")?.innerText.replace(/\s+/g, " ").slice(0, 300)).catch(() => "");
  console.error(`walk: the page shows ${shown}`);
  await browser.close();
  process.exit(1);
}
await browser.close();
