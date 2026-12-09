// What the window says, written into the app's own log on the Go side,
// ~/Library/Logs/The Ether Times/app.log on a Mac. The webview keeps its
// console to itself, so without this a fault on a Mac the cloud cannot run
// leaves nothing to read.
//
// It says enough that a fault is found by reading it, not by asking the
// person to try again: every act on a control, every call to the Go side
// that fails or is slow, and every act slow to reach the screen. A click
// on nothing a person can use is no act and is not written, and nor is
// anything a story, an item or a note says, since a report of a problem
// carries the log. See docs/LOGGING.md.

import { api, tellTo } from "./api";

// error: something failed. warn: something went wrong and the app carried
// on. info: what the person did, and what started. debug: the steps
// between. trace: what comes with every frame, written only while the log
// is detailed.
export type Level = "error" | "warn" | "info" | "debug" | "trace";
export type Said = { level?: Level; video?: string; toast?: boolean };

type Line = { at: number; text: string; act?: string } & Said;

// The person's last act: a click or a key on a control. Every line said
// after it carries its id, and so does every line the Go side writes for
// it, so what one act set off is read together. See docs/LOGGING.md.
let acts = 0;
let acting = "";
// The report window counts its own acts, so its ids start with r and
// never stand for an act of the app's window, see bugs.go.
const actMark = typeof location !== "undefined" && new URLSearchParams(location.search).get("window") === "report" ? "r" : "a";

// Starts an act: says what the person did, at once, and gives its id.
export function act(what: string): string {
  acting = `${actMark}${(++acts).toString(36)}`;
  api.acted({ id: acting, at: Date.now(), what }).catch(() => {});
  return acting;
}

let waiting: Line[] = [];
let timer: ReturnType<typeof setTimeout> | null = null;
let last = "";
let repeats = 0;
let repeatedAt = 0;

// Most lines kept between two writes: a loop gone wrong says so, and does
// not fill the disk.
const MOST = 400;

// Adds a line to the log, written within a quarter of a second with what
// came with it, stamped with the moment it was said. It is a debug line
// unless it says otherwise. A line said again straight after itself is
// counted, not written again.
export function said(text: string, how: Said = {}) {
  const at = Date.now();
  const key = `${acting} ${how.level ?? ""} ${how.video ?? ""} ${how.toast ?? ""} ${text}`;
  if (key === last) {
    repeats++;
    repeatedAt = at;
    return;
  }
  if (repeats) waiting.push({ at: repeatedAt, text: `(said ${repeats} more times)` });
  last = key;
  repeats = 0;
  waiting.push({ at, text, act: acting || undefined, ...how });
  if (waiting.length > MOST) waiting.splice(0, waiting.length - MOST);
  timer ??= setTimeout(write, 250);
}

// A walk waits for the app's timers but not for this one, which only
// writes the log, see preview/settled.ts.
(write as unknown as { logOnly: boolean }).logOnly = true;

function write() {
  timer = null;
  if (repeats) waiting.push({ at: repeatedAt, text: `(said ${repeats} more times)` });
  repeats = 0;
  last = "";
  const lines = waiting;
  waiting = [];
  if (lines.length) api.said(lines).catch(() => {});
}

// Anything as text for a line of the log.
export function text(args: unknown[]): string {
  return args
    .map((a) => {
      if (a instanceof Error) return `${a.message}${a.stack ? `\n${a.stack}` : ""}`;
      if (typeof a === "string") return a;
      try {
        return JSON.stringify(a);
      } catch {
        return String(a);
      }
    })
    .join(" ");
}

// How long an act may take to reach the screen before it is said, in ms.
// A tenth of a second is where a click starts to feel slow, and Tim felt
// the app take a moment to answer. So each act says how long it took
// from the hand to the first frame drawn after it, and how much of that
// the window was still busy with something else before it heard the act
// at all, which tells work in the window from work it waits on.
const SLOWLY = 150;

function shown(what: string, e: Event) {
  const heard = performance.now();
  requestAnimationFrame(() =>
    setTimeout(() => {
      const took = performance.now() - e.timeStamp;
      if (took <= SLOWLY || document.hidden) return;
      said(`window: ${what} took ${Math.round(took)} ms to reach the screen, ${Math.round(heard - e.timeStamp)} ms of it before the window heard it`, { level: "warn" });
    }),
  );
}

// One element as the log sees it, from the one pressed out to the page.
export interface Seen {
  tag: string;
  role?: string;
  label?: string;
  title?: string;
  text?: string;
  className?: string;
  editable?: boolean;
}

// What a person can use: what the Mac would let them click or type in.
const usable = new Set(["button", "a", "input", "textarea", "select", "label"]);
const usableRoles = new Set(["button", "link", "menuitem", "menuitemradio", "menuitemcheckbox", "option", "tab", "checkbox", "radio", "switch", "slider", "textbox", "combobox", "listbox"]);
// The controls whose own words are their name, written by the app: a
// button says what it does. A row of a list is named by its label alone,
// since its words may be what a story or an item says.
const ownWords = new Set(["button", "a", "label"]);
const ownWordRoles = new Set(["button", "tab", "checkbox", "switch"]);

// The control an act was on, by what the interface calls it, or null for
// a press on nothing a person can use: the background, a line of text, the
// space between two cards. Tim found every such click in the log, 9
// December 2026, and a click that does nothing is not an act.
export function controlOf(chain: Seen[]): string | null {
  const el = chain.find((e) => usable.has(e.tag) || usableRoles.has(e.role ?? "") || e.editable);
  if (!el) return null;
  const words = ownWords.has(el.tag) || ownWordRoles.has(el.role ?? "") ? (el.text ?? "").trim().slice(0, 30) : "";
  const name = el.label || el.title || words;
  const kind = (el.className ?? "").split(" ").find((c) => c && !c.startsWith("svelte-"));
  return `${el.tag}${kind ? `.${kind}` : ""}${name ? ` "${name}"` : ""}`;
}

// The element pressed and every element round it, for controlOf.
function chainOf(target: Element | null): Seen[] {
  const chain: Seen[] = [];
  for (let el = target; el && el !== document.body; el = el.parentElement) {
    const h = el as HTMLElement;
    chain.push({
      tag: el.tagName.toLowerCase(),
      role: el.getAttribute("role") ?? undefined,
      label: el.getAttribute("aria-label") ?? undefined,
      title: h.title || undefined,
      text: h.textContent ?? undefined,
      className: typeof h.className === "string" ? h.className : undefined,
      editable: h.isContentEditable,
    });
  }
  return chain;
}

function control(target: Element | null): string | null {
  return controlOf(chainOf(target));
}

// Whether a key is typing into a field, which is not an act of its own:
// the field the person typed into is, once, when they clicked or tabbed
// into it.
function typing(e: KeyboardEvent): boolean {
  const el = e.target as HTMLElement | null;
  const field = !!el && (el.isContentEditable || el.tagName === "INPUT" || el.tagName === "TEXTAREA");
  return field && !e.metaKey && !e.ctrlKey && (e.key.length === 1 || ["Backspace", "Delete", "ArrowLeft", "ArrowRight", "Shift"].includes(e.key));
}

// A key as the person pressed it: ⌘Z, Space, ArrowLeft.
function pressed(e: KeyboardEvent): string {
  const key = e.key === " " ? "Space" : e.key;
  return `${e.metaKey ? "⌘" : ""}${e.ctrlKey ? "⌃" : ""}${e.altKey ? "⌥" : ""}${e.shiftKey && key.length > 1 ? "⇧" : ""}${key}`;
}

// The console's warnings and errors, and whatever is thrown and not
// caught, go to the log as well as where they went. So does the window
// going hidden and shown. Every click on a control and every key that is
// not typing is an act.
export function listen() {
  window.addEventListener(
    "pointerdown",
    (e) => {
      const on = control(e.target as Element | null);
      if (!on) return;
      const what = `pressed ${on}`;
      act(what);
      shown(what, e);
    },
    true,
  );
  window.addEventListener(
    "keydown",
    (e) => {
      if (e.repeat || ["Shift", "Meta", "Control", "Alt", "CapsLock"].includes(e.key) || typing(e)) return;
      const what = `${pressed(e)} on ${control(document.activeElement) ?? "nothing"}`;
      act(what);
      shown(what, e);
    },
    true,
  );
  tellTo((line) => said(line, { level: "warn" }));
  const warn = console.warn.bind(console);
  const error = console.error.bind(console);
  console.warn = (...args: unknown[]) => {
    warn(...args);
    said(text(args), { level: "warn" });
  };
  console.error = (...args: unknown[]) => {
    error(...args);
    said(text(args), { level: "error" });
  };
  window.addEventListener("error", (e) => said(`uncaught: ${text([e.error ?? e.message])}`, { level: "error" }));
  window.addEventListener("unhandledrejection", (e) => said(`unhandled: ${text([e.reason])}`, { level: "error" }));
  said(`window: started, ${navigator.userAgent}, ${window.devicePixelRatio}x, ${innerWidth}x${innerHeight}, WebGPU ${"gpu" in navigator ? "there" : "not there"}`, { level: "info" });
  document.addEventListener("visibilitychange", () => {
    said(`window: ${document.hidden ? "hidden" : "shown"}`);
  });
}
