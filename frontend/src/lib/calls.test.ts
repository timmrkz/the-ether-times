import { beforeEach, describe, expect, test, vi } from "vitest";

// What the Go side answers a call with, and what reached the log.
const go = vi.hoisted(() => ({ answer: () => Promise.resolve() as Promise<unknown> }));
vi.mock("@wailsio/runtime", () => ({ Call: { ByName: () => go.answer() }, Events: { On: () => () => {} } }));

import { api, tellTo } from "./api";
import { answered, CALLS, type Method } from "./calls";

let lines: string[] = [];
let act = "a1";
beforeEach(() => {
  lines = [];
  act = "a1";
  go.answer = () => Promise.resolve();
  tellTo({ said: (line, how) => lines.push(`${how.act} ${how.level} ${line}`), acting: () => act });
});

describe("what a call says in the log", () => {
  test("a setting saved is a line with its name, of the act it was made for", async () => {
    const saving = api.setEditorSetting("style", "Never say game changer");
    act = "a2";
    await saving;
    expect(lines).toEqual(["a1 info answered: SetEditorSetting style"]);
  });

  test("a call that failed did nothing, and says why", async () => {
    go.answer = () => Promise.reject(new Error("the disk is full"));
    await expect(api.followChannel("main")).rejects.toThrow("the disk is full");
    expect(lines).toHaveLength(1);
    expect(lines[0]).toMatch(/^a1 warn calls: FollowChannel failed after \d+ ms: the disk is full$/);
  });

  // Q on a story, then J before Q is done: the act kept is Q's.
  test("a slow act is said under the press it came from, not the next one", async () => {
    const queueing = api.queue("3fa");
    act = "a2";
    await queueing;
    expect(lines).toEqual(["a1 info answered: Queue story 3fa"]);
  });

  test("a read and typing have no line", async () => {
    await api.today();
    await api.note("2026-12-22", "3fa", "why");
    expect(lines).toEqual([]);
  });

  // Whatever anyone typed, a key, a link, a note, a page, never reaches
  // the log, whichever call carries it. Every call is handed a word of
  // its own in each place, and only the places named here may be said: an
  // id, a day, or a name from a list of the app's own. A new call that
  // says a place it is not named with fails.
  test("no line holds what was typed or read", () => {
    const places: Record<string, string> = {
      // Stories and what is of them, by id.
      Accept: "0", TakeIn: "0", Reject: "0", RemoveStory: "0", Queue: "0", Reopen: "0", Undone: "0",
      SetMain: "01", FixLink: "0", Split: "01", Merge: "01", Move: "0", Place: "0", NoteDone: "1",
      Connect: "012", Disconnect: "012",
      // What is answered in the Laboratory, by the ids of its two stories, and
      // the number of the answer.
      AnswerMemory: "01",
      PickDraft: "0", EditDone: "1", Redraft: "0", Polish: "0", Research: "0", StopStory: "0",
      OpenItem: "01", OpenReadPage: "0", RewordPost: "01", OpenThread: "01",
      // Sources and tags, by id.
      RemoveSource: "0", PutBackSource: "0", AcceptSource: "0", PauseSource: "0", ResumeSource: "0",
      BringBackSource: "0", WireSource: "0", KeepSource: "0", UndoSource: "0", OpenSource: "0", OpenNewest: "0", NameSource: "0",
      // And which field of a tag was typed over.
      EditTag: "01", EditSuggested: "2", RemoveTag: "0", ForgetTag: "0",
      // Names from the app's own lists: a setting, a model, a kind, a
      // network, a channel, the versions of two builds, and a day or a time.
      OpenReport: "0", Listen: "0", CancelDownload: "0", UseLanguageModel: "0",
      InstallSpeechModel: "0", InstallLanguageModel: "0", InstallEmbeddingModel: "0",
      RemoveSpeechModel: "0", RemoveLanguageModel: "0", RemoveHelper: "0", RemoveEmbeddingModel: "0",
      SetEditorSetting: "0", SaveKey: "0", RemoveKey: "0", FollowChannel: "0", SetUpdateMode: "0", OpenBuildChanges: "01",
      OpenProfile: "0", OpenBriefLink: "0", CopySubject: "0", CopyEmail: "0", ShowBrief: "0", Publish: "0",
    };
    const given = ["SECRET0", "SECRET1", "SECRET2", "SECRET3"];
    const said = (m: Method) => given.map((_, i) => String(i)).filter((i) => {
      // An item is counted, its number in the story, so it is said one on.
      if (m === "OpenItem" && i === "1") return answered(m, ["3fa", 1])?.endsWith("source 2");
      return answered(m, given)?.includes(`SECRET${i}`);
    });
    const found = Object.fromEntries((Object.keys(CALLS) as Method[]).map((m) => [m, said(m).join("")]).filter(([, at]) => at));
    expect(found).toEqual(places);
    // Of what is saved together, the names are said and never the values,
    // but for a shortcut, whose value is a key.
    expect(answered("SaveSettings", [{ chrome: "SECRET" }])).toBe("answered: SaveSettings chrome");
  });

  test("the words say what was changed", () => {
    expect(answered("SaveSettings", [{ theme: "dark", least: 8 }])).toBe("answered: SaveSettings theme, least");
    expect(answered("SetShortcuts", [{ queue: "w", reject: "" }])).toBe("answered: SetShortcuts queue on w, reject on no key");
    expect(answered("OpenItem", ["3fa", 0])).toBe("answered: OpenItem story 3fa, source 1");
    expect(answered("Publish", ["", "v1"])).toBe("answered: Publish now");
    expect(answered("CheckForUpdates", [])).toBe("answered: CheckForUpdates");
  });
});
