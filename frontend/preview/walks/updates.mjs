// The walk of Updates against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which runs main's build and reads
// the channels from a server of signed builds of its own: Check says
// Checking at the click and then where the build stands, the channel
// list names main and the pull request open, a pick looks at once and
// the pull request's build comes in by itself until Relaunch is offered,
// with the dot on Updates in the sidebar saying so, and main picked
// again leaves nothing to relaunch. A newer commit GitHub builds says how
// long it still takes, with the rule of Check that far. With GitHub's API down, the list
// still names the pull request and Up to date turns into GitHub not
// answering, in the colour of a warning. The icon beside Check turns
// it over to a build made on this Mac and back, from a builder of the
// walk's own whose build never ends, and back from it the channel list
// never says no build yet of a pull request that has one. A build that did
// not go in as the app quit says why under the line, beside Relaunch too,
// until Check or a pick.
// See The walks in docs/TESTING.md.
//
//   node preview/walks/updates.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { iconStands, launch, lineEnds } from "../walk-browser.mjs";

const url = process.argv[2];
if (!url) throw new Error("the walk needs the bridge's address");
const browser = await launch();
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
    return { head: row?.querySelector(".head")?.textContent.trim(), says: row?.querySelector(".words .small")?.textContent.trim(), act: row?.querySelector(".split > button")?.textContent.trim() };
  });
const standsAs = (head, act) =>
  until(
    ([head, act]) => {
      const row = [...document.querySelectorAll("section .item")].find((r) => r.querySelector(".words .head"));
      return row?.querySelector(".head")?.textContent.trim() === head && row?.querySelector(".split > button")?.textContent.trim() === act;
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
  const check = page.locator("section .item .split > button:not(.flip)");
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
  const went = await lineEnds(page, "section .item .split");
  await page.evaluate(() => window.__release("FollowChannel"));

  say("The pull request's build comes in by itself, the page offers Relaunch with its version once the rule of the download has ended, and the dot on Updates in the sidebar says a build is ready");
  await standsAs("The build of PR #20 is ready", "Relaunch");
  expect((await went()).endsWith("fades, Relaunch"), `the line of the download and the button went ${await went()}`);
  const ready = await standing();
  expect(ready.says.startsWith("0.4.0-pr20.2222222."), `ready, the page says ${JSON.stringify(ready)}`);
  await until(() => document.querySelector('button[aria-label="Updates"] .dot')?.classList.contains("ready"));

  say("A build that did not go in as the app quit is found again and offers Relaunch, and says why it did not go in under that, issue 580");
  const why = () => page.evaluate(() => document.querySelector("section .item .note")?.textContent.trim() ?? "");
  const notIn = "The last update did not go in: the app was opened again, so it was left as it is.";
  const saysWhy = () => until((notIn) => document.querySelector("section .item .note")?.textContent.trim() === notIn, notIn);
  expect((await why()) === "", `with nothing gone wrong the page notes ${await why()}`);
  await page.evaluate(() => fetch("/step/wrong", { method: "POST" }));
  // Check for Updates in the app menu, since the page's button is Relaunch.
  await page.evaluate(() => fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "main.EtherTimes.CheckForUpdates", args: [] }) }));
  await saysWhy();
  await standsAs("The build of PR #20 is ready", "Relaunch");

  say("Main picked again leaves nothing to relaunch, and the dot and the note go");
  await channel.click();
  await page.locator('[role="option"]', { hasText: "Branch main" }).click();
  await standsAs("Up to date", "Check");
  await until(() => !document.querySelector('button[aria-label="Updates"] .dot'));
  await settled();
  expect((await why()) === "", `picked, the page still notes ${await why()}`);

  say("A newer commit GitHub builds says how long it still takes, and the rule along the foot of Check fills that far while Check can still be pressed, as Tim asked on 27 December 2026");
  await page.evaluate(() => fetch("/github/build", { method: "POST" }));
  await check.click();
  await standsAs("A newer commit is being built", "Check");
  const coming = await standing();
  expect(coming.says.startsWith("9f8e7d6. About 4 minutes left. "), `with a newer commit being built the page says ${JSON.stringify(coming)}`);
  // Two minutes on the Mac after a wait of 25 seconds, of six in all.
  const filled = () => page.evaluate(() => Number(document.querySelector("section .item .split .done")?.style.width.match(/\* ([\d.]+)\)/)?.[1] ?? -1));
  await until(() => / 0\.[1-9]/.test(document.querySelector("section .item .split .done")?.style.width ?? ""));
  expect(Math.abs((await filled()) - 0.4) < 0.01, `the rule of Check is ${await filled()} full, want 0.4`);
  expect(await check.isEnabled(), "Check cannot be pressed while GitHub builds a newer commit");
  await page.evaluate(() => fetch("/github/built", { method: "POST" }));
  await check.click();
  await standsAs("Up to date", "Check");
  await until(() => !document.querySelector("section .item .split .rule-frame"));
  await settled();

  say("With GitHub's API down, Check still lists the pull request it named last, and Up to date turns into GitHub not answering");
  await page.evaluate(() => fetch("/github/down", { method: "POST" }));
  await check.click();
  const unlisted = "GitHub not answering";
  await until((unlisted) => [...document.querySelectorAll("section .item .words .head.warned")].some((e) => e.textContent.trim() === unlisted), unlisted);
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

  say("The icon beside Check says how a newer build comes. It stands right of the word, at the end of the row, and never moves as the word changes. One click turns it over to the laptop at once, with no list, and builds here, and one more, while the build runs, ends it and looks on GitHub again, as Tim asked on 21 December 2026, issue 418");
  const way = page.locator("section .item .flip");
  const wayIs = (label) => until((l) => document.querySelector("section .item .flip")?.getAttribute("aria-label") === l, label);
  await wayIs("Update from GitHub. Switch to Build on this Mac");
  const stood = await iconStands(page, "section .item .split");
  expect(stood.startsWith("right "), `the icon beside Check stands ${stood}, want it on the right, the end that stays put`);
  await page.evaluate(() => window.__hold("SetUpdateMode"));
  await way.click();
  await wayIs("Build on this Mac. Switch to Update from GitHub");
  expect((await check.textContent()).trim() === "Checking", `turned over, the button says ${await check.textContent()} before the Go side answers`);
  expect((await page.locator('[role="option"]').count()) === 0, "the icon beside Check opened a list");
  await page.evaluate(() => window.__release("SetUpdateMode"));
  await until(() => document.querySelector("section .item .split > button")?.textContent.trim() === "Building");
  const stands = await iconStands(page, "section .item .split");
  expect(stands === stood, `beside Building the icon stands ${stands}, and beside Check it stood ${stood}`);
  // Turned over again, what moves the two icons and where the one coming
  // in stands are read in the frame after the click. On macOS 27.3 the icon
  // stopped below the edge of its half and Tim saw none, on 23 December
  // 2026, most likely since WebKit there moves a transform and an opacity
  // apart from the page, see Split.svelte. No engine a walk runs in does
  // that, so what the icons move by is held.
  const rolled = await way.evaluate((half) => {
    half.click();
    return new Promise((done) =>
      requestAnimationFrame(() => {
        const moves = half.getAnimations({ subtree: true }).flatMap((a) => a.effect.getKeyframes().flatMap((k) => Object.keys(k)));
        const by = [...new Set(moves)].filter((k) => !["offset", "computedOffset", "easing", "composite"].includes(k)).join();
        const [a, b] = [half, half.querySelector(".lucide-arrow-down-to-line")].map((e) => e.getBoundingClientRect());
        done({ by, low: (b.top + b.bottom - a.top - a.bottom) / 2 });
      }),
    );
  });
  expect(rolled.by === "top", `the icons roll by ${rolled.by || "nothing"}, want top alone, which the page itself moves`);
  expect(rolled.low > 1, `the arrow comes in ${rolled.low} px below the middle of its half, want it to roll in from below`);
  await wayIs("Update from GitHub. Switch to Build on this Mac");
  // Once they have rolled, the arrow stands alone in the middle of its half.
  await until(() => {
    const half = document.querySelector("section .item .flip");
    const icons = [...half.querySelectorAll("svg")];
    if (icons.length !== 1 || half.getAnimations({ subtree: true }).length > 0) return false;
    const [a, b] = [half, icons[0]].map((e) => e.getBoundingClientRect());
    return Math.abs(a.top + a.bottom - b.top - b.bottom) <= 1 && Math.abs(a.left + a.right - b.left - b.right) <= 1;
  });
  await standsAs("Up to date", "Check");
  await settled();

  say("Back from Build on this Mac, the channel list open while GitHub's builds are still looked for names every channel alone, never no build yet of a pull request whose build came out meanwhile, and stays the same once they are read, as Tim saw it flash on 24 December 2026");
  const every = "Branch main / PR #20 / PR #21";
  const names = async () => (await page.locator('[role="option"]').allInnerTexts()).map((o) => o.trim()).join(" / ");
  await page.evaluate(() => fetch("/github/publish", { method: "POST" }));
  await way.click();
  await until(() => document.querySelector("section .item .split > button")?.textContent.trim() === "Building");
  await page.evaluate(() => fetch("/github/hold", { method: "POST" }));
  await way.click();
  await wayIs("Update from GitHub. Switch to Build on this Mac");
  await settled();
  expect((await check.textContent()).trim() === "Checking", `with the builds held, the button says ${await check.textContent()}`);
  await channel.click();
  expect((await names()) === every, `before the builds are read the channel list reads ${await names()}`);
  await page.evaluate(() => fetch("/github/release", { method: "POST" }));
  await standsAs("Up to date", "Check");
  expect((await names()) === every, `once the builds are read the channel list reads ${await names()}`);
  await page.keyboard.press("Escape");
  await settled();

  say("With no build to relaunch into, the note stands under Up to date, and the next Check puts it away at the click, issue 580");
  await page.evaluate(() => fetch("/step/wrong", { method: "POST" }));
  await check.click();
  await saysWhy();
  await standsAs("Up to date", "Check");
  await page.evaluate(() => window.__hold("CheckForUpdates"));
  await check.click();
  expect((await why()) === "", `pressed, Check leaves ${await why()}`);
  await page.evaluate(() => window.__release("CheckForUpdates"));
  await standsAs("Up to date", "Check");
  expect((await why()) === "", `once it looked the page notes ${await why()}`);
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
