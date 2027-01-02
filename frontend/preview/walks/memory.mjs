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
import { launch, menuPress } from "../walk-browser.mjs";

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
  await page.locator(".nav").and(page.getByRole("button", { name, exact: true })).click();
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
  await here.getByText("The bridge pays its users", { exact: true }).waitFor();
  await here.getByText("The bridge pays every loss.").waitFor();
  expect((await chosen()) === "Leave it", `a card starts on ${await chosen()}`);
  const stood = await at();

  say("The app marks the answer in its sentence, a double click marks another word and chooses Right, and Undo brings that back, as the user asked on 30 December 2026");
  const marked = here.locator("mark");
  expect((await marked.innerText()) === "Acme", `marked is ${await marked.innerText()}`);
  const words = await marked.evaluate((el) => {
    const range = document.createRange();
    range.setStart(el.previousSibling, 4);
    range.setEnd(el.previousSibling, 10);
    const { x, y, width, height } = range.getBoundingClientRect();
    return { x: x + width / 2, y: y + height / 2 };
  });
  await page.mouse.dblclick(words.x, words.y);
  await marked.getByText("bridge", { exact: true }).waitFor();
  expect((await chosen()) === "Right", `with words marked ${await chosen()} is chosen`);
  await page.keyboard.press("Enter");
  await card("When does it open again?");
  await menuPress(page, "undo");
  await marked.getByText("bridge", { exact: true }).waitFor();
  await here.getByText("You marked the answer.").waitFor();
  await page.keyboard.press("Escape");
  await marked.getByText("Acme", { exact: true }).waitFor();
  expect((await chosen()) === "Leave it", `with the words taken off again ${await chosen()} is chosen`);

  say("B says the question itself is a bad one, and Undo brings it back, as the user asked on 29 December 2026");
  await page.keyboard.press("b");
  await card("When does it open again?");
  await here.getByText("Last card: Bad question.").waitFor();
  // Z alone does nothing, as Tim asked on 31 December 2026: a press the page
  // answers at once, so the card after it is the same one.
  await page.keyboard.press("z");
  await here.getByText("Last card: Bad question.").waitFor();
  await menuPress(page, "undo");
  await card("Who paid the users back?");

  say("Two to the left with H and Return says Wrong, and the next card starts in the middle, its buttons where they were");
  await page.keyboard.press("h");
  await page.keyboard.press("h");
  await page.keyboard.press("h");
  expect((await chosen()) === "Wrong", `three to the left chose ${await chosen()}`);
  await page.keyboard.press("Enter");
  await card("When does it open again?");
  await button("Answers 2").waitFor();
  await here.getByText("Last card: Wrong. It is no answer any more, and research looks on.").waitFor();
  expect((await chosen()) === "Leave it", `the next card starts on ${await chosen()}`);
  expect(JSON.stringify(await at()) === JSON.stringify(stood), "the five buttons moved from one card to the next");

  say("Cmd+Z brings the last card back on what was said of it, and the arrows and a click answer too");
  await menuPress(page, "undo");
  await card("Who paid the users back?");
  expect((await chosen()) === "Wrong", `the card came back on ${await chosen()}`);
  await page.keyboard.press("Enter");
  await card("When does it open again?");
  await page.keyboard.press("ArrowRight");
  expect((await chosen()) === "Closer", `the arrow right chose ${await chosen()}`);
  await button("Right").click();
  await here.getByText("Last card: Right.").waitFor();

  say("A card of an earlier brief takes a press as well, and its brief stays as it was sent");
  await card("Who drained the bridge?");
  await button("Wrong").click();
  await here.getByText("Last card: Wrong.").waitFor();

  say("The question whose answer was wrong comes back with the next sentence, still in the same tab");
  await goTo("Sources");
  await goTo("Memory");
  await card("Who paid the users back?");
  await card("Acme paid the users back.");
  await button("Right").click();
  await here.getByText("Nothing to do on Answers right now").waitFor();
  await here.getByText("Research asks questions about a story").waitFor();
  expect((await button("Answers 0").getAttribute("aria-pressed")) === "true", "an empty tab went to another");

  say("Another tab asks another kind of question, and only a click goes there");
  await button("Storylines 1").click();
  await here.getByRole("heading", { name: "Do these two belong to one storyline?" }).waitFor();
  await card("A bridge was drained");
  await button("Right").click();
  await here.getByText("Last card: Right.").waitFor();

  say("The pointer resting on a tab says what it is for, with nothing on it too, and a press on the tab closes that, as the user asked on 29 December 2026");
  await button("Background 0").hover();
  const about = page.locator(".bubble.placed");
  await about.getByText("the app picks one sentence from an earlier brief").waitFor();
  await button("Background 0").click();
  await about.waitFor({ state: "detached" });
  await here.getByText("Nothing to do on Background right now").waitFor();

  say("The tab Memory of Performance says how often the app had it right by itself, by kind");
  await goTo("Performance");
  const performance = page.locator('section[aria-label="Performance"]');
  await performance.locator('.tabs [data-tab="memory"]').click();
  const answers = performance.locator(".stat").filter({ hasText: "Answers" });
  await answers.getByText("right by itself").waitFor();
  await answers.getByText("1 of 3", { exact: true }).waitFor();
  await goTo("Memory");

  say("Opened again, the page goes to a tab with something to do, and with none left it stays");
  await button("Background 0").click();
  await goTo("Sources");
  await goTo("Memory");
  await here.getByText("Nothing to do on Background right now").waitFor();

  say("Light shows how the light of a story goes through the three layers of the memory: every story is there to find, it plays, and goes a question back and on, as the user asked on 1 January 2027");
  await button("Light").click();
  await here.getByText("Pick a story", { exact: true }).waitFor();
  await here.locator(".hit").first().click();
  const told = here.getByLabel("Where the light is");
  await told.waitFor();
  await here.getByText("Information", { exact: true }).waitFor();
  await here.getByText("Causation", { exact: true }).waitFor();
  await here.getByText("Behavior", { exact: true }).waitFor();
  const along = () => told.evaluate((el) => ({ at: el.valueAsNumber, end: Number(el.max) }));
  const lands = (on) => page.waitForFunction((on) => document.querySelector(".player .num").textContent.startsWith(`${on} of`), on);
  await told.press("End");
  const end = await along();
  expect(end.end > 0 && end.at === end.end, `the track stands at ${end.at} of ${end.end}`);
  await button("Play backwards").click();
  await lands(0);
  await button("One step on").click();
  await lands(1);
  await here.getByText("What happened?", { exact: true }).waitFor();
  await page.keyboard.press("h");
  await lands(0);
  await here.getByLabel("Find a story").fill("no story says this");
  await here.getByText("Nothing matches", { exact: true }).waitFor();
  await here.getByLabel("Find a story").fill("bridge");
  await here.locator(".hit mark").first().waitFor();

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
