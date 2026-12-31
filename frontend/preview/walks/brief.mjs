// The walk of the brief against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go, with Ghost stood in for: a collection
// drafts the brief, P shows the email with its checks, the title is typed
// into, the split button sends a test to the user's own address only, and with
// turned over to Publish by its icon it can be taken back for five seconds,
// sends once and is never offered again. With X connected, stood in for, the thread X stopped
// says so in the head of the preview and Post the rest posts what is missing. The next collection opens the next brief, and the
// arrows beside the date go back to the one that went out, read only,
// and forward again. See The walks in docs/TESTING.md.
//
//   node preview/walks/brief.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock.
import { tmpdir } from "node:os";
import { join } from "node:path";
import { iconStands, launch, lineEnds, menuPress } from "../walk-browser.mjs";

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
const undo = () => menuPress(page, "undo").then(settled);
const redo = () => menuPress(page, "redo").then(settled);
// Collect is in the head of Today's list, where the walk presses it.
async function collect() {
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).click();
}

function expect(ok, what) {
  if (!ok) throw new Error(what);
}
// The page the email's frame holds, and what it shows now: a new email is
// told to the page and put in in place, so the frame's srcdoc is only
// what it opened with.
const mail = async () => (await page.waitForSelector(".pane iframe.email")).contentFrame();
const email = async () => (await mail()).evaluate(() => document.body.innerHTML);
const mailShows = async (fn, arg) => (await mail()).waitForFunction(fn, arg);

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

  say("Collect, on Today, puts every story in Rejected, A takes five into the brief and they are drafted, and the head of the list starts with the date between its arrows, the date the button of the calendar, with nothing in the title bar");
  await collect();
  await until(() => Number(document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent) === 6);
  await page.locator('.today .tabs [data-tab="left out"]').click();
  for (let n = 6; n > 1; n--) {
    // The first row of Rejected, the judge's best left, taken in.
    await until((n) => document.querySelectorAll(".today .rows .row").length === n, n);
    const h = await page.locator(".today .rows .row .headline").first().textContent();
    await page.locator(".today .rows .row").first().click();
    await until((h) => document.querySelector(".pane .headline")?.textContent === h, h);
    await press("a");
  }
  await press("Escape");
  await until(() => !document.querySelector(".pane .headline"));
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await until(() => document.querySelectorAll(".today .rows .row[data-drafted=\"true\"]").length === 5);
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".today .rows .row")].some((r) => r.textContent.includes("Close call"))),
    "no close call was taken in",
  );
  const bar = await page.evaluate(() => {
    const box = (q) => document.querySelector(q)?.getBoundingClientRect();
    const lane = document.querySelector(".today .bar .lane");
    const room = lane.getBoundingClientRect();
    const step = box(".today .bar .step-day");
    return {
      words: document.querySelector("header.bar").textContent.trim(),
      first: lane.firstElementChild?.classList.contains("step-day") ?? false,
      left: step.left - (room.left + parseFloat(getComputedStyle(lane).paddingLeft)),
      tall: [step.height, box(".today .bar .search").height],
      search: box(".today .bar .search").left - step.right,
      gap: parseFloat(getComputedStyle(lane).columnGap),
      date: !!document.querySelector(".today .step-day button.date"),
    };
  });
  expect(bar.words === "", `the title bar still says "${bar.words}"`);
  expect(bar.first && Math.abs(bar.left) <= 0.5, `the date and its arrows are not first in the head of the list, ${bar.left} px off its edge`);
  expect(bar.tall[0] === bar.tall[1], `the date and its arrows are ${bar.tall[0]} px tall beside a search of ${bar.tall[1]}`);
  expect(Math.abs(bar.search - bar.gap) <= 0.5, `the search stands ${bar.search} px from the date, not the gap`);
  expect(bar.date, "the date is no button");
  const indent = () =>
    page.evaluate(() => {
      const r = document.querySelector(".today .rows .row");
      return r ? r.querySelector(".headline").getBoundingClientRect().left - r.getBoundingClientRect().left : null;
    });
  const firstIndent = await indent();
  expect(firstIndent !== null, "the brief shows no row");

  say("P shows the email in the pane, with the stories as they go out, the headlines linked, nothing over it but the subject, and its head says how long the brief takes to read");
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("p");
  await mailShows(() => document.querySelectorAll("h3[data-field]").length === 5);
  await until(() => /^\d+ s of 90 s$/.test(document.querySelector(".pane .head .meter")?.textContent.trim() ?? ""));
  const headlines = await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent));
  const html = await email();
  for (const h of headlines) expect(html.includes(h), `the email has no ${h}`);
  expect(!html.includes("seconds to read"), "the email says its reading time");
  // The sender names the newsletter, so the email does not again.
  expect(!html.includes("The Ether Times"), "the email names the newsletter again");
  const linked = await (await mail()).evaluate(() => [...document.querySelectorAll("h3")].filter((h) => h.dataset.link?.startsWith("https://")).map((h) => h.textContent));
  for (const h of headlines) expect(linked.includes(h), `the headline ${h} is no link`);
  expect(await page.evaluate(() => !document.querySelector(".pane .checks") && !document.querySelector(".pane textarea")), "the preview shows more than the subject and the email");

  say("Reading time, at most, changed in Settings is the cap the head of the preview says back on Today, at once and with no act on a story, both up and down again");
  const meterSays = (cap) => until((cap) => new RegExp(`^\\d+ s of ${cap} s$`).test(document.querySelector(".pane .head .meter")?.textContent.trim() ?? ""), cap);
  const capTo = async (cap) => {
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page.mouse.move(700, 300);
    const field = page.getByRole("textbox", { name: "Reading time, at most", exact: true }).or(page.getByRole("spinbutton", { name: "Reading time, at most", exact: true }));
    await field.fill(String(cap));
    await until((cap) => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[1] === String(cap)), cap);
    await settled();
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Today", exact: true }).click();
    await page.mouse.move(700, 300);
  };
  const beforeCap = await page.evaluate(() => window.__calls.length);
  await capTo(240);
  await meterSays(240);
  await capTo(90);
  await meterSays(90);
  const asked = await page.evaluate((from) => window.__calls.slice(from).map((c) => c.name), beforeCap);
  expect(!asked.some((n) => ["Accept", "TakeIn", "Reject", "Queue", "Reopen", "Place", "UndoAct", "RedoAct"].includes(n)), `Today asked ${asked.join(", ")} to show the new cap`);

  say("Check spelling and grammar, turned off in Settings, takes the check off the subject, the email, the drafts and the note at once, with no restart, as Tim asked on 30 December 2026, and turned on again it brings it back");
  const turnSpelling = async (on) => {
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page.mouse.move(700, 300);
    await page.getByRole("switch", { name: "Check spelling and grammar", exact: true, checked: !on }).click();
    await page.getByRole("switch", { name: "Check spelling and grammar", exact: true, checked: on }).waitFor();
    await settled();
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Today", exact: true }).click();
    await page.mouse.move(700, 300);
  };
  const fieldsAre = (labels) =>
    until((labels) => [...document.querySelectorAll('.pane input[aria-label="Subject"], .pane textarea, .pane [contenteditable]')].map((f) => `${f.getAttribute("aria-label")} ${f.spellcheck}`).join() === labels, labels);
  const mailIs = (on) => mailShows((on) => document.querySelectorAll("h3[data-field]").length === 5 && [...document.querySelectorAll("[data-field]")].every((f) => f.spellcheck === on), on);
  for (const on of [false, true]) {
    await turnSpelling(on);
    await fieldsAre(`Subject ${on}`);
    await mailIs(on);
    await page.locator(".today .rows .row").first().click();
    await fieldsAre(`Headline ${on},Blurb ${on},Note ${on}`);
    await press("p");
    await mailIs(on);
  }

  say("Stories, at least and at most, changed in Settings break the brief's list into cards after them, each break a line with its number in the middle and the gap above and under it, and only on Brief");
  const countTo = async (name, n) => {
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    await page.mouse.move(700, 300);
    const field = page.getByRole("textbox", { name, exact: true }).or(page.getByRole("spinbutton", { name, exact: true }));
    await field.fill(String(n));
    await until((n) => window.__calls.some((c) => c.name === "SetEditorSetting" && c.args?.[1] === String(n)), n);
    await settled();
    await page.mouse.move(4, 120);
    await page.getByRole("button", { name: "Today", exact: true }).click();
    await page.mouse.move(700, 300);
  };
  // The five stories of the brief, against no break at 8 and 12. A card
  // is the count of its rows, a break its number between bars.
  const piles = () =>
    page.evaluate(() => {
      const out = [];
      let run = 0;
      for (const e of document.querySelectorAll(".today .rows .stack > .piece, .today .rows .stack > .break")) {
        if (e.classList.contains("break")) {
          out.push(String(run), `|${e.textContent.trim()}|`);
          run = 0;
        } else run++;
      }
      if (run > 0) out.push(String(run));
      return out.join(" ");
    });
  expect((await piles()) === "5", `with 8 to 12 the brief reads ${await piles()}`);
  await countTo("Stories, at least", 2);
  await countTo("Stories, at most", 4);
  await until(() => document.querySelectorAll(".today .rows .stack > .break").length === 2);
  expect((await piles()) === "2 |2| 2 |4| 1", `with 2 to 4 the brief reads ${await piles()}`);
  const spaced = await page.evaluate(() => {
    const gap = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--gap"));
    const b = document.querySelector(".today .rows .stack > .break");
    const over = b.previousElementSibling.getBoundingClientRect();
    const under = b.nextElementSibling.getBoundingClientRect();
    const box = b.getBoundingClientRect();
    const num = b.querySelector(".num").getBoundingClientRect();
    const middle = (num.left + num.right) / 2 - (box.left + box.right) / 2;
    const line = getComputedStyle(b, "::before");
    return {
      above: box.top - over.bottom,
      below: under.top - box.bottom,
      gap,
      middle,
      whole: [box.top, box.height, parseFloat(line.marginTop), parseFloat(line.height)].every(Number.isInteger),
      edges: [over, under].map((r) => r.height),
    };
  });
  expect(spaced.above === spaced.gap && spaced.below === spaced.gap, `a break stands ${spaced.above} px under its card and ${spaced.below} px over the next, not the gap of ${spaced.gap}`);
  expect(Math.abs(spaced.middle) <= 0.5, `the number of a break is ${spaced.middle} px off its middle`);
  expect(spaced.whole, "a break or its line stands between two pixels");

  say("A story dragged down the brief past a break moves the rows past it, the breaks staying after the 2nd and the 4th row, the row that crosses one the same row all the while, and Cmd+Z takes the move back");
  const before = await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent));
  // The third row, the first under the break at 2, marked, so the walk
  // sees whether it is the same element once the drag moves it over.
  await page.evaluate(() => (document.querySelectorAll(".today .rows .row")[2].dataset.walked = "kept"));
  const rowBox = (n) => page.evaluate((n) => {
    const r = document.querySelectorAll(".today .rows .row[data-id]")[n].getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2, h: r.height };
  }, n);
  const from = await rowBox(0);
  const to = await rowBox(2);
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x, from.y + 8);
  await page.mouse.move(to.x, to.y + to.h / 4, { steps: 8 });
  await until(() => document.querySelectorAll(".today .rows .row")[1]?.dataset.walked === "kept");
  expect((await piles()) === "2 |2| 2 |4| 1", `while dragged the brief reads ${await piles()}`);
  await page.mouse.up();
  await settled();
  const moved = [before[1], before[2], before[0], before[3], before[4]];
  await until((order) => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent).join("|") === order.join("|"), moved);
  expect((await piles()) === "2 |2| 2 |4| 1", `once let go of the brief reads ${await piles()}`);
  expect(await page.evaluate(() => document.querySelectorAll(".today .rows .row")[1]?.dataset.walked === "kept"), "the row that crossed the break was made again");
  await undo();
  await until((order) => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent).join("|") === order.join("|"), before);
  await page.locator('.today .tabs [data-tab="left out"]').click();
  await until(() => document.querySelector('.today .tabs [data-tab="left out"]')?.getAttribute("aria-pressed") === "true");
  expect(await page.evaluate(() => !document.querySelector(".today .rows .break")), "Rejected breaks into cards too");
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await countTo("Stories, at least", 8);
  await countTo("Stories, at most", 12);
  await until(() => !document.querySelector(".today .rows .break"));

  say("With the email open, a story dragged in the brief and Cmd+Z taking it back read nothing again: the email comes in its new order, and back, as the Go side tells it, issue 225");
  const inOrder = (html, a, b) => html.indexOf(a) >= 0 && html.indexOf(b) >= 0 && html.indexOf(a) < html.indexOf(b);
  const firstTwo = await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .headline")].slice(0, 2).map((h) => h.textContent.trim()));
  expect(inOrder(await email(), firstTwo[0], firstTwo[1]), `the email does not have ${JSON.stringify(firstTwo)} in the order of the rows`);
  const askedFrom = await page.evaluate(() => window.__calls.length);
  const topRow = await rowBox(0);
  const secondRow = await rowBox(1);
  await page.mouse.move(topRow.x, topRow.y);
  await page.mouse.down();
  await page.mouse.move(topRow.x, topRow.y + 8);
  await page.mouse.move(secondRow.x, secondRow.y + secondRow.h / 4, { steps: 8 });
  await page.mouse.up();
  await mailShows(([a, b]) => {
    const html = document.body.innerHTML;
    return html.indexOf(b) >= 0 && html.indexOf(b) < html.indexOf(a);
  }, firstTwo);
  await undo();
  await mailShows(([a, b]) => {
    const html = document.body.innerHTML;
    return html.indexOf(a) >= 0 && html.indexOf(a) < html.indexOf(b);
  }, firstTwo);
  await settled();
  const readAgain = await page.evaluate((from) => window.__calls.slice(from).map((c) => c.name), askedFrom);
  expect(!readAgain.includes("Preview") && !readAgain.includes("Today"), `the window read again after the move and Cmd+Z: ${JSON.stringify(readAgain)}`);

  say("The head of the preview starts with Publish, the reading time beside it as numbers alone, and a click on them makes them a pill whose foot is the bar, kept, and back again");
  const head = () =>
    page.evaluate(() => {
      const h = document.querySelector(".pane .head");
      const m = h.querySelector(".meter");
      const split = h.querySelector(".split");
      const ctl = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--control-h"));
      return {
        first: h.firstElementChild === split,
        next: split?.nextElementSibling === m,
        pill: m.classList.contains("pill"),
        bar: !!m.querySelector(".fill"),
        tall: Math.round(m.getBoundingClientRect().height) === ctl,
        title: m.hasAttribute("title"),
      };
    });
  let looks = await head();
  expect(looks.first && looks.next && !looks.pill && !looks.bar && !looks.title, `the head of the preview starts ${JSON.stringify(looks)}`);
  await page.locator(".pane .head .meter").click();
  await until(() => document.querySelector(".pane .head .meter")?.classList.contains("pill"));
  looks = await head();
  expect(looks.bar && looks.tall, `the pill is ${JSON.stringify(looks)}`);
  expect(await page.evaluate(() => localStorage.getItem("reading-look") === "pill"), "the pill is not kept");
  await page.locator(".pane .head .meter").click();
  await until(() => !document.querySelector(".pane .head .meter")?.classList.contains("pill"));

  say("The email is a page of the pane, not a box in it: no edge round it, the pane's colour under it, its words starting where the subject's do, and its headlines in the app's face at the size of the rows'");
  const box = await page.evaluate(() => {
    const f = document.querySelector(".pane iframe.email");
    const cs = getComputedStyle(f);
    return {
      edge: [cs.borderTopWidth, cs.borderLeftWidth, cs.borderRadius],
      left: f.getBoundingClientRect().left - document.querySelector(".pane .subject").getBoundingClientRect().left,
      pane: getComputedStyle(document.querySelector(".pane")).backgroundColor,
      row: parseFloat(getComputedStyle(document.querySelector(".today .rows .row .headline")).fontSize),
    };
  });
  expect(box.edge.every((v) => v === "0px"), `the email has an edge, ${box.edge.join(" ")}`);
  expect(Math.abs(box.left) <= 0.5, `the email stands ${box.left} px off the subject`);
  const inFrame = await page
    .frameLocator(".pane iframe.email")
    .locator("h3")
    .first()
    .evaluate(async (h) => {
      await document.fonts.ready;
      const cs = getComputedStyle(h);
      return {
        size: parseFloat(cs.fontSize) * parseFloat(getComputedStyle(document.body).zoom),
        face: document.fonts.check(`700 ${cs.fontSize} 'Libre Caslon Text'`) && [...document.fonts].some((f) => f.family.includes("Libre Caslon Text") && f.status === "loaded"),
        left: h.getBoundingClientRect().left,
        paper: getComputedStyle(document.documentElement).backgroundColor,
      };
    });
  expect(inFrame.size === box.row, `the email's headlines are ${inFrame.size} px beside rows of ${box.row}`);
  expect(inFrame.face, "the email's headlines are not in Libre Caslon Text");
  expect(Math.abs(inFrame.left) <= 0.5, `the email's words start ${inFrame.left} px into its page`);
  expect(inFrame.paper === box.pane, `the email's page is ${inFrame.paper} in a pane of ${box.pane}`);
  // Scrolled to its end, the email keeps the room under its last words
  // that the pane keeps at its sides, as Tim asked on 12 December 2026.
  const side = await page.evaluate(() => document.querySelector(".pane iframe.email").getBoundingClientRect().left - document.querySelector(".pane").getBoundingClientRect().left);
  const under = await page.frameLocator(".pane iframe.email").locator("body").evaluate((body) => {
    const last = Math.max(...[...body.querySelectorAll("*")].map((e) => e.getBoundingClientRect().bottom));
    return document.documentElement.getBoundingClientRect().bottom - last;
  });
  expect(Math.abs(under - side) <= 1, `the email keeps ${under} px under its last words, and ${side} px at its sides`);

  say("A web link let go of anywhere but in a field opens nothing in place of the app, in the window and in the email, and a field takes it, issue 569");
  // Made by hand: Chromium opens no link dropped by a script, so what is
  // read is whether the app took the drop from the web view.
  const taken = (el) => {
    const send = (kind, on) => !on.dispatchEvent(new DragEvent(kind, { bubbles: true, cancelable: true, dataTransfer: new DataTransfer() }));
    return ["dragover", "drop"].map((kind) => send(kind, el)).join();
  };
  const drops = {
    list: await page.locator(".today .rows").evaluate(taken),
    subject: await page.getByLabel("Subject", { exact: true }).evaluate(taken),
    email: await page.frameLocator(".pane iframe.email").locator("body").evaluate(taken),
    words: await page.frameLocator(".pane iframe.email").locator("[data-field]").first().evaluate(taken),
  };
  expect(JSON.stringify(drops) === JSON.stringify({ list: "true,true", subject: "false,false", email: "true,true", words: "false,false" }), `the drops taken were ${JSON.stringify(drops)}`);

  say("A click on a headline with Cmd opens its source in the browser, and the preview stays");
  expect(
    /Content-Security-Policy" content="default-src 'none'; script-src 'nonce-[0-9a-f]{32}'/.test(await page.evaluate(() => document.querySelector(".pane iframe.email").srcdoc)),
    "the email's frame runs scripts with no policy to hold it to ours",
  );
  const frame = page.frameLocator(".pane iframe.email");
  const href = await frame.locator("h3").first().getAttribute("data-link");
  await page.keyboard.down("Meta");
  await frame.locator("h3").first().hover();
  await mailShows(() => getComputedStyle(document.querySelector("h3")).textDecorationLine === "underline");
  await frame.locator("h3").first().click();
  await page.keyboard.up("Meta");
  await until((h) => window.__calls.some((c) => c.name === "OpenLink" && c.args?.[0] === h), href);
  expect((await frame.locator("body").textContent()).includes(headlines[0]), "the email left the preview after a click on its link");
  expect(await (await mail()).evaluate(() => !document.activeElement?.closest("[data-field]")), "the click that opened the source went into the headline");

  say("With Ghost on and Substack off, the pointer on the subject or on the email shows the copy button of each, as Tim asked on 28 December 2026: a click copies it and turns it into a check, and the brief is not handed to Substack");
  const copies = async (spot, what) => {
    const button = page.locator(spot).locator(".copy");
    expect((await button.evaluate((b) => getComputedStyle(b).opacity)) === "0", `the copy button of ${spot} shows with the pointer elsewhere`);
    await page.locator(spot).hover({ position: { x: 40, y: 10 } });
    await until((spot) => getComputedStyle(document.querySelector(`${spot} .copy`)).opacity === "1", spot);
    await button.click();
    await until((spot) => document.querySelector(`${spot} .copy`)?.getAttribute("aria-label") === "Copied", spot);
    await settled();
    const call = await page.evaluate((name) => window.__calls.filter((c) => c.name === name).at(-1), what);
    expect(call && !call.failed, `${what} answered ${JSON.stringify(call)}`);
  };
  await page.mouse.move(700, 300);
  await copies(".pane .subject", "CopySubject");
  await copies(".pane .mail", "CopyEmail");
  const blurb = await page.frameLocator(".pane iframe.email").locator("p").first().boundingBox();
  const corner = await page.locator(".pane .mail .copy").boundingBox();
  expect(corner.y + corner.height <= blurb.y + 1, `the email's copy button ends at ${corner.y + corner.height}, over the first blurb at ${blurb.y}`);
  const row = await page.locator(".pane .subject").boundingBox();
  const [subjects, emails] = await Promise.all([".subject", ".mail"].map((s) => page.locator(`.pane ${s} .copy svg`).boundingBox()));
  const [above, below] = [row.y + row.height - 1 - (subjects.y + subjects.height), emails.y - (row.y + row.height)];
  expect(above === below && subjects.x === emails.x, `the subject's copy icon stands ${above} px over the line between the two and the email's ${below} px under it, at ${subjects.x} and ${emails.x}`);
  expect(!(await page.locator(".pane .status").textContent()).includes("Email copied"), "a copy with Substack off handed the brief over");

  say("Only the button of what the pointer is on shows, and at once: from the email over its button to the subject, right after a copy too, from the subject typed into down and up again, and none over the list or while another app is in front, as Tim found on 29 December 2026");
  const only = async (want, when) => {
    await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
    const shown = await page.evaluate(() => [".subject", ".mail"].filter((s) => getComputedStyle(document.querySelector(`.pane ${s} .copy`)).opacity !== "0").join(" and "));
    expect(shown === want, `${when}, the copy button shows on "${shown}", not on "${want}"`);
  };
  const onEmail = () => page.locator(".pane .mail").hover({ position: { x: 40, y: 60 } });
  const onSubject = () => page.locator(".pane .subject").hover({ position: { x: 120, y: 10 } });
  const onButton = () => page.locator(".pane .mail .copy").hover();
  for (const press of [false, true]) {
    await onEmail();
    await only(".mail", "on the email");
    await onButton();
    await only(".mail", "on the email's button");
    if (press) {
      await page.locator(".pane .mail .copy").click();
      await settled();
    }
    await onSubject();
    await only(".subject", press ? "on the subject after a copy of the email" : "on the subject, come from the email's button");
  }
  await page.locator(".pane .subject input").click();
  await onEmail();
  await only(".mail", "on the email, the subject typed into");
  await onButton();
  await onSubject();
  await only(".subject", "on the subject again, typed into");
  await onEmail();
  const front = (is) =>
    page.evaluate((is) => {
      if (is) delete document.hasFocus;
      else document.hasFocus = () => false;
      window.dispatchEvent(new Event(is ? "focus" : "blur"));
    }, is);
  await front(false);
  await only("", "with another app in front");
  await front(true);
  await only(".mail", "with the app in front again, the pointer where it was");
  await page.mouse.move(500, 600);
  await only("", "on the list");
  await page.evaluate(() => document.activeElement?.blur());

  say("After a click in the email beside its words, Today's keys work at once: P closes the preview and P opens it again, issue 229");
  const foot = await page.locator(".pane iframe.email").boundingBox();
  await page.mouse.click(foot.x + 4, foot.y + foot.height - 4);
  await until(() => document.activeElement?.tagName !== "IFRAME");
  await press("p");
  await until(() => !document.querySelector(".pane iframe.email"));
  await press("p");
  await mailShows(() => !!document.querySelector("h3[data-field]"));

  say("A double-click that selects a word in the email leaves the keyboard there, so Cmd+C copies it");
  // The two clicks as a hand makes them, the first heard by the app
  // before the second comes. Playwright's dblclick sends both at once.
  const words = frame.locator("p").first();
  const at = await words.boundingBox();
  await page.mouse.click(at.x + 4, at.y + 4);
  await mailShows(() => !!document.activeElement?.closest("[data-field]"));
  await page.mouse.down({ clickCount: 2 });
  await page.mouse.up({ clickCount: 2 });
  await settled();
  const kept = await page.evaluate(() => document.activeElement?.tagName);
  const chosen = await words.evaluate(() => getSelection().toString());
  expect(kept === "IFRAME" && chosen.trim() !== "", `after the double-click the keyboard is on ${kept} with "${chosen}" selected`);

  say("A story is typed into where it stands in the email: a click puts the caret there and marks its row, only the field typed into changes, by a line under it as the subject's, no word of another moves, and what is typed is the story's draft, as Tim asked on 22 December 2026");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.tagName !== "IFRAME");
  // Where every line of every headline and paragraph stands, and what
  // each field wears.
  const emailLines = async () =>
    (await mail()).evaluate(() =>
      [...document.querySelectorAll("h3, p")].map((el) => {
        const r = document.createRange();
        r.selectNodeContents(el);
        return JSON.stringify([...r.getClientRects()].map((q) => [q.left, q.top, q.height]));
      }),
    );
  const worn = async () => (await mail()).evaluate(() => [...document.querySelectorAll("[data-field]")].map((f) => getComputedStyle(f).boxShadow));
  const atRest = await emailLines();
  expect((await worn()).every((w) => w === "none"), `at atRest a field of the email wears ${JSON.stringify(await worn())}`);
  const second = frame.locator('[data-field="headline"]').nth(1);
  const secondWas = await second.textContent();
  const editedFrom = await page.evaluate(() => window.__calls.length);
  await second.click();
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, secondWas);
  expect(JSON.stringify(await emailLines()) === JSON.stringify(atRest), "the words of the email moved as the caret went into a headline");
  const lined = (await worn()).map((w, i) => (w === "none" ? null : i)).filter((i) => i !== null);
  expect(lined.length === 1 && lined[0] === 2, `the caret in the second headline lit the fields ${lined.join(", ")}`);
  await page.keyboard.press("End");
  // Its row and the reading time follow the words as they are typed, the
  // caret in the email and the save held on its way, as Tim asked on 24
  // December 2026.
  const meterNow = () => page.evaluate(() => Number(/^\d+/.exec(document.querySelector(".pane .head .meter").textContent.trim())[0]));
  const readingWas = await meterNow();
  await page.evaluate(() => window.__hold("EditEmail"));
  const longer = " and a few words of more that take a while";
  await page.keyboard.type(longer);
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, secondWas + longer);
  expect((await meterNow()) >= readingWas + 2, `ten words typed take the reading time from ${readingWas} to ${await meterNow()} s`);
  for (let i = 0; i < longer.length; i++) await page.keyboard.press("Backspace");
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, secondWas);
  expect((await meterNow()) === readingWas, `the words taken away, the reading time is ${await meterNow()} s, and was ${readingWas}`);
  await page.evaluate(() => window.__release("EditEmail"));
  await page.keyboard.type(", more");
  await page.keyboard.press("Enter");
  await mailShows(() => document.activeElement?.dataset.field === "blurb");
  await page.keyboard.type(" Typed here.");
  const typedOver = await emailLines();
  // The first story, and the headline typed into on its one line.
  expect(typedOver[0] === atRest[0] && typedOver[1] === atRest[1] && JSON.parse(typedOver[2])[0][1] === JSON.parse(atRest[2])[0][1], "typing into the second story moved the first");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.tagName !== "IFRAME");
  // The caret goes with the keyboard, as in a draft.
  expect(await (await mail()).evaluate(() => !getSelection().focusNode), "Escape left the caret in the email");
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, `${secondWas}, more`);
  await settled();
  const askedFor = await page.evaluate((n) => window.__calls.slice(n).filter((c) => ["EditEmail", "EditDone"].includes(c.name)).map((c) => c.name), editedFrom);
  expect(askedFor.includes("EditEmail") && askedFor.filter((n) => n === "EditDone").length === 1 && askedFor.at(-1) === "EditDone", `the story typed into asked ${askedFor.join(", ")}, want it logged once, last`);
  expect((await email()).includes(`${secondWas}, more`), "the email lost what was typed into it");
  // The press is an act of its own in the log, of the story by its id,
  // with none of its words, and what was typed is answered under it.
  const typedInto = await page.evaluate(() => document.querySelector(".today .rows .row.open").dataset.id);
  await until((id) => window.__calls.some((c) => c.name === "Said" && c.args[0].some((l) => l.text === `answered: EditDone story ${id}`)), typedInto);
  const heard = await page.evaluate((n) => {
    const calls = window.__calls.slice(n);
    return { acts: calls.filter((c) => c.name === "Acted").map((c) => c.args[0]), lines: calls.filter((c) => c.name === "Said").flatMap((c) => c.args[0]) };
  }, editedFrom);
  const into = heard.acts.find((a) => a.what === `pressed the words in the email of story ${typedInto}`);
  expect(into && heard.lines.find((l) => l.text === `answered: EditDone story ${typedInto}`).act === into.id, `typing in the email is in the log as ${JSON.stringify(heard)}`);
  expect(!JSON.stringify(heard).includes(secondWas) && !JSON.stringify(heard).includes("Typed here"), "the log holds words of the email");

  say("Undo and Redo of the Edit menu, which is Cmd+Z on the Mac, take back the typing in the email while the caret is there and put it back, and never an act on Today, issue 499");
  const menu = (what) => fetch(new URL(`/menu/${what}`, url), { method: "POST" });
  const undoFrom = await page.evaluate(() => window.__calls.length);
  await second.click();
  await page.keyboard.press("End");
  await page.keyboard.type(" wrong");
  await menu("undo");
  await mailShows((h) => document.activeElement?.textContent === h, `${secondWas}, more`);
  await menu("redo");
  await mailShows((h) => document.activeElement?.textContent === h, `${secondWas}, more wrong`);
  await menu("undo");
  await mailShows((h) => document.activeElement?.textContent === h, `${secondWas}, more`);
  // Undo ends where the story was gone into, and never goes on into the
  // one typed into before.
  await page.keyboard.type(" kept");
  await frame.locator('h3[data-field="headline"]').nth(0).click();
  await page.keyboard.press("End");
  await page.keyboard.type(" off");
  await menu("undo");
  await mailShows(() => !document.activeElement?.textContent.endsWith(" off"));
  // The second Undo changes nothing, so Redo brings the same word back.
  await menu("undo");
  await menu("redo");
  await mailShows(() => document.activeElement?.textContent.endsWith(" off"));
  expect((await second.textContent()) === `${secondWas}, more kept`, `Undo in the next story left the one before at ${await second.textContent()}`);
  await menu("undo");
  await mailShows(() => !document.activeElement?.textContent.endsWith(" off"));
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.tagName !== "IFRAME");
  await settled();
  const actsUndone = await page.evaluate((n) => window.__calls.slice(n).filter((c) => ["UndoAct", "RedoAct"].includes(c.name)).map((c) => c.name), undoFrom);
  expect(actsUndone.length === 0, `Undo in the email asked ${actsUndone.join(", ")}`);
  // The first story typed into and taken back, then the second.
  await undo();
  await undo();
  await mailShows((h) => document.querySelectorAll("h3")[1]?.textContent === h, `${secondWas}, more`);
  await settled();

  await second.click();
  await page.keyboard.press("Escape");
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, `${secondWas}, more`);
  await settled();

  say("P goes to the page of the story typed into, whose card holds the words as his own, P comes back to the email scrolled to where it was, and Cmd+Z takes the typing back in the email as one act");
  await page.setViewportSize({ width: 1280, height: 420 });
  // The email is scrolled once its frame is low enough for it, and P is
  // pressed once the app has heard where to. Either one skipped leaves the
  // email at its top for good, issue 602.
  await mailShows(() => document.documentElement.scrollHeight - innerHeight >= 60);
  await page.evaluate(() => {
    window.__scrolled = false;
    addEventListener("message", (e) => {
      if (e.data?.kind === "ethertimes-scroll" && e.data.top === 60) window.__scrolled = true;
    });
  });
  await (await mail()).evaluate(() => scrollTo(0, 60));
  await until(() => window.__scrolled);
  await press("p");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${secondWas}, more`);
  expect(await page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent.endsWith(" Typed here.")), "the card does not hold the blurb typed in the email");
  await press("p");
  await mailShows(() => !!document.querySelector("h3[data-field]") && scrollY === 60);
  await undo();
  await mailShows((h) => document.querySelectorAll("h3")[1]?.textContent === h && !document.body.textContent.includes("Typed here."), secondWas);
  expect((await (await mail()).evaluate(() => scrollY)) === 60, "Cmd+Z scrolled the email away from where it was");
  await page.setViewportSize({ width: 1280, height: 800 });
  await settled();
  expect(JSON.stringify(await emailLines()) === JSON.stringify(atRest), "after Cmd+Z the email does not read as before");

  say("Straight from one story on to the next, the caret and every word typed stay while the first is kept and the email read again, on the same page of the frame, and Cmd and N keeps the words before the new story");
  const firstHead = frame.locator('h3[data-field="headline"]').nth(0);
  await (await mail()).evaluate(() => void (window.__page = "the same"));
  const onFrom = await page.evaluate(() => window.__calls.length);
  // Cmd+2 goes to Queued from the email typed into, and Cmd+1 back.
  const onTab = (g) => until((g) => document.querySelector(`.today [data-tab="${g}"]`)?.getAttribute("aria-pressed") === "true", g);
  await firstHead.click();
  await page.keyboard.press("Meta+2");
  await onTab("queued");
  await page.keyboard.press("Meta+1");
  await onTab("brief");
  await firstHead.click();
  await page.keyboard.press("End");
  await page.keyboard.type(" one");
  await second.click();
  await page.keyboard.press("End");
  await page.keyboard.type(" tw");
  await until((n) => {
    const names = window.__calls.slice(n).map((c) => c.name);
    return names.includes("EditDone") && names.lastIndexOf("Preview") > names.indexOf("EditDone");
  }, onFrom);
  await settled();
  await page.keyboard.type("o");
  const reads = await (await mail()).evaluate(() => [window.__page, document.activeElement?.textContent, document.querySelector("h3").textContent.endsWith(" one")]);
  expect(JSON.stringify(reads) === JSON.stringify(["the same", `${secondWas} two`, true]), `typing on in the second story, the frame holds ${JSON.stringify(reads)}`);
  await page.keyboard.press("Meta+n");
  await until((n) => window.__calls.slice(n).some((c) => c.name === "AddStory"), onFrom);
  await settled();
  const actsAsked = await page.evaluate((n) => window.__calls.slice(n).filter((c) => ["EditEmail", "EditDone", "AddStory"].includes(c.name)).map((c) => c.name), onFrom);
  expect(actsAsked.slice(-3).join() === "EditEmail,EditDone,AddStory" && actsAsked.filter((n) => n === "EditDone").length === 2, `Cmd and N in the email asked ${actsAsked.join(", ")}`);
  // Escape in the empty New story takes it back by itself and brings the
  // email back, so Cmd+Z has the words of the two stories to take back.
  await page.keyboard.press("Escape");
  await page.getByRole("region", { name: "Preview", exact: true }).waitFor();
  await until((n) => window.__calls.slice(n).some((c) => c.name === "LeaveStory"), onFrom);
  for (let i = 0; i < 2; i++) {
    await undo();
    await settled();
  }
  await mailShows((h) => document.querySelectorAll("h3[data-field]")[1]?.textContent === h, secondWas);
  await settled();
  expect(JSON.stringify(await emailLines()) === JSON.stringify(atRest), "after Cmd+Z twice the email does not read as before");

  say("Words typed in the email once new drafts landed under the caret stand on a card of their own over the new drafts, as those typed into a card do, issue 510, and Cmd+Z takes back the words, the drafts and the press. While Write runs Publish cannot be pressed and Send a test can, as Tim asked on 25 December 2026");
  await fetch(new URL("/model/hold-again", url), { method: "POST" });
  await page.locator(".today .rows .row", { hasText: secondWas }).click();
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, secondWas);
  await page.keyboard.press("w");
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Writing");
  await page.keyboard.press("p");
  await mailShows(() => document.querySelectorAll("h3[data-field]").length === 5);
  const half = () => page.evaluate(() => ((b) => `${b.textContent.trim()} ${b.disabled ? "off" : "on"}`)(document.querySelector(".pane .head .split > button")));
  const whileWriting = [await half()];
  for (let i = 0; i < 2; i++) {
    await page.locator(".pane .head .flip").click();
    whileWriting.push(await half());
  }
  expect(whileWriting.join() === "Send a test on,Publish off,Send a test on", `while Write ran the button was ${whileWriting}`);
  await frame.locator('[data-field="headline"]', { hasText: secondWas }).click();
  await page.keyboard.press("End");
  await fetch(new URL("/model/release", url), { method: "POST" });
  await until((h) => ![...document.querySelectorAll(".today .rows .row .headline")].some((el) => el.textContent === h), secondWas);
  await page.keyboard.type(", by hand");
  await page.keyboard.press("Escape");
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, `${secondWas}, by hand`);
  await settled();
  await press("p");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${secondWas}, by hand`);
  const overNew = await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join());
  expect(overNew === "Yours,Draft 1,Draft 2", `typed in the email as drafts landed, the cards are ${overNew}`);
  await press("p");
  for (let i = 0; i < 3; i++) await undo();
  await mailShows((h) => document.querySelectorAll("h3[data-field]")[1]?.textContent === h, secondWas);
  await settled();
  expect(JSON.stringify(await emailLines()) === JSON.stringify(atRest), "after Cmd+Z the email does not read as before the drafts landed");

  say("In the dark theme the email is drawn dark on the dark pane, as Mail draws one, and light again in the light theme, its words in the app's ink, since the email names no colour of its own");
  const theme = () =>
    page.evaluate(() => {
      const root = getComputedStyle(document.documentElement);
      return { paper: root.getPropertyValue("--ink-0").trim(), ink: root.getPropertyValue("--text").trim() };
    });
  const wears = (t) => until((t) => document.querySelector(".pane iframe.email")?.srcdoc.includes(`background:${t.paper}!important;color:${t.ink}`), t);
  await page.emulateMedia({ colorScheme: "dark" });
  const night = await theme();
  await wears(night);
  await page.emulateMedia({ colorScheme: "light" });
  const day = await theme();
  expect(day.paper !== night.paper && day.ink !== night.ink, "the pane is the same colour in both themes");
  await wears(day);
  // What the frame draws: the headline in the app's ink, with no colour
  // of the email's own over it, once the frame holds the light page.
  const app = await page.evaluate(() => getComputedStyle(document.body).color);
  const drawn = await (await page.$(".pane iframe.email")).contentFrame();
  await drawn.waitForFunction((app) => {
    const h = document.querySelector("h3");
    return h && getComputedStyle(h).color === app;
  }, app);

  say("The subject is the text itself, typed into where it stands, and the email takes it");
  const subject = await page.getByLabel("Subject", { exact: true }).inputValue();
  expect(/^\w+day's brief · No\. \d+ · \d+ \w+$/.test(subject), `the subject reads ${JSON.stringify(subject)}, not the day's brief`);
  await page.getByLabel("Subject", { exact: true }).fill("A title of my own");
  await page.getByLabel("Subject", { exact: true }).press("Enter");
  await until(() => window.__calls.some((c) => c.name === "EditDone" && c.args?.[1] === ""));
  await settled();
  const preview = await page.evaluate(() => window.__calls.filter((c) => c.name === "Retitle").at(-1)?.args);
  expect(preview?.[1] === "A title of my own", `Retitle was asked ${JSON.stringify(preview)}`);

  say("Emptied, the subject goes back to the one Settings makes");
  await page.getByLabel("Subject", { exact: true }).fill("");
  await page.getByLabel("Subject", { exact: true }).press("Enter");
  await until((s) => document.querySelector(".pane .subject input")?.value === s, subject);
  await page.getByLabel("Subject", { exact: true }).fill("A title of my own");
  await page.getByLabel("Subject", { exact: true }).press("Enter");
  await until(() => window.__calls.filter((c) => c.name === "Retitle").at(-1)?.args?.[1] === "A title of my own");
  await settled();

  // The icon half of Publish, which turns it over.
  const flip = page.locator(".pane .head .flip");
  say("Publish is one split button, Send a test at first, the shield with a check left of its word: it sends to the user's own address only, at once, and the head of the preview says it is on its way and to which address");
  expect(
    await page.evaluate(() => {
      const split = document.querySelector(".pane .head .split");
      const [main, icon] = split ? [...split.children] : [];
      const a = main?.getBoundingClientRect();
      const b = icon?.getBoundingClientRect();
      return main?.textContent.trim() === "Send a test" && icon?.getAttribute("aria-label") === "Send a test. Switch to Publish" && !!icon.querySelector(".lucide-shield-check") && !!a && !!b && Math.abs(b.right - a.left) <= 1 && a.height === b.height;
    }),
    "Publish is not one split button saying Send a test at first",
  );
  // Clicked inside the page, and the rule read the moment it comes, since
  // the bridge answers a test before the next frame: the rule of the
  // work runs along both halves, not up to the icon.
  expect(
    await page.evaluate(
      () =>
        new Promise((done) => {
          const split = document.querySelector(".pane .head .split");
          const main = [...split.querySelectorAll(":scope > button")].find((b) => b.textContent.trim() === "Send a test");
          const rest = [getComputedStyle(main).color, getComputedStyle(main).backgroundColor].join();
          const seen = new MutationObserver(() => {
            const frame = split.querySelector(".rule-frame");
            if (!frame) return;
            seen.disconnect();
            const [a, b] = [frame.getBoundingClientRect(), split.getBoundingClientRect()];
            // and the half the work runs from stands at rest, not greyed.
            const busy = [getComputedStyle(main).color, getComputedStyle(main).backgroundColor].join();
            // Nor does the icon half take a click until the test is sent.
            const held = split.querySelector(".flip").disabled;
            done(held && Math.abs(a.left - b.left) <= 1 && Math.abs(a.right - b.right) <= 1 && Math.abs(a.bottom - b.bottom) <= 1 && busy === rest);
          });
          seen.observe(split, { childList: true, subtree: true });
          main.click();
        }),
    ),
    "the rule of a test does not run along both halves of the split button, the button greys while it runs, or its icon takes a click meanwhile",
  );
  await until(() => document.querySelector(".pane .status")?.textContent.includes("on its way to"));
  expect(
    await page.evaluate(() => {
      const el = document.querySelector(".pane .status");
      return /Test of \d\d:\d\d on its way to editor@example\.org$/.test(el.textContent.trim()) && el.scrollWidth <= el.clientWidth;
    }),
    "a test does not say whole which address it went to",
  );
  expect(!(await page.evaluate(() => !!document.querySelector("dialog"))), "a test asked first");
  expect(!(await page.evaluate(() => window.__calls.some((c) => c.name === "Publish"))), "a test published");

  say("One click on the icon turns the button over to Publish and its paper plane at once, with no list, as Tim asked on 21 December 2026, issue 418, another click turns it back, the icon stays under the pointer as the words change length, and it is kept: the app opened again still publishes");
  // The test sent, its rule ends first, and then the button takes a click.
  await until(() => !document.querySelector(".pane .head .split .flip").disabled);
  // Read in the frame of the click, the word, what the icon says and that
  // nothing opened over the app.
  const turned = () =>
    page.evaluate(async () => {
      const split = document.querySelector(".pane .head .split");
      split.querySelector(".flip").click();
      await new Promise((done) => requestAnimationFrame(done));
      return [split.querySelector("button").textContent.trim(), split.querySelector(".flip").getAttribute("aria-label"), !!document.querySelector('[role="listbox"]')].join(" / ");
    });
  const stood = await iconStands(page, ".pane .head .split");
  expect(stood.startsWith("left "), `the icon of Send a test stands ${stood}, want it on the left, the end that stays put`);
  let turn = await turned();
  expect(turn === "Publish / Publish. Switch to Send a test / false", `turned over, the button is ${turn}`);
  let stands = await iconStands(page, ".pane .head .split");
  expect(stands === stood, `turned over to Publish, the icon stands ${stands}, and stood ${stood}`);
  turn = await turned();
  expect(turn === "Send a test / Send a test. Switch to Publish / false", `turned back, the button is ${turn}`);
  await flip.click();
  // The shield has rolled out, and the plane stands alone.
  await until(() => [...document.querySelectorAll(".pane .head .flip svg")].map((s) => s.classList.contains("lucide-send")).join() === "true");
  expect(!(await page.evaluate(() => window.__calls.some((c) => c.name === "Publish"))) && !(await page.evaluate(() => !!document.querySelector("dialog[open]"))), "turning the button over published, or asked to");
  expect(
    await page.evaluate(() => localStorage.getItem("send-to") === "all"),
    "the pick of Publish is not kept",
  );

  say("In both themes the two halves of Publish wear the face of a plain button, never the white of a highlighted one beside a grey half");
  // Tim found the second half white beside a greyed Publish in the dark theme,
  // and the whole button white once stories came in, 14 December 2026.
  // The pointer is still on the icon that turned the button over, whose
  // face under it is another one.
  await page.mouse.move(700, 300);
  for (const scheme of ["dark", "light"]) {
    await page.emulateMedia({ colorScheme: scheme });
    const faces = await page.evaluate(() => {
      const face = (b) => [getComputedStyle(b).backgroundColor, getComputedStyle(b).borderTopColor].join(" ");
      const split = document.querySelector(".pane .head .split");
      // A plain button at rest, put in the bar for a moment, since
      // Preview may be pressed.
      const plain = document.createElement("button");
      document.querySelector(".pane .head").append(plain);
      const seen = { publish: face(split.querySelector(":scope > button")), icon: face(split.querySelector(".flip")), plain: face(plain) };
      plain.remove();
      return seen;
    });
    expect(faces.publish === faces.icon && faces.icon === faces.plain, `in the ${scheme} theme the faces are ${JSON.stringify(faces)}`);
  }

  say("Nothing beside Publish says what a check of the brief found, as Tim asked on 30 December 2026, though this brief has fewer stories than Settings asks for");
  const status = page.locator(".pane .head .status");
  expect(!/check/i.test(await status.textContent()) && (await status.locator("button").count()) === 0, `beside Publish stands ${JSON.stringify(await status.textContent())}`);

  // The countdown of Publish passes at once, as the page's clock is the
  // walk's own, see page.clock above.
  const passes = (seconds) => page.clock.runFor(seconds * 1000);
  const word = () => page.evaluate(() => document.querySelector(".pane .head .split > button:not(.flip)").textContent.trim());
  const wordIs = (want) => until((want) => document.querySelector(".pane .head .split > button:not(.flip)")?.textContent.trim() === want, want);
  // How much of the time to take it back is left on the button's foot, and
  // whether the rule of its work runs there.
  const undoFoot = () =>
    page.evaluate(() => {
      const split = document.querySelector(".pane .head .split");
      const left = split.querySelector(".rundown i");
      const fill = left?.getBoundingClientRect();
      const line = left?.parentElement.getBoundingClientRect();
      const button = split.getBoundingClientRect();
      return { left: left ? (fill.right - line.left) / line.width : null, whole: line ? Math.abs(line.width - button.width) < 1.5 : null, runs: !!split.querySelector(".rule-frame:not(.rundown):not(.fading)") };
    });
  const askedToPublish = () => page.evaluate(() => window.__calls.filter((c) => c.name === "Publish").length);

  say("Publish asks nothing: it turns to Undo in the frame of the press, its time running down along the foot of both halves under the pointer, and a click on it, Cmd+Z or a double click never sends, as Tim asked on 29 December 2026");
  const publish = page.locator(".pane .head .split > button:not(.flip)");
  const undone = () => page.evaluate(() => window.__calls.filter((c) => c.name === "UndoAct").length);
  const undoneBefore = await undone();
  const pressed = await page.evaluate(async () => {
    const b = document.querySelector(".pane .head .split > button:not(.flip)");
    b.click();
    await new Promise((done) => requestAnimationFrame(done));
    return `${b.textContent.trim()} ${document.querySelector(".pane .head .flip").disabled} ${!!document.querySelector("dialog[open]")}`;
  });
  expect(pressed === "Undo true false", `a frame after the press the button, its icon and a box are ${pressed}`);
  await publish.hover();
  await until(() => (document.querySelector(".pane .head .split .rundown i")?.getAnimations() ?? []).some((a) => a.playState === "running"));
  const going = await undoFoot();
  expect(going.left > 0 && going.left <= 1 && going.whole && !going.runs, `the foot of Undo is ${JSON.stringify(going)}`);
  await publish.click();
  await wordIs("Publish");
  expect((await undoFoot()).left === null, "the time runs on after Undo");
  await passes(6);
  // The second click of a double click is no Undo, and Cmd+Z is one.
  await publish.dblclick();
  await wordIs("Undo");
  await page.mouse.move(700, 300);
  await undo();
  await wordIs("Publish");
  await passes(6);
  expect((await askedToPublish()) === 0 && (await undone()) === undoneBefore, "a Publish taken back was sent, or Cmd+Z took back an act too");
  // Cmd+Q asks, and says that nothing went out.
  await publish.click();
  await wordIs("Undo");
  await page.evaluate(() => fetch("/quit/ask", { method: "POST" }));
  await until(() => document.querySelector(".leaving")?.textContent.includes("The brief has not gone out yet"));
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".leaving"));
  await wordIs("Undo");

  say("Escape takes a Publish that waits back and leaves the preview, as it cancelled the box before, and a key typed into the subject or into the email takes it back too, so a word put right in the five seconds is never left out");
  await press("Escape");
  await wordIs("Publish");
  const subjectField = page.locator(".pane .subject input");
  const mailWords = page.frameLocator(".pane iframe.email").locator('[data-field="blurb"]').first();
  for (const field of [subjectField, mailWords]) {
    await publish.click();
    await wordIs("Undo");
    await field.click();
    await page.keyboard.type("x");
    await wordIs("Publish");
    await page.keyboard.press("Escape");
    await settled();
    // The typing is an act, and Cmd+Z takes it back as ever.
    await undo();
  }
  // On a story's card, where Publish is out of sight, a toast says it.
  await publish.click();
  await wordIs("Undo");
  await page.locator(".today .rows .row").first().click();
  await page.locator(".pane .card.on .blurb").click();
  await page.keyboard.type("x");
  await until(() => document.querySelector(".toast")?.textContent.includes("You changed the brief before it went out"));
  await page.keyboard.press("Escape");
  await settled();
  await undo();
  await page.locator(".toasts .toast").first().getByRole("button", { name: "Close" }).click();
  await until(() => !document.querySelector(".toasts .toast"));
  await settled();
  await passes(6);
  expect((await askedToPublish()) === 0, "a brief typed into went out");
  await press("p");
  await wordIs("Publish");

  say("With the preview closed or on another page the time runs on, and Today's dot in the sidebar pulses for as long, since nothing works unseen, and Undo in the Edit menu takes it back from there");
  const pulses = () => until(() => !!document.querySelector('aside [aria-label="Today"] .dot.busy'));
  const rests = () => until(() => !document.querySelector('aside [aria-label="Today"] .dot.busy'));
  await rests();
  const undoneSoFar = await undone();
  await publish.click();
  await wordIs("Undo");
  await press("p");
  await pulses();
  await press("p");
  await wordIs("Undo");
  await page.locator("aside").getByRole("button", { name: "Sources", exact: true }).click();
  await until(() => !document.querySelector(".today"));
  await pulses();
  await fetch(new URL("/menu/undo", url), { method: "POST" });
  await rests();
  await passes(6);
  expect((await askedToPublish()) === 0 && (await undone()) === undoneSoFar, "Undo on another page left the brief to go out, or took back an act");

  say("The app closed while a Publish waits sends nothing, and says so as it is opened again");
  await page.locator("aside").getByRole("button", { name: "Today", exact: true }).click();
  await page.locator(".today .bar .preview").waitFor();
  if (!(await page.locator(".pane .subject").count())) await press("p");
  await publish.click();
  await wordIs("Undo");
  await page.evaluate(() => fetch("/quit/going", { method: "POST" }));
  await until(() => document.querySelector(".leaving")?.textContent.includes("Quitting"));
  await passes(6);
  expect((await askedToPublish()) === 0, "a brief went out while the app closed");
  await page.reload();
  await until(() => [...document.querySelectorAll(".toast")].some((t) => t.textContent.includes("The app was closed before the brief went out")));
  await page.locator(".toasts .toast").first().getByRole("button", { name: "Close" }).click();
  await until(() => !document.querySelector(".toasts .toast"));
  await press("p");
  await wordIs("Publish");

  say("A brief that changes while it can still be taken back is not sent: the toast says why, and the preview shows the brief as it is now");
  await publish.click();
  await wordIs("Undo");
  await settled();
  // Work in the background changes the brief, as drafting after a
  // collection would: straight to the Go side, past the interface.
  await page.evaluate(
    (brief) => fetch("/call", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: "main.EtherTimes.Retitle", args: [brief, "A title changed meanwhile"] }),
    }),
    preview[0],
  );
  // Sending takes no press to its last frame, though the brief may be
  // published again at once: a press then started it anew.
  await page.evaluate(() => {
    window.__sending = [];
    const button = document.querySelector(".pane .head .split > button:not(.flip)");
    new MutationObserver(() => {
      if (button.textContent.trim() === "Sending") window.__sending.push(button.disabled);
    }).observe(document.querySelector(".pane .head"), { subtree: true, childList: true, characterData: true, attributes: true });
  });
  await passes(5);
  await until(() => document.querySelector(".toast")?.textContent.includes("changed since you pressed Publish"));
  await until(() => document.querySelector(".pane .subject input")?.value === "A title changed meanwhile");
  expect(
    await page.evaluate(() => window.__calls.filter((c) => c.name === "Publish").every((c) => c.failed)),
    "a changed brief was published",
  );
  await wordIs("Publish");
  const takesNone = await page.evaluate(() => window.__sending);
  expect(takesNone.length > 0 && takesNone.every(Boolean), `Sending took a press: ${takesNone.join()}`);

  say("Words typed that cannot be saved, as on a full disk, stay where they stand, in the email and on the card, and Publish sends nothing without them and says where they are, issue 571: the next press saves them");
  const toastSays = (words) => until((w) => [...document.querySelectorAll(".toast")].some((t) => t.textContent.includes(w)), words);
  // A toast lies over the email's first words until it is closed.
  const noToasts = async () => {
    for (let n = await page.locator(".toasts .toast").count(); n > 0; n--) {
      await page.locator(".toasts .toast").first().getByRole("button", { name: "Close" }).click();
      await until((n) => document.querySelectorAll(".toasts .toast").length < n, n);
    }
  };
  await noToasts();
  let full = true;
  await page.route("**/call", (route) =>
    full && /\.(EditEmail|EditDraft|Retitle)$/.test(route.request().postDataJSON().name) ? route.fulfill({ status: 500, body: "no space left on device" }) : route.fallback(),
  );
  const mailBlurb = page.frameLocator(".pane iframe.email").locator('[data-field="blurb"]').first();
  const mailReads = () => mailBlurb.textContent();
  const blurbBefore = await mailReads();
  await mailBlurb.click();
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" Put right by hand.");
  const blurbTyped = await mailReads();
  expect(blurbTyped !== blurbBefore, "nothing was typed into the email");
  const sentSoFar = await askedToPublish();
  await publish.click();
  await toastSays("nothing was sent");
  await settled();
  await wordIs("Publish");
  await passes(6);
  expect((await askedToPublish()) === sentSoFar, "Publish sent a brief without the words typed last");
  expect((await mailReads()) === blurbTyped, `the email reads ${JSON.stringify(await mailReads())}, not what was typed`);
  const saidWhere = await page.evaluate(() => [...document.querySelectorAll(".toast")].map((t) => t.textContent).join(" | "));
  expect(/What you typed into story 1 of Brief could not be saved/.test(saidWhere), `the toasts say ${saidWhere}`);
  await noToasts();
  // On the story's page, and in the email read anew.
  await press("p");
  await until(() => document.querySelector(".pane .card.on .lost")?.textContent === "Not saved");
  const cardReads = await page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent);
  expect(cardReads === blurbTyped, `the card reads ${JSON.stringify(cardReads)}, not what was typed`);
  await press("p");
  await mailShows((w) => document.querySelector('[data-field="blurb"]')?.textContent === w, blurbTyped);
  // The story in the email says it over its headline, moving no word.
  const mailMark = () => page.frameLocator(".pane iframe.email").locator("body").evaluate(() => [...document.querySelectorAll("[data-lost]")].map((el) => getComputedStyle(el, "::before").content).join());
  expect((await mailMark()) === '"Not saved"', `the email marks ${await mailMark()}`);
  // The subject the same way.
  await page.getByLabel("Subject", { exact: true }).click();
  await page.keyboard.press("End");
  await page.keyboard.type(", put right");
  const subjectTyped = await page.getByLabel("Subject", { exact: true }).inputValue();
  await page.keyboard.press("Enter");
  await until(() => document.querySelector(".pane .subject .lost")?.textContent === "Not saved");
  expect((await page.getByLabel("Subject", { exact: true }).inputValue()) === subjectTyped, "the subject typed went as it could not be saved");
  await noToasts();
  full = false;
  await publish.click();
  await wordIs("Undo");
  await settled();
  await publish.click();
  await wordIs("Publish");
  await until(() => !document.querySelector(".pane .subject .lost"));
  await mailShows(() => !document.querySelector("[data-lost]"));
  await mailShows((w) => document.querySelector('[data-field="blurb"]')?.textContent === w, blurbTyped);
  expect((await page.getByLabel("Subject", { exact: true }).inputValue()) === subjectTyped, "the subject saved is not the one typed");
  const logged = await page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").slice(-2).map((c) => c.args[1] === ""));
  expect(logged.join() === "false,true", `the story and the subject were logged as ${JSON.stringify(logged)}`);
  // Both taken back, for the steps after.
  await undo();
  await undo();
  await mailShows((w) => document.querySelector('[data-field="blurb"]')?.textContent === w, blurbBefore);

  // X connected in Settings, the post after the first refused once.
  await page.evaluate(() => fetch("/x/connect", { method: "POST", body: "1" }));
  say("With Ghost and Substack off, Publish goes to X alone, as Tim chose on 19 December 2026");
  const ghostSwitch = (on) =>
    page.evaluate((on) => fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "main.EtherTimes.SetEditorSetting", args: ["publish_ghost", String(on)] }) }), on);
  await ghostSwitch(false);
  await page.evaluate(() => fetch("/brief/checked", { method: "POST" }));
  await publish.click();
  await wordIs("Undo");
  await publish.click();
  await wordIs("Publish");
  await ghostSwitch(true);

  say("The {minutes} of the line under the email's heading follow the words typed into a story there, after a pause and with the caret still in it, as Tim asked on 24 December 2026");
  const setLine = (v) =>
    page.evaluate((v) => fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "main.EtherTimes.SetEditorSetting", args: ["dateline", v] }) }), v);
  await setLine("{minutes} min read");
  await press("p");
  await press("p");
  const lineIs = (want) => mailShows((want) => document.querySelector("h2")?.textContent === want, want);
  const secondsNow = await meterNow();
  const minutesNow = Math.max(1, Math.floor((secondsNow + 30) / 60));
  await lineIs(`${minutesNow} min read`);
  await page.frameLocator(".pane iframe.email").locator('[data-field="blurb"]').first().click();
  await page.keyboard.insertText("more ".repeat(Math.ceil(((60 * minutesNow + 30 - secondsNow) * 230) / 60) + 4));
  await lineIs(`${minutesNow + 1} min read`);
  expect((await (await mail()).evaluate(() => document.activeElement?.dataset.field)) === "blurb", "the line followed only once the story was left");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.tagName !== "IFRAME");
  await settled();
  await undo();
  await lineIs(`${minutesNow} min read`);
  await setLine("");

  say("A story's cashtags are blue as its tags are, in its headline and its blurb, and those past the one X takes in a post red, on the card and in the email: Publish cannot be pressed while one is, nothing in the words is changed, and Cmd+Z makes it good again, as Tim asked on 21 December 2026");
  const lit = (name) => page.evaluate((name) => [...(CSS.highlights.get(name) ?? [])].map((r) => r.toString()).join(" "), name);
  await page.locator(".today .rows .row").first().click();
  await until(() => !!document.querySelector(".pane .card.on .blurb") && !document.querySelector(".pane iframe.email"));
  await press("e");
  await page.keyboard.press("End");
  await page.keyboard.type(" $OP");
  await until(() => [...(CSS.highlights.get("tag") ?? [])].map((r) => r.toString()).join(" ") === "$OP");
  expect((await lit("tag-out")) === "", "the one cashtag X takes is red");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" It cost $12 in $ETH.");
  await until(() => [...(CSS.highlights.get("tag-out") ?? [])].map((r) => r.toString()).join(" ") === "$ETH");
  expect((await lit("tag")) === "$OP", `the cashtag of the headline is not blue any more, ${JSON.stringify(await lit("tag"))} is`);
  await page.keyboard.press("Escape");
  await settled();
  // The email opened again never shows the words from before those typed
  // on the card: until the one with them has come it is empty.
  await page.evaluate(() => window.__hold("Preview"));
  await page.keyboard.press("p");
  await (await mail()).waitForFunction(() => document.readyState === "complete" && !!document.body);
  expect(!(await (await mail()).evaluate(() => document.body.textContent)).trim(), "the preview opened on the email from before the words typed");
  await page.evaluate(() => window.__release("Preview"));
  await mailShows(() => CSS.highlights.get("tag-out")?.size === 1);
  const err = await page.evaluate(() => {
    const el = document.createElement("i");
    el.style.color = "var(--err)";
    document.body.append(el);
    const c = getComputedStyle(el).color;
    el.remove();
    return c;
  });
  const inks = await (await mail()).evaluate(() =>
    ["tag", "tag-out"].flatMap((name) => [...CSS.highlights.get(name)].map((r) => `${r} ${getComputedStyle(r.startContainer.parentElement, `::highlight(${name})`).color}`)),
  );
  expect(inks.join("|") === `$OP rgb(29, 155, 240)|$ETH ${err}`, `the email's cashtags are ${JSON.stringify(inks)}`);
  await until(() => document.querySelector(".pane .head .split > button")?.disabled);
  // Typed over in the email, a cashtag takes its colour and loses it as it
  // is typed, with the caret there, as on a card, and Publish follows once
  // the words are kept, as Tim asked on 24 December 2026.
  const litThere = async () => (await mail()).evaluate(() => ["tag", "tag-out"].map((name) => [...CSS.highlights.get(name)].map((r) => r.toString()).join(" ")).join("|"));
  const colours = (want) => mailShows((want) => ["tag", "tag-out"].map((name) => [...CSS.highlights.get(name)].map((r) => r.toString()).join(" ")).join("|") === want, want);
  await page.evaluate(() => window.__hold("EditEmail"));
  await page.frameLocator(".pane iframe.email").locator('[data-field="headline"]').first().click();
  await page.keyboard.press("End");
  for (let i = 0; i < 4; i++) await page.keyboard.press("Backspace");
  await colours("$ETH|");
  await page.keyboard.type(" $ARB");
  await colours("$ARB|$ETH");
  for (let i = 0; i < 5; i++) await page.keyboard.press("Backspace");
  await colours("$ETH|");
  await page.evaluate(() => window.__release("EditEmail"));
  await until(() => document.querySelector(".pane .head .split > button")?.disabled === false);
  expect((await litThere()) === "$ETH|" && (await (await mail()).evaluate(() => document.activeElement?.dataset.field)) === "headline", "Publish followed only once the email was left");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.tagName !== "IFRAME");
  await settled();
  await undo();
  await colours("$OP|$ETH");
  await press("p");
  await undo();
  await press("p");
  await until(() => document.querySelector(".pane .head .split > button")?.disabled === false);
  await mailShows(() => CSS.highlights.get("tag")?.size === 0 && CSS.highlights.get("tag-out")?.size === 0);
  say("The brief is out on Substack already, found there before a Collect: with Ghost on, Publish still sends it, and it is marked sent only then");
  expect(await page.evaluate(() => fetch("/brief/substack", { method: "POST" }).then((r) => r.ok)), "the brief was not found on Substack");
  await page.evaluate(() => fetch("/brief/checked", { method: "POST" }));
  await until(() => document.querySelector(".pane .status")?.textContent.includes("Email copied"));
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Publish");
  say("Its time over, Publish says Sending in the frame Undo goes, its rule running until the email and every post of the thread are out or one stopped, never the word alone: the rule ended as Ghost took the email, Tim found on 29 December 2026");
  await publish.click();
  await wordIs("Undo");
  await settled();
  // Every frame from Undo on: what the button says, and whether time runs
  // down or the rule of its work runs along its foot.
  await page.evaluate(() => {
    window.__foot = [];
    window.__beside = "";
    const read = () => {
      const split = document.querySelector(".pane .head .split");
      const beside = document.querySelector(".pane .head .status")?.textContent ?? "";
      if (split?.querySelector("button:not(.flip)").textContent.trim() === "Sending" && /Sent|Sending/.test(beside)) window.__beside = beside.trim();
      const now = split && [split.querySelector("button:not(.flip)").textContent.trim(), split.querySelector(".rundown") ? "time" : split.querySelector(".rule-frame") ? "work" : "rest"].join(" ");
      if (now && window.__foot.at(-1) !== now) window.__foot.push(now);
    };
    read();
    new MutationObserver(read).observe(document.querySelector(".pane .head"), { subtree: true, childList: true, characterData: true, attributes: true });
  });
  await page.evaluate(() => window.__hold("Publish"));
  await passes(5);
  await wordIs("Sending");
  await page.evaluate(() => window.__release("Publish"));
  await wordIs("Post the rest");
  const foots = await page.evaluate(() => window.__foot);
  expect(foots.join() === "Undo time,Sending work,Post the rest rest", `from Undo on the button and its foot were ${foots.join()}`);
  const besideIt = await page.evaluate(() => window.__beside);
  expect(besideIt === "", `beside Sending the head of the preview said ${besideIt}`);
  const published = await page.evaluate(() => window.__calls.filter((c) => c.name === "Publish" && !c.failed).length);
  expect(published === 1, `Publish went through ${published} times`);

  say("X stopping at the thread's second post says so after the time in the head of the preview, in red, once in a toast, and Publish says Post the rest, alone, since Post again sounded like the whole brief once more");
  await until(() => / · X stopped at 2 of 5$/.test(document.querySelector(".pane .status")?.textContent?.trim() ?? ""));
  expect(
    await page.evaluate(() => {
      const red = document.querySelector(".pane .status .stopped");
      return red?.textContent === "X stopped at 2 of 5" && getComputedStyle(red).color !== getComputedStyle(red.parentElement).color;
    }),
    "where X stopped is not said in its own colour",
  );
  await until(() => document.querySelector(".toast")?.textContent.includes("X stopped at 2 of 5. X says: X is over capacity."));
  await page.locator(".toast .close").first().click();
  expect(
    await page.evaluate(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Post the rest" && !document.querySelector(".pane .head .flip")),
    "Publish does not offer Post the rest alone, with no icon half",
  );

  say("The status opens a panel over the email, the email not moving: the posts that went, the one X stopped at with why, and how many wait, and Escape closes it");
  const emailTop = await page.evaluate(() => document.querySelector(".pane iframe.email")?.getBoundingClientRect().top);
  await page.locator(".pane .status button").click();
  await until(() => !!document.querySelector(".panel.thread"));
  const panel = await page.evaluate(() => {
    const p = document.querySelector(".panel.thread");
    const box = p.getBoundingClientRect();
    return {
      text: p.textContent,
      out: p.querySelectorAll("ul:not(.pages) .sign.done").length,
      // Where the brief is out stands over the thread: its page on Ghost,
      // and the first post on X, which went.
      pages: [...p.querySelectorAll(".pages .line")].map((l) => l.textContent),
      failed: p.querySelectorAll(".sign.failed").length,
      inside: box.left >= 0 && box.right <= innerWidth && box.bottom <= innerHeight,
      email: document.querySelector(".pane iframe.email")?.getBoundingClientRect().top,
    };
  });
  expect(panel.out === 1 && panel.failed === 1, `the panel marks ${panel.out} posts out and ${panel.failed} failed`);
  expect(panel.pages.join("|") === "The brief on the web|The brief on Substack|Its thread on X", `the panel lists the pages ${panel.pages.join(", ")}`);
  expect(panel.text.includes("stopped after 1 of its 5 posts") && panel.text.includes("X says: X is over capacity.") && panel.text.includes("3 more wait"), `the panel says ${panel.text}`);
  expect(panel.inside && panel.email === emailTop, `the panel is not inside the window, or the email moved from ${emailTop} to ${panel.email}`);

  say("The post X stopped at is in a field under why, whole, and what is typed there takes its place in the panel, the reason gone, as Tim asked on 21 December 2026 of a post X refused. The keys typed are the field's, never Today's");
  const reworded = page.locator(".panel.thread .reword textarea");
  const whole = await reworded.inputValue();
  expect(whole.includes("\n\n"), `the field has not the whole post: ${whole}`);
  await reworded.fill("");
  await reworded.pressSequentially("A headline X takes");
  await until(() => [...document.querySelectorAll(".panel.thread .row .line")].some((l) => l.textContent === "A headline X takes"));
  expect(await page.evaluate(() => !document.querySelector(".panel.thread .why") && !document.querySelector("dialog[open]")), "the reason stays under the post reworded, or a key typed did an act");
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".panel.thread"));

  say("Post the rest, pressed while the field is dictated into, ends the dictation and waits for its last words, never posting half of what was said, and says Posting in the frame it is pressed, posts what is missing, and the head goes back to the time alone, Publish to Sent. The button stays one button that starts where it was pressed, with no icon half until the thread is out. Its line stands whole and its strokes run off before the word changes, as Tim asked on 30 December 2026 of one cut short at four fifths");
  await page.evaluate(() => localStorage.setItem("send-to", "test"));
  await page.reload();
  await page.locator(".today .rows .row").first().waitFor();
  await press("p");
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Post the rest");
  // The words typed before the page was loaded again are kept.
  await page.locator(".pane .status button").click();
  await reworded.waitFor();
  expect((await reworded.inputValue()) === "A headline X takes", `loaded again, the field has ${await reworded.inputValue()}`);
  // Left while it is dictated into, the field has the words once they are
  // written down, and takes no others until then, issue 672.
  await reworded.fill("Said and left.");
  await page.evaluate(() => window.__hold("StopListening"));
  await page.locator(".panel.thread .dictate").click();
  await until(() => document.querySelector(".panel.thread .dictate")?.getAttribute("aria-label") === "Stop");
  await page.locator(".today .rows .row .headline").first().click();
  await until(() => !document.querySelector(".panel.thread") && !!document.querySelector(".pane .card"));
  await page.evaluate(() => document.activeElement.blur());
  await page.keyboard.press("p");
  await page.locator(".pane .status button").click();
  await reworded.waitFor();
  await until(() => document.querySelector(".panel.thread .dictate")?.getAttribute("aria-label") === "Writing" && document.querySelector(".panel.thread textarea").readOnly);
  await page.evaluate(() => window.__release("StopListening"));
  await until(() => document.querySelector(".panel.thread textarea")?.value === "Said and left. Every operator has to act on it." && !document.querySelector(".panel.thread textarea").readOnly);
  // The posting held, so both frames are read while it posts.
  await page.evaluate(() => window.__hold("PostAgain"));
  await page.evaluate(() => {
    window.__frames = new Promise((done) => {
      const b = document.querySelector(".pane .head .split > button");
      const at = b.getBoundingClientRect().left;
      const out = [];
      const tick = () => {
        out.push([b.textContent.trim(), b.getBoundingClientRect().left - at, document.querySelectorAll(".pane .head .flip").length].join(" "));
        out.length < 2 ? requestAnimationFrame(tick) : done(out);
      };
      b.addEventListener("click", () => requestAnimationFrame(tick), { once: true });
    });
  });
  await reworded.fill("A headline X takes at last.");
  await page.locator(".panel.thread .dictate").click();
  await until(() => document.querySelector(".panel.thread .dictate")?.getAttribute("aria-label") === "Stop");
  await page.locator(".pane .head .split > button").click();
  const frames = await page.evaluate(() => window.__frames);
  expect(frames.every((f) => f === "Posting 0 0"), `after Post the rest the button says, has moved by and has icons ${frames.join(", ")}, want Posting 0 0`);
  const lineWent = await lineEnds(page, ".pane .head .split");
  await page.evaluate(() => window.__release("PostAgain"));
  await until(() => window.__calls.some((c) => c.name === "PostAgain"));
  const order = await page.evaluate(() => window.__calls.filter((c) => c.name === "RewordPost" || c.name === "PostAgain").map((c) => `${c.name} ${c.args?.[2] ?? ""}`));
  expect(order.at(-2) === "RewordPost A headline X takes at last. Every operator has to act on it." && order.at(-1) === "PostAgain ", `the Go side was asked ${order.join(", ")}`);
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() !== "Posting");
  const ends = await lineWent();
  expect(ends === "whole, fades, Send a test", `the line of Posting and the button went ${ends || "nowhere"}`);
  // The test sent before still says its time after the brief's.
  await until(() => /^Sent today at \d\d:\d\d( · Test of \d\d:\d\d on its way to editor@example\.org)?$/.test(document.querySelector(".pane .status")?.textContent?.trim() ?? ""));
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Send a test");
  await flip.click();
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Sent");

  say("The time it went out opens the panel of where the brief is out, its page on Ghost, its page on Substack and its thread on X, each row opening its page, as Tim asked on 19 December 2026");
  // The toasts over the right of the window, of the brief changed
  // before, taken away.
  await page.evaluate(() => document.querySelectorAll(".toast .close").forEach((b) => b.click()));
  await until(() => !document.querySelector(".toast"));
  await page.locator(".pane .status button").click();
  await until(() => document.querySelectorAll(".panel.thread .page").length > 0);
  const where = await page.evaluate(() => {
    const p = document.querySelector(".panel.thread");
    const rows = [...p.querySelectorAll(".page")];
    const box = p.getBoundingClientRect();
    return {
      rows: rows.map((r) => `${r.querySelector(".line").textContent} ${r.querySelector(".site").textContent}`),
      // The first row runs from the panel's top edge, as a menu's rows do.
      top: Math.round(rows[0].getBoundingClientRect().top - box.top),
      lead: !!p.querySelector(".lead"),
    };
  });
  expect(
    where.rows.length === 3 && where.rows[0].startsWith("The brief on the web ") && where.rows[1] === "The brief on Substack theethertimes.substack.com" && where.rows[2] === "Its thread on X x.com" && where.top <= 1 && !where.lead,
    `the panel lists ${JSON.stringify(where)}`,
  );
  await page.locator(".panel.thread .page", { hasText: "The brief on Substack" }).click();
  // What a call failed with is there only once it is answered.
  await until(() => window.__calls.some((c) => c.name === "OpenBriefLink" && c.args?.[1] === true && c.drawn));
  expect(
    !(await page.evaluate(() => window.__calls.findLast((c) => c.name === "OpenBriefLink").failed?.includes("not on the web"))),
    "the brief's page on Substack did not open",
  );
  await until(() => !document.querySelector(".panel.thread"));
  // The bridge has no browser to open the page in, and the toast that says
  // so comes after the call's answer, so it is waited for before it is
  // closed: one that came later lay under the pointer, which stops its
  // time. The call has to be answered first: until then it has not failed,
  // and nothing was waited for.
  await settled();
  await until(() => !window.__calls.findLast((c) => c.name === "OpenBriefLink").failed || document.querySelector(".toast"));
  await page.evaluate(() => document.querySelectorAll(".toast .close").forEach((b) => b.click()));
  await until(() => !document.querySelector(".toast"));
  await page.locator(".pane .status button").click();
  await page.locator(".panel.thread .page", { hasText: "Its thread on X" }).click();
  await until(() => !document.querySelector(".panel.thread"));
  await until(() => window.__calls.some((c) => c.name === "OpenThread" && c.args?.[1] === "X" && c.drawn));
  // The bridge has no browser to open the page in: the call got past
  // every check of the brief to opening it.
  const opened = await page.evaluate(() => window.__calls.findLast((c) => c.name === "OpenThread"));
  expect(!opened.failed?.includes("not out yet"), `the thread on X did not open: ${opened.failed}`);
  await page.evaluate(() => document.querySelectorAll(".toast .close").forEach((b) => b.click()));

  say("Sent, the brief stays on Today, read only, its subject and its email still copied: a story's page is the one it had, every draft, its note and its research, with its buttons grey, as Tim asked on 27 December 2026");
  expect(
    !(await page.evaluate(() => [...document.querySelectorAll(".pane .head button")].some((b) => b.textContent.trim() === "Publish" && !b.disabled))),
    "Publish is offered again",
  );
  expect(
    await page.evaluate(() => {
      const b = document.querySelector(".pane .head .split > button");
      return b?.textContent?.trim() === "Sent" && !b.hasAttribute("title");
    }),
    "the head of the preview does not say Sent alone, with no hover text",
  );
  await until(() => /^Sent today at \d\d:\d\d/.test(document.querySelector(".pane .status")?.textContent?.trim() ?? ""));
  await page.mouse.move(500, 600);
  await copies(".pane .subject", "CopySubject");
  await copies(".pane .mail", "CopyEmail");
  await until(() => document.querySelectorAll(".rows .row").length > 0);
  await page.locator(".rows .row").first().click();
  await until(() => !!document.querySelector(".pane .headline"));
  expect(
    await page.evaluate(() => {
      const acts = [...document.querySelectorAll(".pane .head button:not(.close)")];
      return ["Queue", "Reject", "Research", "Write", "Done"].every((w) => acts.some((b) => b.textContent.trim() === w)) && acts.every((b) => b.disabled);
    }),
    "the pane of a sent story does not show its buttons grey",
  );
  expect((await page.locator(".pane .card").count()) > 1, "the pane of a sent story lost its other drafts");
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card, .pane textarea")].every((e) => e.closest("[inert]"))), "the pane of a sent story takes a note");
  const acts = await page.evaluate(() => window.__calls.length);
  await press("d");
  await press("x");
  await undo();
  const after = await page.evaluate((n) => window.__calls.slice(n).map((c) => c.name), acts);
  expect(!after.some((n) => /^(Accept|Reject|Reopen|TakeIn|UndoAct)$/.test(n)), `keys acted on a sent brief: ${after.join(", ")}`);
  await press("Meta+3");
  await onTab("left out");
  await press("Meta+1");
  await onTab("brief");

  say("An email Ghost stopped is said where the time it went out was, in red, and on Publish, until Ghost sent it after all");
  await press("p");
  await until(() => document.querySelector(".pane .status")?.textContent.startsWith("Sent"));
  await page.evaluate(() => fetch("/brief/stopped", { method: "POST" }));
  await until(() => document.querySelector(".pane .status .stopped")?.textContent === "Ghost stopped the email");
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Stopped");
  expect(!(await page.locator(".pane .status").textContent()).includes("Sending"), "a stopped email still says Sending");
  await page.evaluate(() => fetch("/brief/stopped?sent", { method: "POST" }));
  await until(() => document.querySelector(".pane .status")?.textContent.startsWith("Sent"));
  await press("p");

  say("With Send a test picked again, the email that went out is sent to the user's own address, again and again");
  await press("p");
  await until(() => document.querySelector(".pane .status")?.textContent.startsWith("Sent"));
  await flip.click();
  const tests = await page.evaluate(() => window.__calls.filter((c) => c.name === "TestEmail" && !c.failed).length);
  const publishes = await page.evaluate(() => window.__calls.filter((c) => c.name === "Publish").length);
  for (const n of [1, 2]) {
    await page.locator(".pane .head button", { hasText: "Send a test" }).click();
    await until((n) => window.__calls.filter((c) => c.name === "TestEmail" && !c.failed).length === n, tests + n);
    // It is on its way until Ghost has heard of its inbox, never sent and done.
    await until(() => / · Test of \d\d:\d\d on its way to editor@example\.org$/.test(document.querySelector(".pane .status")?.textContent.trim()));
  }
  expect(
    await page.evaluate((n) => window.__calls.filter((c) => c.name === "Publish").length === n, publishes),
    "a test of the sent brief published it",
  );
  await press("p");

  say("A story the sent brief did not send is still queued from Rejected, by Q, the Queue button and a drag, taken back by Q again and Cmd+Z, with nothing else on its pane, and Brief's tab takes no drop");
  // Tim's report of 15 December 2026, 23:58: he found a story in Rejected
  // after Publish and could not queue it for the next day.
  const tab = (g) => page.locator(`.today [data-tab="${g}"]`);
  const queuedBefore = await page.evaluate(() => Number(document.querySelector('.today [data-tab="queued"]')?.textContent.match(/\d+/)?.[0] ?? -1));
  await tab("left out").click();
  await until(() => document.querySelectorAll(".today .rows .row").length > 0);
  const carried = await page.evaluate(() => document.querySelector(".today .rows .row .headline")?.textContent?.trim());
  await page.locator(".today .rows .row").first().click();
  await until((h) => document.querySelector(".pane .headline")?.textContent?.trim() === h, carried);
  const unsentActs = await page.evaluate(() => [...document.querySelectorAll(".pane .head button:enabled")].map((b) => b.textContent.trim()).filter(Boolean));
  expect(unsentActs.join() === "Queue,Reject", `the pane of a story the sent brief did not send offers ${JSON.stringify(unsentActs)}`);
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card, .pane textarea")].every((e) => e.closest("[inert]"))), "the pane of a story the sent brief did not send takes a note");
  const queuedIs = (n) => until((n) => Number(document.querySelector('.today [data-tab="queued"]')?.textContent.match(/\d+/)?.[0]) === n, n);
  const open = async (g) => {
    await tab(g).click();
    await page.locator(".today .rows .row", { hasText: carried }).first().click();
    await until((h) => document.querySelector(".pane .headline")?.textContent?.trim() === h, carried);
  };
  await press("q");
  await queuedIs(queuedBefore + 1);
  await open("queued");
  await page.locator(".pane .head button", { hasText: "Queue" }).click();
  await queuedIs(queuedBefore);
  await open("left out");
  await press("q");
  await queuedIs(queuedBefore + 1);
  // Cmd+Z takes back what was done after Publish, and Cmd+Y does it again.
  await undo();
  await queuedIs(queuedBefore);
  await redo();
  await queuedIs(queuedBefore + 1);
  // Dragged, as Tim tried: from Queued onto Rejected and back onto
  // Queued, and Brief's tab takes no drop.
  const dragTo = async (name, takes) => {
    const box = await page.locator(".today .rows .row", { hasText: carried }).first().boundingBox();
    const target = await tab(name).boundingBox();
    await page.mouse.move(box.x + 200, box.y + box.height / 2);
    await page.mouse.down();
    for (let i = 1; i <= 12; i++) {
      await page.mouse.move(
        box.x + 200 + ((target.x + target.width / 2 - box.x - 200) * i) / 12,
        box.y + box.height / 2 + ((target.y + target.height / 2 - box.y - box.height / 2) * i) / 12,
      );
    }
    if (takes) await until((name) => document.querySelector(`.today [data-tab="${name}"]`)?.classList.contains("over"), name);
    else expect(!(await page.evaluate((name) => document.querySelector(`.today [data-tab="${name}"]`)?.classList.contains("over"), name)), `${name} takes a drop on a sent brief`);
    await page.mouse.up();
    await settled();
  };
  await tab("queued").click();
  await dragTo("left out", true);
  await queuedIs(queuedBefore);
  await tab("left out").click();
  const briefCount = await page.evaluate(() => document.querySelector('.today [data-tab="brief"]')?.textContent.trim());
  await dragTo("brief", false);
  expect(
    (await page.evaluate(() => document.querySelector('.today [data-tab="brief"]')?.textContent.trim())) === briefCount,
    "a drop on Brief's tab changed the sent brief",
  );
  await dragTo("queued", true);
  await queuedIs(queuedBefore + 1);
  expect(
    await page.evaluate(() => !window.__calls.some((c) => ["Queue", "Reopen", "Reject", "UndoAct", "RedoAct", "TakeIn"].includes(c.name) && c.failed)),
    "an act on the sent brief failed",
  );

  say("A story the sent brief sent takes no story merged into it: its pane does not fade under the frame, and letting go there merges nothing");
  // The walk's brief has one story it did not send, so the merge of two
  // of them is walked in Go, TestStoriesNotSentMergeAfterPublish, and
  // the rule of which rows merge in today.test.ts.
  await tab("brief").click();
  await page.locator(".today .rows .row").first().click();
  await until(() => !!document.querySelector(".pane .headline"));
  await tab("queued").click();
  const thrown = await page.locator(".today .rows .row", { hasText: carried }).first().boundingBox();
  const pane = await page.locator(".today .pane").boundingBox();
  await page.mouse.move(thrown.x + thrown.width / 2, thrown.y + thrown.height / 2);
  await page.mouse.down();
  for (let i = 1; i <= 8; i++) {
    const x = thrown.x + thrown.width / 2 + ((pane.x + pane.width / 2 - (thrown.x + thrown.width / 2)) * i) / 8;
    const y = thrown.y + thrown.height / 2 + ((pane.y + pane.height / 2 - (thrown.y + thrown.height / 2)) * i) / 8;
    await page.mouse.move(x, y);
  }
  expect(await page.evaluate(() => !document.querySelector(".today .pane .drop")), "the pane of a story the brief sent took a drop");
  await page.mouse.up();
  await settled();
  expect(await page.evaluate(() => !window.__calls.some((c) => c.name === "Merge")), "a story was merged into one the brief sent");
  await queuedIs(queuedBefore + 1);
  await tab("brief").click();
  await settled();

  say("The next collection opens the next brief, and Today goes to it while the sources are still read, with Today alone pulsing in the sidebar, as Tim asked on 17 December 2026, and the arrow left of the date goes back to the one that went out, read only");
  const sentDate = await page.evaluate(() => document.querySelector(".today .step-day .date")?.textContent);
  expect(
    await page.evaluate(() => document.querySelector('[aria-label="The brief before"]')?.disabled === true),
    "the first brief has a brief before it",
  );
  // Every source held unread, so no story is grouped yet: only the
  // collection's start can bring the new brief on.
  await fetch(new URL("/sources/hold", url), { method: "POST" });
  await collect();
  await until(() => document.querySelector('[aria-label="The brief before"]')?.disabled === false);
  const reading = await page.evaluate(() => {
    const on = (p) => !!document.querySelector(`aside [aria-label="${p}"] .dot.busy`);
    return { today: on("Today"), sources: on("Sources"), collecting: document.querySelector(".today .bar")?.textContent.includes("Collecting") };
  });
  expect(reading.today && !reading.sources && reading.collecting, `while the sources were read the new brief showed with ${JSON.stringify(reading)}`);
  await fetch(new URL("/sources/release", url), { method: "POST" });
  expect(
    await page.evaluate(() => document.querySelector('[aria-label="The brief after"]')?.disabled === true),
    "the newest brief has a brief after it",
  );
  await tab("queued").click();
  await until((h) => [...document.querySelectorAll(".today .rows .row .headline")].some((e) => e.textContent.trim() === h), carried);
  await tab("brief").click();
  await settled();

  const title = () => page.evaluate(() => document.querySelector(".today .step-day .date")?.textContent);

  say("Work on the newest brief shows on it alone: the queued story drafted there, which stays in Queued, turns its ring and Queued's, the brief before, which holds the same story in Queued, shows no ring on any tab or row, not for one frame, and back on the newest they turn again");
  // Tim's report of 16 December 2026: the rings of the newest showed on
  // another day, and ran off there for a second or two.
  const queuedHere = await page.evaluate(() => Number(document.querySelector('.today [data-tab="queued"]')?.textContent.match(/\d+/)?.[0]));
  // The model held, so the story is drafted for as long as the walk
  // looks, and Write's call stays out until it is let go.
  await fetch(new URL("/model/hold", url), { method: "POST" });
  await open("queued");
  await page.keyboard.press("w");
  await until(() => !!document.querySelector('.today .tabs [data-tab="queued"] .mark.working'));
  // Every frame from here on: whether an earlier brief is shown, by the
  // arrow to the brief after it, since two briefs may share a date, and
  // how many marks run.
  await page.evaluate(() => {
    window.__marks = [];
    const look = () => {
      window.__marks.push({ earlier: document.querySelector('[aria-label="The brief after"]')?.disabled === false, working: document.querySelectorAll(".today .mark.working").length });
      window.__marking = requestAnimationFrame(look);
    };
    look();
  });
  await page.getByRole("button", { name: "The brief before" }).click();
  await until(() => window.__marks.filter((m) => m.earlier).length >= 3);
  await until((h) => [...document.querySelectorAll(".today .rows .row .headline")].some((e) => e.textContent.trim() === h), carried);
  await page.getByRole("button", { name: "The brief after" }).click();
  await until(() => document.querySelector('[aria-label="The brief after"]')?.disabled === true && !!document.querySelector('.today .tabs [data-tab="queued"] .mark.working'));
  const marks = await page.evaluate(() => {
    cancelAnimationFrame(window.__marking);
    return window.__marks;
  });
  const onEarlier = marks.filter((m) => m.earlier);
  const ran = onEarlier.filter((m) => m.working > 0);
  expect(onEarlier.length >= 3 && ran.length === 0, `the brief before showed marks running in ${ran.length} of ${onEarlier.length} frames: ${JSON.stringify(ran[0])}`);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  // Cmd+Z takes back the drafted story's place in Queued, as the walk found it.
  await undo();
  await queuedIs(queuedHere);
  // The pane stays on the story, which stayed in Queued, and is closed
  // here, so its carried note is logged on this brief while it is the
  // newest, not once the next brief opens.
  await press("Escape");
  await until(() => !document.querySelector(".pane .headline"));
  await tab("brief").click();
  await settled();
  // The briefs shown from here on, which the step of H and L counts.
  const shownFrom = await page.evaluate(() => window.__calls.length);
  const acted = (n) =>
    page.evaluate(
      (n) =>
        window.__calls
          .slice(n)
          .filter((c) => ["Accept", "Reject", "TakeIn", "Reopen", "Queue", "UndoAct", "Note", "NoteDone", "PickDraft", "Redraft"].includes(c.name))
          .map((c) => c.name),
      n,
    );

  say("A brief opened after it leaves it an earlier brief that never went out: the arrow left of the date shows it read only, Not sent");
  const unsentDate = await title();
  // With the subject typed into as it opens, issue 570: what was typed
  // stays with the brief it was typed on, and Return, pressed once the
  // next brief stands there, puts nothing of it on that one.
  await press("p");
  const subjectNow = () => page.getByLabel("Subject", { exact: true }).inputValue();
  await until(() => document.querySelector(".pane .subject input")?.value);
  await page.getByLabel("Subject", { exact: true }).click();
  await page.keyboard.press("End");
  const typedFrom = await page.evaluate(() => window.__calls.length);
  await page.keyboard.type(" of the day before");
  const typedSubject = await subjectNow();
  await until((n) => window.__calls.slice(n).some((c) => c.name === "Retitle"), typedFrom);
  await settled();
  // What is typed after that cannot be saved, and never will be once the
  // next brief is open, which is said rather than lost without a word.
  const refuse = (route) => (/\.Retitle$/.test(route.request().postDataJSON().name) ? route.fulfill({ status: 500, body: "no space left on device" }) : route.fallback());
  await page.route("**/call", refuse);
  await page.keyboard.type(", and more");
  await until(() => document.querySelector(".pane .subject .lost")?.textContent === "Not saved");
  await page.evaluate(() => fetch("/brief/new", { method: "POST" }));
  await toastSays("What you typed last into the subject was not kept, since the next brief had opened");
  await page.unroute("**/call", refuse);
  await until((d) => document.querySelector(".today .step-day .date")?.textContent !== d, unsentDate);
  const newestDate = await title();
  await until((s) => !document.querySelector(".pane .subject input")?.value.startsWith(s), typedSubject);
  await page.keyboard.press("Enter");
  await settled();
  const retitled = await page.evaluate((n) => window.__calls.slice(n).filter((c) => c.name === "Retitle").map((c) => c.args), typedFrom);
  expect(new Set(retitled.map((a) => a[0])).size === 1 && !(await subjectNow()).includes("of the day before"), `with the next brief open the subject reads ${await subjectNow()}, after ${JSON.stringify(retitled)}`);
  await press("p");

  say("Searches lists the search of a story two briefs hold once, and draws: in Tim's report of 22 December 2026 the page was empty, since a brief that never went out held the stories the next one took over");
  await page.locator('nav.pages button[aria-label="Searches"]').click();
  const searchTab = async (tab) => {
    await page.locator(`[aria-label="Searches"] .tabs [data-tab="${tab}"]`).click();
    await until((tab) => document.querySelector(`[aria-label="Searches"] .tabs [data-tab="${tab}"]`).classList.contains("on"), tab);
    return page.evaluate((tab) => Number(document.querySelector(`[aria-label="Searches"] .tabs [data-tab="${tab}"] .count`).textContent), tab);
  };
  await until(() => [...document.querySelectorAll('[aria-label="Searches"] .tabs .count')].some((c) => c.textContent.trim() !== "0"));
  const listed = [];
  for (const tab of ["next", "waiting", "asked", "paused"]) {
    const held = await searchTab(tab);
    const rows = await page.evaluate(() => [...document.querySelectorAll('[aria-label="Searches"] tbody tr')].map((r) => ['button[data-column="kind"]', ".words"].map((s) => r.querySelector(s).textContent.trim()).join(": ")));
    expect(rows.length === held, `the tab ${tab} counts ${held} and lists ${rows.length}`);
    listed.push(...rows);
  }
  expect(listed.length > 0 && !listed.some((l) => l.includes("Who runs it?")), `the searches for sources are ${listed.join(" | ")}`);
  expect(listed.every((l) => !/: $|“”/.test(l)), `a search says nothing of what it is about: ${listed.join(" | ")}`);
  expect(new Set(listed).size === listed.length, `Searches lists a search twice: ${listed.join(" | ")}`);

  say("The tab Questions says on four cards what searching the questions research left open brings and costs, as Tim picked on 24 December 2026: the last seven days first, and a click on the bar of a week shows that week on all four. Each bar says its number, and under the cards stand the questions and which were answered, as he asked the same day. The cards, the tab and the list always count the same, since three questions stood under 1 of 1 in his window. A question research answered from a page no search found says so: who got the $42 million of the brief of 26 December 2026 was answered and said Not found");
  const questionsHeld = await searchTab("questions");
  const cardsSay = () => page.$$eval('[aria-label="Open questions"] .stat', (all) => all.map((c) => [".value", ".sub"].map((s) => c.querySelector(s).textContent.trim())));
  const [answers, drafted, cost, each] = await cardsSay();
  const searchedNow = Number(answers[0].split(" of ")[1]);
  expect(searchedNow > 0 && answers[0] === `1 of ${searchedNow}` && answers[1] === "last 7 days" && drafted[0] === "1" && / cents$/.test(each[0]), `the last seven days say ${JSON.stringify([answers, drafted, cost, each])}`);
  expect(/ of \$\d+ this month$/.test(cost[1]), `the cost says ${cost[1]}, not the month and its share`);
  const barsOf = (n) => page.locator('[aria-label="Open questions"] .stat').nth(n).locator(".point");
  expect((await barsOf(2).count()) === 8, `${await barsOf(2).count()} weeks have a bar, want the eight kept`);
  expect((await barsOf(0).evaluateAll((all) => all.map((b) => b.textContent.trim()).join("|"))) === "||||||2|1", "the bars of the first card do not say their numbers");
  // The pointer on a bar shows its week on every card, and off it the week
  // picked again.
  await barsOf(0).nth(6).hover();
  await until(() => document.querySelector('[aria-label="Open questions"] .value').textContent.trim() === "2 of 4");
  await page.mouse.move(0, 0);
  await until((was) => document.querySelector('[aria-label="Open questions"] .value').textContent.trim() === was, answers[0]);
  const listedNow = () => page.$$eval('[aria-label="Searches"] tbody tr', (all) => all.map((r) => [...r.querySelectorAll("td")].map((c) => c.textContent.trim())));
  const questions = await listedNow();
  const saying = (words) => questions.filter((q) => q[4] === words).map((q) => q[0]);
  const stories = searchedNow / 2;
  expect(questionsHeld === searchedNow && questions.length === searchedNow && questions.every((q) => q[1] !== ""), `the tab counts ${questionsHeld}, and the questions searched say ${JSON.stringify(questions)}`);
  expect(saying("In a draft").join() === "Who runs it?" && saying("Not found").length === stories - 1 && saying("Found elsewhere").length === stories && saying("Found elsewhere").every((q) => q === "Who pays for it?"), `the questions searched say ${JSON.stringify(questions)}`);
  await barsOf(2).nth(6).click();
  await until(() => document.querySelector('[aria-label="Open questions"] .value').textContent.trim() === "2 of 4");
  const then = await cardsSay();
  expect(then.map((c) => c[0]).join("|") === "2 of 4|1|$0.03|1.4 cents" && then.every((c) => / to /.test(c[1])), `the week before says ${JSON.stringify(then)}`);
  const answersThen = (await listedNow()).map((q) => q[4]).sort().join("|");
  expect(answersThen === "Answered|In a draft|Not found|Not found", `under 2 of 4 the questions say ${answersThen}`);
  expect((await page.$$eval('[aria-label="Open questions"] .point.kept', (all) => all.length)) === 4, "the week picked is not marked on every card");
  await barsOf(0).last().click();
  await until((was) => document.querySelector('[aria-label="Open questions"] .value').textContent.trim() === was, answers[0]);

  say("A click on what became of a question shows the questions of every week it says so of, answer in the search, and a second click those of the week again, as Tim asked on 28 December 2026");
  const answersNow = () => page.$$eval('[aria-label="Searches"] tbody button[data-column="answer"]', (all) => all.map((b) => b.textContent.trim()));
  const inDraft = page.locator('[aria-label="Searches"] tbody button[data-column="answer"]', { hasText: "In a draft" }).first();
  await inDraft.click();
  const asksFor = page.getByLabel("Find or add a search");
  expect((await asksFor.inputValue()) === 'answer:"in a draft"', `the search says ${await asksFor.inputValue()}`);
  const inDrafts = await answersNow();
  expect(inDrafts.length === 2 && inDrafts.every((a) => a === "In a draft"), `asked for those in a draft the questions say ${inDrafts.join(", ")}`);
  await inDraft.click();
  await until((n) => document.querySelectorAll('[aria-label="Searches"] tbody tr').length === n, searchedNow);
  expect((await asksFor.inputValue()) === "", `the search still says ${await asksFor.inputValue()}`);

  say("A page that fails while it is drawn says so in its place, with Report and Try again, and the sidebar carries on, issue 446: Go is made to answer Searches with every search twice, what emptied the page in Tim's report");
  await page.locator('nav.pages button[aria-label="Today"]').click();
  await page.route("**/call", async (route) => {
    if (!route.request().postDataJSON().name.endsWith(".Searches")) return route.continue();
    const answer = await route.fetch();
    const all = await answer.json();
    await route.fulfill({ response: answer, json: { ...all, searches: [...all.searches, ...all.searches] } });
  });
  await page.locator('nav.pages button[aria-label="Searches"]').click();
  const failedPage = page.locator("main .empty", { hasText: "Could not draw Searches" });
  await failedPage.waitFor();
  await failedPage.getByRole("button", { name: "Report", exact: true }).click();
  await until(() => window.__calls.some((c) => c.name === "ReportAbout" && c.args[0].startsWith("Searches could not be drawn. ")));
  await until(() => window.__calls.some((c) => c.name === "Said" && JSON.stringify(c.args).includes("page: Searches could not be drawn: ")));
  // Another page opens as ever, and Searches fails again as it is opened.
  await page.locator('nav.pages button[aria-label="Tags"]').click();
  await page.locator('[aria-label="Tags"]').last().waitFor();
  expect((await failedPage.count()) === 0, "the page that failed still stands on the next page");
  await page.locator('nav.pages button[aria-label="Searches"]').click();
  await failedPage.waitFor();
  await page.unroute("**/call");
  await failedPage.getByRole("button", { name: "Try again", exact: true }).click();
  await until((n) => document.querySelectorAll('[aria-label="Searches"] tbody tr').length === n, searchedNow);
  expect((await failedPage.count()) === 0, "Try again drew the page under what said it failed");

  await page.locator('nav.pages button[aria-label="Today"]').click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);

  await page.getByRole("button", { name: "The brief before" }).click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  // Publish is in the head of the preview, and only there.
  await press("p");
  await until(() => [...document.querySelectorAll(".pane .head button")].some((b) => b.textContent.trim() === "Not sent" && b.disabled));
  expect(
    await page.evaluate(() => ![...document.querySelectorAll(".pane .head button")].some((b) => /^(Publish|Send a test)/.test(b.textContent.trim()))),
    "an earlier brief that never went out offers to be sent",
  );
  expect(
    await page.evaluate(() => !document.querySelector(".pane .head .flip")),
    "an earlier brief that never went out still has an icon to turn Publish over",
  );
  await press("p");

  say("An empty list of an earlier brief says only that it is empty, since no tab there takes a story, issue 503");
  const emptyLists = await page.evaluate(async () => {
    const said = {};
    for (const tab of document.querySelectorAll(".today .tabs [data-tab]")) {
      tab.click();
      await window.__settled();
      const empty = document.querySelector(".today .list .empty");
      if (empty) said[tab.dataset.tab] = empty.innerText.trim();
    }
    return said;
  });
  expect(
    JSON.stringify(emptyLists) === JSON.stringify({ brief: "No story in the brief", "left out": "Nothing rejected" }),
    `the empty lists of an earlier brief say ${JSON.stringify(emptyLists)}`,
  );

  let seen = await page.evaluate(() => window.__calls.length);
  // The collection found one story, which waits in Rejected: its tab is
  // the one with a story in it.
  await page.evaluate(() => [...document.querySelectorAll(".today .switch button")].find((t) => / [1-9]\d*$/.test(t.textContent.trim()))?.click());
  await until(() => document.querySelectorAll(".today .rows .row").length > 0);
  await page.locator(".today .rows .row").first().click();
  await until(() => !!document.querySelector(".pane .headline"));
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card, .pane textarea")].every((e) => e.closest("[inert]"))), "the pane of an earlier story takes a note");
  // The grip is hidden on a brief that is only read, never taken out:
  // its headlines start where they did while it took work.
  const earlierIndent = await indent();
  expect(earlierIndent === firstIndent, `headlines start ${earlierIndent} px in on an earlier brief and ${firstIndent} px on the newest`);
  for (const k of [" ", "x", "a", "v", "z"]) await press(k);
  let keys = await acted(seen);
  expect(keys.length === 0, `keys acted on an earlier brief: ${keys.join(", ")}`);
  await press("Escape");

  say("The arrow left again goes back to the brief that went out, read only");
  await page.getByRole("button", { name: "The brief before" }).click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, sentDate);
  await page.locator(".today .switch button").first().click();
  for (const h of headlines) {
    await until((h) => [...document.querySelectorAll(".today .rows .row .headline")].some((r) => r.textContent === h), h);
  }
  seen = await page.evaluate(() => window.__calls.length);
  await page.locator(".today .rows .row").first().click();
  await press("d");
  await press("x");
  keys = await acted(seen);
  expect(keys.length === 0, `keys acted on the brief that went out: ${keys.join(", ")}`);
  await press("Escape");

  say("The date opens the calendar, which offers exactly the days that have a brief, takes the keys pressed in it, and goes to the brief of the day picked");
  const days = await page.evaluate(() =>
    fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: "main.EtherTimes.Days", args: [] }) }).then((r) => r.json()),
  );
  expect(days.length === 3, `the calendar has ${days.length} briefs, not 3`);
  await page.locator(".today .step-day button.date").click();
  await until(() => document.querySelectorAll(".days [data-bits-day]").length > 0);
  const hangs = await page.evaluate(() => document.querySelector(".days").getBoundingClientRect().left - document.querySelector(".today .step-day").getBoundingClientRect().left);
  expect(Math.abs(hangs) <= 0.5, `the calendar hangs ${hangs} px off the left edge of the date and its arrows`);
  const offered = await page.evaluate(() =>
    [...document.querySelectorAll(".days [data-bits-day]:not([data-disabled]):not([data-outside-month])")].map((d) => d.getAttribute("data-value")),
  );
  const month = offered[0]?.slice(0, 7);
  const want = [...new Set(days.map((d) => d.date))].filter((d) => d.startsWith(month));
  expect(
    offered.length > 0 && offered.length === want.length && offered.every((d) => want.includes(d)),
    `the calendar offers ${offered.join(" ")}, not ${want.join(" ")}`,
  );
  // A key pressed on a day stays in the calendar, so X never rejects the
  // story open behind it, and Escape still closes it.
  await page.evaluate(() => {
    window.__keys = [];
    window.addEventListener("keydown", (e) => window.__keys.push(e.key));
  });
  await page.locator(".days [data-bits-day]:not([data-disabled])").first().focus();
  await page.keyboard.press("x");
  expect(await page.evaluate(() => window.__keys.length === 0), "a key pressed in the calendar reached Today behind it");
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".days"));
  expect(
    await page.evaluate(() => {
      const date = document.querySelector(".today .step-day button.date");
      return document.activeElement !== date && getComputedStyle(date).outlineStyle === "none";
    }),
    "the date wears a ring of focus once the calendar closed",
  );
  await page.locator(".today .step-day button.date").click();
  await until(() => document.querySelectorAll(".days [data-bits-day]").length > 0);
  const last = days.at(-1).date;
  if (!(await page.locator(`.days [data-bits-day][data-value="${last}"]:not([data-outside-month])`).count())) {
    await page.getByRole("button", { name: "The month after" }).click();
  }
  await page.locator(`.days [data-bits-day][data-value="${last}"]:not([data-outside-month])`).click();
  await until(() => !document.querySelector(".days"));
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  await until(() => document.querySelector('[aria-label="The brief after"]')?.disabled === true);

  say("After the arrow back, Today in the sidebar brings back the newest brief");
  await page.getByRole("button", { name: "The brief before" }).click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent !== d, newestDate);
  await page.locator("nav.pages button.nav").first().click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  await until(() => document.querySelector('[aria-label="The brief after"]')?.disabled === true);

  say("H and L step to the brief before and after, as the arrows do, and stop at the newest, and T goes back to the newest");
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  await press("l");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, sentDate);
  await press("t");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  seen = await page.evaluate(() => window.__calls.length);
  await press("l");
  expect(
    await page.evaluate((n) => !window.__calls.slice(n).some((c) => c.name === "ShowBrief"), seen),
    "L on the newest brief asked for a brief after it",
  );
  expect(
    await page.evaluate((n) => window.__calls.slice(n).filter((c) => c.name === "ShowBrief" && !c.failed).length === 10, shownFrom),
    "the arrows, the calendar, the keys and Today did not show the briefs",
  );

  say("Stepping between briefs keeps the view: the tab, a story open at its place in its list, and the preview");
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, sentDate);
  await page.locator(".today .switch button").first().click();
  await until(() => document.querySelectorAll(".today .rows .row").length > 1);
  await page.locator(".today .rows .row").nth(1).click();
  await until(() => !!document.querySelector(".pane .headline"));
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("l");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  expect(
    await page.evaluate(() => document.querySelector(".today .switch button")?.getAttribute("aria-pressed") === "true"),
    "another brief left the tab Brief",
  );
  const stepped = await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent));
  if (stepped.length) {
    const want = stepped[Math.min(1, stepped.length - 1)];
    await until((h) => document.querySelector(".pane .headline")?.textContent === h, want);
  } else {
    await until(() => !document.querySelector(".pane .headline"));
  }
  await press("p");
  await until(() => !!document.querySelector(".pane iframe.email"));
  expect(
    await page.evaluate(() => !document.querySelector(".pane .head .status")?.textContent.includes("Test of")),
    "the preview of a brief no test went from says a test was sent",
  );
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, sentDate);
  await mailShows((h) => document.body.textContent.includes(h), headlines[0]);

  say("The checks landing on the newest brief leave the email of the earlier brief shown in the preview");
  const shownEmail = await email();
  const told = await page.evaluate(() => window.__heard.preview ?? 0);
  await page.evaluate(() => fetch("/brief/checked", { method: "POST" }));
  await until((n) => (window.__heard.preview ?? 0) > n, told);
  await page.evaluate(() => window.__settled());
  expect((await email()) === shownEmail, "the preview of an earlier brief took the newest brief's email");
  await press("p");

  say("A note written on the newest brief, with H pressed at once, is logged on that brief, and the pane going after H logs nothing on the brief before");
  await press("t");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  // The newest brief has no story of the collection's, so the note is
  // on a story of Tim's own, which Cmd+N adds with the keyboard in its note.
  const notedFrom = await page.evaluate(() => window.__calls.length);
  await press("Meta+n");
  await until(() => document.activeElement?.matches(".pane textarea") && !document.activeElement.readOnly);
  await page.keyboard.type("We reported on this yesterday already.");
  await press("Escape");
  await press("h");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, unsentDate);
  await settled();
  const noted = await page.evaluate(
    (n) => window.__calls.slice(n).filter((c) => ["Note", "NoteDone", "LeaveStory"].includes(c.name)).map((c) => ({ name: c.name, brief: c.args[0], failed: c.failed ?? "" })),
    notedFrom,
  );
  expect(noted.some((c) => c.name === "NoteDone"), "the note was never logged");
  expect(noted.every((c) => !c.failed), `a note's call failed after H: ${JSON.stringify(noted)}`);
  expect(new Set(noted.map((c) => c.brief)).size === 1, `the note's calls named more than one brief: ${JSON.stringify(noted)}`);

  say("The list of what research did on another day keeps every row as high as any other and its times in their column, says each day once, and a story of an earlier brief it read is named by its brief and opens there. Under its first run the line goes on to the stories of earlier briefs this one continues, each with its day, its headline and the paper plane, down to the plus that connects one by hand, and the closed line says the last day, as Tim chose on 27 December 2026");
  await press("t");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await page.locator(".today .rows .row").first().click();
  await until(() => !!document.querySelector(".today .rows .row.open") && !!document.querySelector(".pane textarea"));
  const longAgo = await page.evaluate(() => document.querySelector(".today .rows .row.open").dataset.id);
  expect((await fetch(new URL(`/research/${longAgo}`, url), { method: "POST" })).ok, "the story could not be researched on the days before");
  await until(() => /^Research · 1 run · \d+ \w+ \d\d:\d\d · continues \d+ \w+$/.test(document.querySelector('.pane [aria-label="Research"] .said')?.textContent ?? ""));
  if (await page.locator('.pane [aria-label="Research"] button.head[aria-expanded="false"]').count()) await page.locator('.pane [aria-label="Research"] button.head').click();
  const older = await page.evaluate(() =>
    [...document.querySelectorAll('.pane [aria-label="Research"] .history .row')].map((r) => {
      const time = r.querySelector(".time");
      return { time: time.textContent, fits: time.scrollWidth <= time.clientWidth && time.getBoundingClientRect().height <= 24, high: r.getBoundingClientRect().height, words: r.querySelector(".words").textContent.trim(), plane: !!r.querySelector(".plane svg"), joined: !!r.querySelector(".down") };
    }),
  );
  expect(
    older.length === 5 &&
      older.every((r, i) => (i < 4 ? /^\d\d:\d\d$/ : /^\d+ \w+$/).test(r.time) && r.fits && r.high === 24 && r.plane === (i === 4) && r.joined) &&
      older[4].words.length > 0 &&
      /^Written$/.test(older[0].words) &&
      /^example\.org\/late · nothing new, \d+ \w+$/.test(older[1].words) &&
      /^Brief of \d+ \w+ · 2 facts$/.test(older[2].words) &&
      /^Research run 1 · \d+ \w+$/.test(older[3].words),
    `the list shows ${JSON.stringify(older)}`,
  );
  await page.locator('.pane [aria-label="Research"] .told .page').click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent !== d, newestDate);
  await until((h) => h.startsWith(document.querySelector(".pane .headline")?.textContent ?? "none"), older[4].words);
  await press("t");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d && !!document.querySelector('.pane [aria-label="Research"] .history .page'), newestDate);
  await page.locator('.pane [aria-label="Research"] .page', { hasText: "Brief of" }).click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent !== d, newestDate);
  await until(() => {
    const row = document.querySelector(".today .rows .row.open .headline")?.textContent;
    return !!row && document.querySelector(".pane .headline")?.textContent === row;
  });
  expect((await page.locator('.today .tabs [data-tab="brief"]').getAttribute("aria-pressed")) === "true", "the story of the earlier brief is not shown in its list, Brief");
  expect(!(await page.evaluate(() => window.__calls.some((c) => c.name === "OpenReadPage" && String(c.args.at(-1)).startsWith("brief:")))), "a story of an earlier brief was opened in the browser");

  say("Back, Escape and T bring back the story left for an earlier brief, in its list and its search and with what research did open, scrolled to where it was, as Tim asked on 27 December 2026, where T opened whichever story stood at the same place. The head of the pane says when that brief went out, the arrows keep the way back, and once back it is gone");
  await until(() => !!document.querySelector(".pane .head .back"));
  await page.locator(".pane .head .back").click();
  // A low window, so the pane scrolls, and a list lower than the one story
  // of this brief, so the list does too.
  const wide = page.viewportSize();
  await page.setViewportSize({ width: 1280, height: 420 });
  const low = await page.addStyleTag({ content: ".today .rows { flex: none; height: 40px; }" });
  const standing = () =>
    page.evaluate(() => ({
      date: document.querySelector(".today .step-day .date").textContent,
      story: document.querySelector(".today .rows .row.open")?.dataset.id,
      pane: document.querySelector(".pane .body").scrollTop,
      list: document.querySelector(".today .rows").scrollTop,
      log: document.querySelectorAll('.pane [aria-label="Research"] .history .row').length,
      back: !!document.querySelector(".pane .head .back"),
    }));
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d && !!document.querySelector('.pane [aria-label="Research"] .history .page'), newestDate);
  await page.evaluate(() => {
    const body = document.querySelector(".pane .body");
    body.scrollTop = body.scrollHeight;
    const list = document.querySelector(".today .rows");
    list.scrollTop = list.scrollHeight;
  });
  const leftAt = await standing();
  expect(leftAt.story === longAgo && leftAt.pane > 0 && leftAt.list > 0 && !leftAt.back, `Back came to ${JSON.stringify(leftAt)}, and the pane and the list have to scroll`);
  for (const way of ["Back", "Escape", "t", "h, then Back"]) {
    await page.locator('.pane [aria-label="Research"] .page', { hasText: "Brief of" }).click();
    await until(() => !!document.querySelector(".pane .head .back"));
    await settled();
    // Another story of that brief, or another day, is no way back.
    await press("j");
    if (way.startsWith("h") && (await page.locator('[aria-label="The brief before"]').isEnabled())) await press("h");
    if (way.endsWith("Back")) await page.locator(".pane .head .back").click();
    else await page.keyboard.press(way);
    await until((d) => document.querySelector(".today .step-day .date")?.textContent === d && !!document.querySelector('.pane [aria-label="Research"] .history .page'), newestDate);
    const at = await standing();
    expect(JSON.stringify(at) === JSON.stringify(leftAt), `${way} came back to ${JSON.stringify(at)}, left at ${JSON.stringify(leftAt)}`);
  }
  await low.evaluate((style) => style.remove());
  await page.setViewportSize(wide);

  say("The plus at the foot of what research did connects a story of another day: it says so only under the hand, its search opens over the middle of the pane, as wide as the buttons and the cards, finds a headline by pieces of its words, and takes every key, as Tim chose on 27 December 2026. Cmd+Z takes the connecting back and Cmd+Y does it again");
  const log = '.pane [aria-label="Research"]';
  const toldRows = () => page.evaluate((log) => [...document.querySelectorAll(`${log} .told .page`)].map((p) => p.textContent.trim()), log);
  const toldAre = (n) => until((q) => document.querySelectorAll(`${q.log} .told .page`).length === q.n, { log, n });
  const saysPlus = () => page.evaluate((log) => getComputedStyle(document.querySelector(`${log} .add .say`)).opacity === "1", log);
  const actsFrom = await page.evaluate(() => window.__calls.length);
  const ownDay = await toldRows();
  expect(ownDay.length === 1, `the story goes on from ${JSON.stringify(ownDay)}`);
  await page.mouse.move(5, 5);
  await until((log) => getComputedStyle(document.querySelector(`${log} .add .say`)).opacity === "0", log);
  await page.locator(`${log} .add`).hover();
  expect(await saysPlus(), "the plus does not say what it does under the hand");
  await page.locator(`${log} .add`).click();
  const search = page.getByRole("dialog", { name: "Connect a story" });
  await until(() => document.querySelectorAll(".connect .hit").length > 0 && document.activeElement?.closest(".connect"));
  const searchStands = await page.evaluate(() => {
    const box = (q) => document.querySelector(q).getBoundingClientRect();
    const [pane, head, cards, own] = [box(".pane"), box(".pane .head"), box(".pane .card"), box(".connect")];
    return { left: own.left - cards.left, right: pane.right - own.right - (own.left - pane.left), over: own.top - head.bottom - (pane.bottom - own.bottom) };
  });
  expect(Math.abs(searchStands.left) < 1 && Math.abs(searchStands.right) <= 1 && Math.abs(searchStands.over) <= 1, `the search stands ${JSON.stringify(searchStands)} from the middle of the pane and the edge of its cards`);
  await page.keyboard.type("x");
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".connect"));
  // Nothing wears the ring of focus after it, as the user asked on 28
  // December 2026, and Tab still shows it on what it goes to.
  expect(await page.evaluate(() => document.activeElement === document.body && !document.querySelector(":focus-visible")), "the search to connect left the keyboard on a button as it closed");
  await press("Tab");
  expect(await page.evaluate(() => document.activeElement !== document.body && document.activeElement.matches(":focus-visible")), "Tab shows no ring on what it goes to");
  await page.locator(`${log} .add`).click();
  await until(() => document.querySelectorAll(".connect .hit").length > 0 && document.activeElement?.closest(".connect"));
  await page.keyboard.type("rllp cuts fees");
  await until(() => document.querySelectorAll(".connect .hit").length === 1 && document.querySelectorAll(".connect .headline mark").length > 0);
  const found = await search.locator(".hit .headline").textContent();
  expect(found === "Rollup cuts fees after blob change", `pieces of its headline found ${found}`);
  await page.keyboard.press("Enter");
  await toldAre(2);
  expect((await toldRows()).includes(found), `the story connected is not in the line, ${JSON.stringify(await toldRows())}`);
  await undo();
  await toldAre(1);
  await redo();
  await toldAre(2);
  const connectActs = await page.evaluate((n) => window.__calls.slice(n).map((c) => c.name).filter((n) => ["Connect", "Disconnect", "Reject", "Accept", "UndoAct", "RedoAct"].includes(n)), actsFrom);
  expect(connectActs.join() === "Connect,UndoAct,RedoAct", `connecting a story made ${connectActs}`);

  say("The trash can on a day's row takes that story out of the running story, and its place offers it back");
  const mineIs = page.locator(`${log} .row.told`, { hasText: found });
  await page.mouse.move(5, 5);
  expect(!(await mineIs.getByRole("button", { name: "Remove" }).isVisible()), "the trash can shows with no hand on the row");
  const highAt = await page.evaluate((log) => document.querySelector(`${log} .history`).getBoundingClientRect().height, log);
  const takeOut = async (row) => {
    await row.hover();
    await row.getByRole("button", { name: "Remove" }).click();
    await until((log) => !!document.querySelector(`${log} .row.out .gone`), log);
  };
  await takeOut(mineIs);
  expect((await page.evaluate((log) => document.querySelector(`${log} .history`).getBoundingClientRect().height, log)) === highAt, "the list moved as a story was taken out");
  await page.locator(`${log} .row.out button`, { hasText: "Undo" }).click();
  await toldAre(2);
  expect(!(await page.locator(`${log} .row.out`).count()), "the row put back still says Removed");

  say("Every day of a running story shows the same: on the brief that went out the story says it goes on, and one connected there, on a page that takes nothing else, stands on this day too");
  await page.locator(`${log} .told .page`, { hasText: found }).click();
  await until((h) => !!document.querySelector(".pane .head .back") && document.querySelector(".today .rows .row.open .headline")?.textContent === h, found);
  await until((log) => /goes on \d+ \w+$/.test(document.querySelector(`${log} .said`)?.textContent ?? ""), log);
  if (await page.locator(`${log} button.head[aria-expanded="false"]`).count()) await page.locator(`${log} button.head`).click();
  // The other one of the same brief is no day before or after it.
  await toldAre(1);
  expect(!(await page.locator(`${log} .this`).count()), "a story with one other day offers to be taken out twice");
  expect(/not sent yet/.test(await page.locator(`${log} .told .words`).first().textContent()), "the story of the brief being made does not say it is not sent yet");
  expect(await page.evaluate((log) => document.querySelector(`${log} .history .row`).classList.contains("told"), log), "a later day does not stand on top");
  // Taken out from the day it went out on, and connected there again.
  await takeOut(page.locator(`${log} .row.told`).first());
  await page.locator(`${log} .add`).click();
  await until(() => document.querySelectorAll(".connect .hit").length === 1);
  await page.keyboard.press("Enter");
  await toldAre(1);
  await undo();
  await toldAre(0);
  await redo();
  await toldAre(1);
  await page.locator(".pane .head .back").click();
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  await toldAre(2);
  expect((await toldRows()).includes(found), "a story connected on another day is not in the line here");

  say("Take this story out, at the end of the plus's row and only under the hand, takes the story that is open out of the others at once, which is where a wrong one is met, and its place offers it back");
  await page.mouse.move(5, 5);
  const thisOut = page.locator(`${log} .this`);
  await until((log) => getComputedStyle(document.querySelector(`${log} .this`)).opacity === "0", log);
  await page.locator(`${log} .foot`).hover();
  await until((log) => getComputedStyle(document.querySelector(`${log} .this`)).opacity === "1", log);
  await thisOut.click();
  await until((log) => document.querySelector(`${log} .foot .gone .what`)?.textContent === "Taken out" && !/continues/.test(document.querySelector(`${log} .said`).textContent), log);
  await page.locator(`${log} .foot button`, { hasText: "Undo" }).click();
  await until((log) => /continues/.test(document.querySelector(`${log} .said`).textContent) && !document.querySelector(`${log} .foot .gone`), log);
  await toldAre(2);

  say("Somebody the last brief tagged cannot be tagged again yet: the @ list names them with why, where Tim found on 27 December 2026 only a link to paste, their handle typed is red, and a click on it says why beside the name in the same red, as Tim asked the day after");
  await press("t");
  await until((d) => document.querySelector(".today .step-day .date")?.textContent === d, newestDate);
  expect((await fetch(new URL("/brief/tagged/DefiLlama", url), { method: "POST" })).ok, "nobody could be tagged by the brief that went out");
  await page.locator('.today .tabs [data-tab="queued"]').click();
  const takenIn = await page.locator(".today .rows .row .headline").first().textContent();
  await page.locator(".today .rows .row").first().click();
  await until((h) => document.querySelector(".pane .headline")?.textContent === h, takenIn);
  // Taken into the brief it is researched and drafted by itself. The Tags
  // page reads the tags again, as Tim opened it.
  await press("a");
  await page.locator("nav button.nav", { hasText: "Tags" }).click();
  await until(() => !!document.querySelector('[aria-label="Tags"] tbody tr'));
  await page.locator("nav.pages button.nav").first().click();
  await page.locator('.today .tabs [data-tab="brief"]').click();
  await page.locator(".today .rows .row", { hasText: takenIn }).click();
  await until(() => !!document.querySelector(".pane .card.on .blurb"));
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" @defi");
  const resting = /DefiLlama\s*Not until \d+ \w+/;
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox] .said"));
  expect(resting.test(await page.locator(".pane .card.on .pop").textContent()), `the list says ${await page.locator(".pane .card.on .pop").textContent()}`);
  expect((await page.locator(".pane .card.on .pop [role=option]", { hasText: "DefiLlama" }).count()) === 0, "the list offers somebody the last brief tagged");
  const over = await page.locator(".pane .card.on .pop .said .why").evaluate((el) => el.getBoundingClientRect().right - el.closest(".pop").getBoundingClientRect().right);
  expect(over < 0, `why runs ${over} px out of the list`);
  await page.keyboard.type("Llama");
  await until(() => [...(CSS.highlights.get("tag-out") ?? [])].map((r) => r.toString()).join() === "@defiLlama");
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".pane .pop"));
  const redAt = await page.evaluate(() => {
    const r = [...CSS.highlights.get("tag-out")][0].getClientRects()[0];
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  });
  await page.mouse.click(redAt.x, redAt.y);
  await until(() => !!document.querySelector(".pane .card.on .pop[role=menu]"));
  expect(resting.test(await page.locator(".pane .card.on .pop").textContent()), `the menu of the red tag says ${await page.locator(".pane .card.on .pop").textContent()}`);
  const beside = await page.locator(".pane .card.on .pop .head").evaluate((el) => {
    const [who, why] = [el.querySelector(".who"), el.querySelector(".why")].map((s) => s.getBoundingClientRect());
    return { gap: why.left - who.right, level: why.top === who.top, colour: getComputedStyle(el.querySelector(".why")).color, red: getComputedStyle(document.querySelector(".pane .card.on .blurb"), "::highlight(tag-out)").color };
  });
  expect(beside.gap === 8 && beside.level && beside.colour === beside.red, `why stands ${JSON.stringify(beside)} from the name`);
  await page.keyboard.press("Escape");
  await settled();

  say("Publish goes from Sending to Sent only once the email and every post are out, its line filled to the end, its strokes ran off and the line went, as the user asked on 30 December 2026");
  await undo();
  await page.evaluate(() => fetch("/x/connect", { method: "POST", body: "0" }).then(() => fetch("/x/hold", { method: "POST" })));
  await press("Escape");
  await press("p");
  await page.evaluate(() => fetch("/brief/checked", { method: "POST" }));
  await page.locator(".pane .head .flip").click();
  await wordIs("Publish");
  await until(() => document.querySelector(".pane .head .split > button")?.disabled === false);
  await publish.click();
  await wordIs("Undo");
  await settled();
  await page.evaluate(() => window.__hold("Publish"));
  await passes(5);
  await wordIs("Sending");
  await page.evaluate(() => window.__release("Publish"));
  // The email is out and no post is, so the line is filled in part.
  await until(() => document.querySelector(".pane .head .split .done")?.offsetWidth > 0);
  const sentHeard = await lineEnds(page, ".pane .head .split");
  await page.evaluate(() => fetch("/x/release", { method: "POST" }));
  await wordIs("Sent");
  const sentEnds = await sentHeard();
  expect(sentEnds === "whole, fades, Sent", `the line of Sending and the button went ${sentEnds || "nowhere"}`);

  // The one Publish refused on purpose, for the brief that changed, is
  // the walk's own doing, and so is the thread on X opened with no
  // browser to open it in.
  const failed = await page.evaluate(() =>
    window.__calls
      .filter(
        (c) =>
          c.failed &&
          !["Updates", "Chrome"].includes(c.name) &&
          !(c.name === "Publish" && c.failed.includes("changed since you pressed Publish")) &&
          !c.failed.includes("no space left on device") &&
          !(["OpenThread", "OpenBriefLink"].includes(c.name) && c.failed === "there is no app to open it from"),
      )
      .map((c) => `${c.name}: ${c.failed}`),
  );
  expect(failed.length === 0, `calls failed: ${failed.join("; ")}`);
  expect(errors.length === 0, `the page threw: ${errors.join("; ")}`);
  console.log("walk: done");
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  const shown = await page
    .evaluate(() => ({
      bar: document.querySelector(".today .bar")?.textContent.replace(/\s+/g, " ").trim() ?? null,
      pane: document.querySelector(".pane")?.textContent.replace(/\s+/g, " ").trim().slice(0, 400) ?? null,
      calls: window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`),
    }))
    .catch((e) => String(e));
  console.error(`walk: the page showed ${JSON.stringify(shown)}`);
  // The email's frame, whose words and place the page itself does not have.
  const frame = page.frames().find((f) => f !== page.mainFrame());
  const inFrame = await frame
    ?.evaluate(() => ({ fields: document.querySelectorAll("[data-field]").length, tall: document.documentElement.scrollHeight, room: innerHeight, scrolled: scrollY, opened: document.documentElement.dataset.top }))
    .catch((e) => String(e));
  console.error(`walk: the email's frame showed ${JSON.stringify(inFrame ?? null)}`);
  if (errors.length > 0) console.error(`walk: the page threw: ${errors.join("; ")}`);
  const shot = join(tmpdir(), "brief-walk-failed.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
