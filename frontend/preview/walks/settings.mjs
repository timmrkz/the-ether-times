// The walk of Settings against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go: a key saved is said to be saved and
// never shown again, and its removal asks first, a budget saves as it is
// typed and is there when Settings opens again, a search shows only what
// it found with the letters it found marked, a shortcut takes the key it
// is given, leaving the act that had it with none until the arrow gives
// both theirs back, the theme picked is worn at once, the profiles links
// open in are read only as their list opens, and an X account
// connected before the app read bookmarks asks for Connect, there and in
// a toast on Today as Collect runs. Publish to is walked in substack.mjs.
// See The walks in docs/TESTING.md.
//
//   node preview/walks/settings.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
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
  await open();

  say("A key that cannot be one is refused at its field with why, said as a sentence, and nothing is saved");
  const exa = page.getByRole("textbox", { name: "Exa API key", exact: true });
  expect((await keySays("Exa API key")) === "Not saved", `the Exa key says ${await keySays("Exa API key")} before one is saved`);
  await exa.fill("not a key");
  await exa.press("Enter");
  await until(() => window.__calls.some((c) => c.name === "SaveKey" && c.failed));
  await until(() => [...document.querySelectorAll(".settings .item")].some((r) => r.querySelector(".head")?.textContent === "Exa API key" && r.querySelector(".error")?.textContent.startsWith("That does not look like the Exa API key")));

  say("A key saved says Saved, its field gives way to its bin, and the key is never shown again, after a restart too");
  const secret = "exa-walk-5f1c2b9e";
  await exa.fill(secret);
  await page.locator(".settings .item", { has: exa }).getByRole("button", { name: "Save", exact: true }).click();
  await until(() => [...document.querySelectorAll(".settings .item")].some((r) => r.querySelector(".head")?.textContent === "Exa API key" && r.querySelector(".words .small")?.textContent.trim() === "Saved"));
  const shown = async () =>
    page.evaluate((secret) => document.body.innerText.includes(secret) || [...document.querySelectorAll("input")].some((i) => i.value.includes(secret)), secret);
  expect(!(await shown()), "the saved key shows on Settings");
  expect((await exa.count()) === 0, "the field of a saved key is still there");
  await open();
  expect((await keySays("Exa API key")) === "Saved" && !(await shown()), `opened again, the Exa key says ${await keySays("Exa API key")}`);

  say("Its bin asks first, in the box that opens on Cancel, and Remove there takes the key away and gives its field back");
  await page.getByRole("button", { name: "Remove the Exa API key", exact: true }).click();
  const box = page.getByRole("dialog");
  await box.waitFor();
  expect(await page.evaluate(() => document.activeElement?.textContent.trim() === "Cancel"), "the box for the key does not open on Cancel");
  await box.getByRole("button", { name: "Remove", exact: true }).click();
  await box.waitFor({ state: "detached" });
  await exa.waitFor();
  expect((await keySays("Exa API key")) === "Not saved", `removed, the Exa key says ${await keySays("Exa API key")}`);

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

  say("A search shows only the settings it found, with the letters it found marked, and Escape brings every setting back");
  const search = page.getByRole("textbox", { name: "Search settings", exact: true });
  await search.fill("blurb");
  await until(() => document.querySelector(".settings mark")?.textContent.toLowerCase() === "blurb");
  expect((await budget.count()) === 0, "the search for blurb still shows the budgets");
  expect((await page.getByRole("switch", { name: "Publish to Kit", exact: true }).count()) === 0, "the search for blurb still shows Publish to");
  await search.press("Escape");
  await budget.waitFor();
  expect((await search.inputValue()) === "" && (await page.locator(".settings mark").count()) === 0, "Escape did not empty the search and its marks");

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

  say("The profiles links open in are read only as their list opens, and one picked is said after macOS refuses them, as on Tim's Mac on 23 December 2026");
  const looks = () => page.evaluate(() => window.__calls.filter((c) => c.name === "LinksChoices").length);
  await page.evaluate(() => fetch("/browsers/there", { method: "POST" }));
  await open();
  expect((await looks()) === 0, "the browsers were read as Settings opened");
  const links = page.locator('button.pick[aria-label="Links open in"]');
  await links.click();
  await page.locator('[role="option"]', { hasText: "Work" }).click();
  await until(() => document.querySelector('button.pick[aria-label="Links open in"]')?.textContent.trim() === "Work");
  // One picked while the browsers are still read again stays picked.
  let answer;
  const held = new Promise((go) => (answer = go));
  await page.route("**/call", async (route) => {
    const res = await route.fetch();
    if (route.request().postData()?.includes("LinksChoices")) await held;
    await route.fulfill({ response: res });
  });
  await links.click();
  await page.locator('[role="option"]', { hasText: "Personal" }).click();
  await until(() => document.querySelector('button.pick[aria-label="Links open in"]')?.textContent.trim() === "Personal");
  answer();
  await settled();
  await page.unroute("**/call");
  expect((await links.textContent()).trim() === "Personal", "the read of the browsers took the profile picked back");
  await links.click();
  await page.locator('[role="option"]', { hasText: "Work" }).click();
  await until(() => document.querySelector('button.pick[aria-label="Links open in"]')?.textContent.trim() === "Work");
  await settled();
  await page.evaluate(() => fetch("/browsers/refused", { method: "POST" }));
  await open();
  expect((await keySays("Links open in")) === "Google Chrome · Work" && (await looks()) === 0, `the row says ${await keySays("Links open in")} after ${await looks()} looks`);
  // The search finds the row by that line, with its letters marked.
  await search.fill("chrome");
  await until(() => [...document.querySelectorAll(".settings mark")].some((m) => m.textContent === "Chrome"));
  expect((await links.count()) === 1 && (await budget.count()) === 0, "the search for chrome does not show the links alone");
  await search.press("Escape");
  await budget.waitFor();
  await links.click();
  await page.getByText("macOS blocks 5 browsers", { exact: true }).waitFor();
  expect((await page.locator('[role="option"]').allTextContents()).map((t) => t.trim()).join() === "Work,Open System Settings", "the list refused does not keep the profile chosen");
  // Its last row asks for System Settings, which the bridge has none of,
  // so the row says so, and the profile stays picked.
  await page.locator('[role="option"]', { hasText: "Open System Settings" }).click();
  await until(() => window.__calls.some((c) => c.name === "AllowBrowsers" && c.failed));
  await settled();
  expect((await links.textContent()).trim() === "Work" && (await keySays("Links open in")).includes("System Settings"), `the row says ${await keySays("Links open in")}`);
  await page.getByRole("button", { name: "Why the profiles cannot be shown", exact: true }).waitFor({ state: "attached" });
  await settled();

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
