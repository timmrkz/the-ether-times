import { beforeEach, describe, expect, test } from "vitest";
import { Saves, type Where } from "./saves.svelte";

const card: Where = { brief: "day", story: "s1", field: "wording" };
const note: Where = { brief: "day", story: "s1", field: "note" };
const subject: Where = { brief: "day", story: "", field: "subject" };

// What reached the Go side, whether it takes anything, and what is told.
let asked: string[] = [];
let full = false;
let over = false;
let said: string[] = [];
let dropped: string[] = [];
let saves: Saves;
beforeEach(() => {
  [asked, said, dropped, full, over] = [[], [], [], false, false];
  saves = new Saves({ failed: (e) => said.push(String(e)), over: () => over, dropped: (w) => dropped.push(w.story), shown: async () => void asked.push("shown") });
});
const ask = (what: string) => async () => {
  if (full) throw new Error("the disk is full");
  asked.push(what);
};
const keep = (where: Where, words: string) => saves.keep(where, words, ask(words));

describe("words that are saved", () => {
  test("are saved and logged in the order they were typed, whatever the field, before the act that waits, issue 573", async () => {
    let let_go = () => {};
    const held = new Promise<void>((go) => (let_go = go));
    void saves.keep(note, "why", () => held.then(ask("why")));
    void saves.done(note, ask("note logged"));
    void keep(card, "words");
    void saves.done(card, ask("card logged"));
    const act = saves.settled().then((kept) => asked.push(`act ${kept}`));
    let_go();
    await act;
    expect(asked).toEqual(["why", "note logged", "words", "card logged", "act true"]);
    expect(saves.places).toEqual([]);
  });

  test("typed on while a save is out go in one more, the latest alone", async () => {
    void keep(card, "a");
    void keep(card, "ab");
    await keep(card, "abc");
    expect(asked).toEqual(["abc"]);
  });

  test("a field left with nothing typed is logged all the same, which the note counts on", async () => {
    await saves.done(note, ask("logged"));
    expect(asked).toEqual(["logged"]);
  });
});

describe("words still being written down as their field goes, issue 672", () => {
  let said_down = (_: string) => {};
  const comes = () => saves.comes(note, new Promise((yes) => (said_down = yes)), (words) => ask(words)());

  test("hold up what takes them, their own logging too, and no other act", async () => {
    void comes();
    void saves.done(note, ask("note logged"));
    const write = saves.whole("s1").then((kept) => asked.push(`write ${kept}`));
    expect([saves.coming(note), saves.coming(card)]).toEqual([true, false]);
    await saves.settled().then(() => asked.push("done on another story"));
    expect(await saves.whole("s2")).toBe(true);
    said_down("why it sold");
    await write;
    expect(asked).toEqual(["done on another story", "why it sold", "note logged", "write true"]);
    expect(saves.coming(note)).toBe(false);
  });

  test("that could not be saved stay, whole", async () => {
    full = true;
    const kept = comes();
    said_down("why it sold");
    await kept;
    expect([saves.lost(note), saves.coming(note)]).toEqual(["why it sold", false]);
    full = false;
    expect(await saves.settled()).toBe(true);
    expect(asked).toEqual(["why it sold"]);
  });
});

describe("words that could not be saved, issue 571", () => {
  test("stay, are said once, and are logged only once they are saved", async () => {
    full = true;
    void keep(card, "words");
    await saves.done(card, ask("logged"));
    expect(saves.lost(card)).toBe("words");
    expect(saves.lost(note)).toBeNull();
    expect(await saves.settled()).toBe(false);
    expect(said).toEqual(["Error: the disk is full"]);
    full = false;
    expect(await saves.settled()).toBe(true);
    // Drawn until the window shows what the Go side has.
    expect(asked).toEqual(["words", "logged", "shown"]);
    expect(saves.lost(card)).toBeNull();
  });

  test("are saved with the next key, whole, and said again should that fail later", async () => {
    full = true;
    await keep(card, "one");
    full = false;
    await keep(card, "one two");
    expect(asked).toEqual(["one two"]);
    expect(saves.lost(card)).toBeNull();
    full = true;
    await keep(card, "one two three");
    expect(saves.lost(card)).toBe("one two three");
    expect(said).toHaveLength(2);
  });

  test("of one story hold no other's", async () => {
    full = true;
    await keep(card, "words");
    expect(await saves.settled("s2")).toBe(true);
    expect(await saves.settled("s1")).toBe(false);
    await keep(subject, "a title");
    expect(saves.places).toEqual([card, subject]);
  });

  test("are let go of once nothing takes them any more, so they hold nothing up", async () => {
    full = true;
    await keep(card, "words");
    over = true;
    expect(await saves.settled()).toBe(true);
    expect(saves.lost(card)).toBeNull();
    expect(dropped).toEqual(["s1"]);
    // Said as let go of, never as words that still stand there.
    await keep(card, "late");
    expect(dropped).toEqual(["s1", "s1"]);
    expect(said).toHaveLength(1);
    // A field logged after that says nothing either: its brief is over.
    await saves.done(card, ask("logged"));
    expect(said).toHaveLength(1);
  });
});
