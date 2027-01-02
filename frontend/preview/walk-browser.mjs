// The browser every walk drives, see The walks in docs/TESTING.md:
// Chromium, or WebKit with WALKBROWSER=webkit, from WALKEXECUTABLE when
// that names one.
//
// The email's frame is sandboxed, and a whole Chrome gives such a frame a
// process of its own. Set again while its first page still loads, as the
// preview is when a draft lands as it opens, the frame then stays blank
// for good in Chrome 159, and a walk waiting on the email waits forever,
// issue 428. The headless shell CI walks in and WebKit, which the app
// runs in on a Mac, keep the frame in the page's process and show the
// second page, so every Chromium is told to. By this switch and not by
// --disable-features, which would take the place of Playwright's own.
import { chromium, webkit } from "playwright";

export function launch() {
  const executablePath = process.env.WALKEXECUTABLE || undefined;
  if (process.env.WALKBROWSER === "webkit") return webkit.launch({ executablePath });
  return chromium.launch({ executablePath, args: ["--disable-site-isolation-trials"] });
}

// Undo and Redo of the Edit menu, which is Cmd+Z and Cmd+Y on the Mac: the
// menu takes the keys before any page hears them, so the bridge sends what
// the menu sends. Done once the page was told.
export async function menuPress(page, what) {
  const told = await page.evaluate(() => window.__heard.undo ?? 0);
  await page.evaluate((what) => fetch(`/menu/${what}`, { method: "POST" }), what);
  await page.waitForFunction((n) => (window.__heard.undo ?? 0) > n, told);
}

// Where the icon half of a split button stands: the side of the word it is
// on, and its own two edges, which a click on it never moves, whatever the
// words beside it, see Split.svelte.
export function iconStands(page, split) {
  return page.evaluate((s) => {
    const [word, icon] = [`${s} > button:not(.flip)`, `${s} > .flip`].map((b) => document.querySelector(b).getBoundingClientRect());
    return `${icon.left < word.left ? "left" : "right"} ${icon.left} ${icon.right}`;
  }, split);
}

// lineEnds listens to the button at selector, the first or the one at, from
// here on, and says what
// became of its line and its words, in order: "whole" as the strokes run off
// a line that reached the end, "short" as they run off one that did not,
// "waiting" as they run off one whose length nobody knew, "fades" as it goes
// after them, and every new word. It hears the browser's own events, so a frame
// that comes late changes nothing. It listens once the strokes of work just
// begun have come in: the browser can tell of that move only after the work was
// answered, and it was counted as the strokes running off, issue 791.
export async function lineEnds(page, selector, at = 0) {
  await page.evaluate(async ([selector, at]) => {
    const heard = (window.__lineWent = []);
    const button = [...document.querySelectorAll(selector)][at];
    const comingIn = button.getAnimations({ subtree: true }).filter((a) => a.transitionProperty === "transform");
    await Promise.allSettled(comingIn.map((a) => a.finished));
    const word = () => (button.matches(".split") ? button.querySelector("button:not(.flip)") : button)?.textContent.trim();
    let last = word();
    button.addEventListener("transitionstart", (e) => {
      if (e.propertyName === "opacity" && e.target.matches(".rule-frame.fading")) heard.push("fades");
      if (e.propertyName !== "transform" || !e.target.matches(".going")) return;
      const line = e.target.parentElement;
      heard.push(e.target.matches(".ahead") ? "waiting" : line.offsetWidth === line.offsetParent.clientWidth ? "whole" : "short");
    });
    new MutationObserver(() => {
      if (word() !== last) heard.push((last = word()));
    }).observe(button, { subtree: true, childList: true, characterData: true });
  }, [selector, at]);
  return () => page.evaluate(() => window.__lineWent.join(", "));
}
