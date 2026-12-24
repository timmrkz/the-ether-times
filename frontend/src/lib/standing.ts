// The models the app runs, as the settings put them: one list of each
// kind to choose from, and one line under the choice that says how it
// stands. Ported from the video app's lib/finding.ts, with its models in
// the cloud left out, since this app runs no paid model. The decisions are
// here rather than in the page, so the tests in standing.test.ts can walk
// every state somebody can click their way into: a model chosen and not
// downloaded, downloading, failed, or ready.
import { clock, fitNote, languageMemory, languageSize, size, type Download, type EmbeddingModel, type LanguageModel, type SpeechModel, type Standing } from "./api";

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
export type Line = { text: string; tone: Tone; state: LineState };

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
  if (f.failed) return { text: f.failed, tone: "err", state: "err" };
  const rest = f.rest;
  if (!rest) return { text: "Choose a model to judge and write with.", tone: "warn", state: "warn" };
  return { text: languageWords(rest, f.inUse), tone: toneOf(rest.state), state: rest.state };
}

function languageWords(rest: Standing, m?: LanguageModel): string {
  switch (rest.says) {
    case "fetch":
      return `Not downloaded yet. ${size(m?.missing ?? 0)}.`;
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
  if (!m) return { text: "No speech model is offered.", tone: "err", state: "err" };
  if (work.running || work.starting) return downloading(m.download, work.progress);
  if (work.failed) return { text: work.failed, tone: "err", state: "err" };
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

const toneOf = (state: LineState): Tone => (state === "ok" ? "" : state === "warn" ? "warn" : "err");

// The embedding model, in the shape of the others: one in the list, its
// size, and a line that says whether it groups by meaning now. Without it
// the items are grouped by their links, names and words, which is no
// failure, so a model not downloaded is a warning, not an error.
export function embeddingOptions(models: EmbeddingModel[]): ModelOption[] {
  return grouped(models, (m) => m.download, (m) => ({ detail: size(m.download) }));
}

export function embeddingStanding(
  m: EmbeddingModel | undefined,
  work: { progress?: Progress; running: boolean; starting: boolean; failed: string },
): Line {
  if (!m) return { text: "No embedding model is offered.", tone: "err", state: "err" };
  if (work.running || work.starting) return downloading(m.download, work.progress);
  if (work.failed) return { text: work.failed, tone: "err", state: "err" };
  const rest = m.standing;
  const text =
    rest.says === "fetch"
      ? `Not downloaded yet. ${size(m.download)}. Stories are grouped by links, names and words.`
      : `By ${m.maker}. Groups by meaning too.`;
  return { text, tone: toneOf(rest.state), state: rest.state };
}
