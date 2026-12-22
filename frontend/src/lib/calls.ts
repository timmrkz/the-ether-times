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
// kept: an act the decision log takes, and the Go side writes the line
// that joins it to the press, by its number there, see kept in
// applog.go. An act is never written twice.
//
// Every other call does something no other log holds, a setting, a
// download, an update, a page opened, a brief sent. api.ts writes a line
// once it went well, its name and the words the function here gives:
// ids, names of settings and the app's own words, never what anyone
// typed, a link, a key or the text of an item, a story, a note or a
// draft.
type Kind = "asks" | "typing" | "kept" | ((...args: never[]) => string);

const plain = () => "";
const first = (what: string) => what;
const story = (id: string) => `story ${id}`;
const source = (id: number) => `source ${id}`;

export const CALLS = {
  // The window's own.
  Platform: "asks",
  Chrome: "asks",
  Said: "asks",
  Acted: "asks",
  StayOpen: plain,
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
  InstallSpeechModel: first,
  InstallLanguageModel: first,
  InstallEmbeddingModel: first,
  CancelDownload: first,
  RemoveSpeechModel: first,
  RemoveLanguageModel: first,
  RemoveEmbeddingModel: first,
  UseLanguageModel: first,
  EditorSettings: "asks",
  SetEditorSetting: first,
  Budgets: "asks",
  Keys: "asks",
  SaveKey: first,
  RemoveKey: first,
  ConnectX: plain,
  CancelConnectX: plain,
  LinksOpen: "asks",
  SetLinksOpen: first,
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

  // Collecting, and the sources, searches and tags.
  Collect: plain,
  StopCollecting: plain,
  Collection: "asks",
  FindSources: plain,
  StopFinding: plain,
  SourceFinding: "asks",
  Sources: "asks",
  AddSources: "kept",
  SourceAddress: "asks",
  RemoveSource: "kept",
  PutBackSource: "kept",
  AcceptSource: "kept",
  PauseSource: "kept",
  ResumeSource: "kept",
  BringBackSource: "kept",
  WireSource: "kept",
  KeepSource: "kept",
  UndoSource: "kept",
  OpenSource: source,
  OpenNewest: source,
  Tags: "asks",
  AddTag: "kept",
  AddTags: "kept",
  EditTag: "kept",
  RemoveTag: "kept",
  ForgetTag: "kept",
  OpenProfile: first,
  Searches: "asks",
  AddSearch: "kept",
  PauseSearch: "kept",
  RemoveSearch: "kept",
  PutBackSearch: "kept",
  AddExcluded: "kept",
  RemoveExcluded: "kept",
  PutBackExcluded: "kept",

  // Today: the stories, their notes and their drafts.
  Today: "asks",
  Story: "asks",
  Days: "asks",
  ShowBrief: (id: string) => id || "the newest",
  Accept: "kept",
  TakeIn: "kept",
  Reject: "kept",
  RemoveStory: "kept",
  Queue: "kept",
  Reopen: "kept",
  Undone: "kept",
  SetMain: "kept",
  FixLink: "kept",
  Split: "kept",
  Merge: "kept",
  Move: "kept",
  Place: "kept",
  AddStory: "kept",
  LeaveStory: "typing",
  Note: "typing",
  NoteDone: "kept",
  PickDraft: "kept",
  NextDraft: "kept",
  EditDraft: "typing",
  EditDone: "kept",
  // Its answer comes once the drafts have landed, minutes on, and the
  // press on a story done is no act of the decision log's.
  Redraft: story,
  Polish: story,
  Research: story,
  StopStory: story,
  UndoAct: "kept",
  RedoAct: "kept",
  OpenItem: (id: string, n: number) => `${story(id)}, source ${n + 1}`,
  OpenReadPage: story,
  OpenLink: plain,

  // The brief as it goes out.
  Retitle: "typing",
  Preview: "asks",
  Previewing: "asks",
  TestEmail: plain,
  Publish: (at: string) => at || "now",
  CopySubject: plain,
  CopyEmail: plain,
  MarkSent: plain,
  PostAgain: plain,
  RewordPost: (id: string, network: string) => `${story(id)} on ${network}`,
  OpenBriefLink: first,
  OpenThread: (id: string, network: string) => `${id} on ${network}`,
} satisfies Record<string, Kind>;

export type Method = keyof typeof CALLS;

// What the log says of a call that went well, or null for one with no
// line of the window's, see above.
export function did(method: Method, args: unknown[]): string | null {
  const kind: Kind = CALLS[method];
  if (typeof kind === "string") return null;
  const words = (kind as (...args: unknown[]) => string)(...args);
  return `did: ${method}${words ? ` ${words}` : ""}`;
}
