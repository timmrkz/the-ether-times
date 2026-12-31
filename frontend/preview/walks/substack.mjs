// The walk of a brief handed to Substack against the real Go side,
// through the bridge in cmd/ethertimes-app/bridge_test.go, with the
// clipboard, the browser and the publication's feed stood in for: Ghost
// switched off and Substack on under Publish to in Settings, the copy
// buttons that show on the subject and the email while the pointer is on
// them, and Publish, which then marks the brief sent, five seconds
// in which it can be taken back later, and only once the email was copied. Nothing goes through Ghost. On its way
// it checks that the tiles of Settings stack rather than squeeze as the
// window narrows. See The walks in docs/TESTING.md.
//
//   node preview/walks/substack.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { tmpdir } from "node:os";
import { join } from "node:path";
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
async function press(key) {
  await page.keyboard.press(key);
  await settled();
}
function expect(ok, what) {
  if (!ok) throw new Error(what);
}
const called = (name) => page.evaluate((name) => window.__calls.filter((c) => c.name === name && !c.failed).length, name);

try {
  await page.addInitScript(() => {
    try {
      localStorage.setItem("sidebar", "closed");
    } catch {
      // The email's frame has no storage.
    }
  });
  // The page's clock is the walk's: it runs as time does, and is stepped
  // over the seconds a Publish can be taken back in.
  await page.clock.install();
  await page.goto(url);
  await page.evaluate(() => window.__listening);

  say("Under Publish to in Settings, Ghost is switched off and Substack on, its address typed on its tile, and all is kept");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  say("At the usual width Publish to is two tiles to a row, the one left alone spanning its row")
  await page.getByRole("switch", { name: "Publish to Substack", exact: true }).waitFor();
  const rows = await page.evaluate(() => {
    const all = document.querySelector(".places").getBoundingClientRect();
    return [...document.querySelectorAll(".places .place")].map((tile) => {
      const box = tile.getBoundingClientRect();
      return { top: Math.round(box.top), whole: Math.abs(box.width - all.width) < 1 };
    });
  });
  expect(rows.length >= 3, `Publish to shows ${rows.length} tiles`);
  expect(rows[0].top === rows[1].top && !rows[0].whole, "the first two tiles of Publish to are not side by side");
  expect(rows.length % 2 === 0 || (rows.at(-1).top > rows[0].top && rows.at(-1).whole), "a tile alone on its row does not take the row");
  for (const width of [560, 390]) {
    say(`In a window ${width} px wide, the tiles of Publish to and of the shortcuts stack, and a model's controls go under its name, so nothing runs under or past anything`);
    await page.setViewportSize({ width, height: 800 });
    await settled();
    const squeezed = await page.evaluate(() => {
      const out = [];
      const inside = (a, b) => a.left >= b.left - 0.5 && a.right <= b.right + 0.5;
      for (const tile of document.querySelectorAll(".places .place")) {
        const box = tile.getBoundingClientRect();
        const name = tile.querySelector(".head").getBoundingClientRect();
        const turn = tile.querySelector('[role="switch"]').getBoundingClientRect();
        if (name.right > turn.left) out.push(`${tile.textContent.trim().slice(0, 12)}: its name runs under its switch`);
        for (const line of tile.querySelectorAll(".small")) if (!inside(line.getBoundingClientRect(), box) || line.scrollWidth > line.clientWidth) out.push(`${line.textContent}: past its tile`);
        const field = tile.querySelector("input.line");
        if (field) {
          const cs = getComputedStyle(field);
          const pen = document.createElement("canvas").getContext("2d");
          pen.font = `${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
          const room = field.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight);
          if (pen.measureText(field.value || field.placeholder).width > room) out.push(`${field.placeholder}: cut short`);
        }
      }
      for (const tile of document.querySelectorAll(".tiles .tile")) {
        const box = tile.getBoundingClientRect();
        for (const keys of tile.querySelectorAll(".caps")) if (!inside(keys.getBoundingClientRect(), box)) out.push(`${tile.textContent.trim()}: its key runs past its tile`);
      }
      for (const card of document.querySelectorAll(".card")) {
        const list = card.querySelector(".item > button.pick");
        if (!list) continue;
        const head = card.querySelector(".item .words .head");
        const line = parseFloat(getComputedStyle(head).lineHeight);
        if (head.getBoundingClientRect().height > line * 1.5) out.push(`${head.textContent}: its name takes more than a line`);
        if (!inside(list.getBoundingClientRect(), card.getBoundingClientRect())) out.push(`${head.textContent}: its list runs past its card`);
      }
      return out;
    });
    expect(squeezed.length === 0, `squeezed at ${width} wide: ${squeezed.join(", ")}`);
  }
  await page.setViewportSize({ width: 1280, height: 800 });
  await settled();
  say("A search for Substack in Settings shows its tile under Publish to, and only that tile");
  const searchField = page.getByRole("textbox", { name: "Search settings", exact: true });
  await searchField.fill("substack");
  await page.getByRole("switch", { name: "Publish to Substack", exact: true }).waitFor();
  expect((await page.getByRole("switch", { name: "Publish to Ghost", exact: true }).count()) === 0, "the search for Substack shows Ghost's tile");
  await searchField.fill("");
  const ghost = page.getByRole("switch", { name: "Publish to Ghost", exact: true });
  await ghost.waitFor();
  const substack = page.getByRole("switch", { name: "Publish to Substack", exact: true });
  expect((await ghost.getAttribute("aria-checked")) === "true" && (await substack.getAttribute("aria-checked")) === "false", "Ghost is not the one place that emails switched on at first");
  // X is a tile of its own, as Tim asked on 19 December 2026, switched
  // on and saying it needs connecting while it is not.
  const xTile = page.locator(".place", { has: page.getByRole("switch", { name: "Publish to X", exact: true }) });
  expect((await xTile.getByRole("switch").getAttribute("aria-checked")) === "true", "X's tile is not switched on");
  expect((await xTile.textContent()).includes("Needs connecting, under Keys"), "X's tile does not say it needs connecting");
  // Farcaster is a tile of its own, switched off until Tim has the
  // account, as he asked on 19 December 2026, with its channel on it.
  const fcTile = page.locator(".place", { has: page.getByRole("switch", { name: "Publish to Farcaster", exact: true }) });
  expect((await fcTile.getByRole("switch").getAttribute("aria-checked")) === "false", "Farcaster's tile is switched on at first");
  expect((await fcTile.textContent()).includes("Needs the Neynar key and its signer, under Keys"), "Farcaster's tile does not say what it needs");
  expect((await fcTile.getByRole("textbox", { name: "Channel on Farcaster" }).inputValue()) === "ethereum", "Farcaster's channel is not /ethereum at first");
  say("Ghost's tile says what it needs, its address and its token, and once the address is typed, pasted from any page of its admin, only the token, with the site's host alone kept in the field");
  const ghostSays = () => page.locator(".place", { has: ghost }).textContent();
  expect((await ghostSays()).includes("Needs its address, and its token under Keys"), `Ghost's tile says ${await ghostSays()}`);
  const ghostAddress = page.getByRole("textbox", { name: "Ghost address", exact: true });
  await ghostAddress.fill("https://theethertimes.ghost.io/ghost/#/settings");
  await until(() => [...document.querySelectorAll(".place")].some((p) => p.querySelector('[aria-label="Publish to Ghost"]') && p.textContent.includes("Needs its token, under Keys")));
  await ghostAddress.blur();
  await until(() => document.querySelector('input[aria-label="Ghost address"]')?.value === "theethertimes.ghost.io");

  say("The site's own domain typed on Ghost's tile becomes the ghost.io address behind it once the field is left, and an address no Ghost answers at is refused at the field, which keeps what was typed and says it still needs its address, issue 590");
  await ghostAddress.fill("nowhere.example");
  await ghostAddress.press("Enter");
  await until(() => [...document.querySelectorAll(".place .error")].some((e) => e.textContent.startsWith("No Ghost Admin answers at nowhere.example")));
  expect((await ghostSays()).includes("Needs its address"), `with an address refused Ghost's tile says ${await ghostSays()}`);
  await ghostAddress.blur();
  expect((await ghostAddress.inputValue()) === "nowhere.example", "the address refused left the field");
  await ghostAddress.fill("theethertimes.example");
  await ghostAddress.blur();
  await until(() => !document.querySelector(".place .error"));
  await until(() => document.querySelector('input[aria-label="Ghost address"]')?.value === "theethertimes.ghost.io");

  say("While an address is slow to answer Ghost's tile says it is checked and every other setting saves as ever, and its refusal says nothing under an address typed over it");
  await page.evaluate(() => {
    window.__refused = [];
    new MutationObserver(() => window.__refused.push(...[...document.querySelectorAll(".place .error")].map((e) => e.textContent))).observe(document.querySelector("main"), { childList: true, subtree: true });
  });
  const addressCalls = () => page.evaluate(() => window.__calls.filter((c) => c.name === "SetEditorSetting" && c.args?.[0] === "ghost_address").map((c) => c.args[1]));
  let answer;
  const holdAddress = async () => {
    const held = new Promise((go) => (answer = go));
    await page.route("**/call", async (route) => {
      const { name, args } = route.request().postDataJSON();
      if (name.endsWith(".SetEditorSetting") && args[0] === "ghost_address") await held;
      await route.continue();
    });
  };
  await holdAddress();
  await ghostAddress.fill("slow.example");
  expect((await addressCalls()).at(-1) === "theethertimes.example", "a half typed address was asked for");
  await ghostAddress.blur();
  await until(() => [...document.querySelectorAll(".place")].some((p) => p.textContent.includes("Checking the address")));
  await xTile.getByRole("switch").click();
  await until(() => document.querySelector('[role="switch"][aria-label="Publish to X"]')?.getAttribute("aria-checked") === "false");
  await xTile.getByRole("switch").click();
  await until(() => document.querySelector('[role="switch"][aria-label="Publish to X"]')?.getAttribute("aria-checked") === "true");
  await ghostAddress.fill("theethertimes.example");
  await ghostAddress.blur();
  answer();
  await until(() => document.querySelector('input[aria-label="Ghost address"]')?.value === "theethertimes.ghost.io");
  const refused = await page.evaluate(() => window.__refused);
  expect(refused.length === 0, `the address typed over still said ${JSON.stringify(refused)}`);
  await until(() => ![...document.querySelectorAll(".place")].some((p) => p.textContent.includes("Checking the address")));
  await page.unroute("**/call");

  say("An address refused once Settings was left says so in a toast, and the address before it is kept");
  await holdAddress();
  await ghostAddress.fill("late.example");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  answer();
  await page.locator(".toast", { hasText: "No Ghost Admin answers at late.example" }).waitFor();
  await page.unroute("**/call");
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  await ghostAddress.waitFor();
  await until(() => document.querySelector('input[aria-label="Ghost address"]')?.value === "theethertimes.ghost.io");

  say("Ghost's tile takes the address a test email goes to, says at the field when it is no address, and keeps one over a visit to Today, since the inbox of the profile in Ghost never got a test on 25 December 2026");
  const testTo = page.getByRole("textbox", { name: "Send tests to", exact: true });
  await testTo.fill("reader");
  await until(() => [...document.querySelectorAll(".place .error")].some((e) => e.textContent.includes("This is no email address")));
  await testTo.fill("reader@example.org");
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "ghost_test_to" && c.args?.[1] === "reader@example.org" && !c.failed));
  await until(() => !document.querySelector(".place .error"));
  await settled();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  await testTo.waitFor();
  await until(() => document.querySelector('input[aria-label="Send tests to"]')?.value === "reader@example.org");

  await ghost.click();
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "publish_ghost" && c.args?.[1] === "false" && !c.failed));
  await substack.click();
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "publish_substack" && c.args?.[1] === "true" && !c.failed));
  await until(() => document.querySelector('[role="switch"][aria-label="Publish to Substack"]')?.getAttribute("aria-checked") === "true");
  expect((await ghost.getAttribute("aria-checked")) === "false", "Ghost's switch did not turn off");
  // The tile says Ready as the address is typed, before it is saved, as
  // Tim asked on 24 December 2026.
  const substackSays = () => page.locator(".place", { has: substack }).textContent();
  expect((await substackSays()).includes("Needs its address"), "Substack's tile does not say it needs its address");
  await page.evaluate(() => window.__hold("SetEditorSetting"));
  await page.getByRole("textbox", { name: "Substack address", exact: true }).fill("theethertimes.substack.com");
  expect((await substackSays()).includes("Ready"), "Substack's tile does not say Ready as its address is typed");
  await page.getByRole("textbox", { name: "Substack address", exact: true }).fill("");
  expect((await substackSays()).includes("Needs its address"), "Substack's tile says Ready with its address cleared");
  await page.getByRole("textbox", { name: "Substack address", exact: true }).fill("theethertimes.substack.com");
  await page.evaluate(() => window.__release("SetEditorSetting"));
  await until(() => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[0] === "substack_address" && !c.failed));
  await settled();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);

  say("Collect, and one story taken into the brief and drafted");
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).click();
  await until(() => Number(document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent) === 6);
  await page.locator('.today .tabs [data-tab="left out"]').click();
  const h = await page.locator(".today .rows .row .headline").first().textContent();
  await page.locator(".today .rows .row").first().click();
  await until((h) => document.querySelector(".pane .headline")?.textContent === h, h);
  await press("a");
  await press("Escape");
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await until(() => document.querySelectorAll('.today .rows .row[data-drafted="true"]').length === 1);

  say("The preview's Publish is one button with no icon half, since nothing offers a test with Ghost off");
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("p");
  await page.locator(".pane .head .split > button", { hasText: "Publish" }).waitFor();
  const alone = await page.evaluate(() => {
    const b = document.querySelector(".pane .head .split > button");
    return { halves: b.parentElement.querySelectorAll("button").length, corners: getComputedStyle(b).borderTopRightRadius === getComputedStyle(b).borderTopLeftRadius };
  });
  expect(alone.halves === 1 && alone.corners, `with Ghost off Publish is ${JSON.stringify(alone)}`);

  say("Publish before the email was copied says so in a toast, and marks nothing");
  await page.locator(".pane .head .split > button", { hasText: "Publish" }).click();
  await page.locator(".toast", { hasText: "Copy the email first" }).waitFor();
  expect((await page.locator(".pane .head .split > button").textContent()).trim() === "Publish", "Publish went on before the email was copied");
  expect((await called("MarkSent")) === 0, "Mark sent was asked before the email was copied");

  say("The pointer on the subject shows its copy button, and a click copies the subject and says Copied");
  const copySubject = page.getByRole("button", { name: "Copy the subject", exact: true });
  expect((await copySubject.evaluate((b) => getComputedStyle(b).opacity)) === "0", "the subject's copy button shows with the pointer elsewhere");
  await page.locator(".pane .subject").hover();
  await until(() => getComputedStyle(document.querySelector(".pane .subject .copy")).opacity === "1");
  await copySubject.click();
  await page.getByRole("button", { name: "Copied", exact: true }).waitFor();
  expect((await called("CopySubject")) === 1, "Copy the subject was not asked once");

  say("The pointer on the email shows the same copy button in its top right corner, an icon with no words, and a click copies the email and turns it into a check");
  const copyEmail = page.locator(".pane .mail .copy");
  expect((await copyEmail.evaluate((b) => getComputedStyle(b).opacity)) === "0", "the email's copy button shows with the pointer elsewhere");
  await page.locator(".pane .mail").hover({ position: { x: 40, y: 200 } });
  await until(() => getComputedStyle(document.querySelector(".pane .mail .copy")).opacity === "1");
  expect((await copyEmail.textContent()).trim() === "", "the email's copy button has words, the subject's has none");
  await page.getByRole("button", { name: "Copy the email", exact: true }).click();
  await until(() => document.querySelector(".pane .mail .copy")?.getAttribute("aria-label") === "Copied");
  expect((await called("CopyEmail")) === 1, "Copy the email was not asked once");

  say("Publish marks the brief sent once its five seconds are over, and Undo in them marks nothing. Its strokes run off and its line goes before the button says Sent and the time stands beside it, the same way as Publish, as Tim asked on 30 December 2026");
  const publish = page.locator(".pane .head .split > button");
  const wordIs = (want) => until((want) => document.querySelector(".pane .head .split > button")?.textContent.trim() === want, want);
  await publish.click();
  await wordIs("Undo");
  await publish.click();
  await wordIs("Publish");
  await page.clock.runFor(6000);
  expect((await called("MarkSent")) === 0, "Undo marked the brief sent");
  await publish.click();
  await wordIs("Undo");
  await settled();
  expect((await called("MarkSent")) === 0, "the brief was marked sent before its time was over");
  // Held on its way, so the line is heard from its beginning.
  await page.evaluate(() => window.__hold("MarkSent"));
  await page.clock.runFor(5000);
  await wordIs("Marking");
  const heard = await lineEnds(page, ".pane .head .split");
  await page.evaluate(() => window.__release("MarkSent"));
  await until(() => document.querySelector(".pane .head .status")?.textContent.startsWith("Sent"));
  const ends = await heard();
  expect(ends === "waiting, fades, Sent", `the line of Marking and the button went ${ends || "nowhere"}`);
  expect((await called("Publish")) === 0 && (await called("TestEmail")) === 0, "something went through Ghost");
  expect((await page.locator(".pane .copy").count()) === 2, "a brief that went out cannot be copied any more");
  // Without its page found on the feed, and on no network, the brief is
  // out nowhere a click could open: the time it went out opens nothing.
  expect((await page.locator(".pane .head .status button").count()) === 0, "the time a brief went out with no page opens a panel");

  // The addresses no Ghost answers at were refused on purpose.
  const failed = await page.evaluate(() => window.__calls.filter((c) => c.failed && !c.failed.startsWith("no Ghost Admin answers at") && !c.failed.startsWith("this is no email address")).map((c) => `${c.name}: ${c.failed}`));
  expect(failed.length === 0, `calls failed: ${failed.join("; ")}`);
  expect(errors.length === 0, `the page threw: ${errors.join("; ")}`);
  console.log("walk: done");
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shown = await page
    .evaluate(() => ({
      pane: document.querySelector(".pane")?.textContent.replace(/\s+/g, " ").trim().slice(0, 400) ?? null,
      calls: window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`),
    }))
    .catch((e) => String(e));
  console.error(`walk: the page showed ${JSON.stringify(shown)}`);
  if (errors.length > 0) console.error(`walk: the page threw: ${errors.join("; ")}`);
  const shot = join(tmpdir(), "substack-walk-failed.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
