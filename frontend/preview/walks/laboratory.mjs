// The walk of the Laboratory against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, which gives this walk alone a test of two
// stories: how long it takes and what it costs is said before the first
// press, a run stopped goes on where it was, and what came of each story is
// in its row, after the page is opened again too. What a case is worth is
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

  say("Under the table a test that writes a story in more than one way shows what each wrote, side by side, or why it wrote nothing");
  const ways = here.locator(".pair .way");
  await ways.nth(1).waitFor();
  const wrote = await ways.allInnerTexts();
  expect(wrote.length === 2 && /Before[\s\S]*A fork has a day[\s\S]*It is tested first\./.test(wrote[0]) && /After[\s\S]*no draft fit/.test(wrote[1]), `the ways say ${JSON.stringify(wrote)}`);
  const [one, two] = [await ways.nth(0).boundingBox(), await ways.nth(1).boundingBox()];
  expect(one.y === two.y && one.x + one.width <= two.x, `the ways stand at ${JSON.stringify([one, two])}`);

  say("What came of them is still there after another page and after the app is opened again");
  await goTo("Sources");
  await goTo("Laboratory");
  await here.getByText("2 of 2 tried").waitFor();
  await page.reload();
  await page.evaluate(() => window.__listening);
  await goTo("Laboratory");
  await here.getByText("2 of 2 tried").waitFor();

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shot = join(tmpdir(), "walk-laboratory.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
