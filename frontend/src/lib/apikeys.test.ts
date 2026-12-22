import { describe, expect, it } from "vitest";
import type { KeyState } from "./api";
import { keyLine } from "./apikeys";

const key = (k: Partial<KeyState>): KeyState => ({ kind: "exa", title: "Exa API key", where: "", saved: false, connect: false, ...k });

describe("keyLine", () => {
  it("says whether a pasted key is saved", () => {
    expect(keyLine(key({ saved: true }))).toBe("Saved");
    expect(keyLine(key({}))).toBe("Not saved");
  });

  it("says which account the sign-in to X posts as", () => {
    const x = { kind: "x-posting" as const, title: "X account", connect: true };
    expect(keyLine(key({ ...x, saved: true, account: "ethertimes" }))).toBe("Connected as @ethertimes");
    expect(keyLine(key({ ...x, saved: true }))).toBe("Connected");
    expect(keyLine(key({ ...x, account: "ethertimes" }))).toBe("Not connected");
    expect(keyLine(key({ ...x, saved: true, account: "ethertimes", again: true }))).toBe("Posts as @ethertimes. Connect again to read its bookmarks");
  });
});
