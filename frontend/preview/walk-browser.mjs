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

// Where the icon half of a split button stands: the side of the word it is
// on, and its own two edges, which a click on it never moves, whatever the
// words beside it, see Split.svelte.
export function iconStands(page, split) {
  return page.evaluate((s) => {
    const [word, icon] = [`${s} > button:not(.flip)`, `${s} > .flip`].map((b) => document.querySelector(b).getBoundingClientRect());
    return `${icon.left < word.left ? "left" : "right"} ${icon.left} ${icon.right}`;
  }, split);
}
