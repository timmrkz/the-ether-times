import { said } from "./said";

// What the app shows, a line of its log each time a part of it changes:
// the page, the brief, the tab, the story open, the preview, a box that
// asks, and what a split button is turned to. A press says what was pressed, and this what
// came of it on screen, so one that changed nothing stands out. Whoever
// owns a part says it here in an effect, by ids and the app's own words
// alone, see docs/LOGGING.md.
export type Part = "page" | "brief" | "tab" | "story" | "preview" | "sources tab" | "searches tab" | "tags tab" | "memory tab" | "memory progress" | "performance tab" | "laboratory tab" | "story told by light" | "hidden word" | "timed run" | "day on Mac" | "part on Builds" | "brief counted" | "Publish" | "Publish's word" | "Write" | "sidebar" | "at work" | "setup" | "box" | "calendar" | "open questions" | "questions searched" | "what research did" | "answer of research" | "search to connect" | "tag kept out" | "way back" | "research line" | "dropped from Queued" | `${string} sorted by`;

const now = new Map<Part, string>();

export function shows(part: Part, what: string) {
  if (now.get(part) === what) return;
  now.set(part, what);
  said(`shows: ${part} ${what}`, { level: "info" });
}
