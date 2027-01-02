// The walk of Today against the real Go side, through the bridge in
// cmd/ethertimes-app/bridge_test.go: a collection, then every key of the
// spec's Keys on Today, the drafts' 1 to 9, E and W among them, and every act
// taken back and done again with Undo and Redo of the Edit menu, which are
// Cmd+Z and Cmd+Y, checked by what the page shows after each. See The walks in docs/TESTING.md.
//
//   node preview/walks/today.mjs http://127.0.0.1:PORT
//
// It waits only on what the page shows, never on the clock: each step
// says what it expects and waits for the page to show it.
import { tmpdir } from "node:os";
import { join } from "node:path";
import { iconStands, launch, lineEnds, menuPress } from "../walk-browser.mjs";

const url = process.argv[2];
if (!url) throw new Error("the walk needs the bridge's address");
// WALKEXECUTABLE names a browser of another Playwright build, like the
// one a cloud session comes with.
const browser = await launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
const errors = [];
page.on("pageerror", (e) => errors.push(String(e)));
let step = "opening";
const say = (what) => {
  step = what;
  console.log(`walk: ${what}`);
};

// What Today shows: the headlines of the list under the tab chosen, the
// story open in the pane, how many each tab counts, and how far the calls
// are answered.
const shownRows = () => page.evaluate(() => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent));
const until = (fn, arg) => page.waitForFunction(fn, arg);
const settled = () => page.evaluate(() => window.__settled());
// The rows of a table that show a button, one for each, by where they stand.
const buttonsOn = (name) =>
  page.$$eval(`[aria-label="${name}"] tbody tr`, (rows) => rows.flatMap((r, i) => [...r.querySelectorAll(".act button")].filter((b) => getComputedStyle(b).visibility === "visible").map(() => i)));
const noButtons = (name) => until((name) => [...document.querySelectorAll(`[aria-label="${name}"] tbody .act button`)].every((b) => getComputedStyle(b).visibility === "hidden"), name);
const open = () => page.evaluate(() => document.querySelector(".pane .headline")?.textContent ?? null);
const openIs = (headline) => until((h) => document.querySelector(".pane .headline")?.textContent === h, headline);
const onTab = (name) => until((name) => document.querySelector(`.today .tabs [data-tab="${name}"]`)?.getAttribute("aria-pressed") === "true", name);
async function tab(name) {
  await page.locator(`.today .tabs [data-tab="${name}"]`).click();
  await onTab(name);
}
const listIs = (order) =>
  until((order) => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent).join("|") === order.join("|"), order);
async function briefIs(order) {
  await onTab("brief");
  await listIs(order);
}
const countIs = (name, n) => until(([name, n]) => Number(document.querySelector(`.today .tabs [data-tab="${name}"] .count`)?.textContent) === n, [name, n]);
async function press(key) {
  await page.keyboard.press(key);
  await settled();
}
const undo = () => menuPress(page, "undo").then(settled);
const redo = () => menuPress(page, "redo").then(settled);
const menu = async (what) => {
  await page.evaluate((what) => fetch(`/menu/${what}`, { method: "POST" }), what);
};

// Presses the button of a run, Collect on Today or Find on
// Sources, and says what it showed in the frame of the press, before the
// Go side said anything: its words, and whether its rule drew what is
// done, which lies along the button's foot from its left edge, rather
// than strokes waiting. A run starts with its share known, so strokes
// there waited for nothing and never left, found by Tim on 14 December
// 2026. And which pages pulse in the sidebar in that frame. Pressed
// twice, it is double-clicked: the second click of the pair comes as the
// browser sends it, with its detail 2, and must not stop the run the
// first started, issue 227.
const pressRun = (name, twice = false) =>
  page.evaluate(async ([name, twice]) => {
    const button = [...document.querySelectorAll('main button')].find((b) => b.textContent.trim() === name);
    button.click();
    if (twice) {
      button.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 2 }));
      button.dispatchEvent(new MouseEvent("dblclick", { bubbles: true, cancelable: true, detail: 2 }));
    }
    await new Promise((done) => queueMicrotask(done));
    const frame = button.querySelector(".rule-frame");
    const pulse = (page) => !!document.querySelector(`aside [aria-label="${page}"] .dot.busy`);
    return { words: button.textContent.trim(), waiting: !!frame?.querySelector(".ahead"), done: !!frame?.querySelector(".done"), sources: pulse("Sources"), today: pulse("Today") };
  }, [name, twice]);

// Collect is in the head of Today's list, as Tim chose on 16 December
// 2026: the walk goes there through the sidebar and double-clicks it, as
// a hand may, with what the press showed.
async function collect() {
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.locator(".today .bar").getByRole("button", { name: "Collect", exact: true }).waitFor();
  return pressRun("Collect", true);
}

function expect(ok, what) {
  if (!ok) throw new Error(what);
}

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
  // The page says that Today is there, which times the start and has the
  // models loaded, see lib/opening.ts.
  await until(() => window.__calls.filter((c) => c.name === "Opened" && !c.failed).length === 1);

  say("The sidebar opens with the button that keeps it open alone at its head, and the app's name left to the Mac's menu bar");
  await page.mouse.move(4, 120);
  await until(() => document.querySelector("aside")?.classList.contains("open"));
  const head = await page.evaluate(() => {
    const head = document.querySelector("aside .head");
    return { children: head.children.length, words: head.textContent.trim(), headings: document.querySelectorAll("aside h1, aside h2, aside h3").length };
  });
  expect(head.children === 1 && head.words === "" && head.headings === 0, `the sidebar's head holds ${JSON.stringify(head)}`);
  await page.mouse.move(700, 300);

  say("The search on Sources shows the keyboard in it with one frame, the field's own, and no ring inside");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.mouse.move(700, 300);
  say("In a window 390 px wide, the numbers on Sources stack rather than breaking a number over lines");
  await page.locator(".stats .stat").first().waitFor();
  await page.setViewportSize({ width: 390, height: 800 });
  await settled();
  const broken = await page.evaluate(() =>
    [...document.querySelectorAll(".stats .value")]
      .filter((v) => v.getBoundingClientRect().height > 1.5 * parseFloat(getComputedStyle(v).lineHeight))
      .map((v) => v.textContent),
  );
  expect(broken.length === 0, `numbers broken over lines at 390 wide: ${broken.join(", ")}`);
  await page.setViewportSize({ width: 1280, height: 800 });
  await settled();
  await page.getByLabel("Search sources").focus();
  const rings = await page.evaluate(() => {
    const input = document.querySelector('[aria-label="Search sources"]');
    return { input: getComputedStyle(input).boxShadow, outline: getComputedStyle(input).outlineStyle, frame: getComputedStyle(input.closest("label")).boxShadow };
  });
  expect(rings.input === "none" && rings.outline === "none" && rings.frame !== "none", `the search shows ${JSON.stringify(rings)}`);

  say("The slash puts the keyboard in the search on Sources, Escape empties it, and the next Escape lets go of it");
  const search = page.getByLabel("Search sources");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Search sources");
  await page.keyboard.press("/");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Search sources");
  await search.fill("feed");
  await search.selectText();
  expect(
    await page.evaluate(() => getComputedStyle(document.querySelector('[aria-label="Search sources"]')).boxShadow === "none"),
    "the search shows a ring inside while its words are selected",
  );
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Search sources" && document.activeElement.value === ""),
    "the first Escape did not empty the search and keep the keyboard in it",
  );
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") !== "Search sources"),
    "the second Escape did not let go of the search",
  );

  say("What Enter cannot add says why at the field and keeps the keyboard in it, so Escape empties it and takes the why away at once, as Tim found on 17 December 2026");
  await page.keyboard.press("/");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Search sources");
  await search.fill("words alone");
  await page.keyboard.press("Enter");
  await until(() => !!document.querySelector('[aria-label="Sources"] .field .problem'));
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Search sources"),
    `the keyboard left the search when Enter could not add, it is in ${await page.evaluate(() => document.activeElement?.outerHTML.slice(0, 80))}`,
  );
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => {
      const input = document.querySelector('[aria-label="Search sources"]');
      return document.activeElement === input && input.value === "" && !document.querySelector('[aria-label="Sources"] .field .problem');
    }),
    "one Escape did not empty the search and take the why away",
  );
  await page.keyboard.press("Escape");

  say("A source's name on Sources is typed over where it stands, and emptied it is its link again. A click with Cmd opens its page in the browser, as Tim chose on 24 December 2026");
  const sourceName = page.locator('[aria-label="Sources"] td.name input').first();
  const sourceLink = await sourceName.inputValue();
  expect(sourceLink.includes("example.org"), `the first source is named ${sourceLink}`);
  await sourceName.click();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("A walked source");
  await press("Enter");
  const renamed = page.getByLabel("Name of A walked source", { exact: true });
  await renamed.waitFor();
  expect(!(await page.evaluate(() => window.__calls.some((c) => c.name === "OpenSource"))), "a click on a source's name opened its page");
  await page.keyboard.down("Meta");
  await renamed.click();
  await page.keyboard.up("Meta");
  await until(() => window.__calls.some((c) => c.name === "OpenSource"));
  await renamed.fill("");
  await press("Enter");
  await page.getByLabel(`Name of ${sourceLink}`, { exact: true }).waitFor();

  say("Collect, on Today, double-clicked, starts the run and the second click does not stop it, issue 227. It says Collecting with what is done on its rule from its left edge, then Judging while the stories are judged, and Today pulses in the sidebar from the press on and Sources only once Find follows, and neither once all ended. In the open sidebar a ring at the end of Today's row takes the place of the dot, and a click on it opens what runs there, with how to stop it, and never leaves the page, as Tim asked on 29 December 2026. It reads the source, and the stories are grouped and judged, every one in Rejected, the judge's best first, and none in the brief");
  // The model held, so the run waits in the work on the stories, where
  // Today still pulses alone.
  await fetch(new URL("/model/hold-all", url), { method: "POST" });
  const collected = await collect();
  expect(collected.words === "Collecting" && collected.done && !collected.waiting, `pressed, Collect showed ${JSON.stringify(collected)}`);
  expect(collected.today && !collected.sources, `pressed, Collect left the sidebar's pulse on ${JSON.stringify(collected)}`);
  const pulsingIs = (today) =>
    until((today) => {
      const on = (p) => !!document.querySelector(`aside [aria-label="${p}"] .dot.busy`);
      return on("Today") === today && !on("Sources");
    }, today);
  await pulsingIs(true);
  // Held in judging, Collect says the step in a word, with no count, as
  // Tim chose on 17 December 2026.
  await until(() => document.querySelector(".today .bar .acts button")?.textContent.trim() === "Judging");
  const ring = page.getByRole("button", { name: "Today, at work", exact: true });
  expect(!(await ring.isVisible()), "the ring stands on the rail, where the dot is");
  await page.mouse.move(4, 120);
  await ring.waitFor();
  expect(!(await page.locator('aside [aria-label="Today"] .dot').isVisible()), "the open sidebar shows the dot and the ring");
  await ring.click();
  const panel = page.getByLabel("What Today works on", { exact: true });
  await panel.getByText("Judging", { exact: true }).waitFor();
  await panel.getByRole("button", { name: "Stop", exact: true }).waitFor();
  // Over the panel the pointer has left the sidebar, which stays for it.
  await page.mouse.move(400, 300);
  expect(await ring.isVisible(), "the sidebar closed under its panel");
  // Escape closes the panel and the sidebar at once, with no move of the
  // pointer, as the user asked on 30 December 2026.
  const barOpen = () => page.locator("aside").evaluate((a) => a.classList.contains("open"));
  await page.keyboard.press("Escape");
  await panel.waitFor({ state: "detached" });
  await ring.waitFor({ state: "hidden" });
  expect(!(await barOpen()), "the sidebar stayed open after Escape closed its panel");
  // A second click on the ring closes the panel alone, since the pointer is
  // on the sidebar.
  await page.mouse.move(4, 120);
  await ring.click();
  await panel.waitFor();
  await ring.click();
  await panel.waitFor({ state: "detached" });
  expect(await barOpen(), "the sidebar closed under the pointer as its panel did");
  // A row of the panel goes to its page, and closes it.
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.mouse.move(4, 120);
  await ring.click();
  // The row is lit under the pointer as one, with no box round its words,
  // which the user found on 29 December 2026.
  const doing = panel.getByRole("button", { name: /^Judging/ });
  await doing.hover();
  const lit = await doing.evaluate((b) => [b, b.closest("li")].map((e) => getComputedStyle(e).backgroundColor));
  expect(lit[0] === "rgba(0, 0, 0, 0)" && lit[1] !== lit[0], `under the pointer the words and their row are drawn on ${lit}`);
  await panel.getByText("Judging", { exact: true }).click();
  await panel.waitFor({ state: "detached" });
  await page.locator(".today .bar .acts").waitFor();
  await page.mouse.move(700, 300);
  await ring.waitFor({ state: "hidden" });
  // The run over, its rule fills, its strokes run off and its line fades, and
  // only then the button says Collect, as Tim asked on 31 December 2026.
  const collectWent = await lineEnds(page, ".today .bar .acts button");
  await fetch(new URL("/model/release", url), { method: "POST" });
  await pulsingIs(false);
  await until(() => document.querySelector(".today .bar .acts button")?.textContent.trim() === "Collect");
  expect(/(^|, )whole, fades, Collect$/.test(await collectWent()), `the line of Collect and the button went ${await collectWent()}`);
  await countIs("left out", 6);
  await countIs("brief", 0);
  await countIs("queued", 0);
  await tab("left out");
  const judged = await shownRows();
  expect(
    judged.length === 6 && judged.slice(3, 5).every((h) => h.startsWith("Close call")) && judged[5].startsWith("Validator"),
    `Rejected reads ${judged}`,
  );

  say("A takes the three best into the brief, one after another, and each is drafted once it is in");
  for (const h of judged.slice(0, 3)) {
    await page.locator(".today .rows .row", { hasText: h }).click();
    await openIs(h);
    await press("a");
  }
  await countIs("brief", 3);
  await countIs("left out", 3);
  await press("Escape");
  await until(() => !document.querySelector(".pane .headline"));
  await tab("brief");
  // The stories taken in are drafted after the act. Their rows show no
  // number, no section and no reading time, and the ring of a tinted
  // disc until they are done.
  await until(() => document.querySelectorAll('.today .rows .row[data-drafted="true"]').length === 3);
  const first = await shownRows();
  expect(first.length === 3, `the brief has ${first}`);
  expect(
    await page.evaluate(() => document.querySelectorAll(".today .rows .row .mark .wash").length === 3 && !document.querySelector(".today .rows .num, .today .rows .secs")),
    "the rows of the brief show more than a tinted disc each",
  );

  say("With no story open the list stands in the middle, and fills its side when one opens, its head level with the story's");
  const lane = () => page.evaluate(() => {
    const r = document.querySelector(".today .rows .lane").getBoundingClientRect();
    const l = document.querySelector(".today .list").getBoundingClientRect();
    return { left: Math.round(r.left - l.left), right: Math.round(l.right - r.right), width: Math.round(r.width) };
  });
  const middle = await lane();
  expect(Math.abs(middle.left - middle.right) <= 1 && middle.left > 0, `the list stands at ${JSON.stringify(middle)}`);

  say("J opens the first story, J the next, K the one before");
  await press("j");
  await openIs(first[0]);
  const side = await lane();
  expect(side.left === 0 && side.right === 0, `beside the story the list stands at ${JSON.stringify(side)}`);
  const heads = await page.evaluate(() => [".today .list .bar", ".pane .head"].map((s) => Math.round(document.querySelector(s).getBoundingClientRect().bottom)));
  expect(heads[0] === heads[1], `the head of the list ends at ${heads[0]} px and the story's at ${heads[1]} px`);

  say("The tabs are buttons like Collect, as tall as it and the source pills, level with the pills, with Collect's words");
  // In a padded well they were 22 px high with smaller words, and Tim
  // found them small beside the buttons. He picked three buttons, issue 95.
  const sizes = await page.evaluate(() => {
    const box = (e) => e.getBoundingClientRect();
    const collect = document.querySelector(".today .acts button");
    const pill = document.querySelector(".pane .pill");
    return {
      tabs: [...document.querySelectorAll(".today .switch button")].map((b) => ({
        top: box(b).top,
        height: box(b).height,
        size: getComputedStyle(b).fontSize,
        // The face of a tab at rest, not the chosen one or one under the
        // pointer.
        face: b.classList.contains("on") || b.matches(":hover") ? null : getComputedStyle(b).backgroundColor,
      })),
      collect: { height: box(collect).height, size: getComputedStyle(collect).fontSize, face: getComputedStyle(collect).backgroundColor },
      pill: { top: box(pill).top, height: box(pill).height },
    };
  });
  expect(
    sizes.tabs.length === 3 && sizes.tabs.every((t) => t.height === sizes.collect.height && t.height === sizes.pill.height && t.top === sizes.pill.top && t.size === sizes.collect.size) &&
      sizes.tabs.some((t) => t.face !== null) &&
      sizes.tabs.every((t) => t.face === null || t.face === sizes.collect.face),
    `the tabs are ${JSON.stringify(sizes.tabs)}, Collect ${JSON.stringify(sizes.collect)} and a pill ${JSON.stringify(sizes.pill)}`,
  );

  say("J and K change the pane from one story whole to the next in one frame, never its title alone with nothing under it");
  // Every frame from a key on, what the pane draws: its cards, its line
  // of sources, a headline of its own, which only a story drawn from its
  // row alone shows among drafted stories, the buttons in its head, and
  // whether it shows the preview. Tim saw that title flash for a frame,
  // 13 December 2026.
  await page.evaluate(() => {
    window.__pane = () => {
      const p = document.querySelector(".pane");
      return {
        preview: p?.getAttribute("aria-label") === "Preview",
        cards: p?.querySelectorAll(".card").length ?? 0,
        sources: !!p?.querySelector(".sources"),
        title: p?.querySelector("h2.headline")?.textContent ?? null,
        headline: p?.querySelector(".card.on .headline")?.textContent ?? null,
        buttons: p ? [...p.querySelectorAll(".head button:not(.close, .flip)")].map((b) => b.textContent.trim()).join() : null,
      };
    };
  });
  const watch = () =>
    page.evaluate(() => {
      window.__frames = [window.__pane()];
      const tick = () => {
        window.__frames.push(window.__pane());
        window.__framing = requestAnimationFrame(tick);
      };
      window.__framing = requestAnimationFrame(tick);
    });
  const watched = async () => {
    await settled();
    return page.evaluate(() => (cancelAnimationFrame(window.__framing), window.__frames));
  };
  // The story asked for is held on its way for a few frames of the page,
  // as long as a read may take on a busy Mac, and then let go.
  const held = async (act) => {
    await page.evaluate(() => window.__hold("Story"));
    // The Story the act asks for, never one asked before it that still
    // stands last in the calls.
    const before = await page.evaluate(() => window.__calls.length);
    await act();
    await until((n) => window.__calls.slice(n).some((c) => c.name === "Story"), before);
    await until((n) => window.__frames.length >= n, (await page.evaluate(() => window.__frames.length)) + 5);
    await page.evaluate(() => window.__release("Story"));
  };
  const cardOn = (not) =>
    until((not) => {
      const h = document.querySelector(".pane .card.on .headline")?.textContent;
      return h && h !== not ? h : null;
    }, not).then((h) => h.jsonValue());
  const firstCard = await cardOn(null);
  await page.keyboard.press("j");
  await openIs(first[1]);
  const secondCard = await cardOn(firstCard);
  await press("k");
  await cardOn(secondCard);
  for (const [key, headline] of [["j", secondCard], ["k", firstCard]]) {
    await watch();
    await held(() => page.keyboard.press(key));
    await until((h) => window.__frames.at(-1).headline === h, headline);
    const seen = await watched();
    const torn = seen.filter((f) => f.cards === 0 || !f.sources || f.title !== null);
    expect(torn.length === 0, `after ${key.toUpperCase()} the pane drew ${JSON.stringify(torn[0])} in ${torn.length} of ${seen.length} frames`);
    const went = [...new Set(seen.map((f) => f.headline))];
    expect(went.length === 2, `after ${key.toUpperCase()} the pane showed ${JSON.stringify(went)}`);
  }

  say("J from the preview gives way to the next story whole, never to the story shown before the preview");
  await press("p");
  await until(() => window.__pane().preview);
  await watch();
  await held(() => page.keyboard.press("j"));
  await until((h) => !window.__frames.at(-1).preview && window.__frames.at(-1).headline === h, secondCard);
  const fromPreview = (await watched()).filter((f) => !f.preview && f.headline !== secondCard);
  expect(fromPreview.length === 0, `after J from the preview the pane drew ${JSON.stringify(fromPreview[0])} in ${fromPreview.length} frames`);
  await press("k");
  await openIs(first[0]);

  say("A headline too long for the list stays on one line and fades at its end, so every row is one height, and no row has a grip");
  // A copy of the first row with a headline longer than any list is
  // wide, put second and drawn by the same rules, on Brief with the piece
  // of card it stands on, measured beside the row that was second, and
  // taken away again.
  const long = await page.evaluate(() => {
    const [row, second] = document.querySelectorAll(".today .rows .row");
    const holder = row.closest(".piece") ?? row;
    const piece = holder.cloneNode(true);
    const copy = piece.classList.contains("row") ? piece : piece.querySelector(".row");
    copy.querySelector(".headline").textContent = "A headline far longer than the list beside the story is wide, ".repeat(3);
    holder.after(piece);
    const h = copy.querySelector(".headline");
    const seen = {
      high: Math.round(copy.getBoundingClientRect().height),
      other: Math.round(second.getBoundingClientRect().height),
      // Where the words start, which lands on a whole pixel.
      top: h.getBoundingClientRect().top - copy.getBoundingClientRect().top,
      lines: Math.round(h.getBoundingClientRect().height / parseFloat(getComputedStyle(h).lineHeight)),
      cut: h.scrollWidth > h.clientWidth,
      fades: getComputedStyle(h).maskImage.includes("gradient"),
      grips: document.querySelectorAll(".today .rows .handle").length,
    };
    piece.remove();
    return seen;
  });
  expect(long.lines === 1 && long.cut && long.fades && long.high === long.other && Number.isInteger(long.top) && long.grips === 0, `the long row stands as ${JSON.stringify(long)}`);
  await press("j");
  await openIs(first[1]);
  await press("k");
  await openIs(first[0]);

  say("The story open stands apart from the rest, the line under it gives way, and the row under the pointer has no dark line over it");
  const tone = await page.evaluate(() => {
    const open = document.querySelector(".today .rows .row.open");
    const other = document.querySelector(".today .rows .row:not(.open)");
    return { open: getComputedStyle(open).backgroundColor, other: getComputedStyle(other).backgroundColor, on: !!document.querySelector(".today .rows .row.on") };
  });
  expect(tone.open !== tone.other && !tone.on, `the open row is ${tone.open} beside ${tone.other}`);
  const gives = await page.evaluate(() => {
    const rows = [...document.querySelectorAll(".today .rows .row")];
    // On Brief the line over a row is the top edge of the piece of card
    // it stands on, see .piece in Today.svelte.
    const next = rows[rows.findIndex((r) => r.classList.contains("open")) + 1];
    return next && getComputedStyle(next.closest(".piece") ?? next).borderTopColor;
  });
  expect(gives === "rgba(0, 0, 0, 0)", `the line under the open row is ${gives}`);
  const last = page.locator(".today .rows .row").last();
  const look = () => last.evaluate((r) => ({ line: getComputedStyle(r).borderTopColor, fill: getComputedStyle(r).backgroundColor }));
  await page.mouse.move(4, 4);
  const rest = await look();
  await last.hover();
  const hover = await look();
  expect(!(await last.evaluate((r) => r.classList.contains("open"))) && hover.line === rest.line && hover.fill !== rest.fill, `the row under the pointer went from ${JSON.stringify(rest)} to ${JSON.stringify(hover)}`);

  say("While the list is scrolled under the tabs it fades out under them over as much room as stands over them, with no line, and the fade goes once the list is back at its top");
  await page.setViewportSize({ width: 1280, height: 320 });
  await page.evaluate(() => document.querySelector(".today .rows").scrollTo(0, 24));
  await until(() => document.querySelector(".today .tabs.under"));
  const fade = await page.evaluate(() => {
    const tabs = document.querySelector(".today .tabs");
    const after = getComputedStyle(tabs, "::after");
    return {
      line: getComputedStyle(tabs).boxShadow,
      high: after.height,
      // As tall as the room over the tabs, from the foot of the buttons.
      pad: `${Math.round(document.querySelector(".today .tabs .lane").getBoundingClientRect().top - document.querySelector(".today .bar .preview").getBoundingClientRect().bottom)}px`,
      fades: after.backgroundImage.includes("gradient"),
    };
  });
  expect(fade.line === "none" && fade.fades && fade.high === fade.pad, `under the tabs ${JSON.stringify(fade)}`);
  await page.evaluate(() => document.querySelector(".today .rows").scrollTo(0, 0));
  await until(() => !document.querySelector(".today .tabs.under"));
  await page.setViewportSize({ width: 1280, height: 800 });

  say("Shift J moves the story down, Cmd+Z takes it back, Cmd+Y does it again, and Z alone does nothing, with Shift neither, as Tim asked on 31 December 2026");
  await press("Shift+J");
  await briefIs([first[1], first[0], first[2]]);
  const stepsAsked = () => page.evaluate(() => window.__calls.filter((c) => ["UndoAct", "RedoAct"].includes(c.name)).length);
  const stepsBefore = await stepsAsked();
  await press("z");
  await press("Shift+Z");
  expect((await stepsAsked()) === stepsBefore, "Z alone took back an act or did one again");
  await undo();
  await briefIs(first);
  await redo();
  await briefIs([first[1], first[0], first[2]]);
  await undo();
  await briefIs(first);

  say("Shift K on the first story takes it round to the foot of the brief, and Shift J brings it back to the top");
  await press("Shift+K");
  await briefIs([first[1], first[2], first[0]]);
  await press("Shift+J");
  await briefIs(first);

  say("K on the first story goes round to the last, and J from there back to the first");
  await press("k");
  await openIs(first[2]);
  await press("j");
  await openIs(first[0]);

  say("Shift K moves the second story up, and Undo in the Edit menu takes it back");
  await press("j");
  await openIs(first[1]);
  await press("Shift+K");
  await briefIs([first[1], first[0], first[2]]);
  await menu("undo");
  await briefIs(first);
  await menu("redo");
  await briefIs([first[1], first[0], first[2]]);
  await menu("undo");
  await briefIs(first);

  say("X rejects the story: it goes at once to the top of Rejected, no card in its place, and Cmd+Z brings it back");
  await press("k");
  await openIs(first[0]);
  await press("x");
  await countIs("brief", 2);
  await countIs("left out", 4);
  expect(await page.evaluate(() => !document.querySelector(".today .gone")), "a card stands where the rejected story was");
  await openIs(first[1]);
  await tab("left out");
  await until((h) => document.querySelector(".today .rows .row .headline")?.textContent === h, first[0]);
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .words")].every((w) => w.children.length === 1)),
    "a row says more than its headline",
  );
  await tab("brief");
  await undo();
  await countIs("brief", 3);
  await countIs("left out", 3);
  await redo();
  await countIs("brief", 2);
  await undo();
  await briefIs(first);

  say("Rejected is in the order of the judge's scores, the close calls on top and the story scored lowest at the foot, and Done on a story there leaves it in Rejected with its check, on top, as no story there is done, as Tim chose on 19 December 2026");
  await tab("left out");
  const left = await shownRows();
  expect(left.length === 3 && left[0].startsWith("Close call") && left[1].startsWith("Close call") && left[2].startsWith("Validator"), `Rejected reads ${left}`);
  const doneRows = () => page.evaluate(() => [...document.querySelectorAll(".today .rows .row")].filter((r) => r.querySelector(".mark.done")).map((r) => r.querySelector(".headline")?.textContent));
  await page.locator(".today .row", { hasText: left[2] }).click();
  await openIs(left[2]);
  await page.locator(".pane .head button", { hasText: "Done" }).click();
  await listIs([left[2], left[0], left[1]]);
  await until(() => document.querySelectorAll(".today .rows .row .mark.done").length === 1 && !!document.querySelector(".today .rows .row .mark")?.classList.contains("done"));
  await countIs("brief", 3);
  await countIs("left out", 3);
  // J goes on from where the story stood, the foot of the list, to the
  // nearest still there, not to the story under it now.
  await press("j");
  await openIs(left[1]);
  await page.locator(".today .row", { hasText: left[0] }).click();
  await openIs(left[0]);
  await press("d");
  await listIs([left[2], left[0], left[1]]);
  expect((await doneRows()).length === 2, `the stories done are ${await doneRows()}`);
  await undo();

  say("D on a story done takes its Done back, and it stays where it is, not done, and Cmd+Z gives each back");
  await page.locator(".today .row", { hasText: left[2] }).click();
  await openIs(left[2]);
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await press("d");
  await until(() => document.querySelectorAll(".today .rows .row .mark.done").length === 0);
  await listIs([left[2], left[0], left[1]]);
  await countIs("brief", 3);
  await countIs("left out", 3);
  await undo();
  await until(() => document.querySelectorAll(".today .rows .row .mark.done").length === 1);
  await undo();
  await listIs(left);
  await until(() => document.querySelectorAll(".today .rows .row .mark.done").length === 0);

  say("A pulls a rejected story in, not done, Brief's tab shows the ring while the story is drafted, and Cmd+Z takes it back");
  await tab("left out");
  await page.locator(".today .row", { hasText: "Validator" }).click();
  await openIs("Validator count passes a new high");
  // The ring on Brief's tab, seen as it turns, since the stand-in drafts
  // in a moment. The drafting of the step before may still be settling
  // on it.
  await until(() => !document.querySelector('.today .tabs [data-tab="brief"] .mark.working'));
  await page.evaluate(() => {
    const brief = document.querySelector('.today .tabs [data-tab="brief"]');
    window.__tabRule = !!brief.querySelector(".mark.working");
    window.__tabbing = new MutationObserver(() => {
      if (brief.querySelector(".mark.working")) window.__tabRule = true;
    });
    window.__tabbing.observe(brief, { subtree: true, childList: true, attributes: true });
  });
  await press("a");
  await countIs("brief", 4);
  await countIs("left out", 2);
  await until(() => window.__tabRule);
  await page.evaluate(() => window.__tabbing.disconnect());
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "false");
  await undo();
  await countIs("left out", 3);
  await countIs("brief", 3);

  say("The pane's head reads Queue, Reject, Research, Write, Done from its left edge, where the text under it starts, with no line of what the model made of the story, and Reject and Done stay pressed and are pressed again to take them back");
  await tab("brief");
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  const named = await page.evaluate(() => [...document.querySelectorAll(".pane .head button:not(.close, .flip)")].map((b) => b.textContent.trim()));
  expect(named.join() === "Queue,Reject,Research,Write,Done", `the pane's head reads ${named}`);
  const paneHead = await page.evaluate(() => {
    const words = document.querySelector(".pane .head").textContent.replace(/\s+/g, " ").trim();
    const first = document.querySelector(".pane .head button").getBoundingClientRect().left;
    const text = document.querySelector(".pane .body").getBoundingClientRect().left + parseFloat(getComputedStyle(document.querySelector(".pane .body")).paddingLeft);
    return { words, first: Math.round(first), text: Math.round(text) };
  });
  expect(paneHead.words === "Queue Reject Research Write Done", `the pane's head says ${paneHead.words}`);
  expect(paneHead.first === paneHead.text, `the pane's first button starts at ${paneHead.first}, the text under it at ${paneHead.text}`);
  await page.locator(".pane .head button", { hasText: "Done" }).click();
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await page.locator(".pane .head button", { hasText: "Done" }).click();
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "false");

  say("A headline, a blurb and a note are checked for spelling as they are typed, and the search is not");
  const checked = await page.evaluate(() => [...document.querySelectorAll("input, textarea, [contenteditable]")].filter((f) => f.spellcheck).map((f) => f.getAttribute("aria-label")));
  expect(checked.join() === "Headline,Blurb,Note", `checked for spelling are ${checked}`);

  say("D toggles Done as the button does, also right after a click on it, and the space bar does nothing at all, as Tim asked on 23 December 2026");
  const beforeSpace = await page.evaluate(() => window.__calls.length);
  await press("Space");
  await settled();
  const bySpace = await page.evaluate((n) => window.__calls.slice(n).map((c) => c.name).filter((n) => !["Said", "Acted"].includes(n)), beforeSpace);
  expect(bySpace.length === 0, `the space bar asked the Go side for ${bySpace}`);
  // It scrolls the list by a screen where nothing stops it, so what stops
  // it is what is checked: the scroll comes frames later.
  await page.evaluate(() => window.addEventListener("keydown", (e) => (window.__stopped = e.defaultPrevented), { once: true }));
  await press("Space");
  expect(await page.evaluate(() => window.__stopped === true), "the space bar is left to scroll the list");
  await press("d");
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await until((h) => [...document.querySelectorAll(".today .rows .row")].some((r) => r.textContent.includes(h) && r.querySelector(".mark.done")), first[2]);
  await press("d");
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "false");
  await page.locator(".pane .head button", { hasText: "Reject" }).click();
  await countIs("brief", 2);
  await undo();
  await countIs("brief", 3);
  // Done put it on top of the brief, with no story done, and Cmd+Z takes
  // back the two Dones and the two clicks, the first Done last.
  for (let i = 0; i < 4; i++) await undo();
  await briefIs(first);

  say("Done is Tim's own mark and goes wherever the story goes: done and queued, it keeps its check in Queued, A takes it back into the brief with its check, and D in Queued takes the check off and leaves it there, which Cmd+Z gives back");
  const doneIs = (n) => until((n) => document.querySelectorAll(".today .rows .row .mark.done").length === n, n);
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("d");
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await press("q");
  await countIs("queued", 1);
  await tab("queued");
  await listIs([first[2]]);
  await doneIs(1);
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await press("a");
  await countIs("brief", 3);
  await tab("brief");
  await until((h) => [...document.querySelectorAll(".today .rows .row")].some((r) => r.textContent.includes(h) && r.querySelector(".mark.done")), first[2]);
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("q");
  await countIs("queued", 1);
  await tab("queued");
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("d");
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "false");
  await doneIs(0);
  await countIs("queued", 1);
  await undo();
  await doneIs(1);
  await countIs("queued", 1);
  // Cmd+Z takes back the queue, the take in, the queue and the Done.
  for (let i = 0; i < 4; i++) await undo();
  await tab("brief");
  await briefIs(first);
  await doneIs(0);

  say("Q queues the story open for the next brief, the pane goes on to the next story as X does, in Queued its Queue stays pressed, Q again leaves it in Rejected, and Cmd+Z and Cmd+Y take each back");
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("q");
  await countIs("brief", 2);
  await countIs("queued", 1);
  await tab("queued");
  await listIs([first[2]]);
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await until(() => document.querySelector(".pane .head button")?.getAttribute("aria-pressed") === "true");
  await press("q");
  await countIs("queued", 0);
  await countIs("brief", 2);
  await until(() => document.querySelector(".pane .head button")?.getAttribute("aria-pressed") === "false");
  await undo();
  await countIs("queued", 1);
  await undo();
  await countIs("queued", 0);
  await redo();
  await countIs("queued", 1);
  await undo();
  await tab("brief");
  await briefIs(first);

  say("The Queue button queues as Q does, and Cmd+Z takes it back");
  await page.locator(".today .row", { hasText: first[1] }).click();
  await openIs(first[1]);
  await page.locator(".pane .head button", { hasText: "Queue" }).click();
  await countIs("queued", 1);
  await countIs("brief", 2);
  await undo();
  await briefIs(first);

  say("The app's log tells it all: the button and the key by the act and the story, a tab by its name, what was answered, the story and the page it then shows, never a word of a story and never a press with no name");
  await tab("queued");
  await tab("brief");
  await press("Escape");
  await until(() => {
    const said = window.__calls.filter((c) => c.name === "Said").flatMap((c) => c.args[0].map((l) => l.text));
    return ["shows: page today", "shows: tab queued", "shows: tab brief"].every((l) => said.includes(l)) && said.some((l) => /^shows: story \S+$/.test(l)) && said.some((l) => /^answered: Queue story \S+$/.test(l));
  });
  const log = await page.evaluate(() => ({
    acts: window.__calls.filter((c) => c.name === "Acted").map((c) => c.args[0].what),
    said: window.__calls.filter((c) => c.name === "Said").flatMap((c) => c.args[0].map((l) => l.text)),
    story: [...document.querySelectorAll(".today .rows .row")].map((r) => r.dataset.id),
  }));
  const ofIt = `of story ${log.story[1]}`;
  for (const act of [`pressed button "Queue" ${ofIt}`, `pressed button.item "Row" ${ofIt}`]) {
    expect(log.acts.includes(act), `no line of the log says ${act}, but ${log.acts.slice(-12).join(" | ")}`);
  }
  expect(log.acts.some((a) => a.startsWith("q, Queue of story ")), `a key's line leaves out its act: ${log.acts.filter((a) => a.startsWith("q"))}`);
  // The menu takes Cmd+Z before the page hears a key, so the answer says it.
  expect(log.said.includes("answered: UndoAct"), `no line of the log says an act was undone: ${log.said.filter((l) => l.startsWith("answered: ")).slice(-8).join(" | ")}`);
  expect(log.acts.some((a) => a.startsWith('pressed button "Queued"')), "the tab pressed has no name");
  const nameless = log.acts.filter((a) => a.startsWith("pressed ") && !a.includes('"'));
  expect(nameless.length === 0, `presses with no name: ${nameless}`);
  const leaks = [...log.acts, ...log.said].filter((l) => first.some((headline) => l.includes(headline)));
  expect(leaks.length === 0, `the log holds a headline: ${leaks}`);
  await tab("brief");

  say("A story of the brief is dragged above another, and Cmd+Z puts it back");
  const rows = page.locator(".today .rows .row");
  const from = await rows.nth(2).boundingBox();
  const to = await rows.nth(0).boundingBox();
  await page.mouse.move(from.x + 200, from.y + from.height / 2);
  await page.mouse.down();
  for (let y = from.y + from.height / 2; y > to.y + 4; y -= 8) await page.mouse.move(from.x + 200, y);
  const lifted = await page.evaluate(() => {
    const float = document.querySelector(".today .rows .float");
    const held = document.querySelector(".today .rows .row.held");
    return {
      float: float?.textContent.trim(),
      shadow: float && getComputedStyle(float).boxShadow !== "none",
      tint: held && getComputedStyle(held).backgroundColor,
      hidden: held && getComputedStyle(held.querySelector(".words")).visibility,
      ghost: !!document.querySelector(".today .ghost"),
    };
  });
  expect(lifted.float === first[2] && lifted.shadow && lifted.tint !== "rgba(0, 0, 0, 0)" && lifted.hidden === "hidden" && !lifted.ghost, `the story held stands as ${JSON.stringify(lifted)}`);
  await page.mouse.up();
  await settled();
  await briefIs([first[2], first[0], first[1]]);
  await undo();
  await briefIs(first);

  say("Queued is sorted by a drag too, and Cmd+Z puts it back");
  for (const h of [first[0], first[1]]) {
    await page.locator(".today .row", { hasText: h }).click();
    await openIs(h);
    await press("q");
  }
  await countIs("queued", 2);
  await tab("queued");
  const open2 = await shownRows();
  const lower = await rows.nth(1).boundingBox();
  const upper = await rows.nth(0).boundingBox();
  await page.mouse.move(lower.x + 200, lower.y + lower.height / 2);
  await page.mouse.down();
  for (let y = lower.y + lower.height / 2; y > upper.y + 4; y -= 8) await page.mouse.move(lower.x + 200, y);
  await page.mouse.up();
  await settled();
  await listIs([open2[1], open2[0]]);
  await undo();
  await listIs(open2);

  say("Shift J and Shift K sort Queued as they sort the brief, round from either end, and Cmd+Z takes each step back (#92)");
  await page.locator(".today .row", { hasText: open2[0] }).click();
  await openIs(open2[0]);
  await press("Shift+J");
  await listIs([open2[1], open2[0]]);
  await undo();
  await listIs(open2);
  await press("Shift+K");
  await listIs([open2[1], open2[0]]);
  await undo();
  await listIs(open2);
  await undo();
  await undo();
  await countIs("queued", 0);
  await tab("brief");
  await briefIs(first);

  say("Rejected keeps the order of the scores: a story dragged there stays where it was and asks nothing");
  await tab("left out");
  const scored = await shownRows();
  const placed = await page.evaluate(() => window.__calls.filter((c) => c.name === "Place").length);
  const below = await rows.nth(1).boundingBox();
  const above = await rows.nth(0).boundingBox();
  await page.mouse.move(below.x + 200, below.y + below.height / 2);
  await page.mouse.down();
  for (let y = below.y + below.height / 2; y > above.y + 4; y -= 8) await page.mouse.move(below.x + 200, y);
  await page.mouse.up();
  await settled();
  await listIs(scored);
  expect((await page.evaluate(() => window.__calls.filter((c) => c.name === "Place").length)) === placed, "a drag in Rejected asked to place the story");
  await tab("brief");

  say("A story dragged onto a tab moves to the top of that list, whatever its score, as Tim asked on 17 December 2026: Queued, then Rejected, then back to Brief");
  async function dropOn(headline, name) {
    const box = await page.locator(".today .rows .row", { hasText: headline }).boundingBox();
    const target = await page.locator(`.today .tabs [data-tab="${name}"]`).boundingBox();
    await page.mouse.move(box.x + 200, box.y + box.height / 2);
    await page.mouse.down();
    const steps = 12;
    for (let i = 1; i <= steps; i++) {
      const x = box.x + 200 + ((target.x + target.width / 2 - box.x - 200) * i) / steps;
      const y = box.y + box.height / 2 + ((target.y + target.height / 2 - box.y - box.height / 2) * i) / steps;
      await page.mouse.move(x, y);
    }
    await until((name) => document.querySelector(`.today .tabs [data-tab="${name}"]`)?.classList.contains("over"), name);
    expect(await page.evaluate(() => !!document.querySelector(".today .ghost")), "no story follows the pointer to the tab");
    await page.mouse.up();
    await settled();
  }
  // first[0] waits in Queued first, so the story dropped there has one
  // to come in over.
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  await press("q");
  await press("Escape");
  await dropOn(first[1], "queued");
  await countIs("brief", 1);
  await countIs("queued", 2);
  await tab("queued");
  await listIs([first[1], first[0]]);
  await dropOn(first[1], "left out");
  await countIs("queued", 1);
  await countIs("left out", 4);
  await tab("left out");
  expect((await shownRows())[0] === first[1], `Rejected reads ${await shownRows()}, want the story dropped there on top`);
  // What comes into the brief goes under the stories done, which stay on
  // top, as Tim asked on 21 December 2026.
  await tab("brief");
  await page.locator(".today .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("d");
  await until(() => document.querySelectorAll(".today .rows .row .mark.done").length === 1);
  await press("Escape");
  await tab("left out");
  await dropOn(first[1], "brief");
  await countIs("brief", 2);
  await countIs("left out", 3);
  await tab("brief");
  await briefIs([first[2], first[1]]);
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".today .rows .row .mark")].map((m) => m.classList.contains("done")).join() === "true,false"),
    "a story dropped on Brief is done, want it in the brief, not done, under the one that is",
  );
  await tab("left out");
  for (let i = 0; i < 5; i++) await undo();
  await countIs("queued", 0);
  await countIs("left out", 3);
  await tab("brief");
  await briefIs(first);

  say("The slash puts the keyboard in the search, which narrows the list, every tab counts what it holds of it, and Escape empties it");
  const word = first[0].split(" ")[0];
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("/");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Search the stories");
  await page.keyboard.type(word.toLowerCase());
  await until((h) => [...document.querySelectorAll(".today .rows .row .headline")].every((r) => r.textContent.includes(h)), word);
  const narrowed = await page.evaluate(() => Number(document.querySelector('.today .tabs [data-tab="brief"] .count').textContent));
  expect(narrowed >= 1 && narrowed < 3, `the brief counts ${narrowed} of "${word}"`);
  await page.keyboard.press("Escape");
  await countIs("brief", 3);
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Search the stories");
  await briefIs(first);

  say("While the search holds words a cross at its end clears it, and the keyboard stays where it was, in the search or out of it");
  const cross = ".today .bar .search .clear";
  const searchHasKeys = () => page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Search the stories");
  expect(!(await page.evaluate((c) => !!document.querySelector(c), cross)), "the empty search shows a cross");
  // Typing in the search, the cross clears it and the keyboard stays in it.
  await press("/");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Search the stories");
  await page.keyboard.type(word.toLowerCase());
  await until((c) => !!document.querySelector(c), cross);
  await page.locator(cross).click();
  await countIs("brief", 3);
  expect((await page.locator('[aria-label="Search the stories"]').inputValue()) === "", "the cross left words in the search");
  expect(await searchHasKeys(), "the cross took the keyboard out of the search it was typing in");
  await until((c) => !document.querySelector(c), cross);
  // With the keyboard elsewhere, the cross clears it and the keyboard stays out.
  await page.keyboard.type(word.toLowerCase());
  await until((n) => Number(document.querySelector('.today .tabs [data-tab="brief"] .count').textContent) === n, narrowed);
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Search the stories");
  const keysBefore = await page.evaluate(() => document.activeElement?.tagName);
  await page.locator(cross).click();
  await countIs("brief", 3);
  await briefIs(first);
  expect((await page.locator('[aria-label="Search the stories"]').inputValue()) === "", "the cross left words in the search");
  const keysAfter = await page.evaluate(() => document.activeElement?.tagName);
  expect(keysAfter === keysBefore && !(await searchHasKeys()), `the cross moved the keyboard from ${keysBefore} to ${keysAfter}`);
  await until((c) => !document.querySelector(c), cross);

  say("Beside an open story the search, while it has the keyboard, grows over Collect and Preview to the end of the row, its frame with it, and the buttons never move, and narrows again when it lets go, as Tim asked on 16 December 2026. Publish is not in the bar");
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  // Where the search's frame ends against the end of the row, where the
  // buttons stand, and whether they are there to be pressed.
  const reach = () =>
    page.evaluate(() => {
      const lane = document.querySelector(".today .bar .lane");
      const end = lane.getBoundingClientRect().right - parseFloat(getComputedStyle(lane).paddingRight);
      const acts = document.querySelector(".today .bar .acts");
      const r = acts.getBoundingClientRect();
      return {
        short: Math.round(end - document.querySelector(".today .bar .search").getBoundingClientRect().right),
        acts: getComputedStyle(acts).visibility,
        at: [Math.round(r.left), Math.round(r.width)],
      };
    });
  const narrow = await reach();
  expect(narrow.short > 0 && narrow.acts === "visible", `at rest the search stands ${JSON.stringify(narrow)}`);
  expect(!(await page.evaluate(() => !!document.querySelector(".today .bar .split"))), "Publish is still in the bar over the list");
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  // Every frame while the search grows and narrows: the buttons' place,
  // which must never change, and the search's right edge, which only
  // moves one way at a time.
  await page.evaluate(() => {
    const frames = (window.__grow = []);
    const tick = () => {
      const a = document.querySelector(".today .bar .acts").getBoundingClientRect();
      frames.push({ acts: [Math.round(a.left), Math.round(a.width)], right: Math.round(document.querySelector(".today .bar .search").getBoundingClientRect().right) });
      if (window.__grow === frames) requestAnimationFrame(tick);
    };
    tick();
  });
  await press("/");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Search the stories");
  await until(() => getComputedStyle(document.querySelector(".today .bar .acts")).visibility === "hidden");
  const over = await reach();
  expect(over.short === 0, `with the keyboard in it the search stands ${JSON.stringify(over)}`);
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Search the stories");
  await until((short) => {
    const lane = document.querySelector(".today .bar .lane");
    const end = lane.getBoundingClientRect().right - parseFloat(getComputedStyle(lane).paddingRight);
    return Math.round(end - document.querySelector(".today .bar .search").getBoundingClientRect().right) === short;
  }, narrow.short);
  const frames = await page.evaluate(() => {
    const f = window.__grow;
    window.__grow = null;
    return f;
  });
  const moved = frames.filter((f) => f.acts[0] !== narrow.at[0] || f.acts[1] !== narrow.at[1]);
  expect(moved.length === 0, `the buttons moved while the search grew and narrowed: ${JSON.stringify(moved.slice(0, 3))}, at rest ${JSON.stringify(narrow.at)}`);
  const back = await reach();
  expect(back.short === narrow.short && back.acts === "visible" && back.at.join() === narrow.at.join(), `the search let go and stands ${JSON.stringify(back)}`);

  say("The sources are pills, the main one first, a click opens one, a drag to the front makes another the main one, and Cmd+Z takes it back");
  const devnet = first.find((h) => h.startsWith("Devnet"));
  await page.locator(".today .row", { hasText: devnet }).click();
  await openIs(devnet);
  const pillsNow = () => page.evaluate(() => [...document.querySelectorAll(".pane .sources .pill")].map((p) => ({ item: p.dataset.item, main: p.classList.contains("main") })));
  // The devnet has eight reports, one in the bridge's titles and seven
  // more that link to it, see walkItems.
  const pillsAll = 8;
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
  const [pillWas, pillOther] = await pillsNow();
  expect(pillWas.main && !pillOther.main, "the first pill is not the only one filled");
  // A press that does not move opens the source.
  await page.locator(".pane .sources .pill").nth(1).click();
  await until(() => window.__calls.some((c) => c.name === "OpenItem" && c.args?.[1] === 1));
  // The pill held moves in steps onto the main one: a copy follows the
  // hand, the pill stays in its place, and the front opens a place for
  // it once the hand is over the main pill, before the let go.
  const pillBox = (n) => page.locator(".pane .sources .pill").nth(n).boundingBox();
  const pillHeld = await pillBox(1);
  const pillOnto = await pillBox(0);
  await page.mouse.move(pillHeld.x + pillHeld.width / 2, pillHeld.y + pillHeld.height / 2);
  await page.mouse.down();
  const pillSteps = [];
  for (let i = 1; i <= 8; i++) {
    const x = pillHeld.x + pillHeld.width / 2 + ((pillOnto.x + 6 - (pillHeld.x + pillHeld.width / 2)) * i) / 8;
    const y = pillOnto.y + pillOnto.height / 2;
    await page.mouse.move(x, y);
    pillSteps.push(
      await page.evaluate(
        ([x, y]) => {
          const box = document.querySelector(".lifted")?.getBoundingClientRect();
          return { under: !!box && box.left <= x && x <= box.right && box.top <= y && y <= box.bottom, room: !!document.querySelector(".pane .sources .room") };
        },
        [x, y],
      ),
    );
  }
  expect(pillSteps.every((f) => f.under), "the copy of the pill held was not under the hand all the way");
  expect(pillSteps.at(-1).room, "the front opened no place for the pill held over the main one");
  await page.mouse.up();
  await settled();
  await until(() => window.__calls.some((c) => c.name === "SetMain"));
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillOther.item);
  expect(await page.evaluate(() => !document.querySelector(".lifted")), "the copy of the pill stayed after the let go");
  await undo();
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillWas.item);
  // Home on a pill makes it the main one from the keyboard.
  await page.locator(".pane .sources .pill").nth(1).focus();
  await press("Home");
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillOther.item);
  await undo();
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillWas.item);

  say("A source dragged out of the line becomes a story of its own in Rejected, the copy that follows the hand saying New story, and Cmd+Z puts it back, as Delete on the pill does, which leaves the keyboard on the pills");
  const rejectedCount = () => page.evaluate(() => Number(document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent));
  const rejectedWas = await rejectedCount();
  const outOf = await pillBox(1);
  await page.mouse.move(outOf.x + outOf.width / 2, outOf.y + outOf.height / 2);
  await page.mouse.down();
  for (let i = 1; i <= 8; i++) await page.mouse.move(outOf.x + outOf.width / 2, outOf.y + outOf.height / 2 + (i * outOf.height) / 2);
  const saysOut = await page.evaluate(() => document.querySelector(".lifted")?.textContent ?? "");
  expect(saysOut.startsWith("New story"), `the copy of the pill dragged out says "${saysOut}"`);
  await page.mouse.up();
  await settled();
  await until(() => window.__calls.some((c) => c.name === "Split"));
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n - 1, pillsAll);
  await countIs("left out", rejectedWas + 1);
  await openIs(devnet);
  await undo();
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
  await countIs("left out", rejectedWas);
  await page.locator(".pane .sources .pill").nth(1).focus();
  await press("Delete");
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n - 1, pillsAll);
  await until(() => document.activeElement?.matches(".pane .sources .pill"));
  await countIs("left out", rejectedWas + 1);
  await undo();
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
  await countIs("left out", rejectedWas);

  say("Any source let go of over a tab goes to that list, on top under the stories done, the main one too, whose place the next one takes: the tab lights up, the copy says the source alone, and the front opens no place for it there, as the user found it did on 29 December 2026. Cmd+Z puts it back as the main one, and Delete takes the main one out as well");
  const listOver = (list) => page.locator(`.today .tabs [data-tab="${list}"]`);
  for (const [n, list, state] of [[0, "left out", "over Rejected"], [1, "left out", "over Rejected"], [0, "queued", "over Queued"]]) {
    const was = { count: Number(await listOver(list).locator(".count").textContent()), pills: await pillsNow() };
    const from = await pillBox(n);
    const tabBox = await listOver(list).boundingBox();
    const [x, y] = [from.x + from.width / 2, from.y + from.height / 2];
    const [tx, ty] = [tabBox.x + tabBox.width / 2, tabBox.y + tabBox.height / 2];
    await page.mouse.move(x, y);
    await page.mouse.down();
    for (let i = 1; i <= 8; i++) await page.mouse.move(x + ((tx - x) * i) / 8, y + ((ty - y) * i) / 8);
    const over = await page.evaluate(
      (list) => ({ says: document.querySelector(".lifted")?.textContent ?? "", room: !!document.querySelector(".pane .sources .room"), lit: [...document.querySelectorAll(".today .tabs .over")].map((t) => t.dataset.tab).join() === list }),
      list,
    );
    expect(over.lit && !over.room && over.says !== "" && !over.says.startsWith("New story"), `source ${n + 1} held ${state} shows ${JSON.stringify(over)}`);
    await page.mouse.up();
    await settled();
    const gone = was.pills[n].item;
    await until(([item, n]) => document.querySelectorAll(".pane .sources .pill").length === n && !document.querySelector(`.pane .sources .pill[data-item="${item}"]`), [gone, pillsAll - 1]);
    expect((await pillsNow())[0].main && (await pillsNow())[0].item === was.pills[n === 0 ? 1 : 0].item, `source ${n + 1} gone, another than the next leads`);
    expect(await page.evaluate(() => !document.querySelector(".today .tabs .over, .lifted")), "the tab is lit, or the source still held, after the let go");
    await countIs(list, was.count + 1);
    await tab(list);
    const top = await page.evaluate(() => [...document.querySelectorAll(".today .rows .row")].find((r) => !r.querySelector(".mark.done"))?.dataset.id);
    const fresh = await page.evaluate(() => window.__calls.findLast((c) => c.name === "Split")?.args);
    expect(top && fresh[2] === list, `the source went ${fresh}`);
    await page.locator(`.today .rows .row[data-id="${top}"] .headline`).click();
    await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, gone);
    await tab("brief");
    await page.locator(".today .row", { hasText: devnet }).click();
    // The two may read alike, and go by their sources.
    await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll - 1);
    await undo();
    await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
    expect((await pillsNow()).map((p) => p.item).join() === was.pills.map((p) => p.item).join(), "Cmd+Z did not put the source back where it was");
    await countIs(list, was.count);
  }
  await page.locator(".pane .sources .pill.main").focus();
  await press("Delete");
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillOther.item);
  await undo();
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillWas.item);

  say("Escape calls off the drag of a source and of a story, as it does a sentence's, with nothing changed and the story still open, and a source pressed near its edge and let go of just beside it is no longer held");
  const offWas = await page.evaluate(() => window.__calls.length);
  const callsOff = () => page.evaluate((n) => window.__calls.slice(n).filter((c) => ["Split", "SetMain", "OpenItem", "Place", "Decide", "Merge"].includes(c.name)).map((c) => c.name).join(), offWas);
  const offPill = await pillBox(1);
  await page.mouse.move(offPill.x + offPill.width / 2, offPill.y + offPill.height / 2);
  await page.mouse.down();
  await page.mouse.move(offPill.x + offPill.width / 2, offPill.y + offPill.height * 4, { steps: 6 });
  expect(await page.evaluate(() => !!document.querySelector(".lifted.out")), "the source dragged out was not held");
  await page.keyboard.press("Escape");
  expect(await page.evaluate(() => !document.querySelector(".lifted")), "Escape did not let the source go");
  await page.mouse.up();
  await settled();
  const offRow = await page.locator(".today .rows .row").nth(1).boundingBox();
  await page.mouse.move(offRow.x + 100, offRow.y + offRow.height / 2);
  await page.mouse.down();
  await page.mouse.move(offRow.x + 100, offRow.y + offRow.height * 2, { steps: 6 });
  expect(await page.evaluate(() => !!document.querySelector(".today .rows .row.held")), "the story dragged was not held");
  await page.keyboard.press("Escape");
  expect(await page.evaluate(() => !document.querySelector(".today .row.held, .today .float, .today .ghost")), "Escape did not let the story go");
  await page.mouse.up();
  await settled();
  // One pixel in from the top edge of the pill, and let go of 2 px over
  // it, which is no drag and not on the pill.
  await page.mouse.move(offPill.x + offPill.width / 2, offPill.y + 1);
  await page.mouse.down();
  await page.mouse.move(offPill.x + offPill.width / 2, offPill.y - 1);
  await page.mouse.up();
  await page.mouse.move(offPill.x + offPill.width / 2, offPill.y + offPill.height * 4, { steps: 6 });
  expect(await page.evaluate(() => !document.querySelector(".lifted")), "a source let go of just beside it still follows the hand");
  expect((await callsOff()) === "", `a drag called off did ${await callsOff()}`);
  await openIs(devnet);

  say("A story dragged from the list anywhere onto the pane merges into the story open: the copy that follows the hand is its headline, its acts go and the rest fades under a dashed frame inside the pane, all four edges in sight, with Drop to merge in its middle, the story leaves the list, its sources join, and Cmd+Z takes it back");
  const otherRow = page.locator(".today .rows .row", { hasNot: page.locator(".untitled") }).filter({ hasNotText: devnet }).first();
  const otherHead = await otherRow.locator(".headline").textContent();
  const rowsWas = await shownRows();
  const mergeFrom = await otherRow.boundingBox();
  // Low in the pane, under the drafts or the headline, far from the
  // sources.
  const paneBox = await page.locator(".today .pane").boundingBox();
  const mergeOnto = { x: paneBox.x + paneBox.width / 4, y: paneBox.y + paneBox.height * 0.75, width: 0, height: 0 };
  const [fx, fy] = [mergeFrom.x + mergeFrom.width / 2, mergeFrom.y + mergeFrom.height / 2];
  const [ox, oy] = [mergeOnto.x + mergeOnto.width / 2, mergeOnto.y + mergeOnto.height / 2];
  await page.mouse.move(fx, fy);
  await page.mouse.down();
  const mergeSteps = [];
  for (let i = 1; i <= 8; i++) {
    await page.mouse.move(fx + ((ox - fx) * i) / 8, fy + ((oy - fy) * i) / 8);
    mergeSteps.push(
      await page.evaluate(() => ({
        says: document.querySelector(".ghost .lifted")?.textContent ?? "",
        room: document.querySelector(".today .pane .drop")?.textContent.trim() ?? "",
        acts: getComputedStyle(document.querySelector(".today .pane > .head") ?? document.body).opacity,
        inside: (() => {
          const frame = document.querySelector(".today .pane .drop")?.getBoundingClientRect();
          const pane = document.querySelector(".today .pane").getBoundingClientRect();
          return !!frame && frame.left >= pane.left + 8 && frame.top >= pane.top + 8 && frame.right <= pane.right - 8 && frame.bottom <= Math.min(pane.bottom, window.innerHeight) - 8;
        })(),
        middle: (() => {
          const words = document.querySelector(".today .pane .drop .say")?.getBoundingClientRect();
          const pane = document.querySelector(".today .pane").getBoundingClientRect();
          return !!words && Math.abs(words.x + words.width / 2 - (pane.x + pane.width / 2)) < 16 && Math.abs(words.y + words.height / 2 - (pane.y + pane.height / 2)) < 2;
        })(),
        faded: getComputedStyle(document.querySelector(".today .pane .body") ?? document.body).opacity !== "1",
      })),
    );
  }
  const overPane = mergeSteps.at(-1);
  expect(
    overPane.says === otherHead && overPane.room === "Drop to merge" && overPane.faded && overPane.acts === "0" && overPane.inside && overPane.middle,
    `over the pane the copy says "${overPane.says}", the pane "${overPane.room}", faded ${overPane.faded}, acts at ${overPane.acts}, frame inside ${overPane.inside}, words in the middle ${overPane.middle}`,
  );
  expect(!mergeSteps[0].room && !mergeSteps[0].faded, "the pane took the story before it was over it");
  await page.mouse.up();
  await settled();
  await until(() => window.__calls.some((c) => c.name === "Merge"));
  await until((n) => document.querySelectorAll(".pane .sources .pill").length > n, pillsAll);
  await openIs(devnet);
  expect(!(await shownRows()).includes(otherHead), `"${otherHead}" is still in the list after it merged`);
  expect(await page.evaluate(() => !document.querySelector(".ghost") && !document.querySelector(".today .pane .drop")), "the copy or the frame stayed after the let go");
  await undo();
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
  await listIs(rowsWas);

  say("More sources than fit stay in one row as high as a pill: the main one stays, the rest scroll, and the last can be scrolled to, opened and dragged onto the main one");
  const pillRow = () =>
    page.evaluate(() => {
      const row = document.querySelector(".pane .sources").getBoundingClientRect();
      const rest = document.querySelector(".pane .sources .rest");
      const tops = [...document.querySelectorAll(".pane .sources .pill")].map((p) => Math.round(p.getBoundingClientRect().top));
      const card = document.querySelector(".pane .sources + *")?.getBoundingClientRect();
      return { high: row.height, tops: new Set(tops).size, scrolls: !!rest && rest.scrollWidth > rest.clientWidth, under: !card || card.top >= row.bottom };
    });
  const pillControlH = await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--control-h")));
  const rowWas = await pillRow();
  expect(rowWas.high === pillControlH && rowWas.tops === 1 && rowWas.under, `the sources took more than one row: ${JSON.stringify(rowWas)}`);
  expect(rowWas.scrolls, "the walk's eight sources all fit, so the row was never made to scroll");
  // The keyboard on the last pill scrolls it into view, and the main one
  // stays where it was.
  const mainAt = await pillBox(0);
  await page.locator(".pane .sources .pill").nth(1).focus();
  for (let i = 2; i < pillsAll; i++) await press("Tab");
  await until((n) => document.activeElement === document.querySelectorAll(".pane .sources .pill")[n - 1], pillsAll);
  const lastSeen = await page.evaluate(() => {
    const rest = document.querySelector(".pane .sources .rest").getBoundingClientRect();
    const last = [...document.querySelectorAll(".pane .sources .pill")].at(-1).getBoundingClientRect();
    return { inside: last.left >= rest.left && last.right <= rest.right, left: document.querySelector(".pane .sources .rest").scrollLeft };
  });
  expect(lastSeen.inside && lastSeen.left > 0, `the last pill was not scrolled into view: ${JSON.stringify(lastSeen)}`);
  const mainNow = await pillBox(0);
  expect(mainNow.x === mainAt.x && mainNow.y === mainAt.y, "the main pill moved as the rest scrolled");
  // It fades out on either side with more to scroll to, the same on both,
  // as Tim asked on 22 December 2026: a fade grows with the way left, up
  // to 16 px, and is gone where the cards under it end, not past them.
  const fades = (at) =>
    page.evaluate(async (at) => {
      const rest = document.querySelector(".pane .sources .rest");
      const most = rest.scrollWidth - rest.clientWidth;
      rest.scrollLeft = at < 0 ? most + at + 1 : at;
      for (let i = 0; i < 2; i++) await new Promise((r) => requestAnimationFrame(r));
      const c = getComputedStyle(rest);
      const px = (name) => Math.round(parseFloat(c.getPropertyValue(name)));
      const cut = rest.getBoundingClientRect().right - 4 - document.querySelector(".pane .cards").getBoundingClientRect().right;
      return { start: px("--fade-start"), end: px("--fade-end"), cut: Math.round(cut), masked: c.maskImage.includes("gradient") };
    }, at);
  for (const [at, start, end] of [
    [0, 0, 16],
    [8, 8, 16],
    [40, 16, 16],
    [-9, 16, 8],
    [-1, 16, 0],
  ]) {
    const f = await fades(at);
    expect(f.masked && f.start === start && f.end === end && f.cut === 0, `scrolled to ${at}, the sources fade ${JSON.stringify(f)}, not ${start} and ${end}`);
  }
  // A click on the last one opens it.
  await page.locator(".pane .sources .pill").nth(pillsAll - 1).click();
  await until((n) => window.__calls.some((c) => c.name === "OpenItem" && c.args?.[1] === n - 1), pillsAll);
  // And dragged onto the main one, it is the main one.
  const pillLastMain = (await pillsNow())[pillsAll - 1];
  const lastBox = await pillBox(pillsAll - 1);
  await page.mouse.move(lastBox.x + lastBox.width / 2, lastBox.y + lastBox.height / 2);
  await page.mouse.down();
  for (let i = 1; i <= 8; i++)
    await page.mouse.move(lastBox.x + lastBox.width / 2 + ((mainNow.x + 6 - (lastBox.x + lastBox.width / 2)) * i) / 8, mainNow.y + mainNow.height / 2);
  await page.mouse.up();
  await settled();
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillLastMain.item);
  await undo();
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, pillWas.item);

  say("The pencil and the mark lie over the end of the main pill only while the pointer is on it. The pencil, or Cmd+K, makes the row a field with the main source's link selected: what is no link is said in red at the field, a link on the same site fixes the link, one to another site too, no pill added, and Cmd+Z takes each back, as Tim chose on 16 December 2026");
  await page.locator(".today .row", { hasText: devnet }).click();
  await openIs(devnet);
  await until((n) => document.querySelectorAll(".pane .sources .pill").length === n, pillsAll);
  await page.mouse.move(4, 700);
  await until(() => getComputedStyle(document.querySelector(".pane .sources .tools")).opacity === "0");
  const mainPill = await page.locator(".pane .sources .pill.main").boundingBox();
  const restAt = await pillBox(1);
  await page.mouse.move(mainPill.x + 8, mainPill.y + mainPill.height / 2);
  await until(() => getComputedStyle(document.querySelector(".pane .sources .tools")).opacity === "1");
  const toolsAt = await page.evaluate(() => {
    const pill = document.querySelector(".pane .sources .pill.main").getBoundingClientRect();
    const tools = document.querySelector(".pane .sources .tools").getBoundingClientRect();
    return { over: tools.left > pill.left && tools.left < pill.right, level: tools.top === pill.top && tools.height === pill.height };
  });
  expect(toolsAt.over && toolsAt.level, `the pencil and the mark are not laid over the end of the main pill: ${JSON.stringify(toolsAt)}`);
  const restNow = await pillBox(1);
  const mainNowHovered = await page.locator(".pane .sources .pill.main").boundingBox();
  expect(restNow.x === restAt.x && mainNowHovered.width === mainPill.width, "the pills moved as the pencil and the mark came");
  const linkWas = await page.evaluate(() => document.querySelector(".pane .sources .pill.main").dataset.item);
  await page.locator(".pane .sources .tools .tool").click();
  await until(() => document.activeElement?.getAttribute("aria-label") === "Link of the main source");
  const fieldWas = await page.evaluate(() => {
    const f = document.activeElement;
    return { value: f.value, all: f.selectionStart === 0 && f.selectionEnd === f.value.length };
  });
  expect(fieldWas.value.startsWith("https://") && fieldWas.all, `the field does not hold the main link, selected: ${JSON.stringify(fieldWas)}`);
  await page.keyboard.type("the forum thread");
  await page.keyboard.press("Enter");
  await until(() => document.querySelector(".pane .sources .fix .said")?.textContent === "Not a link");
  await press("Escape");
  await until((item) => document.querySelector(".pane .sources .pill.main")?.dataset.item === item, linkWas);
  // A link on the main source's own site fixes it, kept as typed, and
  // the field shows it so the next time.
  const fixedTo = `${new URL(fieldWas.value).origin}/fixed-by-hand`;
  await press("Meta+k");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Link of the main source");
  await page.keyboard.type(`${fixedTo}#:~:text=devnet`);
  await page.keyboard.press("Enter");
  await until(() => !document.querySelector(".pane .sources .fix"));
  await settled();
  const linkNow = async () => {
    await press("Meta+k");
    await until(() => document.activeElement?.getAttribute("aria-label") === "Link of the main source");
    const value = await page.evaluate(() => document.activeElement.value);
    await press("Escape");
    await until(() => !document.querySelector(".pane .sources .fix"));
    return value;
  };
  expect((await linkNow()) === `${fixedTo}#:~:text=devnet`, "the main source's link was not fixed as typed");
  // Cmd+Z's answer has the pane read the story again, and the page is settled
  // only once that read is in too: the walk once read the link from
  // before Cmd+Z when the read took longer than a frame, issue 367. Both
  // calls are held here, so the read is out long after Cmd+Z's answer.
  await page.evaluate(() => {
    window.__hold("UndoAct");
    window.__hold("Story");
  });
  // Counted, since the window's own log goes out as a call at any time.
  const callsOf = (name) => page.evaluate((name) => window.__calls.filter((c) => c.name === name).length, name);
  const calledAgain = (name, before) => until(([name, n]) => window.__calls.filter((c) => c.name === name).length > n, [name, before]);
  const undosBefore = await callsOf("UndoAct");
  const readsBefore = await callsOf("Story");
  await menuPress(page, "undo");
  await calledAgain("UndoAct", undosBefore);
  await page.evaluate(() => {
    window.__early = false;
    window.__afterZ = window.__settled().then(() => (window.__early = true));
    window.__release("UndoAct");
  });
  await calledAgain("Story", readsBefore);
  const early = await page.evaluate(async () => {
    for (let i = 0; i < 3; i++) await new Promise((frame) => requestAnimationFrame(frame));
    const early = window.__early;
    window.__release("Story");
    await window.__afterZ;
    return early;
  });
  expect(!early, "the page said it was settled while the story was still being read after Cmd+Z");
  expect((await linkNow()) === fieldWas.value, "Cmd+Z did not give the main source its link back");
  // A link to another site is the main source's link too: the source
  // keeps its place, and no pill is added.
  await press("Meta+k");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Link of the main source");
  await page.keyboard.type("blog.ethereum.org/2026/12/16/devnet?utm_source=x");
  await page.keyboard.press("Enter");
  await until(() => !document.querySelector(".pane .sources .fix"));
  await settled();
  const pillsFixed = await pillsNow();
  expect(pillsFixed.length === pillsAll && pillsFixed[0].item === linkWas, `a link to another site changed the pills: ${JSON.stringify(pillsFixed)}`);
  expect((await linkNow()) === "https://blog.ethereum.org/2026/12/16/devnet?utm_source=x", "the link is not as typed, with https");
  await undo();
  expect((await linkNow()) === fieldWas.value, "Cmd+Z did not give the main source its link back");
  // A short name keeps its start, and the pencil and the mark that reach
  // past its pill lie over the next one, where the pointer finds them.
  // The walk's sources all have long names, so the main pill is given a
  // short one for the moment it is measured.
  const shortText = await page.evaluate(() => {
    const pill = document.querySelector(".pane .sources .pill.main");
    const text = [...pill.childNodes].find((n) => n.nodeType === Node.TEXT_NODE);
    const was = text.data;
    text.data = "a.io";
    return was;
  });
  const shortPill = await page.locator(".pane .sources .pill.main").boundingBox();
  expect(shortPill.width < 60, `the main pill is not short: ${shortPill.width}`);
  await page.mouse.move(shortPill.x + 6, shortPill.y + shortPill.height / 2);
  await until(() => getComputedStyle(document.querySelector(".pane .sources .tools")).opacity === "1");
  const reached = await page.evaluate(() =>
    [...document.querySelectorAll(".pane .sources .tools .tool, .pane .sources .tools .mark")].map((el) => {
      const r = el.getBoundingClientRect();
      return el.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
    }),
  );
  expect(reached.length === 2 && reached.every(Boolean), `the pencil and the mark of a short name lie under another pill: ${JSON.stringify(reached)}`);
  await page.mouse.move(4, 700);
  await page.evaluate((was) => {
    const pill = document.querySelector(".pane .sources .pill.main");
    [...pill.childNodes].find((n) => n.nodeType === Node.TEXT_NODE).data = was;
  }, shortText);

  say("N puts the keyboard in the note, what is typed is kept, and Cmd+Z takes the note back");
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  await until(() => !document.querySelector(".pane textarea")?.readOnly);
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type("Leads the brief.");
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await until(() => window.__calls.some((c) => c.name === "NoteDone"));
  await settled();
  await undo();
  await until(() => document.querySelector(".pane textarea")?.value === "");
  await redo();
  await until(() => document.querySelector(".pane textarea")?.value === "Leads the brief.");

  say("Dictate in the note's corner dictates into it, a second press keeps what was said, M and the space bar start nothing, as Tim asked on 23 December 2026, and the app going to the back leaves the dictation going");
  const micSays = (words) => until((words) => document.querySelector(".pane .dictate")?.getAttribute("aria-label") === words, words);
  const inNote = () => page.evaluate(() => document.querySelector(".pane textarea").value);
  const stops = () => page.evaluate(() => window.__calls.filter((c) => c.name === "StopListening").length);
  await press("m");
  await press("Space");
  await settled();
  expect(await page.evaluate(() => !window.__calls.some((c) => c.name === "Listen")), "M or the space bar started a dictation");
  const beforeSaid = await inNote();
  await page.locator(".pane .dictate").click();
  await micSays("Stop");
  await page.evaluate(() => window.dispatchEvent(new Event("blur")));
  await settled();
  expect((await stops()) === 0, "the app going to the back ended the dictation");
  await page.locator(".pane .dictate").click();
  await micSays("Dictate");
  await until((was) => {
    const now = document.querySelector(".pane textarea")?.value;
    return now !== was && now?.includes("Every operator has to act on it.");
  }, beforeSaid);
  const asked = await page.evaluate(() => fetch("/outside").then((r) => r.json()));
  expect(asked.some((a) => a.startsWith("Listen")) && asked.some((a) => a.startsWith("StopListening")), `the microphone was asked ${asked}`);

  say("A story dragged onto another tab while its note is dictated into stays open and the dictation goes on, what was said lands in its note, and J goes on from where it stood, as the user asked on 29 December 2026");
  const talked = await open();
  const rowsTalked = await shownRows();
  const stopsTalked = await stops();
  const wordsWere = await inNote();
  await page.locator(".pane .dictate").click();
  await micSays("Stop");
  for (const list of ["queued", "left out", "brief"]) {
    await dropOn(talked, list);
    await until((h) => ![...document.querySelectorAll(".today .rows .row .headline")].some((r) => r.textContent === h), talked);
    expect((await open()) === talked, `let go over ${list}, the story dictated into gave its place`);
    await tab(list);
  }
  expect((await stops()) === stopsTalked && (await page.locator(".pane .dictate").getAttribute("aria-label")) === "Stop", "dragging the story between the lists ended the dictation");
  await page.locator(".pane .dictate").click();
  await micSays("Dictate");
  await until((was) => (document.querySelector(".pane textarea")?.value ?? "").length > was.length, wordsWere);
  await undo();
  await undo();
  await undo();
  await undo();
  await listIs(rowsTalked);
  await openIs(talked);

  say("A read of the story that began before its note was saved never puts the older words back, issue 502");
  const note = page.locator(".pane textarea");
  let letGo;
  await page.route("**/call", async (route) => {
    if (!route.request().postDataJSON().name.endsWith(".Story")) return route.continue();
    // Go answers now, and the page has the answer once it is let go.
    const answer = await route.fetch();
    await new Promise((go) => {
      letGo = go;
      void page.evaluate(() => (window.__readOut = true));
    });
    await route.fulfill({ response: answer });
  });
  await page.evaluate(() => fetch("/brief/checked", { method: "POST" }));
  await until(() => window.__readOut);
  const oldWords = await inNote();
  const logged = await page.evaluate(() => window.__calls.filter((c) => c.name === "NoteDone").length);
  await note.evaluate((n) => (n.focus(), n.setSelectionRange(n.value.length, n.value.length)));
  await page.keyboard.type(" Newer words.");
  await page.keyboard.press("Escape");
  await until((n) => window.__calls.filter((c) => c.name === "NoteDone" && c.drawn).length > n, logged);
  letGo();
  await settled();
  expect((await inNote()) === `${oldWords} Newer words.`, `the note went back to ${JSON.stringify(await inNote())}`);
  await page.unroute("**/call");
  for (let n = await page.locator(".toasts .toast").count(); n > 0; n--) {
    await page.locator(".toasts .toast").first().getByRole("button", { name: "Close" }).click();
    await until((n) => document.querySelectorAll(".toasts .toast").length < n, n);
  }

  say("Words said into a note land on its story when another one is opened before they are written down, by J, a click and the cross, while it still records too. Until then the note stands as it was, says Writing and takes no others, and an act on another story waits for nothing, issue 672");
  const heard = "Every operator has to act on it.";
  const openRow = (h) => page.locator(".today .rows .row", { hasText: h }).locator(".headline").click();
  const ways = [
    ["J once it was stopped", true, () => page.keyboard.press("j"), first[1]],
    ["a click while it records", false, () => openRow(first[1]), first[1]],
    ["the cross once it was stopped", true, () => page.locator(".pane .head .close").click(), null],
  ];
  for (const [how, stop, leave, next] of ways) {
    const was = await inNote();
    await page.evaluate(() => window.__hold("StopListening"));
    await page.locator(".pane .dictate").click();
    await micSays("Stop");
    if (stop) {
      await page.locator(".pane .dictate").click();
      await micSays("Writing");
    }
    await page.evaluate(() => document.activeElement.blur());
    await leave();
    if (next) await openIs(next);
    else await until(() => !document.querySelector(".pane .headline"));
    if (next) {
      // Its Done shows, and Cmd+Z takes it back, while the words are still out.
      const donePressed = (on) => until((on) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === on, on);
      await page.keyboard.press("d");
      await donePressed("true");
      await menuPress(page, "undo");
      await donePressed("false");
    }
    await openRow(first[0]);
    await openIs(first[0]);
    await micSays("Writing");
    await until((want) => document.querySelector(".pane textarea")?.value === want, was);
    expect(await page.evaluate(() => document.querySelector(".pane textarea").readOnly && document.querySelector(".pane .dictate").disabled), `left by ${how}, the note takes words before those said are in it`);
    await page.evaluate(() => window.__release("StopListening"));
    await until((want) => document.querySelector(".pane textarea")?.value === want, `${was} ${heard}`);
    expect(await page.evaluate(() => !document.querySelector(".pane textarea").readOnly), `left by ${how}, the note takes no words any more`);
    await settled();
    await openRow(first[1]);
    await openIs(first[1]);
    expect((await inNote()) === "", `left by ${how}, the words landed on the next story: ${await inNote()}`);
    await openRow(first[0]);
    await openIs(first[0]);
    await until((want) => document.querySelector(".pane textarea")?.value === want, `${was} ${heard}`);
  }

  say("J leaves the note with its story, and K finds it there again");
  const kept = await page.evaluate(() => document.querySelector(".pane textarea")?.value);
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await press("j");
  await openIs(first[1]);
  await until(() => document.querySelector(".pane textarea")?.value === "");
  await press("k");
  await openIs(first[0]);
  await until((kept) => document.querySelector(".pane textarea")?.value === kept, kept);

  say("X at once after a note: the note is logged first, so Cmd+Z brings the story back with its note");
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type(" Short.");
  await page.keyboard.press("Escape");
  await page.keyboard.press("x");
  await settled();
  await countIs("brief", 2);
  await undo();
  await countIs("brief", 3);
  await page.locator(".today .row", { hasText: first[0] }).click();
  await openIs(first[0]);
  await until((kept) => document.querySelector(".pane textarea")?.value === kept + " Short.", kept);

  say("Cmd+2 goes to Queued, Cmd+3 to Rejected and Cmd+1 back to Brief, from the note typed into too, and leave the story open and the brief as it is");
  const tabIs = (name) => until((name) => document.querySelector('.today .tabs [aria-pressed="true"]')?.dataset.tab === name, name);
  await press("Meta+2");
  await tabIs("queued");
  await press("Meta+3");
  await tabIs("left out");
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Meta+1");
  await tabIs("brief");
  await page.keyboard.press("Escape");
  await openIs(first[0]);
  await briefIs(first);

  say("2 puts Draft 2 in the brief, 3 with no third card does nothing, Cmd+Z takes it back, and a 2 typed in the note stays text");
  const second = first[1];
  await page.locator(".today .row", { hasText: second }).click();
  await openIs(second);
  await until(() => document.querySelectorAll(".pane .card").length === 2);
  const picked = () => page.evaluate(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") ?? null);
  expect((await picked()) === "Draft 1", `the story opens on ${await picked()}`);
  await press("2");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  await until(() => [...document.querySelectorAll(".today .rows .row .headline")].some((h) => h.textContent.startsWith("Also: ")));
  const picks = await page.evaluate(() => window.__calls.filter((c) => c.name === "PickDraft").length);
  await press("2");
  await press("3");
  await settled();
  expect(
    (await page.evaluate(() => window.__calls.filter((c) => c.name === "PickDraft").length)) === picks,
    "a card already picked, or a number with no card, asked for a pick",
  );
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type("2");
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Escape");
  await settled();
  expect((await picked()) === "Draft 1", `a 2 typed in the note picked ${await picked()}`);

  say("At its widest the pane shows the drafts two side by side and its acts in words. Dragged to its narrowest, 30 % of the window, the drafts stand one under the other, the whole width of the pane, and each act is its icon alone, named by its words, every one in the pane, as Tim asked on 15 December 2026, but Write, which keeps its word beside its icon");
  // What the pane shows: how many columns its cards stand in, how wide
  // the first is against the pane's text, the acts' names and widths, and
  // how far its head runs past its right edge.
  const paneLayout = () =>
    page.evaluate(() => {
      const body = document.querySelector(".pane .body");
      const pad = parseFloat(getComputedStyle(body).paddingLeft) + parseFloat(getComputedStyle(body).paddingRight);
      const cards = [...document.querySelectorAll(".pane .card")].map((c) => c.getBoundingClientRect());
      const head = document.querySelector(".pane .head");
      const acts = [...head.querySelectorAll(":scope > button:not(.close)")];
      const [draft, flip] = [...head.querySelectorAll(".split > button")];
      return {
        columns: new Set(cards.map((r) => Math.round(r.left))).size,
        full: Math.round(cards[0].width) === Math.round(body.clientWidth - pad),
        words: acts.map((b) => (b.querySelector(".word")?.getBoundingClientRect().width ?? 0) > 1),
        widths: acts.map((b) => Math.round(b.getBoundingClientRect().width)),
        past: head.scrollWidth - head.clientWidth,
        close: Math.round(head.querySelector(".close").getBoundingClientRect().width),
        square: parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--control-h")),
        draft: draft.textContent.trim(),
        // All of the word in its half, and its half and the icon's as
        // high as every act.
        whole: draft.scrollWidth <= draft.clientWidth && [draft, flip].every((b) => b.getBoundingClientRect().height === head.querySelector(".close").getBoundingClientRect().height),
        icons: draft.querySelectorAll("svg").length + flip.querySelectorAll("svg").length,
      };
    });
  const edge = page.getByRole("separator", { name: "Width of the story" });
  await edge.focus();
  await page.keyboard.press("Home");
  let laid = await paneLayout();
  expect(laid.columns === 2 && !laid.full, `at its widest the pane's drafts stand in ${laid.columns} columns`);
  expect(laid.words.every(Boolean), `at its widest the pane's acts show their words: ${laid.words}`);
  await page.keyboard.press("End");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "30");
  laid = await paneLayout();
  expect(laid.columns === 1 && laid.full, `at its narrowest the pane's drafts stand in ${laid.columns} columns, the whole width: ${laid.full}`);
  expect(laid.words.every((w) => !w), `at its narrowest the pane's acts still show their words: ${laid.words}`);
  expect(laid.past <= 0, `at its narrowest the pane's head runs ${laid.past} px past its edge`);
  expect(laid.widths.concat(laid.close).every((w) => w === laid.square), `at its narrowest the pane's buttons are ${laid.widths},${laid.close} px wide, want ${laid.square}`);
  expect(laid.draft === "Write" && laid.whole && laid.icons === 1, `at its narrowest Write is ${JSON.stringify(laid)}, want its word and one icon`);
  for (const name of ["Queue", "Reject", "Write", "Done"]) await page.getByRole("button", { name, exact: true }).waitFor();
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "true");
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await until(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === "false");
  // Done put the story on top of the brief, and Cmd+Z takes both clicks back.
  await undo();
  await undo();
  await briefIs(first);
  await edge.focus();
  await page.keyboard.press("Home");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "50");

  say("On a window too narrow for the list's head beside the story, the story stops taking room from the list and lies over it, as wide as it was where the list reached the least it needs, with no edge to drag, and over the whole of the room on a window narrower than that, as Speaker Trail's People does and as Tim asked on 19 December 2026. On a wide window it stands beside the list again");
  // Where the list and the pane stand, and whether the list's head ends
  // inside the list, the edge can be grabbed, and the pane lies on whole
  // pixels.
  const sharing = () =>
    page.evaluate(() => {
      const list = document.querySelector(".today .list").getBoundingClientRect();
      const pane = document.querySelector(".today .pane").getBoundingClientRect();
      const room = document.querySelector(".today").getBoundingClientRect();
      const acts = [...document.querySelectorAll(".today .list .bar button")].map((b) => b.getBoundingClientRect().right);
      const grip = document.querySelector(".pane .edge").getBoundingClientRect();
      return { list: list.width, pane: pane.width, paneLeft: pane.left, listRight: list.right, room: room.width, roomRight: room.right, head: Math.max(...acts) - list.right, grip: grip.width, whole: Number.isInteger(pane.width) && Number.isInteger(pane.left) };
    });
  const roomy = page.viewportSize();
  let shared = await sharing();
  expect(shared.listRight <= shared.paneLeft && shared.head <= 0 && shared.grip > 0, `on a wide window the story does not stand beside the list: ${JSON.stringify(shared)}`);
  await page.setViewportSize({ width: 900, height: roomy.height });
  await settled();
  shared = await sharing();
  expect(shared.list === shared.room && shared.paneLeft < shared.listRight, `at 900 px the story does not lie over the list: ${JSON.stringify(shared)}`);
  expect(shared.pane < shared.room && shared.whole && shared.roomRight - shared.paneLeft === shared.pane, `at 900 px the story is not at the right on whole pixels: ${JSON.stringify(shared)}`);
  expect(shared.grip === 0, `at 900 px the story's edge can still be dragged: ${JSON.stringify(shared)}`);
  // Over the list it keeps one width as the window narrows, the width it
  // had where it stopped standing beside the list.
  const overWidth = shared.pane;
  await page.setViewportSize({ width: 760, height: roomy.height });
  await settled();
  shared = await sharing();
  expect(shared.pane === overWidth && shared.list === shared.room, `at 760 px the story is ${shared.pane} px wide over a list of ${shared.list}, not the ${overWidth} px it had at 900 px`);
  // Once the list would show only its margin, the story covers
  // the whole room, held to the rail's edge, as Tim asked on 19 December
  // 2026, a pixel more or less of window moving neither edge, and at
  // the narrowest window too. A strip wider than that is still the list.
  const rail = shared.roomRight - shared.room;
  await page.setViewportSize({ width: rail + overWidth + 30, height: roomy.height });
  await settled();
  shared = await sharing();
  expect(shared.pane === overWidth, `with 30 px of the list beside it the story is ${shared.pane} px wide, not ${overWidth}`);
  for (const width of [rail + overWidth + 23, rail + overWidth + 1, 560, 559, 390]) {
    await page.setViewportSize({ width, height: roomy.height });
    await settled();
    shared = await sharing();
    expect(shared.pane === shared.room && shared.paneLeft === shared.roomRight - shared.room, `at ${width} px the story covers ${shared.pane} of ${shared.room} px, from ${shared.paneLeft}`);
    // The rail's line is the one line between it and the story.
    expect((await page.evaluate(() => getComputedStyle(document.querySelector(".today .pane")).boxShadow)) === "none", `at ${width} px the story draws a line of its own beside the rail's`);
  }
  await page.setViewportSize(roomy);
  await settled();
  shared = await sharing();
  expect(shared.listRight <= shared.paneLeft && shared.grip > 0, `back on a wide window the story does not stand beside the list: ${JSON.stringify(shared)}`);
  // At its narrowest share the story leaves the list its room down to a
  // narrower window: still beside it at 800 px, over it at 780 px, where
  // the edge is gone from the keyboard too.
  await edge.focus();
  await page.keyboard.press("End");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "30");
  await page.setViewportSize({ width: 800, height: roomy.height });
  await settled();
  shared = await sharing();
  expect(shared.listRight <= shared.paneLeft && shared.grip > 0, `at 30 % and 800 px the story does not stand beside the list: ${JSON.stringify(shared)}`);
  await page.setViewportSize({ width: 780, height: roomy.height });
  await settled();
  shared = await sharing();
  expect(shared.list === shared.room && shared.paneLeft < shared.listRight, `at 30 % and 780 px the story does not lie over the list: ${JSON.stringify(shared)}`);
  expect(await page.evaluate(() => getComputedStyle(document.querySelector(".pane .edge")).display === "none"), "over the list the story's edge still takes the keyboard");
  await page.setViewportSize(roomy);
  await settled();
  await edge.focus();
  await page.keyboard.press("Home");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "50");

  say("Closed over the list in a narrow window, by Escape or its cross, the story leaves its row marked, so the place in the list stays, and J and K go on from it, as Tim asked on 19 December 2026, issue 314");
  {
    await page.evaluate(() => document.activeElement?.blur());
    await page.setViewportSize({ width: 900, height: roomy.height });
    await settled();
    const marked = () => page.evaluate(() => [...document.querySelectorAll(".today .rows .row.open .headline")].map((h) => h.textContent));
    const closedOn = await open();
    const listed = await shownRows();
    const at = listed.indexOf(closedOn);
    expect(at >= 0 && listed.length >= 2, `the story open, ${closedOn}, is not one of ${listed}`);
    await press("Escape");
    await until(() => !document.querySelector(".pane .headline"));
    let rowsMarked = await marked();
    expect(rowsMarked.length === 1 && rowsMarked[0] === closedOn, `closed by Escape, the rows marked are ${JSON.stringify(rowsMarked)}, not ${closedOn}`);
    await press("j");
    const below = listed[(at + 1) % listed.length];
    await openIs(below);
    await page.locator(".pane .close").click();
    await until(() => !document.querySelector(".pane .headline"));
    rowsMarked = await marked();
    expect(rowsMarked.length === 1 && rowsMarked[0] === below, `closed by its cross, the rows marked are ${JSON.stringify(rowsMarked)}, not ${below}`);
    await press("k");
    await openIs(closedOn);
  }
  await page.setViewportSize(roomy);
  await settled();

  say("A click on a card picks it, and the picked card is typed into: E puts the keyboard there, Shift Enter breaks a line of the blurb, and Cmd+Z takes the words back");
  await page.locator(".pane .card", { hasText: "Draft 2" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await press("e");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.keyboard.press("End");
  // As Tim asked on 24 December 2026, whatever shows the words follows
  // them as they are typed, before the Go side has them: the story's row,
  // the time the card takes to read, and whose card it is, with its switch.
  // Looked at with the save held on its way, the field not left.
  const cardSays = () =>
    page.evaluate(() => {
      const card = document.querySelector(".pane .card.on");
      const words = `${card.querySelector(".headline").textContent} ${card.querySelector(".blurb").textContent}`.trim().split(/\s+/).length;
      return { name: card.getAttribute("aria-label"), swap: card.querySelector(".swap")?.textContent ?? "", time: card.querySelector(".num").textContent, reads: `${Math.round((words * 60) / 230)} s`, row: document.querySelector(".today .rows .row.open .headline").textContent };
    });
  const beforeTyped = await cardSays();
  expect(beforeTyped.time === beforeTyped.reads && beforeTyped.swap === "", `before a key the card says ${JSON.stringify(beforeTyped)}`);
  await page.evaluate(() => window.__hold("EditDraft"));
  await page.keyboard.type(" today and then on and on");
  const asTyped = await cardSays();
  expect(
    asTyped.row === `${second} today and then on and on` && asTyped.name === "Yours" && asTyped.swap === "Original" && asTyped.time === asTyped.reads && asTyped.time !== beforeTyped.time,
    `as it is typed the card and its row say ${JSON.stringify(asTyped)}, after ${JSON.stringify(beforeTyped)}`,
  );
  for (let i = 0; i < " and then on and on".length; i++) await page.keyboard.press("Backspace");
  expect((await cardSays()).time === beforeTyped.time || (await cardSays()).time === (await cardSays()).reads, "the time did not follow the words taken away");
  await page.evaluate(() => window.__release("EditDraft"));
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  // Issue 322: the lines Tim breaks a blurb into stay.
  await page.keyboard.press("Shift+Enter");
  await page.keyboard.press("Shift+Enter");
  await page.keyboard.type("A second paragraph.");
  const caretIn = () => page.evaluate(() => !!document.querySelector(".pane .card.on")?.contains(getSelection().focusNode));
  // The app going to the back leaves the keyboard and the caret in the
  // words, though the browser tells them they lost it.
  await page.evaluate(() => document.activeElement.dispatchEvent(new FocusEvent("focusout", { bubbles: true })));
  expect(await caretIn(), "the app going to the back took the caret out of the draft");
  await page.keyboard.press("Escape");
  // The caret goes with the keyboard: WebKit left it in the words, where
  // the user took them for still typed into on 28 December 2026, and a
  // key that is nobody's was typed there.
  const wordsNow = () => page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent);
  const leftAs = await wordsNow();
  expect(!(await caretIn()), "Escape left the caret in the draft");
  await page.keyboard.press("b");
  expect((await wordsNow()) === leftAs, `a key pressed after Escape made the draft read ${await wordsNow()}`);
  await until(() => window.__calls.some((c) => c.name === "EditDone"));
  await settled();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${second} today`);
  await until((h) => [...document.querySelectorAll(".today .rows .row .headline")].some((r) => r.textContent === h), `${second} today`);
  expect(!(await caretIn()), "the caret came back into the draft once it was saved");

  say("Your words take the place of the draft they were typed into, no card is added, and its switch puts the original back and yours again");
  expect(
    await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2"),
    `the cards are ${await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join())}`,
  );
  await page.locator(".pane .card.on .swap", { hasText: "Original" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Original");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, second);
  await page.locator(".pane .card.on .swap", { hasText: "Yours" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${second} today`);
  // Put back from what the Go side kept, the blurb still has its paragraph.
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith("\n\nA second paragraph."));
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Original");
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);
  await redo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await undo();
  await briefIs(first);

  say("Words typed on after a pause stay as the field is left, while the story that comes back still holds the words of before the pause");
  const callsNow = () => page.evaluate(() => window.__calls.length);
  const calledSince = (name, n) => until(([name, n]) => window.__calls.slice(n).some((c) => c.name === name), [name, n]);
  await press("e");
  await page.keyboard.press("End");
  const atPause = await callsNow();
  await page.keyboard.type(" one");
  await calledSince("Story", atPause);
  await settled();
  await page.evaluate(() => window.__hold("Story"));
  const atLeaving = await callsNow();
  await page.keyboard.type(" two");
  await page.keyboard.press("Escape");
  await calledSince("EditDone", atLeaving);
  await calledSince("Story", atLeaving);
  const leftWith = await page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent);
  await page.evaluate(() => window.__release("Story"));
  expect(leftWith === `${second} one two`, `the headline left after a pause reads ${leftWith}`);
  await settled();
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("Words typed on a card and into a note that cannot be saved, as on a full disk, stay there and say Not saved, gone from the story and back too, no other draft takes their place, and the next key pressed saves them first, issue 571");
  let full = true;
  await page.route("**/call", (route) => (full && /\.(EditDraft|Note)$/.test(route.request().postDataJSON().name) ? route.fulfill({ status: 500, body: "no space left on device" }) : route.fallback()));
  const noteHolds = () => page.locator(".pane .note textarea").inputValue();
  const noteFirst = await noteHolds();
  await press("e");
  await page.keyboard.type(" kept by hand");
  await page.keyboard.press("Escape");
  await press("n");
  await page.keyboard.type("because it matters");
  await page.keyboard.press("Escape");
  await page.evaluate(() => document.activeElement?.blur());
  await settled();
  const notSaved = () => page.evaluate(() => document.querySelector(".pane .card.on .lost")?.textContent ?? "");
  const stillThere = async (when) => {
    const says = await cardSays();
    expect((await notSaved()) === "Not saved" && says.name === "Yours" && says.row === `${second} kept by hand`, `${when} the card says ${JSON.stringify(says)}`);
    expect((await page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent)) === `${second} kept by hand`, `${when} the card lost its words`);
    expect((await noteHolds()) === "because it matters", `${when} the note reads ${JSON.stringify(await noteHolds())}`);
    expect(await page.evaluate(() => [...document.querySelectorAll(".pane .said.err")].some((p) => p.textContent === "Not saved")), `${when} the note does not say Not saved`);
  };
  await stillThere("left,");
  const typedOn = await page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent);
  await press("j");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent !== h, typedOn);
  await press("k");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, typedOn);
  await settled();
  await stillThere("gone and back,");
  await press("2");
  await until(() => [...document.querySelectorAll(".toast")].some((t) => /What you typed into story \d+ of (Brief|Queued|Rejected) could not be saved, so no other draft was picked/.test(t.textContent)));
  await stillThere("with another draft picked,");
  // Research asks the note's questions first, so it waits for the note.
  const beforeResearch = await page.evaluate(() => window.__calls.length);
  await press("r");
  await until(() => [...document.querySelectorAll(".toast")].some((t) => t.textContent.includes("so nothing was researched")));
  expect(await page.evaluate((n) => !window.__calls.slice(n).some((c) => c.name === "Research"), beforeResearch), "Research started without the note");
  await stillThere("with Research pressed,");
  full = false;
  const savedFrom = await page.evaluate(() => window.__calls.length);
  await press("2");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  await until(() => !document.querySelector(".pane .lost"));
  const savedAs = await page.evaluate((n) => window.__calls.slice(n).filter((c) => ["EditDraft", "EditDone", "Note", "NoteDone", "PickDraft"].includes(c.name)).map((c) => c.name), savedFrom);
  expect(savedAs.at(-1) === "PickDraft" && ["EditDraft", "EditDone", "Note", "NoteDone"].every((n) => savedAs.filter((s) => s === n).length === 1), `the words were saved as ${savedAs.join(", ")}`);
  await undo();
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, typedOn);
  await undo();
  await undo();
  await briefIs(first);
  expect((await noteHolds()) === noteFirst, `Cmd+Z left the note as ${JSON.stringify(await noteHolds())}`);
  await page.unroute("**/call");
  for (let n = await page.locator(".toasts .toast").count(); n > 0; n--) {
    await page.locator(".toasts .toast").first().getByRole("button", { name: "Close" }).click();
    await until((n) => document.querySelectorAll(".toasts .toast").length < n, n);
  }

  say("@ typed where a word starts in the picked card's blurb opens the list of tags over the card, a profile link pasted in its last row keeps the account as a tag and puts its handle there in X's blue, a click on the handle opens its menu with the account on X, whose row opens the profile, Remove tag puts the name back, and Cmd+Z takes each back, as Tim chose on 20 December 2026. Taken back, the same link pasted again tags the draft again. One Escape leaves the words whatever lies over them, the list, its field for a link or the menu, and D is Done at once, as Tim asked on 27 December 2026");
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  // Typed where the second line starts, the list lies under that line,
  // never over the words typed, as Tim found on 22 December 2026.
  await page.locator(".pane .card.on .blurb").evaluate((el) => {
    const t = document.createTreeWalker(el, NodeFilter.SHOW_TEXT).nextNode();
    const r = document.createRange();
    const top = (i) => (r.setStart(t, i), r.setEnd(t, i + 1), [...r.getClientRects()].findLast((b) => b.width > 0)?.top);
    let at = 0;
    while (at < t.length && (top(at) ?? top(0)) <= top(0) + 4) at++;
    if (at === t.length) throw new Error("the blurb has one line");
    getSelection().collapse(t, at);
  });
  await page.keyboard.type("@");
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
  const clear = await page.evaluate(() => {
    const s = getSelection();
    const r = document.createRange();
    r.setStart(s.focusNode, s.focusOffset - 1);
    r.setEnd(s.focusNode, s.focusOffset);
    return document.querySelector(".pane .card.on .pop").getBoundingClientRect().top - [...r.getClientRects()].at(-1).bottom;
  });
  expect(clear > 0 && clear < 8, `the list lies ${clear} px under the words typed`);
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" @");
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
  const listBox = await page.evaluate(() => {
    const [pop, card] = [document.querySelector(".pane .card.on .pop"), document.querySelector(".pane .card.on")].map((e) => e.getBoundingClientRect());
    return { left: Math.round(pop.left - card.left), right: Math.round(card.right - pop.right) };
  });
  expect(listBox.left === 0 && listBox.right === 0, `the list lies ${JSON.stringify(listBox)} off the card's edges`);
  // One Escape, looked at before anything else moves.
  const escapeLeaves = async (what) => {
    const edits = await callsOf("EditDone");
    await page.keyboard.press("Escape");
    const over = await page.evaluate(() => ({ on: document.activeElement?.getAttribute("aria-label") ?? "", pop: !!document.querySelector(".pane .pop"), open: !!document.querySelector(".pane .card.on") }));
    expect(over.on === "" && !over.pop && over.open, `one Escape over ${what} left the keyboard on "${over.on}", what lay over the words ${over.pop ? "open" : "closed"} and the story ${over.open ? "open" : "closed"}`);
    await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, edits);
    await settled();
  };
  await escapeLeaves("the @ list");
  const doneShows = (want) => until((want) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === want, want);
  const doneWas = await page.evaluate(() => document.querySelector(".pane .head .done").getAttribute("aria-pressed"));
  await press("d");
  await doneShows(doneWas === "true" ? "false" : "true");
  await undo();
  await doneShows(doneWas);
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.press("Backspace");
  await page.keyboard.type("@");
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
  await page.locator(".pane .card.on .pop input").click();
  await escapeLeaves("the list's field for a link");
  await undo();
  await undo();
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" @");
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
  await page.locator(".pane .card.on .pop input").click();
  await page.keyboard.type("https://x.com/go_ethereum");
  await page.keyboard.press("Enter");
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.trimEnd().endsWith(" @go_ethereum"));
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb" && !document.querySelector(".pane .pop"));
  expect(
    await page.evaluate(() => [...(CSS.highlights.get("tag") ?? [])].map((r) => r.toString()).join() === "@go_ethereum"),
    "the tag is not marked in X's blue",
  );
  // Taken out of the words by Cmd+Z the account is still kept as a tag,
  // and pasted again it goes back in, where the app said that it was
  // tagged already and nothing could tag the draft any more, as Tim found
  // on 1 January 2027. Return pressed twice before the answer tags once.
  await page.keyboard.press("Control+z");
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.trimEnd().endsWith(" @"));
  await page.keyboard.press("Control+End");
  await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
  await page.locator(".pane .card.on .pop input").click();
  await page.keyboard.type("https://x.com/go_ethereum");
  await page.evaluate(() => window.__hold("TagAccount"));
  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter");
  await page.evaluate(() => window.__release("TagAccount"));
  await settled();
  const putBack = await page.evaluate(() => ({ words: document.querySelector(".pane .card.on .blurb").textContent.trimEnd().split(" ").at(-1), toasts: document.querySelectorAll(".toast").length, pop: !!document.querySelector(".pane .pop") }));
  expect(putBack.words === "@go_ethereum" && putBack.toasts === 0 && !putBack.pop, `an account taken out of the draft and pasted again left ${JSON.stringify(putBack)}`);
  await page.keyboard.press("Escape");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await settled();
  const tagAt = await page.locator(".pane .card.on .blurb").evaluate((el) => {
    const r = [...CSS.highlights.get("tag")][0].getClientRects()[0];
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  });
  await page.mouse.click(tagAt.x, tagAt.y);
  await until(() => document.querySelector(".pane .card.on .pop[role=menu]")?.textContent.includes("@go_ethereum"));
  // The account's row opens its profile, which the email does not link
  // to yet, so it is opened by its handle and not as a link of the email.
  await page.locator(".pane .card.on .pop button", { hasText: "@go_ethereum" }).click();
  await until(() => window.__calls.some((c) => c.name === "OpenProfile" && c.args?.join() === "x,go_ethereum") && !document.querySelector(".pane .pop"));
  await page.mouse.click(tagAt.x, tagAt.y);
  await until(() => document.querySelector(".pane .card.on .pop[role=menu]")?.textContent.includes("@go_ethereum"));
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement === document.body && !document.querySelector(".pane .pop") && !!document.querySelector(".pane .card.on")),
    "one Escape over a tag's menu did not close it and leave the words, the story still open",
  );
  // From the headline of the same card, which the menu stays open for.
  await page.mouse.click(tagAt.x, tagAt.y);
  await until(() => document.querySelector(".pane .card.on .pop[role=menu]")?.textContent.includes("@go_ethereum"));
  await page.keyboard.press("Shift+Tab");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline" && !!document.querySelector(".pane .card.on .pop[role=menu]"));
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(() => document.activeElement === document.body && !document.querySelector(".pane .pop") && !!document.querySelector(".pane .card.on")),
    "Escape in the headline left a tag's menu open, or closed the story",
  );
  await page.mouse.click(tagAt.x, tagAt.y);
  await until(() => document.querySelector(".pane .card.on .pop[role=menu]")?.textContent.includes("@go_ethereum"));
  await page.locator(".pane .card.on .pop button", { hasText: "Remove tag" }).click();
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.trimEnd().endsWith(" go_ethereum"));
  await page.keyboard.press("Escape");
  await until(() => window.__calls.filter((c) => c.name === "EditDone").length >= 2);
  await settled();
  expect(await page.evaluate(() => (CSS.highlights.get("tag")?.size ?? 0) === 0), "a removed tag is still marked");
  await undo();
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.trimEnd().endsWith(" @go_ethereum"));
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("A sentence typed into a card that the story's sources say otherwise turns red once the check has answered, a line of opinion beside it does not, and put right it is plain again, as the user asked on 23 December 2026");
  const redWords = () => page.evaluate(() => [...(CSS.highlights.get("unstated") ?? [])].map((r) => r.toString()));
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" The teams met on a Sunday. I like it.");
  // The check answers long after the field was left and the story read
  // again, as it does on the user's Mac, and nothing else changes the
  // story by then, issue 589.
  await fetch(new URL("/model/hold-all", url), { method: "POST" });
  const wordsLogged = () => page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone" && c.drawn).length);
  const loggedBefore = await wordsLogged();
  await page.keyboard.press("Escape");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone" && c.drawn).length > n, loggedBefore);
  await settled();
  expect((await redWords()).length === 0, `${JSON.stringify(await redWords())} is red before the check answered`);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await until(() => [...(CSS.highlights.get("unstated") ?? [])].map((r) => r.toString()).join("|") === "The teams met on a Sunday.");
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  for (let i = 0; i < " a Sunday. I like it.".length; i++) await page.keyboard.press("Backspace");
  await page.keyboard.type(" a Monday. I like it.");
  await page.keyboard.press("Escape");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await settled();
  expect((await redWords()).length === 0, `put right, ${JSON.stringify(await redWords())} is still red`);
  await undo();
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("What is wrong with a story shows under its cards after a pause in the typing, the caret still in the card, as Tim asked on 24 December 2026: a blurb emptied says its words are missing, and one typed again does not");
  const checksSay = (want) => until((want) => [...document.querySelectorAll(".pane .checks li")].map((l) => l.textContent).join("|").includes("Words missing") === want, want);
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+a");
  await page.keyboard.press("Backspace");
  await checksSay(true);
  await page.keyboard.type("Words again.");
  await checksSay(false);
  expect(await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Blurb"), "the checks followed only once the card was left");
  await page.keyboard.press("Escape");
  await settled();
  await undo();
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("A name typed with a dot finds the handle with an underscore, and the @ list closes once it is clicked in the middle of a sentence, as Tim found on 24 December 2026. Once the other stories of the brief tag two, as many as a brief sends, the @ list of a third offers no more names and says so, and a tag there shows in red, since it would go out as the name, as Tim asked on 21 December 2026");
  // The tag typed into the picked blurb of the story h, by its list:
  // a name it offers, clicked in the middle of the sentence, or a profile
  // link pasted at its end. The list closes once it is chosen.
  const tagIn = async (h, typed, handle, link) => {
    await page.locator(".today .rows .row", { hasText: h }).click();
    await openIs(h);
    await press("e");
    await page.keyboard.press("Enter");
    await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
    if (link) await page.keyboard.press("Control+End");
    else
      await page.locator(".pane .card.on .blurb").evaluate((el) => {
        const t = document.createTreeWalker(el, NodeFilter.SHOW_TEXT).nextNode();
        getSelection().collapse(t, t.data.indexOf(" "));
      });
    await page.keyboard.type(` @${typed}`);
    await until(() => !!document.querySelector(".pane .card.on .pop[role=listbox]"));
    if (link) {
      await page.locator(".pane .card.on .pop input").click();
      await page.keyboard.type(link);
      await page.keyboard.press("Enter");
    } else await page.locator(".pane .card.on .pop [role=option]", { hasText: `@${handle}` }).click();
    await until((h) => (document.querySelector(".pane .card.on .blurb")?.textContent ?? "").split(/\s+/).includes(`@${h}`) && !document.querySelector(".pane .pop"), handle);
    await page.keyboard.press("Escape");
    await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
    await settled();
  };
  const wasOpen = await page.evaluate(() => document.querySelector(".today .row.open .headline")?.textContent);
  const editsBefore = await page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").length);
  await tagIn(first[0], "go.e", "go_ethereum");
  await tagIn(first[1], "", "lido_finance", "https://x.com/lido_finance");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length >= n + 2, editsBefore);
  // The same box over the email, pressed, then Escape: the preview stays,
  // as it did before issue 766.
  await press("p");
  await page.frameLocator(".pane iframe.email").locator("a[data-tag]").first().click();
  await page.locator(".mail .pop .head").click();
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".mail .pop"));
  expect(await page.evaluate(() => !!document.querySelector(".pane iframe.email")), "Escape over a tag in the email closed the preview");
  await press("p");
  await page.locator(".today .rows .row", { hasText: first[2] }).click();
  await openIs(first[2]);
  await press("e");
  await page.keyboard.press("Enter");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  await page.keyboard.press("Control+End");
  await page.keyboard.type(" @");
  await until(() => document.querySelector(".pane .card.on .pop[role=listbox]")?.textContent.includes("The brief tags 2 already"));
  expect(
    await page.evaluate(() => !document.querySelector(".pane .card.on .pop [role=option], .pane .card.on .pop input")),
    "a full brief still offers names to tag",
  );
  await page.keyboard.type("lido_finance");
  await until(() => [...(CSS.highlights.get("tag-out") ?? [])].map((r) => r.toString()).join() === "@lido_finance");
  // A press on the line leaves the keyboard in the words.
  await page.locator(".pane .card.on .pop .said").first().click();
  expect(
    await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Blurb" && !!document.querySelector(".pane .card.on .pop")),
    "a press on the box about tags took the keyboard out of the words",
  );
  // With the keyboard in the box all the same, Escape closes the box and
  // leaves the story open, where it closed the story, issue 766.
  await page.locator(".pane .card.on .pop").focus();
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".pane .pop"));
  expect((await page.evaluate(() => document.querySelector(".today .row.open .headline")?.textContent)) === first[2], "Escape in the box about tags closed the story");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await settled();
  for (const h of [first[2], first[1], first[0]]) {
    await undo();
    await page.locator(".today .rows .row", { hasText: h }).click();
    await openIs(h);
    await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  }
  await briefIs(first);
  await page.locator(".today .rows .row", { hasText: wasOpen }).click();
  await openIs(wasOpen);

  say("Words selected on any draft are marked in yellow on every other, as Tim chose on 22 December 2026: in a headline and in a blurb, on the card picked and on one that is not, half a word as the whole, the yellow lies behind each line of its words and follows them as the window narrows, a selection that runs out of its card is cut back to it, a drag that selects picks no card and leaves the space bar to Done, a click takes the marks away and picks and the space bar stays Done's after it, and words selected are never dragged out of their draft without Shift");
  // The words the page paints as said already, and as found.
  const greyWords = () => page.evaluate(() => [...(CSS.highlights.get("repeated") ?? [])].map((r) => r.toString()));
  const foundWords = () => page.evaluate(() => [...(CSS.highlights.get("found") ?? [])].map((r) => r.toString()));
  // Drags from the first letter of words to their last on a card, as a
  // hand does, and by dx and dy further.
  const selectWords = async (card, field, words, dx = 0, dy = 0) => {
    const at = await page.locator(".pane .card").nth(card).locator(field).evaluate((el, words) => {
      const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      for (let n = walk.nextNode(); n; n = walk.nextNode()) {
        const i = n.data.indexOf(words);
        if (i < 0) continue;
        const r = document.createRange();
        r.setStart(n, i);
        r.setEnd(n, i + words.length);
        const lines = [...r.getClientRects()];
        const last = lines.at(-1);
        return { x: lines[0].left + 1, y: (lines[0].top + lines[0].bottom) / 2, ex: last.right - 1, ey: (last.top + last.bottom) / 2 };
      }
      return null;
    }, words);
    expect(at, `card ${card + 1} does not say "${words}" in its ${field}`);
    await page.mouse.move(at.x, at.y);
    await page.mouse.down();
    await page.mouse.move(at.ex + dx, at.ey + dy, { steps: 6 });
    await page.mouse.up();
    await settled();
    return page.evaluate(() => getSelection().toString());
  };
  // Each line of the words found has a box of the yellow round it, behind
  // the words.
  const boxesFit = () =>
    page.evaluate(() => {
      const lines = [...(CSS.highlights.get("found") ?? [])].flatMap((r) => [...r.getClientRects()].filter((b) => b.width >= 1));
      const boxes = [...document.querySelectorAll(".pane .card .found .box")].map((b) => b.getBoundingClientRect());
      const round = (l) => boxes.some((b) => b.left <= l.left && b.right >= l.right && Math.abs(b.top - l.top) <= 1 && Math.abs(b.bottom - l.bottom) <= 1 && b.width < l.width + 8);
      return lines.length > 0 && lines.every(round);
    });
  const nowOn = () => page.evaluate(() => [...document.querySelectorAll(".pane .card")].findIndex((c) => c.classList.contains("on")));
  expect((await nowOn()) === 0, "the first draft is not picked");
  expect((await foundWords()).length === 0, "words are marked with none selected");
  expect((await selectWords(1, ".blurb", "the date by which")) === "the date by which", "words of a draft not picked cannot be selected");
  expect((await foundWords()).join() === "date" && (await boxesFit()), `the words found are ${JSON.stringify(await foundWords())}, the yellow round them ${await boxesFit()}`);
  expect((await nowOn()) === 0, "selecting words of a draft picked it");
  // WebKit clears a selection with the focus of what holds it, and
  // Chromium does not, so the focus staying is what is checked here.
  expect(await page.evaluate(() => document.activeElement === document.querySelectorAll(".pane .card")[1]), "selecting words took the keyboard off their card, which clears the selection in WebKit");
  const isDone = () => page.evaluate(() => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed"));
  const wasDone = await isDone();
  await press("d");
  await until((was) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") !== was, wasDone);
  expect((await nowOn()) === 0 && (await foundWords()).join() === "date", "D picked the draft whose words are selected, or took the marks away");
  await undo();
  await until((was) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === was, wasDone);
  await settled();
  // Pressed on again and pulled over the picked card, they stay where
  // they are, as only Shift drags.
  const pickedSays = () => page.locator(".pane .card.on .blurb").textContent();
  const saidBefore = await pickedSays();
  const onWords = await page.evaluate(() => {
    const b = getSelection().getRangeAt(0).getClientRects()[0];
    const c = document.querySelector(".pane .card.on .blurb").getBoundingClientRect();
    return { x: b.left + b.width / 2, y: (b.top + b.bottom) / 2, tx: c.left + 80, ty: c.top + 10 };
  });
  await page.mouse.move(onWords.x, onWords.y);
  await page.mouse.down();
  await page.mouse.move(onWords.tx, onWords.ty, { steps: 6 });
  await page.mouse.up();
  await settled();
  expect((await pickedSays()) === saidBefore, `words selected and dragged without Shift landed in the picked draft: "${await pickedSays()}"`);
  await selectWords(1, ".blurb", "the date by which");
  const windowWas = page.viewportSize();
  await page.setViewportSize({ width: 1000, height: windowWas.height });
  await settled();
  expect(await boxesFit(), "the yellow did not follow its words as the window narrowed");
  await page.setViewportSize(windowWas);
  await settled();
  expect((await selectWords(1, ".headline", "Also")) === "Also" && (await foundWords()).length === 0, "a word only its own draft says is marked");
  const headWord = await page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent.split(" ")[0]);
  await selectWords(0, ".headline", headWord.slice(0, -1));
  expect((await foundWords()).includes(headWord) && (await boxesFit()), `half of "${headWord}" selected in a headline finds ${JSON.stringify(await foundWords())}`);
  const ranOut = await selectWords(0, ".blurb", "the date it takes effect", 0, 160);
  expect(ranOut.startsWith("the date it takes effect") && (await page.locator(".pane .card.on .blurb").textContent()).includes(ranOut), `a selection run out of its card selects "${ranOut}"`);
  await page.locator(".pane .card").nth(1).locator(".blurb").click({ position: { x: 20, y: 8 } });
  await until(() => document.querySelectorAll(".pane .card")[1].classList.contains("on"));
  await settled();
  expect((await foundWords()).length === 0 && (await page.evaluate(() => !document.querySelector(".pane .card .found .box"))), "a click left the marks");
  // The click leaves the keyboard on no card, so with another draft
  // picked by its number the space bar does not pick this one again.
  await press("1");
  await until(() => document.querySelector(".pane .card")?.classList.contains("on"));
  await press("Space");
  await press("d");
  await until((was) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") !== was, wasDone);
  expect((await nowOn()) === 0, "after a click on a draft and another picked by its number, the space bar picked the first again");
  await undo();
  await until((was) => document.querySelector(".pane .head .done")?.getAttribute("aria-pressed") === was, wasDone);
  await undo();
  await until(() => document.querySelectorAll(".pane .card")[1].classList.contains("on"));
  await undo();
  await until(() => document.querySelector(".pane .card")?.classList.contains("on"));
  await settled();

  say("Picking a draft changes its dot and nothing else, as Tim asked on 22 December 2026, and its edge is of ink only while it is typed in, gone with Escape, as he asked on the 28th: its words are one run of text in every card, which WebKit needs to break its lines at the same places, and the lines stay, the card picked keeps the ground a card has under the pointer, and its headline and blurb show no ground or frame of their own, under the pointer or typed in");
  const cardLook = (n) =>
    page.evaluate((n) => {
      const card = document.querySelectorAll(".pane .card")[n];
      const fields = [".headline", ".blurb"].map((f) => card.querySelector(f));
      const lines = fields.map((el) => {
        const tops = [];
        const r = document.createRange();
        const text = el.firstChild;
        for (let i = 0; i < text.data.length; i++) {
          if (text.data[i] === " ") continue;
          r.setStart(text, i);
          r.setEnd(text, i + 1);
          const top = Math.round([...r.getClientRects()].at(-1).top - card.getBoundingClientRect().top);
          if (tops.at(-1)?.[0] !== top) tops.push([top, i]);
        }
        return tops;
      });
      return {
        lines: JSON.stringify(lines),
        whole: fields.every((el) => el.childNodes.length === 1 && el.firstChild instanceof Text),
        ground: getComputedStyle(card).backgroundColor,
        edge: `${getComputedStyle(card).borderTopColor} ${getComputedStyle(card).boxShadow}`,
        dot: getComputedStyle(card.querySelector(".dot"), "::after").content !== "none",
        fields: fields.map((el) => `${getComputedStyle(el).backgroundColor} ${getComputedStyle(el).boxShadow}`),
      };
    }, n);
  const bare = "rgba(0, 0, 0, 0) none";
  const lookAway = await page.locator(".pane .cards").boundingBox();
  await page.mouse.move(lookAway.x + 4, lookAway.y + lookAway.height + 4);
  const restLook = await cardLook(1);
  await page.locator(".pane .card").nth(1).hover();
  const hoverLook = await cardLook(1);
  expect(restLook.ground !== hoverLook.ground, "a card under the pointer looks as one at rest");
  await press("2");
  await until(() => document.querySelectorAll(".pane .card")[1].classList.contains("on"));
  await page.mouse.move(lookAway.x + 4, lookAway.y + lookAway.height + 4);
  const leave = async () => {
    await press("Escape");
    await until(() => !document.activeElement?.closest(".pane .card"));
  };
  for (const [where, typed, act] of [
    ["at rest", false, async () => {}],
    ["with the headline typed in", true, () => page.locator(".pane .card.on .headline").click()],
    ["after Escape in the headline", false, leave],
    ["with the blurb typed in", true, () => page.locator(".pane .card.on .blurb").click()],
    ["after Escape in the blurb", false, leave],
  ]) {
    await act();
    const look = await cardLook(1);
    expect(
      (look.edge !== restLook.edge) === typed && look.dot && !restLook.dot && look.lines === restLook.lines && look.whole && restLook.whole && look.ground === hoverLook.ground && look.fields.every((f) => f === bare),
      `the card picked, ${where}, looks ${JSON.stringify(look)}, not picked ${JSON.stringify(restLook)}, under the pointer ${hoverLook.ground}`,
    );
  }
  await settled();
  await undo();
  await until(() => document.querySelector(".pane .card")?.classList.contains("on"));
  await settled();

  say("A sentence of another draft dragged with Shift held onto the picked card goes into its blurb where it is let go of, between two of its sentences here, as your words: without Shift it does not drag and the hand that grabs shows only with Shift, as Tim asked on 21 December 2026, the sentence under the pointer is washed in blue, the copy that follows the hand is the sentence, the sentence fades in its draft, a caret stands where it would go only while the hand is over the picked card, no words of the card are marked on the way, the sentence is grey once taken and takes no second drag, and Cmd+Z takes it back");
  const taken = "Readers who run a validator find the steps to take there, and the date by which to take them.";
  // Where words of the draft not picked stand, a box for each line, and
  // the wash over them and the cursor there.
  const otherAt = (words) =>
    page.locator(".pane .card:not(.on) .blurb").evaluate((el, w) => {
      const text = el.firstChild;
      const at = text.data.indexOf(w);
      const r = document.createRange();
      r.setStart(text, at);
      r.setEnd(text, at + w.length);
      return [...r.getClientRects()].filter((b) => b.width > 6).map(({ left, top, bottom }) => ({ left, top, bottom }));
    }, words);
  const otherWash = () => page.evaluate(() => document.querySelectorAll(".pane .card:not(.on) .wash").length);
  const otherCursor = () => page.locator(".pane .card:not(.on) .blurb").evaluate((b) => getComputedStyle(b).cursor);
  // Held between two of its lines, where the words leave a gap.
  const [lineOne, lineTwo] = await otherAt(taken);
  const sFrom = { x: lineTwo.left + 12, y: (lineOne.bottom + lineTwo.top) / 2 };
  const sOnto = await page.locator(".pane .card.on").boundingBox();
  // Let go of on the first letter of the picked blurb's second sentence.
  const between = await page.locator(".pane .card.on .blurb").evaluate((el) => {
    const text = el.firstChild;
    const at = text.data.indexOf("Nodes that");
    const r = document.createRange();
    r.setStart(text, at);
    r.setEnd(text, at + 1);
    const box = r.getClientRects()[0];
    return { x: box.left, y: (box.top + box.bottom) / 2 };
  });
  const [sx, sy] = [sFrom.x, sFrom.y];
  const [tx, ty] = [between.x + 3, between.y];
  await page.mouse.move(sx, sy);
  expect(
    (await otherWash()) >= 2,
    "the sentence under the pointer is not washed",
  );
  const editsWas = await page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").length);
  // Without Shift it does not drag, as Tim asked on 21 December 2026:
  // the copy never comes, no caret stands, nothing is taken, and no
  // card is picked. With Shift down, the hand that grabs shows.
  expect((await otherCursor()) !== "grab", "a sentence shows the hand that grabs without Shift");
  await page.mouse.down();
  await page.mouse.move(tx, ty, { steps: 6 });
  const unshifted = await page.evaluate(() => !!document.querySelector(".pane .cards ~ .lifted") || !!document.querySelector(".pane .cards ~ .caret"));
  await page.mouse.up();
  await settled();
  expect(!unshifted, "a sentence dragged without Shift showed its copy or a caret");
  expect((await page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").length)) === editsWas, "a sentence dragged without Shift was taken");
  expect(await page.evaluate(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1"), "a drag without Shift picked another card");
  await page.mouse.move(sx, sy);
  await page.keyboard.down("Shift");
  await page.mouse.move(sx + 1, sy);
  expect((await otherCursor()) === "grab", "a sentence does not show the hand that grabs with Shift down");
  await page.mouse.move(sx, sy);
  await page.mouse.down();
  const takeSteps = [];
  for (let i = 1; i <= 8; i++) {
    const [x, y] = [sx + ((tx - sx) * i) / 8, sy + ((ty - sy) * i) / 8];
    await page.mouse.move(x, y);
    takeSteps.push(
      await page.evaluate(
        ([x, y, card]) => {
          const copy = document.querySelector(".pane .cards ~ .lifted");
          const box = copy?.getBoundingClientRect();
          // Right of the hand, or as far right as the window lets it be
          // whole.
          const left = box && Math.min(Math.round(x) + 12, window.innerWidth - box.width - 12);
          const caret = document.querySelector(".pane .cards ~ .caret")?.getBoundingClientRect();
          return {
            over: x > card.x && x < card.x + card.width && y > card.y && y < card.y + card.height,
            onCard: !!document.elementFromPoint(x, y)?.closest(".pane .card"),
            says: copy?.textContent ?? "",
            follows: !!box && Math.abs(box.left - left) <= 1 && Math.abs(box.top - (Math.round(y) + 12)) <= 1,
            held: [...(CSS.highlights.get("held") ?? [])].map((r) => r.toString()).join(),
            caret: caret ? { x: caret.left, y: caret.top + caret.height / 2 } : null,
            marked: getSelection()?.toString() ?? "",
          };
        },
        [x, y, sOnto],
      ),
    );
  }
  // Every move: the copy says the sentence and follows the hand, the
  // sentence is faded in its draft, nothing is marked, and the caret
  // stands only while the hand is over the picked card.
  for (const [i, m] of takeSteps.entries()) {
    expect(
      m.says === taken && m.follows && m.held === taken && !!m.caret === m.onCard && m.marked === "",
      `at move ${i + 1}, over a card ${m.onCard}, the copy says "${m.says}", follows the hand ${m.follows}, the words faded "${m.held}", the caret ${JSON.stringify(m.caret)}, marked "${m.marked}"`,
    );
  }
  expect(takeSteps[0].over === false && takeSteps.at(-1).over === true, "the hand was not taken from the other card onto the picked card");
  const caretAt = takeSteps.at(-1).caret;
  expect(Math.abs(caretAt.x - between.x) <= 2 && Math.abs(caretAt.y - between.y) <= 2, `the caret stands at ${JSON.stringify(caretAt)}, not before the second sentence at ${JSON.stringify(between)}`);
  await page.evaluate(() => window.__hold("EditDraft"));
  await page.mouse.up();
  await page.keyboard.up("Shift");
  // The card says at once whose it is and how long it takes now, with the
  // save still on its way.
  const landed = await cardSays();
  expect(landed.name === "Yours" && landed.time === landed.reads, `as the sentence landed the card says ${JSON.stringify(landed)}`);
  await page.evaluate(() => window.__release("EditDraft"));
  // Where it landed, it is washed a moment, a box on each of its lines.
  expect(await page.evaluate(() => document.querySelectorAll(".pane .card.on .flash").length >= 2), "the sentence was not washed where it landed");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, editsWas);
  await settled();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.includes(` effect. ${t} Nodes that`), taken);
  expect(await page.evaluate(() => !document.querySelector(".pane .cards ~ .lifted") && !document.querySelector(".pane .cards ~ .caret")), "the copy or the caret stayed after the let go");
  expect(
    (await greyWords()).includes(taken),
    "the sentence taken is not grey in its draft",
  );
  // The keyboard is not left on the draft the sentence came from, where
  // the space bar or Enter would pick it.
  expect(await page.evaluate(() => !document.activeElement?.closest(".pane .card")), "the keyboard stayed on a card after the drag");
  // The other card was not picked by the let go.
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2"), "the drag picked another card");
  // Dragged again, past the end of the picked blurb, it moves there.
  const again = (await otherAt(taken))[1];
  const pastEnd = await page.locator(".pane .card.on .blurb").evaluate((el) => {
    const r = document.createRange();
    r.setStart(el.firstChild, el.firstChild.data.length - 1);
    r.setEnd(el.firstChild, el.firstChild.data.length);
    const box = r.getClientRects()[0];
    return { x: box.right + 4, y: (box.top + box.bottom) / 2 };
  });
  const editsAgain = await page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").length);
  await page.mouse.move(again.left + 12, (again.top + again.bottom) / 2);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.move(pastEnd.x, pastEnd.y, { steps: 6 });
  await page.mouse.up();
  await page.keyboard.up("Shift");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, editsAgain);
  await settled();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);
  expect(
    await page.evaluate((t) => document.querySelector(".pane .card.on .blurb").textContent.split(t).length === 2, taken),
    "the sentence dragged again was put in twice",
  );

  say("The sentence washed is the one under the hand and the one a press takes: over the space between two sentences on a line too, and with the hand at rest while the words change by Undo or scroll under it");
  // The words of the card under the pointer that are washed, from where
  // the first box starts to where the last ends, and whether the hand is
  // on one of the boxes.
  const washedAt = ([x, y]) => {
    const boxes = [...document.querySelectorAll(".pane .card .wash")].map((b) => b.getBoundingClientRect());
    if (boxes.length === 0) return { words: "", on: false };
    const blurb = document.querySelector(".pane .card .wash").closest(".card").querySelector(".blurb");
    const text = blurb.firstChild;
    const r = document.createRange();
    let words = "";
    for (let i = 0; i < text.data.length; i++) {
      r.setStart(text, i);
      r.setEnd(text, i + 1);
      const c = [...r.getClientRects()].at(-1);
      const [cx, cy] = [(c.left + c.right) / 2, (c.top + c.bottom) / 2];
      if (boxes.some((b) => cx > b.left + 3 && cx < b.right - 3 && cy > b.top && cy < b.bottom)) words += text.data[i];
    }
    return { words: words.trim(), on: boxes.some((b) => x >= b.left && x <= b.right && y >= b.top && y <= b.bottom) };
  };
  const ownWords = () => page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent.split(/(?<=[.]) /));
  // The space between two sentences on one line, on any card.
  const seam = await page.evaluate(() => {
    const r = document.createRange();
    for (const el of document.querySelectorAll(".pane .card .blurb")) {
      const text = el.firstChild;
      const box = (i) => (r.setStart(text, i), r.setEnd(text, i + 1), [...r.getClientRects()].at(-1));
      for (const m of text.data.matchAll(/[.] (?=[A-Z])/g)) {
        const [a, b] = [box(m.index), box(m.index + 2)];
        if (a.top === b.top) return { before: [a.left - 20, (a.top + a.bottom) / 2], at: [b.left - 1, (a.top + a.bottom) / 2] };
      }
    }
    return null;
  });
  expect(seam, "no card has two sentences on one line");
  await page.mouse.move(...seam.before);
  await page.mouse.move(...seam.at);
  const seamWash = await page.evaluate(washedAt, seam.at);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.move(seam.at[0] + 30, seam.at[1] + 4, { steps: 3 });
  const seamHeld = await page.evaluate(() => [...(CSS.highlights.get("held") ?? [])].map((r) => r.toString()).join());
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await page.keyboard.up("Shift");
  await settled();
  expect(seamWash.words && seamWash.words === seamHeld, `washed "${seamWash.words}", held "${seamHeld}"`);
  // The hand rests on the sentence at the end of the picked card, which
  // Cmd+Z puts back in the middle.
  const restOn = await page.locator(".pane .card.on .blurb").evaluate((el, w) => {
    const r = document.createRange();
    const at = el.firstChild.data.indexOf(w);
    r.setStart(el.firstChild, at);
    r.setEnd(el.firstChild, at + 3);
    const b = [...r.getClientRects()].at(-1);
    return [b.left + 4, (b.top + b.bottom) / 2];
  }, taken);
  await page.mouse.move(...restOn);
  expect((await page.evaluate(washedAt, restOn)).words === taken, "the sentence under the hand is not the one washed");
  await undo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.includes(` effect. ${t} Nodes that`), taken);
  await settled();
  const afterZ = await page.evaluate(washedAt, restOn);
  expect(afterZ.words === "" || (afterZ.on && (await ownWords()).includes(afterZ.words)), `with the hand at rest, after Cmd+Z the wash lies on "${afterZ.words}"`);
  await redo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);
  // And while the pane scrolls under it.
  const fullSize = page.viewportSize();
  await page.setViewportSize({ width: fullSize.width, height: 360 });
  // From the first line down to the last, which its last sentence is on.
  const toLast = await page.locator(".pane .card.on .blurb").evaluate((el) => {
    const r = document.createRange();
    r.selectNodeContents(el);
    const lines = [...r.getClientRects()].filter((b) => b.width > 20);
    const [a, b] = [lines[0], lines.at(-1)];
    return { hand: [b.left + 8, (a.top + a.bottom) / 2], by: b.top - a.top };
  });
  await page.mouse.move(...toLast.hand);
  expect((await page.evaluate(washedAt, toLast.hand)).words !== taken, "the first line is the last sentence's");
  await page.mouse.wheel(0, toLast.by);
  await until((by) => Math.abs(document.querySelector(".pane .body").scrollTop - by) < 1, toLast.by);
  await settled();
  const underHand = await page.evaluate(washedAt, toLast.hand);
  expect(underHand.words === taken && underHand.on, `scrolled under the hand, the wash is on "${underHand.words}"`);
  await page.setViewportSize(fullSize);
  await until(() => document.querySelector(".pane .body").scrollTop === 0);

  say("A sentence of the picked card itself drags with Shift held, as Tim chose on 21 December 2026: the sentence under the pointer is washed with or without Shift, the hand that grabs shows only with Shift, a press with Shift that does not move marks the words from the caret, held and let go of in the card it moves there and is selected with the keyboard still in the field, let go of outside the card it is removed, the copy showing the bin only while outside, the caret left where it was, Escape calls a drag off, and Cmd+Z brings back each");
  // Where words of the picked blurb stand on screen, the middle of their
  // first letter.
  const ownAt = (words) =>
    page.locator(".pane .card.on .blurb").evaluate((el, w) => {
      const text = el.firstChild;
      const at = text.data.indexOf(w);
      const r = document.createRange();
      r.setStart(text, at);
      r.setEnd(text, at + 1);
      const box = r.getClientRects()[0];
      return { x: box.left + box.width / 2, y: (box.top + box.bottom) / 2 };
    }, words);
  const washes = () => page.evaluate(() => document.querySelectorAll(".pane .card.on .wash").length);
  const ownText = () => page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent);
  const inBlurb = () => page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  const marked = () => page.evaluate(() => getSelection()?.toString() ?? "");
  const ownEdits = () => page.evaluate(() => window.__calls.filter((c) => c.name === "EditDone").length);
  const ownWas = await ownText();
  // The keyboard in the blurb, its caret before its first word.
  const ownFirst = await ownAt(ownWas.slice(0, 6));
  await page.mouse.click(ownFirst.x - 3, ownFirst.y);
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  const ownFrom = await ownAt("Readers who run");
  const ownTo = await ownAt("Nodes that");
  // Under the pointer its sentence is washed as any draft's is, with the
  // keyboard in the field and without Shift, and shows the caret's
  // I-beam until Shift is down.
  const fieldCursor = () => page.evaluate(() => getComputedStyle(document.querySelector(".pane .card.on .blurb")).cursor);
  await page.mouse.move(ownFrom.x + 20, ownFrom.y);
  expect((await washes()) >= 1, "the sentence under the pointer in the card typed in is not washed");
  expect((await fieldCursor()) === "text", `the card typed in shows the cursor ${await fieldCursor()} without Shift`);
  await page.keyboard.down("Shift");
  await page.mouse.move(ownFrom.x + 24, ownFrom.y);
  expect((await washes()) >= 1 && (await fieldCursor()) === "grab", `with Shift down the sentence is washed ${await washes()}, the cursor ${await fieldCursor()}`);
  // A press with Shift that does not move marks from the caret to it.
  const clickEdits = await ownEdits();
  await page.mouse.down();
  await page.mouse.up();
  const shiftClicked = await marked();
  expect(ownWas.startsWith(shiftClicked) && shiftClicked.length > 20 && (await inBlurb()), `Shift and a press marked "${shiftClicked}", the keyboard in the blurb ${await inBlurb()}`);
  expect((await ownEdits()) === clickEdits, "Shift and a press kept an edit");
  // Held and moved in the card.
  const moveEdits = await ownEdits();
  await page.mouse.move(ownFrom.x + 20, ownFrom.y);
  await page.mouse.down();
  const ownSteps = [];
  for (let i = 1; i <= 6; i++) {
    await page.mouse.move(ownFrom.x + 20 + ((ownTo.x - ownFrom.x - 20) * i) / 6, ownFrom.y + ((ownTo.y - ownFrom.y) * i) / 6);
    ownSteps.push(
      await page.evaluate(() => ({
        says: document.querySelector(".pane .cards ~ .lifted")?.textContent.trim() ?? "",
        bin: !!document.querySelector(".pane .cards ~ .lifted .bin"),
        caret: !!document.querySelector(".pane .cards ~ .caret"),
        washed: document.querySelectorAll(".pane .card.on .wash.held").length,
      })),
    );
  }
  for (const [i, m] of ownSteps.entries()) {
    expect(m.says === taken && !m.bin && m.caret && m.washed >= 1, `at move ${i + 1} in the card, the copy says "${m.says}", the bin ${m.bin}, the caret ${m.caret}, the sentence held washed ${m.washed}`);
  }
  await page.mouse.up();
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, moveEdits);
  await settled();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.includes(` effect. ${t} Nodes that`), taken);
  expect((await ownText()).split(taken).length === 2, "the sentence moved in its card is there twice");
  await until((t) => document.activeElement?.getAttribute("aria-label") === "Blurb" && getSelection()?.toString() === t, taken);
  // Dragged out and called off with Escape, nothing changes.
  const offEdits = await ownEdits();
  const ownOff = await ownAt("Readers who run");
  // Out of every card: under them, where a press is on no card.
  const cardsBox = await page.locator(".pane .cards").boundingBox();
  const beside = { x: cardsBox.x, y: cardsBox.y + cardsBox.height + 4, width: cardsBox.width, height: 4 };
  expect(
    await page.evaluate(([x, y]) => !document.elementFromPoint(x, y)?.closest(".pane .card"), [beside.x + beside.width / 2, beside.y + 2]),
    "the place under the cards is on a card",
  );
  await page.mouse.move(ownOff.x + 20, ownOff.y);
  await page.mouse.down();
  await page.mouse.move(beside.x + beside.width / 2, beside.y + beside.height / 2, { steps: 6 });
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await settled();
  expect(
    (await ownEdits()) === offEdits && (await ownText()).includes(` effect. ${taken} Nodes that`) && (await page.evaluate(() => !document.querySelector(".pane .cards ~ .lifted") && !!document.querySelector(".pane .card.on"))),
    "Escape did not call the drag off with nothing changed and the story open",
  );
  // Out of every card it shows the bin, and let go of there it is
  // removed and its copy fades away.
  const ownAgain = await ownAt("Readers who run");
  const removeEdits = await ownEdits();
  await page.mouse.move(ownAgain.x + 20, ownAgain.y);
  await page.mouse.down();
  await page.mouse.move(beside.x + beside.width / 2, beside.y + beside.height / 2, { steps: 6 });
  const outside = await page.evaluate(() => ({
    bin: !!document.querySelector(".pane .cards ~ .lifted .bin"),
    caret: !!document.querySelector(".pane .cards ~ .caret"),
  }));
  expect(outside.bin && !outside.caret, `outside the cards the copy shows the bin ${outside.bin}, the caret stands ${outside.caret}`);
  await page.mouse.up();
  expect(await page.evaluate(() => !!document.querySelector(".pane .cards ~ .lifted.going")), "the sentence removed is not seen going");
  await page.keyboard.up("Shift");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, removeEdits);
  await settled();
  await until((t) => !document.querySelector(".pane .card.on .blurb")?.textContent.includes(t), taken);
  const ownLeft = await ownText();
  expect(ownLeft.includes(" effect. Nodes that") && !/ {2}/.test(ownLeft), `what is left of the blurb reads "${ownLeft}"`);
  // The keyboard stays in the field, its caret where the sentence was.
  await until(() => {
    const sel = getSelection();
    const el = document.querySelector(".pane .card.on .blurb");
    if (document.activeElement !== el || !sel?.isCollapsed) return false;
    const r = document.createRange();
    r.setStart(el, 0);
    r.setEnd(sel.focusNode, sel.focusOffset);
    return el.textContent.slice(r.toString().length).startsWith("Nodes that");
  });
  await until(() => !document.querySelector(".pane .cards ~ .lifted"));
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2"), "the drag out picked another card");
  await page.mouse.move(beside.x + 4, beside.y + 2);
  expect((await washes()) === 0, "the wash stayed once the pointer left the card");
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Blurb");
  await undo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.includes(` effect. ${t} Nodes that`), taken);
  await undo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);

  say("A sentence split in two with a full stop is two for the hand as well, whatever letter the second begins with, as the user asked on 26 December 2026: the second alone is dragged out, and Cmd+Z brings the sentence back whole");
  const half = "and the date by which to take them.";
  const comma = await ownAt(`, ${half}`);
  await page.mouse.click(comma.x, comma.y);
  await until(() => document.activeElement?.getAttribute("aria-label") === "Blurb");
  // The caret is put before or after the comma by which half of it was hit.
  await page.evaluate((w) => {
    const text = document.querySelector(".pane .card.on .blurb").firstChild;
    getSelection().setBaseAndExtent(text, text.data.indexOf(w), text, text.data.indexOf(w) + 1);
  }, `, ${half}`);
  await page.keyboard.type(".");
  await until((t) => document.querySelector(".pane .card.on .blurb").textContent.endsWith(` take there. ${t}`), half);
  const halfAt = await ownAt(half);
  await page.mouse.move(halfAt.x + 20, halfAt.y);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.move(beside.x + beside.width / 2, beside.y + beside.height / 2, { steps: 6 });
  const halfHeld = await page.evaluate(() => document.querySelector(".pane .cards ~ .lifted")?.textContent.trim());
  expect(halfHeld === half, `the hand took "${halfHeld}"`);
  await page.mouse.up();
  await page.keyboard.up("Shift");
  await until(() => document.querySelector(".pane .card.on .blurb").textContent.endsWith(" find the steps to take there."));
  await settled();
  await until(() => !document.querySelector(".pane .cards ~ .lifted"));
  await press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Blurb");
  // Typed and dragged in one go, they are taken back in one.
  await undo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);

  say("A sentence goes into any card, whatever is picked, as Tim asked on 21 December 2026: one of the card picked, dragged with Shift onto the draft beside it, goes in where it is let go of, the caret standing there on the way, and that draft is picked with the sentence, the card typed into before keeping his words, and Cmd+Z takes back the sentence and then the pick");
  const intoEdits = await ownEdits();
  const intoFrom = await ownAt("Readers who run");
  const intoTo = await page.locator(".pane .card:not(.on) .blurb").evaluate((el) => {
    const box = el.getClientRects()[0];
    return { x: box.left + 2, y: (box.top + box.bottom) / 2 };
  });
  await page.mouse.move(intoFrom.x + 20, intoFrom.y);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.move(intoTo.x, intoTo.y, { steps: 6 });
  const intoOn = await page.evaluate(() => ({
    caret: !!document.querySelector(".pane .cards ~ .caret"),
    bin: !!document.querySelector(".pane .cards ~ .lifted .bin"),
  }));
  expect(intoOn.caret && !intoOn.bin, `over the draft beside it the caret stands ${intoOn.caret}, the bin shows ${intoOn.bin}`);
  await page.mouse.up();
  await page.keyboard.up("Shift");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, intoEdits);
  await settled();
  await until(
    (t) => {
      const on = document.querySelector(".pane .card.on");
      return on === document.querySelectorAll(".pane .card")[1] && on.querySelector(".blurb")?.textContent.startsWith(`${t} `);
    },
    taken,
  );
  // The card typed into before keeps his words, as Tim asked on 21
  // December 2026: nothing goes back to the model's words by itself.
  expect(
    await page.evaluate((t) => {
      const first = document.querySelectorAll(".pane .card")[0];
      return first.getAttribute("aria-label") === "Yours" && first.querySelector(".blurb")?.textContent.endsWith(` first. ${t}`);
    }, taken),
    "the card typed into before went back to the model's words",
  );
  await undo();
  await until((t) => !document.querySelector(".pane .card.on .blurb")?.textContent.startsWith(`${t} `), taken);
  await undo();
  await until((t) => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours" && document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2"), "Cmd+Z did not bring the cards back as they were");

  say("A sentence of a draft not picked, dragged with Shift out of every card, shows the bin and is removed from its draft, which is picked with the rest of its words, as Tim asked on 21 December 2026, and Cmd+Z takes back the removing and then the pick");
  const otherWas = await page.locator(".pane .card:not(.on) .blurb").textContent();
  const otherWords = /^.*?[.](?= )/.exec(otherWas)[0];
  const [otherLine] = await otherAt(otherWords);
  const otherFrom = { x: otherLine.left + 12, y: (otherLine.top + otherLine.bottom) / 2 };
  const under = await page.locator(".pane .cards").boundingBox();
  const removeOtherEdits = await ownEdits();
  await page.mouse.move(otherFrom.x, otherFrom.y);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.move(under.x + under.width / 2, under.y + under.height + 6, { steps: 6 });
  expect(await page.evaluate(() => !!document.querySelector(".pane .cards ~ .lifted .bin") && !document.querySelector(".pane .cards ~ .caret")), "out of every card the copy of a sentence of a draft not picked shows no bin");
  await page.mouse.up();
  await page.keyboard.up("Shift");
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, removeOtherEdits);
  await settled();
  await until(
    ([w, was]) => {
      const on = document.querySelector(".pane .card.on");
      const b = on?.querySelector(".blurb")?.textContent ?? "";
      return on === document.querySelectorAll(".pane .card")[1] && !b.includes(w) && b.length < was.length;
    },
    [otherWords, otherWas],
  );
  expect(
    await page.evaluate((t) => document.querySelectorAll(".pane .card")[0].querySelector(".blurb")?.textContent.endsWith(` first. ${t}`), taken),
    "removing from a draft not picked took his words off the card typed into before",
  );
  await undo();
  await undo();
  await until((t) => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours" && document.querySelector(".pane .card.on .blurb")?.textContent.endsWith(` first. ${t}`), taken);
  expect((await page.locator(".pane .card:not(.on) .blurb").textContent()) === otherWas, "Cmd+Z did not bring back the draft's sentence");

  say("A title is dragged from one draft onto another with Shift held, as Tim asked on 30 December 2026: washed under the pointer, let go of anywhere on another card it takes the place of its title, which is washed on the way with no caret, the draft it came from keeps its own, let go of out of every card or on its own nothing changes and no bin shows, a press that does not move marks its words, onto a draft not picked it goes as well, and Cmd+Z takes each back");
  const titles = () => page.evaluate(() => [...document.querySelectorAll(".pane .card .headline")].map((h) => h.textContent));
  const blurbs = () => page.evaluate(() => [...document.querySelectorAll(".pane .card .blurb")].map((b) => b.textContent));
  const titleIs = (n, words) => until(([n, w]) => document.querySelectorAll(".pane .card .headline")[n]?.textContent === w, [n, words]);
  const titleAt = (n) =>
    page.locator(".pane .card .headline").nth(n).evaluate((el) => {
      const r = document.createRange();
      r.selectNodeContents(el);
      const box = r.getClientRects()[0];
      return { x: box.left + 12, y: (box.top + box.bottom) / 2 };
    });
  const inBlurbOf = async (n) => {
    const box = await page.locator(".pane .card .blurb").nth(n).boundingBox();
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };
  // What shows with a title in the hand: the copy, and on each card how
  // many of its washes lie over its title.
  const titleHeld = () =>
    page.evaluate(() => ({
      copy: document.querySelector(".pane .cards ~ .lifted")?.textContent.trim() ?? "",
      bin: !!document.querySelector(".pane .cards ~ .lifted .bin"),
      caret: !!document.querySelector(".pane .cards ~ .caret"),
      faded: [...(CSS.highlights.get("held") ?? [])].map((r) => r.toString()).join(),
      washed: [...document.querySelectorAll(".pane .card")].map((c) => {
        const h = c.querySelector(".headline").getBoundingClientRect();
        return [...c.querySelectorAll(".wash")].filter((w) => {
          const b = w.getBoundingClientRect();
          return b.width > 20 && b.top >= h.top - 4 && b.bottom <= h.bottom + 4;
        }).length;
      }),
    }));
  const carry = async (from, to) => {
    await page.mouse.move(from.x, from.y);
    await page.keyboard.down("Shift");
    await page.mouse.down();
    await page.mouse.move(to.x, to.y, { steps: 6 });
  };
  const drop = async () => {
    await page.mouse.up();
    await page.keyboard.up("Shift");
    await settled();
  };
  // The copy of the sentence removed before has faded.
  await until(() => !document.querySelector(".pane .cards ~ .lifted"));
  const [titlesWas, blurbsWas] = [await titles(), await blurbs()];
  expect(titlesWas.length === 2 && titlesWas[0] !== titlesWas[1], `the drafts' titles do not differ: ${JSON.stringify(titlesWas)}`);
  const titleEdits = await ownEdits();
  // Without Shift it does not drag, though it is washed.
  const otherTitle = await titleAt(1);
  await page.mouse.move(otherTitle.x, otherTitle.y);
  expect((await titleHeld()).washed[1] >= 1, "the title under the pointer is not washed");
  const titleCursor = () => page.locator(".pane .card .headline").nth(1).evaluate((h) => getComputedStyle(h).cursor);
  expect((await titleCursor()) !== "grab", "a title shows the hand that grabs without Shift");
  await page.mouse.down();
  await page.mouse.move(otherTitle.x, otherTitle.y + 60, { steps: 4 });
  expect((await titleHeld()).copy === "", "a title dragged without Shift showed its copy");
  await page.mouse.up();
  await page.evaluate(() => getSelection()?.removeAllRanges());
  // Out of every card, and back on its own, nothing would change.
  await carry(otherTitle, { x: under.x + under.width / 2, y: under.y + under.height + 6 });
  const titleOut = await titleHeld();
  expect(titleOut.copy === titlesWas[1] && titleOut.faded === titlesWas[1] && !titleOut.bin && !titleOut.caret && titleOut.washed[0] === 0, `a title out of every card shows ${JSON.stringify(titleOut)}`);
  await drop();
  await carry(otherTitle, await inBlurbOf(1));
  const titleHome = await titleHeld();
  expect(titleHome.copy === titlesWas[1] && !titleHome.caret && titleHome.washed[0] === 0, `a title over its own card shows ${JSON.stringify(titleHome)}`);
  await drop();
  expect((await ownEdits()) === titleEdits && JSON.stringify(await titles()) === JSON.stringify(titlesWas), "a title let go of where it changes nothing changed something");
  // Onto the card picked, let go of on its blurb.
  await carry(otherTitle, await inBlurbOf(0));
  const titleOn = await titleHeld();
  expect(titleOn.copy === titlesWas[1] && !titleOn.bin && !titleOn.caret && titleOn.washed[0] >= 1, `a title over another card shows ${JSON.stringify(titleOn)}`);
  await drop();
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, titleEdits);
  await settled();
  expect(JSON.stringify(await titles()) === JSON.stringify([titlesWas[1], titlesWas[1]]), `after the drop the titles are ${JSON.stringify(await titles())}`);
  expect(JSON.stringify(await blurbs()) === JSON.stringify(blurbsWas), "a title dropped changed a blurb");
  expect(await page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2" && !document.querySelector(".pane .cards ~ .lifted")), "the drop of a title picked another card or left its copy");
  await undo();
  await titleIs(0, titlesWas[0]);
  await settled();
  // The title of the card picked: a press marks its words from the caret,
  // and it goes onto the draft beside it, which is then picked.
  const mineAt = await titleAt(0);
  await page.mouse.click(mineAt.x - 14, mineAt.y);
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.mouse.move(mineAt.x + 40, mineAt.y);
  await page.keyboard.down("Shift");
  await page.mouse.down();
  await page.mouse.up();
  await page.keyboard.up("Shift");
  const titleMarked = await marked();
  expect(titleMarked.length > 2 && titlesWas[0].startsWith(titleMarked), `Shift and a press on a title marked "${titleMarked}"`);
  const ontoOther = await ownEdits();
  await carry(mineAt, await inBlurbOf(1));
  const titleOnto = await titleHeld();
  expect(titleOnto.copy === titlesWas[0] && titleOnto.washed[1] >= 1, `the picked card's title over the draft beside it shows ${JSON.stringify(titleOnto)}`);
  await drop();
  await until((n) => window.__calls.filter((c) => c.name === "EditDone").length > n, ontoOther);
  await settled();
  await until(() => document.querySelectorAll(".pane .card")[1].classList.contains("on"));
  expect(JSON.stringify([await titles(), await blurbs()]) === JSON.stringify([[titlesWas[0], titlesWas[0]], blurbsWas]), `on the draft beside it the titles are ${JSON.stringify(await titles())}`);
  await undo();
  await titleIs(1, titlesWas[1]);
  await undo();
  await until(() => document.querySelectorAll(".pane .card")[0].classList.contains("on"));
  await settled();
  expect(JSON.stringify([await titles(), await blurbs()]) === JSON.stringify([titlesWas, blurbsWas]), "Cmd+Z did not bring the titles back");

  say("A title typed and dragged off at once stays as typed on its own card, a title emptied is washed as wide as its line and takes another, and between two titles alike nothing washes and nothing changes");
  const twoAre = (a, b) => until(([a, b]) => [...document.querySelectorAll(".pane .card .headline")].map((h) => h.textContent).join("|") === `${a}|${b}`, [a, b]);
  const pickedIs = (n) => until((n) => document.querySelectorAll(".pane .card")[n].classList.contains("on"), n);
  await page.mouse.click(mineAt.x, mineAt.y);
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.evaluate(() => {
    const at = document.querySelector(".pane .card.on .headline");
    getSelection().selectAllChildren(at);
    getSelection().collapseToEnd();
  });
  await page.keyboard.type(" today");
  const typedTitle = `${titlesWas[0]} today`;
  await carry(mineAt, await inBlurbOf(1));
  await drop();
  await pickedIs(1);
  await twoAre(typedTitle, typedTitle);
  // Emptied, with the draft beside it picked.
  await page.locator(".pane .card").nth(0).click({ position: { x: 60, y: 14 } });
  await pickedIs(0);
  await settled();
  await page.locator(".pane .card .headline").nth(0).click();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Escape");
  await settled();
  await page.locator(".pane .card").nth(1).click({ position: { x: 60, y: 14 } });
  await pickedIs(1);
  await settled();
  await twoAre("", typedTitle);
  await carry(await titleAt(1), await inBlurbOf(0));
  const titleEmpty = await titleHeld();
  expect(titleEmpty.washed[0] === 1, `a title over a card with none shows ${JSON.stringify(titleEmpty)}`);
  await drop();
  await pickedIs(0);
  await twoAre(typedTitle, typedTitle);
  await settled();
  const alikeEdits = await ownEdits();
  await carry(await titleAt(1), await inBlurbOf(0));
  const titleAlike = await titleHeld();
  expect(titleAlike.copy === typedTitle && titleAlike.washed[0] === 0, `a title over one that reads the same shows ${JSON.stringify(titleAlike)}`);
  await drop();
  expect((await ownEdits()) === alikeEdits, "a title dropped on one that reads the same kept an edit");
  // Eight acts: the title typed, three picks, three titles dropped and one
  // emptied, each taken back by one press.
  for (let act = 0; act < 8; act++) {
    await undo();
    await settled();
  }
  await twoAre(...titlesWas);
  await pickedIs(0);

  say("With your own card picked, Write's split button shows Polish first, as Tim chose on 20 December 2026: W polishes your card in its place, its headline and every other card stay as they were, what the polish changed is marked on the card, the button still shows Polish, as he asked on 21 December 2026, and Cmd+Z brings your words back, then the story's place");
  const cardsNow = () => page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => `${c.getAttribute("aria-label")}: ${c.querySelector(".blurb").textContent}`));
  // The words marked as changed by a polish, as the page paints them.
  const polishMarks = () => page.evaluate(() => [...(CSS.highlights.get("polished") ?? [])].map((r) => r.toString()));
  const headlineNow = () => page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent);
  const mineHeadline = await headlineNow();
  const mineBlurb = await page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent);
  const mineCards = await cardsNow();
  expect(mineCards.length === 2, `before R there are ${mineCards.length} cards, want yours and one more to see stay`);
  // The button says what it will do, the icon of that beside it.
  // Its rule over, since the button says what a press does only then.
  const drafts = async () => {
    await until(() => !document.querySelector(".pane .head .split .rule-frame"));
    return page.evaluate(() => document.querySelector(".pane .head .split > button").textContent.trim());
  };
  // Read once the icon before has rolled out.
  const draftIcon = async () => {
    await until(() => document.querySelectorAll(".pane .head .flip svg").length === 1);
    return page.evaluate(() => document.querySelector(".pane .head .flip").getAttribute("aria-label") + (document.querySelector(".pane .head .flip .lucide-sparkles") ? ", sparkles" : ", pencil"));
  };
  const [asDraft, asPolish] = ["Write. Switch to Polish, pencil", "Polish. Switch to Write, sparkles"];
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Polish");
  const polishesWas = await page.evaluate(() => window.__calls.filter((c) => c.name === "Polish").length);
  await press("w");
  await until((n) => window.__calls.filter((c) => c.name === "Polish").length > n, polishesWas);
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith("It reads as one."));
  await settled();
  const polishedNow = await cardsNow();
  expect(
    polishedNow[0] === `Yours: ${mineBlurb} It reads as one.` && polishedNow[1] === mineCards[1] && polishedNow.length === 2,
    `after W the cards are ${JSON.stringify(polishedNow)}, want the polish in place of your words and the rest as it was: ${JSON.stringify(mineCards)}`,
  );
  expect((await headlineNow()) === mineHeadline, `the polish made your headline ${await headlineNow()}, want ${mineHeadline}`);
  expect((await drafts()) === "Polish" && (await draftIcon()) === asPolish, `with the polish on your card the button says ${await drafts()}, its icon ${await draftIcon()}`);
  const marksNow = await polishMarks();
  expect(marksNow.includes("It reads as one.") && !marksNow.some((m) => m.includes(mineBlurb.slice(0, 20))), `the polish marks ${JSON.stringify(marksNow)}, want the words it added and none it kept`);
  await undo();
  await until((b) => document.querySelector(".pane .card.on .blurb")?.textContent === b, mineBlurb);
  expect(JSON.stringify(await cardsNow()) === JSON.stringify(mineCards), "Cmd+Z did not bring back your card as it was");
  expect((await polishMarks()).length === 0, "your words brought back are still marked");
  expect((await drafts()) === "Polish" && (await draftIcon()) === asPolish, `your card back, the button says ${await drafts()}, its icon ${await draftIcon()}`);
  // Its place among the stories worked on.
  await undo();
  await undo();
  await until((t) => document.querySelector(".pane .card.on .blurb")?.textContent.includes(` effect. ${t} Nodes that`), taken);
  await settled();
  expect((await polishMarks()).length === 0, "your words from before the polish are marked as if it had changed them");
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await until((t) => ![...(CSS.highlights.get("repeated") ?? [])].some((r) => r.toString() === t), taken);
  await briefIs(first);

  // The story open stands on top of the brief, where a press of its
  // Research or Write put it.
  const openOnTop = () => until(() => !!document.querySelector(".today .rows .row")?.classList.contains("open"));

  say("Write is a split button on every story, as Tim asked on 21 December 2026: with a draft of the model's picked it shows Write, one click on its icon, left of the word, turns it over to Polish and the icon stays under the pointer, W then polishes that draft in its place, Yours with its switch to the Original, the marks stay as its words are read and go once it is typed into, the button stays on Polish, and Cmd+Z brings the draft back, then the story's place");
  expect((await drafts()) === "Write" && (await draftIcon()) === asDraft, `with a draft picked the button says ${await drafts()}, its icon ${await draftIcon()}`);
  const draftHeadline = await headlineNow();
  const draftBlurb = await page.evaluate(() => document.querySelector(".pane .card.on .blurb").textContent);
  const draftsBefore = await cardsNow();
  const pickAim = async (aim) => {
    await page.locator(".pane .head .flip").click();
    await until((a) => document.querySelector(".pane .head .split > button")?.textContent.trim() === a, aim);
  };
  const iconStood = await iconStands(page, ".pane .head .split");
  await pickAim("Polish");
  const iconNow = await iconStands(page, ".pane .head .split");
  expect(iconStood.startsWith("left ") && iconNow === iconStood, `turned over to Polish, the icon stands ${iconNow}, and stood ${iconStood}, want it left of the word and still`);
  const polishedBefore = await page.evaluate(() => window.__calls.filter((c) => c.name === "Polish").length);
  await press("w");
  await until((n) => window.__calls.filter((c) => c.name === "Polish").length > n, polishedBefore);
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith("It reads as one."));
  await settled();
  const draftPolished = await cardsNow();
  expect(
    draftPolished[0] === `Yours: ${draftBlurb} It reads as one.` && draftPolished[1] === draftsBefore[1] && draftPolished.length === 2,
    `after W the cards are ${JSON.stringify(draftPolished)}, want the polish in place of the draft and the rest as it was: ${JSON.stringify(draftsBefore)}`,
  );
  expect((await headlineNow()) === draftHeadline, `the polish made the draft's headline ${await headlineNow()}, want ${draftHeadline}`);
  expect((await drafts()) === "Polish", `with the draft polished the button says ${await drafts()}`);
  // The Original has nothing of the polish to mark, and Yours has again.
  await page.locator(".pane .card.on .swap", { hasText: "Original" }).click();
  await until((b) => document.querySelector(".pane .card.on .blurb")?.textContent === b, draftBlurb);
  await settled();
  expect((await polishMarks()).length === 0, "the Original is marked with what the polish changed");
  await undo();
  await until(() => document.querySelector(".pane .card.on .blurb")?.textContent.endsWith("It reads as one."));
  await settled();
  expect((await polishMarks()).includes("It reads as one."), "Yours shown again, what the polish changed is no longer marked");
  await openOnTop();
  // Typed into, the card is Tim's work again, and the marks go.
  await press("e");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.keyboard.type("!");
  expect((await polishMarks()).length === 0, "typed into, the card still marks what the polish changed");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Headline");
  await settled();
  await undo();
  await until(() => !document.querySelector(".pane .card.on .headline")?.textContent.endsWith("!"));
  await undo();
  await until(() => ![...document.querySelectorAll(".pane .card .blurb")].some((b) => b.textContent.endsWith("It reads as one.")));
  await undo();
  await briefIs(first);
  // Back to Write, which the steps after it press.
  await pickAim("Write");

  say("R redrafts with the note as what to change, and Cmd+Z takes the redraft back");
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.type("shorter");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  // What the story's mark goes through, seen as it happens: it drafts,
  // its ring fills, the mark bounces, and it is back at rest.
  // The story moves to the top of the brief as R is pressed, as Tim
  // asked on 19 December 2026, so the mark is read afresh from the row
  // open each time the list changes.
  await page.evaluate(() => {
    window.__mark = [];
    const note = () => {
      const mark = document.querySelector(".today .row.open .mark");
      if (!mark) return;
      const fill = mark.querySelector(".fill");
      const bounce = mark.classList.contains("bounce");
      const now = !mark.classList.contains("working") ? "rest" : fill && bounce ? "fill and bounce" : fill || bounce ? "half" : "drafting";
      if (window.__mark.at(-1) !== now) window.__mark.push(now);
    };
    window.__marking = new MutationObserver(note);
    window.__marking.observe(document.querySelector(".today .rows"), { subtree: true, attributes: true, childList: true });
  });
  const writeWent = await lineEnds(page, ".pane .head .split");
  await press("w");
  await until(() => document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  expect(await page.evaluate(() => window.__calls.some((c) => c.name === "Redraft" && c.args?.[1] === "shorter")), "Redraft was not asked with the note");
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Write");
  expect(/^Writing, .*fades, Write$/.test(await writeWent()), `the line of Write and the button went ${await writeWent()}`);

  say("Its mark showed the drafting, filled, gave its little bounce, and is at rest again");
  await until(() => window.__mark.at(-1) === "rest");
  const went = await page.evaluate(() => (window.__marking.disconnect(), window.__mark.join()));
  expect(went === "drafting,fill and bounce,rest", `the mark went ${went}`);
  // R put the story on top of the brief, the only one worked on, since
  // the app's own research of the three had ended, and its drafts
  // landing kept it there, the latest finished. It stays there while
  // its drafts are taken back.
  await openOnTop();
  await undo();
  await until(() => !document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  await briefIs([second, ...first.filter((h) => h !== second)]);
  await undo();
  await briefIs(first);

  say("S researches the story open, its button says Researching meanwhile, it drafts the story from what research found as its note asks, though it has drafts, and Cmd+Z takes those drafts back");
  const researchWent = await lineEnds(page, ".pane .head > button", 2);
  await press("r");
  await until(() => document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  expect(await page.evaluate(() => window.__calls.some((c) => c.name === "Research")), "Research was not asked");
  await until(() => [...document.querySelectorAll(".pane .head button")].some((b) => b.textContent.trim() === "Research" && !b.disabled));
  expect(/^Researching, .*whole, fades, Research$/.test(await researchWent()), `the line of Research and the button went ${await researchWent()}`);
  await undo();
  await until(() => !document.querySelector(".pane .card.on .headline")?.textContent.startsWith("Shorter: "));
  // Cmd+Z again takes back its place among the stories worked on.
  await undo();
  await briefIs(first);

  say("R reads the pages the note links to, and a link it could not read is said under the note until Cmd+Z takes the redraft back");
  const gone = " https://example.org/gone";
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("End");
  await page.keyboard.type(gone);
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  expect(await page.evaluate(() => !document.querySelector('.pane [aria-label="Links not read"]')), "a link is said unread before R");
  await press("w");
  await until(() => document.querySelector('.pane [aria-label="Links not read"] li')?.textContent === "Not read: https://example.org/gone: the walk reads no page");
  await undo();
  await until(() => !document.querySelector('.pane [aria-label="Links not read"]'));
  // Cmd+Z again takes back its place among the stories worked on.
  await undo();
  await briefIs(first);
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("End");
  for (let i = 0; i < gone.length; i++) await page.keyboard.press("Backspace");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");

  say("R on a story whose note asks two things says in the list of what research did, and nowhere else on the pane, what became of each, a line for the question and a line for its answer, until Cmd+Z takes the research back");
  const asks = " Say who pays for the devnet and who runs it, see https://example.org/runs";
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("End");
  await page.keyboard.type(asks);
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  const inPane = () => page.evaluate(() => document.querySelector(".pane")?.textContent.includes("Not found"));
  await press("r");
  // While it runs the line says run 1, and 1 run once its drafts landed.
  await until(() => /^Research · 1 run/.test(document.querySelector('.pane [aria-label="Research"] .said')?.textContent ?? ""));
  expect(!(await inPane()), "a question with no answer is said on the pane with the list closed");
  await page.locator('.pane [aria-label="Research"] button.head').click();
  // Two rows each, every one as high as any other, a long sentence too.
  const researchRows = () => page.evaluate(() => [...document.querySelectorAll('.pane [aria-label="Research"] .history .row')].map((r) => [r.querySelector(".words").textContent.trim(), r.getBoundingClientRect().height]));
  const told = await researchRows();
  const ofNote = told.map(([words]) => words).join(" | ");
  expect(
    ofNote.includes("Who runs the devnet? | The foundation, with six client teams | Who pays for the devnet? | Not found") && told.every(([, high]) => high === 24),
    `the list says of the note ${JSON.stringify(told)}`,
  );
  // The headline names something, so why it happened was asked in its words, and
  // the walk's model finds no reason.
  expect(ofNote.includes("Why do Execution clients ship their fork-ready releases? | Not found"), `the list says of the reason ${JSON.stringify(told)}`);
  // Nothing the model writes of its own over the facts is made any more, as the
  // user chose on 28 December 2026, so the list has no row of it.
  expect(!ofNote.includes("Background for a newcomer") && !ofNote.includes("How do the facts connect?"), `the list says what is no longer made: ${JSON.stringify(told)}`);

  // The Mac paints a long line up to 2 px wider than it measured it, which no
  // browser here does, so what is held is the room behind the words, issue
  // 761: 4 px before they are cut, and what follows them not moved by it.
  const cutOff = await page.evaluate(() =>
    [...document.querySelectorAll('.pane [aria-label="Research"] :is(.said, .history .name, .history .page)')].flatMap((el) => {
      const words = document.createRange();
      words.selectNodeContents(el);
      const end = words.getBoundingClientRect().right;
      const room = el.getBoundingClientRect().right - end;
      const gap = el.nextElementSibling ? el.nextElementSibling.getBoundingClientRect().left - end - (parseFloat(getComputedStyle(el.parentElement).columnGap) || 0) : 0;
      return el.scrollWidth <= el.clientWidth && room > 3.9 && Math.abs(gap) < 0.1 ? [] : [{ words: el.textContent, room, gap }];
    }),
  );
  expect(cutOff.length === 0, `the log of research cuts off ${JSON.stringify(cutOff)}`);

  say("A click on an answer opens the whole sentence and its page in a bubble, and one on a question the words of the note it was made from, no row moves, keys pressed in it do nothing to the story, and Escape closes it alone");
  const answer = page.locator('.pane [aria-label="Research"] .history .brief', { hasText: "The foundation, with six" });
  await answer.click();
  await until(() => document.querySelector('[aria-label="The whole answer"]'));
  const bubble = await page.evaluate(() => {
    const b = document.querySelector('[aria-label="The whole answer"]');
    const box = b.getBoundingClientRect();
    return { says: b.querySelector("p").textContent, link: b.querySelector("button").textContent, inside: box.left >= 0 && box.right <= innerWidth && box.top >= 0 && box.bottom <= innerHeight, cut: b.scrollWidth > b.clientWidth };
  });
  expect(
    bubble.says.startsWith("The support team of the foundation runs the devnet") && bubble.says.endsWith("every week.") && bubble.link === "example.org/runs" && bubble.inside && !bubble.cut,
    `the bubble has ${JSON.stringify(bubble)}`,
  );
  expect(JSON.stringify(await researchRows()) === JSON.stringify(told), "a row moved or changed as the bubble opened");
  const beforeX = await page.evaluate(() => window.__calls.length);
  await page.keyboard.press("x");
  // One pressed as the bubble opens, before the keyboard is in it, goes to
  // the page.
  await page.evaluate(() => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: "x", bubbles: true, cancelable: true })));
  await page.locator('[aria-label="The whole answer"] .page').click();
  await until(() => window.__calls.some((c) => c.name === "OpenReadPage" && JSON.stringify(c.args).includes("example.org/runs")));
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector('[aria-label="The whole answer"]'));
  // A question opens on the words of the note it was made from.
  await page.locator('.pane [aria-label="Research"] .history .brief', { hasText: "Who runs the devnet?" }).click();
  await until(() => document.querySelector('[aria-label="The whole question"]'));
  const made = await page.evaluate(() => document.querySelector('[aria-label="The whole question"]').textContent.replace(/\s+/g, " ").trim());
  expect(made.startsWith("Who runs the devnet?") && made.endsWith("From your note: “who runs it”"), `the question opens on ${made}`);
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector('[aria-label="The whole question"]'));
  const inBubble = await page.evaluate((n) => window.__calls.slice(n).map((c) => c.name).filter((name) => !["Said", "Acted", "OpenReadPage"].includes(name)), beforeX);
  expect(inBubble.length === 0 && (await page.evaluate(() => !!document.querySelector(".pane .history"))), `the bubble let through ${inBubble}, or Escape closed more than it`);
  await undo();
  await until(() => document.querySelector('.pane [aria-label="Research"] .said')?.textContent === "Research · no runs" && !document.querySelector('.pane [aria-label="Research"] .row'));
  await undo();
  await briefIs(first);
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("End");
  for (let i = 0; i < asks.length; i++) await page.keyboard.press("Backspace");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");

  say("Write picked on the icon, W leaves the card typed into as it was, Yours with its switch to the original, and writes the others, so the story keeps its number of cards");
  const cardNames = () => page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join());
  await press("e");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
  await page.keyboard.press("End");
  await page.keyboard.type(" mine");
  await page.keyboard.press("Escape");
  await settled();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  expect((await cardNames()) === "Yours,Draft 2", `before W the cards are ${await cardNames()}`);
  // Words typed into it are his own too, so Write shows Polish first,
  // and its icon turns it over to Write.
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Polish");
  await page.locator(".pane .head .flip").click();
  await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Write");
  await press("w");
  await until(() => [...document.querySelectorAll(".pane .card .headline")].some((h) => h.textContent.startsWith("Shorter: ")));
  expect((await cardNames()) === "Yours,Draft 2", `after W the cards are ${await cardNames()}, want your card first and one new draft`);
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, `${second} mine`);
  await page.locator(".pane .card.on .swap", { hasText: "Original" }).click();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Original");
  await until((h) => document.querySelector(".pane .card.on .headline")?.textContent === h, second);
  expect((await cardNames()) === "Original,Draft 2", `the original put back, the cards are ${await cardNames()}`);
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await undo();
  await until(() => ![...document.querySelectorAll(".pane .card .headline")].some((h) => h.textContent.startsWith("Shorter: ")));
  // Cmd+Z takes back its place among the stories worked on, then the words.
  await undo();
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("Drafts that land while a card is typed into leave the keyboard where it is, issue 498: every letter goes on into the card, none is a key of Today's, the words stand on a card of their own over the new drafts, and with only the caret in a card it stays there too");
  const handIn = () => page.evaluate(() => [document.activeElement?.getAttribute("aria-label"), document.activeElement?.textContent]);
  // Presses R with the model held, puts the keyboard in the card picked,
  // types into it, and lets the drafts land.
  const landOn = async (typed) => {
    // W does what its button says, nothing while that still says Writing.
    await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() !== "Writing");
    await fetch(new URL("/model/hold", url), { method: "POST" });
    await page.keyboard.press("w");
    await until(() => document.querySelector(".pane .head .split > button")?.textContent.trim() === "Writing");
    await page.keyboard.press("e");
    await until(() => document.activeElement?.getAttribute("aria-label") === "Headline");
    await page.keyboard.type(typed);
    await fetch(new URL("/model/release", url), { method: "POST" });
  };
  await press("2");
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 2");
  const typedOver = await page.evaluate(() => document.querySelector(".pane .card.on .headline").textContent);
  // The words are still on their way to Go as the drafts land, so it
  // hears of them only once it has picked another draft.
  await page.evaluate(() => window.__hold("EditDraft"));
  const keptFrom = await page.evaluate(() => window.__calls.length);
  await landOn(" now");
  // The first of the new drafts is picked meanwhile, and its card says it
  // holds his words.
  await until(() => [...document.querySelectorAll(".pane .card")].map((c) => c.getAttribute("aria-label")).join() === "Yours,Draft 2");
  await page.keyboard.type(" qed");
  expect((await handIn()).join() === `Headline,${typedOver} now qed`, `as the drafts landed the keyboard was in ${(await handIn()).join()}`);
  await page.evaluate(() => window.__release("EditDraft"));
  await until(() => document.querySelectorAll(".pane .card").length === 3 && document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Yours");
  await page.keyboard.type(" xyz");
  expect((await handIn()).join() === `Headline,${typedOver} now qed xyz`, `once the words were kept the keyboard was in ${(await handIn()).join()}`);
  await page.keyboard.press("Escape");
  await settled();
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, `${typedOver} now qed xyz`);
  expect((await cardNames()) === "Yours,Draft 1,Draft 2", `with the words kept the cards are ${await cardNames()}`);
  const keptAs = await page.evaluate((n) => window.__calls.slice(n).filter((c) => c.name === "EditDraft").map((c) => c.args), keptFrom);
  expect(keptAs.length > 0 && keptAs.every((a) => a[3].startsWith(typedOver) && a[4] !== ""), `the card was kept as ${JSON.stringify(keptAs)}`);
  // The typing, the drafts, the place among the stories worked on, and
  // the pick.
  for (let i = 0; i < 4; i++) await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);
  // Left and typed into again before Go logged the leaving, the card keeps
  // the new words too, and so it does when its pane goes under the hand.
  await press("e");
  await page.evaluate(() => window.__hold("EditDone"));
  await page.keyboard.type(" and");
  await page.keyboard.press("Escape");
  await until(() => window.__calls.findLast((c) => c.name !== "Said").name === "EditDone");
  await page.keyboard.press("e");
  await page.keyboard.type(" on");
  await page.evaluate(() => window.__release("EditDone"));
  await settled();
  await until(() => document.querySelector(".today .rows .row.open .headline")?.textContent.endsWith(" and on"));
  expect((await handIn())[1].endsWith(" and on"), `left and typed into again, the card reads ${(await handIn())[1]}`);
  await page.keyboard.type(" out");
  await page.evaluate(() => document.querySelector(".today .rows .row:not(.open)").click());
  await settled();
  await until(() => [...document.querySelectorAll(".today .rows .row .headline")].some((h) => h.textContent.endsWith(" and on out")));
  await page.locator(".today .rows .row", { hasText: " and on out" }).click();
  await until(() => document.querySelector(".pane .card.on .headline")?.textContent.endsWith(" and on out"));
  await settled();
  await undo();
  await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);
  await landOn("");
  await until(() => document.activeElement?.textContent.startsWith("Shorter: "));
  await page.keyboard.type(" q");
  const [where, says] = await handIn();
  expect(where === "Headline" && says.startsWith("Shorter: ") && says.endsWith(" q"), `with the caret alone in the card, the drafts landed and the keyboard is in ${where}, ${says}`);
  await page.keyboard.press("Escape");
  await settled();
  for (let i = 0; i < 3; i++) await undo();
  await until(() => document.querySelector(".pane .card.on")?.getAttribute("aria-label") === "Draft 1");
  await briefIs(first);

  say("A story in Rejected drafted with W stays in Rejected and goes on top of it the moment W is pressed, the first story there worked on, as Tim chose on 19 December 2026, not done, Today pulses in the sidebar while its drafts are written and Sources does not, until they land, its drafts fill in there, the pane stays on it, J goes on from where it stood, and Cmd+Z takes its place back");
  await tab("left out");
  await page.locator(".today .row", { hasText: "Close call: wallet" }).click();
  await openIs("Close call: wallet adds passkeys");
  await until(() => document.querySelector(".pane .sources .pill")?.textContent.trim() === "example.org");
  expect(await page.evaluate(() => !!document.querySelector(".pane h2.headline .link")), "the headline of a story with no drafts is no link");
  // Its drafts' place holds as many cards waiting for them as a round
  // writes, the two R brings below.
  const waiting = () => page.evaluate(() => [...document.querySelectorAll(".pane .card.waiting .wait")].map((w) => w.textContent.trim()));
  const waitingSay = await waiting();
  // Each says only that, in its middle, with no dot and no name, and the
  // headline over them is as large as the rows', as Tim asked on 15
  // December 2026.
  const waitingLook = await page.evaluate(() => {
    const card = document.querySelector(".pane .card.waiting");
    const c = card.getBoundingClientRect();
    const w = card.querySelector(".wait").getBoundingClientRect();
    const size = (q) => parseFloat(getComputedStyle(document.querySelector(q)).fontSize);
    return { marks: card.querySelectorAll(".dot, .name").length, off: Math.abs(c.top + c.height / 2 - (w.top + w.height / 2)), headline: size(".pane h2.headline"), row: size(".today .rows .row .headline") };
  });
  expect(waitingLook.marks === 0 && waitingLook.off <= 1, `a card waiting has ${waitingLook.marks} marks and its words ${waitingLook.off} px off its middle`);
  expect(waitingLook.headline === waitingLook.row, `the pane's headline is ${waitingLook.headline} px beside rows of ${waitingLook.row}`);
  expect(waitingSay.length === 2 && waitingSay.every((w) => w === "Not written yet"), `the cards waiting say ${JSON.stringify(waitingSay)}`);
  const tabCount = (name) => page.evaluate((name) => Number(document.querySelector(`.today .tabs [data-tab="${name}"] .count`)?.textContent), name);
  const inRejected = await tabCount("left out");
  const inBrief = await tabCount("brief");
  const stood = await shownRows();
  const at = stood.findIndex((h) => h.startsWith("Close call: wallet"));
  const tookItsPlace = stood[at + 1] ?? stood[at - 1];
  // While the model writes, the story is on top of Rejected already, and
  // the cards waiting say Writing and breathe, with no rule along their
  // foot, as Tim asked on 17 December 2026.
  // The model held on the Go side, so Write's call stays out until it
  // is let go, and nothing waits for the calls to settle meanwhile.
  await fetch(new URL("/model/hold", url), { method: "POST" });
  await page.keyboard.press("w");
  await until(() => document.querySelector(".today .rows .row .headline")?.textContent.startsWith("Close call: wallet"));
  await countIs("left out", inRejected);
  await countIs("brief", inBrief);
  await until(() => document.querySelectorAll(".pane .card.waiting").length === 2 && [...document.querySelectorAll(".pane .card.waiting")].every((c) => c.querySelector(".wait")?.textContent.trim() === "Writing" && c.classList.contains("breathing") && !c.querySelector(".rule-frame")));
  // Today pulses in the sidebar while the story is drafted, and Sources,
  // which reads nothing now, does not, as Tim asked on 16 December 2026.
  const pulsing = await page.evaluate(() => ["Today", "Sources"].map((p) => !!document.querySelector(`aside [aria-label="${p}"] .dot.busy`)));
  expect(pulsing[0] && !pulsing[1], `while Write ran, Today and Sources pulsed ${JSON.stringify(pulsing)}`);
  // The pane stays on the story, its row open on top of Rejected, and J
  // goes on from where it stood there, to the story that took its place,
  // not to the story under it now, while the model still writes.
  expect(
    await page.evaluate(() => !!document.querySelector(".today .rows .row.open .headline")?.textContent.startsWith("Close call: wallet")),
    "the story drafted is not open in Rejected",
  );
  await page.keyboard.press("j");
  await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, tookItsPlace);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  await until(() => !document.querySelector('aside [aria-label="Today"] .dot.busy'));
  await countIs("left out", inRejected);
  await countIs("brief", inBrief);
  // It is headed by its first draft, not done, and says nothing of what
  // was asked over its cards.
  await page.locator(".today .row", { hasText: "Close call: wallet" }).click();
  await until(() => document.querySelector(".pane .headline")?.textContent.startsWith("Close call: wallet"));
  await until(() => document.querySelectorAll(".pane .card").length === 2);
  expect(await page.evaluate(() => !document.querySelector(".pane .head button[aria-pressed='true']")), "the story drafted in Rejected is marked done or rejected");
  expect(await page.evaluate(() => !document.querySelector(".pane .asked")), "the redraft says what was asked over the cards");
  // Its first drafts are no act, so Cmd+Z takes back its place.
  await undo();
  await until((stood) => [...document.querySelectorAll(".today .rows .row .headline")].map((h) => h.textContent.split(":")[0]).join() === stood.map((h) => h.split(":")[0]).join() && document.querySelectorAll(".today .rows .row").length === stood.length, stood);
  await countIs("left out", inRejected);
  await countIs("brief", inBrief);
  await page.locator(".today .rows .row", { hasText: "Close call: wallet" }).click();
  await until(() => document.querySelector(".today .rows .row.open .headline")?.textContent.startsWith("Close call: wallet"));

  say("Write and Research pressed again while they run ask first, opening on keeping the work, Escape keeps it running, and Stop says Stopping in the frame it is clicked in, stops the work at once with no toast, and Cmd+Z takes back the story's place");
  // The pane's acts by their word, and what each button says now.
  const act = (word) => page.evaluate((word) => [...document.querySelectorAll(".pane .head button")].find((b) => b.querySelector(".word")?.textContent.trim().startsWith(word))?.querySelector(".word")?.textContent.trim() ?? null, word);
  // The box asks with the safe answer first and focused, and Stop last,
  // in the colour of a warning.
  const box = () =>
    page.evaluate(() => {
      const d = document.querySelector("dialog[open]");
      if (!d) return null;
      const buttons = [...d.querySelectorAll(".buttons button")];
      return { title: d.querySelector("h2")?.textContent, buttons: buttons.map((b) => b.textContent.trim()).join(), focused: document.activeElement?.textContent.trim(), danger: buttons.at(-1)?.classList.contains("danger") };
    });
  // Stop clicked inside the page, and the button's word read each frame
  // from that one on, while the stop is on its way to the Go side.
  const stopFrames = (word) =>
    page.evaluate(
      (word) =>
        new Promise((done) => {
          window.__hold("StopStory");
          const read = () => [...document.querySelectorAll(".pane .head button .word")].map((w) => w.textContent.trim()).find((w) => w.startsWith(word) || w === "Stopping") ?? "(none)";
          const out = [];
          [...document.querySelectorAll("dialog[open] .buttons button")].at(-1).click();
          const tick = () => {
            out.push(read());
            out.length < 4 ? requestAnimationFrame(tick) : done(out);
          };
          requestAnimationFrame(tick);
        }),
      word,
    );
  const toastsBefore = await page.evaluate(() => document.querySelectorAll(".toasts .toast").length);
  // What the pane shows of the story's drafts, which a stop leaves as
  // they were.
  const paneCards = () => page.evaluate(() => [...document.querySelectorAll(".pane .card")].map((c) => c.querySelector(".headline, .wait")?.textContent.trim()).join("|"));
  const cardsBefore = await paneCards();
  await fetch(new URL("/model/hold", url), { method: "POST" });
  await page.keyboard.press("w");
  await until(() => document.querySelector(".today .rows .row .headline")?.textContent.startsWith("Close call: wallet"));
  await until(() => [...document.querySelectorAll(".pane .head button .word")].some((w) => w.textContent.trim() === "Writing"));
  expect(await page.evaluate(() => document.querySelector(".pane .head .flip").disabled), "the icon beside Writing takes a click while it drafts");
  await page.keyboard.press("w");
  await until(() => !!document.querySelector("dialog[open]"));
  const drafting = await box();
  expect(
    drafting.title === "Stop the writing?" && drafting.buttons === "Keep writing,Stop" && drafting.focused === "Keep writing" && drafting.danger,
    `Write pressed again asks ${JSON.stringify(drafting)}`,
  );
  say("Every button of the box stands inside it, clear of its edge");
  expect(
    await page.evaluate(() => {
      const dialog = document.querySelector("dialog");
      const box = dialog?.getBoundingClientRect();
      const pad = dialog ? parseFloat(getComputedStyle(dialog).paddingRight) : 0;
      const buttons = [...(dialog?.querySelectorAll("button") ?? [])].map((b) => b.getBoundingClientRect());
      return !!box && buttons.length > 1 && buttons.every((b) => b.left >= box.left + pad - 0.5 && b.right <= box.right - pad + 0.5);
    }),
    "a button of the box runs into or past its edge",
  );
  say("The box fits a short window, what it says scrolls and its buttons stay in sight");
  await page.setViewportSize({ width: 1000, height: 200 });
  expect(
    await page.evaluate(() => {
      const dialog = document.querySelector("dialog");
      const last = [...(dialog?.querySelectorAll("button") ?? [])].at(-1)?.getBoundingClientRect();
      const box = dialog?.getBoundingClientRect();
      const body = dialog?.querySelector(".body");
      return !!last && !!box && !!body && box.top >= 0 && box.bottom <= innerHeight && last.bottom <= box.bottom && body.scrollHeight > body.clientHeight;
    }),
    "the box or its buttons run out of a short window, or what it says does not scroll",
  );
  say("The box sits on a whole pixel in the middle of the window, whatever the window's size, issue #30");
  for (const [width, height] of [
    [1001, 801],
    [1280, 799],
    [999, 640],
    [1280, 800],
  ]) {
    await page.setViewportSize({ width, height });
    const at = await page.evaluate(() => {
      const box = document.querySelector("dialog")?.getBoundingClientRect();
      return box && { top: box.top, left: box.left, high: (innerHeight - box.height) / 2, wide: (innerWidth - box.width) / 2 };
    });
    expect(
      !!at && Number.isInteger(at.top) && Number.isInteger(at.left) && Math.abs(at.top - at.high) <= 1 && Math.abs(at.left - at.wide) <= 1,
      `in a window of ${width} by ${height} the box is at ${JSON.stringify(at)}, not on a whole pixel in the middle`,
    );
  }
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector("dialog[open]"));
  expect((await act("Writing")) === "Writing", `Escape left Write saying ${await act("Writing")}`);
  await page.locator(".pane .head button", { hasText: "Writing" }).click();
  await until(() => !!document.querySelector("dialog[open]"));
  const draftStop = await stopFrames("Writing");
  expect(draftStop.every((w) => w === "Stopping"), `after Stop Write said ${draftStop.join()}, want Stopping from the frame of the click`);
  await page.evaluate(() => window.__release("StopStory"));
  await until(() => [...document.querySelectorAll(".pane .head button")].some((b) => b.querySelector(".word")?.textContent.trim() === "Write" && !b.disabled));
  expect(await page.evaluate(() => window.__calls.some((c) => c.name === "StopStory")), "StopStory was not asked");
  expect((await paneCards()) === cardsBefore, `the story stopped shows ${await paneCards()}, want ${cardsBefore}`);

  // Research says Researching to the end of its turn, and the line at
  // the foot of the pane says the step at work, Writing once it writes
  // the drafts from what it found, the model held there, as Tim asked
  // on 17 December 2026. Research is double-clicked, as a hand may: the
  // second click of the pair, with its detail 2, starts nothing and asks
  // nothing, issue 341.
  const researchesBefore = await page.evaluate(() => window.__calls.filter((c) => c.name === "Research").length);
  await page.evaluate(() => {
    const button = [...document.querySelectorAll(".pane .head button")].find((b) => b.querySelector(".word")?.textContent.trim() === "Research");
    button.click();
    button.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 2 }));
    button.dispatchEvent(new MouseEvent("dblclick", { bubbles: true, cancelable: true, detail: 2 }));
  });
  // Both clicks land in one task, so the frame that shows Researching
  // would show the box a second press asked for too. The model is held,
  // so nothing settles here.
  await until(() => [...document.querySelectorAll(".pane .head button .word")][2]?.textContent.trim() === "Researching");
  expect(!(await page.evaluate(() => !!document.querySelector("dialog[open]"))), "the second click of a double click on Research asked to stop it");
  expect((await page.evaluate(() => window.__calls.filter((c) => c.name === "Research").length)) === researchesBefore + 1, "a double click on Research asked for it more than once");
  const researchAct = () => page.evaluate(() => [...document.querySelectorAll(".pane .head button .word")][2]?.textContent.trim());
  await until(() => /· Writing$/.test(document.querySelector(".pane .research .said")?.textContent ?? ""));
  expect((await researchAct()) === "Researching", `while it drafted, Research said ${await researchAct()}`);
  // Open, the line's top row is the step at work, with its pulsing dot
  // and the time it began.
  await page.locator('.pane [aria-label="Research"] button.head').click();
  const step = await page.evaluate(() => {
    const r = document.querySelector('.pane [aria-label="Research"] .history .row');
    return { kind: r?.classList.contains("now"), busy: !!r?.querySelector(".mark.busy"), time: r?.querySelector(".time")?.textContent, words: r?.querySelector(".words")?.textContent };
  });
  expect(step.kind && step.busy && /^\d\d:\d\d$/.test(step.time ?? "") && step.words === "Writing", `the step at work showed ${JSON.stringify(step)}`);
  await page.locator('.pane [aria-label="Research"] button.head').click();
  const draftAct = await page.evaluate(() => {
    const b = [...document.querySelectorAll(".pane .head button")].filter((b) => b.querySelector(".word"))[3];
    return { words: b?.querySelector(".word")?.textContent.trim(), off: b?.disabled };
  });
  expect(draftAct.words === "Write" && draftAct.off, `while Research drafted, Write showed ${JSON.stringify(draftAct)}`);
  await page.locator(".pane .head button", { hasText: await researchAct() }).first().click();
  await until(() => !!document.querySelector("dialog[open]"));
  const researching = await box();
  expect(
    researching.title === "Stop the research?" && researching.buttons === "Keep researching,Stop" && researching.focused === "Keep researching" && researching.danger,
    `Research pressed again asks ${JSON.stringify(researching)}`,
  );
  const researchStop = await stopFrames("Research");
  expect(researchStop.every((w) => w === "Stopping"), `after Stop Research said ${researchStop.join()}, want Stopping from the frame of the click`);
  // Stopped, its rule fills no further and ends from where it stands.
  const stopWent = await lineEnds(page, ".pane .head > button", 2);
  await page.evaluate(() => window.__release("StopStory"));
  await until(() => [...document.querySelectorAll(".pane .head button")].some((b) => b.querySelector(".word")?.textContent.trim() === "Research" && !b.disabled));
  expect((await stopWent()) === "short, fades, Research", `after Stop the line of Research and the button went ${await stopWent()}`);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  expect((await paneCards()) === cardsBefore, `after the research stopped the story shows ${await paneCards()}, want ${cardsBefore}`);
  const toastsAfter = await page.evaluate(() => document.querySelectorAll(".toasts .toast").length);
  expect(toastsAfter === toastsBefore, `stopping by hand brought ${toastsAfter - toastsBefore} toasts`);
  await undo();
  await countIs("brief", inBrief);
  await countIs("left out", inRejected);
  await tab("left out");
  await page.locator(".today .rows .row", { hasText: "Close call: wallet" }).click();
  await until(() => document.querySelector(".today .rows .row.open .headline")?.textContent.startsWith("Close call: wallet"));

  say("A story of your own: Cmd+N adds it under the tab shown, its note is its prompt, W drafts it where it is, A takes it into the brief, its links are its sources, New story under the list shows with the pointer on it and goes when it leaves or while a new story is being added, Remove takes one away, and one left empty goes");
  const wallet = await open();
  await tab("queued");
  const queued = await tabCount("queued");
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await countIs("queued", queued + 1);
  expect(await page.evaluate(() => !!document.querySelector(".pane .head button") && [...document.querySelectorAll(".pane .head button")].some((b) => b.textContent.trim() === "Remove")), "the new story offers no Remove");
  // Its row is called by the note as it is typed, with the save held on
  // its way, as Tim asked on 24 December 2026. New story stays out of
  // sight until he is done. Its first source comes once the note is left,
  // since the row of them would push the note down under the hand.
  const noteAt = () => page.evaluate(() => Math.round(document.querySelector('.pane [aria-label="Note"]').getBoundingClientRect().top));
  const noteWas = await noteAt();
  await page.evaluate(() => window.__hold("Note"));
  await page.keyboard.type("Wanted: https://example.org/yours");
  expect((await page.evaluate(() => document.querySelector(".today .rows .row.open .headline").textContent)) === "Wanted: https://example.org/yours", "the row is not called by the note as it is typed");
  const storiesRead = await callsOf("Story");
  await page.evaluate(() => window.__release("Note"));
  await until((n) => window.__calls.filter((c) => c.name === "Story").length > n, storiesRead);
  await settled();
  expect((await noteAt()) === noteWas, `the note moved from ${noteWas} to ${await noteAt()} px as it was typed into`);
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  const pillsAre = (want) => until((want) => [...document.querySelectorAll(".pane .sources .pill")].map((p) => p.textContent.trim()).join() === want, want);
  await pillsAre("example.org");
  // From then on its sources follow the note while it is typed.
  await press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Control+End");
  const another = " https://example.net/two";
  await page.keyboard.type(another);
  await pillsAre("example.org,example.net");
  for (let i = 0; i < another.length; i++) await page.keyboard.press("Backspace");
  await pillsAre("example.org");
  expect(await page.evaluate(() => document.activeElement?.getAttribute("aria-label") === "Note"), "the sources followed only once the note was left");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await until(() => [...document.querySelectorAll(".today .rows .row .headline")].some((h) => h.textContent === "Wanted: https://example.org/yours"));
  await press("w");
  await until(() => document.querySelectorAll(".pane .card").length === 2);
  await until(() => document.querySelector(".pane .sources .pill")?.textContent.trim() === "example.org");
  // Drafted, it stays in Queued, as every story drafted there does, as
  // Tim chose on 19 December 2026, and A takes it into the brief.
  await countIs("queued", queued + 1);
  await countIs("brief", inBrief);
  await press("a");
  await countIs("queued", queued);
  await countIs("brief", inBrief + 1);
  // A story of your own is removed, not rejected: its pane says Remove,
  // X takes it away to no list, and Cmd+Z brings it back.
  // Write says so again once its rule has ended.
  await until(() => [...document.querySelectorAll(".pane .head button:not(.flip)")].map((b) => b.textContent.trim()).join() === "Queue,Remove,Research,Write,Done,");
  const rejected = await page.evaluate(() => document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent);
  // The pane keeps its head as it gives way to the next story, every
  // frame of it.
  await watch();
  await held(() => page.keyboard.press("x"));
  await countIs("brief", inBrief);
  // Today told of the act comes as an event, not as the answer of a
  // call, so the calls can be settled before the pane has heard it:
  // the walk waits for the next story in the pane, then reads the frames.
  await until(() => window.__frames.at(-1)?.buttons === "Queue,Reject,Research,Write,Done");
  const xs = await watched();
  const headless = xs.filter((f) => f.buttons === "");
  expect(headless.length === 0, `as X removed the story of your own the pane drew ${JSON.stringify(headless[0])} in ${headless.length} frames`);
  expect(xs.at(-1).buttons === "Queue,Reject,Research,Write,Done", `after X the pane shows ${JSON.stringify(xs.at(-1))}, not the story that took its place`);
  expect(
    (await page.evaluate(() => document.querySelector('.today .tabs [data-tab="left out"] .count')?.textContent)) === rejected,
    "the story of your own went to Rejected",
  );
  await undo();
  await countIs("brief", inBrief + 1);
  // The slot is looked at under Brief, as an empty list shows it for good.
  await tab("brief");
  // New story waits out of sight under the list, the pointer over the
  // list too, until the pointer is on it, and a click on it adds a story
  // as Cmd+N does.
  await page.mouse.move(300, 300);
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "0");
  const slot = await page.locator(".today .slot").boundingBox();
  const onSlot = [Math.round(slot.x + slot.width / 2), Math.round(slot.y + slot.height / 2)];
  await page.mouse.move(...onSlot);
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "1");
  // It goes when the pointer leaves, also where WebKit on a Mac keeps it
  // hovered, as Tim saw on 14 December 2026: the app going to the back
  // with the pointer on it. And a leave puts it away, with a move landing
  // where the last one did bringing nothing back, as no hand made it. The
  // real pointer stays on the slot here, so :hover would keep it.
  await page.evaluate(() => window.dispatchEvent(new Event("blur")));
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "0");
  await page.mouse.move(300, 300);
  await page.mouse.move(...onSlot);
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "1");
  await page.evaluate(([x, y]) => {
    const slot = document.querySelector(".today .slot");
    slot.dispatchEvent(new PointerEvent("pointerleave", { clientX: x, clientY: innerHeight + 4 }));
    slot.dispatchEvent(new PointerEvent("pointermove", { bubbles: true, clientX: x, clientY: y }));
  }, onSlot);
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "0");
  expect(
    await page.evaluate(() => !document.querySelector(".today .slot").classList.contains("on")),
    "New story came back with the pointer gone",
  );
  await page.mouse.move(300, 300);
  await page.mouse.move(...onSlot);
  await until(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "1");
  const cameFrom = await page.evaluate(() => document.querySelector(".today .rows .row.open")?.dataset.id);
  const cameFromSays = await open();
  expect(!!cameFrom && !!cameFromSays, "no story is open to come back to");
  const rowOpenIs = (id) => until((id) => document.querySelector(".today .rows .row.open")?.dataset.id === id, id);
  await page.mouse.click(...onSlot);
  await settled();
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await countIs("brief", inBrief + 2);
  // While the new story is still called New story, the slot stays out
  // of sight and takes no click, the pointer that pressed it still and
  // then on it again, as Tim asked on 17 December 2026.
  const slotIs = (shows) =>
    until((shows) => {
      const slot = document.querySelector(".today .slot");
      return getComputedStyle(slot).opacity === (shows ? "1" : "0") && slot.disabled === !shows;
    }, shows);
  const pointAtSlot = async () => {
    const at = await page.locator(".today .slot").boundingBox();
    await page.mouse.move(Math.round(at.x + at.width / 2), Math.round(at.y + at.height / 2));
  };
  await slotIs(false);
  await pointAtSlot();
  await settled();
  expect(
    await page.evaluate(() => getComputedStyle(document.querySelector(".today .slot")).opacity === "0"),
    "New story under the list showed while a new story was being added",
  );
  await page.mouse.move(700, 300);
  // Pressed by accident, one Escape brings back the story he was at, the
  // keyboard out of the note at once, and New story is gone, as Tim asked
  // on 27 December 2026.
  await page.keyboard.press("Escape");
  expect(await page.evaluate(() => document.activeElement === document.body), "one Escape in an empty New story left the keyboard in its note");
  await rowOpenIs(cameFrom);
  await openIs(cameFromSays);
  await countIs("brief", inBrief + 1);
  // From the email's preview, back to the preview over the same story.
  await press("p");
  const previewUp = () => page.getByRole("region", { name: "Preview", exact: true }).waitFor();
  await previewUp();
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Escape");
  await previewUp();
  await rowOpenIs(cameFrom);
  await countIs("brief", inBrief + 1);
  await press("p");
  await openIs(cameFromSays);
  // One chosen and left before it came, its pane never shown, goes too.
  await page.evaluate(() => window.__hold("Story"));
  await page.keyboard.press("Meta+n");
  await countIs("brief", inBrief + 2);
  await until(() => window.__calls.findLast((c) => c.name !== "Said")?.name === "Story");
  await page.keyboard.press("Escape");
  await page.evaluate(() => window.__release("Story"));
  await settled();
  // Taken back, Brief counts one fewer once Today is told so.
  await countIs("brief", inBrief + 1);
  // One left for the preview goes too, the preview stays, and closing it
  // shows the story that took its place, not the one gone, issue 472.
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.getByRole("button", { name: "Preview", exact: true }).click();
  await settled();
  await countIs("brief", inBrief + 1);
  await until(() => document.querySelector(".today .rows .row.open .headline:not(.untitled)"));
  await page.getByRole("region", { name: "Preview", exact: true }).waitFor();
  await press("p");
  await page.getByRole("region", { name: "Story", exact: true }).waitFor();
  const [rowSays, paneSays] = await page.evaluate(() => [".today .rows .row.open .headline", ".today .pane .headline"].map((s) => document.querySelector(s)?.textContent.trim()));
  expect(!!rowSays && paneSays === rowSays, `after the preview closed the row open says ${rowSays}, the pane ${paneSays}`);
  // Written in, it is a story, no longer one being added, and the slot
  // shows again with the pointer on it. X takes it away.
  await page.mouse.move(700, 300);
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await slotIs(false);
  await page.keyboard.type("Mine");
  await page.keyboard.press("Escape");
  await until(() => document.querySelector(".today .rows .row.open .headline")?.textContent === "Mine");
  await pointAtSlot();
  await slotIs(true);
  await page.mouse.move(700, 300);
  await press("x");
  await countIs("brief", inBrief + 1);
  // One dictated into is not empty while its words are being written
  // down: Escape leaves the note, a second one does nothing, and the
  // words land in it.
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.evaluate(() => window.__hold("StopListening"));
  await page.locator(".pane .dictate").click();
  await micSays("Stop");
  const stopsWere = await stops();
  await page.locator(".pane .dictate").click();
  await until((n) => window.__calls.filter((c) => c.name === "StopListening").length > n, stopsWere);
  await page.keyboard.press("n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Escape");
  expect(await page.evaluate(() => document.activeElement === document.body), "Escape did not leave a note whose words are being written down");
  await page.keyboard.press("Escape");
  await page.evaluate(() => window.__release("StopListening"));
  await until(() => document.querySelector(".today .rows .row.open .headline")?.textContent.startsWith("Every operator has to act on it."));
  await countIs("brief", inBrief + 2);
  // The words put the keyboard back in the note.
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Escape");
  await press("x");
  await countIs("brief", inBrief + 1);
  // Left while its words are being written down, it is no story left as it
  // came: it waits for them and stays, issue 672.
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.evaluate(() => window.__hold("StopListening"));
  await page.locator(".pane .dictate").click();
  await micSays("Stop");
  await page.locator(".pane .dictate").click();
  await micSays("Writing");
  await page.locator(".today .rows .row:not(:has(.headline.untitled))").first().click();
  await until(() => !document.querySelector(".today .rows .row.open .headline.untitled"));
  await page.evaluate(() => window.__release("StopListening"));
  await until((words) => [...document.querySelectorAll(".today .rows .row .headline")].some((h) => h.textContent.startsWith(words)), heard);
  await settled();
  await countIs("brief", inBrief + 2);
  await page.locator(".today .rows .row", { hasText: heard }).locator(".headline").click();
  await until((words) => document.querySelector(".pane textarea")?.value === words, heard);
  await press("x");
  await countIs("brief", inBrief + 1);
  // An empty one marked done and left behind is no story being added:
  // with another story open, the slot shows and adds.
  await press("Meta+n");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.locator(".pane .head .done").click();
  await settled();
  // Done put it on top of the brief, so another story is opened.
  await page.locator(".today .rows .row:not(:has(.headline.untitled))").first().click();
  await until(() => !document.querySelector(".today .rows .row.open .headline.untitled"));
  await pointAtSlot();
  await slotIs(true);
  await page.mouse.move(700, 300);
  if (await page.locator(".today .rows .row .headline.untitled").count()) {
    await page.locator(".today .rows .row", { has: page.locator(".headline.untitled") }).click();
    await until(() => !!document.querySelector(".today .rows .row.open .headline.untitled"));
    await press("x");
  }
  await countIs("brief", inBrief + 1);
  await tab("left out");
  await page.locator(".today .row", { hasText: wallet }).click();
  await openIs(wallet);

  say("A key chosen in Settings is the one Today hears: Note on O, N then does nothing, and its arrow gives N back");
  const drafted = await open();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.getByRole("button", { name: "Note: N" }).click();
  await until(() => document.querySelector(".says .muted")?.textContent === "Note waits for its new key. Esc keeps N.");
  await press("o");
  await page.getByRole("button", { name: "Note: O" }).waitFor();
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);
  await openIs(drafted);
  await press("n");
  expect(await page.evaluate(() => document.activeElement?.getAttribute("aria-label") !== "Note"), "N still puts the keyboard in the note");
  await press("o");
  await until(() => document.activeElement?.getAttribute("aria-label") === "Note");
  await page.keyboard.press("Escape");
  await until(() => document.activeElement?.getAttribute("aria-label") !== "Note");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Settings", exact: true }).click();
  await page.mouse.move(700, 300);
  await page.getByRole("button", { name: "Note back to N" }).click();
  await page.getByRole("button", { name: "Note: N" }).waitFor();
  expect(await page.evaluate(() => window.__calls.filter((c) => c.name === "SetShortcuts").length === 2), "the keys were not kept twice, once chosen and once given back");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.mouse.move(700, 300);
  await openIs(drafted);

  say("Research pressed on a second story while the first researches waits its turn, as Tim chose on 17 December 2026: its button says 1st in line, its row's mark shows 1 in a still ring, narrow its Research square shows 1, and Research pressed again takes it out of the line with no box. Brief's tab says how many are in the line inside its ring, and the minutes left. The first, once done, keeps a dot on its mark for researched before, and the line at the foot of its pane says how many runs, and opens on what each did");
  // The pane's Research, the third of its acts, and the open row's mark.
  const research = () =>
    page.evaluate(() => {
      const b = [...document.querySelectorAll(".pane .head > button")][2];
      const mark = document.querySelector(".today .rows .row.open .mark");
      return {
        words: b?.querySelector(".word")?.textContent.trim(),
        rule: !!b?.querySelector(".rule-frame"),
        waits: !!mark?.classList.contains("waits"),
        place: mark?.querySelector(".place")?.textContent ?? "",
        dot: !!mark?.querySelector(".dot"),
        label: mark?.getAttribute("aria-label") ?? "",
      };
    });
  // What the tabs say of the line, where in the window each name stands and
  // how wide each tab is.
  const tabsNow = () =>
    page.evaluate(() => {
      const tabs = [...document.querySelectorAll(".today .tabs [data-tab]")];
      const seen = (el, box) => !!el && el.getBoundingClientRect().top < box.bottom && el.getBoundingClientRect().right <= box.right;
      return {
        at: tabs.flatMap((t) => [t.getBoundingClientRect().width, t.querySelector(".words").getBoundingClientRect().left]),
        says: tabs.map((t) => ({ count: t.querySelector(".place")?.textContent ?? "", left: seen(t.querySelector(".time"), t.getBoundingClientRect()) ? parseInt(t.querySelector(".time").textContent) : 0 })),
        cut: tabs[0].parentElement.scrollWidth - tabs[0].parentElement.clientWidth,
      };
    });
  const stands = (now, was) => now.cut === 0 && now.at.every((x, i) => Math.abs(x - was.at[i]) < 0.5);
  // Two stories of the brief, so neither moves to another tab.
  await tab("brief");
  // A research is said to take 40 minutes, so what the walk itself takes
  // changes no answer: two take more than one does, and one never more.
  await fetch(new URL("/usual/40", url), { method: "POST" });
  const noLine = await tabsNow();
  expect(noLine.says.every((t) => t.count === "" && t.left === 0), `with no research the tabs say ${JSON.stringify(noLine.says)}`);
  // Its drafts change its headline, so it is found again by its id.
  const researchedFirst = await page.evaluate(() => document.querySelector(".today .rows .row")?.dataset.id);
  await page.locator(`.today .rows .row[data-id="${researchedFirst}"]`).click();
  await until((id) => document.querySelector(".today .rows .row.open")?.dataset.id === id, researchedFirst);
  await settled();
  await fetch(new URL("/model/hold", url), { method: "POST" });
  // The model held, the calls wait, so no key here waits for them to
  // settle.
  await page.keyboard.press("r");
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "Researching");
  await page.keyboard.press("j");
  await until((id) => document.querySelector(".today .rows .row.open")?.dataset.id !== id, researchedFirst);
  await until(() => {
    const row = document.querySelector(".today .rows .row.open .headline")?.textContent;
    return !!row && document.querySelector(".pane .headline")?.textContent === row && !!document.querySelector(".pane .card");
  });
  // Every word Research shows from the press on is kept, so a frame
  // of Researching before 1st in line, Tim's flicker of 17 December
  // 2026, fails here.
  await page.evaluate(() => {
    const said = (window.__researchSaid = []);
    const word = () => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim();
    said.push(word());
    new MutationObserver(() => said.at(-1) !== word() && said.push(word())).observe(document.querySelector(".pane .head"), { subtree: true, childList: true, characterData: true });
  });
  await page.keyboard.press("r");
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "1st in line");
  const said = await page.evaluate(() => window.__researchSaid);
  expect(!said.includes("Researching"), `Research showed ${JSON.stringify(said)} on its way to 1st in line`);
  // The words say it, with no rule, as Tim asked on 17 December 2026.
  await until(() => ![...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".rule-frame"));
  const inLine = await research();
  expect(!inLine.rule && inLine.waits && inLine.place === "1" && !inLine.dot && inLine.label === "1st in line", `the story in line showed ${JSON.stringify(inLine)}`);
  // Brief's tab says how many are in the line inside its running ring, and
  // the minutes until the last is ready, as Tim asked on 28 December 2026.
  // No name moves and no tab changes its width.
  await until(() => document.querySelector('.today .tabs [data-tab="brief"] .place')?.textContent === "2");
  const twoInLine = await tabsNow();
  expect(twoInLine.says[0].left > 40 && twoInLine.says[0].left <= 80 && twoInLine.says[1].count === "", `with two in the line the tabs say ${JSON.stringify(twoInLine.says)}`);
  expect(stands(twoInLine, noLine), `with two in the line the tabs stand at ${JSON.stringify(twoInLine)}, and stood at ${JSON.stringify(noLine)}`);
  // The panel of the sidebar has a row for each of them and says the same
  // minutes once, as the user chose on 30 December 2026. Its rings are the
  // buttons: under the pointer they show the square, the one at work asks in
  // the box, and the one in line leaves it at once and says so everywhere.
  await page.mouse.move(4, 120);
  const works = page.getByRole("button", { name: "Today, at work", exact: true });
  await works.click();
  const inPanel = page.getByLabel("What Today works on", { exact: true });
  await inPanel.waitFor();
  const minutes = `${twoInLine.says[0].left} min`;
  const panelHeads = await inPanel.locator("h3").allInnerTexts();
  expect(panelHeads[0].replace(/\s+/g, " ") === `Now About ${minutes} left` && panelHeads[1] === "Next", `the panel is headed ${JSON.stringify(panelHeads)}, want ${minutes} once`);
  expect((await works.innerText()).startsWith(minutes), `beside the ring stands ${await works.innerText()}, want ${minutes}`);
  const atWork = inPanel.getByRole("button", { name: "Stop", exact: true });
  const waits = inPanel.getByRole("button", { name: "Take out of the line", exact: true });
  const squares = () => inPanel.locator(".square").count();
  expect((await atWork.count()) === 1 && (await waits.count()) === 1 && (await squares()) === 0, "at rest a ring of the panel shows its square, or a story has no row of its own");
  expect(await inPanel.evaluate((p) => p === document.activeElement), "the keyboard went to a button of the panel as it opened, whose Return stops work");
  // A panel that closes under the pointer leaves no square for the next time.
  await waits.hover();
  await page.keyboard.press("Escape");
  await inPanel.waitFor({ state: "detached" });
  await page.mouse.move(4, 120);
  // A button of the sidebar that has the focus loses it to the press on the
  // ring: the sidebar has to stay under the pointer for the click to land.
  await page.evaluate(() => document.querySelector("aside .glyph").focus());
  await works.click();
  await inPanel.waitFor();
  expect((await squares()) === 0, "the square of the panel closed before stands in a ring with no pointer on it");
  await atWork.hover();
  expect((await atWork.locator(".square").count()) === 1 && (await squares()) === 1, "the ring under the pointer shows no square");
  await atWork.click();
  const keeps = page.locator("dialog[open] button", { hasText: "Keep researching" });
  await keeps.click();
  await inPanel.waitFor({ state: "detached" });
  await page.mouse.move(700, 300);
  await page.mouse.move(4, 120);
  await works.click();
  await waits.click();
  await waits.waitFor({ state: "detached" });
  expect((await atWork.count()) === 1, "taking a story out of the line ended the research at work");
  await page.keyboard.press("Escape");
  await inPanel.waitFor({ state: "detached" });
  await page.mouse.move(700, 300);
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "Research");
  await page.keyboard.press("r");
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "1st in line");
  // Narrow, the pane's acts are squares, and Research's says the place
  // in place of its icon, as Tim chose on 17 December 2026.
  const paneEdge = page.getByRole("separator", { name: "Width of the story" });
  await paneEdge.focus();
  await page.keyboard.press("End");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "30");
  const square = await page.evaluate(() => {
    const b = [...document.querySelectorAll(".pane .head > button")][2];
    const place = b?.querySelector(".place");
    return { place: place?.textContent.trim() ?? "", shown: !!place && place.getBoundingClientRect().width > 1, icon: !!b?.querySelector(":scope > svg") && b.querySelector(":scope > svg").getBoundingClientRect().width > 1 };
  });
  expect(square.place === "1" && square.shown && !square.icon, `narrow, the Research square of the story in line showed ${JSON.stringify(square)}`);
  await paneEdge.focus();
  await page.keyboard.press("Home");
  await until(() => document.querySelector(".pane .edge")?.getAttribute("aria-valuenow") === "50");
  // Pressed again, it leaves the line at once, with no box, since
  // nothing is done yet that a stop would lose.
  await page.locator(".pane .head > button", { hasText: "1st in line" }).click();
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "Research");
  const leftLine = await research();
  const boxed = await page.evaluate(() => !!document.querySelector("dialog[open]"));
  expect(!leftLine.waits && leftLine.place === "" && !boxed, `the story taken out of the line showed ${JSON.stringify(leftLine)}, a box: ${boxed}`);
  const oneInLine = await tabsNow();
  expect(oneInLine.says[0].count === "1" && oneInLine.says[0].left > 0 && oneInLine.says[0].left <= 40 && stands(oneInLine, noLine), `with one left in the line the tabs say ${JSON.stringify(oneInLine)}`);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  await page.locator(`.today .rows .row[data-id="${researchedFirst}"]`).click();
  await until((id) => document.querySelector(".today .rows .row.open")?.dataset.id === id, researchedFirst);
  await until(() => [...document.querySelectorAll(".pane .head > button")][2]?.querySelector(".word")?.textContent.trim() === "Research");
  await until(() => !!document.querySelector(".today .rows .row.open .mark .dot"));
  await until(() => !document.querySelector(".today .tabs .place, .today .tabs .left"));
  // The tick and the dot wear the ground of the rows in both themes, as
  // Tim asked on 22 December 2026.
  const inks = await page.evaluate(() => {
    const root = document.documentElement;
    const was = root.dataset.theme;
    const row = document.querySelector(".today .rows .row.open");
    const read = ["light", "dark"].map((theme) => {
      root.dataset.theme = theme;
      return {
        rows: getComputedStyle(row.closest(".card")).backgroundColor,
        dot: getComputedStyle(row.querySelector(".mark .dot")).fill,
        tick: getComputedStyle(row.querySelector(".mark .tick")).stroke,
      };
    });
    if (was === undefined) delete root.dataset.theme;
    else root.dataset.theme = was;
    return read;
  });
  expect(
    inks[0].rows !== inks[1].rows && inks.every((c) => c.dot === c.rows && c.tick === c.rows),
    `the tick and the dot are not the ground of the rows: ${JSON.stringify(inks)}`,
  );
  // The line at the foot of the pane says it, and opens on
  // what each run did, the newest first, a run's start at its foot.
  const researchBox = () =>
    page.evaluate(() => {
      const b = document.querySelector('.pane [aria-label="Research"]');
      return { line: b?.querySelector(".said")?.textContent, rows: [...(b?.querySelectorAll(".history .row") ?? [])].map((r) => r.className.replace(/svelte-\S+/g, "").trim()) };
    });
  const closed = await researchBox();
  expect(/^Research · \d+ runs? · /.test(closed.line ?? "") && closed.rows.length === 0, `the research line showed ${JSON.stringify(closed)}`);
  await page.locator('.pane [aria-label="Research"] button').click();
  const opened = await researchBox();
  expect(opened.rows[0] === "row drafted" && opened.rows.at(-1) === "row start" && opened.rows.includes("row start"), `the research line opened on ${JSON.stringify(opened)}`);
  // The news of this story names nothing to ask why of, so nobody asked it and
  // nothing says that it was not found, as the user asked on 30 December 2026.
  // What joins its facts is no row any more.
  const reason = await page.evaluate(() => ({
    asked: document.body.textContent.includes("Why did") || document.body.textContent.includes("Why do"),
    joins: [...document.querySelectorAll('.pane [aria-label="Research"] .history .row')].some((r) => r.textContent.includes("How do the facts connect?")),
  }));
  expect(!reason.asked && !reason.joins, `a story whose news names nothing to ask why of showed ${JSON.stringify(reason)}`);
  // A page it read opens in the browser.
  await page.locator('.pane [aria-label="Research"] .history .page').first().click();
  await until(() => window.__calls.some((c) => c.name === "OpenReadPage"));

  say("A press on the empty mark of a row starts the story's research with no pane opened or changed, as Tim asked on 23 December 2026, a second story waits its turn, pressed again it leaves the line at once, and research at work asks in the box, which names the story. Under the hand the mark shows what it does. Done, by its button and D, does nothing meanwhile, a double click is one press, and a tick is no control");
  // The two rows pressed: neither done, the first not the one open.
  const markOf = (id) => page.locator(`.today .rows .row[data-id="${id}"] .mark`);
  const openNow = () => page.evaluate(() => document.querySelector(".today .rows .row.open")?.dataset.id);
  const [byMark, inLineByMark] = await page.evaluate(() =>
    [...document.querySelectorAll(".today .rows .row:not(.open)")].filter((r) => !r.querySelector(".mark.done")).map((r) => r.dataset.id),
  );
  const openBefore = await openNow();
  const researchedBefore = await callsOf("Research");
  // Under the hand, at rest, it shows the flask, and nothing before.
  expect((await markOf(byMark).locator(".flask").count()) === 0, "a mark no hand was on shows what it does");
  await markOf(byMark).hover();
  expect(await markOf(byMark).locator(".flask svg").isVisible(), "the mark under the hand shows no flask");
  await fetch(new URL("/model/hold", url), { method: "POST" });
  // A double click, whose first press sends the row up its list, so the
  // second may land on another's mark.
  await markOf(byMark).dblclick();
  await until((id) => !!document.querySelector(`.today .rows .row[data-id="${id}"] .mark.working`), byMark);
  // The hand has not moved since, so no mark shows what a press does,
  // though a row stands under the still pointer.
  expect((await page.locator(".today .rows .mark .flask, .today .rows .mark .square").count()) === 0, "a mark pressed goes on showing what a press does, with the hand still");
  await markOf(inLineByMark).click();
  await until((id) => document.querySelector(`.today .rows .row[data-id="${id}"] .mark .place`)?.textContent === "1", inLineByMark);
  expect((await callsOf("Research")) === researchedBefore + 2, `two marks pressed asked for ${(await callsOf("Research")) - researchedBefore} researches`);
  expect((await openNow()) === openBefore, "a press on a mark opened its story");
  // In line, a press takes it out with no box, and its ring never runs on
  // the way, since nothing ran.
  await page.evaluate((id) => {
    const mark = document.querySelector(`.today .rows .row[data-id="${id}"] .mark`);
    window.__ran = false;
    new MutationObserver(() => (window.__ran ||= mark.classList.contains("working"))).observe(mark, { attributes: true, attributeFilter: ["class"] });
  }, inLineByMark);
  await markOf(inLineByMark).click();
  await until((id) => !document.querySelector(`.today .rows .row[data-id="${id}"] .mark.waits`), inLineByMark);
  expect(!(await page.evaluate(() => !!document.querySelector("dialog[open]"))), "a story taken out of the line asked in the box");
  await until((id) => document.querySelector(`.today .rows .row[data-id="${id}"] .mark`)?.getAttribute("aria-label") !== "Researching" && !document.querySelector(`.today .rows .row[data-id="${id}"] .mark[aria-label="Stopping"]`), inLineByMark);
  expect(!(await page.evaluate(() => window.__ran)), "the mark of a story taken out of the line ran as if it was worked on");
  // Done waits while the story is researched, by the button and the key.
  await page.locator(`.today .rows .row[data-id="${byMark}"] .headline`).click();
  await until((id) => document.querySelector(".pane")?.dataset.of === `story ${id}`, byMark);
  expect(await page.locator('.pane .head button[data-log="Done"]').isDisabled(), "Done takes a press while the story is researched");
  const acceptedBefore = await callsOf("Accept");
  await page.keyboard.press("d");
  // At work, a press asks, and the box names the story of the mark.
  const itsHeadline = await page.locator(`.today .rows .row[data-id="${byMark}"] .headline`).textContent();
  await markOf(byMark).click();
  await until(() => !!document.querySelector("dialog[open]"));
  const markBox = await page.evaluate(() => ({ title: document.querySelector("dialog[open] h2")?.textContent, story: document.querySelector("dialog[open] .story")?.textContent }));
  expect(markBox.title === "Stop the research?" && markBox.story === itsHeadline, `the mark pressed at work asked ${JSON.stringify(markBox)}`);
  // Until the stop is through, a press on the mark does nothing: it opens
  // no story and asks nothing.
  await page.evaluate(() => window.__hold("StopStory"));
  await page.locator("dialog[open] button", { hasText: "Stop" }).last().click();
  await until((id) => document.querySelector(`.today .rows .row[data-id="${id}"] .mark`)?.getAttribute("aria-label") === "Stopping", byMark);
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".pane"));
  await markOf(byMark).click();
  const whileStopping = await page.evaluate(() => ({ pane: !!document.querySelector(".pane"), box: !!document.querySelector("dialog[open]"), open: !!document.querySelector(".today.open") }));
  expect(!whileStopping.pane && !whileStopping.box && !whileStopping.open, `the mark pressed while its research stops showed ${JSON.stringify(whileStopping)}`);
  await page.evaluate(() => window.__release("StopStory"));
  await until((id) => !document.querySelector("dialog[open]") && !document.querySelector(`.today .rows .row[data-id="${id}"] .mark.working`), byMark);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  expect((await callsOf("Accept")) === acceptedBefore, "D marked a story done while it was researched");
  // Its work over, D marks it done, and its tick is no
  // control: a press there is the row's.
  await page.locator(`.today .rows .row[data-id="${byMark}"] .headline`).click();
  await until((id) => document.querySelector(".pane")?.dataset.of === `story ${id}`, byMark);
  await press("d");
  await until((id) => !!document.querySelector(`.today .rows .row[data-id="${id}"] .mark.done`), byMark);
  await page.keyboard.press("Escape");
  await until(() => !document.querySelector(".pane"));
  const settledResearches = await callsOf("Research");
  await markOf(byMark).click();
  await until((id) => document.querySelector(".today .rows .row.open")?.dataset.id === id, byMark);
  expect((await callsOf("Research")) === settledResearches, "a press on a tick started research");
  // Researched again, a story done has its Done taken off, and then takes
  // none until the work has ended. R reaches into the pane, so it waits
  // for the story read into it, which the row opened alone does not say.
  await settled();
  await fetch(new URL("/model/hold", url), { method: "POST" });
  await page.keyboard.press("r");
  await until((id) => !!document.querySelector(`.today .rows .row[data-id="${id}"] .mark.working`), byMark);
  await page.keyboard.press("d");
  await until(() => {
    const b = document.querySelector('.pane .head button[data-log="Done"]');
    return b?.getAttribute("aria-pressed") === "false" && b.disabled;
  });
  await page.keyboard.press("r");
  await until(() => !!document.querySelector("dialog[open]"));
  await page.locator("dialog[open] button", { hasText: "Stop" }).last().click();
  await until((id) => !document.querySelector(`.today .rows .row[data-id="${id}"] .mark.working`), byMark);
  await fetch(new URL("/model/release", url), { method: "POST" });
  await settled();
  expect(!(await markOf(byMark).evaluate((m) => m.classList.contains("done"))), "Done taken off while researched came back");
  await page.mouse.move(700, 300);

  say("Every row says where its story came from, as Tim chose on 22 December 2026: an icon at its end in the colour of its mark, which stays when the story is done, green for news, blue for a dashboard's numbers, magenta for a post he bookmarked, Done on the pane in the same colour, and the headline ends before the icon");
  await tab("left out");
  const kindRows = () =>
    page.evaluate(() => {
      // A colour as the browser words it, to compare with one it drew.
      const token = (name) => {
        const el = document.body.appendChild(document.createElement("i"));
        el.style.color = `var(${name})`;
        const c = getComputedStyle(el).color;
        el.remove();
        return c;
      };
      const colours = { News: token("--news"), Data: token("--data"), Bookmark: token("--bookmark") };
      return [...document.querySelectorAll(".today .rows .row")].map((r) => {
        const icon = r.querySelector(".kind");
        const word = icon.getAttribute("aria-label");
        const at = icon.getBoundingClientRect();
        return {
          id: r.dataset.id,
          word,
          matches: [getComputedStyle(icon).color, getComputedStyle(r.querySelector(".mark .disc")).fill].every((c) => c === colours[word]),
          last: r.lastElementChild === icon && !!document.querySelector(icon.querySelector("use").getAttribute("href"))?.querySelector("path") && r.querySelector(".headline").getBoundingClientRect().right <= at.left,
          // The icon is 18 px in the middle of a round of 30 to press.
          whole: Number.isInteger(at.top) && at.width === 30 && at.height === 30,
        };
      });
    });
  let kinds = await kindRows();
  expect(kinds.length >= 3 && kinds.every((k) => k.word === "News" && k.matches && k.last && k.whole), `the rows of news stand as ${JSON.stringify(kinds)}`);
  const [plainStory, dataStory, markedStory] = kinds.map((k) => k.id);
  for (const [id, kind, word] of [
    [dataStory, "data", "Data"],
    [markedStory, "bookmark", "Bookmark"],
  ]) {
    const took = await fetch(new URL(`/story/${id}/${kind}`, url), { method: "POST" });
    expect(took.ok, `the story could not be made one of ${kind}`);
    await until(([id, word]) => document.querySelector(`.today .rows .row[data-id="${id}"] .kind`)?.getAttribute("aria-label") === word, [id, word]);
  }
  const wants = { [plainStory]: "News", [dataStory]: "Data", [markedStory]: "Bookmark" };
  for (const id of [plainStory, dataStory, markedStory]) {
    await page.locator(`.today .rows .row[data-id="${id}"]`).click();
    await until((id) => document.querySelector(".today .rows .row.open")?.dataset.id === id, id);
    await settled();
    await press("d");
    await until((id) => !!document.querySelector(`.today .rows .row[data-id="${id}"] .mark.done`), id);
    const done = await page.evaluate((id) => {
      const icon = document.querySelector(`.today .rows .row[data-id="${id}"] .kind`);
      return { icon: getComputedStyle(icon).color, check: getComputedStyle(document.querySelector(".pane .head .done svg")).color };
    }, id);
    kinds = await kindRows();
    const row = kinds.find((k) => k.id === id);
    expect(row.word === wants[id] && row.matches && row.last && row.whole && done.icon === done.check, `done, the story of ${wants[id]} stands as ${JSON.stringify({ row, done })}`);
    await undo();
    await until((id) => !document.querySelector(`.today .rows .row[data-id="${id}"] .mark.done`), id);
  }

  say("A click on the icon of a row shows the stories of its kind alone, kind:data in the search, on every tab, and opens no story. A second click, Escape and the cross in the search each show every kind again, as Tim asked on 22 December 2026, and Escape closes the preview and the story first, as he asked on the 29th");
  const everyKind = (await kindRows()).map((k) => k.id);
  const stories = page.locator('[aria-label="Search the stories"]');
  const icon = (id) => page.locator(`.today .rows .row[data-id="${id}"] .kind`);
  const openId = () => page.evaluate(() => document.querySelector(".today .rows .row.open")?.dataset.id ?? null);
  const showing = (ids) => until((ids) => [...document.querySelectorAll(".today .rows .row")].map((r) => r.dataset.id).join() === ids, ids.join());
  const stayed = await openId();
  expect(stayed === markedStory, `the story open is ${stayed}`);
  await icon(dataStory).click();
  await showing([dataStory]);
  expect((await stories.inputValue()) === "kind:data", `the search says ${await stories.inputValue()}`);
  const counted = await page.evaluate(() => [...document.querySelectorAll(".today .tabs .count")].map((c) => Number(c.textContent)));
  expect(counted.join() === "0,0,1", `the tabs count ${counted} stories told from numbers`);
  expect(await page.evaluate(() => document.querySelector(".pane .title, .pane .head") !== null), "the click on the icon closed the story");
  await icon(dataStory).click();
  await showing(everyKind);
  expect((await stories.inputValue()) === "" && (await openId()) === stayed, "a second click left the search or opened another story");
  // While one kind is shown its icons wear the round they have under the
  // hand, and none does otherwise.
  const round = (id) => icon(id).evaluate((el) => getComputedStyle(el).backgroundColor);
  await page.mouse.move(4, 4);
  const plain = await round(markedStory);
  await icon(markedStory).click();
  await showing([markedStory]);
  await page.mouse.move(4, 4);
  expect(plain === "rgba(0, 0, 0, 0)" && (await round(markedStory)) !== plain, `the icon's round is ${plain}, then ${await round(markedStory)}`);
  // With the preview open too, Escape takes the kind away last.
  await page.getByRole("button", { name: "Preview", exact: true }).click();
  await until(() => document.querySelector(".pane")?.getAttribute("aria-label") === "Preview");
  await press("Escape");
  await until(() => document.querySelector(".pane")?.getAttribute("aria-label") === "Story");
  expect((await stories.inputValue()) === "kind:bookmark" && (await openId()) === stayed, "the first Escape took the kind or the story away");
  await press("Escape");
  await until(() => !document.querySelector(".pane"));
  expect((await stories.inputValue()) === "kind:bookmark", "the second Escape took the kind away");
  await press("Escape");
  await showing(everyKind);
  expect((await stories.inputValue()) === "", "the third Escape left the search");
  await icon(plainStory).click();
  await showing(everyKind.filter((id) => id !== dataStory && id !== markedStory));
  // The words typed stay as Escape takes the kind away, and go with the next.
  await stories.fill("kind:data zzz");
  await until(() => document.querySelectorAll(".today .rows .row").length === 0);
  await page.locator(".today .list .bar").click({ position: { x: 4, y: 4 } });
  await press("Escape");
  expect((await stories.inputValue()) === "zzz", `Escape left ${await stories.inputValue()}`);
  await press("Escape");
  await showing(everyKind);
  await icon(dataStory).click();
  await showing([dataStory]);
  await page.locator('.today .search [aria-label="Clear"]').click();
  await showing(everyKind);

  say("A story opened from a search is closed by the first Escape, with the search and what it found as they were, and the next Escape clears the search with no click into it, as Tim asked on 29 December 2026");
  const looked = (await page.locator(`.today .rows .row[data-id="${markedStory}"] .headline`).innerText()).toLowerCase();
  await press("/");
  await page.keyboard.type(looked);
  await showing([markedStory]);
  await page.locator(`.today .rows .row[data-id="${markedStory}"]`).click();
  await until(() => document.querySelector(".pane")?.getAttribute("aria-label") === "Story");
  await settled();
  await press("Escape");
  await until(() => !document.querySelector(".pane"));
  await showing([markedStory]);
  expect((await stories.inputValue()) === looked, `the first Escape left ${await stories.inputValue()} in the search`);
  await press("Escape");
  await showing(everyKind);
  expect((await stories.inputValue()) === "", "the second Escape left the search");
  await page.locator(`.today .rows .row[data-id="${markedStory}"]`).click();
  await until(() => document.querySelector(".pane")?.getAttribute("aria-label") === "Story");
  await settled();

  say("Escape puts the story away");
  await page.locator(".today .list").click({ position: { x: 10, y: 60 } });
  await press("Escape");
  await until(() => !document.querySelector(".pane"));
  expect((await open()) === null, "the pane is still open");

  say("A source removed on Sources leaves the page Go gives at once, so it cannot come back to be removed twice, and Undo puts it back");
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.mouse.move(700, 300);
  const all = (n) => until((n) => Number(document.querySelector('[aria-label="Sources"] .tabs [data-tab="sources"] .count')?.textContent) === n, n);
  await all(1);
  // Its trash can shows while the pointer is on the row, as a person's
  // hand brings it.
  await page.locator('[aria-label="Sources"] tbody tr').first().hover();
  await page.locator('[aria-label="Sources"] tbody .bin.danger').first().click();
  await until(() => !!document.querySelector('[aria-label="Sources"] td.gone'));
  await all(0);
  // The row stays on the page through Undo: it says Removed until the
  // page read again holds it, never an empty list in between.
  await page.evaluate(() => {
    window.__emptied = false;
    const look = () => {
      if (!document.querySelector('[aria-label="Sources"] tbody tr')) window.__emptied = true;
    };
    window.__watching = new MutationObserver(look);
    window.__watching.observe(document.querySelector('[aria-label="Sources"]'), { childList: true, subtree: true });
  });
  await page.locator('[aria-label="Sources"] td.gone .back').click();
  await all(1);
  await until(() => !document.querySelector('[aria-label="Sources"] td.gone') && !!document.querySelector('[aria-label="Sources"] tbody .bin.danger'));
  await settled();
  expect(!(await page.evaluate(() => (window.__watching.disconnect(), window.__emptied))), "the list went empty for a moment after Undo");

  say("A remove Go refuses says why in a toast, whole, with Report, and the search field shows nothing of it, since the words are about the row and not about what was typed (#33): the source was removed elsewhere first, as in Tim's report of 11 December 2026");
  const goCall = (name, ...args) =>
    page.evaluate(
      ([name, args]) =>
        fetch("/call", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: `main.EtherTimes.${name}`, args }) }).then((r) => r.text()),
      [name, args],
    );
  const sourceID = JSON.parse(await goCall("Sources")).sources[0].id;
  await goCall("RemoveSource", sourceID);
  await page.locator('[aria-label="Sources"] tbody tr').first().hover();
  await page.locator('[aria-label="Sources"] tbody .bin.danger').first().click();
  const refused = `there is no source ${sourceID} to remove`;
  await until((words) => [...document.querySelectorAll(".toasts .toast .text")].some((t) => t.textContent.trim() === words), refused);
  const toast = page.locator(".toasts .toast", { hasText: refused });
  expect((await toast.getByRole("button", { name: "Report" }).count()) === 1, "the toast offers no Report");
  expect(!(await page.evaluate(() => document.querySelector('[aria-label="Sources"] .field .problem'))), "the search field says why the row's act failed");
  await toast.getByRole("button", { name: "Close" }).click();
  await goCall("PutBackSource", sourceID);
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.mouse.move(700, 300);
  await all(1);

  say("A source that was read and had nothing new for weeks is OK, in the colour of any other, is not under Failing, and says for how long only behind its mark, as Tim asked on 24 December 2026 of three X accounts that had posted nothing");
  await fetch(new URL("/sources/quiet", url), { method: "POST" });
  await page.mouse.move(4, 120);
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await page.locator('[aria-label="Sources"] tbody tr').first().hover();
  await page.locator('[aria-label="Sources"] td.health').getByRole("button", { name: /^About / }).click();
  await page.getByText(/^Nothing new for \d+ days\.$/).waitFor();
  await page.keyboard.press("Escape");
  const quiet = await page.evaluate(() => {
    const said = document.querySelector('[aria-label="Sources"] td.health button[data-column="health"]');
    const failing = document.querySelector('[aria-label="Sources"] .tabs [data-tab="failing"] .count');
    return { says: said.textContent.trim(), dot: said.querySelector(".dot").className, failing: failing?.textContent.trim() ?? "" };
  });
  expect(quiet.says === "OK" && /\bok\b/.test(quiet.dot) && (quiet.failing === "" || quiet.failing === "0"), `with nothing new for weeks a source shows ${JSON.stringify(quiet)}`);

  say("In a window 390 px wide, Sources cuts no column short but scrolls the table sideways under the source's name, which stays at the left, and the row's buttons are in the table at its end. The tabs wrap, and the search and Find take a row of their own under them, inside the window, as Tim chose on 19 December 2026. A click on a source's kind shows that kind alone, kind:feed in the search, and a second click every kind again");
  const wide = page.viewportSize();
  await page.setViewportSize({ width: 390, height: wide.height });
  await settled();
  const bar = await page.evaluate(() => {
    const at = (e) => e.getBoundingClientRect();
    const tabs = [...document.querySelectorAll('[aria-label="Sources"] .bar .tabs button')].map(at);
    const field = at(document.querySelector('[aria-label="Sources"] .bar .field'));
    const find = at([...document.querySelectorAll('[aria-label="Sources"] .bar button')].find((b) => b.textContent.trim() === "Find"));
    return {
      out: Math.max(...[...tabs, field, find].map((r) => r.right)) - innerWidth,
      under: field.top - Math.max(...tabs.map((r) => r.bottom)),
      level: Math.abs(field.top - find.top) + Math.abs(field.bottom - find.bottom),
    };
  });
  expect(bar.out <= 0, `the head of Sources runs ${bar.out} px past the window at 390 px`);
  expect(bar.under > 0 && bar.level === 0, `the search and Find are not on a row of their own under the tabs at 390 px: ${JSON.stringify(bar)}`);
  // Nothing in a column but a name is cut short: a number, a time, a
  // kind or a health is whole, its head too.
  const cut = await page.$$eval('[aria-label="Sources"] thead tr:first-child th:not(:first-child):not(.act) .words, [aria-label="Sources"] tbody td:not(.name):not(.act):not([colspan])', (cells) =>
    cells.filter((c) => c.scrollWidth > c.clientWidth).map((c) => c.textContent.trim()),
  );
  expect(cut.length === 0, `cut short at 390 px: ${cut.join(", ")}`);
  const across = await page.evaluate(() => {
    const scroller = document.querySelector('[aria-label="Sources"] .across');
    return scroller.scrollWidth - scroller.clientWidth;
  });
  expect(across > 0, "the table does not scroll sideways at 390 px");
  // Scrolled to its end, the name stays at the card's left edge and the
  // row's buttons are inside the card.
  await page.evaluate(() => {
    const scroller = document.querySelector('[aria-label="Sources"] .across');
    scroller.scrollLeft = scroller.scrollWidth;
  });
  await page.locator('[aria-label="Sources"] tbody tr').first().hover();
  const scrolled = await page.evaluate(() => {
    const table = document.querySelector('[aria-label="Sources"] .table').getBoundingClientRect();
    const name = document.querySelector('[aria-label="Sources"] tbody td.name').getBoundingClientRect();
    const buttons = [...document.querySelectorAll('[aria-label="Sources"] tbody .act button')].filter((b) => getComputedStyle(b).visibility === "visible");
    return { name: Math.round(name.left - table.left), past: Math.max(...buttons.map((b) => b.getBoundingClientRect().right)) - table.right };
  });
  expect(Math.abs(scrolled.name) <= 1, `scrolled to its end, the name stands ${scrolled.name} px from the card's left edge`);
  expect(scrolled.past <= 0, `scrolled to its end, the row's buttons end ${scrolled.past} px past the card`);
  // A name ends in an ellipsis inside its column, never cut mid-letter
  // past it.
  const pastLine = await page.$$eval('[aria-label="Sources"] tbody td.name > .typed', (names) =>
    Math.max(0, ...names.map((n) => n.getBoundingClientRect().right - n.parentElement.getBoundingClientRect().right)),
  );
  expect(pastLine <= 0, `a name runs ${pastLine} px past its column at 390 px`);
  await page.setViewportSize(wide);
  const kind = page.locator('[aria-label="Sources"] tbody button[data-column="kind"]').first();
  const its = (await kind.textContent()).trim().toLowerCase();
  const sought = page.getByLabel("Search sources");
  await kind.click();
  expect((await sought.inputValue()) === `kind:${its}`, `the search says ${await sought.inputValue()}`);
  await until(() => document.querySelector('[aria-label="Sources"] tbody button[data-column="kind"]')?.getAttribute("aria-pressed") === "true");
  await page.locator('[aria-label="Sources"] tbody button[data-column="kind"]').first().click();
  expect((await sought.inputValue()) === "", `the search still says ${await sought.inputValue()}`);
  // Escape outside the field shows every kind again too.
  await page.locator('[aria-label="Sources"] tbody button[data-column="kind"]').first().click();
  await until(() => document.querySelector('[aria-label="Sources"] tbody button[data-column="kind"]')?.getAttribute("aria-pressed") === "true");
  await page.keyboard.press("Escape");
  await until(() => document.querySelector('[aria-label="Sources"] tbody button[data-column="kind"]')?.getAttribute("aria-pressed") === "false");
  expect((await sought.inputValue()) === "", `Escape left the search saying ${await sought.inputValue()}`);

  say("A click on a source's health shows the sources that say it alone, health:ok in the search, and with a kind both at once, as Tim asked on 28 December 2026. A source paused while only those that are OK are shown says so in its place with Undo, rather than going from under the pointer, and Escape shows every source again");
  const inRow = (column) => page.locator(`[aria-label="Sources"] tbody button[data-column="${column}"]`).first();
  await inRow("health").click();
  await inRow("kind").click();
  expect((await sought.inputValue()) === `kind:${its} health:ok`, `the search says ${await sought.inputValue()}`);
  await until(() => [...document.querySelectorAll('[aria-label="Sources"] tbody button[data-column]')].every((b) => b.getAttribute("aria-pressed") === "true"));
  await inRow("kind").click();
  expect((await sought.inputValue()) === "health:ok", `with every kind again the search says ${await sought.inputValue()}`);
  await page.locator('[aria-label="Sources"] tbody tr').first().hover();
  await page.locator('[aria-label="Sources"] tbody').getByRole("button", { name: /^Pause / }).click();
  await until(() => document.querySelector('[aria-label="Sources"] td.gone')?.textContent.includes("Paused"));
  await sought.fill("health:paused");
  await until(() => document.querySelector('[aria-label="Sources"] td.gone')?.textContent.includes("Paused"));
  await page.locator('[aria-label="Sources"] td.gone .back').click();
  await until(() => !document.querySelector('[aria-label="Sources"] tbody tr'));
  await page.locator('[aria-label="Sources"] .table').hover({ position: { x: 40, y: 18 } });
  await sought.evaluate((field) => field.blur());
  await page.keyboard.press("Escape");
  await until(() => document.querySelector('[aria-label="Sources"] tbody button[data-column="health"]')?.textContent.trim() === "OK");
  expect((await sought.inputValue()) === "", `Escape left the search saying ${await sought.inputValue()}`);
  // Words typed go the same way, with the keyboard out of the field.
  await sought.fill("zzz");
  await until(() => !document.querySelector('[aria-label="Sources"] tbody tr'));
  await sought.evaluate((field) => field.blur());
  await page.keyboard.press("Escape");
  await until(() => !!document.querySelector('[aria-label="Sources"] tbody tr'));
  expect((await sought.inputValue()) === "", `Escape left the words ${await sought.inputValue()} in the search`);

  say("A source paused in a list sorted by health keeps its place until the pointer leaves the rows, and then stands with the paused. Taking a kind out of the search after a pause sorts every source again at once, with the pointer still on the rows and a key pressed");
  const pick = (selector) => page.$$eval(`[aria-label="Sources"] tbody ${selector}`, (all) => all.map((e) => e.value || e.textContent.trim()));
  const sourceNames = () => pick("td.name input");
  const rowsAre = (n) => until((n) => document.querySelectorAll('[aria-label="Sources"] tbody td.name').length === n, n);
  await sought.fill("https://x.com/afirst https://x.com/thelast");
  await page.keyboard.press("Enter");
  await rowsAre(3);
  await until(() => document.querySelector('[aria-label="Search sources"]')?.value === "");
  const healthHead = page.locator('[aria-label="Sources"] thead').getByRole("button", { name: "Health", exact: true });
  await healthHead.click();
  await healthHead.click();
  const byHealth = await sourceNames();
  const steady = page.locator('[aria-label="Sources"] tbody tr').first();
  await steady.hover();
  await steady.getByRole("button", { name: /^Pause / }).click();
  await until(() => document.querySelector('[aria-label="Sources"] tbody tr button[data-column="health"]')?.textContent.trim() === "Paused");
  await page.keyboard.press("Shift");
  expect((await sourceNames()).join() === byHealth.join(), `the source paused moved from under the pointer: ${(await sourceNames()).join()}`);
  await sought.hover();
  await until(() => document.querySelector('[aria-label="Sources"] tbody tr button[data-column="health"]')?.textContent.trim() === "New");
  await page.locator('[aria-label="Sources"] thead').getByRole("button", { name: "Source", exact: true }).click();
  const byName = await sourceNames();
  const sorts = await pick('button[data-column="kind"]');
  const other = sorts.findIndex((k) => k !== sorts[0]);
  expect(other > 0, `the sources are all of one kind, ${sorts.join()}`);
  await page.locator('[aria-label="Sources"] tbody button[data-column="kind"]').nth(other).click();
  await rowsAre(2);
  await steady.hover();
  await steady.getByRole("button", { name: /^(Pause|Resume) / }).click();
  await page.keyboard.press("Escape");
  await rowsAre(3);
  expect((await sourceNames()).join() === byName.join(), `after a pause and Escape the sources stand as ${(await sourceNames()).join()}`);
  await steady.hover();
  await steady.getByRole("button", { name: /^Resume / }).click();
  for (const left of [2, 1]) {
    const added = page.locator('[aria-label="Sources"] tbody tr', { has: page.locator('input[aria-label^="Name of x.com/"]') }).first();
    await added.hover();
    await added.locator(".bin.danger").click();
    await rowsAre(left);
  }
  await until(() => !document.querySelector('[aria-label="Sources"] td.gone'));

  say("The heads of Sources are a word each, and the mark in the table's corner, shown with the pointer on the table, says the numbers count the last 30 days");
  const sourceHeads = await page.$$eval('[aria-label="Sources"] thead th .words', (words) => words.map((w) => w.textContent.trim()));
  expect(!sourceHeads.some((h) => /30 days|this month/.test(h)), `the heads say ${sourceHeads.join(", ")}`);
  await page.locator('[aria-label="Sources"] .table').hover({ position: { x: 40, y: 18 } });
  await page.getByRole("button", { name: "About the numbers" }).click();
  await page.getByText("count the last 30 days").waitFor();
  await page.keyboard.press("Escape");

  say("A link added on Wires is a wire: the field says so before it is typed, its row shows on Wires, which stays the tab shown, and Sources counts no more than before, as Tim asked on 21 December 2026");
  const sourcesCount = (tab) => page.evaluate((tab) => Number(document.querySelector(`[aria-label="Sources"] .tabs [data-tab="${tab}"] .count`)?.textContent), tab);
  const [readBefore, wiresBefore] = [await sourcesCount("sources"), await sourcesCount("wires")];
  await page.locator('[aria-label="Sources"] .tabs [data-tab="wires"]').click();
  expect((await sought.getAttribute("placeholder")) === "Search, or add links as wires", `on Wires the field says ${await sought.getAttribute("placeholder")}`);
  await sought.fill("https://x.com/awire");
  await page.keyboard.press("Enter");
  await page.locator('[aria-label="Sources"] tbody tr', { has: page.getByLabel("Name of x.com/awire", { exact: true }) }).waitFor();
  expect((await sourcesCount("wires")) === wiresBefore + 1, `Wires counts ${await sourcesCount("wires")} after one link was added to ${wiresBefore}`);
  expect((await sourcesCount("sources")) === readBefore, `Sources counts ${await sourcesCount("sources")}, and ${readBefore} before a wire was added`);
  await page.locator('[aria-label="Sources"] tbody tr', { has: page.getByLabel("Name of x.com/awire", { exact: true }) }).hover();
  await page.locator('[aria-label="Sources"] tbody .bin.danger').first().click();
  await until((n) => Number(document.querySelector('[aria-label="Sources"] .tabs [data-tab="wires"] .count')?.textContent) === n, wiresBefore);

  say("A repository on GitHub is no source, as the user chose on 27 December 2026: Sources lists none and offers none to add, and the field keeps the link typed and says why");
  const kindsShown = await page.$$eval('[aria-label="Sources"] tbody button[data-column="kind"]', (all) => all.map((b) => b.textContent.trim()));
  expect(!kindsShown.includes("GitHub"), `Sources lists the kinds ${kindsShown.join(", ")}`);
  await sought.fill("https://github.com/ethereum/go-ethereum");
  await page.keyboard.press("Enter");
  await until(() => document.querySelector('[aria-label="Sources"] .field .problem')?.textContent.startsWith("the app reads no source on GitHub"));
  expect((await sought.inputValue()) === "https://github.com/ethereum/go-ethereum", `the field holds ${await sought.inputValue()}`);
  await page.keyboard.press("Escape");

  say("Find is on every tab of Sources and Collect on none, as Tim asked on 16 December 2026, Find says Finding with what is done on its rule in the frame it is pressed in, and says how it ended beside it on Suggested");
  const find = page.getByRole("button", { name: "Find", exact: true });
  for (const tab of ["sources", "failing", "wires", "retired", "suggested"]) {
    await page.locator(`[aria-label="Sources"] .tabs [data-tab="${tab}"]`).click();
    await find.waitFor();
    expect((await page.getByRole("button", { name: "Collect", exact: true }).count()) === 0, `Collect is still on ${tab} of Sources`);
  }
  // The Collects of this walk each ran Find's batch after them,
  // which Suggested says, so Tim knows the line is not his press.
  const batchLine = await page.evaluate(() => document.querySelector('[aria-label="Sources"] .run-line .status')?.textContent.trim() ?? "");
  expect(/after Collect at \d\d:\d\d/.test(batchLine), `before a press, Suggested says ${JSON.stringify(batchLine)}, want the batch after Collect`);
  const finding = await pressRun("Find");
  expect(finding.words === "Finding" && finding.done && !finding.waiting && finding.sources, `pressed, Find showed ${JSON.stringify(finding)}`);
  // The walk's app has no brief and no key, so the run has nothing to
  // ask, and says that rather than None found.
  await until(() => /^Nothing new to ask at \d\d:\d\d$/.test(document.querySelector('[aria-label="Sources"] .run-line .status')?.textContent.trim() ?? ""));
  await find.waitFor();

  say("Sources asks for its list once at a time: a run that starts and ends while an ask is out has the list asked for once more, and only when that one is answered, issue 455");
  await page.getByRole("button", { name: "Today", exact: true }).click();
  await settled();
  const listAsks = () => page.evaluate(() => window.__calls.filter((c) => c.name === "Sources").length);
  const asksBefore = await listAsks();
  await page.evaluate(() => window.__hold("Sources"));
  await page.getByRole("button", { name: "Sources", exact: true }).click();
  await find.waitFor();
  await pressRun("Find");
  await find.waitFor();
  expect((await listAsks()) === asksBefore + 1, `${(await listAsks()) - asksBefore} asks for the list are out at once`);
  await page.evaluate(() => window.__release("Sources"));
  await until((n) => window.__calls.filter((c) => c.name === "Sources").length === n, asksBefore + 2);
  await settled();
  await page.locator('[aria-label="Sources"] .tabs [data-tab="sources"]').click();
  await page.locator('[aria-label="Sources"] tbody tr').first().waitFor();

  say("Pause on a source turns its button over at the click and it stays, though a list read before the click is answered while Go still saves it");
  const firstRow = page.locator('[aria-label="Sources"] tbody tr').first();
  const onRow = (word) => firstRow.getByRole("button", { name: new RegExp(`^${word} `) });
  const askedThen = await listAsks();
  await page.evaluate(() => (window.__hold("Sources"), window.__hold("PauseSource")));
  await pressRun("Find");
  await until((n) => window.__calls.filter((c) => c.name === "Sources").length === n, askedThen + 1);
  await firstRow.hover();
  await onRow("Pause").click();
  await onRow("Resume").waitFor();
  // The answer from before the click comes, and Pause is still being saved.
  await page.evaluate(() => {
    window.__turned = false;
    new MutationObserver(() => {
      if (document.querySelector('[aria-label="Sources"] tbody tr button[aria-label^="Pause "]')) window.__turned = true;
    }).observe(document.querySelector('[aria-label="Sources"] tbody'), { childList: true, subtree: true, attributes: true });
  });
  await page.evaluate(() => window.__release("Sources"));
  await until(() => window.__calls.findLast((c) => c.name === "Sources").drawn);
  await page.evaluate(() => window.__release("PauseSource"));
  await settled();
  expect((await onRow("Resume").count()) === 1 && !(await page.evaluate(() => window.__turned)), "Pause turned back while it was being saved");
  await firstRow.hover();
  await onRow("Resume").click();
  await onRow("Pause").waitFor();
  await settled();

  say("A story marked done on Today writes a search of its own: Searches lists it in Next, as Similar, by the story's headline, issue 318, and a source that gave no story writes none");
  await page.locator('nav.pages button[aria-label="Today"]').click();
  await tab("brief");
  const taught = "Rollup cuts fees after blob change";
  await page.locator(".today .row", { hasText: taught }).click();
  await openIs(taught);
  await page.locator(".pane .head button", { hasText: "Done" }).click();
  await until((h) => [...document.querySelectorAll(".today .rows .row:has(.mark.done) .headline")].some((e) => e.textContent === h), taught);
  await settled();
  await page.locator('nav.pages button[aria-label="Searches"]').click();
  await until((h) => [...document.querySelectorAll('[aria-label="Searches"] tbody tr')].some((r) => r.querySelector(".words")?.textContent.trim() === h && r.querySelector('button[data-column="kind"]')?.textContent.trim() === "Similar"), taught);

  say("Before any question left open was searched for, the four cards are there and say when that starts, and no tab of Searches has a button that finds sources, which is on Sources alone, as the user chose on 27 December 2026");
  const searchTab = (tab) => page.locator(`[aria-label="Searches"] .tabs [data-tab="${tab}"]`).click();
  // How many searches or sites the tab holds, as it says.
  const searchCount = (tab, n) => until(([tab, n]) => Number(document.querySelector(`[aria-label="Searches"] .tabs [data-tab="${tab}"] .count`)?.textContent) === n, [tab, n]);
  await searchTab("questions");
  await searchCount("questions", 0);
  const cardsSay = await page.$$eval('[aria-label="Open questions"] .stat', (all) => all.map((c) => [".value", ".sub"].map((s) => c.querySelector(s).textContent.trim()).join(", ")));
  expect(cardsSay.length === 4 && cardsSay[0] === "None yet, Starts with the next research", `the cards say ${JSON.stringify(cardsSay)}`);
  for (const tab of ["next", "waiting", "asked", "paused", "sites", "questions"]) {
    await searchTab(tab);
    const buttons = await page.$$eval('[aria-label="Searches"] .bar .tools button', (all) => all.map((b) => b.textContent.trim() || b.getAttribute("aria-label")));
    expect(buttons.length === 0, `${tab} of Searches has the buttons ${buttons.join(", ")} beside its field`);
  }

  say("Searches has a tab for each of its lists, as Sources and Tags have, as Tim asked on 24 December 2026, and its one field finds and adds a search or leaves a site out on every tab and shows the tab it went to. A search paused, resumed or removed says so in its place with Undo");
  const S = '[aria-label="Searches"]';
  const field = page.getByLabel("Find or add a search", { exact: true });
  const offerRows = () => page.evaluate(() => [...document.querySelectorAll('[aria-label="Searches"] .offer-act')].map((b) => b.textContent.replace(/\s+/g, " ").trim()));
  const onTab = (tab) => until((tab) => document.querySelector('[aria-label="Searches"] .tabs .on')?.getAttribute("data-tab") === tab, tab);
  const wordsAre = (want) => until((want) => [...document.querySelectorAll('[aria-label="Searches"] tbody .words')].map((w) => w.textContent.trim()).join("|") === want, want.join("|"));
  const mine = "release notes of Ethereum consensus clients";
  // The search the story wrote is there before any is typed.
  await searchCount("next", 1);
  // Return in the empty field adds nothing and says nothing, as Tim found
  // on 13 December 2026: an empty field offers nothing.
  await field.focus();
  await press("Enter");
  expect((await offerRows()).length === 0, `the empty field offers ${await offerRows()}`);
  await searchCount("next", 1);
  // Words typed on any tab are offered to add, over what the tab lists.
  // The row's highlight is its cell's, from the card's inner edge, with no
  // strip of the card over it, as Tim found on 13 December 2026.
  await field.fill(mine);
  await until(() => !!document.querySelector('[aria-label="Searches"] .offer-act'));
  expect((await offerRows())[0]?.startsWith(`Add “${mine}” as a search`), `the field offers ${await offerRows()}`);
  await searchTab("next");
  const offerAt = await page.evaluate(() => {
    const table = document.querySelector('[aria-label="Searches"] table');
    const cell = table?.querySelector(".offer.on td");
    if (!cell) return null;
    return { gap: cell.getBoundingClientRect().top - table.getBoundingClientRect().top, across: Math.abs(cell.getBoundingClientRect().width - table.closest(".across").clientWidth) < 1, painted: getComputedStyle(cell).backgroundColor };
  });
  expect(offerAt && offerAt.gap === 0 && offerAt.across && offerAt.painted !== "rgba(0, 0, 0, 0)", `the add row stands ${JSON.stringify(offerAt)}`);
  // Added from another tab, it is shown where it went, first in Next.
  await searchTab("paused");
  await field.focus();
  await press("Enter");
  await onTab("next");
  await searchCount("next", 2);
  expect((await field.inputValue()) === "", `the field kept ${await field.inputValue()}`);
  await wordsAre([mine, taught]);
  // The same words again offer nothing to add: the search shows instead.
  await field.fill(mine.toUpperCase());
  await wordsAre([mine]);
  expect((await offerRows()).length === 0, `words there already offer ${await offerRows()}`);
  // Escape empties the field, and the list is whole again.
  await press("Escape");
  await wordsAre([mine, taught]);
  expect((await field.inputValue()) === "", `Escape left ${await field.inputValue()}`);
  const row = page.locator(`${S} tbody tr`, { hasText: mine });
  expect((await row.locator('button[data-column="kind"]').textContent()).trim() === "Yours", "the row does not say whose search it is");
  // Searches is the table Sources is: a click on a kind shows it alone,
  // with nothing offered to add for it, until a second click or another
  // tab.
  await row.locator('button[data-column="kind"]').click();
  await wordsAre([mine]);
  expect((await field.inputValue()) === "kind:yours" && (await offerRows()).length === 0, `a click on a kind searched ${await field.inputValue()} and offered ${await offerRows()}`);
  await row.locator('button[data-column="kind"]').click();
  await wordsAre([mine, taught]);
  await row.locator('button[data-column="kind"]').click();
  await searchTab("asked");
  expect((await field.inputValue()) === "", `on another tab the field kept ${await field.inputValue()}`);
  await searchTab("next");
  // A head sorts the list, and Asked brings the run's order back.
  await page.locator(`${S} th button`, { hasText: "Search" }).click();
  await until(() => document.querySelector('[aria-label="Searches"] th[aria-sort] .words')?.textContent === "Search");
  await wordsAre([mine, taught].sort((a, b) => a.localeCompare(b, "en")));
  await page.locator(`${S} th button`, { hasText: "Asked" }).click();
  await wordsAre([mine, taught]);
  // Pause and Resume show while the pointer is on the row, as every button
  // of every table does. The search paused says so in its place, as a
  // source moved to another tab does, and stands on Paused.
  await row.hover();
  await row.getByRole("button", { name: /^Pause / }).click();
  await page.mouse.move(700, 600);
  await until(() => document.querySelector('[aria-label="Searches"] td.gone')?.textContent.includes("Paused"));
  await searchCount("paused", 1);
  await searchCount("next", 1);
  await noButtons("Searches");
  await searchTab("paused");
  await wordsAre([mine]);
  await row.hover();
  await row.getByRole("button", { name: /^Resume / }).click();
  await until(() => document.querySelector('[aria-label="Searches"] td.gone')?.textContent.includes("Resumed"));
  await searchCount("next", 2);
  // Undo pauses it again, where it stood.
  await page.locator(`${S} td.gone .back`).click();
  await searchCount("paused", 1);
  await wordsAre([mine]);
  await row.hover();
  await row.getByRole("button", { name: /^Resume / }).click();
  await searchCount("next", 2);
  await searchTab("next");
  await until((mine) => [...document.querySelectorAll('[aria-label="Searches"] tbody .words')].some((w) => w.textContent.trim() === mine), mine);
  await row.hover();
  await row.locator(".bin.danger").click();
  await until(() => !!document.querySelector('[aria-label="Searches"] td.gone .back'));
  await searchCount("next", 1);
  await page.locator(`${S} td.gone .back`).click();
  await searchCount("next", 2);
  await wordsAre([mine, taught]);
  // The sites left out are a tab too. A site removed says so in its place
  // with Undo, and Undo puts it back.
  await searchTab("sites");
  const sites = () => page.$$eval('[aria-label="Searches"] tbody tr .name', (all) => all.map((c) => c.textContent.trim()));
  const before = await sites();
  expect(before.includes("x.com") && before.join("|") === [...before].sort((a, b) => a.localeCompare(b, "en")).join("|"), `the sites left out are ${before}`);
  await searchCount("sites", before.length);
  await page.locator(`${S} tbody tr`, { has: page.getByText("x.com", { exact: true }) }).hover();
  await page.getByRole("button", { name: "Remove x.com", exact: true }).click();
  await page.locator(`${S} td.gone .back`).click();
  await until((n) => document.querySelectorAll('[aria-label="Searches"] tbody .name').length === n, before.length);
  expect((await sites()).join("|") === before.join("|"), `after Undo the sites left out are ${await sites()}`);
  // A site typed in the same field is offered first to leave out, on any
  // tab, and shown on this one.
  await searchTab("next");
  await field.fill("https://www.CoinDesk-news.com/markets");
  await until(() => document.querySelector('[aria-label="Searches"] .offer-act')?.textContent.replace(/\s+/g, " ").trim().startsWith("Leave out coindesk-news.com in every search"));
  await press("Enter");
  await onTab("sites");
  await searchCount("sites", before.length + 1);
  await until(() => [...document.querySelectorAll('[aria-label="Searches"] tbody .name')].some((c) => c.textContent.trim() === "coindesk-news.com"));
  expect((await field.inputValue()) === "", `the field kept ${await field.inputValue()}`);

  say("Tags does all that Sources' table does, as Tim asked on 22 December 2026 when he could not sort them: a list of profile links pasted adds each, a head clicked sorts by it and clicked again turns it round, those with no account last, the sort and the tab are kept on coming back, an account or a pasted link finds its tag, Undo takes the paste back, and a click on a kind on Suggested shows it alone until the tab Tags");
  await page.locator('nav.pages button[aria-label="Tags"]').click();
  const tagField = page.getByLabel("Search tags", { exact: true });
  const tagsAre = (key, want) =>
    until(([key, want]) => {
      const at = { name: 0, x: 1, farcaster: 2 }[key];
      return [...document.querySelectorAll('[aria-label="Tags"] tbody tr')].map((r) => r.children[at].querySelector("input").value).join("|") === want;
    }, [key, want.join("|")]);
  const tagsBefore = await page.evaluate(() => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent));
  await tagField.fill("https://x.com/walk_zulu https://farcaster.xyz/walkmike https://twitter.com/walk_alpha?s=21");
  await press("Enter");
  await until((n) => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent) === n, tagsBefore + 3);
  const undoPaste = page.locator('[aria-label="Tags"] .field .back');
  await undoPaste.waitFor();
  expect((await tagField.inputValue()) === "", `the field kept ${await tagField.inputValue()}`);
  const tagHead = (label) => page.locator('[aria-label="Tags"] th button', { hasText: label }).click();
  const tagXs = () => page.$$eval('[aria-label="Tags"] tbody tr', (rows) => rows.map((r) => r.children[1].querySelector("input").value));
  await tagHead(/^X$/);
  await until(() => document.querySelector('[aria-label="Tags"] th[aria-sort="ascending"] .words')?.textContent === "X");
  // The ground a head shows under the pointer has room round its words
  // and its chevron, as Tim asked on 22 December 2026.
  const headRoom = await page.$eval('[aria-label="Tags"] th[aria-sort] button', (b) => {
    const [on, words, way] = [b, b.querySelector(".words"), b.querySelector(".way svg")].map((e) => e.getBoundingClientRect());
    return [words.left - on.left, words.top - on.top, on.bottom - words.bottom, on.right - way.right];
  });
  expect(headRoom.every((r) => r >= 2) && headRoom[0] >= 4, `round the words of a head and its chevron the room is ${headRoom}`);
  const up = await tagXs();
  const withX = (list) => list.filter((x) => x);
  expect(up.at(-1) === "" && up.indexOf("@walk_alpha") >= 0 && up.indexOf("@walk_alpha") < up.indexOf("@walk_zulu"), `sorted by X, the tags stand ${up}`);
  await tagHead(/^X$/);
  await until(() => document.querySelector('[aria-label="Tags"] th[aria-sort="descending"] .words')?.textContent === "X");
  const down = await tagXs();
  expect(down.at(-1) === "" && withX(down).join("|") === withX(up).reverse().join("|"), `turned round, the tags stand ${down}`);
  // Undo at the field takes back all three.
  await undoPaste.click();
  await until((n) => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent) === n, tagsBefore);
  // One link adds one, which its account, with its @, and the link pasted
  // again find.
  await tagField.fill("https://x.com/walk_zulu");
  await press("Enter");
  await until((n) => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent) === n, tagsBefore + 1);
  await tagField.fill("@walk_z");
  await tagsAre("x", ["@walk_zulu"]);
  await tagField.fill("https://twitter.com/Walk_Zulu?s=21");
  await tagsAre("x", ["@walk_zulu"]);
  await tagField.fill("");
  await page.locator('[aria-label="Tags"] .tabs [data-tab="suggested"]').click();
  // A click on how the app met an account shows that kind alone, and the
  // tab Tags drops the kind, since a tag kept has none.
  await page.locator('[aria-label="Tags"] tbody button[data-column="kind"]', { hasText: "Linked" }).first().click();
  expect((await tagField.inputValue()) === "kind:linked", `a click on Linked searched ${await tagField.inputValue()}`);
  await page.locator('[aria-label="Tags"] .tabs [data-tab="tags"]').click();
  await until(() => [...document.querySelectorAll('[aria-label="Tags"] tbody input')].some((i) => i.value === "@walk_zulu"));
  expect((await tagField.inputValue()) === "", `on Tags the search still says ${await tagField.inputValue()}`);
  await page.locator('[aria-label="Tags"] .tabs [data-tab="suggested"]').click();
  // The page opens as it was left.
  await page.locator('nav.pages button[aria-label="Sources"]').click();
  await page.getByLabel("Search sources").waitFor();
  await page.locator('nav.pages button[aria-label="Tags"]').click();
  await until(() => document.querySelector('[aria-label="Tags"] .tabs [data-tab="suggested"]')?.getAttribute("aria-pressed") === "true");
  say("A name on Suggested is typed over where it stands, as Tim asked on 24 December 2026: Return saves it and adds nothing, Tab saves it too and goes on to the handles, where the keyboard stays as the list is read again, a handle X does not allow says why under the row, stays as typed and Escape puts back what was there, and the check pressed right after typing, whose row would be sorted elsewhere by then, adds the suggestion as typed, issue 475. Undo gives it back as typed");
  const tagsCount = () => page.evaluate(() => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent));
  const suggestedRows = () => page.locator('[aria-label="Tags"] tbody tr:not(.under)').count();
  const [keptTags, suggestedWere] = [await tagsCount(), await suggestedRows()];
  // No row shows its buttons until the pointer is on it, or the keyboard in
  // it, and then that row alone, as Tim asked on 24 December 2026.
  await page.mouse.move(4, 120);
  await noButtons("Tags");
  await page.locator('[aria-label="Tags"] tbody tr').first().hover();
  expect((await buttonsOn("Tags")).join() === "0,0", `under the pointer, the buttons of rows ${await buttonsOn("Tags")} show`);
  const firstName = page.locator('[aria-label="Tags"] tbody td.name input').first();
  const called = await firstName.inputValue();
  await firstName.click();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("Walk Suggested");
  await press("Enter");
  // Its row by its name, since the rows are sorted by it again.
  const typedRow = page.locator('[aria-label="Tags"] tbody tr', { has: page.getByLabel("Name of Walk Suggested", { exact: true }) });
  await typedRow.waitFor();
  expect((await tagsCount()) === keptTags && (await suggestedRows()) === suggestedWere, "Return on a suggestion's name took the suggestion");
  await typedRow.getByLabel("Name of Walk Suggested").click();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("Walk Typed");
  await press("Tab");
  // The name is saved and the list read again while the handle is typed.
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("@walk");
  await page.getByLabel("Name of Walk Typed", { exact: true }).waitFor();
  await page.keyboard.type("_on");
  const goesOn = page.getByLabel("Handle on X of Walk Typed", { exact: true });
  expect((await goesOn.inputValue()) === "@walk_on", `the list read again left ${await goesOn.inputValue()} of a handle being typed`);
  await press("Escape");
  await page.getByLabel("Name of Walk Typed", { exact: true }).fill("Walk Suggested");
  await press("Enter");
  await typedRow.waitFor();
  await typedRow.getByLabel("Name of Walk Suggested").click();
  await press("Tab");
  const inX = () => page.evaluate(() => document.activeElement?.getAttribute("aria-label"));
  expect((await inX()) === "Handle on X of Walk Suggested", `Tab from the name went to ${await inX()}`);
  const handle = page.getByLabel("Handle on X of Walk Suggested", { exact: true });
  const handleWas = await handle.inputValue();
  await handle.fill("not a handle");
  await press("Enter");
  await until(() => document.querySelector('[aria-label="Tags"] tbody .under .bad')?.textContent.includes("is no handle on X"));
  expect((await inX()) === "Handle on X of Walk Suggested" && (await handle.inputValue()) === "not a handle", `a wrong handle left ${await handle.inputValue()} and the keyboard in ${await inX()}`);
  await press("Escape");
  await until(() => !document.querySelector('[aria-label="Tags"] tbody .under'));
  expect((await handle.inputValue()) === handleWas, `Escape left the handle at ${await handle.inputValue()}, and it was ${handleWas}`);
  // The trash can stands last in every row, the check before it.
  const marks = await typedRow.locator(".act button").evaluateAll((all) => all.map((b) => b.getAttribute("aria-label")));
  expect(marks.join("|") === "Add Walk Suggested to Tags|Never suggest Walk Suggested", `the row's buttons are ${marks.join(", ")}`);
  // The press on the check leaves the handle, which saves it and sorts the
  // row to the other end, and the check is still under the pointer as the
  // press ends.
  const rowAt = () => page.$$eval('[aria-label="Tags"] tbody tr:not(.under)', (rows) => rows.findIndex((r) => r.querySelector('[aria-label="Name of Walk Suggested"]')));
  const way = await page.evaluate(() => {
    const head = document.querySelector('[aria-label="Tags"] th[aria-sort]');
    return `${head.querySelector(".words").textContent} ${head.getAttribute("aria-sort")}`;
  });
  expect(way === "X descending" && suggestedWere > 1, `Suggested has ${suggestedWere} rows by ${way}, so no handle moves one`);
  const rowBefore = await rowAt();
  const wanted = rowBefore === 0 ? "a_walk" : "zz_walk";
  await handle.fill(wanted);
  await typedRow.hover();
  await typedRow.getByLabel("Add Walk Suggested to Tags").hover();
  await page.mouse.down();
  await page.waitForFunction((h) => window.__calls.some((c) => c.name === "EditSuggested" && !c.failed && c.args[3] === h), wanted);
  await until((h) => document.querySelector('[aria-label="Handle on X of Walk Suggested"]')?.value === `@${h}`, wanted);
  expect((await rowAt()) === rowBefore, "the row moved under the press on its check");
  await page.mouse.up();
  await until((n) => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent) === n, keptTags + 1);
  await page.locator('[aria-label="Tags"] .tabs [data-tab="tags"]').click();
  await page.getByLabel("Handle on X of Walk Suggested", { exact: true }).waitFor();
  expect((await page.getByLabel("Handle on X of Walk Suggested", { exact: true }).inputValue()) === `@${wanted}`, "the check added another handle than the one typed");
  // A click with Cmd on a handle opens the account and types nothing, and
  // while Cmd is held it shows the link it is.
  const tagHandle = page.getByLabel("Handle on X of Walk Suggested", { exact: true });
  await tagHandle.hover();
  await page.keyboard.down("Meta");
  await until(() => getComputedStyle(document.querySelector('[aria-label="Handle on X of Walk Suggested"]')).textDecorationLine === "underline");
  await tagHandle.click();
  await page.keyboard.up("Meta");
  const profiles = (n) => until(([h, n]) => window.__calls.filter((c) => c.name === "OpenProfile" && c.args.join() === `x,${h}`).length === n, [wanted, n]);
  await profiles(1);
  expect((await inX()) !== "Handle on X of Walk Suggested", "a click with Cmd put the keyboard in the handle");
  // Cmd+Return in the words does the same, for the keyboard.
  await tagHandle.click();
  await page.keyboard.press("Meta+Enter");
  await profiles(2);
  await press("Escape");
  // Undo in its place takes it back, so it is suggested again, as typed.
  await page.locator('[aria-label="Tags"] .tabs [data-tab="suggested"]').click();
  await page.locator('[aria-label="Tags"] tbody').getByRole("button", { name: "Undo", exact: true }).click();
  await until((n) => Number(document.querySelector('[aria-label="Tags"] .tabs [data-tab="tags"] .count').textContent) === n, keptTags);
  await typedRow.waitFor();
  const nameBack = page.getByLabel("Name of Walk Suggested", { exact: true });
  await nameBack.fill(called);
  await press("Enter");
  await typedRow.waitFor({ state: "detached" });
  await page.locator('[aria-label="Tags"] .tabs [data-tab="tags"]').click();
  await until(() => document.querySelector('[aria-label="Tags"] th[aria-sort="descending"] .words')?.textContent === "X");
  await page.locator('nav.pages button[aria-label="Sources"]').click();
  await page.getByLabel("Search sources").waitFor();

  say("A story that cannot be read says so under its headline with why, Try again and Report, and Try again brings its drafts and its note back, issue 572");
  await page.locator('nav.pages button[aria-label="Today"]').click();
  await tab("brief");
  await page.locator(".today .rows .row").first().click();
  await page.locator(".pane").getByRole("button", { name: "Close", exact: true }).click();
  const storyGone = "the story could not be read: input/output error";
  await page.route("**/call", (route) => (route.request().postDataJSON().name.endsWith(".Story") ? route.fulfill({ status: 500, body: storyGone }) : route.continue()));
  const unreadRow = page.locator(".today .rows .row").first();
  const unreadHeadline = await unreadRow.locator(".headline").textContent();
  await unreadRow.click();
  const unread = page.locator(".pane .empty", { hasText: "Could not read the story" });
  await unread.waitFor();
  expect((await open()) === unreadHeadline && (await unread.innerText()).includes(storyGone), `the pane reads ${await page.locator(".pane").innerText()}`);
  expect((await page.locator(".pane textarea").count()) === 0, "a story that could not be read still shows a field for its note");
  await unread.getByRole("button", { name: "Report", exact: true }).click();
  await until((why) => window.__calls.some((c) => c.name === "ReportAbout" && c.args[0] === `A story could not be read. ${why}`), storyGone);
  await page.unroute("**/call");
  await unread.getByRole("button", { name: "Try again", exact: true }).click();
  await unread.waitFor({ state: "detached" });
  await page.locator(".pane textarea").first().waitFor();

  say("What the app took out of Queued after three days stands at its foot under Dropped after 3 days, fainter than the rest, J walks onto it, A takes one into the brief and goes on to the next, as X does, Cmd+Z puts one back, and a search narrows them, as Tim asked on 1 January 2027, when five were gone and nothing said so");
  await page.locator(".pane").getByRole("button", { name: "Close", exact: true }).click();
  await tab("brief");
  const sentToWait = (await shownRows()).slice(0, 3);
  for (const headline of sentToWait) {
    await page.locator(".today .rows .row", { hasText: headline }).first().click();
    await until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, headline);
    await settled();
    await press("q");
  }
  await page.locator(".pane").getByRole("button", { name: "Close", exact: true }).click();
  await tab("queued");
  await page.evaluate(() => fetch("/brief/waited", { method: "POST" }));
  const droppedRows = () => page.evaluate(() => [...document.querySelectorAll('.today .rows [aria-label="Dropped after 3 days"] + .card .row .headline')].map((h) => h.textContent));
  await until((n) => document.querySelectorAll('.today .rows [aria-label="Dropped after 3 days"] + .card .row').length >= n, sentToWait.length);
  await settled();
  const wentOut = await droppedRows();
  expect(sentToWait.every((h) => wentOut.includes(h)), `dropped are ${wentOut.join(" | ")}, of ${sentToWait.join(" | ")}`);
  const stillQueued = (await shownRows()).length - wentOut.length;
  await countIs("queued", stillQueued);
  // By its row, since a story of Tim's own has no headline on its pane.
  const rowIs = (headline) => until((h) => document.querySelector(".today .rows .row.open .headline")?.textContent === h, headline);
  const inkOf = (headline) => page.evaluate((h) => Number(getComputedStyle([...document.querySelectorAll(".today .rows .row .headline")].find((e) => e.textContent === h).parentElement).opacity), headline);
  await page.mouse.move(700, 10);
  expect((await inkOf(wentOut[1])) < 0.5, `a story dropped is as strong as one in Queued, ${await inkOf(wentOut[1])}`);
  await page.locator(".today .rows .row", { hasText: wentOut[0] }).first().click();
  await rowIs(wentOut[0]);
  await press("j");
  await rowIs(wentOut[1]);
  await press("k");
  await rowIs(wentOut[0]);
  await press("a");
  await rowIs(wentOut[1]);
  expect((await page.locator('.today .tabs [data-tab="queued"]').getAttribute("aria-pressed")) === "true", "A on a story dropped left the tab Queued");
  expect((await droppedRows()).join("|") === wentOut.slice(1).join("|"), `with one taken in, dropped are ${(await droppedRows()).join(" | ")}`);
  await undo();
  await until((n) => document.querySelectorAll('.today .rows [aria-label="Dropped after 3 days"] + .card .row').length === n, wentOut.length);
  // X takes it out of sight as well, though it is in Rejected already.
  await page.locator(".today .rows .row", { hasText: wentOut[0] }).first().click();
  await rowIs(wentOut[0]);
  await press("x");
  await rowIs(wentOut[1]);
  expect((await droppedRows()).join("|") === wentOut.slice(1).join("|"), `with one rejected, dropped are ${(await droppedRows()).join(" | ")}`);
  await undo();
  await until((n) => document.querySelectorAll('.today .rows [aria-label="Dropped after 3 days"] + .card .row').length === n, wentOut.length);
  await page.getByLabel("Search the stories").fill(wentOut[0]);
  await listIs([wentOut[0]]);
  expect((await droppedRows()).join("|") === wentOut[0], "a search for a story dropped shows it without its line");
  await page.getByLabel("Search the stories").fill("");
  await listIs(wentOut);

  // The forum thread typed as a link was refused on purpose, and said at
  // the field, see the step on fixing the main source's link, and so were
  // words alone added on Sources, see the step on what Enter cannot add,
  // a source removed twice, see the step on a remove Go refuses, a
  // repository on GitHub added as a source, a suggested tag's wrong
  // handle, see the step on each, and the story whose read the step before
  // this fails.
  const failed = await page.evaluate((storyGone) =>
    window.__calls
      .filter((c) => c.failed && !c.failed.includes("no space left on device") && !(c.name === "AddSources" && c.failed.startsWith("the app reads no source on GitHub")) && c.failed !== storyGone && !["Updates", "Chrome"].includes(c.name) && !(c.name === "FixLink" && c.failed === "not a link") && !(c.name === "AddSources" && c.failed.startsWith("this names no source")) && !(c.name === "RemoveSource" && /^there is no source \d+ to remove$/.test(c.failed)) && !(c.name === "EditSuggested" && c.failed.includes("is no handle on X")))
      .map((c) => `${c.name}: ${c.failed}`),
    storyGone,
  );
  expect(failed.length === 0, `calls failed: ${failed.join("; ")}`);
  expect(errors.length === 0, `the page threw: ${errors.join("; ")}`);
  console.log("walk: done");
} catch (e) {
  console.error(`walk: failed at "${step}": ${e.message}`);
  // What the page showed then, so a failure in CI reads without a screen.
  const shown = await page
    .evaluate(() => ({
      tabs: [...document.querySelectorAll(".today .tabs [data-tab]")].map((h) => `${h.textContent.replace(/\s+/g, " ").trim()}${h.getAttribute("aria-pressed") === "true" ? " (chosen)" : ""}`),
      rows: [...document.querySelectorAll(".today .row .headline, .today .gone")].map((h) => h.textContent.replace(/\s+/g, " ").trim()),
      open: document.querySelector(".pane .headline")?.textContent ?? null,
      acts: [...document.querySelectorAll(".pane .head button .word")].map((w) => w.textContent.trim()),
      toasts: [...document.querySelectorAll(".toasts .toast")].map((t) => t.textContent.replace(/\s+/g, " ").trim()),
      marks: [...document.querySelectorAll(".today .rows .row .mark")].map((m) => m.className.replace(/svelte-\S+/g, "").trim() + (m.querySelector(".dot") ? " dot" : "")),
      calls: window.__calls.filter((c) => c.failed).map((c) => `${c.name}: ${c.failed}`),
      last: window.__calls.slice(-6).map((c) => c.name),
      focus: document.activeElement?.tagName + " " + (document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.className ?? ""),
    }))
    .catch((e) => String(e));
  console.error(`walk: the page showed ${JSON.stringify(shown)}`);
  if (errors.length > 0) console.error(`walk: the page threw: ${errors.join("; ")}`);
  const shot = join(tmpdir(), "today-walk-failed.png");
  await page.screenshot({ path: shot }).then(() => console.error(`walk: the page is in ${shot}`), () => {});
  await browser.close();
  process.exit(1);
}
await browser.close();
