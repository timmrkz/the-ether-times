import { describe, expect, test } from "vitest";
import type { LanguageModel, SmallModel, SpeechModel, Standing } from "./api";
import { languageOptions, languageStanding, smallStanding, speechOptions, speechStanding } from "./standing";

function model(name: string, over: Partial<LanguageModel> = {}): LanguageModel {
  return {
    name,
    title: name,
    maker: "Google",
    about: "",
    download: 9e9,
    needs: 20 * 2 ** 30,
    missing: over.installed === false ? (over.download ?? 9e9) : 0,
    helperBytes: 0,
    helperNeeds: 0,
    onDisk: over.installed === false ? 0 : (over.download ?? 9e9),
    url: "",
    installed: true,
    fit: "fits",
    recommended: false,
    inUse: false,
    standing: { state: "ok", says: "ready" },
    ...over,
  };
}

function speech(over: Partial<SpeechModel> = {}): SpeechModel {
  return {
    name: "parakeet",
    title: "Parakeet TDT 0.6B v3",
    about: "",
    maker: "NVIDIA",
    languages: "25 European languages",
    download: 640e6,
    unpacked: 670e6,
    url: "",
    recommended: true,
    installed: true,
    inUse: true,
    standing: { state: "ok", says: "ready" },
    ...over,
  };
}

// How a choice stands at rest, as the Go side judges it in standing.go.
// Here only how the settings word it and lay the work in hand over it.
const fetch: Standing = { state: "err", says: "fetch" };
const ready: Standing = { state: "ok", says: "ready" };
const idle = { running: false, starting: false, failed: "" };
const shown = (path: string) => path.replace("/Users/tim", "~");

describe("the language models to choose from", () => {
  test("the ones on this Mac first, then the ones to download, each the biggest first with its size", () => {
    const options = languageOptions([
      model("small", { download: 5e9 }),
      model("huge", { download: 20e9, installed: false }),
      model("big", { download: 17e9 }),
      model("tiny", { download: 1e9, installed: false }),
    ]);
    expect(options.map((o) => [o.group, o.value, o.detail])).toEqual([
      ["On this Mac", "big", "17.0 GB"],
      ["On this Mac", "small", "5.0 GB"],
      ["To download", "huge", "20.0 GB"],
      ["To download", "tiny", "1.0 GB"],
    ]);
  });

  test("only a model this Mac is short of memory for says so", () => {
    const [tight] = languageOptions([model("tight", { fit: "tight" })]);
    expect(tight).toMatchObject({ detail: "9.0 GB, tight on this machine", warn: true });
  });
});

describe("the line under the language model", () => {
  test("a model not downloaded says its size", () => {
    const m = model("gemma", { installed: false });
    expect(languageStanding({ rest: fetch, inUse: m })).toEqual({ text: "Not downloaded yet. 9.0 GB. Collect waits for it.", tone: "err", state: "err" });
  });

  test("a model that is ready says who made it and what it needs", () => {
    expect(languageStanding({ rest: ready, inUse: model("gemma") })).toEqual({ text: "By Google. 20 GB of memory.", tone: "", state: "ok" });
  });

  test("a model whose helper is still to come works, and says what the helper takes and brings", () => {
    const m = model("gemma", { missing: 461_766_784 });
    expect(languageStanding({ rest: { state: "ok", says: "helper" }, inUse: m })).toEqual({
      text: "By Google. 20 GB of memory. 462 MB more makes it faster.",
      tone: "",
      state: "ok",
    });
    const line = languageStanding({ rest: ready, inUse: m, fetching: m, progress: { bytes: 461_766_784, fraction: 0.5, remaining: 9 } });
    expect(line.text).toMatch(/^Downloading, 231 MB of 462 MB, .+ left$/);
  });

  test("a problem the Go side found is said in its words, in red", () => {
    const line = languageStanding({ rest: { state: "err", says: "problem", detail: "The file is cut short." }, inUse: model("gemma") });
    expect(line).toEqual({ text: "The file is cut short.", tone: "err", state: "err" });
  });

  test("while it downloads the line says how far and how long", () => {
    const m = model("gemma", { installed: false });
    const line = languageStanding({ rest: fetch, inUse: m, fetching: m, progress: { bytes: 9.5e9, fraction: 0.5, remaining: 90 } });
    expect(line.state).toBe("busy");
    // The model and its helper, though the model is here by now.
    expect(line.text).toMatch(/^Downloading, 4\.8 GB of 9\.5 GB, .+ left$/);
  });

  test("a download that stopped says why", () => {
    expect(languageStanding({ rest: fetch, inUse: model("gemma"), failed: "The connection was lost." })).toMatchObject({ state: "err", text: "The connection was lost." });
  });

  test("a download that failed is only a warning where the model works without it", () => {
    const line = languageStanding({ rest: { state: "ok", says: "helper" }, inUse: model("gemma", { missing: 461_766_784 }), failed: "The connection was lost." });
    expect(line).toMatchObject({ state: "warn", tone: "warn", whole: true });
  });

  test("nothing chosen asks for a choice", () => {
    expect(languageStanding({})).toMatchObject({ state: "err", text: "Choose a model to judge and write with. Collect waits for it." });
  });
});

describe("the line under the speech model", () => {
  test("a model that is here says who made it and what it hears", () => {
    expect(speechStanding(speech(), idle, shown)).toEqual({ text: "By NVIDIA. 25 European languages.", tone: "", state: "ok" });
  });

  test("a folder named by hand is said, as the page writes a path", () => {
    const m = speech({ standing: { state: "ok", says: "folder", detail: "/Users/tim/parakeet" } });
    expect(speechStanding(m, idle, shown).text).toBe("From ~/parakeet.");
  });

  test("a download on its way, then one that stopped, come before how it stands", () => {
    const m = speech({ installed: false, standing: { state: "warn", says: "fetch" } });
    expect(speechStanding(m, { ...idle, starting: true }, shown).state).toBe("busy");
    expect(speechStanding(m, { ...idle, failed: "Stopped." }, shown)).toMatchObject({ state: "warn", text: "Stopped." });
    expect(speechStanding(m, idle, shown)).toMatchObject({ state: "warn", text: "Not downloaded yet. 640 MB." });
  });

  test("with no speech model offered, it says so", () => {
    expect(speechStanding(undefined, idle, shown).state).toBe("warn");
  });

  test("the list holds every one, the size it takes once here", () => {
    expect(speechOptions([speech()])).toEqual([
      { value: "parakeet", label: "Parakeet TDT 0.6B v3", detail: "670 MB", group: "On this Mac" },
    ]);
  });
});

describe("the line under a small model", () => {
  const em = (installed: boolean): SmallModel => ({
    name: "e",
    title: "Qwen3 Embedding 0.6B",
    maker: "Alibaba",
    about: "",
    download: 639150592,
    needs: 0,
    url: "",
    installed,
    onDisk: installed ? 639150592 : 0,
    inUse: true,
    standing: installed ? { state: "ok", says: "ready" } : { state: "err", says: "fetch" },
  });
  const said = { kind: "embedding", does: "Groups by meaning too." };
  const rest = { running: false, starting: false, failed: "" };
  test("not downloaded says that Collect waits for it", () => {
    const line = smallStanding(em(false), said, rest);
    expect(line).toEqual({ text: "Not downloaded yet. 639 MB. Collect waits for it.", tone: "err", state: "err" });
  });
  test("downloaded says what it does", () => {
    expect(smallStanding(em(true), said, rest)).toEqual({ text: "By Alibaba. Groups by meaning too.", tone: "", state: "ok" });
  });
  test("none offered names the kind", () => {
    expect(smallStanding(undefined, said, rest).text).toBe("No embedding model is offered.");
  });
  test("a download on its way and one that failed are said in the line", () => {
    expect(smallStanding(em(false), said, { ...rest, running: true }).state).toBe("busy");
    expect(smallStanding(em(false), said, { ...rest, failed: "The network went away." }).text).toBe("The network went away.");
  });
});
