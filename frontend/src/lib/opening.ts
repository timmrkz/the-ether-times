// When the app's page came how far as the app opened, told to the Go side
// once, which times each start until Today is on the screen, see
// opening.go. Tim saw the window stand empty for a second or two after an
// update, 26 December 2026.

import { api } from "./api";

// Moments are on the wall clock, in ms since 1970, since the Go side puts
// its own beside them.
const now = () => performance.timeOrigin + performance.now();

let loaded = 0;
if (typeof window !== "undefined") window.addEventListener("load", () => (loaded = now()), { once: true });

let told = false;

// Says that Today is in the page, its stories or why they could not be
// read, once the page is given the frame that is first drawn in. A page
// out of sight is given none, and no window stands empty then.
export function opened() {
  if (told) return;
  told = true;
  const today = now();
  requestAnimationFrame(() => {
    api.opened({ asked: performance.timeOrigin, loaded: loaded || today, today, frame: now() }).catch(() => {});
  });
}
