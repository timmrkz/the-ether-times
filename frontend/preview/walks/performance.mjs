// The walk of Performance against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which keeps the timings of this walk
// as the app does: the page says so while nothing was timed, a read that
// fails in its place, a Collect it runs itself is there once it is done,
// on the cards, in the list of runs with its steps, in the table of steps
// down to the source it read and what the language model was asked, the
// memory the app held is on Mac with the Collect under it, and the brief
// once it went out is counted on Briefs.
// The numbers themselves are tested in internal/timings. See The walks in
// docs/TESTING.md.
//
//   node preview/walks/performance.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { tmpdir } from "node:os";
import { join } from "node:path";
import { launch } from "../walk-browser.mjs";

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
function expect(ok, what) {
  if (!ok) throw new Error(what);
}
const goTo = async (name) => {
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name, exact: true }).click();
  await page.mouse.move(700, 300);
};
const here = page.locator('section[aria-label="Performance"]');
const tab = async (name) => {
  await here.locator(`.tabs [data-tab="${name}"]`).click();
  await until((name) => document.querySelector(`.tabs [data-tab="${name}"]`)?.getAttribute("aria-pressed") === "true", name);
};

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

  say("Performance, in the sidebar, says that nothing was timed yet before the first run, and a read that fails says why in its place until Try again reads it");
  await page.route("**/call", async (route) => {
    if (!route.request().postDataJSON().name.endsWith(".Performance")) return route.continue();
    await route.fulfill({ status: 500, body: "the disk went away" });
  });
  await goTo("Performance");
  await here.getByText("Could not read the times").waitFor();
  expect(/the disk went away/i.test(await here.innerText()), `the page says ${await here.innerText()}`);
  await page.unroute("**/call");
  await here.getByRole("button", { name: "Try again", exact: true }).click();
  await here.getByText("Nothing was timed yet").waitFor();

  say("Briefs says so while no brief went out, though nothing was timed yet either, and a read of the briefs that fails says why in its place");
  await page.route("**/call", async (route) => {
    if (!route.request().postDataJSON().name.endsWith(".BriefQuality")) return route.continue();
    await route.fulfill({ status: 500, body: "the briefs went away" });
  });
  await tab("briefs");
  await here.getByText("Could not read the briefs").waitFor();
  await page.unroute("**/call");
  await here.getByRole("button", { name: "Try again", exact: true }).click();
  await here.getByText("No brief went out in these days").waitFor();
  await tab("overview");

  say("A Collect shows on Performance once it ran: a card for reading the sources with its one bar, and nothing said to be usual after a single run");
  await goTo("Today");
  // The reading is held until the page has said so, so it took a time that
  // can be drawn.
  const sourcesAre = (what) => page.evaluate((what) => fetch(`/sources/${what}`, { method: "POST" }), what);
  await sourcesAre("hold");
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).click();
  await page.locator(".today .bar").getByRole("button", { name: "Collecting", exact: true }).waitFor();
  await sourcesAre("release");
  await goTo("Performance");
  // The page reads again as the Collect ends, so it is waited for here.
  await until(() => /^\d.* s$/.test(document.querySelector('[data-log="Run of Reading the sources"]')?.closest(".stat").querySelector(".value").textContent ?? ""));
  const card = await page.locator('[data-log="Run of Judging"]').first().evaluate((b) => {
    const stat = b.closest(".stat");
    return { sub: stat.querySelector(".sub").textContent, corner: stat.querySelector(".corner")?.textContent ?? "", bars: stat.querySelectorAll(".point").length };
  });
  expect(card.bars === 1 && card.corner === "" && card.sub.startsWith("a story, ") && !card.sub.includes("usually"), `after one Collect, Judging says ${JSON.stringify(card)}`);

  say("No box comes up behind the bar at the right end under the pointer, the one the card stands on");
  const last = page.locator('[data-log="Run of Judging"]').last();
  await last.hover();
  const behind = await last.evaluate((b) => ({ hovered: b.matches(":hover"), box: getComputedStyle(b).backgroundColor }));
  expect(behind.hovered && behind.box === "rgba(0, 0, 0, 0)", `under the pointer the last bar is ${JSON.stringify(behind)}`);

  say("A press on a bar opens its run on Runs, with what its time was spent on and its steps, and the pointer on a step says what it was and how long it took");
  await page.locator('[data-log="Run of Reading the sources"]').first().click();
  await here.locator(".one h2").waitFor();
  const head = await here.locator(".one h2").innerText();
  expect(/^Collect, \d/.test(head), `the run opened is ${head}`);
  await here.locator(".drawing .row-of").first().waitFor();
  const steps = await here.locator(".drawing .name").allInnerTexts();
  expect(steps.includes("Read the sources"), `the steps of the Collect are ${steps.join(" | ")}`);
  await here.locator(".drawing [data-bar] i").first().hover();
  await until(() => / s/.test(document.querySelector(".says").textContent));

  say("The search on Runs takes away what does not match, and leaves the run open");
  await here.getByRole("textbox", { name: "Find a run" }).fill("polish");
  await here.getByText("No run says that.").waitFor();
  expect((await here.locator(".one h2").innerText()) === head, "the run open went away with the search");

  say("Steps lists each step by name, and Read a source opens on the sources themselves, by the names they have on Sources, with a way back");
  await tab("steps");
  const parts = here.locator('[data-log="Parts of read a source"]');
  await parts.click();
  await here.locator(".back h2", { hasText: "Read a source" }).waitFor();
  const sources = await here.locator("tbody tr td.name").allInnerTexts();
  expect(sources.length === 1 && sources[0] !== "" && !/removed/.test(sources[0]), `the sources read are ${sources.join(" | ")}`);
  await here.getByRole("button", { name: "Steps", exact: true }).last().click();
  await parts.waitFor();

  say("Ask the language model opens on what was asked of it, by name, and Model has its cards. The stand-in model of the walks takes no time, so there is none to share out there");
  await here.locator('[data-log="Parts of ask"]').click();
  await here.locator(".back h2", { hasText: "Ask the language model" }).waitFor();
  const asked = await here.locator("tbody tr td.name").allInnerTexts();
  expect(asked.some((a) => /judge/i.test(a)), `the language model was asked ${asked.join(" | ")}`);
  await tab("model");
  expect((await here.locator(".cards .stat").count()) === 4, "Model does not have its four cards");

  say("Mac draws the start of the app the Collect ran in: the memory it held, which the pointer reads out, and the Collect under it, whose bar opens it on Runs");
  await tab("mac");
  await here.getByText("1,150 MB at most, 1,150 MB at the last reading").waitFor();
  const memory = await here.locator('.stat:has([data-log="Run of Memory"]) .value').innerText();
  expect(memory === "1,150 MB", `the card of the memory says ${memory}`);
  await here.locator(".stretch").last().hover();
  await until(() => /: the app 900 MB, its page 250 MB$/.test(document.querySelector(".says").textContent));
  const ran = here.locator('.runs [data-log="Run of Collect"]');
  await ran.focus();
  await page.keyboard.press("Enter");
  await here.locator(".one h2").waitFor();
  expect((await here.locator(".one h2").innerText()) === head, "the bar of the Collect on Mac opened another run");

  say("Briefs counts the brief once it went out: a story taken in and drafted on Today is on its eight cards, a bar each, and in the table under them, kept as the model wrote it");
  await goTo("Today");
  await page.locator('.today .tabs [data-tab="left out"]').click();
  await page.locator(".today .rows .row").first().click();
  await page.locator(".pane .headline").waitFor();
  await page.keyboard.press("a");
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await page.locator('.today .rows .row[data-drafted="true"]').waitFor();
  await page.evaluate(() => fetch("/brief/stopped?sent", { method: "POST" }));
  await goTo("Performance");
  await tab("briefs");
  await here.getByRole("heading", { name: /^The brief of / }).waitFor();
  const counted = await here.evaluate((section) => {
    const cards = [...section.querySelectorAll(".stat")].map((c) => ({ label: c.querySelector(".label").innerText.trim(), value: c.querySelector(".value").textContent, bars: c.querySelectorAll(".point").length }));
    return { cards, stories: section.querySelectorAll("tbody td.name").length };
  });
  expect(counted.cards.length === 8 && counted.cards.every((c) => c.bars === 1), `the cards are ${JSON.stringify(counted.cards)}`);
  const said = Object.fromEntries(counted.cards.map((c) => [c.label, c.value]));
  expect(counted.stories === 1 && said["Headlines kept"] === "1 of 1" && said["Blurbs kept whole"] === "1 of 1" && said["Words you changed"] === "0.0", `the brief has ${counted.stories} stories, and its cards say ${JSON.stringify(said)}`);

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-performance.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
