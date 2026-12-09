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
