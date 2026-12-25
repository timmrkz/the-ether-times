import { describe, expect, test } from "vitest";
import type { Download, ModelsState } from "./api";
import { settingsDot } from "./downloads.svelte";

const state = (...downloads: Partial<Download>[]): ModelsState => ({
  speech: [],
  language: [],
  embedding: [],
  memory: 0,
  hasServer: true,
  modelsDir: "",
  home: "",
  downloads: downloads.map((d) => ({ kind: "language", name: "m", state: "running", bytes: 1e9, fraction: -1, remaining: -1, ...d })),
});

describe("the dot on Settings in the sidebar", () => {
  test("pulses while a model downloads or X is being connected, as work on Updates does", () => {
    expect(settingsDot(state({ state: "running" }))).toBe("busy");
    // One running outweighs one that failed: work in hand is what shows.
    expect(settingsDot(state({ kind: "speech", state: "failed" }, { state: "running" }))).toBe("busy");
    // A sign-in to X waiting for X.
    expect(settingsDot(null, true)).toBe("busy");
  });

  test("is not there when nothing runs, a download failed or was stopped by hand", () => {
    expect(settingsDot(null)).toBe("");
    expect(settingsDot(state())).toBe("");
    // The page says why a download failed and clears it when another model
    // is chosen, so a dot here would outlive what it points to.
    expect(settingsDot(state({ state: "failed", error: "did not arrive as expected" }))).toBe("");
    expect(settingsDot(state({ state: "stopped" }))).toBe("");
  });
});
