import { describe, expect, test } from "vitest";

import type { Collecting, SourceFinding, SourceRow, SourcesPage } from "./api";
import type { Tab } from "./sources";
import { addedProblem, oneLine, wires, actSaid, agoSaid, buttonRoom, cannotRead, placesSaid, columnsOf, tracks, counts, dollars, keptSort, lastCollected, lifeAct, foundSaid, nextSort, numbersSaid, inView, readsWhen, shown, sortOn, sorted, standing, startSort, stats } from "./sources";
import { asked, withKind } from "./kindsearch";

const row = (r: Partial<SourceRow>): SourceRow => ({
  id: 1,
  name: "x.com/example",
  kind: "X",
  address: "https://x.com/example",
  state: "active",
  health: "good",
  says: "OK",
  why: "",
  look: false,
  checked: null,
  items: 0,
  in_briefs: 0,
  cost: 0,
  page: "",
  life: "",
  costly: false,
  by: "",
  newest: null,
  moved: null,
  places: null,
  ...r,
});

describe("Sources", () => {
  test("says money in dollars and cents, and nothing for a free source", () => {
    expect(dollars(13_400_000)).toBe("$13.40");
    expect(dollars(5_000)).toBe("$0.01");
    expect(dollars(0)).toBe("$0.00");
    expect(dollars(-1)).toBe("—");
  });

  test("says when a source was collected, by the time today and the day before", () => {
    const now = new Date(2026, 11, 10, 15, 0);
    expect(lastCollected(new Date(2026, 11, 10, 6, 30).toISOString(), now)).toBe("06:30");
    expect(lastCollected(new Date(2026, 11, 8, 6, 30).toISOString(), now)).toBe("8 Dec");
    expect(lastCollected(null, now)).toBe("—");
  });

  // Failing lists the rows Go marks for a look, Suggested the suggested
  // ones, and the field narrows any tab to the sources whose name, kind
  // or address holds what was typed. The tabs count what Go counted.
  test("shows the rows of a tab that hold what was typed", () => {
    const rows = [
      row({ id: 1, name: "x.com/a", address: "https://x.com/a" }),
      row({ id: 2, name: "ethresear.ch", kind: "Forum", address: "https://ethresear.ch", health: "bad", look: true }),
      row({ id: 3, name: "EF blog", kind: "Feed", health: "warn", look: true }),
      row({ id: 4, name: "x.com/s", address: "https://x.com/s", state: "suggested", health: "warn" }),
      row({ id: 5, name: "wire", state: "retired", moved: "2026-12-14T10:00:00Z" }),
      row({ id: 6, name: "other wire", state: "wire", moved: "2026-12-15T10:00:00Z" }),
    ];
    const ids = (rs: SourceRow[]) => rs.map((r) => r.id);
    // Sources holds what is read for stories, apart from wires, retired
    // and suggested sources, which have tabs of their own.
    expect(ids(shown(rows, "sources", ""))).toEqual([1, 2, 3]);
    expect(ids(shown(rows, "retired", ""))).toEqual([5]);
    expect(ids(shown(rows, "wires", ""))).toEqual([6]);
    expect(ids(shown(rows, "failing", ""))).toEqual([2, 3]);
    expect(ids(shown(rows, "suggested", ""))).toEqual([4]);
    expect(ids(shown(rows, "sources", " FORUM "))).toEqual([2]);
    expect(ids(shown(rows, "failing", "blog"))).toEqual([3]);
    const page = { spent: 0, budget: 0, on_course: 0, read: 3, healthy: 1, failing: 1, empty: 1, look: 2, suggested: 1, sources: rows, probation: 20 };
    expect(counts(page)).toEqual({ sources: 3, suggested: 1, failing: 2, wires: 1, retired: 1 });
    // A row removed on Sources counts down there and on no other tab,
    // as it did on Suggested in the user's report of 16 December 2026.
    const costly = row({ id: 7, name: "x.com/paid", address: "https://x.com/paid", costly: true });
    const goneOn = new Map<number, Tab>([[7, "sources"]]);
    expect(ids(inView([...rows, costly], "sources", "", goneOn))).toEqual([1, 2, 3, 7]);
    expect(ids(inView([...rows, costly], "suggested", "", goneOn))).toEqual([4]);
    expect(ids(inView([...rows, costly], "suggested", "", new Map()))).toEqual([4, 7]);
  });

  // The column of buttons keeps the room of every source on the page,
  // not of the rows shown, so picking a kind moves no column.
  test("keeps the room of the widest buttons any source on the page offers", () => {
    const site = row({ id: 1, kind: "Site", places: { count: 0, seen: 0, failed: [], unread: [] } });
    const feed = row({ id: 2, kind: "Feed" });
    const retired = row({ id: 3, kind: "Forum", state: "retired" });
    const costly = row({ id: 4, costly: true });
    expect(buttonRoom([feed], false)).toEqual({ places: false, word: "", mark: true, wire: true });
    expect(buttonRoom([site, feed, retired], false)).toEqual({ places: true, word: "Bring back", mark: true, wire: true });
    expect(buttonRoom([costly, row({ id: 5, state: "suggested" })], true)).toEqual({ places: false, word: "Remove", mark: false, wire: false });
    // A wire is made a source again by a mark, in Wire's place.
    expect(buttonRoom([row({ id: 6, state: "wire" })], false)).toEqual({ places: false, word: "", mark: false, wire: true });
  });

  // A click on a kind shows the sources of that kind alone, kind:forum in
  // the search as Finder writes it, keeps the words typed, and a second
  // click on it shows every kind again. Kind matches whole: kind:x is X,
  // not every kind with an x in it.
  test("a click on a kind shows that kind alone, and again every kind", () => {
    const rows = [
      row({ id: 1, name: "x.com/a", address: "https://x.com/a" }),
      row({ id: 2, name: "ethresear.ch", kind: "Forum" }),
      row({ id: 3, name: "ethereum-magicians.org", kind: "Forum" }),
      row({ id: 4, name: "EF blog", kind: "Feed" }),
      row({ id: 5, name: "rwa.xyz", kind: "Data" }),
    ];
    const ids = (rs: SourceRow[]) => rs.map((r) => r.id);
    const forum = withKind("", "Forum");
    expect(forum).toBe("kind:forum");
    expect(ids(shown(rows, "sources", forum))).toEqual([2, 3]);
    expect(ids(shown(rows, "sources", withKind("magicians", "Forum")))).toEqual([3]);
    expect(withKind("magicians", "Forum")).toBe("kind:forum magicians");
    expect(withKind("kind:forum magicians", "Forum")).toBe("magicians");
    expect(withKind("kind:forum magicians", "Feed")).toBe("kind:feed magicians");
    expect(ids(shown(rows, "sources", "kind:x"))).toEqual([1]);
    expect(ids(shown(rows, "sources", "KIND:Data"))).toEqual([5]);
    // A kind still being typed narrows nothing yet.
    expect(ids(shown(rows, "sources", "kind:"))).toEqual([1, 2, 3, 4, 5]);
    expect(asked("blog kind:feed")).toEqual({ kind: "feed", words: "blog" });
    expect(asked("ethresear.ch")).toEqual({ kind: "", words: "ethresear.ch" });
  });

  test("says the three numbers on top as the mockup does", () => {
    const page: SourcesPage = {
      spent: 13_400_000,
      budget: 50_000_000,
      on_course: 46_300_000,
      read: 2,
      healthy: 1,
      failing: 1,
      empty: 0,
      look: 1,
      suggested: 0,
      sources: [row({}), row({ health: "bad" }), row({ state: "suggested" })],
      probation: 20,
    };
    expect(stats(page)).toEqual([
      { label: "Cost this month", value: "$13.40", sub: "of $50 · about $46 by month's end" },
      { label: "Healthy", value: "1 of 2", sub: "1 failing · 0 empty" },
      { label: "Suggested", value: "0", sub: "to add or remove" },
    ]);
  });

  // Suggested lists what the app found and the paid sources it suggests
  // removing, which stay in Sources as well.
  test("lists the costly sources under Suggested", () => {
    const rows = [row({ id: 1 }), row({ id: 2, costly: true, life: "Costs $3.20 this month, in none of the last 20 briefs" }), row({ id: 3, state: "suggested" })];
    expect(shown(rows, "suggested", "").map((r) => r.id)).toEqual([2, 3]);
    expect(shown(rows, "sources", "").map((r) => r.id)).toEqual([1, 2]);
  });

  // Health says a source's health alone, and Paused or Retired for one
  // the app does not read. Where it is in its life, why it was
  // suggested and why it might go are only behind its info mark.
  test("says where a source stands", () => {
    expect(standing(row({ health: "bad", says: "Failed" }))).toEqual({ tone: "err", words: "Failed", more: "" });
    // Why it failed is behind the info mark, after where it is in its life.
    expect(standing(row({ state: "probation", health: "bad", says: "Failed", life: "On probation, 12 briefs left", why: "Failed 1 of the last 4 collections: X answered 503" })).more).toBe(
      "On probation, 12 briefs left. Failed 1 of the last 4 collections: X answered 503",
    );
    // A site read but for some of its places warns, with how many failed.
    expect(standing(row({ health: "some", says: "2 failed", why: "2 of 4 places failed. Fees of Base: api.growthepie.com answered 503" }))).toEqual({
      tone: "warn",
      words: "2 failed",
      more: "2 of 4 places failed. Fees of Base: api.growthepie.com answered 503",
    });
    expect(standing(row({ state: "probation", says: "OK", life: "On probation, 12 briefs left" }))).toEqual({ tone: "", words: "OK", more: "On probation, 12 briefs left" });
    expect(standing(row({ state: "suggested", health: "new", says: "New", why: "Not collected yet", life: "Linked from 2 stories in briefs" }))).toEqual({
      tone: "off",
      words: "New",
      more: "Linked from 2 stories in briefs. Not collected yet",
    });
    expect(standing(row({ state: "retired", life: "Retired. In none of its 20 briefs on probation" })).words).toBe("Retired");
    expect(standing(row({ state: "paused", life: "Paused", health: "bad", says: "Failed" }))).toEqual({ tone: "off", words: "Paused", more: "" });
    expect(standing(row({ costly: true, says: "OK", life: "Costs $3.20 this month, in none of the last 20 briefs" }))).toEqual({
      tone: "",
      words: "OK",
      more: "Costs $3.20 this month, in none of the last 20 briefs",
    });
  });

  // Each state offers the one act that moves it on, and Add and Bring
  // back say what they did in the row's place.
  test("offers the act that moves a source on", () => {
    expect(lifeAct(row({ state: "suggested" }), false)?.label).toBe("Add");
    expect(lifeAct(row({ state: "active" }), false)?.label).toBe("Pause");
    expect(lifeAct(row({ state: "probation" }), false)?.label).toBe("Pause");
    expect(lifeAct(row({ state: "paused" }), false)?.label).toBe("Resume");
    expect(lifeAct(row({ state: "retired" }), false)?.label).toBe("Bring back");
    expect(lifeAct(row({ state: "wire" }), false)).toEqual({ act: "bring back", label: "Make a source" });
    expect(lifeAct(row({ state: "removed" }), false)).toBeNull();
    expect(lifeAct(row({ state: "active", costly: true }), true)).toBeNull();
    expect(lifeAct(row({ state: "active", costly: true }), false)?.label).toBe("Pause");
    expect(actSaid("keep", 12)).toBe("Removed from Suggested for 12 briefs");
    expect(actSaid("accept", 20)).toBe("Added, on probation for 20 briefs");
  });

  // Any source the user has taken in can be made a wire, its links followed, by
  // hand, paused and retired too, but not a suggestion or a wire.
  test("offers Wire on every source taken in that is not a wire", () => {
    for (const state of ["active", "probation", "paused", "retired"]) expect(wires(row({ state }), false)).toBe(true);
    for (const state of ["suggested", "wire", "removed"]) expect(wires(row({ state }), false)).toBe(false);
    expect(wires(row({ state: "active", costly: true }), true)).toBe(false);
    expect(actSaid("wire", 20)).toBe("A wire, its links followed, under Wires");
  });

  // A link pasted into the search finds the source it names, however it
  // was pasted, by the address Go makes of it, as Tim found on 17
  // December 2026 when x.com's link found nothing. Without that address
  // the words still narrow the rows as before.
  test("a pasted link finds the source it names", () => {
    const rows = [
      row({ id: 1, name: "x.com/etheconomiczone", address: "https://x.com/etheconomiczone" }),
      row({ id: 2, name: "x.com/other", address: "https://x.com/other" }),
      row({ id: 3, name: "ethresear.ch", kind: "Forum", address: "https://ethresear.ch" }),
    ];
    const ids = (rs: SourceRow[]) => rs.map((r) => r.id);
    const pasted = "https://twitter.com/EthEconomicZone?s=21";
    expect(ids(shown(rows, "sources", pasted))).toEqual([]);
    expect(ids(shown(rows, "sources", pasted, "https://x.com/EthEconomicZone"))).toEqual([1]);
    expect(ids(inView(rows, "sources", pasted, new Map(), "https://x.com/EthEconomicZone"))).toEqual([1]);
    expect(ids(shown(rows, "sources", "https://x.com/etheconomiczone"))).toEqual([1]);
    expect(ids(shown(rows, "sources", "x.com"))).toEqual([1, 2]);
  });

  // A column head sorts as Finder's do: words from A, numbers and times
  // from the most, a second click turns it round, and ties keep their
  // names in order.
  test("sorts by a column, ties by name", () => {
    const rs = [
      row({ id: 1, name: "ethresear.ch", kind: "Forum", items: 7, cost: -1, health: "good" }),
      row({ id: 2, name: "x.com/avsa", kind: "X", items: 6, cost: 40000, health: "good" }),
      row({ id: 3, name: "x.com/dannyryan", kind: "X", items: 0, cost: 10000, health: "bad" }),
      row({ id: 4, name: "blog.ethereum.org", kind: "Feed", items: 0, cost: -1, health: "warn" }),
      row({ id: 5, name: "source 10", kind: "Feed", items: 0, cost: -1, health: "good" }),
      row({ id: 6, name: "source 9", kind: "Feed", items: 0, cost: -1, health: "good" }),
    ];
    const names = (s: Parameters<typeof sorted>[1]) => sorted(rs, s).map((r) => r.name);
    expect(names(startSort)).toEqual(["blog.ethereum.org", "ethresear.ch", "source 9", "source 10", "x.com/avsa", "x.com/dannyryan"]);
    expect(names(nextSort(startSort, "name"))).toEqual(["x.com/dannyryan", "x.com/avsa", "source 10", "source 9", "ethresear.ch", "blog.ethereum.org"]);
    const items = nextSort(startSort, "items");
    expect(items).toEqual({ key: "items", down: true });
    expect(names(items)).toEqual(["ethresear.ch", "x.com/avsa", "blog.ethereum.org", "source 9", "source 10", "x.com/dannyryan"]);
    expect(names(nextSort(startSort, "cost")).slice(0, 2)).toEqual(["x.com/avsa", "x.com/dannyryan"]);
    expect(names(nextSort(startSort, "health")).slice(0, 2)).toEqual(["x.com/dannyryan", "blog.ethereum.org"]);
    expect(nextSort(startSort, "kind")).toEqual({ key: "kind", down: false });
    expect(names(nextSort(startSort, "kind"))).toEqual(["blog.ethereum.org", "source 9", "source 10", "ethresear.ch", "x.com/avsa", "x.com/dannyryan"]);
  });

  test("keeps the sort chosen, and starts from the name", () => {
    expect(keptSort(JSON.stringify({ key: "cost", down: true }))).toEqual({ key: "cost", down: true });
    expect(keptSort(null)).toEqual(startSort);
    expect(keptSort("{\"key\":\"nope\",\"down\":true}")).toEqual(startSort);
    expect(keptSort("not json")).toEqual(startSort);
  });

  // Suggested shows who found a suggestion, why and the newest thing it
  // said, as the canvas Tim picked on 12 December 2026 draws it. The
  // other tabs keep how each source is read.
  test("Suggested has its own columns, the others how a source is read", () => {
    const keys = (t: Parameters<typeof columnsOf>[0]) => columnsOf(t).map((c) => c.key);
    expect(keys("suggested")).toEqual(["name", "life", "newest"]);
    expect(keys("sources")).toEqual(["name", "kind", "health", "checked", "items", "in_briefs", "cost"]);
    expect(keys("failing")).toEqual(keys("sources"));
    // A wire is read as a source is, so Wires has the same columns.
    expect(keys("wires")).toEqual(keys("sources"));
    expect(columnsOf("suggested").map((c) => c.label)).toEqual(["Source", "Why it is suggested", "Latest post"]);
    // The heads are a word or two: how long the numbers count is said
    // once, by the mark in the table's corner, as Tim asked on 14
    // December 2026.
    expect(columnsOf("sources").map((c) => c.label)).toEqual(["Source", "Kind", "Health", "Collected", "Items", "In briefs", "Cost"]);
    expect(numbersSaid).toContain("last 30 days");
  });

  // Every column has its share of the width, out of 100, given once, a
  // column of words never more whatever it holds, so a long name cannot
  // push the buttons, which are last and as wide as they need, out of the
  // table, and a floor it never goes under.
  test("gives every column its share, its floor and the buttons their room", () => {
    for (const tab of ["sources", "suggested", "failing", "wires", "retired"] as const) {
      expect(columnsOf(tab).reduce((sum, c) => sum + c.share, 0)).toBe(100);
    }
    expect(tracks(columnsOf("suggested"))).toBe("minmax(12em, 30fr) minmax(14em, 40fr) minmax(10em, 30fr) max-content");
    // A kind, a health, a time, a count and a sum are never cut short:
    // their column is never narrower than what it holds, and a window
    // narrower than that scrolls the table sideways, as Tim chose on 19
    // December 2026.
    expect(columnsOf("sources").filter((c) => c.fit).map((c) => c.key)).toEqual(["kind", "health", "checked", "items", "in_briefs", "cost"]);
    expect(tracks(columnsOf("sources"))).toContain("minmax(max-content, 11fr)");
    // Every column of words keeps room for its first words.
    for (const tab of ["sources", "suggested", "failing", "wires", "retired"] as const) {
      expect(columnsOf(tab).every((c) => c.fit || (c.least ?? 0) > 0)).toBe(true);
    }
  });

  // Under a suggestion's name, its kind and who found it, and under its
  // latest post how long ago.
  test("says how a suggestion was found, and how long ago its post was", () => {
    expect(foundSaid(row({ kind: "Feed", by: "Exa" }))).toBe("Feed, found by Exa");
    expect(foundSaid(row({ kind: "GitHub", by: "GitHub" }))).toBe("GitHub, found among the team's repositories");
    expect(foundSaid(row({ kind: "Feed", by: "Briefs" }))).toBe("Feed, found in your briefs");
    expect(foundSaid(row({ kind: "GitHub", by: "Note" }))).toBe("GitHub, found in your notes");
    expect(foundSaid(row({ kind: "Forum", by: "Research" }))).toBe("Forum, found by research");
    expect(foundSaid(row({ kind: "Site", by: "Wires" }))).toBe("Site, found behind your wires");
    expect(foundSaid(row({ kind: "X", by: "Picks" }))).toBe("X, found in your bookmarks");
    expect(foundSaid(row({ kind: "X", by: "" }))).toBe("X");

    const now = new Date(2026, 11, 12, 15, 0);
    const at = (days: number) => new Date(now.getTime() - days * 24 * 3600 * 1000).toISOString();
    expect(agoSaid(at(0), now)).toBe("today");
    expect(agoSaid(at(1), now)).toBe("1 day ago");
    expect(agoSaid(at(35), now)).toBe("35 days ago");
  });

  // Why sorts A first, Newest newest first, a row never
  // read last, and ties keep their names in order.
  test("sorts suggestions by why, and by their latest post", () => {
    const rs = [
      row({ id: 1, name: "relay", by: "GitHub", life: "Same owner", newest: { title: "v0.4.0", at: "2026-12-12T10:00:00Z" } }),
      row({ id: 2, name: "blog", by: "Briefs", life: "Linked from 2 stories", newest: { title: "v2.3", at: "2026-12-10T10:00:00Z" } }),
      row({ id: 3, name: "forum", by: "Exa", life: "Where a story started", newest: null }),
      row({ id: 4, name: "another", by: "Briefs", life: "Linked from a story", newest: { title: "x", at: "2026-12-11T10:00:00Z" } }),
    ];
    const names = (key: Parameters<typeof nextSort>[1]) => sorted(rs, nextSort(startSort, key)).map((r) => r.name);
    expect(names("life")).toEqual(["blog", "another", "relay", "forum"]);
    expect(nextSort(startSort, "newest")).toEqual({ key: "newest", down: true });
    expect(names("newest")).toEqual(["relay", "another", "blog", "forum"]);
    expect(keptSort(JSON.stringify({ key: "newest", down: true }))).toEqual({ key: "newest", down: true });
    // Chosen on Suggested, Newest sorts nothing on Sources, which has no
    // such column: All shows its rows by name.
    expect(sortOn(columnsOf("sources"), { key: "newest", down: true })).toEqual(startSort);
    expect(sortOn(columnsOf("suggested"), { key: "newest", down: true })).toEqual({ key: "newest", down: true });
    expect(sortOn(columnsOf("sources"), { key: "cost", down: true })).toEqual({ key: "cost", down: true });
  });
});

describe("a site's map", () => {
  const places = { count: 1212, seen: 38, failed: [{ name: "Weekly fees paid to Aave V3", why: "it answered 404" }], unread: ["Yields"] };

  test("says how many places it holds and how many were visited", () => {
    expect(placesSaid(places)).toBe("1,212 places on the site. Each collection visits some of them, 38 so far");
    expect(placesSaid({ ...places, count: 1, seen: 0 })).toBe("1 place on the site. Each collection visits some of them, 0 so far");
    expect(placesSaid({ ...places, count: 0, seen: 0 })).toBe("Not mapped yet. The next collection reads the site's index");
  });

  test("names what the walk could not read, not what no reader reads", () => {
    expect(cannotRead(places)).toEqual(["Weekly fees paid to Aave V3: it answered 404"]);
    expect(cannotRead({ ...places, failed: [] })).toEqual([]);
    expect(cannotRead(null)).toEqual([]);
  });

  // Retired keeps every retired source with why and when, so one can be
  // brought back, as Tim asked on 15 December 2026, and its Retired
  // column sorts them by when.
  test("Retired lists why and when, sorted by when on a click", () => {
    expect(columnsOf("retired").map((c) => c.key)).toEqual(["name", "life", "moved"]);
    const start = sortOn(columnsOf("retired"), startSort);
    expect(start).toEqual({ key: "name", down: false });
    const fresh = sortOn(columnsOf("retired"), { key: "newest", down: true });
    expect(fresh).toEqual({ key: "moved", down: true });
    const rows = [
      row({ id: 1, name: "a", state: "retired", moved: "2026-12-10T10:00:00Z" }),
      row({ id: 2, name: "b", state: "retired", moved: "2026-12-14T10:00:00Z" }),
    ];
    expect(sorted(rows, fresh).map((r) => r.id)).toEqual([2, 1]);
    expect(keptSort(JSON.stringify({ key: "moved", down: true }))).toEqual({ key: "moved", down: true });
  });

  // A wire is read as any source is, so Wires shows what Sources shows,
  // its health and numbers, and why it is a wire and since when is behind
  // its Health, as Tim asked on 16 December 2026.
  test("Wires has the columns of Sources and says why behind Health", () => {
    expect(columnsOf("wires")).toEqual(columnsOf("sources"));
    const wire = row({ state: "wire", life: "A wire since 15 December, its links followed to where its news started" });
    expect(standing(wire).more).toContain("A wire since 15 December");
  });
});

describe("readsWhen", () => {
  const told = (c: Partial<Collecting>): Collecting => ({ running: true, stopping: false, done: 3, total: 9, found: 4, stage: "", stage_done: 0, stage_total: 0, last: null, ...c });
  const finding = (running: boolean) => ({ running }) as SourceFinding;

  // Issue 228: Sources read its whole list on every event of a run, about
  // once a second and once for each story judged.
  test("a run told again with only its stories moved on reads nothing", () => {
    const judging = told({ done: 9, stage: "judge", stage_done: 1, stage_total: 40, working: ["a", "b"] });
    expect(readsWhen(told({ done: 9, stage: "judge", stage_done: 2, stage_total: 40, working: ["b"] }), null)).toBe(readsWhen(judging, null));
    expect(readsWhen(told({ done: 9, stage: "draft", units: { read: 9, judge: 40 } }), null)).toBe(readsWhen(judging, null));
  });

  test("a source read, a run started or ended and Find sources started or ended each read the list", () => {
    const at = readsWhen(told({}), finding(false));
    expect(readsWhen(told({ done: 4 }), finding(false))).not.toBe(at);
    expect(readsWhen(told({ running: false }), finding(false))).not.toBe(at);
    expect(readsWhen(told({}), finding(true))).not.toBe(at);
    expect(readsWhen(null, null)).not.toBe(at);
  });
});

// A list of links pasted into the field stays one link a line apart, as
// Tim asked to add a list of X accounts at once on 21 December 2026: a
// text field joins the lines of a paste, which ran the links together.
describe("a paste of links", () => {
  test("lands on one line, its lines parted by a space", () => {
    expect(oneLine("https://x.com/lookonchain\nhttps://x.com/OnchainLens\r\n  https://x.com/zachxbt\n")).toBe(
      "https://x.com/lookonchain https://x.com/OnchainLens https://x.com/zachxbt",
    );
    expect(oneLine("one line")).toBe("one line");
  });
  test("says why the links left were not added, or that all were there", () => {
    expect(addedProblem({ added: 2, ids: [1, 2], there: 1, left: "https://x.com/home", why: "https://x.com/home: not an X account." })).toBe("https://x.com/home: not an X account.");
    expect(addedProblem({ added: 0, ids: [], there: 3, left: "", why: "" })).toBe("these sources are there already");
    expect(addedProblem({ added: 0, ids: [], there: 1, left: "", why: "" })).toBe("this source is there already");
    expect(addedProblem({ added: 2, ids: [1, 2], there: 1, left: "", why: "" })).toBe("");
  });
});
