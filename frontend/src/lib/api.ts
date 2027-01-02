// Typed calls into the Go side. The names match the methods of the EtherTimes
// service in main.go.
import { Call, Events } from "@wailsio/runtime";
import { answered, type Method } from "./calls";

// Every call into the Go side. One that did something says so in the
// app's log once it went well, see lib/calls.ts, which has every method.
// One that fails, or takes longer than a person waits without noticing,
// goes to the log too, and so do the calls of a second with more of them
// than the app makes on its own, which is what a loop gone wrong looks
// like. Each line carries the act the call was made for, whatever the
// person did while it ran. See lib/said.ts.
const call = <T>(method: Method, ...args: unknown[]): Promise<T> => {
  const p = Call.ByName(`main.EtherTimes.${method}`, ...args) as Promise<T>;
  if (method === "Said" || method === "Acted") return p;
  const from = performance.now();
  const act = log.acting();
  counted(method);
  return p.then(
    (v) => {
      const ms = performance.now() - from;
      const line = answered(method, args);
      if (line) log.said(line, { level: "info", act });
      if (ms > SLOW) log.said(`calls: ${method} took ${Math.round(ms)} ms`, { level: "warn", act });
      return v;
    },
    (e: unknown) => {
      const why = e instanceof Error ? e.message : String(e);
      log.said(`calls: ${method} failed after ${Math.round(performance.now() - from)} ms: ${why}`, { level: "warn", act });
      throw e;
    },
  );
};

// What the log is told through, set by lib/said.ts, which needs this file
// and so cannot be imported here.
type CallLog = {
  said: (line: string, how: { level: "info" | "warn"; act?: string }) => void;
  // The act now, as a call begins.
  acting: () => string;
};
let log: CallLog = { said: () => {}, acting: () => "" };

export function tellTo(to: CallLog) {
  log = to;
}

// A call slower than this is said, in ms. Low enough to catch what a
// person feels as the app taking a moment, see SLOWLY in said.ts.
const SLOW = 150;

// More calls than this in a second are said, with which they were.
const MANY = 60;

let second = 0;

let calls = new Map<string, number>();

function counted(method: string) {
  const now = Math.floor(performance.now() / 1000);
  if (now !== second) {
    const n = [...calls.values()].reduce((a, b) => a + b, 0);
    if (n > MANY) {
      const most = [...calls].sort((a, b) => b[1] - a[1]).slice(0, 5);
      log.said(`calls: ${n} in one second, ${most.map(([m, k]) => `${m} ${k}`).join(", ")}`, { level: "warn" });
    }
    second = now;
    calls = new Map();
  }
  calls.set(method, (calls.get(method) ?? 0) + 1);
}

// One piece of other people's work the app is made of or brings with it,
// and its licence. The texts are asked for one at a time, by name.
export interface LicenceNotice {
  name: string;
  version: string;
  licence: string;
  url: string;
  part: string;
  note?: string;
  texts: string[];
}

// The app's log as Settings shows it, see LogStatus in
// applog.go: the file in use, how many files there are with the older
// ones, and what they hold together. No path while the app keeps no log.
export interface LogStatus {
  path: string;
  files: number;
  bytes: number;
  lines: number;
  // The last toasts the app showed, newest first, see LoggedToast. Null
  // from a log that could not be read.
  toasts: LoggedToast[] | null;
}

// A toast the app showed, read back from its log: when, in ms since
// 1970, and its words.
export interface LoggedToast {
  at: number;
  text: string;
}

// The models the app runs, as Settings edits them. Empty paths mean the
// models in the models folder. See Settings in settings.go.
export interface Settings {
  llmModel: string;
  asrModel: string;
}

// One setting of the brief, the editor, the budgets or the places Publish
// sends to, with its value and its default, see internal/store/settings.go.
export interface EditorSetting {
  key: string;
  value: unknown;
  description: string;
  // number, text or a switch, so the field fits.
  kind: "number" | "text" | "switch";
  group: "budgets" | "brief" | "editor" | "publish" | "links";
  min?: number;
  // What the value stands for, in words under the name.
  says?: string;
  updated_at?: string;
}

// What a paid API spent this month and may spend, in millionths of a
// dollar, see internal/store/budgets.go.
export interface Budget {
  api: "x" | "exa";
  spent_micros: number;
  budget_micros: number;
}

// The keys, see internal/keys: the five of the spec, the sign-in that
// posts on X and the signer that casts on Farcaster.
export type KeyKind = "x" | "exa" | "neynar" | "github" | "ghost" | "x-posting" | "farcaster-signer";

// One of the keys, never with the key itself: only whether it is there,
// in its file or the environment, see internal/keys. A key the app makes
// by connecting, connect, says the account it posts as.
export interface KeyState {
  kind: KeyKind;
  title: string;
  where: string;
  saved: boolean;
  connect: boolean;
  account?: string;
  // For the sign-in to X: whether it is to be connected once more so the
  // app may read its bookmarks, with the Client ID it has.
  again?: boolean;
  // For the sign-in to X: whether one waits for X, and why the last one
  // failed, until the next Connect.
  connecting?: boolean;
  failed?: string;
}

export interface Check {
  name: string;
  ok: boolean;
  detail: string;
  // For a tool the app carries: the version it says it is, where it is,
  // and its SHA-256, read again on every check.
  version?: string;
  path?: string;
  sha256?: string;
}

// One speech model that can be installed, as the setup and the settings
// see it. The engine holds the list, so a new model is one entry there and
// nothing here changes.
export interface SpeechModel {
  name: string;
  title: string;
  about: string;
  maker: string;
  languages: string;
  // What the download costs and what it costs on disk once it is there,
  // in bytes. Both are said before anything starts.
  download: number;
  unpacked: number;
  url: string;
  // The one the app offers when nobody has chosen.
  recommended: boolean;
  installed: boolean;
  // Whether the app hears with it: the first one installed, or the first
  // one offered while none is.
  inUse: boolean;
  // How it stands picked in the list, with no folder named by hand.
  standing: Standing;
}

// How a choice of model stands at rest, as the Go side judges it, see
// cmd/ethertimes-app/standing.go. state is whether it can do its work
// now, says what the line under the choice says, in the settings' words,
// and detail the problem or the folder it names.
export interface Standing {
  state: "ok" | "warn" | "err";
  says: "cloud" | "fetch" | "ready" | "helper" | "folder" | "problem";
  detail?: string;
}

// One thing that is not set up yet, see setup.go. id is the row of Settings
// that says it, state is err while the app does no work without it, find is
// what Settings is searched for to show that row, and fetching says it is on
// its way.
export interface Need {
  id: string;
  state: "warn" | "err";
  name: string;
  why: string;
  find: string;
  fetching: boolean;
}

// How a place Publish sends to stands, by its setting, and what it needs.
export interface PlaceSetup {
  id: string;
  ready: boolean;
  needs: string;
  // What is missing while its address is typed and not saved yet.
  typed: string;
}

export interface Setup {
  needs: Need[];
  places: PlaceSetup[];
}

// One model that can judge and write. A model runs from memory, so what decides
// whether a machine can have one is not the download but what it takes to
// run.
export interface LanguageModel {
  name: string;
  title: string;
  // Who made it. A list of models is read by maker first: Google's Gemma
  // and Meta's Llama are the same kind of thing from two houses.
  maker: string;
  about: string;
  // Bytes of the model, and bytes of memory to run.
  download: number;
  needs: number;
  // Bytes still to fetch, its helper with it or its helper alone, and
  // bytes it takes on the disk now.
  missing: number;
  onDisk: number;
  // What its helper takes of that, and the memory it takes beside needs,
  // or 0 without one.
  helperBytes: number;
  helperNeeds: number;
  url: string;
  installed: boolean;
  // What this machine can do with it: "fits", "tight", "too big", or
  // "unknown" where the machine would not say how much memory it has.
  fit: "fits" | "tight" | "too big" | "unknown";
  // Whether this is the one to offer this machine, which is the largest it
  // can hold. It belongs to the machine and not to the model.
  recommended: boolean;
  // Whether stories are judged and drafted with it: the file named in the settings, or
  // with none named the only one there is.
  inUse: boolean;
  // How it stands as the one in use.
  standing: Standing;
}

// One row of a list of models, as the list draws it. Speech models and
// language models are the same kind of thing on screen, so they are one
// component and each screen says what to put in the row.
export interface ModelRow {
  name: string;
  // What the install of it is called, which is the model's own title. What
  // the row shows may say more, like who made it.
  label: string;
  title: string;
  // The columns of its row: who made it, the memory it needs where that is
  // known, and its size, the download before it is here and the room it
  // takes once it is.
  maker: string;
  memory: string;
  size: string;
  installed: boolean;
  // Whether it is the one in use, which wears the tick the choice has.
  inUse: boolean;
  // The room it takes on the disk, said when it is removed.
  room: string;
  // Whether the memory it needs is tight or too much for this machine,
  // which the memory it needs then wears in the colour of a warning.
  warn?: boolean;
  // Set on the line of a model's helper, which belongs to the row above it
  // and is no model to count.
  helper?: boolean;
}

// The kinds of model, one download of each at a time.
export type ModelKind = "speech" | "language" | "embedding" | "reading";

// The embedding model, which groups items by meaning, or the reading model, which marks the
// words that answer a question, see SmallModelView in models.go. There is one of each, in
// use once it is here.
export interface SmallModel {
  name: string;
  title: string;
  maker: string;
  about: string;
  // Bytes to fetch. Needs is left at 0: it is small and not judged.
  download: number;
  needs: number;
  url: string;
  installed: boolean;
  // What it takes on this Mac, 0 while it is not here.
  onDisk: number;
  inUse: boolean;
  standing: Standing;
}

// A model on its way, see Download in models.go. A download that ended
// well is no download any more: its model is installed.
export interface Download {
  kind: ModelKind;
  name: string;
  state: "running" | "failed" | "stopped";
  // How much it fetches in all.
  bytes: number;
  // How far it has come, from 0 to 1, or -1 when it cannot say.
  fraction: number;
  // Seconds left, or -1 when it cannot say.
  remaining: number;
  said?: string;
  error?: string;
}

// Everything Settings shows of the models, see ModelsState in models.go.
export interface ModelsState {
  speech: SpeechModel[];
  language: LanguageModel[];
  embedding: SmallModel[];
  reading: SmallModel[];
  memory: number;
  hasServer: boolean;
  downloads: Download[];
  modelsDir: string;
  home: string;
}

export function onModels(fn: (m: ModelsState) => void): () => void {
  return Events.On("models", (ev) => fn(ev.data as ModelsState));
}

export const api = {
  platform: () => call<string>("Platform"),
  // Lines for the app's log, see lib/said.ts.
  said: (lines: { at: number; text: string; level?: string; act?: string; toast?: boolean }[]) => call<void>("Said", lines),
  // What the person did, so the lines the Go side writes for it carry its
  // id, see Acted in applog.go.
  acted: (act: { id: string; at: number; what: string }) => call<void>("Acted", act),
  // When the page came how far as the app opened, see lib/opening.ts.
  opened: (at: { asked: number; loaded: number; seen: number; painted: number; today: number; frame: number }) => call<void>("Opened", at),
  // Report a Problem, see bugs.go and report.go.
  reportProblem: (what: string) => call<string>("ReportProblem", what),
  openReport: (how: string) => call<void>("OpenReport", how),
  reportAbout: (text: string) => call<void>("ReportAbout", text),
  reportWindowOpen: () => call<boolean>("ReportWindowOpen"),
  reportDraft: () => call<ReportDraft>("ReportDraft"),
  saveReportText: (text: string) => call<void>("SaveReportText", text),
  attachPictures: () => call<ReportDraft>("AttachPictures"),
  attachPasted: (name: string, data: string) => call<ReportDraft>("AttachPasted", name, data),
  removePicture: (id: string) => call<ReportDraft>("RemovePicture", id),
  putBackPicture: (id: string) => call<ReportDraft>("PutBackPicture", id),
  clearReport: () => call<ReportDraft>("ClearReport"),
  // Dictate, see listen.go.
  listen: (who: string) => call<number>("Listen", who),
  stopListening: () => call<Dictation>("StopListening"),
  cancelListening: () => call<void>("CancelListening"),
  settleListening: (recording: number, pieces: number, text: string) => call<void>("SettleListening", recording, pieces, text),
  breakListening: (recording: number, pieces: number) => call<void>("BreakListening", recording, pieces),
  licences: () => call<LicenceNotice[]>("Licences"),
  licenceText: (name: string) => call<string>("LicenceText", name),
  chrome: (window: ChromeWindow) => call<Chrome>("Chrome", window),
  // The app's log, in Settings.
  appLog: () => call<LogStatus>("AppLog"),
  watchAppLog: (on: boolean) => call<void>("WatchAppLog", on),
  showAppLog: () => call<void>("ShowAppLog"),
  removeAppLog: () => call<LogStatus>("RemoveAppLog"),
  // The models, see models.go.
  getSettings: () => call<Settings>("GetSettings"),
  saveSettings: (changed: Partial<Settings>) => call<void>("SaveSettings", changed),
  models: () => call<ModelsState>("Models"),
  setup: () => call<Setup>("Setup"),
  installSpeechModel: (name: string) => call<void>("InstallSpeechModel", name),
  installLanguageModel: (name: string) => call<void>("InstallLanguageModel", name),
  cancelDownload: (kind: ModelKind) => call<void>("CancelDownload", kind),
  removeSpeechModel: (name: string) => call<void>("RemoveSpeechModel", name),
  removeHelper: (name: string) => call<void>("RemoveHelper", name),
  removeLanguageModel: (name: string) => call<void>("RemoveLanguageModel", name),
  useLanguageModel: (name: string) => call<string>("UseLanguageModel", name),
  installEmbeddingModel: (name: string) => call<void>("InstallEmbeddingModel", name),
  removeEmbeddingModel: (name: string) => call<void>("RemoveEmbeddingModel", name),
  installReadingModel: (name: string) => call<void>("InstallReadingModel", name),
  removeReadingModel: (name: string) => call<void>("RemoveReadingModel", name),
  // The settings of the brief, the budgets and the keys, see settings.go.
  editorSettings: () => call<EditorSetting[]>("EditorSettings"),
  setEditorSetting: (key: string, text: string) => call<void>("SetEditorSetting", key, text),
  budgets: () => call<Budget[]>("Budgets"),
  keys: () => call<KeyState[]>("Keys"),
  saveKey: (kind: KeyKind, key: string) => call<void>("SaveKey", kind, key),
  removeKey: (kind: KeyKind) => call<void>("RemoveKey", kind),
  // The sign-in to X, see xsignin.go: it returns once X sent Tim back.
  connectX: (clientID: string) => call<void>("ConnectX", clientID),
  cancelConnectX: () => call<void>("CancelConnectX"),
  // Updates, see updates.go.
  updates: () => call<UpdateState>("Updates"),
  followChannel: (channel: string) => call<void>("FollowChannel", channel),
  setUpdateMode: (mode: "" | "build") => call<void>("SetUpdateMode", mode),
  checkForUpdates: () => call<void>("CheckForUpdates"),
  restartToUpdate: () => call<void>("RestartToUpdate"),
  // The collection, see collecting.go, and the sources, see sources.go.
  collect: () => call<Collecting>("Collect"),
  stopCollecting: () => call<Collecting>("StopCollecting"),
  collection: () => call<Collecting>("Collection"),
  findSources: () => call<SourceFinding>("FindSources"),
  stopFinding: () => call<SourceFinding>("StopFinding"),
  sourceFinding: () => call<SourceFinding>("SourceFinding"),
  // The tests this build has, run on this Mac, see laboratory.go.
  laboratory: () => call<Laboratory>("Laboratory"),
  startLaboratory: () => call<Laboratory>("StartLaboratory"),
  stopLaboratory: () => call<Laboratory>("StopLaboratory"),
  sources: () => call<SourcesPage>("Sources"),
  addSources: (text: string, wire: boolean) => call<AddedSources>("AddSources", text, wire),
  sourceAddress: (text: string) => call<string>("SourceAddress", text),
  removeSource: (id: number) => call<void>("RemoveSource", id),
  putBackSource: (id: number) => call<void>("PutBackSource", id),
  // A source's life, see sources.go: a suggested source added, one read
  // paused or resumed, one made a wire, its links followed, a retired
  // one or a wire brought back, and the last of these taken back.
  acceptSource: (id: number) => call<void>("AcceptSource", id),
  pauseSource: (id: number) => call<void>("PauseSource", id),
  resumeSource: (id: number) => call<void>("ResumeSource", id),
  bringBackSource: (id: number) => call<void>("BringBackSource", id),
  wireSource: (id: number) => call<void>("WireSource", id),
  keepSource: (id: number) => call<void>("KeepSource", id),
  undoSource: (id: number) => call<void>("UndoSource", id),
  // The name typed over a source's, none to name it by its link again.
  nameSource: (id: number, name: string) => call<void>("NameSource", id, name),
  // The Tags page, see tags.go: the people and organisations the brief
  // tags, each a name and their accounts on X and Farcaster, and those
  // suggested from the posts and casts of the brief's stories. A tag is
  // added from a profile link, never true for a suggestion rejected,
  // typed over a field at a time, removed and put back, and a
  // suggestion's check or trash can taken back by forgetTag. What is
  // typed over a suggestion stays on it and adds nothing. tagAccount is the
  // tag of a profile link pasted in a draft, kept already or from then on.
  tags: () => call<TagsPage>("Tags"),
  addTag: (link: string, name: string, never: boolean) => call<TagRow>("AddTag", link, name, never),
  tagAccount: (link: string) => call<TagRow>("TagAccount", link),
  addTags: (text: string) => call<AddedTags>("AddTags", text),
  editTag: (id: number, field: TagField, words: string) => call<TagRow>("EditTag", id, field, words),
  editSuggested: (link: string, name: string, field: TagField, words: string) => call<void>("EditSuggested", link, name, field, words),
  removeTag: (id: number, never: boolean) => call<void>("RemoveTag", id, never),
  forgetTag: (id: number) => call<void>("ForgetTag", id),
  // The Memory page, see guiding.go: the next cards of a kind, how near the user
  // says the two things of one are, that taken back, and the page of its second.
  memory: () => call<MemoryDeck>("Memory"),
  memoryMarks: () => call<{ about: string; of: string; answer: Letters }[]>("MemoryMarks"),
  memoryLearnt: () => call<MemoryLearnt[]>("MemoryLearnt"),
  pressMemory: (brief: string, press: MemoryPress) => call<void>("PressMemory", brief, press),
  unpressMemory: (brief: string, press: MemoryPress) => call<void>("UnpressMemory", brief, press),
  // The tab Light there, see shining.go: every story of every brief, the newest
  // first, and one of them told by its light.
  lightStories: () => call<Connectable[]>("LightStories"),
  stopLight: () => call<void>("StopLight"),
  storyLight: (brief: string, story: string) => call<LightTold>("StoryLight", brief, story),
  openMemory: (brief: string, press: MemoryPress) => call<void>("OpenMemory", brief, press),
  // The Searches page, see searches.go: every search Find asks,
  // the user's own added, paused or resumed, removed and put back, and
  // the sites the searches leave out.
  searches: () => call<SearchesPage>("Searches"),
  addSearch: (words: string) => call<SearchRow>("AddSearch", words),
  pauseSearch: (key: string, paused: boolean) => call<void>("PauseSearch", key, paused),
  removeSearch: (key: string) => call<void>("RemoveSearch", key),
  putBackSearch: (key: string) => call<void>("PutBackSearch", key),
  // What the app works on, see working.go.
  working: () => call<Works>("Working"),
  // The Performance page, see performance.go: how the app did in the last
  // days days.
  performance: (days: number) => call<PerformancePage>("Performance", days),
  // What one build has that the one before it has not, on GitHub.
  openBuildChanges: (from: string, build: string) => call<void>("OpenBuildChanges", from, build),
  // How good the briefs that went out in the last days days are, for its
  // tab Briefs.
  briefQuality: (days: number) => call<BriefQuality>("BriefQuality", days),
  addExcluded: (site: string) => call<string>("AddExcluded", site),
  // A site let in again gives where it stood, for putBackExcluded.
  removeExcluded: (site: string) => call<number>("RemoveExcluded", site),
  putBackExcluded: (site: string, at: number) => call<void>("PutBackExcluded", site, at),
  // Today, the stories and Tim's acts on them, see today.go. An act gives
  // Today as it is after it.
  today: () => call<Today>("Today"),
  story: (id: string) => call<StoryView>("Story", id),
  accept: (id: string) => call<Today>("Accept", id),
  takeIn: (id: string) => call<Today>("TakeIn", id),
  reject: (id: string) => call<Today>("Reject", id),
  // A story of Tim's own taken away, to no list, which Cmd+Z brings back.
  remove: (id: string) => call<Today>("RemoveStory", id),
  // A story queued for the next brief, as Q, the Queue button and a drop
  // on its tab do, and a Reject or a Queue taken back, see review.Reopen.
  queue: (id: string) => call<Today>("Queue", id),
  reopen: (id: string) => call<Today>("Reopen", id),
  // Done pressed again, which takes the mark off and leaves the story
  // in its list, under those still done, see review.Undone.
  undone: (id: string) => call<Today>("Undone", id),
  // The item a story's headline links to, in the pane and in the email.
  setMain: (id: string, item: string) => call<Today>("SetMain", id, item),
  // fixLink gives the main source of a story the link Tim typed, or adds
  // it as the main source when it is on another site, see review.FixLink.
  fixLink: (id: string, link: string) => call<Today>("FixLink", id, link),
  // A source taken out of a story into a story of its own, in the list to, "" for
  // none, see review.Split.
  split: (id: string, item: string, to: string) => call<Today>("Split", id, item, to),
  // A story put into another, keep, which takes its sources and its
  // note, see review.Merge.
  merge: (keep: string, gone: string) => call<Today>("Merge", keep, gone),
  // The stories of other days a story may be connected with, and connecting
  // it with one, or taking one out of its running story, see review.Connect.
  connectable: (id: string) => call<Connectable[]>("Connectable", id),
  connect: (id: string, brief: string, other: string) => call<Today>("Connect", id, brief, other),
  disconnect: (id: string, brief: string, other: string) => call<Today>("Disconnect", id, brief, other),
  move: (id: string, by: number) => call<Today>("Move", id, by),
  place: (id: string, before: string) => call<Today>("Place", id, before),
  note: (brief: string, id: string, text: string) => call<void>("Note", brief, id, text),
  // A story of Tim's own, under Brief or Queued, and its ID, and the
  // pane of a story left, which takes back one of his own left empty,
  // see review.Add and review.Leave.
  addStory: (group: string) => call<string>("AddStory", group),
  leaveStory: (brief: string, id: string) => call<void>("LeaveStory", brief, id),
  openItem: (id: string, n: number) => call<void>("OpenItem", id, n),
  openReadPage: (id: string, link: string) => call<void>("OpenReadPage", id, link),
  openLink: (link: string) => call<void>("OpenLink", link),
  // The profile of a handle on x or farcaster, from a tag's menu or the
  // Tags page, see tags.go.
  openProfile: (network: "x" | "farcaster", handle: string) => call<void>("OpenProfile", network, handle),
  openSource: (id: number) => call<void>("OpenSource", id),
  openNewest: (id: number) => call<void>("OpenNewest", id),
  // The keys chosen in Settings in place of the ones Today's acts came
  // with, act to key, see lib/shortcuts.ts and shortcuts.go. All of them
  // go at once, so a key that moved from one act to another moves in one
  // write, and an empty map gives every act its own key back.
  shortcuts: () => call<Record<string, string> | null>("Shortcuts"),
  setShortcuts: (keys: Record<string, string>) => call<Record<string, string> | null>("SetShortcuts", keys),
  noteDone: (brief: string, id: string) => call<Today>("NoteDone", brief, id),
  // The drafts of a story and Tim's own wording, see briefing.go. n is a
  // draft's place among the story's drafts, -1 for Tim's own.
  pickDraft: (id: string, n: number, at: number) => call<Today>("PickDraft", id, n, at),
  // Every word typed names the brief it was typed on, see writtenOn on
  // the Go side.
  editDraft: (brief: string, id: string, at: number, headline: string, blurb: string) =>
    call<void>("EditDraft", brief, id, at, headline, blurb),
  // What the email reads where a story was typed into in Preview, and
  // what it read there when that was last kept, or gone into. draft is the
  // one the email showed there, PreviewField's.
  editEmail: (brief: string, id: string, draft: number, before: EmailWords, now: EmailWords) => call<void>("EditEmail", brief, id, draft, before, now),
  // Logs what was typed into a story, or into the brief's subject for "",
  // once the field is left, and gives Today with it, see today.logged.
  editDone: (brief: string, id: string) => call<Today>("EditDone", brief, id),
  redraft: (id: string, asked: string) => call<Today>("Redraft", id, asked),
  // polish makes the card picked read as one piece, in its place, see
  // stories.Polish.
  polish: (id: string) => call<Today>("Polish", id),
  // research reads further than a story's items, then drafts it from
  // what it found, minutes on the Mac, see EtherTimes.Research.
  research: (id: string) => call<Today>("Research", id),
  // stopStory stops the Research or the Write running on a story at
  // once, and the press that started it answers, see EtherTimes.StopStory.
  stopStory: (id: string) => call<void>("StopStory", id),
  retitle: (brief: string, title: string) => call<void>("Retitle", brief, title),
  // The email as it goes out, and its checks, which then run again on
  // what changed and tell the window with onPreview.
  preview: () => call<Preview>("Preview"),
  // previewing says the preview is open, or gave way, so the Go side
  // tells the email again when it changed, see EtherTimes.Previewing.
  previewing: (on: boolean, seq: number) => call<void>("Previewing", on, seq),
  testEmail: () => call<Preview>("TestEmail"),
  // Sends the brief to every subscriber at a time in RFC 3339, or now
  // for "". It cannot be taken back, so the window waits five seconds
  // before it asks, see lib/preview.svelte.ts.
  publish: (at: string, version: string) => call<Preview>("Publish", at, version),
  // With Substack switched on in Settings, the brief is handed to it by
  // the clipboard: the subject, and the email as formatted text, each
  // copied from the preview. With Ghost off, Publish is Mark sent, which
  // finds the post on the publication's feed, see internal/publish's
  // handoff.go.
  copySubject: (brief: string) => call<Preview>("CopySubject", brief),
  copyEmail: (brief: string) => call<Preview>("CopyEmail", brief),
  markSent: (anyway: boolean) => call<Marked>("MarkSent", anyway),
  // postAgain posts what is left of the brief's threads, once its email
  // went out, and gives the preview at once, saying it is posting.
  postAgain: () => call<Preview>("PostAgain"),
  // rewordPost gives the post the brief's thread on network stopped at
  // the words text, and gives the preview with them.
  rewordPost: (id: string, network: string, text: string) => call<Preview>("RewordPost", id, network, text),
  // Every brief, the oldest first, for the calendar by the date,
  // and the one to show on Today, "" for the newest.
  days: () => call<Day[]>("Days"),
  showBrief: (id: string) => call<Today>("ShowBrief", id),
  openBriefLink: (id: string, substack: boolean) => call<void>("OpenBriefLink", id, substack),
  // The first post of the brief's thread on a network, X or Farcaster,
  // read from the brief, see store.Thread.Link.
  openThread: (id: string, network: string) => call<void>("OpenThread", id, network),
  undoAct: () => call<Today>("UndoAct"),
  redoAct: () => call<Today>("RedoAct"),
  // The question Cmd+Q asked, taken away, see quit.go.
  stayOpen: () => call<void>("StayOpen"),
  // Whether a Publish waits out its countdown, so closing the window asks
  // first, see quit.go.
  publishWaits: (on: boolean) => call<void>("PublishWaits", on),
  openCommit: () => call<void>("OpenCommit"),
  // Puts text on the clipboard, what the system said when an update check
  // failed, for a report.
  copy: (text: string) => call<void>("Copy", text),
};

// Where macOS put the title bar and its buttons, in whole CSS pixels. All
// zeros means the system draws its own title bar, which is every other
// system, and then the stylesheet keeps its own numbers.
export interface Chrome {
  // The title bar's height, which is the height of the bar the app draws.
  bar: number;
  // The left edge of the first of those buttons and the right edge of the
  // last, so the name of what is on screen starts after them.
  left: number;
  right: number;
}

// The windows with a title bar of their own, each measured on its own:
// the app's window can be fullscreen while the report window is not.
export type ChromeWindow = "app" | "report";

// A window is told again whenever the answer changes: a resize, either
// way through fullscreen, another display, another scale, light or dark,
// or back from the Dock. The app's window on "chrome", the report window
// on "chrome-report", see chromeEvent in chrome.go. Each name is written
// out, so the test of the events in events_test.go reads it.
export function onChrome(window: ChromeWindow, fn: (c: Chrome) => void): () => void {
  if (window === "report") return Events.On("chrome-report", (ev) => fn(ev.data as Chrome));
  return Events.On("chrome", (ev) => fn(ev.data as Chrome));
}

// Undo and Redo in the Edit menu. The menu has the keys, so this is how
// they reach the app. The event goes to every window, and only the one
// the person is in takes it: Cmd+Z typing in the report window must not
// take back an act on a story in the app's window behind it.
export function onUndo(fn: (what: "undo" | "redo") => void): () => void {
  return Events.On("undo", (ev) => {
    if (document.hasFocus()) fn(ev.data as "undo" | "redo");
  });
}

// Acknowledgements in the Help menu, which is where apps keep the notices
// of the work they are made with.
// Cmd+Q heard by the Go side: "ask" while work runs and the key has to be
// pressed again, "going" once the app is on its way out.
export function onQuit(fn: (what: "ask" | "going") => void): () => void {
  return Events.On("quit", (ev) => fn(ev.data as "ask" | "going"));
}

export function onAcknowledgements(fn: () => void): () => void {
  return Events.On("acknowledgements", () => fn());
}

// What is being written down while somebody dictates: every piece settled
// so far, in order, and what follows them, still being heard. See
// listen.go.
export interface Dictation {
  recording: number;
  said: string[];
  hearing: string;
  error?: string;
  // Why the recording stopped by itself, with said all of it.
  ended?: string;
  // Why the microphone hears nothing, while it goes on recording.
  unheard?: string;
  // How many settleListening and breakListening calls said holds.
  asked: number;
}

// How loud the microphone is while it records, from 0 for a quiet room to
// 1 for a raised voice, ten times a second. See listen.go.
export interface Loudness {
  recording: number;
  level: number;
}

export function onLoudness(fn: (n: Loudness) => void): () => void {
  return Events.On("loudness", (ev) => fn(ev.data as Loudness));
}

export function onDictation(fn: (d: Dictation) => void): () => void {
  return Events.On("dictation", (ev) => fn(ev.data as Dictation));
}

// A picture or a screen recording attached to a report, which the window
// shows from /report-picture?id=, a recording by a still of its first
// frame. recording is the ending it is kept under, and seconds how long it
// is.
export interface ReportPicture {
  id: string;
  name: string;
  width: number;
  height: number;
  recording?: string;
  seconds?: number;
  // Removed by the person and kept to be put back. Never true in a draft
  // the window is sent, which leaves removed pictures out.
  removed?: boolean;
}

// A report before it is made. error says why pictures just given were
// left out.
export interface ReportDraft {
  text: string;
  pictures: ReportPicture[];
  error?: string;
}

// The app's log as Settings shows it, sent while Settings watches it as
// lines are written, see watch in applog.go.
export function onAppLog(fn: (st: LogStatus) => void): () => void {
  return Events.On("applog", (ev) => fn(ev.data as LogStatus));
}

// A run that is timed began or ended, for Performance, see timings.go.
export function onTimed(fn: () => void): () => void {
  return Events.On("timed", () => fn());
}

// Everything the app works on, told each time a run of it begins or
// ends, whatever it is, see working.go.
export function onWorking(fn: (works: Works) => void): () => void {
  return Events.On("working", (ev) => fn(ev.data as Works));
}

// The report window opened or closed, for Bugs in the sidebar.
export function onReportWindow(fn: (open: boolean) => void): () => void {
  return Events.On("report-window", (ev) => fn(Boolean(ev.data)));
}

// What became of files dropped on the report window.
export function onReportDraft(fn: (d: ReportDraft) => void): () => void {
  return Events.On("report-draft", (ev) => fn(ev.data as ReportDraft));
}

export { clock } from "./clock";

// What a machine can do with a model, in words, and whether that is a
// warning. One place, because the setup and the settings say the same
// thing and two wordings of one fact read as two facts.
//
// best is the one the machine is offered, the largest it can hold. Saying
// so never hides the warning: the best of them on a small machine is still
// tight on it, and somebody about to spend a download deserves to know.
export function fitNote(
  fit: LanguageModel["fit"],
  best = false,
): { note: string; warn: boolean } {
  switch (fit) {
    case "fits":
      return { note: best ? "Best for this machine" : "Fits this machine", warn: false };
    case "tight":
      return { note: best ? "The best of these here, and tight on it" : "Tight on this machine", warn: true };
    case "too big":
      return { note: "Too big for this machine", warn: true };
    default:
      return { note: best ? "The safest of these" : "", warn: false };
  }
}

// A model as a row of a list, in the words the setup and the settings
// both use, so one fact is never worded two ways. The row says who made
// it, what it needs and how big it is.
export function smallRow(m: SmallModel): ModelRow {
  return {
    name: m.name,
    label: m.title,
    title: m.title,
    maker: m.maker,
    memory: "",
    size: size(m.installed ? m.onDisk : m.download),
    room: size(m.installed ? m.onDisk : m.download),
    inUse: m.inUse,
    installed: m.installed,
  };
}

export function speechRow(m: SpeechModel): ModelRow {
  return {
    name: m.name,
    label: m.title,
    title: m.title,
    maker: m.maker,
    memory: "",
    size: size(m.installed ? m.unpacked : m.download),
    room: size(m.unpacked),
    inUse: m.inUse,
    installed: m.installed,
  };
}

// What a language model needs and takes is said with its helper in it,
// everywhere: under the choice, in the list and here, so the numbers agree
// and add up.
export const languageMemory = (m: LanguageModel): string => memorySize(m.needs + m.helperNeeds);
export const languageSize = (m: LanguageModel): string => size(m.installed ? m.onDisk : m.missing);

export function languageRow(m: LanguageModel): ModelRow {
  return {
    name: m.name,
    label: m.title,
    title: m.title,
    maker: m.maker,
    memory: `${languageMemory(m)} of memory`,
    size: languageSize(m),
    room: size(m.onDisk),
    inUse: m.inUse,
    installed: m.installed,
    warn: fitNote(m.fit).warn,
  };
}

// The helper of a language model, a line under the model it belongs to and
// a part of its numbers, so it can be removed alone. Its name is the
// model's with this in front, since the Go side knows a helper by its
// model.
const helperMark = "helper of ";
export function helperRow(m: LanguageModel): ModelRow {
  return {
    name: helperMark + m.name,
    label: `the helper of ${m.title}`,
    title: "With a helper that makes it write faster",
    maker: "",
    memory: m.helperNeeds > 0 ? `${memorySize(m.helperNeeds)} of it` : "",
    size: `${size(m.helperBytes)} of it`,
    room: size(m.helperBytes),
    inUse: false,
    installed: true,
    helper: true,
  };
}

// removeModelRow removes what a row of the language models stands for, a
// model with its helper or a helper alone.
export const removeModelRow = (name: string): Promise<void> =>
  name.startsWith(helperMark) ? api.removeHelper(name.slice(helperMark.length)) : api.removeLanguageModel(name);

// A size in bytes the way a download is always quoted: metric, a thousand
// bytes to the kilobyte, and never more than one decimal. Under a megabyte
// it is kilobytes, for a file as small as a log.
export function size(bytes: number): string {
  if (!isFinite(bytes) || bytes <= 0) return "";
  if (bytes < 999_500) return `${Math.max(1, Math.round(bytes / 1e3))} KB`;
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  return `${Math.round(bytes / 1e6)} MB`;
}

// Memory, which is counted the other way. A machine sold as 32 GB has
// 34,359,738,368 bytes of it, so quoting that as 34.4 GB would be true and
// unrecognisable: nobody would find it on the box their machine came in.
// A download counts in thousands and memory counts in 1024s, because that
// is how each of them is quoted everywhere else.
export function memorySize(bytes: number): string {
  if (!isFinite(bytes) || bytes <= 0) return "";
  const gb = bytes / (1 << 30);
  if (gb < 1) return `${Math.round(bytes / (1 << 20))} MB`;
  return `${gb >= 10 ? Math.round(gb) : Math.round(gb * 10) / 10} GB`;
}

export function errorText(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === "string") return err;
  try {
    return JSON.stringify(err);
  } catch {
    return String(err);
  }
}

// Which build of the app is running, which channel it follows and how far a
// newer build has come. See docs/UPDATES.md.
export interface UpdateChannel {
  id: string;
  name: string;
  version: string;
  // A pull request that no longer merges into main. Its build can still
  // be installed.
  conflict: boolean;
  // From GitHub, a channel with no build published yet.
  noBuild?: boolean;
}

export interface UpdateState {
  version: string;
  commit: string;
  // Where the running build came from, empty for one made by make.
  channel: string;
  // Why this build does not update itself, empty when it does.
  off: string;
  channels: UpdateChannel[] | null;
  // GitHub did not answer which pull requests are open at the last look,
  // so channels lists those it named last, or main alone when it never
  // has. The next look asks again.
  unlisted?: boolean;
  picked: string;
  follows: string;
  // The channel followed when it is not on the list any more, a pull
  // request merged or closed. Nothing downloads until another is picked.
  gone: string;
  // What became of the pull request in gone, as the channel list says:
  // merged, closed, or empty when the list does not say.
  ended: "" | "merged" | "closed";
  // The newest commit of the channel followed when its build has not come
  // yet, empty when the build is the newest.
  building: string;
  // How long the build in building still takes, about: the seconds, how
  // much of it is done, 0 up to but never 1, and why it is slow: waiting
  // for a Mac at GitHub or for llama, llama-server compiled before it,
  // either of which the seconds are then counted from, or late, which
  // takes the seconds at least. Nothing while none is built or GitHub does not say. See
  // updates/github/left.go.
  left?: { seconds: number; share: number; slow: "" | "waiting" | "llama" | "late" } | null;
  // The newest commit of the channel followed when its build ended
  // without one, empty when there is none and while a commit is built.
  failed: string;
  phase: "" | "checking" | "current" | "gone" | "downloading" | "building" | "ready" | "failed" | "unstarted";
  // How a newer build comes: "" downloaded from GitHub, or "build", made
  // on this Mac from the channel's newest commit. canBuild says this Mac
  // has what a build needs, here that the build running was made here,
  // and step the step a build is at.
  mode: "" | "build";
  canBuild: boolean;
  here: boolean;
  step: "" | "fetch" | "make" | "stage";
  next: string;
  nextName: string;
  nextCommit: string;
  // When the last check ended, whatever it found. Go's zero time before
  // the first.
  checked: string;
  written: number;
  total: number;
  // What went wrong in a person's words, with what to do, and what the
  // system said, as it said it, for a report.
  problem: string;
  detail: string;
  // Why the last build that was to go in did not, until Check or a pick.
  notIn?: string;
}

export function onUpdates(fn: (u: UpdateState) => void): () => void {
  return Events.On("updates", (ev) => fn(ev.data as UpdateState));
}

// The collection as Today and Sources show it: whether one runs, how far
// it came, and how the last one ended. The app collects once as it
// starts and each time Collect is pressed.
export interface Collecting {
  running: boolean;
  // Asked to stop and not stopped yet.
  stopping: boolean;
  done: number;
  total: number;
  found: number;
  // The work after the collection, empty while it collects, with how far
  // it came in it.
  stage: "" | "group" | "judge" | "draft";
  stage_done: number;
  stage_total: number;
  // The stories the stage still works on, whose marks run on Today, null
  // or empty while it collects and groups.
  working?: string[] | null;
  // How many units of work each step of this run had so far, the
  // sources read as "read", the stories judged or drafted by stage.
  units?: Record<string, number>;
  // Why this run could not read the posts Tim picked, his bookmarks on
  // X, and whether that failed or waits for him. Absent when it could.
  picks?: { why: string; failed: boolean };
  last: CollectionEnd | null;
}

export interface CollectionEnd {
  at: string;
  sources: number;
  found: number;
  failed: number;
  // Stopped by hand. What it read is kept, and Continue carries it on.
  stopped: boolean;
  // The stage of the work on the stories it was stopped in, empty when it
  // was stopped while reading the sources. Continue then reads none.
  stopped_in: string;
  // Why what was read could not be written, or why the stories could
  // not be judged, empty when nothing went wrong.
  error: string;
  // No language model to judge with, so the stories were only grouped.
  no_model: boolean;
  // Answers of the model that did not fit, twice.
  unfit: number;
  // How long the reading, "read", and each stage after it took, in
  // milliseconds, and how many units of work each had, for the next
  // run's rule.
  took?: Record<string, number>;
  units?: Record<string, number>;
}

export function onCollecting(fn: (c: Collecting) => void): () => void {
  return Events.On("collecting", (ev) => fn(ev.data as Collecting));
}

// Find as Suggested shows it: whether a run goes, what it is
// doing and how far, and how the last one ended. It runs when
// pressed and after a collection, see finding.go.
export interface SourceFinding {
  running: boolean;
  // Asked to stop and not stopped yet.
  stopping: boolean;
  // Started by the app after a collection.
  after?: boolean;
  // One after a collection waits its turn behind the research, while none
  // runs.
  waiting?: boolean;
  // What the run is doing, with done of total done in it, 0 of 0 while
  // that is not known yet.
  step: "" | "trail" | "exa" | "sites" | "read";
  done: number;
  total: number;
  last: SourceFindingEnd | null;
}

export interface SourceFindingEnd {
  at: string;
  // How many sources it suggested.
  suggested: number;
  // What it cost, in millionths of a dollar, the app's count against the
  // price lists. Absent when it cost nothing.
  spent?: number;
  // How many Exa searches it paid for. Absent when none.
  searched?: number;
  // No language model was there, so it asked nothing.
  unjudged?: boolean;
  // Started by the app after a collection, a few searches only.
  after?: boolean;
  // Stopped by hand. What it found is kept.
  stopped?: boolean;
  // Why Exa was not asked where the stories started, absent when it was
  // or there was nothing to ask.
  unasked?: "no key" | "spent" | "today";
  // The ways in whose asking failed, like Exa, and the first
  // reason. What failed is asked again by the next run.
  failed?: string[];
  why?: string;
  // How long each step took, in milliseconds, by step, for the next
  // run's rule.
  took?: Record<string, number>;
  // Nothing new to ask: every story asked, every site and team asked
  // this month. The next collection brings stories to ask.
  nothing?: boolean;
  // Of the stories you kept, how many their own links tell where they
  // started, and how many of those started at a source the app reads.
  traced?: number;
  yours?: number;
  // How many of those stories had a post that linked to each site left
  // out, by site, which Searches says beside the site.
  left?: Record<string, number>;
  // Why it failed, empty when nothing went wrong.
  error: string;
}

// Memory: every choice the app made among a few, a card the user says of how near
// its two things are, see internal/memory/guide.go. grade goes from -2 to 2.
export type MemoryKind = "answers" | "goes on" | "same event" | "known before";

export interface MemoryPress {
  // "worth asking" is whether the story about should ask the question of at all.
  kind: MemoryKind | "worth asking";
  about: string;
  of: string;
  grade: number;
  // The words the user marked as the answer.
  marked?: Letters;
  // Those the app had marked by itself.
  shown?: Letters;
}

// Where words stand in a text, counted in letters as [...text] counts them, see
// store.Letters.
export interface Letters {
  from: number;
  to: number;
}

export interface MemorySide {
  words: string;
  more: string;
  brief: string;
  from: string;
  page: string;
  day?: string;
  // The words that say what was asked, not there where the app is not sure.
  answer?: Letters;
}

export interface MemoryCard {
  kind: MemoryKind;
  about: string;
  of: string;
  brief: string;
  // The headline of the story, where one alone does not say what it is of.
  story: string;
  // The sentence a question grew from, "" where nothing says so.
  grew: string;
  one: MemorySide;
  other: MemorySide;
  // Its brief has not gone out, and whether a press on it teaches anything.
  open: boolean;
  teaches: boolean;
  // It was found in all the app holds, where research goes by nothing yet.
  everywhere: boolean;
}

export interface MemoryDeck {
  cards: Record<string, MemoryCard[]>;
  // By kind, how many cards are left and how many presses stand.
  waiting: Record<string, number>;
  pressed: Record<string, number>;
}

// What became of the presses of a kind, see internal/memory/learnt.go.
export interface MemoryLearnt {
  // "asks" is of the tools, "marks" of the words marked as the answer and "worth asking"
  // of the questions stories raise, which have no cards of their own.
  kind: MemoryKind | "asks" | "marks" | "worth asking";
  pressed: number;
  judged: { brief: string; of: number; same: number }[];
  lessons: number;
  needs: number;
  tried: number;
  right: number;
  start: number;
  used: boolean;
}

// The Laboratory: the tests of this build, what came of each and the run
// going, see cmd/ethertimes-app/laboratory.go and internal/lab. With no
// tests the page is not in the app.
export interface Laboratory {
  tests: LabTest[];
  running: boolean;
  stopping: boolean;
  // The next case waits behind research.
  waiting: boolean;
  // done of total cases are tried, and the rest, or a new run once all
  // are, takes about this many seconds.
  done: number;
  total: number;
  seconds: number;
  // A run that was stopped, which the next press does not go on with, since
  // another language model was picked since.
  anew?: boolean;
  ended: string | null;
  error: string;
}

// What came of a case in a test's words.
export interface LabWords {
  told?: string;
  whole?: string;
}

export interface LabTest {
  key: string;
  tab: string;
  // The question the test answers, what it does and what it costs.
  name: string;
  does: string;
  costs: string;
  // What came of a case in the test's words, what they mean, and the head of
  // the column that has it in numbers.
  says: LabWords;
  means: string;
  head: string;
  // About how long a case takes.
  seconds: number;
  cases: number;
  came: LabOutcome[];
  // The language model that wrote what came of them, and what another wrote of
  // the same first blurbs in a run before.
  writer?: string;
  others?: LabParagraphs[];
}

export interface LabParagraphs {
  no: number;
  writer: string;
  written: string;
  anewWritten: string;
}

export interface LabOutcome {
  no: number;
  headline: string;
  // What came of it in numbers.
  said?: string;
  came: "told" | "whole" | "gone" | "failed";
  why?: string;
  // How the new memory told the story, for components/Lights.svelte to play.
  light?: LightTold;
  // What memory expected where a word was hidden, for components/Hidden.svelte.
  hidden?: LabHidden;
  ms: number;
}

// A word memory expects or finds near another, and how sure it is, 0 to 1.
export interface LabGuess {
  word: string;
  sure: number;
}

// A sentence with the word at hidden, and what was expected there.
export interface LabGap {
  words: string[];
  at: number;
  before: LabGuess[];
  after: LabGuess[];
}

// What came of hiding words, see internal/lab/hidden.go. A count below nought
// is one nobody can say.
export interface LabHidden {
  verdict: "Held" | "Failed" | "Open";
  practised: number;
  apart: number;
  measures: { what: string; of: number; before: number; neighbour: number; both: number; after: number }[];
  gaps: LabGap[];
  near: { word: string; before: LabGuess[]; after: LabGuess[] }[];
}

// A story told by its light, see internal/memory/shine.go: every line with the
// pages its connections came from and the parts of it that stand like that in
// one text, the first blurb and the writer's paragraph
// of it, the first blurb out of the articles' own sentences, what the user sent, the
// beats of the light, the information it went through, and the kinds of steps it
// can take with how often each follows each, in percent.
export interface LightLine {
  line: string;
  asks?: string;
  from: string[];
  pages: number;
  parts: { text: string; words: number; from: string }[];
  says?: number;
  near?: number;
}

export interface LightTold {
  headline: string;
  steps: LightLine[];
  // The same story told from the web of words alone, in the Laboratory, and
  // the writer's paragraph of it.
  anew?: LightLine[];
  anewWritten?: string;
  blurb: string;
  written?: string;
  sentences: string;
  sent?: string;
  beats: LightBeat[];
  information: LightPicture;
  moves: { kinds: string[]; follows: number[][] };
}

// One step of the light, see internal/lens/moves.go: it fell on an act, with no
// slot, or a question was asked, the brightest of those open then, and answered.
// move is the kind of step it was, below zero for none, and asks the question its
// line answers where the story has its own, as one of a number has.
export interface LightBeat {
  line: number;
  asks?: string;
  slot?: string;
  of?: string;
  answer: string;
  light: number;
  pages?: number;
  others?: string[];
  open?: { slot: string; of: string; light: number }[];
  move: number;
}

// A part of a space: its words from -1 to 1 each way, the ties between them,
// the bubbles that hold some of them, the largest first, and how bright each
// word is at each beat, to 100. The first is the lens. ways are the
// connections the light went over at each beat, how much of it arrived, to
// 100, and whether the connection held.
export interface LightPicture {
  words: { word: string; x: number; y: number; own?: boolean }[];
  ties: { a: number; b: number; strong: number }[];
  bubbles: number[][];
  glow: number[][];
  ways: LightWay[][];
}

export interface LightWay {
  a: number;
  b: number;
  light: number;
  held?: boolean;
}

export function onLaboratory(fn: (l: Laboratory) => void): () => void {
  return Events.On("laboratory", (ev) => fn(ev.data as Laboratory));
}

export function onFinding(fn: (f: SourceFinding) => void): () => void {
  return Events.On("finding", (ev) => fn(ev.data as SourceFinding));
}

// Sources: the money and the health on top, and a row for every source.
// Money is in millionths of a dollar.
// The Searches page, see searches.go: the searches in the order the next
// run takes them, the counts over the list, and the sites left out.
export interface SearchesPage {
  searches: SearchRow[];
  open: OpenQuestions;
  excluded: ExcludedSite[];
}

// What searching the web for the questions research left open brought and
// cost, see searches.go: the weeks, the oldest first and the last the
// seven days up to today, what this month spent of the searches' share,
// and few, how many a day are searched while hardly any are answered, 0
// while enough are.
export interface OpenQuestions {
  weeks: OpenWeek[];
  spent: number;
  budget: number;
  few: number;
}

// A run at work now, see working.go: its name is the one in the timings,
// which lib/working.ts says in words, and story is "" for one of no story.
export interface Working {
  id: string;
  name: string;
  story: string;
  // Who started the research of it, "" for any other run.
  by: string;
  began: string;
}

// A run that ended, and how long it took in milliseconds.
export interface Worked extends Working {
  took: number;
  outcome: "done" | "failed" | "stopped";
}

// The runs at work now, the one begun first first, and those of this start
// of the app that ended, the latest first.
export interface Works {
  now: Working[];
  before: Worked[];
  // How long each kind of run usually takes, in ms by its name, see
  // timings.Usual in Go. A kind that never ran is not in it.
  usual: Record<string, number>;
}

// The Performance page, see performance.go and internal/timings: the runs,
// the newest first, what is usual for each kind of them, how each part of the
// app does, what the language model's time went into and what its asks waited
// behind. Times are in ms and moments in ms since 1970. What a source and a
// story are called is in sources and stories, by their IDs, and lost are the
// sources no Collect could read for days, the one longest without an answer
// first.
export interface PerformancePage {
  runs: TimedRunRow[];
  kinds: TimedKind[];
  measures: Measure[];
  asks: ModelSum[];
  work: ModelSum[];
  behind: ModelSum[];
  // Each start of the app in those days with what it took of the Mac, the
  // newest first.
  starts: MacStart[];
  builds: Builds;
  memory_model: MemoryModelTimes;
  sources: Record<string, string>;
  stories: Record<string, string>;
  lost: LostSource[];
}

// What the memory of words took in those days beside the language model, see
// memorymodel.go, which says what each number is. 0 is what was not timed.
export interface MemoryModelTimes {
  texts: number;
  words: number;
  bytes: number;
  telling: number;
  changed: number;
  poured: number;
  pouring: number;
  bubbles: number;
  gathering: number;
  told: number;
  wording: number;
  read: number;
  reading: number;
  draft: number;
}

// read is when the source was last read, and times how many Collects failed on
// it since.
export interface LostSource {
  id: number;
  name: string;
  // 0 where nobody knows when it was last read whole.
  read: number;
  times: number;
  // What the last collection that failed on it said.
  why: string;
}

// How the parts of the app do over its builds, see builds.go: every run of
// each part, the oldest first, the levels its time stayed on, each from its
// first run on, and where it went from one to the next, the newest first.
// build is the build looked at now.
export interface Builds {
  build: string;
  parts: BuildPart[];
  changes: BuildChange[];
}

export interface BuildPart {
  key: string;
  // As many of its runs were looked at, also older ones than are shown.
  runs: number;
  points: MeasurePoint[];
  levels: { first: number; usual: number }[];
}

// What a part took before and after a moment, in the middle of so many runs
// each. from is the build before and build the one after, and spread how
// far nine in ten of the runs before lie from their middle at most, in
// percent. moved says the time stayed where it went, and without it this is
// how the newest build does so far.
export interface BuildChange {
  key: string;
  run: string;
  at: number;
  from: string;
  build: string;
  before: number;
  after: number;
  spread: number;
  runs_before: number;
  runs_after: number;
  moved: boolean;
}

// How a run or a step ended. cut is a run the end of the app cut off.
export type Ending = "done" | "failed" | "stopped" | "running" | "cut";

// A run: ms is what it was worked on and took what the user waits for, which
// for Dictate is the time from Stop on alone. kind is the key of its kind, far
// says it took far longer than is usual for it, why what it took longer for,
// and parts what its time went into.
export interface TimedRunRow {
  key: string;
  name: string;
  kind: string;
  began: number;
  ms: number;
  took: number;
  end: Ending;
  build: string;
  story: string;
  // What it worked on: the sources read with the items they gave, the stories
  // judged, and the pages it took notes of in so many turns.
  sources: number;
  found: number;
  judged: number;
  pages: number;
  turns: number;
  // How many answers of the language model did not fit and were asked for
  // again, and how long those took.
  again: number;
  again_ms: number;
  // The source that kept a Collect waiting after the others, 0 for none.
  held: number;
  held_ms: number;
  // The names of the runs an ask of it waited behind for long.
  behind: string;
  // The first start of a build, on a run of opening the app.
  updated: boolean;
  // Research done to its end, of a story researched before, of which there is often less left to read.
  before: boolean;
  far: boolean;
  why: TimedCause[];
  // It failed and none of its kind went through since.
  stuck: boolean;
  parts: TimedPart[];
}

export interface TimedPart {
  name: string;
  ms: number;
}

// A part a run took longer for. of is how many there were of what it works on
// where that is why, 0 where each took longer.
export interface TimedCause {
  part: string;
  ms: number;
  usual: number;
  of: number;
  usual_of: number;
}

// What is usual for the runs of a kind, 0 until there are enough of them.
export interface TimedKind {
  key: string;
  usual: number;
  parts: TimedPart[];
}

// How often and how long together the language model did something.
export interface ModelSum {
  name: string;
  times: number;
  all: number;
}

// How a part of the app does, a point a run or, daily, a day. more says
// that higher is better, and usual is 0 until there is enough to say.
export interface Measure {
  key: string;
  unit: "ms" | "tokens" | "percent" | "mb" | "words";
  daily: boolean;
  more: boolean;
  usual: number;
  points: MeasurePoint[];
}

// One start of the app: a reading of its memory at each run and each part
// of one, the stretches in which nothing ran with how much of a core the
// app used, and the runs that left memory behind until the app closed.
export interface MacStart {
  app: string;
  build: string;
  taken: MacTaken[];
  rests: { from: number; to: number; percent: number }[];
  kept: { run: string; name: string; at: number; mb: number }[];
}

export interface MacTaken {
  at: number;
  appMB: number;
  windowMB: number;
  name: string;
  begins: boolean;
  run: string;
}

export interface MeasurePoint {
  at: number;
  value: number;
  run: string;
  of: number;
  far: boolean;
  // What a day took longer for, where it did.
  why?: TimedCause[];
  // The build a run was of, and none on a day.
  build?: string;
}

// How good the briefs that went out are, see internal/quality: the briefs,
// the oldest first, and what is counted of each, a point a brief. A point is
// value of of, 5 of 8 stories, and for words the average of of blurbs. An of
// of 0 is nothing to count, and in usual not enough to say.
export interface BriefQuality {
  briefs: CountedBrief[];
  measures: BriefMeasure[];
}

export type BriefMeasureKey = "areas" | "mix" | "new" | "sources" | "words" | "headlines" | "blurbs" | "facts";

export interface BriefMeasure {
  key: BriefMeasureKey;
  points: BriefPoint[];
  usual: BriefPoint;
}

export interface BriefPoint {
  value: number;
  of: number;
}

export interface CountedBrief {
  id: string;
  at: number;
  stories: CountedStory[];
}

// A story of it. told is whom it tells of that was told of before, and in
// the brief of which day. edit is what the user made of the model's words,
// null for a story of their own.
export interface CountedStory {
  id: string;
  headline: string;
  kind: StoryKind;
  area: string;
  from: string;
  // Whether its headline names somebody for certain, so told can be said
  // of it.
  named: boolean;
  told: { name: string; at: number } | null;
  edit: { words: number; changed: number; headline: boolean; blurb: boolean } | null;
  checked: number;
  mended: number;
  red: number;
}

// A week of them, its first and last day like 2026-12-24.
export interface OpenWeek {
  from: string;
  to: string;
  searched: number;
  answered: number;
  drafted: number;
  micros: number;
}

// One search as its row shows it. way is how it came to be, from what
// it was made from, next that the next run asks it, again that a later
// run does, asked when it was
// last asked, null before, found how many sources it suggested and added
// how many of those the user added.
export interface SearchRow {
  key: string;
  words: string;
  way: "story" | "like" | "yours" | "built" | "home" | "gap";
  from: string;
  next: boolean;
  again: boolean;
  asked: string | null;
  pages: number;
  failed: string;
  paused: boolean;
  found: number;
  added: number;
  // Research wants a number over time that no page gave.
  data: boolean;
  // The day in Berlin a question left open was searched, like 2026-12-24,
  // "" for any other search, whether a page it found answered it, whether
  // a draft tells the answer, and whether research has it from another page.
  day: string;
  answered: boolean;
  told: boolean;
  elsewhere: boolean;
}

// The Tags page, see tags.go: the tags kept, and those suggested.
export interface TagsPage {
  tags: TagRow[];
  suggested: TagRow[];
}

// What of a tag is typed over on its row, see store.TagField.
export type TagField = "name" | "x" | "farcaster";

// A tag of the email and the story whose blurb tags whom.
export interface PreviewTag {
  story: string;
  handle: string;
}

// What a story reads in the email.
export interface EmailWords {
  headline: string;
  blurb: string;
}

// A story of the email whose words may be typed into where they stand:
// its place among the email's stories, from 0, its headline there, and
// the draft its words stand on.
export interface PreviewField {
  story: string;
  at: number;
  headline: string;
  draft: number;
}

// One tag as its row shows it. id is 0 for a suggestion, handle what
// its token in a draft carries, link its profile, tagged when a brief
// last tagged it, null before, free whether a draft may tag it now, and
// from the headline of the story a suggestion comes from.
export interface TagRow {
  id: number;
  name: string;
  x: string;
  farcaster: string;
  handle: string;
  link: string;
  tagged: string | null;
  free: boolean;
  // When the first brief that may tag them again goes out, while none may.
  again: string | null;
  // The headline of the story a suggestion came up in, and how: Posted,
  // Mentioned, Linked or Named, see store.Met in Go. Both empty on a tag.
  from: string;
  met: string;
}

// A site the searches leave out, and how many stories of the last run
// had a post that linked to it.
export interface ExcludedSite {
  site: string;
  left: number;
}

export interface SourcesPage {
  spent: number;
  budget: number;
  on_course: number;
  // How the sources stand, counted by Go: read is the sources collections read,
  // look the ones under Failing.
  read: number;
  healthy: number;
  failing: number;
  look: number;
  suggested: number;
  sources: SourceRow[];
  // How many briefs a probation lasts, which Sources says in its words.
  probation: number;
}

// How adding a paste of links went, see AddSources in sources.go and
// AddTags in tags.go: how many were added, how many were there already,
// and the links not added, which stay in the field with why. Undo takes out what ids names, and makes a tag that
// was there before, removed or rejected, back, what it was.
export interface Added {
  added: number;
  there: number;
  left: string;
  why: string;
}
export interface AddedSources extends Added {
  ids: number[];
}
export interface AddedTags extends Added {
  ids: number[];
  back: number[];
}

export interface SourceRow {
  id: number;
  name: string;
  kind: string;
  address: string;
  state: string;
  // wait is a source not read for want of a key or a budget, some a site
  // read but for some of its places.
  health: "new" | "good" | "some" | "bad" | "wait";
  says: string;
  // The rest of what Health says, behind the row's info mark: that it
  // was not collected yet, how often it failed and what the last failure
  // said, which places of a site failed, why it was skipped, or for how long an OK source had nothing new. Empty when there is nothing more.
  why: string;
  // Listed under Failing, as Go judges it.
  look: boolean;
  // When it was last collected, null before the first.
  checked: string | null;
  // Items in the last 30 days, and stories of briefs that went out.
  items: number;
  in_briefs: number;
  // Where its name opens it on the web, "" for none.
  page: string;
  // What it cost this month so far, -1 for a source that costs
  // nothing.
  cost: number;
  // Where it is in its life, in words, "" for an active source: why the
  // app suggested it, its days of probation left, why it retired, or
  // that it is paused.
  life: string;
  // A paid source the app suggests removing, listed under Suggested.
  costly: boolean;
  // The way Find found it, Briefs or Exa, "" for one
  // added by hand, and its newest item when it was found, null when it
  // was not read then.
  by: string;
  newest: { title: string; at: string; url?: string } | null;
  // When a retired source was retired, or a wire became one, null for
  // any other, which the Retired and Wires tabs show and sort by.
  moved: string | null;
  // The map of a site the app walks, null for any other kind: its
  // places, how many were visited, the places it could not read and why,
  // and the parts of the site no reader reads.
  places: SourcePlaces | null;
}

export interface SourcePlaces {
  count: number;
  seen: number;
  failed: { name: string; why: string }[];
  unread: string[];
}

// Check for Updates in the app menu, which opens the settings where the
// answer is shown.
export function onShowUpdates(fn: () => void): () => void {
  return Events.On("show-updates", () => fn());
}

// The brief as Today shows it, see internal/review/view.go. The stories
// are grouped by Go: in the brief in the order it runs them, queued in
// the order Tim gave them, and rejected by score, the best first.
export interface Today {
  // The brief's ID, empty while there is none, and the day it goes out.
  brief: string;
  date: string;
  in_brief: StoryRow[];
  queued: StoryRow[];
  left_out: StoryRow[];
  // How many days a story waits in Queued before the app takes it back to
  // Rejected, as the line over the rows dropped says it.
  dropped_after: number;
  // An act to undo, and one to do again.
  undo: boolean;
  redo: boolean;
  // The line of the log undo takes back, absent for none.
  last?: number;
  // How long the brief takes to read, and the longest Settings allows,
  // in seconds.
  seconds: number;
  cap: number;
  // How many drafts a round writes, Settings' count: a story with none
  // shows as many cards waiting for them.
  drafts: number;
  // How many stories Settings asks the brief for, at least and at most:
  // the list of the brief breaks after them, see cards in lib/today.ts.
  least: number;
  most: number;
  // The handle each story's tag goes out with, by story, as the email
  // will tag them, and how many a brief sends, see review.Today and
  // lib/tags.ts's staysOut. Empty once the brief went out.
  tagging: Record<string, string>;
  tags_a_brief: number;
  // How many cashtags, $ETH, a story of the brief may hold where it is
  // posted, one on X, 0 for as many as it likes.
  cashtags_a_post: number;
  // How far publishing got, see Step, and the brief on the web once out.
  step: Step;
  link: string;
  // The brief shown when it went out, or is on its way: Today shows it
  // read only until the next collection opens the next brief.
  went: string;
  // When it went out, or goes out when it is scheduled.
  sent_at?: string;
  // The briefs before and after it, "" at either end, which the arrows
  // beside the date go to. earlier says it is not the newest: Today
  // shows it read only.
  prev: string;
  next: string;
  earlier: boolean;
  // view counts the briefs chosen by the arrows or the calendar, so a Today told
  // before the latest choice is dropped, see TodayState.take.
  view: number;
  // made counts the Todays the Go side made, so the newest is kept,
  // whether it came told or as an answer, see TodayState.take.
  made: number;
}

// How far publishing a brief got: nothing yet, a draft being made in
// Ghost, a draft there, being sent, scheduled, or sent, and for Substack
// the email copied.
export type Step =
  | ""
  | "creating"
  | "draft"
  | "sending"
  | "scheduled"
  | "sent"
  | "email copied";

// Where a story came from, the one kind it is of: a post Tim bookmarked on
// X, a dashboard's numbers, or the news.
export type StoryKind = "news" | "data" | "bookmark";

export interface StoryRow {
  id: string;
  headline: string;
  // The section's name, empty before the story is judged.
  section: string;
  sources: number;
  group: "brief" | "queued" | "left out";
  // Its place in the brief from 1, 0 out of it.
  number: number;
  accepted: boolean;
  rejected: boolean;
  // Tim queued it for the next brief.
  queued: boolean;
  // Its reading time in seconds, and whether it has a draft yet.
  seconds: number;
  drafted: boolean;
  // What the search over the list looks in: the headline, the titles,
  // authors and sources of its items, and its draft.
  find: string;
  // A story Tim added himself: its sources are the links of its note.
  own: boolean;
  // Where the story came from, see review.Row.Kind.
  kind: StoryKind;
  // The story still takes Queue and Reject, and their take back, on the
  // newest brief after it went out: one it did not send, as the Go side
  // decides, see review.Unsent.
  unsent: boolean;
  // A Collect took the story out of Queued and it stayed in Rejected
  // since, see review.Row.Dropped, absent for any other.
  dropped?: boolean;
  // How many runs of research the story had, absent for none, or once
  // Undo set what it found aside.
  research_runs?: number;
  // Changes with anything the pane shows of its cards, a sentence turned
  // red too, absent for a story with none, see review.Row.Stamp.
  stamp?: string;
}

// One story as its pane shows it.
export interface StoryView extends StoryRow {
  note: string;
  items: StoryItem[];
  // Its drafts as cards, Tim's own wording first.
  cards: DraftCard[];
  // Write polishes Tim's own card, which holds a sentence of another
  // draft, rather than writing new drafts, so its button says Polish.
  polishes: boolean;
  // The checks of a story in the brief that failed or have not run yet.
  checks: Finding[];
  // The links of the note that could not be read for the drafts shown,
  // each with why.
  unread: string[];
  // What research did on it, absent before any run or once Undo set it
  // aside.
  research?: ResearchLine;
  // The stories of other days it is one running story with, the newest
  // first, see review.running, absent for none.
  later?: Continued[];
  earlier?: Continued[];
}

// What research did on a story, each run the newest first, its pages
// the newest first. Times absent where they were not kept.
export interface ResearchLine {
  at: string;
  runs: ResearchRun[];
}

// A story another day's brief tells, under the headline it has there. sent
// says that brief went out, and open that it is the one being made.
export interface Continued {
  brief: string;
  story: string;
  headline: string;
  sent?: boolean;
  open?: boolean;
}

// A story of another day the user may connect the one open with, and the
// words it is told in there.
export interface Connectable extends Continued {
  blurb: string;
}

export interface ResearchRun {
  n: number;
  start?: string;
  drafted?: string;
  pages: ReadPage[];
  // What it came to that is no page, the newest first, absent for none.
  steps?: ResearchStep[];
}

// One thing a run came to that is no page: a question of the note,
// "answer", why the story happened, "reason", or, on a run of before 28
// December 2026, what joins its facts, "bridge", and the background where it
// could not be written at once, "background", or the day old news happened, "when", or the fact check of
// its drafts where it did not end whole, how far it got then in short, or
// found no source for a sentence that stayed, which is then the answer, "check",
// or that nobody worth naming moved a number, "story", in words, whether it was found
// or the look for it failed, and
// its sentence, the answer, with the page of its fact at link. Note is the
// words of the user's note it was made from. Asked and
// short are words and answer in brief, empty where the language model gave
// none or the question is brief itself.
export interface ResearchStep {
  what: string;
  words?: string;
  note?: string;
  asked?: string;
  found?: boolean;
  failed?: boolean;
  answer?: string;
  short?: string;
  link?: string;
  at?: string;
}

export interface ReadPage {
  link: string;
  at?: string;
  facts: number;
  // How many facts of other news it had, which no sentence of it joins to
  // the story, so they were left out.
  strayed?: number;
  failed?: boolean;
}

// One draft of a story, as a card in its pane.
export interface DraftCard {
  // What picking it puts in: its place among the story's drafts, -1
  // for Tim's own wording.
  n: number;
  // The draft the card stands for, which stays while it switches
  // between Tim's words and the model's, -1 for his words on a card of
  // their own. Edited says the card holds both and offers the switch.
  at: number;
  edited: boolean;
  headline: string;
  blurb: string;
  seconds: number;
  picked: boolean;
  asked: string;
  // The numbers no source states, as the card writes them, and its
  // sentences the sources say otherwise, which it marks in red, see
  // lib/unstated.ts.
  unstated: string[];
  // What the card read before the polish it shows, null when its words
  // are no polish, see lib/polished.ts.
  was: { headline: string; blurb: string } | null;
}

// The brief as Preview shows it, see review.Preview.
export interface Preview {
  brief: string;
  // The subject that goes out, and what Tim typed in its place, empty
  // for the brief's own.
  title: string;
  title_typed: string;
  // The email itself, the HTML Ghost sends.
  html: string;
  stories: number;
  seconds: number;
  cap: number;
  findings: Finding[];
  // Names what the preview shows, the email as it goes now, dated today:
  // Publish sends only that. version is the same email dated the day it
  // goes out by Settings.
  version_now: string;
  version: string;
  // When it goes out by Settings, or when it was sent or scheduled.
  send_at: string;
  step: Step;
  link: string;
  // Ghost stopped its email, so readers may not have it.
  stopped: boolean;
  // Its page on Substack beside Ghost's, "" for none.
  substack: string;
  // The places Publish sends it to, as Settings switches them.
  // X and Farcaster are posted to as well, once the email went out,
  // while each is switched on and set up.
  places: { ghost: boolean; substack: boolean; x: boolean; farcaster: boolean };
  // As Today's: the email shows a story's cashtags past it in red, and
  // Publish waits until none is.
  cashtags_a_post: number;
  // How the brief's thread on each social network stands, once the
  // email is on its way or out.
  threads: PreviewThread[];
  // It went out on the social networks alone, with no email.
  no_email: boolean;
  // Whom the email tags, each with the story whose blurb tags them,
  // empty once the brief went out, see review.PreviewTag.
  tags: PreviewTag[] | null;
  // The stories that may be typed into in the email, see
  // review.PreviewField.
  fields: PreviewField[] | null;
  // made counts the previews the Go side made for Preview to read or be
  // told, so the newest is kept, 0 for one another act answered with.
  made: number;
  // The last test email of the brief since the app opened, and what became
  // of it as far as Ghost has heard.
  test?: PreviewTest;
}

// See review.PreviewTest.
export interface PreviewTest {
  to: string;
  at: string;
  status: "underway" | "delivered" | "refused" | "unheard";
}

// The brief's thread on one network, see review.PreviewThread: each post
// by its first line, why posting stopped, whether it is posting now, and
// the page of its first post once that is out. words is the whole post,
// for the one the thread stopped at, which the user may change.
export interface PreviewThread {
  network: string;
  posts: { line: string; posted: boolean; words?: string }[];
  failed: string;
  posting: boolean;
  link: string;
}

// How Mark sent ended: the preview after it, and why the post was not
// found on the feed, "" once the brief is marked sent.
export interface Marked {
  preview: Preview;
  missing: string;
}

// A check that failed, or has not run on the brief as it is yet.
export interface Finding {
  kind: "words" | "links" | "credits" | "cashtags";
  story?: string;
  says: string;
  waiting?: boolean;
}

// One brief as the calendar by the date offers it, see review.Day.
export interface Day {
  id: string;
  // Its day, the day of its latest collection, 2006-01-02, see
  // store.Brief's Day.
  date: string;
  step: Step;
}

export function onPreview(fn: (p: Preview) => void): () => void {
  return Events.On("preview", (ev) => fn(ev.data as Preview));
}

// One item a story was built from.
export interface StoryItem {
  // Names it for setMain, and main says the headline links to it. The
  // main item comes first.
  id: string;
  main: boolean;
  source: string;
  kind: string;
  author: string;
  at: string;
  url: string;
  title: string;
  text: string;
}

export function onToday(fn: (t: Today) => void): () => void {
  return Events.On("today", (ev) => fn(ev.data as Today));
}

// Researching is how far the research of a story has come, -1 while it
// waits its turn behind another and then from 0 to 1, and done once it
// ended. A research a story taken into the brief started by itself says
// why it failed in error, since no press waits for its answer.
export interface Researching {
  brief: string;
  story: string;
  fraction: number;
  // Where it waits in the line, 1 for the next, while fraction is -1.
  place?: number;
  // How many researches run at once.
  room?: number;
  // The research ended and the drafts from it are written.
  drafting?: boolean;
  // The run as it goes, its pages the newest first, the step it is at
  // since when, reading, sorting, planning, searching or drafting, and the page it
  // reads now, for the line at the foot of the pane.
  run?: ResearchRun;
  step?: string;
  since?: string;
  reading?: string;
  done?: boolean;
  error?: string;
}

// Drafting is how far Write has come on a story, from 0 to 1, as the
// model answers, never full before the drafts land.
export interface Drafting {
  brief: string;
  story: string;
  fraction: number;
}

export function onDrafting(fn: (d: Drafting) => void): () => void {
  return Events.On("drafting", (ev) => fn(ev.data as Drafting));
}

export function onResearch(fn: (r: Researching) => void): () => void {
  return Events.On("research", (ev) => fn(ev.data as Researching));
}

// What is still to be set up, as it changes, see setup.go.
export function onSetup(fn: (s: Setup) => void): () => void {
  return Events.On("setup", (ev) => fn(ev.data as Setup));
}

// The keys again, as Keys gives them, when a sign-in to X starts or
// ends, or the sign-in is removed, see xsignin.go.
export function onKeys(fn: (k: KeyState[]) => void): () => void {
  return Events.On("keys", (ev) => fn(ev.data as KeyState[]));
}

// A brief that is damaged, in the words of its toast, see
// damaged.go.
export function onDamaged(fn: (text: string) => void): () => void {
  return Events.On("damaged", (ev) => fn(String(ev.data)));
}

// What Ghost did with a send that the user would not see otherwise, in the
// words of its toast: an email it stopped, or a send it never got, see
// settle in briefing.go.
export function onSendStopped(fn: (text: string) => void): () => void {
  return Events.On("send-stopped", (ev) => fn(String(ev.data)));
}

// How a send goes on that is held up and has not failed, in the words of
// its toast: Publish trying again by itself, or a brief Ghost turns out to
// have, see tryingAgain and settle in briefing.go.
export function onSendNews(fn: (text: string) => void): () => void {
  return Events.On("send-news", (ev) => fn(String(ev.data)));
}
