// The shortcuts of Today: every act a key does, the key it came with, and
// the key Tim chose for it in Settings, as Tim asked on 11 December 2026,
// so every shortcut can be seen and changed in one place. The Go side
// keeps only the keys chosen, act to key, see store.SetShortcuts, and
// holds them to the shape written here: one character or space, with
// cmd+ and then shift+ before it when they are held, and "" for none.
//
// A key the Mac keeps the same way in every app, Escape, Return, Tab, the
// arrows, Cmd+Z, is listed beside them in Settings and never changes.

export type Act =
  | "next"
  | "previous"
  | "dayBefore"
  | "dayAfter"
  | "newest"
  | "search"
  | "preview"
  | "add"
  | "done"
  | "takeIn"
  | "reject"
  | "draft"
  | "variant"
  | "edit"
  | "note"
  | "dictate"
  | "up"
  | "down"
  | "undo"
  | "redo";

export type Area = "News list" | "Details page" | "History";

export type Shortcut = {
  act: Act;
  area: Area;
  // What Settings calls it, on its tile.
  name: string;
  // What it does, in the tile's tooltip.
  does: string;
  // The key it came with.
  key: string;
  // The keys every Mac gives it too, which never change, shown beside it.
  also?: string[];
};

export const SHORTCUTS: Shortcut[] = [
  { act: "next", area: "News list", name: "Next story", does: "Opens the story below the one open", key: "j" },
  { act: "previous", area: "News list", name: "Previous story", does: "Opens the story above the one open", key: "k" },
  { act: "dayBefore", area: "News list", name: "Previous day", does: "The brief before this one, as the arrow left of the date", key: "h" },
  { act: "dayAfter", area: "News list", name: "Next day", does: "The brief after this one, as the arrow right of the date", key: "l" },
  { act: "newest", area: "News list", name: "Today", does: "Today's brief, the newest, as Today in the sidebar", key: "t" },
  { act: "search", area: "News list", name: "Search", does: "Puts the keyboard in the search over the list", key: "/", also: ["⌘ F"] },
  { act: "preview", area: "News list", name: "Preview the email", does: "The brief as it goes out, and back to the list", key: "p" },
  { act: "add", area: "News list", name: "New story", does: "A story of your own, in the list shown", key: "c", also: ["⌘ N"] },
  { act: "done", area: "Details page", name: "Done", does: "Into the brief by your hand, or Done taken back", key: "space" },
  { act: "takeIn", area: "Details page", name: "Into the brief", does: "Takes the story in, not done yet", key: "a" },
  { act: "reject", area: "Details page", name: "Reject", does: "To the top of Rejected", key: "x" },
  { act: "draft", area: "Details page", name: "Draft", does: "New drafts, doing what the note says", key: "r" },
  { act: "variant", area: "Details page", name: "Next draft", does: "Puts the next draft in the brief", key: "v" },
  { act: "edit", area: "Details page", name: "Edit the draft", does: "Puts the keyboard in the words of the draft in the brief", key: "e" },
  { act: "note", area: "Details page", name: "Note", does: "Puts the keyboard in the note", key: "n" },
  { act: "dictate", area: "Details page", name: "Dictate into the note", does: "Held down while you speak", key: "m" },
  { act: "up", area: "Details page", name: "Move story up", does: "One place higher in the brief. K with Shift held, as K goes up the list", key: "shift+k" },
  { act: "down", area: "Details page", name: "Move story down", does: "One place lower in the brief. J with Shift held, as J goes down the list", key: "shift+j" },
  { act: "undo", area: "History", name: "Undo", does: "The last act on Today", key: "z", also: ["⌘ Z"] },
  { act: "redo", area: "History", name: "Redo", does: "What Undo took back", key: "shift+z", also: ["⌘ Y"] },
];

export const AREAS: Area[] = ["News list", "Details page", "History"];

// The keys every Mac uses the same way, in Settings beside the shortcuts.
// They never change, so a person who knows a Mac finds them where they are.
export const FIXED: { name: string; does: string; keys: string[] }[] = [
  { name: "Leave a field", does: "What is typed stays", keys: ["Esc"] },
  { name: "Empty the search", does: "The next Esc leaves it", keys: ["Esc"] },
  { name: "Close story or email", does: "One at a time", keys: ["Esc"] },
  { name: "Close the sidebar", does: "When the pointer opened it", keys: ["Esc"] },
  { name: "Keep the dictation", does: "And stop listening", keys: ["Return", "Esc"] },
  { name: "On to the blurb", does: "From a draft's headline", keys: ["Return"] },
  { name: "Story wider, narrower", does: "With its edge chosen. Home and End go to the ends", keys: ["←", "→"] },
  { name: "Between answers", does: "In the box that asks first", keys: ["←", "→", "Tab"] },
];

// Keys that are no shortcut on their own.
const ALONE = new Set(["Shift", "Meta", "Alt", "Control", "CapsLock", "Fn", "Dead", "Unidentified"]);

type Pressed = Pick<KeyboardEvent, "key" | "metaKey" | "shiftKey" | "altKey" | "ctrlKey">;

const isLetter = (c: string) => c.toLowerCase() !== c.toUpperCase();

// The key pressed, written the way a shortcut is, or null for a key
// that is no shortcut: a modifier alone, or a key with Option or Control,
// which turn a letter into another character on a Mac. Shift is part of
// a letter's or the space bar's shortcut, and not of any other
// character's, since the character already says it: a German keyboard
// gives the slash with shift and 7.
export function written(e: Pressed): string | null {
  if (e.altKey || e.ctrlKey) return null;
  let key = e.key === " " ? "space" : e.key;
  if (ALONE.has(key)) return null;
  if (key.length > 1 && key !== "space") return key;
  key = key.toLowerCase();
  const shift = e.shiftKey && (key === "space" || isLetter(key));
  return (e.metaKey ? "cmd+" : "") + (shift ? "shift+" : "") + key;
}

// How a key is shown, on its tile and in a tooltip: ⌘ ⇧ K, Space bar.
export function label(key: string): string {
  if (!key) return "None";
  const parts: string[] = [];
  let rest = key;
  if (rest.startsWith("cmd+")) (parts.push("⌘"), (rest = rest.slice(4)));
  if (rest.startsWith("shift+")) (parts.push("⇧"), (rest = rest.slice(6)));
  parts.push(rest === "space" ? "Space bar" : rest.toUpperCase());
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
  "cmd+space": "opens Spotlight",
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

// Why key cannot be a shortcut, or "" when it can.
export function refused(key: string): string {
  if (MAC_KEEPS[key]) return `${label(key)} ${MAC_KEEPS[key]} on every Mac. Pick another`;
  const rest = key.replace(/^cmd\+/, "").replace(/^shift\+/, "");
  if (rest.length > 1 && rest !== "space") return `${MAC_NAMES[rest] ?? rest} works the same on every Mac. Pick another`;
  return "";
}

// The key every act has now: the one chosen, or the one it came with.
export function current(chosen: Record<string, string>): Record<Act, string> {
  const out = {} as Record<Act, string>;
  for (const s of SHORTCUTS) out[s.act] = s.act in chosen ? chosen[s.act] : s.key;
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

// The key as the event names it, without Shift or Cmd, which may be let
// go of before it: what Today hears come up when a held key, Dictate's,
// is let go of.
export function heldKey(key: string): string {
  const rest = key.replace(/^cmd\+/, "").replace(/^shift\+/, "");
  return rest === "space" ? " " : rest;
}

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
  // A Mac sends no key up for a letter let go of while ⌘ is held, so a
  // key held down, Dictate's, would go on listening.
  if (act === "dictate" && key.startsWith("cmd+")) {
    return { kind: "refused", says: `${name} is held down while you speak, and a Mac does not say when a key with ⌘ is let go. Pick one without ⌘.` };
  }
  return { kind: "set", key, ...given(chosen, act, key) };
}

// What Settings says once act has key and took lost it.
export function tookSays(act: Act, key: string, took: Act): string {
  return `${shortcutOf(took).name} has no shortcut now. ${label(key)} went to ${shortcutOf(act).name}.`;
}

// What Settings says while act waits for its new key.
export function waitSays(act: Act, now: string): string {
  const keeps = now ? `Esc keeps ${label(now)}` : "Esc leaves it with none";
  return `${shortcutOf(act).name} waits for its new key. ${keeps}.`;
}

// Whether e is the key act's key is on, for a key held down and let go:
// Dictate's, on Today. Its letter in either case, since Shift may be let
// go of first.
export function isHeld(e: Pick<KeyboardEvent, "key">, key: string): boolean {
  return !!key && e.key.toLowerCase() === heldKey(key);
}
