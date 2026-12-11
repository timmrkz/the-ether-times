// The walk of Today against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go: a collection, then every key of the
// spec's Keys on Today, the drafts' V, E and R among them, and every act
// taken back and done again, with Z,
// Shift Z and Undo and Redo in the Edit menu, checked by what the page
// shows after each. See The walks in docs/TESTING.md.
//
//   node preview/walks/today.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock: each step
// says what it expects and waits for the page to show it.
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, webkit } from "playwright";

const url = process.argv[2];
if (!url) throw new Error("the walk needs the bridge's address");
// WALKEXECUTABLE names a browser of another Playwright build, like the
// one a cloud session comes with.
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

// What Today shows: the headlines of a group, the
// story open in the pane, and how far the calls are answered.
const group = (name) =>
  page.evaluate((name) => [...document.querySelectorAll(`.today .group.${name} .row .headline`)].map((h) => h.textContent), name);
const until = (fn, arg) => page.waitForFunction(fn, arg);
const settled = () => page.evaluate(() => window.__settled());
const open = () => page.evaluate(() => document.querySelector(".pane .headline")?.textContent ?? null);
const openIs = (headline) => until((h) => document.querySelector(".pane .headline")?.textContent === h, headline);
const briefIs = (order) =>
  until(
    (order) => [...document.querySelectorAll(".today .group.brief .row .headline")].map((h) => h.textContent).join("|") === order.join("|"),
    order,
  );
const countIs = (name, n) =>
  until(
    ([name, n]) => {
      const head = [...document.querySelectorAll(".today h3.head")].find((h) => h.textContent.trim().toLowerCase().startsWith(name));
      return Number(head?.querySelector(".count")?.textContent) === n;
    },
    [name, n],
  );
const leftOutIs = (n) => until((n) => Number(document.querySelector(".today .fold .count")?.textContent) === n, n);
async function press(key) {
  await page.keyboard.press(key);
  await settled();
}
const menu = async (what) => {
  await page.evaluate((what) => fetch(`/menu/${what}`, { method: "POST" }), what);
};
// Collect is on Sources alone: the walk goes there through the sidebar,
// presses it, and comes back to Today.
async function collect() {
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.getByRole("button", { name: "Collect", exact: true }).click();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);
}

function expect(ok, what) {
  if (!ok) throw new Error(what);
}

try {
  await page.addInitScript(() => localStorage.setItem("sidebar", "closed"));
  await page.goto(url);
  await page.evaluate(() => window.__listening);

  say("The search on Sources shows the keyboard in it with one frame, the field's own, and no ring inside");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.getByLabel("Search sources").focus();
  const rings = await page.evaluate(() => {
    const input = document.querySelector('[aria-label="Search sources"]');
    return { input: getComputedStyle(input).boxShadow, outline: getComputedStyle(input).outlineStyle, frame: getComputedStyle(input.closest("label")).boxShadow };
  });
  expect(rings.input === "none" && rings.outline === "none" && rings.frame !== "none", `the search shows ${JSON.stringify(rings)}`);

  say("Escape empties the search on Sources, and the next Escape lets go of it");
  const search = page.getByLabel("Search sources");
  await search.fill("feed");
  await search.selectText();
  expect(
    await page.evaluate(() => getComputedStyle(document.querySelector('[aria-label="Search sources"]')).boxShadow === "none"),
    "the search shows a ring inside while its words are selected",
  );
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Search sources" && document.activeElement.value === ""),
    "the first Escape did not empty the search and keep the keyboard in it",
  );
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") !== "Search sources"),
    "the second Escape did not let go of the search",
  );

  say("A source's name on Sources is a link that opens its page in the browser");
  await page.locator(".name .link", { hasText: "example.org" }).first().click();
  await until(() => window.__calls.some((c) => c.name === "OpenSource"));

  say("Collect, on Sources, reads the source, and the stories are grouped, judged and simulated");
  await collect();
  await countIs("brief", 3);
  await countIs("undecided", 2);
  await leftOutIs(1);
  // The stories in the brief are drafted after the simulations, and each
  // then shows its reading time.
  await until(() => document.querySelectorAll(".today .group.brief .row .secs").length === 3);
  const first = await group("brief");
  expect(first.length === 3, `the brief has ${first}`);

  say("J opens the first story, J the next, K the one before");
  await press("j");
  await openIs(first[0]);
  await press("j");
  await openIs(first[1]);
  await press("k");
  await openIs(first[0]);

  say("D moves the story down in its section, Z takes it back, Shift Z does it again");
  const protocol = first.filter((h) => !h.startsWith("Rollup"));
  expect(protocol.length === 2 && protocol[0] === first[0], `the protocol stories run ${first}`);
  await press("d");
  await briefIs([protocol[1], protocol[0], ...first.slice(2)]);
  await press("z");
  await briefIs(first);
  await press("Shift+Z");
  await briefIs([protocol[1], protocol[0], ...first.slice(2)]);
  await press("z");
  await briefIs(first);

  say("U moves the second story up, and Undo in the Edit menu takes it back");
  await press("j");
  await openIs(first[1]);
  await press("u");
  await briefIs([first[1], first[0], ...first.slice(2)]);
  await menu("undo");
  await briefIs(first);
  await menu("redo");
  await briefIs([first[1], first[0], ...first.slice(2)]);
  await menu("undo");
  await briefIs(first);

  say("X rejects the story: it goes at once to the top of Rejected, no card in its place, and Z brings it back");
  await press("k");
  await openIs(first[0]);
  await press("x");
  await countIs("brief", 2);
  await leftOutIs(2);
  expect(await page.evaluate(() => !document.querySelector(".today .gone")), "a card stands where the rejected story was");
  await openIs(first[1]);
  await page.locator(".today .fold").click();
  await until((h) => document.querySelector(".today .group.left .row .headline")?.textContent === h, first[0]);
  await page.locator(".today .fold").click();
  await until(() => document.querySelector(".today .fold")?.getAttribute("aria-expanded") === "false");
  await press("z");
  await countIs("brief", 3);
  await leftOutIs(1);
  await press("Shift+Z");
  await countIs("brief", 2);
  await press("z");
  await briefIs(first);

  say("A takes a close call into the brief, and Z takes it back to Undecided");
  const close = await group("undecided");
  expect(close.length === 2, `the close calls are ${close}`);
  await page.locator(".today .row", { hasText: close[0] }).click();
  await openIs(close[0]);
  await press("a");
  await countIs("brief", 4);
  await countIs("undecided", 1);
  await press("z");
  await countIs("brief", 3);
  await countIs("undecided", 2);

  say("Rejected unfolds, and A pulls its story in, which Z takes back");
  await page.locator(".today .fold").click();
  await until(() => document.querySelector(".today .fold")?.getAttribute("aria-expanded") === "true");
  await page.locator(".today .row", { hasText: "Validator" }).click();
  await openIs("Validator count passes a new high");
  await press("a");
  await countIs("brief", 4);
  await leftOutIs(0);
  await press("z");
  await leftOutIs(1);
  await countIs("brief", 3);

  say("Reject and Add in the pane do what X and A do");
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await page.locator(".pane button", { hasText: "Reject" }).click();
  await countIs("brief", 2);
  await press("z");
  await countIs("brief", 3);

  say("A story of the brief is dragged above another of its section, and Z puts it back");
  const rows = page.locator(".today .group.brief .row");
  const from = await rows.nth(1).boundingBox();
  const to = await rows.nth(0).boundingBox();
  await page.mouse.move(from.x + 200, from.y + from.height / 2);
  await page.mouse.down();
  for (let y = from.y + from.height / 2; y > to.y + 4; y -= 8) await page.mouse.move(from.x + 200, y);
  await page.mouse.up();
  await settled();
  await briefIs([first[1], first[0], ...first.slice(2)]);
  await press("z");
  await briefIs(first);

  say("N puts the keyboard in the note, what is typed is kept, and Z takes the note back");
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  await until(() => !document.querySelector(".pane textarea")?.readOnly);
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type("Leads the brief.");
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await until(() => window.__calls.some((c) => c.name === "NoteDone"));
  await settled();
  await press("z");
  await until(() => document.querySelector(".pane textarea")?.value === "");
  await press("Shift+Z");
  await until(() => document.querySelector(".pane textarea")?.value === "Leads the brief.");

  say("The space bar held dictates into the note, and letting go keeps what was said");
  await page.keyboard.down(" ");
  await until(() => document.querySelector(".pane .dictate")?.getAttribute("aria-label") === "Stop");
  await page.keyboard.up(" ");
  await until(() => document.querySelector(".pane textarea")?.value.includes("Every operator has to act on it."));
  const asked = await page.evaluate(() => fetch("/outside").then((r) => r.json()));
  expect(asked.some((a) => a.startsWith("Listen")) && asked.some((a) => a.startsWith("StopListening")), `the microphone was asked ${asked}`);

  say("J leaves the note with its story, and K finds it there again");
  const kept = await page.evaluate(() => document.querySelector(".pane textarea")?.value);
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await press("j");
  await openIs(first[1]);
  await until(() => document.querySelector(".pane textarea")?.value === "");
  await press("k");
  await openIs(first[0]);
  await until((kept) => document.querySelector(".pane textarea")?.value === kept, kept);

  say("X at once after a note: the note is logged first, so Z brings the story back with its note");
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type(" Short.");
  await page.keyboard.press("Escape");
  await page.keyboard.press("x");
  await settled();
  await countIs("brief", 2);
  await press("z");
  await countIs("brief", 3);
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  await until((kept) => document.querySelector(".pane textarea")?.value === kept + " Short.", kept);

  say("V puts the next draft of a story in the brief, and Z takes it back");
  const second = first[1];
  await page.locator(".today .row", { hasText: second }).click();
  await until(() => document.querySelectorAll(".pane .card").length === 2);
  const picked = () => page.evaluate(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") ?? null);
  expect((await picked()) === "Draft 1", `the story opens on ${await picked()}`);
  await press("v");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  await until(() => [...document.querySelectorAll(".today .group.brief .row .headline")].some((h) => h.textContent.startsWith("Also: ")));
  await press("z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("A click on a card picks it, and the picked card is typed into: E puts the keyboard there, and Z takes the words back");
  await page.locator(".pane .card", { hasText: "Draft 2" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  await press("z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await press("e");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.keyboard.press("End");
  await page.keyboard.type(" today");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Escape");
  await until(() => window.__calls.some((c) => c.name === "EditDone"));
  await settled();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${second} today`);
  await until((h) => [...document.querySelectorAll(".today .group.brief .row .headline")].some((r) => r.textContent === h), `${second} today`);

  say("Your words take the place of the draft they were typed into, no card is added, and its switch puts the original back and yours again");
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2"),
    `the cards are ${await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join())}`,
  );
  await page.locator(".pane .card.on .swap", { hasText: "Original" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Original");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, second);
  await page.locator(".pane .card.on .swap", { hasText: "Yours" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${second} today`);
  await press("z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Original");
  await press("z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await press("z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);
  await press("Shift+Z");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await press("z");
  await briefIs(first);

  say("R redrafts with the note as what to change, and Z takes the redraft back");
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type("shorter");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await press("r");
  await until(() => document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  expect(await page.evaluate(() => window.__calls.some((c) => c.name === "Redraft" && c.args?.[1] === "shorter")), "Redraft was not asked with the note");
  await press("z");
  await until(() => !document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  await briefIs(first);

  say("A story not in the brief is drafted with R too, and its sources are links over its cards");
  await page.locator(".today .row", { hasText: "Close call: wallet" }).click();
  await until(() => document.querySelector(".pane .sources .link")?.textContent === "example.org");
  expect(await page.evaluate(() => !!document.querySelector(".pane h2.headline .link")), "the headline of a story with no drafts is no link");
  await press("r");
  await until(() => document.querySelectorAll(".pane .card").length === 2);
  expect(await page.evaluate(() => !document.querySelector(".pane .asked")), "the redraft says what was asked over the cards");

  say("Escape puts the story away");
  await page.locator(".today .list").click({ position: { x: 10, y: 60 } });
  await press("Escape");
  await until(() => !document.querySelector(".pane"));
  expect((await open()) === null, "the pane is still open");

  const failed = await page.evaluate(() => window.__calls.filter((c) => c.failed && !["Updates", "Chrome"].includes(c.name)).map((c) => `${c.name}: ${c.failed}`));
  expect(failed.length === 0, `calls failed: ${failed.join("; ")}`);
  expect(errors.length === 0, `the page threw: ${errors.join("; ")}`);
  console.log("walk: done");
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  // What the page showed then, so a failure in CI reads without a screen.
  const shown = await page
    .evaluate(() => ({
      heads: [...document.querySelectorAll(".today h3.head, .today .fold")].map((h) => h.textContent.replace(/\s+/g, " ").trim()),
      rows: [...document.querySelectorAll(".today .row .headline, .today .gone")].map((h) => h.textContent.replace(/\s+/g, " ").trim()),
      open: document.querySelector(".pane .headline")?.textContent ?? null,
      calls: window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`),
    }))
    .catch((e) => String(e));
  console.error(`walk: the page showed ${JSON.stringify(shown)}`);
  if (errors.length > 0) console.error(`walk: the page threw: ${errors.join("; ")}`);
  const shot = join(tmpdir(), "today-walk-failed.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
