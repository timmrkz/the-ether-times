// What the drafts, the preview and Publish say, worked
// out from what the Go side tells, see internal/review and
// internal/brief, as plain values with no page in them, so each is
// tested on its own.

import type { DraftCard, Finding, Preview, Step } from "./api";

// The reading time of the brief against its cap, as the bar over the
// list says it, see the spec's Today: the words, and how much of the
// cap the brief fills, from 0 to 1.
export function meter(seconds: number, cap: number): { words: string; fill: number; over: boolean } {
  const fill = cap > 0 ? Math.min(1, seconds / cap) : 0;
  return { words: `${seconds} s of ${cap} s`, fill, over: cap > 0 && seconds > cap };
}

// What a card says it is: Yours for Tim's own wording, and the model's
// drafts numbered from 1 in the order they are shown.
export function cardNames(cards: DraftCard[]): string[] {
  let n = 0;
  return cards.map((c) => {
    if (c.at >= 0) n++;
    if (c.n === -1) return "Yours";
    return c.edited ? "Original" : `Draft ${n}`;
  });
}

// live is the card that is typed into, by the draft it stands for: the
// one being edited while that lasts, and the picked one otherwise.
export function live(cards: DraftCard[], editing: number | null): number | null {
  if (editing !== null && cards.some((c) => c.at === editing)) return editing;
  return cards.find((c) => c.picked)?.at ?? null;
}

// What a step of publishing is called, on Publish and over the preview.
export function stepWords(step: Step): string {
  switch (step) {
    case "creating":
    case "draft":
      return "Draft in Kit";
    case "sending":
      return "Sending";
    case "scheduled":
      return "Scheduled";
    case "sent":
      return "Sent";
  }
  return "Not sent";
}

// out says the brief went out or is on its way, so it is never sent
// again, see store.Brief.Out.
export function out(step: Step, link: string): boolean {
  return step === "sending" || step === "scheduled" || step === "sent" || link !== "";
}

// What Publish says: Publish while the brief can go out, then how far it
// went.
export function publishWords(step: Step, link: string, busy: boolean): string {
  if (busy) return "Publishing";
  return out(step, link) ? stepWords(step === "" ? "sent" : step) : "Publish";
}

// When the brief goes out, in words, in the Mac's own time: today or
// tomorrow at a time, or the day and date, see the spec's send time.
// Short, for a button, a day within the week is only its name, Monday
// at 13:00, since the whole date made the box's buttons wider than the
// box, Tim saw on 11 December 2026. What the box says has the date.
export function sendWords(at: string, now: Date, short = false): string {
  const when = new Date(at);
  if (Number.isNaN(when.getTime()) || when.getFullYear() < 2000) return "";
  const time = when.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
  const day = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((day(when) - day(now)) / 86_400_000);
  if (days === 0) return `today at ${time}`;
  if (days === 1) return `tomorrow at ${time}`;
  if (short && days > 0 && days < 7) return `${when.toLocaleDateString("en-GB", { weekday: "long" })} at ${time}`;
  return `${when.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" })} at ${time}`;
}

// wentWords says how the brief went out: Sent at a time, Sending, or
// Scheduled for when it goes, see sendWords, in the head of the
// preview and in the title of Publish, which says only Sent. Its time
// on the button made it wider than the bar had room for and squeezed
// the search, Tim found on 12 December 2026.
export function wentWords(step: Step, at: string | undefined, now: Date): string {
  const when = at ? sendWords(at, now) : "";
  switch (step) {
    case "scheduled":
      return when ? `Scheduled ${when}` : "Scheduled";
    case "sending":
      return "Sending";
  }
  return when ? `Sent ${when}` : "Sent";
}

// later says the time to send at is still ahead, so Publish can offer to
// schedule it.
export function later(at: string, now: Date): boolean {
  const when = new Date(at).getTime();
  return !Number.isNaN(when) && when > now.getTime() + 60_000;
}

// What a check that failed found, said as what is wrong, since a name of
// the check read as a mystery in red, Tim said on 11 December 2026.
const kinds: Record<Finding["kind"], string> = {
  drafts: "No wording yet",
  links: "A link does not work",
  repeat: "A repeat",
  length: "Length",
  credits: "No source to link",
};

// paneChecks are the checks a story's pane lists. A story of Tim's own
// leaves out that it has no wording or no source to link yet: he is
// writing it, and Draft and the links of its note give both, which he
// found no use to be told in red, 13 December 2026. Publish still asks.
export function paneChecks(checks: Finding[], own: boolean): Finding[] {
  return own ? checks.filter((f) => f.kind !== "drafts" && f.kind !== "credits") : checks;
}

export function kindWords(k: Finding["kind"]): string {
  return kinds[k] ?? k;
}

// A finding in words: what is wrong, and what it found where there is
// more to say.
export function findingWords(f: Finding): string {
  return f.waiting ? `${kindWords(f.kind)}: checking` : f.says ? `${kindWords(f.kind)}: ${f.says}` : kindWords(f.kind);
}

// The checks that failed, one line for each story, as the box Publish
// asks in lists them: the story's headline and what is wrong with it,
// in a few words, and the whole of what each check found, for the
// line's title. A check of the whole brief, its length, has a line of
// its own named The brief, as internal/brief's Says names it, with what
// it found, since that is short and is the point. What a check of a
// story found in full, a link and its answer, is in the story's pane.
// Listed in full in the box, every check ran to a wall of red.
//
// A repeat says under its line which story of which brief it repeats,
// as Go words it, Ran as “…” on 11 December, since "A repeat" alone
// named nothing to look at, Tim found on 12 December 2026.
export function failedStories(failed: Finding[]): { headline: string; wrong: string; all: string; ran?: string }[] {
  const lines: { headline: string; wrong: string; all: string; ran?: string }[] = [];
  const by = new Map<string, Finding[]>();
  for (const f of failed) {
    if (!f.story) {
      lines.push({ headline: "The brief", wrong: f.says || kindWords(f.kind), all: findingWords(f) });
      continue;
    }
    by.set(f.story, [...(by.get(f.story) ?? []), f]);
  }
  for (const fs of by.values()) {
    const wrong = [...new Set(fs.map((f) => kindWords(f.kind)))].join(", ");
    const ran = fs.find((f) => f.kind === "repeat" && f.says)?.says;
    const line = { headline: fs[0].headline ?? "", wrong, all: fs.map(findingWords).join("\n") };
    lines.push(ran ? { ...line, ran: ran[0].toUpperCase() + ran.slice(1) } : line);
  }
  return lines;
}

// The checks that failed, and those still running, of a preview.
export function failing(p: Preview | null): { failed: Finding[]; waiting: Finding[] } {
  const all = p?.findings ?? [];
  return { failed: all.filter((f) => !f.waiting), waiting: all.filter((f) => f.waiting) };
}
