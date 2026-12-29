// The walk of Memory against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which gives this walk alone a story that
// asks two questions and goes on from an earlier one: a card starts in the
// middle, H twice and Return says Wrong and brings the next, Undo brings it
// back, a tab never leads to another kind of question, and a press on a
// storyline shows on the story. What a press makes of the story is tested in
// internal/review, and what it teaches in internal/memory. See The walks in docs/TESTING.md.
//
//   node preview/walks/memory.mjs http://127.0.0.1:PORT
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
function expect(ok, what) {
  if (!ok) throw new Error(what);
}
const goTo = async (name) => {
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name, exact: true }).click();
  await page.mouse.move(700, 300);
};
const here = page.locator('section[aria-label="Memory"]');
const button = (name) => here.getByRole("button", { name, exact: true });
const chosen = () => here.locator('.scale [aria-pressed="true"]').innerText();
const card = (words) => here.getByRole("heading", { name: words, exact: true }).waitFor();
const at = () => here.locator(".scale").boundingBox();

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

  say("Memory shows one question and one possible answer, the app's pick, with the middle chosen, as the user asked on 29 December 2026");
  await goTo("Memory");
  await card("Who paid the users back?");
  await card("The bridge was built by Acme.");
  await button("Answers 3").waitFor();
  await here.getByText("Asked of: The bridge pays its users").waitFor();
  expect((await chosen()) === "Leave it", `a card starts on ${await chosen()}`);
  const stood = await at();

  say("Two to the left with H and Return says Wrong, and the next card starts in the middle, its buttons where they were");
  await page.keyboard.press("h");
  await page.keyboard.press("h");
  await page.keyboard.press("h");
  expect((await chosen()) === "Wrong", `three to the left chose ${await chosen()}`);
  await page.keyboard.press("Enter");
  await card("When does it open again?");
  await button("Answers 2").waitFor();
  await here.getByText("Last card: Wrong").waitFor();
  expect((await chosen()) === "Leave it", `the next card starts on ${await chosen()}`);
  expect(JSON.stringify(await at()) === JSON.stringify(stood), "the five buttons moved from one card to the next");

  say("Z brings the last card back on what was said of it, and the arrows and a click answer too");
  await page.keyboard.press("z");
  await card("Who paid the users back?");
  expect((await chosen()) === "Wrong", `the card came back on ${await chosen()}`);
  await page.keyboard.press("Enter");
  await card("When does it open again?");
  await page.keyboard.press("ArrowRight");
  expect((await chosen()) === "Closer", `the arrow right chose ${await chosen()}`);
  await button("Right").click();
  await here.getByText("Last card: Right").waitFor();

  say("A card of an earlier brief takes a press as well, and its brief stays as it was sent");
  await card("Who drained the bridge?");
  await button("Wrong").click();
  await here.getByText("Last card: Wrong").waitFor();

  say("The question whose answer was wrong comes back with the next sentence, still in the same tab");
  await goTo("Sources");
  await goTo("Memory");
  await card("Who paid the users back?");
  await card("Acme paid the users back.");
  await button("Right").click();
  await here.getByText("Nothing to guide here").waitFor();
  expect((await button("Answers 0").getAttribute("aria-pressed")) === "true", "an empty tab went to another");

  say("Another tab asks another kind of question, and only a click goes there");
  await button("Storylines 1").click();
  await here.getByRole("heading", { name: "Does the later story go on from the earlier one?" }).waitFor();
  await card("A bridge was drained");
  await button("Right").click();
  await here.getByText("Last card: Right").waitFor();

  say("What was said is still said once the app is opened again");
  await page.reload();
  await page.evaluate(() => window.__listening);
  await goTo("Memory");
  await button("Storylines 0").waitFor();

  say("A narrow window stacks the two sides and cuts nothing off");
  await page.setViewportSize({ width: 520, height: 620 });
  const wide = await here.evaluate((el) => el.scrollWidth - el.clientWidth);
  expect(wide <= 0, `the page is ${wide} px wider than the window`);

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-memory.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
