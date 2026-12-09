import { describe, expect, test } from "vitest";
import { sentence } from "./steps";

describe("a line of the engine's as a sentence", () => {
  test("starts with a capital", () => {
    expect(sentence("  unpacking the model ")).toBe("Unpacking the model");
  });
  test("says nothing for nothing", () => {
    expect(sentence("   ")).toBe("");
  });
});
