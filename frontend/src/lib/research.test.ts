import { describe, expect, test } from "vitest";
import type { ReadPage, ResearchLine, ResearchStep } from "./api";
import told from "../../../internal/research/testdata/earlier.json";
import { earlier, history, line, shortLink } from "./research";

// Times on the clock of the machine the test runs on, so they read back
// as written.
const at = (h: number, m: number, day = 17) => new Date(2026, 11, day, h, m).toISOString();
const today = new Date(2026, 11, 17, 15, 0);
const rest = { researching: false, place: 0, drafting: false };

const two: ResearchLine = {
  at: at(13, 34),
  runs: [
    {
      n: 2,
      start: at(13, 31),
      drafted: at(13, 34),
      pages: [
        { link: "https://www.example.org/three", at: at(13, 33), facts: 0, failed: true },
        { link: "https://example.org/two", at: at(13, 32), facts: 0 },
        { link: "https://example.org/one", at: at(13, 31), facts: 3 },
      ],
    },
    { n: 1, pages: [{ link: "https://old.example/", facts: 1 }] },
  ],
};

describe("the research at the foot of the pane", () => {
  // One line, closed, as Tim chose on 17 December 2026: how many runs and
  // when the last ended, its place while it waits, or what it does now,
  // and nothing on a story never researched.
  test("says where research stands in one line", () => {
    expect(line(undefined, rest)).toEqual([]);
    expect(line({ at: at(13, 9), runs: [{ n: 1, pages: [] }] }, rest, today)).toEqual(["Research", "1 run", "13:09"]);
    expect(line(two, rest, today)).toEqual(["Research", "2 runs", "last 13:34"]);
    expect(line(two, rest, new Date(2026, 11, 18, 9, 0))).toEqual(["Research", "2 runs", "last 17 Dec 13:34"]);
    expect(line(two, { researching: true, place: 2, drafting: false })).toEqual(["Research", "2nd in line"]);
    expect(line(two, { researching: true, place: 0, drafting: false })).toEqual(["Research", "run 3", "Starting"]);
    expect(line(undefined, { researching: true, place: 0, drafting: true })).toEqual(["Research", "run 1", "Writing"]);
  });

  // Open, each run the newest first: its drafts landing, its pages each
  // with the dot of what it gave, its start with the bigger dot at its
  // foot, every row a dot on the line joining the run, as Tim asked on
  // 17 December 2026, and no line between two runs.
  test("lists what each run did, the newest first", () => {
    const rows = history(two, undefined, today);
    expect(rows.map((r) => [r.kind, r.time, r.timed, r.words, r.more, r.up, r.down])).toEqual([
      ["drafted", "13:34", true, "Written", "", false, true],
      ["failed", "13:33", true, "example.org/three", "could not be read", true, true],
      ["nothing", "13:32", true, "example.org/two", "nothing new", true, true],
      ["found", "13:31", true, "example.org/one", "3 facts", true, true],
      ["start", "13:31", true, "Research run 2", "", true, false],
      // A run from before times were kept leaves no column for them.
      ["found", "", false, "old.example", "1 fact", false, true],
      ["start", "", false, "Research run 1", "", true, false],
    ]);
    // Each page opens its link, which the row names.
    expect(rows[1].link).toBe("https://www.example.org/three");
    expect(history(undefined)).toEqual([]);
  });

  // A page kept whole that answered nothing yet had something to say, for a later question.
  test("says a page kept whole was read, not that it had nothing new", () => {
    const run = { n: 1, start: at(13, 30), pages: [{ link: "https://example.org/one", at: at(13, 31), facts: 0, taken: true }, { link: "https://example.org/two", at: at(13, 31), facts: 1, taken: true }] };
    expect(history({ at: at(13, 34), runs: [run] }, undefined, today).map((r) => r.more).slice(0, 2).sort()).toEqual(["1 fact", "read"]);
  });

  // The times stand in a column as wide as a clock, so the day of another
  // day is said once, where it begins, or it broke over two lines and the
  // rows lay over each other, as the user reported on 26 December 2026.
  test("says the day once, where it begins", () => {
    const run = { n: 1, start: at(23, 58, 16), drafted: at(0, 3), pages: [{ link: "https://example.org/two", at: at(0, 1), facts: 2 }, { link: "https://example.org/one", at: at(23, 59, 16), facts: 0 }] };
    const rows = (now: Date) => history({ at: at(0, 3), runs: [run] }, undefined, now).map((r) => [r.time, r.words, r.more]);
    expect(rows(today)).toEqual([
      ["00:03", "Written", ""],
      ["00:01", "example.org/two", "2 facts, 17 Dec"],
      ["23:59", "example.org/one", "nothing new"],
      ["23:58", "Research run 1", "16 Dec"],
    ]);
    expect(history(two, undefined, new Date(2026, 11, 18, 9, 0)).slice(0, 5).map((r) => [r.time, r.more])).toEqual([["13:34", ""], ["13:33", "could not be read"], ["13:32", "nothing new"], ["13:31", "3 facts"], ["13:31", "17 Dec"]]);
  });

  // A story of an earlier brief is no page of the web: it had no site, and a
  // click on it said that the page has no web address to open.
  test("names a story of an earlier brief by its brief", () => {
    expect(told.length).toBeGreaterThan(0);
    for (const { brief, story, link, name } of told) {
      expect(shortLink(link)).toBe(name);
      expect(earlier(link)).toEqual({ brief, story });
    }
    expect(earlier("https://example.org/brief:2026-12-18/one")).toBeNull();
  });

  // What became of the note is a step of its run, the question and what
  // answers it, between the pages read and the drafts written, as Tim asked
  // on 25 December 2026, while the drafts are written too.
  // One question is one line and its answer in brief the next, and the
  // answer opens on the whole sentence, as Tim asked later that day: "one
  // question, one line, one event, and then the answer, one line".
  test("says what became of each question of the note", () => {
    const long = "Who pays for the devnet, the foundation, the client teams or the companies that run on it?";
    const paid = "The foundation pays the client teams $2 million a year for the devnet and its tools.";
    const run = {
      n: 1,
      start: at(13, 0),
      pages: [],
      steps: [
        { what: "answer", words: long, asked: "Who pays for the devnet?", found: true, answer: paid, short: "The foundation, $2 million a year", link: "https://a.example/1", at: at(13, 4) },
        { what: "answer", words: "Why now?", note: "why was it even now", at: at(13, 4) },
      ],
    };
    const said = [
      ["asked", "13:04", "Who pays for the devnet?", "", "", ""],
      ["found", "13:04", "The foundation, $2 million a year", long, paid, "https://a.example/1"],
      ["asked", "13:04", "Why now?", "", "Why now?", ""],
      ["nothing", "13:04", "Not found", "", "", ""],
      ["start", "13:00", "Research run 1", "", "", ""],
    ];
    const rows = (r: ReturnType<typeof history>) => r.map((x) => [x.kind, x.time, x.words, x.question, x.whole, x.link]);
    expect(rows(history({ at: at(13, 5), runs: [{ ...run, drafted: at(13, 5) }] }, undefined, today))).toEqual([["drafted", "13:05", "Written", "", "", ""], ...said]);
    expect(rows(history(undefined, { run, step: "drafting", since: at(13, 4), reading: "" }, today))).toEqual([["now", "13:04", "Writing", "", "", ""], ...said]);
  });

  // While research runs, its run shows as it goes, the step at work on
  // top with the time it began, as Tim asked on 17 December 2026, and
  // the closed line says the same step, through the drafts too. A page
  // the run kept opens before the run ends.
  test("shows the run going as it goes", () => {
    const run = { n: 3, start: at(14, 0), pages: [{ link: "https://example.org/a/b/new", at: at(14, 1), facts: 2 }] };
    const live = { run, step: "reading", since: at(14, 2), reading: "https://example.org/next" };
    const rows = history(two, live, today);
    expect(rows.slice(0, 4).map((r) => [r.kind, r.time, r.words, r.up, r.down])).toEqual([
      ["now", "14:02", "Reading example.org/next", false, true],
      ["found", "14:01", "example.org/…/new", true, true],
      ["start", "14:00", "Research run 3", true, false],
      ["drafted", "13:34", "Written", false, true],
    ]);
    expect(rows.filter((r) => r.kind === "start")).toHaveLength(3);
    expect([rows[0].link, rows[1].link]).toEqual(["", "https://example.org/a/b/new"]);
    const now = (l: typeof live) => line(two, { researching: true, place: 0, drafting: l.step === "drafting", live: l });
    expect(now(live)).toEqual(["Research", "run 3", "Reading example.org/next"]);
    expect(now({ ...live, step: "sorting", reading: "" })).toEqual(["Research", "run 3", "Sorting the facts"]);
    expect(now({ ...live, step: "planning", reading: "" })).toEqual(["Research", "run 3", "Planning the next pages"]);
    expect(now({ ...live, step: "searching", reading: "" })).toEqual(["Research", "run 3", "Searching the web"]);
    expect(now({ ...live, step: "drafting", reading: "" })).toEqual(["Research", "run 3", "Writing"]);
    // Before its first step, the run is starting, since its start.
    expect(now({ ...live, step: "", since: "", reading: "" })).toEqual(["Research", "run 3", "Starting"]);
    expect(history(undefined, { ...live, step: "", since: "", reading: "" }, today)[0]).toMatchObject({ kind: "now", time: "14:00", words: "Starting" });
  });

  // What joins the story's facts is said here and nowhere else on screen,
  // as the user asked on 25 December 2026: the question once and each
  // bridge under it, or that there is none, and on the row of a page how
  // many facts of other news were left out.
  test("says what research found or missed on the way", () => {
    const bridge = "Eigen Labs closes EigenDA, its data service, to work on AI, so its customers move.";
    const words = "How do the facts connect?";
    const ran = (steps: ResearchStep[], pages: ReadPage[] = []): ResearchLine => ({ at: at(13, 9), runs: [{ n: 1, start: at(13, 1), steps, pages }] });
    const link = "https://example.org/one";
    const rows = (steps: ResearchStep[]) => history(ran(steps), undefined, today).slice(0, -1).map((r) => [r.kind, r.words, r.whole]);
    const found = { what: "bridge", words, found: true, answer: bridge, link, at: at(13, 9) };
    // One with no line in brief, from an earlier build or where the language
    // model gave none that fits, stands by its sentence, cut at the row's end.
    expect(rows([{ ...found, short: "EigenDA closes, customers move" }, found])).toEqual([
      ["asked", words, ""],
      ["found", "EigenDA closes, customers move", bridge],
      ["found", bridge, bridge],
    ]);
    expect(rows([{ what: "bridge", words, at: at(13, 9) }])).toEqual([["asked", words, ""], ["nothing", "Not found", ""]]);
    // A look that failed is no story without a bridge.
    expect(rows([{ what: "bridge", words, failed: true, at: at(13, 9) }])).toEqual([["asked", words, ""], ["failed", "Could not be looked for", ""]]);
    const pages = [
      { link, facts: 2, strayed: 3 },
      { link, facts: 0, strayed: 1 },
    ];
    expect(history(ran([], pages), undefined, today).map((r) => [r.kind, r.more])).toEqual([
      ["found", "2 facts, 3 of other news left out"],
      ["nothing", "1 of other news left out"],
      ["start", ""],
    ]);
  });

  // Drafts written without the background say so here, as Tim asked on 25
  // December 2026, and once a later Write wrote it that stands over the
  // drafts of the run, with the background to read.
  test("says when the background could not be written, and when it was", () => {
    const words = "Background for a newcomer";
    const failed = { what: "background", words, failed: true, at: at(13, 4) };
    const written = { what: "background", words, found: true, short: "Written", answer: "A devnet tests a fork.", at: at(13, 9) };
    const rows = (steps: ResearchStep[], drafted?: string) =>
      history({ at: at(13, 5), runs: [{ n: 1, start: at(13, 0), pages: [], steps, drafted }] }, undefined, today).map((r) => [r.kind, r.time, r.words, r.whole]);
    const without = [
      ["asked", "13:04", words, ""],
      ["failed", "13:04", "Could not be written", ""],
      ["start", "13:00", "Research run 1", ""],
    ];
    expect(rows([failed], at(13, 5))).toEqual([["drafted", "13:05", "Written", ""], ...without]);
    expect(rows([written, failed], at(13, 5))).toEqual([
      ["asked", "13:09", words, ""],
      ["found", "13:09", "Written", "A devnet tests a fork."],
      ["drafted", "13:05", "Written", ""],
      ...without,
    ]);
    // A run stopped before its drafts has none to stand over.
    expect(rows([written, failed]).map((r) => r[2])).toEqual([words, "Written", "Could not be written", "Research run 1"]);
  });

  // How the fact check of the drafts ended, where it left something: here
  // and nowhere on the cards, as the user asked of whatever the engine has
  // to say. The sentence no source says is cut at the row's end, and whole
  // a click away.
  test("says what the fact check of the drafts left", () => {
    const words = "Do the sources say what the drafts say?";
    const step = { what: "check", words, at: at(13, 4) };
    const rows = (steps: ResearchStep[]) =>
      history({ at: at(13, 5), runs: [{ n: 1, start: at(13, 0), pages: [], steps, drafted: at(13, 4) }] }, undefined, today).map((r) => [r.kind, r.words, r.whole]);
    const sentence = "Sky's vault is a reserve that backs USDS.";
    const left = [
      ["drafted", "Written", ""],
      ["asked", words, ""],
      ["failed", "The check did not answer", ""],
      ["nothing", `Not found: ${sentence}`, sentence],
      ["start", "Research run 1", ""],
    ];
    const failed = { ...step, failed: true, short: "The check did not answer" };
    expect(rows([failed, { ...step, answer: sentence }])).toEqual(left);
    expect(rows([{ ...step, found: true, at: at(13, 9) }, failed, { ...step, answer: sentence }])).toEqual([["asked", words, ""], ["found", "Checked", ""], ...left]);
  });

  // Why the app moved a story to Rejected by itself, as Tim asked on 25
  // December 2026 after a hack of January came as new: the closed
  // line says it, and in the list it stands over all else its run found.
  test("says a number has no story yet, until a later run or Write", () => {
    const run = { n: 1, start: at(13, 0), pages: [], steps: [{ what: "story", words: "Who moved the number, or why did it move?", answer: "17 accounts sent more.", at: at(13, 4) }] };
    const closed = { researching: false, place: 0, drafting: false };
    expect(line({ at: at(13, 5), runs: [run] }, closed, today)).toEqual(["Research", "No story yet", "13:05"]);
    expect(line({ at: at(13, 5), runs: [run] }, { ...closed, written: true }, today)).toEqual(["Research", "1 run", "13:05"]);
    expect(history({ at: at(13, 5), runs: [run] }, undefined, today).map((r) => [r.kind, r.words, r.whole ?? ""])).toEqual([
      ["asked", "Who moved the number, or why did it move?", ""],
      ["nothing", "No story yet", "17 accounts sent more."],
      ["start", "Research run 1", ""],
    ]);
    expect(line({ at: at(13, 9), runs: [{ n: 2, start: at(13, 6), pages: [] }, run] }, closed, today)).toEqual(["Research", "2 runs", "last 13:09"]);
  });

  test("says when old news happened", () => {
    const answer = "On January 8, 2026, the Truebit Protocol was exploited.";
    const link = "https://example.org/truebit";
    const steps = [
      { what: "when", words: "When did it happen?", found: true, short: "8 January 2026, old news", answer, link, at: at(13, 4) },
      { what: "reason", words: "Why did it happen?", at: at(13, 4) },
    ];
    const research = { at: at(13, 5), runs: [{ n: 1, start: at(13, 0), pages: [], steps, drafted: at(13, 5) }] };
    expect(line(research, { researching: false, place: 0, drafting: false }, today)).toEqual(["Research", "8 January 2026, old news", "13:05"]);
    const rows = history(research, undefined, today);
    expect(rows.slice(0, 3).map((r) => [r.kind, r.words, r.whole, r.link])).toEqual([
      ["drafted", "Written", "", ""],
      ["asked", "When did it happen?", "", ""],
      ["found", "8 January 2026, old news", answer, link],
    ]);
  });

  // Whether the user talked about it yesterday or last week, as they asked on
  // 27 December 2026: the days run on down the line, the later ones over the
  // newest run and the earlier ones under the oldest, and the closed line says
  // the last one before and the next one after.
  test("says the other days of its running story", () => {
    const later = [
      { brief: "2026-12-20", story: "d4", headline: "Fraxtal runs again", open: true },
      { brief: "2026-12-18", story: "c3", headline: "Fraxtal names the bug", sent: true },
    ];
    const earlier = [
      { brief: "2026-12-16", story: "b2", headline: "Fraxtal halts its chain", sent: true },
      { brief: "2026-12-14-2", story: "own-a1", headline: "Fraxtal finds a bug" },
    ];
    expect(line(two, rest, today, { later, earlier })).toEqual(["Research", "2 runs", "last 13:34", "continues 16 Dec", "goes on 18 Dec"]);
    expect(line(two, { researching: true, place: 2, drafting: false }, today, { earlier })).toEqual(["Research", "2nd in line"]);
    const rows = history(two, undefined, today, { later, earlier });
    const told = (r: (typeof rows)[number]) => [r.kind, r.time, r.words, r.more, r.told, r.up, r.down];
    expect(rows.slice(0, 2).map(told)).toEqual([
      ["told", "20 Dec", "Fraxtal runs again", "not sent yet", later[0], false, true],
      ["told", "18 Dec", "Fraxtal names the bug", "", later[1], true, true],
    ]);
    expect(rows[2].up).toBe(true);
    expect(rows.slice(-3).map(told)).toEqual([
      ["start", "", "Research run 1", "", null, true, true],
      ["told", "16 Dec", "Fraxtal halts its chain", "", earlier[0], true, true],
      ["told", "14 Dec", "Fraxtal finds a bug", "not sent", earlier[1], true, false],
    ]);
    // Only the runs at either end join the days, and with none told they end there.
    expect(history(two, undefined, today).filter((r) => r.kind === "start").map((r) => r.down)).toEqual([false, false]);
    expect(rows.filter((r) => r.kind === "start").map((r) => r.down)).toEqual([false, true]);
  });

  // A story is connected from the foot of this list, so one with words and no
  // research has it too, and one with neither has nothing to say.
  test("says of a story never researched that it has no runs once it has words", () => {
    const earlier = [{ brief: "2026-12-16", story: "b2", headline: "Fraxtal halts its chain", sent: true }];
    expect(line(undefined, rest, today)).toEqual([]);
    expect(line(undefined, rest, today, {}, true)).toEqual(["Research", "no runs"]);
    expect(line(undefined, rest, today, { earlier })).toEqual(["Research", "no runs", "continues 16 Dec"]);
    expect(history(undefined, undefined, today, { earlier }).map((r) => [r.words, r.up, r.down])).toEqual([["Fraxtal halts its chain", false, false]]);
  });

  test("names a page by its site and the last part of its path", () => {
    expect(shortLink("https://www.ethresear.ch/t/state-expiry")).toBe("ethresear.ch/…/state-expiry");
    expect(shortLink("https://ethresear.ch/state-expiry")).toBe("ethresear.ch/state-expiry");
    expect(shortLink("https://ethresear.ch/")).toBe("ethresear.ch");
    expect(shortLink("not a link")).toBe("not a link");
    // A long part keeps its ends, and is read as words, as Tim's report
    // of 17 December 2026 showed an address cut off what the page gave.
    expect(shortLink("https://etherscan.io/address/0xb1d1eae60eea9525032a6dcb4c1ce336a1de71be")).toBe("etherscan.io/…/0xb1d1eae6…de71be");
    expect(shortLink("https://t.me/%2ByytV8ZEI8")).toBe("t.me/+yytV8ZEI8");
  });
});
