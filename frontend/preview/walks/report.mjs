// The walk of Report a Problem against the real Go side, through the
// bridge in cmd/ethertimes-app/bridge_test.go, with the Desktop and
// Finder stood in for: Report with nothing written makes a report of the
// logs alone, what is written is kept as it is typed, so the window closed
// and opened again shows it, a picture pasted into the
// field is attached and its bin removes it and offers it back, Clear asks
// first and the Edit menu's Undo brings it all back, and Report makes the
// report and empties the window for the next one. See The walks in
// docs/TESTING.md.
//
//   node preview/walks/report.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { launch } from "../walk-browser.mjs";

const url = process.argv[2];
if (!url) throw new Error("the walk needs the bridge's address");
const browser = await launch();
const page = await browser.newPage({ viewport: { width: 720, height: 560 } });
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
// The Edit menu's Undo and Redo, which the bridge sends as the menu bar does.
const menu = (what) => page.evaluate((what) => fetch(`/menu/${what}`, { method: "POST" }), what);
const words = "The brief froze after Publish.";

try {
  const open = async () => {
    await page.goto(new URL("/?window=report", url).href);
    await page.evaluate(() => window.__listening);
    await settled();
  };
  await open();
  const field = page.getByRole("textbox", { name: "What happened", exact: true });
  const report = page.getByRole("button", { name: "Report", exact: true });
  const clear = page.getByRole("button", { name: "Clear", exact: true });

  // The reports made so far, in the bridge's own folder, see bridgeService.
  const reportsMade = () => page.evaluate(() => fetch("/report/made").then((r) => r.json()));

  say("Report a Problem opens empty, with Report on, since the logs are worth sending alone, and Clear off, since there is nothing to clear");
  await field.waitFor();
  expect((await field.inputValue()) === "", `the field opens holding "${await field.inputValue()}"`);
  expect(!(await report.isDisabled()), "Report is off with nothing written");
  expect(await clear.isDisabled(), "Clear is on with nothing written");

  say("Report with nothing written makes a report with no words and no pictures, and the second click of a double click makes no second one");
  await report.click();
  await until(() => window.__calls.some((c) => c.name === "ReportProblem" && c.args?.[0] === "" && !c.failed));
  await settled();
  // The second click of the pair as the browser sends it, with its detail
  // 2, once the report is made and the window still stands.
  await report.evaluate((b) => b.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 2 })));
  await settled();
  const bare = await reportsMade();
  expect(JSON.stringify(bare) === JSON.stringify([{ text: "", pictures: 0 }]), `with nothing written the reports made are ${JSON.stringify(bare)}`);

  say("What is typed is kept as it is typed, so the window closed and opened again still holds it");
  await field.click();
  await page.keyboard.type(words);
  await until((w) => window.__calls.some((c) => c.name === "SaveReportText" && c.args?.[0] === w && !c.failed), words);
  await settled();
  await open();
  await until((w) => document.querySelector('textarea[aria-label="What happened"]')?.value === w, words);

  say("A picture pasted into the field is attached as a tile, and its words stay as they were");
  await field.focus();
  await page.evaluate(async () => {
    const canvas = document.createElement("canvas");
    canvas.width = 4;
    canvas.height = 3;
    const pen = canvas.getContext("2d");
    pen.fillStyle = "#c33";
    pen.fillRect(0, 0, 4, 3);
    const blob = await new Promise((done) => canvas.toBlob(done, "image/png"));
    const data = new DataTransfer();
    data.items.add(new File([blob], "Screenshot.png", { type: "image/png" }));
    document.querySelector('textarea[aria-label="What happened"]').dispatchEvent(new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true }));
  });
  const tile = page.getByRole("figure", { name: "Screenshot.png, 4 by 3" });
  await tile.waitFor();
  expect((await field.inputValue()) === words, `pasting a picture changed the words to "${await field.inputValue()}"`);

  say("Its bin removes the picture, whose tile keeps its place and offers it back, and Undo there puts it back");
  await tile.hover();
  await page.getByRole("button", { name: "Remove Screenshot.png", exact: true }).click();
  await until(() => !document.querySelector(".pictures figure"));
  const back = page.locator(".pictures .tile").getByRole("button", { name: "Undo", exact: true });
  await back.waitFor();
  await back.click();
  await tile.waitFor();
  await until(() => window.__calls.some((c) => c.name === "PutBackPicture" && !c.failed));

  say("Clear asks first, in the box that opens on the safe answer, and Cancel there keeps everything");
  await clear.click();
  const box = page.getByRole("dialog");
  await box.waitFor();
  expect(await page.evaluate(() => document.activeElement?.textContent.trim() === "Cancel"), "the box over Report a Problem does not open on Cancel");
  await box.getByRole("button", { name: "Cancel", exact: true }).click();
  await box.waitFor({ state: "detached" });
  expect((await field.inputValue()) === words && (await tile.count()) === 1, "Cancel in the box took something away");

  say("Clear in the box empties the words and the pictures, and the Edit menu's Undo brings both back");
  await clear.click();
  await box.getByRole("button", { name: "Clear", exact: true }).click();
  await box.waitFor({ state: "detached" });
  await until(() => document.querySelector('textarea[aria-label="What happened"]')?.value === "" && !document.querySelector(".pictures figure"));
  await until(() => window.__calls.some((c) => c.name === "ClearReport" && !c.failed));
  await settled();
  expect(await clear.isDisabled(), "Clear is on after it emptied the report");
  await menu("undo");
  await until((w) => document.querySelector('textarea[aria-label="What happened"]')?.value === w, words);
  await tile.waitFor();
  await settled();

  say("Report makes the report from the words and the picture, and the window starts the next one empty");
  await report.click();
  await until((w) => window.__calls.some((c) => c.name === "ReportProblem" && c.args?.[0] === w && !c.failed), words);
  await until(() => document.querySelector('textarea[aria-label="What happened"]')?.value === "" && !document.querySelector(".pictures .tile"));
  await settled();
  expect(await clear.isDisabled(), "Clear is on after the report was made");
  const made = await reportsMade();
  expect(made.length === 2 && made.some((m) => m.text === "The brief froze after Publish.\n" && m.pictures === 1), `the reports made are ${JSON.stringify(made)}`);
  await open();
  expect((await field.inputValue()) === "", "the window opened again holds the report made before");

  say("Report pressed as the window opens, before the words kept from before are back in the field, waits for them and sends them");
  const kept = "Collect stopped halfway.";
  await field.click();
  await page.keyboard.type(kept);
  await until((w) => window.__calls.some((c) => c.name === "SaveReportText" && c.args?.[0] === w && !c.failed), kept);
  await settled();
  let letGo = () => {};
  const released = new Promise((done) => (letGo = done));
  await page.route("**/call", async (route) => {
    if (route.request().postDataJSON().name.endsWith("ReportDraft")) await released;
    await route.continue();
  });
  await page.goto(new URL("/?window=report", url).href);
  await page.evaluate(() => window.__listening);
  await report.click();
  await page.getByRole("button", { name: "Making", exact: true }).waitFor();
  letGo();
  await until(() => window.__calls.some((c) => c.name === "ReportProblem" && !c.failed));
  await settled();
  await page.unroute("**/call");
  const early = await reportsMade();
  expect(early.length === 3 && early.some((m) => m.text === "Collect stopped halfway.\n"), `pressed before the words were back, the reports made are ${JSON.stringify(early)}`);

  say("Dictate double-clicked starts the dictation and the second click does not stop it, issue 341, and a click then stops it and keeps what was said");
  const stopsAsked = () => page.evaluate(() => window.__calls.filter((c) => c.name === "StopListening").length);
  const stopsBefore = await stopsAsked();
  // The second click of the pair comes as the browser sends it, with its
  // detail 2, as on Today's Collect.
  const dictated = await page.evaluate(async () => {
    const button = document.querySelector("button.dictate");
    button.click();
    button.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 2 }));
    button.dispatchEvent(new MouseEvent("dblclick", { bubbles: true, cancelable: true, detail: 2 }));
    await new Promise((done) => queueMicrotask(done));
    return button.getAttribute("aria-label");
  });
  expect(dictated === "Stop", `double-clicked, Dictate says ${dictated}`);
  await until(() => window.__calls.some((c) => c.name === "Listen" && !c.failed));
  await settled();
  expect((await stopsAsked()) === stopsBefore && (await page.locator("button.dictate").getAttribute("aria-label")) === "Stop", "the second click of the pair stopped the dictation");
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await until(() => document.querySelector('textarea[aria-label="What happened"]')?.value.includes("Every operator has to act on it."));

  say("Report pressed while the words of a dictation are written down, which then fails, makes no report, since they said something, and pressed again it sends the logs alone");
  await field.fill("");
  await settled();
  const before = (await reportsMade()).length;
  let fail = () => {};
  const failing = new Promise((done) => (fail = done));
  await page.route("**/call", async (route) => {
    if (!route.request().postDataJSON().name.endsWith("StopListening")) return route.continue();
    await failing;
    await route.fulfill({ status: 500, body: "the speech model stopped" });
  });
  await page.getByRole("button", { name: "Dictate", exact: true }).click();
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await report.click();
  await page.getByRole("button", { name: "Making", exact: true }).waitFor();
  fail();
  await report.waitFor();
  await settled();
  await page.unroute("**/call");
  expect((await reportsMade()).length === before, "a dictation that failed was sent as a report with nothing written");
  await report.click();
  await until(() => window.__calls.some((c) => c.name === "ReportProblem" && c.args?.[0] === "" && !c.failed));
  await settled();
  expect((await reportsMade()).length === before + 1, "Report pressed again made no report of the logs alone");

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  await browser.close();
  process.exit(1);
}
await browser.close();
