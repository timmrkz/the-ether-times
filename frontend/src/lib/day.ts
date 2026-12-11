// The day a brief goes out, as the title bar says it: the date in Berlin,
// where the brief is sent from, such as 8 December 2026. See the spec's
// Today and internal/store, which numbers the briefs by the same date.
const format = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Europe/Berlin",
  day: "numeric",
  month: "long",
  year: "numeric",
});

export function briefDate(at: Date): string {
  return format.format(at);
}

// dayOf says a day of the calendar, 2006-01-02 as review.Day gives it,
// the way the title bar says a date, such as 8 December 2026. It is a
// day, not a moment, so no time zone moves it.
const plain = new Intl.DateTimeFormat("en-GB", { timeZone: "UTC", day: "numeric", month: "long", year: "numeric" });

export function dayOf(date: string): string {
  const at = new Date(`${date}T12:00:00Z`);
  return Number.isNaN(at.getTime()) ? date : plain.format(at);
}
