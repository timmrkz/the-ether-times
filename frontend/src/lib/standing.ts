// The models the app runs, as the settings put them: one list of each
// kind to choose from, and one line under the choice that says how it
// stands. Ported from the video app's lib/finding.ts, with its models in
// the cloud left out, since this app runs no paid model. The decisions are
// here rather than in the page, so the tests in standing.test.ts can walk
// every state somebody can click their way into: a model chosen and not
// downloaded, downloading, failed, or ready.
import { clock, fitNote, languageMemory, languageSize, size, type Download, type LanguageModel, type SmallModel, type SpeechModel, type Standing } from "./api";

export interface ModelOption {
  value: string;
  label: string;
  detail?: string;
  warn?: boolean;
  group: string;
}

// The two groups of a list of models: the ones on this Mac, and the ones
// that have to be downloaded before they do anything. The tick is the one
// chosen, as in any pop-up menu on the Mac. It meant downloaded before, so
// two models wore one and all stood under On this Mac, which the user found not
// to add up on 24 December 2026.
export const groupOf = (installed: boolean) => (installed ? "On this Mac" : "To download");

// The models of one kind to choose from: the ones here first, and in each
// group the biggest first by the size beside it, which is what a person
// reads the order by.
function grouped<M extends { name: string; title: string; installed: boolean }>(
  models: M[],
  bytes: (m: M) => number,
  said: (m: M) => { detail: string; warn?: boolean },
): ModelOption[] {
  return [...models]
    .sort((a, b) => Number(b.installed) - Number(a.installed) || bytes(b) - bytes(a))
    .map((m) => ({ value: m.name, label: m.title, ...said(m), group: groupOf(m.installed) }));
}

// The language models. Only a model this machine is short of memory for
// says so beside its size.
export function languageOptions(language: LanguageModel[]): ModelOption[] {
  return grouped(
    language,
    (m) => (m.installed ? m.onDisk : m.missing),
    (m) => {
      const { note, warn } = fitNote(m.fit);
      return { detail: warn ? `${languageSize(m)}, ${note.toLowerCase()}` : languageSize(m), warn };
    },
  );
}

// The speech models, the size unpacked once one is here and the download
// until then.
export function speechOptions(speech: SpeechModel[]): ModelOption[] {
  const bytes = (m: SpeechModel) => (m.installed ? m.unpacked : m.download);
  return grouped(speech, bytes, (m) => ({ detail: size(bytes(m)) }));
}

export type Tone = "" | "warn" | "err";
// How a line stands, which the mark before it and the frame round the list
// both show: the Go side's state, or busy while a download runs.
export type LineState = "ok" | "busy" | "warn" | "err";
// whole says the line wraps rather than being cut short, as why a download
// failed does.
export type Line = { text: string; tone: Tone; state: LineState; whole?: boolean };

// What a download on its way says of itself, see Download in models.go.
type Progress = Pick<Download, "bytes" | "fraction" | "remaining">;

// Everything the line under the language model depends on. How the
// choice stands at rest is the Go side's to judge, see
// cmd/ethertimes-app/standing.go. Here it is only worded, and the work
// in hand is laid over it.
export interface LanguageFacts {
  // How the model chosen stands at rest, or none when nothing is chosen.
  rest?: Standing;
  inUse?: LanguageModel;
  // The model being downloaded, and how far it has come.
  fetching?: LanguageModel;
  progress?: Progress;
  // Why the last download stopped.
  failed?: string;
}

// The one line under the language model, one short line in every state,
// so it fits beside the list and a button.
export function languageStanding(f: LanguageFacts): Line {
  if (f.fetching) return downloading(f.fetching.missing, f.progress);
  const rest = f.rest;
  if (f.failed) return failed(f.failed, rest?.state ?? "err");
  if (!rest) return { text: "Choose a model to judge and write with. Collect waits for it.", tone: "err", state: "err" };
  return { text: languageWords(rest, f.inUse), tone: toneOf(rest.state), state: rest.state };
}

function languageWords(rest: Standing, m?: LanguageModel): string {
  switch (rest.says) {
    case "fetch":
      return `Not downloaded yet. ${size(m?.missing ?? 0)}. Collect waits for it.`;
    case "problem":
      return rest.detail ?? "";
  }
  if (!m) return "";
  // Only a warning is worth the room, the way the list says it.
  const { note, warn } = fitNote(m.fit);
  const helper = rest.says === "helper" ? ` ${size(m.missing)} more makes it faster.` : "";
  return `By ${m.maker}. ${languageMemory(m)} of memory.${warn ? ` ${note}.` : ""}${helper}`;
}

// The one line under the speech model, like the line under the language
// model: the download in hand, then why the last one stopped, then how
// the speech model stands at rest, as the Go side judged it. shown writes
// a folder the way the page writes every path.
export function speechStanding(
  m: SpeechModel | undefined,
  work: { progress?: Progress; running: boolean; starting: boolean; failed: string },
  shown: (path: string) => string,
): Line {
  if (!m) return { text: "No speech model is offered.", tone: "warn", state: "warn" };
  if (work.running || work.starting) return downloading(m.download, work.progress);
  if (work.failed) return failed(work.failed, m.standing.state);
  const rest = m.standing;
  const text =
    rest.says === "problem"
      ? (rest.detail ?? "")
      : rest.says === "folder"
        ? `From ${shown(rest.detail ?? "")}.`
        : rest.says === "fetch"
          ? `Not downloaded yet. ${size(m.download)}.`
          : `By ${m.maker}. ${m.languages}.`;
  return { text, tone: toneOf(rest.state), state: rest.state };
}

// A download on its way, in the line of the card it was started from.
// asked is what there was to fetch, said until the Go side says how much
// it fetches in all.
function downloading(asked: number, p?: Progress): Line {
  const total = p?.bytes ?? asked;
  const done = p && p.fraction > 0 ? `${size(p.fraction * total)} of ${size(total)}` : size(total);
  const left = p && p.remaining > 0 ? `, ${clock(p.remaining)} left` : "";
  return { text: `Downloading, ${done}${left}`, tone: "", state: "busy" };
}

// Why a download failed, as bad as what is missing for it: a model the app
// needs, or, where the model is here, only what makes it faster. The Go side
// counts it the same, see modelNeeds in setup.go.
function failed(why: string, rest: Standing["state"]): Line {
  const state = rest === "ok" ? "warn" : rest;
  return { text: why, tone: toneOf(state), state, whole: true };
}

const toneOf = (state: LineState): Tone => (state === "ok" ? "" : state === "warn" ? "warn" : "err");

// The embedding model or the reading model, in the shape of the others: one in the list,
// its size, and a line that says what it does now, or that Collect waits for it.
export function smallOptions(models: SmallModel[]): ModelOption[] {
  return grouped(models, (m) => m.download, (m) => ({ detail: size(m.download) }));
}

export function smallStanding(
  m: SmallModel | undefined,
  said: { kind: string; does: string },
  work: { progress?: Progress; running: boolean; starting: boolean; failed: string },
): Line {
  if (!m) return { text: `No ${said.kind} model is offered.`, tone: "err", state: "err" };
  if (work.running || work.starting) return downloading(m.download, work.progress);
  if (work.failed) return failed(work.failed, m.standing.state);
  const rest = m.standing;
  const text =
    rest.says === "fetch"
      ? `Not downloaded yet. ${size(m.download)}. Collect waits for it.`
      : `By ${m.maker}. ${said.does}`;
  return { text, tone: toneOf(rest.state), state: rest.state };
}
