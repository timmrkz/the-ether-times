// The walk of Settings against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go: every page whose read fails says so
// in its place, with Try again and Report, a key saved is said to be saved and
// never shown again, and its removal asks first, a budget saves as it is
// typed and is there when Settings opens again, a search shows only what
// it found with the letters it found marked, a shortcut takes the key it
// is given, leaving the act that had it with none until the arrow gives
// both theirs back, the theme picked is worn at once, the profile links
// open in is pasted as its path, and an X account
// connected before the app read bookmarks asks for Connect, there and in
// a toast on Today as Collect runs. Publish to is walked in substack.mjs.
// See The walks in docs/TESTING.md.
//
//   node preview/walks/settings.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { launch, lineEnds } from "../walk-browser.mjs";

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
const saved = (key, value) =>
  until(([key, value]) => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === key && c.args?.[1] === value && !c.failed), [key, value]);
// The line under a key's name in Settings.
const keySays = (title) =>
  page.evaluate((title) => {
    const row = [...document.querySelectorAll(".settings .item")].find((r) => r.querySelector(".head")?.textContent === title);
    return row?.querySelector(".words .small")?.textContent.trim() ?? null;
  }, title);

try {
  await page.addInitScript(() => localStorage.setItem("sidebar", "closed"));
  // Settings as it opens from the sidebar, and again as after a restart.
  const open = async () => {
    await page.goto(url);
    await page.evaluate(() => window.__listening);
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page.mouse.move(700, 300);
    await page.getByRole("textbox", { name: "Search settings", exact: true }).waitFor();
    await settled();
  };

  say("A page that cannot be read says so in its place with why, Try again and Report, never as if there were nothing, and Today says No stories yet only once it was read, issue 572");
  const pagesRead = { Today: "Today", Sources: "Sources", Searches: "Searches", Tags: "Tags", Updates: "Updates", Settings: "Keys" };
  const why = "the settings could not be read: input/output error";
  let answerToday;
  const todayHeld = new Promise((go) => (answerToday = go));
  await page.route("**/call", async (route) => {
    const name = route.request().postDataJSON().name.split(".").at(-1);
    if (!Object.values(pagesRead).includes(name)) return route.continue();
    if (name === "Today") await todayHeld;
    await route.fulfill({ status: 500, body: why });
  });
  await page.goto(url);
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).waitFor();
  expect((await page.locator("main .empty").count()) === 0, `while Today is read for the first time it says ${await page.locator("main .empty").allInnerTexts()}`);
  answerToday();
  const failedPage = page.locator("main .empty", { hasText: "Could not read" });
  const goTo = async (name) => {
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name, exact: true }).click();
    await page.mouse.move(700, 300);
  };
  for (const name of Object.keys(pagesRead)) {
    await goTo(name);
    await failedPage.waitFor();
    const says = await failedPage.innerText();
    const [head, line] = says.split("\n").filter(Boolean);
    expect(head === (name === "Today" ? "Could not read Today" : `Could not read the ${name.toLowerCase()}`) && line.toLowerCase().includes(why), `${name} says ${JSON.stringify(says)}`);
    expect((await page.locator("main .switch .count").count()) === 0, `${name} counts what it could not read: ${await page.locator("main .switch .count").allInnerTexts()}`);
    await failedPage.getByRole("button", { name: "Report", exact: true }).click();
    await until(([head, why]) => window.__calls.some((c) => c.name === "ReportAbout" && c.args[0].startsWith(head.replace("Could not read ", "").replace(/^t/, "T")) && c.args[0].toLowerCase().includes(why)), [head, why]);
  }

  say("Try again that fails keeps saying so, and once the read answers the page is there, issue 572");
  await goTo("Sources");
  const asksOf = (name) => page.evaluate((name) => window.__calls.filter((c) => c.name === name).length, name);
  const asked = await asksOf("Sources");
  await failedPage.getByRole("button", { name: "Try again", exact: true }).click();
  await until((n) => window.__calls.filter((c) => c.name === "Sources" && c.failed).length > n - 1, asked + 1);
  await failedPage.getByRole("button", { name: "Try again", exact: true }).waitFor();
  await page.unroute("**/call");
  await failedPage.getByRole("button", { name: "Try again", exact: true }).click();
  await page.locator(".stats .stat").first().waitFor();
  expect((await failedPage.count()) === 0, "Sources still says it could not be read over its list");
  // Today is read as the app opens, so it says so until it is asked again.
  await goTo("Today");
  await failedPage.getByRole("button", { name: "Try again", exact: true }).click();
  await until(() => document.querySelector(".today .empty h1")?.textContent === "No stories yet");
  await open();

  say("Only the texts are checked for spelling as they are typed, never a key, a shortcut, a link, a name or the search");
  const checkedAre = (labels) => until((labels) => [...document.querySelectorAll("input:not([type=number], [type=password]), textarea")].filter((f) => f.spellcheck).map((f) => f.getAttribute("aria-label")).sort().join() === labels, labels);
  const texts = "Editorial brief,Footer,Heading at the top,Line under the heading,Reader knows,Research questions,Subject,Writing style";
  await checkedAre(texts);

  say("Check spelling and grammar turned off leaves no text checked, there at once, after a restart, and in the report window, and turned on again they are");
  const spelling = (on) => page.getByRole("switch", { name: "Check spelling and grammar", exact: true, checked: on });
  await spelling(true).click();
  await spelling(false).waitFor();
  await checkedAre("");
  await page.goto(new URL("/?window=report", url).href);
  await page.evaluate(() => window.__listening);
  await until(() => document.querySelector('textarea[aria-label="What happened"]')?.spellcheck === false);
  await open();
  await checkedAre("");
  await spelling(false).click();
  await checkedAre(texts);

  say("With a key missing that the app does no work without, the dot on Settings in the sidebar is red, and Collect takes no press and says what to set up, which leads to its row in Settings, as Tim asked on 30 December 2026, when the reading model was missing and only Settings knew");
  const settingsDot = page.locator('aside button[aria-label="Settings"] .dot');
  expect(((await settingsDot.getAttribute("class")) ?? "").split(" ").includes("err"), `the dot on Settings is ${await settingsDot.getAttribute("class")}`);
  await goTo("Today");
  const collect = page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true });
  expect(await collect.isDisabled(), "Collect can be pressed without the Exa key");
  const collectBox = await collect.boundingBox();
  await page.mouse.move(collectBox.x + collectBox.width / 2, collectBox.y + collectBox.height / 2);
  const setUpFirst = page.locator(".bubble", { hasText: "Set up first in Settings" });
  await setUpFirst.waitFor();
  expect((await setUpFirst.innerText()).includes("Exa API key Not saved. Research searches the web with it."), `the bubble says ${await setUpFirst.innerText()}`);
  // The keyboard reaches why too, with Tab.
  await page.mouse.move(700, 500);
  await setUpFirst.waitFor({ state: "detached" });
  for (let tabs = 0; tabs < 30 && !(await page.evaluate(() => document.activeElement?.getAttribute("role") === "group")); tabs++) await page.keyboard.press("Tab");
  await setUpFirst.waitFor();
  await setUpFirst.getByRole("button", { name: "Exa API key", exact: true }).click();
  await page.getByRole("textbox", { name: "Exa API key", exact: true }).waitFor();
  expect((await page.getByRole("textbox", { name: "Search settings", exact: true }).inputValue()) === "Exa API key", "the link in the bubble does not show the row of the key");
  await open();

  say("A key that cannot be one is refused at its field with why, said as a sentence, and nothing is saved");
  const exa = page.getByRole("textbox", { name: "Exa API key", exact: true });
  expect((await keySays("Exa API key")) === "Not saved. Research searches the web with it.", `the Exa key says ${await keySays("Exa API key")} before one is saved`);
  // How the line and the words of Save go once the key is answered, which is
  // held on its way so the line is heard from its beginning.
  const exaRow = page.locator(".settings .item", { has: exa });
  const saveEnds = async (press) => {
    await page.evaluate(() => window.__hold("SaveKey"));
    await press();
    await until(() => [...document.querySelectorAll(".settings .item button")].some((b) => b.textContent.trim() === "Saving"));
    const at = await page.evaluate(() => [...document.querySelectorAll(".settings .item button.act")].findIndex((b) => b.textContent.trim() === "Saving"));
    const heard = await lineEnds(page, ".settings .item button.act", at);
    await page.evaluate(() => window.__release("SaveKey"));
    return heard;
  };
  await exa.fill("not a key");
  const refusedEnds = await saveEnds(() => exa.press("Enter"));
  await until(() => window.__calls.some((c) => c.name === "SaveKey" && c.failed));
  await until(() => [...document.querySelectorAll(".settings .item")].some((r) => r.querySelector(".head")?.textContent === "Exa API key" && r.querySelector(".error")?.textContent.startsWith("That does not look like the Exa API key")));
  await exaRow.getByRole("button", { name: "Save", exact: true }).waitFor();
  expect((await refusedEnds()) === "waiting, fades, Save", `the line of a key refused and its Save went ${await refusedEnds()}`);

  say("A key saved says Saved, its field gives way to its bin, and the key is never shown again, after a restart too");
  const secret = "exa-walk-5f1c2b9e";
  await exa.fill(secret);
  // Its row says Saved only once the line of Save has gone.
  const savedEnds = await saveEnds(() => exaRow.getByRole("button", { name: "Save", exact: true }).click());
  await until(() => [...document.querySelectorAll(".settings .item")].some((r) => r.querySelector(".head")?.textContent === "Exa API key" && r.querySelector(".words .small")?.textContent.trim() === "Saved"));
  const shown = async () =>
    page.evaluate((secret) => document.body.innerText.includes(secret) || [...document.querySelectorAll("input")].some((i) => i.value.includes(secret)), secret);
  expect((await savedEnds()) === "waiting, fades", `the line of a key saved went ${await savedEnds()}`);
  expect(!(await shown()), "the saved key shows on Settings");
  expect((await exa.count()) === 0, "the field of a saved key is still there");
  await open();
  expect((await keySays("Exa API key")) === "Saved" && !(await shown()), `opened again, the Exa key says ${await keySays("Exa API key")}`);

  say("Its bin asks first, in the box that opens on Cancel, Escape puts the box away with no ring on the bin, as the user asked on 28 December 2026, and Remove there takes the key away and gives its field back");
  await page.getByRole("button", { name: "Remove the Exa API key", exact: true }).click();
  const box = page.getByRole("dialog");
  await box.waitFor();
  expect(await page.evaluate(() => document.activeElement?.textContent.trim() === "Cancel"), "the box for the key does not open on Cancel");
  await page.keyboard.press("Escape");
  await box.waitFor({ state: "detached" });
  await settled();
  expect(await page.evaluate(() => document.activeElement === document.body), "the box left the keyboard on the bin as it closed");
  expect((await keySays("Exa API key")) === "Saved", "Escape in the box removed the key");
  await page.getByRole("button", { name: "Remove the Exa API key", exact: true }).click();
  await box.waitFor();
  await box.getByRole("button", { name: "Remove", exact: true }).click();
  await box.waitFor({ state: "detached" });
  await exa.waitFor();
  expect((await keySays("Exa API key")) === "Not saved. Research searches the web with it.", `removed, the Exa key says ${await keySays("Exa API key")}`);

  say("A budget saves as it is typed, with no Save, and is there when Settings opens again");
  const budget = page.getByRole("spinbutton", { name: "Monthly budget for X, in dollars", exact: true });
  await budget.fill("25");
  await saved("x_monthly_budget_usd", "25");
  await settled();
  await open();
  expect((await budget.inputValue()) === "25", `opened again, the budget for X is ${await budget.inputValue()}`);

  say("A field typed into while what was typed before is saved keeps every letter and the caret where it is, issue 500, and shows the setting as it was kept once it is left");
  const style = page.getByRole("textbox", { name: "Writing style", exact: true });
  const styleWas = await style.inputValue();
  await style.fill("First words. Last words.");
  await saved("house_style", "First words. Last words.");
  await settled();
  await style.evaluate((el) => el.setSelectionRange(11, 11));
  await page.evaluate(() => window.__hold("SetEditorSetting"));
  await page.keyboard.type(" and");
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args[1] === "First words and. Last words."));
  await page.keyboard.type(" mo");
  await page.evaluate(() => window.__release("SetEditorSetting"));
  await saved("house_style", "First words and mo. Last words.");
  await settled();
  await page.keyboard.type("re");
  expect((await style.inputValue()) === "First words and more. Last words.", `typed through a save, the field reads ${await style.inputValue()}`);
  await settled();
  const sendAt = page.getByRole("textbox", { name: "Send at", exact: true });
  const sendWas = await sendAt.inputValue();
  await sendAt.fill(" 9:05 ");
  await settled();
  expect((await sendAt.inputValue()) === " 9:05 ", `with the keyboard still in it, Send at reads ${await sendAt.inputValue()}`);
  await sendAt.press("Escape");
  await until(() => document.querySelector('[aria-label="Send at"]').value === "09:05");
  // Left before it is saved, it shows what was typed until it is.
  await sendAt.fill(" 9:06 ");
  await sendAt.press("Escape");
  expect((await sendAt.inputValue()) === " 9:06 ", `left and not saved yet, Send at reads ${await sendAt.inputValue()}`);
  await settled();
  await until(() => document.querySelector('[aria-label="Send at"]').value === "09:06");
  // Refused, a search away and back it still shows what was typed, with why.
  await sendAt.fill("25:99");
  await settled();
  await until(() => document.querySelector('[aria-label="Send at"]').closest(".item").querySelector(".error"));
  const seek = page.getByRole("textbox", { name: "Search settings", exact: true });
  await seek.fill("blurb");
  await sendAt.waitFor({ state: "detached" });
  await seek.press("Escape");
  await sendAt.waitFor();
  expect((await sendAt.inputValue()) === "25:99", `refused and searched away, Send at reads ${JSON.stringify(await sendAt.inputValue())}`);
  await sendAt.fill(sendWas);
  await style.fill(styleWas);
  await settled();

  say("A search shows only the settings it found, with the letters it found marked, and Escape brings every setting back, from the field and from anywhere on the page. A press does one thing: the question of Cmd+Q, the sidebar the pointer opened, a bubble open and a setting being typed in each take it first and keep the search");
  const search = page.getByRole("textbox", { name: "Search settings", exact: true });
  await search.fill("blurb");
  await until(() => document.querySelector(".settings mark")?.textContent.toLowerCase() === "blurb");
  expect((await budget.count()) === 0, "the search for blurb still shows the budgets");
  expect((await page.getByRole("switch", { name: "Publish to Ghost", exact: true }).count()) === 0, "the search for blurb still shows Publish to");
  await search.press("Escape");
  await budget.waitFor();
  expect((await search.inputValue()) === "" && (await page.locator(".settings mark").count()) === 0, "Escape did not empty the search and its marks");
  await search.fill("chrome");
  await budget.waitFor({ state: "detached" });
  const about = page.getByRole("button", { name: "About Links open in", exact: true });
  await about.click();
  await page.locator(".bubble").waitFor();
  // The pointer stays on the mark, as it does after a click.
  await page.keyboard.press("Escape");
  await page.locator(".bubble").waitFor({ state: "detached" });
  expect((await search.inputValue()) === "chrome", "the Escape that closed the bubble emptied the search");
  // Opened again, and then the sidebar by the pointer, which lies over it.
  await about.click();
  await page.locator(".bubble").waitFor();
  await page.mouse.move(20, 300);
  await until(() => document.querySelector("aside").classList.contains("open"));
  // The question of Cmd+Q lies over both, and Go hears that it was taken away.
  await page.evaluate(() => fetch("/quit/ask", { method: "POST" }));
  await page.locator(".leaving").waitFor();
  await page.keyboard.press("Escape");
  await until(() => window.__calls.filter((c) => c.name === "StayOpen").length === 1);
  await page.locator(".leaving").waitFor({ state: "detached" });
  expect(await page.evaluate(() => document.querySelector("aside").classList.contains("open")), "the Escape that took the question away closed the sidebar");
  expect((await page.locator(".bubble").count()) === 1, "the Escape that took the question away closed the bubble");
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector("aside").classList.contains("open"));
  expect((await page.locator(".bubble").count()) === 1, "one Escape closed the sidebar and the bubble together");
  await page.mouse.move(700, 400);
  await page.keyboard.press("Escape");
  await page.locator(".bubble").waitFor({ state: "detached" });
  expect((await search.inputValue()) === "chrome", "the Escape that closed the bubble after the sidebar emptied the search");
  await page.getByRole("textbox", { name: "Links open in", exact: true }).click();
  await page.keyboard.press("Escape");
  await until(() => document.activeElement === document.body);
  expect((await search.inputValue()) === "chrome", "the Escape that left the field of a setting emptied the search");
  await page.mouse.move(20, 300);
  await until(() => document.querySelector("aside").classList.contains("open"));
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector("aside").classList.contains("open"));
  expect((await search.inputValue()) === "chrome", "the Escape that closed the sidebar emptied the search");
  await page.mouse.move(700, 400);
  await page.keyboard.press("Escape");
  await budget.waitFor();
  expect((await search.inputValue()) === "", "Escape outside the field did not empty the search");

  say("A shortcut takes the key it is given, the act that had it is left with none and says so, and its arrow gives both back the keys they came with");
  const cap = (name) => page.getByRole("button", { name: new RegExp(`^${name}: `) });
  await cap("Queue").click();
  await until(() => document.querySelector('.tile .cap[aria-pressed="true"]')?.textContent === "Press the new key");
  await page.keyboard.press("x");
  await page.getByRole("button", { name: "Queue: X", exact: true }).waitFor();
  await page.getByRole("button", { name: "Reject: None", exact: true }).waitFor();
  await page.getByText("Reject has no shortcut now. X went to Queue.", { exact: true }).waitFor();
  await page.getByRole("button", { name: "Reject back to X", exact: true }).click();
  await page.getByRole("button", { name: "Reject: X", exact: true }).waitFor();
  await page.getByRole("button", { name: "Queue: Q", exact: true }).waitFor();
  await page.getByText("Queue is back on Q. X went to Reject.", { exact: true }).waitFor();
  await cap("Queue").click();
  await until(() => document.querySelector('.tile .cap[aria-pressed="true"]')?.textContent === "Press the new key");
  await page.keyboard.press("Space");
  await page.getByText("The space bar is no shortcut. Pick another for Queue.", { exact: true }).waitFor();
  await page.getByRole("button", { name: "Queue: Q", exact: true }).waitFor();
  expect((await page.getByText("Press the new key", { exact: true }).count()) === 0, "the space bar refused still waits for a key");
  await settled();

  say("The theme picked is worn at once, and As the system wears the Mac's again");
  const theme = page.locator('button.pick[aria-label="Theme"]');
  await theme.click();
  await page.locator('[role="option"]', { hasText: "Light" }).click();
  await until(() => document.documentElement.dataset.theme === "light");
  await theme.click();
  await page.locator('[role="option"]', { hasText: "As the system" }).click();
  await until(() => document.documentElement.dataset.theme === undefined);

  say("The Profile Path pasted into Links open in says the browser and the profile it stands for, is there when Settings opens again, is found by chrome, and one that is none is refused at the field");
  const links = page.getByRole("textbox", { name: "Links open in", exact: true });
  const linksSay = (what) =>
    until((what) => [...document.querySelectorAll(".settings .item")].some((r) => r.querySelector(".head")?.textContent.startsWith("Links open in") && r.querySelector(".words .small")?.textContent.trim().startsWith(what)), what);
  await linksSay("Links open where the Mac opens them");
  await links.fill("Profile 1");
  await linksSay("That is no Profile Path of Chrome");
  await links.fill("/Users/tim/Library/Application Support/Google/Chrome/Profile 1");
  await linksSay("Google Chrome · Profile 1");
  await open();
  await linksSay("Google Chrome · Profile 1");
  expect((await links.inputValue()) === "~/Library/Application Support/Google/Chrome/Profile 1", `the field holds ${await links.inputValue()}`);
  // At the foot of the page, scrolled to: the mark is on the row the pointer
  // is on, and says how to find the path.
  await links.hover();
  await page.getByRole("button", { name: "About Links open in", exact: true }).hover();
  await page.getByText("copy the path beside Profile Path").waitFor();
  const mark = await page.getByRole("button", { name: "About Links open in", exact: true }).boundingBox();
  const field = await links.boundingBox();
  expect(Math.abs(mark.y - field.y) < 80, `the mark of Links open in is ${Math.round(mark.y - field.y)} px from its field`);
  await search.fill("chrome");
  await until(() => [...document.querySelectorAll(".settings mark")].some((m) => m.textContent === "Chrome"));
  expect((await links.count()) === 1 && (await budget.count()) === 0, "the search for chrome does not show the links alone");
  await search.press("Escape");
  await budget.waitFor();
  await links.fill("");
  await linksSay("Links open where the Mac opens them");

  say("An X account connected before the app read its bookmarks still posts, and asks for Connect once more with no Client ID to paste");
  await page.evaluate(() => fetch("/x/connect", { method: "POST", body: "0" }));
  await open();
  expect((await keySays("X account")) === "Posts as @ethertimes. Connect again to read its bookmarks", `the X account says ${await keySays("X account")}`);
  const xRow = page.locator(".settings .item", { hasText: "X account" });
  expect(await xRow.getByRole("button", { name: "Connect", exact: true }).isEnabled(), "Connect cannot be pressed");
  expect((await xRow.getByRole("textbox").count()) === 0, "the row asks for the Client ID again");

  say("Collect with that sign-in says on Today that the bookmarks were not read and what to press, once, with no Report, as in Tim's report of 22 December 2026, where they were missing from the brief with nothing said");
  const added = await page.evaluate(() =>
    fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "main.EtherTimes.AddSources", args: ["https://x.com/i/bookmarks", false] }) }).then((r) => r.text()),
  );
  expect(JSON.parse(added).added === 1, `the bookmarks were not added: ${added}`);
  // Collect takes a press once the last key it needs is there.
  await exa.fill(secret);
  await page.locator(".settings .item", { has: exa }).getByRole("button", { name: "Save", exact: true }).click();
  await exa.waitFor({ state: "detached" });
  await page.locator('nav.pages button[aria-label="Today"]').click();
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).click();
  const unread = page.locator(".toasts .toast", { hasText: "Your bookmarks on X were not read. Press Connect on X account in Settings once more" });
  await unread.waitFor();
  expect((await unread.getByRole("button", { name: "Report" }).count()) === 0, "what waits for Connect offers a Report");
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).waitFor();
  expect((await unread.count()) === 1, `the toast stands ${await unread.count()} times`);

  expect(errors.length === 0, `the page threw: ${errors.join(" | ")}`);
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const calls = await page.evaluate(() => window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`)).catch(() => []);
  if (calls.length) console.error(`walk: calls that failed: ${calls.join(" | ")}`);
  await browser.close();
  process.exit(1);
}
await browser.close();
