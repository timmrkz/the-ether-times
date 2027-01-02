// What every call to the Go side is to the app's log, so none is made
// that the log says nothing of, see docs/LOGGING.md. api.ts takes only a
// method named here, so a new one that is left out fails the check of
// the types in make interface.
//
// asks: it reads, or the window makes it on its own, and changes nothing
// a person meant to change. It has no line.
//
// typing: it saves words as they are typed, and the act is said by
// another call once the field is left. It has no line.
//
// Every other call does something, and api.ts writes a line once it
// came back with no error, answered: with its name and the words the
// function here gives: ids, names of settings and the app's own words,
// never what anyone typed, a link, a key or the text of an item, a story,
// a note or a draft. The line is of the act the call was made for,
// however long it took. It says answered and not done, since Research,
// Write and Polish that were stopped answer too, and so does a box to
// choose a file that was closed.
//
// kept(...) marks one that makes an act of the decision log, whose line
// there and in the app's log the Go side writes, see kept in applog.go.
// A test there makes each of them.
type Kind = "asks" | "typing" | ((...args: never[]) => string);

const plain = () => "";
const first = (what: string) => what;
const story = (id: string) => `story ${id}`;
const source = (id: number) => `source ${id}`;
const tag = (id: number) => `tag ${id}`;
const pressed = (p: { kind: string; about: string; of: string; marked?: unknown }) => `${p.kind}, ${p.about} and ${p.of}${p.marked ? ", its answer marked" : ""}`;
const kept = <Says>(says: Says) => says;

export const CALLS = {
  // The window's own.
  Platform: "asks",
  Chrome: "asks",
  Said: "asks",
  Working: "asks",
  Acted: "asks",
  Opened: "asks",
  StayOpen: plain,
  PublishWaits: plain,
  Copy: plain,

  // Report a Problem and dictation.
  ReportProblem: plain,
  OpenReport: first,
  ReportAbout: plain,
  ReportWindowOpen: "asks",
  ReportDraft: "asks",
  SaveReportText: "typing",
  AttachPictures: plain,
  AttachPasted: plain,
  RemovePicture: plain,
  PutBackPicture: plain,
  ClearReport: plain,
  Listen: first,
  StopListening: plain,
  CancelListening: plain,
  SettleListening: "typing",
  BreakListening: "typing",

  // Settings, the keys, the models and the log.
  Licences: "asks",
  LicenceText: "asks",
  AppLog: "asks",
  WatchAppLog: "asks",
  ShowAppLog: plain,
  RemoveAppLog: plain,
  GetSettings: "asks",
  SaveSettings: (changed: object) => Object.keys(changed).join(", "),
  Models: "asks",
  Setup: "asks",
  InstallSpeechModel: first,
  InstallLanguageModel: first,
  InstallEmbeddingModel: first,
  InstallReadingModel: first,
  CancelDownload: first,
  RemoveSpeechModel: first,
  RemoveLanguageModel: first,
  RemoveHelper: first,
  RemoveEmbeddingModel: first,
  RemoveReadingModel: first,
  UseLanguageModel: first,
  EditorSettings: "asks",
  SetEditorSetting: first,
  Budgets: "asks",
  Keys: "asks",
  SaveKey: first,
  RemoveKey: first,
  ConnectX: plain,
  CancelConnectX: plain,
  Shortcuts: "asks",
  SetShortcuts: (keys: Record<string, string>) =>
    Object.entries(keys)
      .map(([act, key]) => `${act} on ${key || "no key"}`)
      .join(", "),

  // Updates.
  Updates: "asks",
  FollowChannel: first,
  SetUpdateMode: (mode: string) => mode || "from GitHub",
  CheckForUpdates: plain,
  RestartToUpdate: plain,
  OpenCommit: plain,
  OpenBuildChanges: (from: string, build: string) => `from ${from} to ${build}`,

  // Collecting, and the sources, searches and tags.
  Collect: plain,
  StopCollecting: plain,
  Collection: "asks",
  FindSources: plain,
  StopFinding: plain,
  SourceFinding: "asks",
  Laboratory: "asks",
  StartLaboratory: plain,
  StopLaboratory: plain,
  Sources: "asks",
  AddSources: kept(plain),
  SourceAddress: "asks",
  RemoveSource: kept(source),
  PutBackSource: kept(source),
  AcceptSource: kept(source),
  PauseSource: kept(source),
  ResumeSource: kept(source),
  BringBackSource: kept(source),
  WireSource: kept(source),
  KeepSource: kept(source),
  UndoSource: kept(source),
  NameSource: kept(source),
  OpenSource: source,
  OpenNewest: source,
  Tags: "asks",
  AddTag: kept(plain),
  TagAccount: kept(plain),
  EditSuggested: (_link: string, _name: string, field: string) => field,
  AddTags: kept(plain),
  EditTag: kept((id: number, field: string) => `${tag(id)}, ${field}`),
  RemoveTag: kept(tag),
  ForgetTag: kept(tag),
  OpenProfile: first,
  // How near two things are, by the user, on Memory. The Go side names what they
  // are by their ids, so none of their words is in the line.
  Memory: "asks",
  MemoryMarks: "asks",
  MemoryLearnt: "asks",
  PressMemory: kept((_brief: string, press: Parameters<typeof pressed>[0]) => pressed(press)),
  UnpressMemory: kept((_brief: string, press: Parameters<typeof pressed>[0]) => pressed(press)),
  OpenMemory: plain,
  LightStories: "asks",
  StopLight: plain,
  StoryLight: (_brief: string, id: string) => story(id),
  Searches: "asks",
  Performance: "asks",
  BriefQuality: "asks",
  AddSearch: kept(plain),
  PauseSearch: kept(plain),
  RemoveSearch: kept(plain),
  PutBackSearch: kept(plain),
  AddExcluded: kept(plain),
  RemoveExcluded: kept(plain),
  PutBackExcluded: kept(plain),

  // Today: the stories, their notes and their drafts.
  Today: "asks",
  Story: "asks",
  Days: "asks",
  ShowBrief: (id: string) => id || "the newest",
  Accept: kept(story),
  TakeIn: kept(story),
  Reject: kept(story),
  RemoveStory: kept(story),
  Queue: kept(story),
  Reopen: kept(story),
  Undone: kept(story),
  SetMain: kept((id: string, item: string) => `${story(id)}, item ${item}`),
  FixLink: kept(story),
  Split: kept((id: string, item: string, to: string) => `${story(id)}, item ${item}, ${to ? `over ${to}` : "over no list"}`),
  Merge: kept((keep: string, gone: string) => `${story(keep)}, taking in story ${gone}`),
  Connectable: "asks",
  Connect: kept((id: string, brief: string, other: string) => `${story(id)}, with story ${other} of ${brief}`),
  Disconnect: kept((id: string, brief: string, other: string) => `${story(id)}, taking out story ${other} of ${brief}`),
  Move: kept(story),
  Place: kept(story),
  AddStory: kept(plain),
  LeaveStory: "typing",
  Note: "typing",
  NoteDone: kept((_brief: string, id: string) => story(id)),
  PickDraft: kept(story),
  EditDraft: "typing",
  EditEmail: "typing",
  EditDone: kept((_brief: string, id: string) => story(id)),
  // Its answer comes once the drafts have landed, minutes on, and the
  // press on a story done is no act of the decision log's.
  Redraft: story,
  Polish: story,
  Research: story,
  StopStory: story,
  UndoAct: kept(plain),
  RedoAct: kept(plain),
  OpenItem: (id: string, n: number) => `${story(id)}, source ${n + 1}`,
  OpenReadPage: story,
  OpenLink: plain,

  // The brief as it goes out.
  Retitle: "typing",
  Preview: "asks",
  Previewing: "asks",
  TestEmail: plain,
  Publish: (at: string) => at || "now",
  CopySubject: (id: string) => id,
  CopyEmail: (id: string) => id,
  MarkSent: plain,
  PostAgain: plain,
  RewordPost: (id: string, network: string) => `${story(id)} on ${network}`,
  OpenBriefLink: (id: string, substack: boolean) => (substack ? `${id} on Substack` : id),
  OpenThread: (id: string, network: string) => `${id} on ${network}`,
} satisfies Record<string, Kind>;

export type Method = keyof typeof CALLS;

// What the log says of a call that came back with no error, or null for
// one with no line, see above.
export function answered(method: Method, args: unknown[]): string | null {
  const kind: Kind = CALLS[method];
  if (typeof kind === "string") return null;
  const words = (kind as (...args: unknown[]) => string)(...args);
  return `answered: ${method}${words ? ` ${words}` : ""}`;
}
