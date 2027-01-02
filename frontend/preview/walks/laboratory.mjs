// The walk of the Laboratory against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which gives this walk alone two tests of two
// stories: how long it takes and what it costs is said before the first
// press, a run stopped goes on where it was, and what came of each story is
// in its row, after the page is opened again too, or side by side where a test
// tells its stories by both memories. What a case is worth is
// tested in internal/lab. See The walks in docs/TESTING.md.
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
  await here.getByText("0 of 4, about 2 min left").waitFor();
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

  say("Every version of a story stands side by side with the memory and the writer it came from, and nothing scrolls, as the user asked on 2 January 2027");
  await here.getByRole("button", { name: "New and old 2" }).click();
  const card = (name) => here.locator("section.card", { has: page.getByRole("heading", { name }) });
  await card("New memory + the writer").getByText("The new paragraph: A fork is tested.").waitFor();
  await card("Old memory + the writer").getByText("The old paragraph: A fork is tested.").waitFor();
  await card("New memory alone").getByText("75 % of a line stands in one sentence").waitFor();
  await card("What you sent").getByText("As sent: A fork is tested.").waitFor();
  const boxes = await here.locator("section.card").evaluateAll((all) => all.map((c) => ({ ...c.getBoundingClientRect().toJSON(), whole: c.scrollHeight <= c.clientHeight })));
  expect(boxes.length === 5 && boxes.every((b) => b.whole && b.bottom <= 800), `the versions stand at ${JSON.stringify(boxes)}`);
  expect(boxes[0].top === boxes[1].top && boxes[0].right < boxes[1].left && boxes[1].right < boxes[4].left, "the versions do not stand side by side");

  say("J goes to the next story and K back, and another one is picked from the list");
  await page.keyboard.press("j");
  await card("New memory + the writer").getByText("The new paragraph: A client has a new name.").waitFor();
  await page.keyboard.press("k");
  await card("New memory + the writer").getByText("The new paragraph: A fork is tested.").waitFor();
  await here.getByRole("button", { name: "Story", exact: true }).or(here.getByRole("combobox", { name: "Story" })).click();
  await page.getByRole("option", { name: "2. A client has a new name" }).click();
  await card("What you sent").getByText("As sent: A client has a new name.").waitFor();

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-laboratory.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
