import { describe, expect, test } from "vitest";
import type { Download, ModelsState } from "./api";
import { settingsDot } from "./downloads.svelte";

const state = (...downloads: Partial<Download>[]): ModelsState => ({
  speech: [],
  language: [],
  memory: 0,
  hasServer: true,
  modelsDir: "",
  home: "",
  downloads: downloads.map((d) => ({ kind: "language", name: "m", state: "running", fraction: -1, remaining: -1, ...d })),
});

describe("the dot on Settings in the sidebar", () => {
  test("is grey while a model downloads, as work on Updates is", () => {
    expect(settingsDot(state({ state: "running" }))).toBe("off");
    // One running outweighs one that failed: work in hand is what shows.
    expect(settingsDot(state({ kind: "speech", state: "failed" }, { state: "running" }))).toBe("off");
  });

  test("is red once a download failed, until the next one", () => {
    expect(settingsDot(state({ state: "failed", error: "did not arrive as expected" }))).toBe("err");
  });

  test("is not there when nothing runs, or a download was stopped by hand", () => {
    expect(settingsDot(null)).toBe("");
    expect(settingsDot(state())).toBe("");
    expect(settingsDot(state({ state: "stopped" }))).toBe("");
  });
});
