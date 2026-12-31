// The shortcuts of Today: every act a key does, the key it came with, and
// the key Tim chose for it in Settings, as Tim asked on 11 December 2026,
// so every shortcut can be seen and changed in one place. The Go side
// keeps only the keys chosen, act to key, see store.SetShortcuts, and
// holds them to the shape written here: one character, with cmd+ and
// then shift+ before it when they are held, and "" for none.
//
// The keys were designed as one set on 23 December 2026, as Tim asked: a
// button's key is its first letter, W for Write, R for Research, D for
// Done, Q for Queue, and X for Reject since R is Research's. The space bar
// does nothing and dictation has no key, only its button, as he asked that
// day. Collect and Publish have none on purpose, since neither can be
// undone.
//
// A key the Mac keeps the same way in every app, Escape, Return, Tab, the
// arrows, is listed beside them in Settings and never changes. Undo and
// Redo are such keys and no acts here: Cmd+Z and Cmd+Y, which the Edit menu
// takes, see onUndo in lib/api.ts. Z alone does nothing anywhere in the
// app, as Tim asked on 31 December 2026.

export type Act =
  | "next"
  | "previous"
  | "dayBefore"
  | "dayAfter"
  | "newest"
  | "search"
  | "preview"
  | "add"
  | "tabBrief"
  | "tabQueued"
  | "tabRejected"
  | "done"
  | "takeIn"
  | "queue"
  | "reject"
  | "draft"
  | "research"
  | "edit"
  | "note"
  | "link"
  | "up"
  | "down";

export type Area = "News list" | "Details page";

export type Shortcut = {
  act: Act;
  area: Area;
  // What Settings calls it, on its tile.
  name: string;
  // The key it came with.
  key: string;
  // The keys every Mac gives it too, which never change, shown beside it.
  also?: string[];
};

export const SHORTCUTS: Shortcut[] = [
  { act: "next", area: "News list", name: "Next story", key: "j" },
  { act: "previous", area: "News list", name: "Previous story", key: "k" },
  { act: "dayBefore", area: "News list", name: "Previous day", key: "h" },
  { act: "dayAfter", area: "News list", name: "Next day", key: "l" },
  { act: "newest", area: "News list", name: "Today", key: "t" },
  { act: "search", area: "News list", name: "Search", key: "/", also: ["⌘ F"] },
  { act: "preview", area: "News list", name: "Preview the email", key: "p" },
  { act: "add", area: "News list", name: "New story", key: "cmd+n" },
  // Cmd and a number goes to the tab of that place, as in Safari.
  { act: "tabBrief", area: "News list", name: "Brief", key: "cmd+1" },
  { act: "tabQueued", area: "News list", name: "Queued", key: "cmd+2" },
  { act: "tabRejected", area: "News list", name: "Rejected", key: "cmd+3" },
  { act: "done", area: "Details page", name: "Done", key: "d" },
  { act: "takeIn", area: "Details page", name: "Add to the brief", key: "a" },
  { act: "queue", area: "Details page", name: "Queue", key: "q" },
  { act: "reject", area: "Details page", name: "Reject", key: "x" },
  { act: "draft", area: "Details page", name: "Write", key: "w" },
  { act: "research", area: "Details page", name: "Research", key: "r" },
  { act: "edit", area: "Details page", name: "Edit the draft", key: "e" },
  { act: "note", area: "Details page", name: "Note", key: "n" },
  // Cmd+K edits a link in Mail, Notes and Pages, so it fixes the link of
  // the main source here, as Tim chose on 16 December 2026.
  { act: "link", area: "Details page", name: "Fix the main source's link", key: "cmd+k" },
  { act: "up", area: "Details page", name: "Move story up", key: "shift+k" },
  { act: "down", area: "Details page", name: "Move story down", key: "shift+j" },
];

export const AREAS: Area[] = ["News list", "Details page"];

// The number keys, 1 to 9, pick the draft of that number in the story
// open, as Tim asked on 15 December 2026: 2 puts Draft 2 into the brief.
// They are one tile in Settings, under the Details page, and never
// change, so no other act can be given a bare digit, see refused.
export const NUMBERED = { area: "Details page" as Area, name: "Pick a draft", keys: ["1 to 9"] };
// How a search in Settings tells the tile of the number keys, and each
// key every Mac uses the same way, from the shortcuts' own acts.
export const NUMBERED_ID = "pick-draft";
export const fixedId = (name: string) => `fixed:${name}`;
// The area of the keys every Mac uses the same way, which never change.
export const MAC_DEFAULTS = "Mac defaults";

// The draft a key pressed picks, 1 to 9, or null. Only a digit on its
// own: with Shift a digit is another character, and Cmd or Option with
// one does nothing.
export function numbered(e: Pressed): number | null {
  if (e.metaKey || e.ctrlKey || e.altKey || !/^[1-9]$/.test(e.key)) return null;
  return Number(e.key);
}

// The keys every Mac uses the same way, in Settings beside the shortcuts.
// They never change, so a person who knows a Mac finds them where they are.
export const FIXED: { name: string; keys: string[] }[] = [
  { name: "Undo", keys: ["⌘ Z"] },
  { name: "Redo", keys: ["⌘ Y"] },
  { name: "Leave a field", keys: ["Esc"] },
  { name: "Empty the search", keys: ["Esc"] },
  { name: "Close story or email", keys: ["Esc"] },
  { name: "Close the sidebar", keys: ["Esc"] },
  { name: "Keep the dictation", keys: ["Return", "Esc"] },
  { name: "On to the blurb", keys: ["Return"] },
  { name: "New line in the blurb", keys: ["⇧ Return"] },
  { name: "Story wider, narrower", keys: ["←", "→"] },
  { name: "Between answers", keys: ["←", "→", "Tab"] },
  { name: "Take the answer on Memory", keys: ["Return"] },
];

// Keys that are no shortcut on their own.
const ALONE = new Set(["Shift", "Meta", "Alt", "Control", "CapsLock", "Fn", "Dead", "Unidentified"]);

type Pressed = Pick<KeyboardEvent, "key" | "metaKey" | "shiftKey" | "altKey" | "ctrlKey">;

const isLetter = (c: string) => c.toLowerCase() !== c.toUpperCase();

// The key pressed, written the way a shortcut is, or null for a key
// that is no shortcut: a modifier alone, or a key with Option or Control,
// which turn a letter into another character on a Mac. Shift is part of
// a letter's shortcut, and not of any other character's, since the
// character already says it: a German keyboard gives the slash with shift
// and 7.
export function written(e: Pressed): string | null {
  if (e.altKey || e.ctrlKey) return null;
  let key = e.key === " " ? "space" : e.key;
  if (ALONE.has(key)) return null;
  if (key.length > 1 && key !== "space") return key;
  key = key.toLowerCase();
  const shift = e.shiftKey && isLetter(key);
  return (e.metaKey ? "cmd+" : "") + (shift ? "shift+" : "") + key;
}

// How a key is shown, on its tile: ⌘ ⇧ K.
export function label(key: string): string {
  if (!key) return "None";
  const parts: string[] = [];
  let rest = key;
  if (rest.startsWith("cmd+")) (parts.push("⌘"), (rest = rest.slice(4)));
  if (rest.startsWith("shift+")) (parts.push("⇧"), (rest = rest.slice(6)));
  parts.push(rest.toUpperCase());
  return parts.join(" ");
}

// The keys the Mac keeps, which no shortcut takes, with why, said at the
// tile. A named key is the Mac's own, Escape, Return and the rest.
const MAC_KEEPS: Record<string, string> = {
  "cmd+q": "quits the app",
  "cmd+w": "closes the window",
  "cmd+h": "hides the app",
  "cmd+m": "puts the window in the Dock",
  "cmd+c": "copies",
  "cmd+v": "pastes",
  "cmd+x": "cuts",
  "cmd+a": "selects everything",
  "cmd+z": "undoes",
  "cmd+shift+z": "redoes",
  "cmd+y": "redoes",
  "cmd+f": "searches",
  "cmd+,": "opens the settings",
  "cmd+`": "goes to the next window",
  "cmd+tab": "goes to the next app",
};

// The Mac's names of the keys the browser names otherwise.
const MAC_NAMES: Record<string, string> = {
  Escape: "Esc",
  Enter: "Return",
  Backspace: "Delete",
  Delete: "Forward Delete",
  ArrowLeft: "←",
  ArrowRight: "→",
  ArrowUp: "↑",
  ArrowDown: "↓",
  PageUp: "Page Up",
  PageDown: "Page Down",
};

// Why key cannot be a shortcut, or "" when it can. The space bar is none,
// since Tim wants it to do nothing, 23 December 2026.
export function refused(key: string): string {
  if (/(^|\+)space$/.test(key)) return "The space bar is no shortcut. Pick another";
  if (/^[1-9]$/.test(key)) return `${label(key)} picks a draft. Pick another`;
  if (MAC_KEEPS[key]) return `${label(key)} ${MAC_KEEPS[key]} on every Mac. Pick another`;
  const rest = key.replace(/^cmd\+/, "").replace(/^shift\+/, "");
  if (rest.length > 1) return `${MAC_NAMES[rest] ?? rest} works the same on every Mac. Pick another`;
  return "";
}

// The key every act has now: the one chosen, or the one it came with
// unless Tim gave that to another act, which leaves this one with none.
// So a key goes to one act, and an act is without one only while another
// holds its own, also after an update gave acts other keys.
export function current(chosen: Record<string, string>): Record<Act, string> {
  const taken = new Set(SHORTCUTS.map((s) => chosen[s.act]));
  const out = {} as Record<Act, string>;
  for (const s of SHORTCUTS) out[s.act] = chosen[s.act] || (taken.has(s.key) ? "" : s.key);
  return out;
}

// No key chosen in Settings: every act has the key it came with.
export const NONE_CHOSEN: Record<string, string> = Object.freeze({});

// The acts by the key each has now, worked out once for each set of keys
// chosen rather than at every key pressed on Today. The keys chosen are
// never changed in place: Settings keeps a new set, see given.
const byKey = new WeakMap<Record<string, string>, Map<string, Act>>();

function actsByKey(chosen: Record<string, string>): Map<string, Act> {
  let acts = byKey.get(chosen);
  if (!acts) {
    const now = current(chosen);
    acts = new Map(SHORTCUTS.filter((s) => now[s.act]).map((s) => [now[s.act], s.act]));
    byKey.set(chosen, acts);
  }
  return acts;
}

// The act a key pressed does now, or null.
export function actOf(e: Pressed, chosen: Record<string, string>): Act | null {
  const key = written(e);
  return key ? (actsByKey(chosen).get(key) ?? null) : null;
}

// The keys chosen once act has key: the act that had it before is left
// with none, and an act back on its own key is no longer chosen. It also
// says which act lost the key, so Settings can say where it went.
export function given(chosen: Record<string, string>, act: Act, key: string): { chosen: Record<string, string>; took: Act | null } {
  const now = current(chosen);
  const took = SHORTCUTS.find((s) => s.act !== act && key !== "" && now[s.act] === key)?.act ?? null;
  // Only the acts there are: a key kept for an act this build does not
  // have would hold that key from every act that is.
  const next: Record<string, string> = {};
  for (const sh of SHORTCUTS) if (sh.act in chosen) next[sh.act] = chosen[sh.act];
  const keep = (a: Act, k: string) => {
    if (SHORTCUTS.find((s) => s.act === a)?.key === k) delete next[a];
    else next[a] = k;
  };
  if (took) keep(took, "");
  keep(act, key);
  return { chosen: next, took };
}

export const shortcutOf = (act: Act): Shortcut => SHORTCUTS.find((s) => s.act === act)!;

// What a key pressed does to the tile waiting for its new key in
// Settings. It waits on a modifier alone or a key held down. Escape, Tab
// or a click elsewhere cancel, and the key it had stays. A key that
// cannot be a shortcut is refused, with why, said under the tiles.
// Anything else is set: the keys chosen from then on, with the act that
// lost the key, see given.
export type Recorded =
  | { kind: "wait" }
  | { kind: "cancel" }
  | { kind: "refused"; says: string }
  | { kind: "set"; key: string; chosen: Record<string, string>; took: Act | null };

export function recorded(e: Pressed & { repeat?: boolean }, act: Act, chosen: Record<string, string>): Recorded {
  if (e.repeat) return { kind: "wait" };
  if (e.key === "Escape" || e.key === "Tab") return { kind: "cancel" };
  const name = shortcutOf(act).name;
  if ((e.altKey || e.ctrlKey) && !["Alt", "Control", "Shift", "Meta"].includes(e.key)) {
    return { kind: "refused", says: `Option and Control change what a key types on a Mac. Pick another for ${name}.` };
  }
  const key = written(e);
  if (!key) return { kind: "wait" };
  const no = refused(key);
  if (no) return { kind: "refused", says: `${no} for ${name}.` };
  return { kind: "set", key, ...given(chosen, act, key) };
}

// What Settings says once act has key and took lost it, which has now, the
// key it came with once that is free again, or none.
export function tookSays(act: Act, key: string, took: Act, now: string): string {
  const left = now ? `is back on ${label(now)}` : "has no shortcut now";
  return `${shortcutOf(took).name} ${left}. ${label(key)} went to ${shortcutOf(act).name}.`;
}

// What Settings says while act waits for its new key.
export function waitSays(act: Act, now: string): string {
  const keeps = now ? `Esc keeps ${label(now)}` : "Esc leaves it with none";
  return `${shortcutOf(act).name} waits for its new key. ${keeps}.`;
}
