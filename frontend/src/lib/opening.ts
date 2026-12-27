// When the app's page came how far as the app opened, told to the Go side
// once, which times each start until Today is drawn and brings the window
// into sight then, see opening.go. Tim saw it stand empty for a second or
// two after an update, 26 and 27 December 2026.

import { api } from "./api";

// Moments are on the wall clock, in ms since 1970, since the Go side puts
// its own beside them.
const now = () => performance.timeOrigin + performance.now();

let loaded = 0;
let seen = 0;
if (typeof window !== "undefined") {
  window.addEventListener("load", () => (loaded = now()), { once: true });
  const look = () => {
    if (!seen && document.visibilityState === "visible") seen = now();
  };
  look();
  document.addEventListener("visibilitychange", look);
}

// When WebKit first painted anything of the page, 0 while it has not. A
// frame that is late though the page was painted long before waited for that
// first painting to be done, and one late on a page never painted waited
// for the screen to ask for it.
function painted(): number {
  const first = performance.getEntriesByName("first-contentful-paint")[0];
  return first ? performance.timeOrigin + first.startTime : 0;
}

let told = false;

// Says that Today is in the page, its stories or why they could not be
// read, once the page is given the frame that is first drawn in. The window
// is transparent until then, which WebKit draws a page in all the same.
export function opened() {
  if (told) return;
  told = true;
  const today = now();
  requestAnimationFrame(() => {
    api.opened({ asked: performance.timeOrigin, loaded: loaded || today, seen, painted: painted(), today, frame: now() }).catch(() => {});
  });
}
