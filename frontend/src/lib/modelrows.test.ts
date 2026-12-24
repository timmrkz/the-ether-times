import { describe, expect, it, vi } from "vitest";
import { api, helperRow, languageRow, removeModelRow, type LanguageModel } from "./api";
import { languageOptions, languageStanding } from "./standing";

const model: LanguageModel = {
  name: "big.gguf",
  title: "Big",
  maker: "Google",
  about: "",
  download: 14_400_000_000,
  needs: 17 * 2 ** 30,
  missing: 0,
  onDisk: 14_900_000_000,
  helperBytes: 500_000_000,
  helperNeeds: 2 ** 30,
  url: "",
  installed: true,
  fit: "fits",
  recommended: true,
  inUse: true,
  standing: { state: "ok", says: "ready" },
};

describe("a model and its helper as rows of Downloaded models", () => {
  it("says the same numbers under the choice, in the list and in the row, the helper in them", () => {
    expect(languageRow(model)).toMatchObject({ size: "14.9 GB", memory: "18 GB of memory", inUse: true });
    expect(languageOptions([model])[0].detail).toBe("14.9 GB");
    expect(languageStanding({ rest: model.standing, inUse: model }).text).toBe("By Google. 18 GB of memory.");
    expect(helperRow(model)).toMatchObject({ size: "500 MB of it", memory: "1 GB of it", inUse: false, helper: true });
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
