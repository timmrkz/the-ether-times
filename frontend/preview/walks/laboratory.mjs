// The walk of the Laboratory against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which gives this walk alone a test of two
// stories: how long it takes and what it costs is said before the first
// press, a run stopped goes on where it was, and what came of each story is
// in its row, after the page is opened again too. Then the tasks the app
// learns from: each asks its one question, an answer says what the app had
// guessed, is taken back and given again. What a case is worth is tested in
// internal/lab, and what the answers prove in internal/memory. See The walks in docs/TESTING.md.
//
//   node preview/walks/laboratory.mjs http://127.0.0.1:PORT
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
const here = page.locator('section[aria-label="Laboratory"]');
const button = (name) => here.getByRole("button", { name, exact: true });
const model = (what) => page.evaluate((what) => fetch(`/model/${what}`, { method: "POST" }), what);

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

  say("The Laboratory, in the sidebar of a build with tests, says how long they take and what they cost before anything runs");
  await goTo("Laboratory");
  await here.getByText("About 2 min, costs nothing").waitFor();
  await here.getByText("2 to try, about 2 min").waitFor();

  say("Run the tests says Running at once, and pressed again it stops with what it had");
  await model("hold-all");
  await button("Run the tests").click();
  await button("Running").waitFor();
  await here.getByText("0 of 2, about 2 min left").waitFor();
  await button("Running").click();
  await button("Run the tests").waitFor();

  say("A run let go tries both stories, and each says what came of it in its row");
  await model("release");
  await button("Run the tests").click();
  await button("Run again").waitFor();
  await here.getByText("2 of 2 tried: 1 answered, 1 nothing to ask").waitFor();
  const rows = await here.locator("tbody tr").allInnerTexts();
  expect(rows.length === 2 && /A fork is tested[\s\S]*Answered[\s\S]*1 fact/.test(rows[0]) && /A client has a new name[\s\S]*Nothing to ask[\s\S]*none/.test(rows[1]), `the rows say ${JSON.stringify(rows)}`);

  say("A click on what came of a story shows those it came of alone, and Escape every story again, as Tim asked of every table on 28 December 2026");
  await here.locator("tbody").getByRole("button", { name: "Nothing to ask", exact: true }).click();
  await here.getByText("A fork is tested").waitFor({ state: "detached" });
  expect((await here.getByLabel("Find a story").inputValue()) === 'came:"nothing to ask"', "the search does not say what it asks for");
  await page.keyboard.press("Escape");
  await here.getByText("A fork is tested").waitFor();

  say("What came of them is still there after another page and after the app is opened again");
  await goTo("Sources");
  await goTo("Laboratory");
  await here.getByText("2 of 2 tried").waitFor();
  await page.reload();
  await page.evaluate(() => window.__listening);
  await goTo("Laboratory");
  await here.getByText("2 of 2 tried").waitFor();

  say("Storylines says the app reads the briefs, and then asks one question of two stories");
  await model("hold-all");
  await button("Storylines").click();
  await here.getByText("The app reads your briefs").waitFor();
  await button("What it learned").click();
  await here.getByText("The app reads your briefs").waitFor();
  await button("Storylines").click();
  await model("release");
  await here.getByText("Does the later story continue the earlier one?").waitFor();
  const cards = here.getByRole("article");
  const shown = () => cards.locator("h2").allInnerTexts();
  const pair = await shown();
  expect(pair.length === 2 && (await here.innerText()).includes("Earlier, 1"), `the pair is ${JSON.stringify(pair)}`);
  expect(!(await here.innerText()).includes("guessed"), "the page tells what the app guessed before the answer");

  say("An answer brings the next two, says what the app had guessed, and Undo brings back the two before");
  await button("No").click();
  await here.getByText("You said No, so a story more like the later one is kept out. The app had guessed Yes.").waitFor();
  expect((await here.locator(".guess.same").count()) === 0 && (await here.locator(".guess").count()) === 1, "a guess that was wrong does not stand out as one");
  expect(JSON.stringify(await shown()) !== JSON.stringify(pair), "the same two stories are asked of again");
  await button("Undo").click();
  await cards.filter({ hasText: pair[1] }).first().waitFor();
  await here.getByText("You said No").waitFor({ state: "detached" });

  say("Both answered with Yes, there is nothing left to ask, and What it learned counts them, after the app is opened again too");
  await button("Yes").click();
  await here.getByText("You said Yes, so the two are linked. The app had guessed Yes too.").waitFor();
  await cards.filter({ hasText: pair[1] }).waitFor({ state: "detached" });
  await button("Yes").click();
  await here.getByText("Nothing to answer right now").waitFor();
  await page.reload();
  await page.evaluate(() => window.__listening);
  await goTo("Laboratory");
  await button("What it learned").click();
  await here.getByText("It knows 2 storylines of 4 stories. It made 0 links itself, 0 of them new to Today, and 2 came from you.").waitFor();
  await here.getByRole("row").filter({ hasText: "With your answers too" }).getByText("0 of 1").first().waitFor();
  await here.getByText("Not proven yet").waitFor();

  say("Grow has the app link the stories itself, says how far it is, stops at a press and goes on at the next");
  await here.getByText("2 to read, about 2 s, costs nothing").waitFor();
  await model("hold-all");
  await button("Grow").click();
  await button("Growing").waitFor();
  await here.getByText("0 of 2 stories, 0 links, about 2 s left").waitFor();
  await button("Growing").click();
  await button("Grow").waitFor();

  say("The two stories being read stay on the page while Grow links others, as Tim asked on 29 December 2026, and at its end the page says what it made");
  await button("Storylines").click();
  await button("Undo").click();
  await here.getByText("Does the later story continue the earlier one?").waitFor();
  const reading = JSON.stringify(await shown());
  await model("release");
  await button("Grow").click();
  await here.getByText("Done, 2 stories read, 2 links made, 1 new to Today").waitFor();
  expect(JSON.stringify(await shown()) === reading, "Grow changed the two stories under the eyes of the one who reads them");
  await button("What it learned").click();
  await here.getByText("It made 2 links itself, 1 of them new to Today, and 1 came from you.").waitFor();
  expect(await button("Grow").isDisabled(), "Grow can be pressed with nothing left to read");

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-laboratory.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
