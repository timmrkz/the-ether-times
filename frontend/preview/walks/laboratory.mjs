// The walk of the Laboratory against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which gives this walk alone a test of two
// stories: how long it takes and what it costs is said before the first
// press, a run stopped goes on where it was, and what came of each story is
// in its row, after the page is opened again too. Then the memory: grown, it
// finds the one pair of stories there is, which is answered, taken back and
// answered again. What a case is worth is tested in internal/lab, and what the
// memory proves in internal/memory. See The walks in docs/TESTING.md.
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

  say("The memory says what there is to read, and Grow finds the pair of stories that go on");
  await button("To answer 0").click();
  await here.getByText("2 stories to read, about 2 min, costs nothing").waitFor();
  await model("hold-all");
  await button("Grow").click();
  await button("Growing").waitFor();
  await model("release");
  const pair = here.getByRole("article", { name: "A pair to answer" });
  await pair.getByText("How does the vote on the bridge end?").waitFor();
  const told = await pair.innerText();
  expect(/A lender votes on its bridge[\s\S]*How does the vote on the bridge end\?[\s\S]*The lender closes its bridge/.test(told), `the pair says ${JSON.stringify(told)}`);
  await here.getByText("Every story is read, and it goes on after each research").waitFor();

  say("An answer counts at once, Undo takes it back, and its row turns it round");
  await button("Goes on").click();
  await here.getByText("1 pair answered").waitFor();
  await here.getByText("No pair to answer").waitFor();
  await button("Undo").click();
  await pair.waitFor();
  await here.getByText("1 pair answered").waitFor({ state: "detached" });
  await button("Goes on").click();
  await button("Answered 1").click();
  const row = here.locator("tbody tr", { hasText: "The lender closes its bridge" });
  await row.getByText("Goes on", { exact: true }).waitFor();
  await row.hover();
  await row.getByLabel("Another matter").click();
  await row.getByText("Another matter", { exact: true }).waitFor();
  await row.getByLabel("Goes on").click();
  await row.getByText("Goes on", { exact: true }).waitFor();

  say("Stop growing keeps what it read and lets no research begin it again");
  await button("Stop growing").click();
  await here.getByText("Every story is read, and it does not grow by itself").waitFor();

  say("What a story left open is listed with the story that answered it, after the app is opened again too");
  await page.reload();
  await page.evaluate(() => window.__listening);
  await goTo("Laboratory");
  await button("Open questions 2").click();
  const left = here.locator("tbody tr", { hasText: "A lender votes on its bridge" });
  await left.getByText("How does the vote on the bridge end?").waitFor();
  await left.getByText("The lender closes its bridge").waitFor();

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-laboratory.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
