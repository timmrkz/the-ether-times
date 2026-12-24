import { describe, expect, it, vi } from "vitest";
import { api, helperRow, languageRow, removeModelRow, type LanguageModel } from "./api";

const model: LanguageModel = {
  name: "big.gguf",
  title: "Big",
  maker: "Google",
  about: "",
  download: 14_400_000_000,
  needs: 19_000_000_000,
  missing: 0,
  onDisk: 14_900_000_000,
  helperBytes: 500_000_000,
  url: "",
  installed: true,
  fit: "fits",
  recommended: true,
  inUse: true,
  standing: { state: "ok", says: "ready" },
};

describe("a model and its helper as rows of Downloaded models", () => {
  it("says the room each takes, and counts the model alone", () => {
    expect(languageRow(model).size).toBe("14.4 GB");
    expect(helperRow(model)).toMatchObject({ title: "Helper of Big", size: "500 MB", installed: true, helper: true });
    expect(languageRow(model).helper).toBeUndefined();
  });

  it("removes the helper alone from its row, and the model from the model's", async () => {
    const helper = vi.spyOn(api, "removeHelper").mockResolvedValue();
    const whole = vi.spyOn(api, "removeLanguageModel").mockResolvedValue();
    await removeModelRow(helperRow(model).name);
    expect(helper).toHaveBeenCalledWith("big.gguf");
    expect(whole).not.toHaveBeenCalled();
    await removeModelRow(languageRow(model).name);
    expect(whole).toHaveBeenCalledWith("big.gguf");
  });
});
