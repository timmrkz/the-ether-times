import { beforeEach, describe, expect, test, vi } from "vitest";

// What the Go side answers a call with, and what reached the log.
const go = vi.hoisted(() => ({ answer: () => Promise.resolve() as Promise<unknown> }));
vi.mock("@wailsio/runtime", () => ({ Call: { ByName: () => go.answer() }, Events: { On: () => () => {} } }));

import { api, tellTo } from "./api";
import { CALLS, did, type Method } from "./calls";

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
    expect(lines).toEqual(["a1 info did: SetEditorSetting style"]);
  });

  test("a call that failed did nothing, and says why", async () => {
    go.answer = () => Promise.reject(new Error("the disk is full"));
    await expect(api.followChannel("main")).rejects.toThrow("the disk is full");
    expect(lines).toHaveLength(1);
    expect(lines[0]).toMatch(/^a1 warn calls: FollowChannel failed after \d+ ms: the disk is full$/);
  });

  // The Go side joins the press to the decision log, so the act is not
  // written twice, see kept in applog.go.
  test("an act the decision log keeps, a read and typing have no line", async () => {
    await api.queue("3fa");
    await api.today();
    await api.note("2026-12-22", "3fa", "why");
    expect(lines).toEqual([]);
  });

  // Whatever anyone typed, a key, a link, a note, a page, never reaches
  // the log, whichever call carries it.
  test("no line holds what was typed or read", () => {
    const secret = "SECRET";
    const may: Partial<Record<Method, unknown[]>> = {
      SaveKey: ["x", secret],
      SetEditorSetting: ["style", secret],
      SaveSettings: [{ chrome: secret }],
      SetLinksOpen: ["chrome", secret],
      OpenProfile: ["x", secret],
      OpenReadPage: ["3fa", secret],
      Redraft: ["3fa", secret],
      RewordPost: ["3fa", "x", secret],
      Publish: ["", secret],
    };
    // Calls whose first word is the app's own: a name from a list of its,
    // an id or a day.
    const own = new Set(["OpenReport", "Listen", "CancelDownload", "UseLanguageModel", "FollowChannel", "SetUpdateMode", "RemoveKey", "OpenSource", "OpenNewest", "ShowBrief", "StopStory", "Polish", "Research", "OpenBriefLink", "SetShortcuts", "OpenThread", "OpenItem"]);
    const leaks = (Object.keys(CALLS) as Method[]).filter((m) => {
      if (own.has(m) || /^(Install|Remove)\w+Model$/.test(m)) return false;
      return did(m, may[m] ?? [secret, secret, secret, secret])?.includes(secret);
    });
    expect(leaks).toEqual([]);
  });

  test("the words say what was changed", () => {
    expect(did("SaveSettings", [{ theme: "dark", least: 8 }])).toBe("did: SaveSettings theme, least");
    expect(did("SetShortcuts", [{ queue: "w", reject: "" }])).toBe("did: SetShortcuts queue on w, reject on no key");
    expect(did("OpenItem", ["3fa", 0])).toBe("did: OpenItem story 3fa, source 1");
    expect(did("Publish", ["", "v1"])).toBe("did: Publish now");
    expect(did("CheckForUpdates", [])).toBe("did: CheckForUpdates");
  });
});
