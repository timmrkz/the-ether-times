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
  | "queue"
  | "reject"
  | "draft"
  | "research"
  | "variant"
  | "edit"
  | "note"
  | "dictate"
  | "link"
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
  { act: "add", area: "News list", name: "New story", key: "c", also: ["⌘ N"] },
  { act: "done", area: "Details page", name: "Done", key: "space" },
  { act: "takeIn", area: "Details page", name: "Into the brief", key: "a" },
  { act: "queue", area: "Details page", name: "Queue", key: "q" },
  { act: "reject", area: "Details page", name: "Reject", key: "x" },
  { act: "draft", area: "Details page", name: "Draft", key: "r" },
  { act: "research", area: "Details page", name: "Research", key: "s" },
  { act: "variant", area: "Details page", name: "Next draft", key: "v" },
  { act: "edit", area: "Details page", name: "Edit the draft", key: "e" },
  { act: "note", area: "Details page", name: "Note", key: "n" },
  { act: "dictate", area: "Details page", name: "Dictate into the note", key: "m" },
  // Cmd+K edits a link in Mail, Notes and Pages, so it fixes the link of
  // the main source here, as Tim chose on 16 December 2026.
  { act: "link", area: "Details page", name: "Fix the main source's link", key: "cmd+k" },
  { act: "up", area: "Details page", name: "Move story up", key: "shift+k" },
  { act: "down", area: "Details page", name: "Move story down", key: "shift+j" },
  { act: "undo", area: "History", name: "Undo", key: "z", also: ["⌘ Z"] },
  { act: "redo", area: "History", name: "Redo", key: "shift+z", also: ["⌘ Y"] },
];

export const AREAS: Area[] = ["News list", "Details page", "History"];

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
  { name: "Leave a field", keys: ["Esc"] },
  { name: "Empty the search", keys: ["Esc"] },
  { name: "Close story or email", keys: ["Esc"] },
  { name: "Close the sidebar", keys: ["Esc"] },
  { name: "Keep the dictation", keys: ["Return", "Esc"] },
  { name: "On to the blurb", keys: ["Return"] },
  { name: "New line in the blurb", keys: ["⇧ Return"] },
  { name: "Story wider, narrower", keys: ["←", "→"] },
  { name: "Between answers", keys: ["←", "→", "Tab"] },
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

// How a key is shown, on its tile: ⌘ ⇧ K, Space bar.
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
  if (/^[1-9]$/.test(key)) return `${label(key)} picks a draft. Pick another`;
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
    // A key chosen in Settings goes before the key a newer act came with,
    // so an act added with a key Tim had already given away, as Cmd+K
    // came to "link", does not take it from him.
    const mine = (s: Shortcut) => (s.act in chosen ? 1 : 0);
    const order = SHORTCUTS.filter((s) => now[s.act]).sort((a, b) => mine(a) - mine(b));
    acts = new Map(order.map((s) => [now[s.act], s.act]));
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
