// Today as the window holds it: the stories as the Go side last told
// them, on the today event and in the answer to every act, the story
// open in the pane, see lib/today.ts.

import { api, errorText, onDrafting, onPreview, onResearch, onToday, type DraftCard, type Researching, type StoryRow, type StoryView, type Today } from "./api";
import { after, dropped, groupOf, heardDraft, heardResearch, letGoOf, merges, placeAtPress, placesTyped, rowOf, sameRow, storyKey, typeOver, stepped, UNSENT, unsent, type Group, type Hand, type Heard, type Live } from "./today";
import { polishOf } from "./polished";
import type { InLine } from "./researchline";
import { Saves } from "./saves.svelte";
import { setup } from "./setup.svelte";
import { toasts } from "./toast.svelte";

export type Act = "accept" | "takeIn" | "reject" | "remove" | "queue" | "reopen" | "undone" | "up" | "down";

// A place Tim left by a click on an earlier brief in what research did:
// the story, the brief and the list it was open in, what was searched
// for, and how far down its pane and the list stood, see goTo.
type Left = { brief: string; story: string; tab: Group; query: string; pane: number; list: number };

class TodayState {
  // Today as every screen shows it: as the Go side last said it, said,
  // with what the hand typed since, by story, over it. So a word typed on
  // a card, in the email or in a note is in the story's row and in the
  // reading time in the frame of its key, as Tim asked on 24 December
  // 2026, rather than once the field is left. See typing and logged.
  private shows = $state<Today | null>(null);
  private said: Today | null = null;
  private hands = $state.raw<Record<string, Hand>>({});
  get now(): Today | null {
    return this.shows;
  }
  set now(t: Today | null) {
    this.said = t;
    // Rows of its own, so what is typed never changes what was said.
    const own = (rows: StoryRow[]) => rows.map((r) => ({ ...r }));
    this.shows = t && { ...t, in_brief: own(t.in_brief), queued: own(t.queued), left_out: own(t.left_out) };
    for (const [id, hand] of Object.entries(this.hands)) typeOver(this.shows, id, hand);
  }
  // The story open, the one its row and the keys stand for, the story
  // the pane shows, and what the pane shows of it. The pane changes to a
  // story only once what it shows of it has come, so it goes from one
  // story whole to the next whole in one frame, and never draws a story
  // from its row alone for the frames its read takes, a title with
  // nothing under it, which Tim saw flash on 13 December 2026. Until
  // then the pane keeps the story before, and the row says at once which
  // story was chosen.
  open = $state<string | null>(null);
  shown = $state<string | null>(null);
  story = $state<StoryView | null>(null);
  // The story closed last, whose row stays marked as the place in the
  // list and which J and K go on from, until another story opens, so a
  // pane closed over the list in a narrow window leaves Tim where he
  // was, as he asked on 19 December 2026, issue 314.
  last = $state<string | null>(null);
  // The list shown, under its tab, and what the search over the lists
  // holds, see lib/today.ts.
  tab = $state<Group>("brief");
  query = $state("");
  // Whether the pane shows the preview of the email in place of a story,
  // see Preview.svelte.
  previewing = $state(false);
  // The stories a Write runs for, which their Write says while the
  // model drafts, wherever the pane went meanwhile.
  redrafting = $state<string[]>([]);
  // drafted is how far each Write running has come, from 0 to 1, by
  // story, see draftDone.
  drafted = $state<Record<string, number>>({});
  // The polishes whose marks were put away, see seen.
  private away = $state<string[]>([]);
  // The stories Research was pressed for, the same way.
  pressed = $state<string[]>([]);
  // What the window heard of the research running, a story taken into
  // the brief researched with no press too, see heardResearch.
  heardOf = $state<Heard>({ started: [], done: {} });
  // The stories researched now, pressed or taken in, which their
  // Research and their mark say.
  researching = $derived([...this.pressed, ...this.heardOf.started.filter((s) => !this.pressed.includes(s))]);
  // The stories whose Research or Write Tim stopped, until the work has
  // ended, which their button says, Stopping, from the click on.
  stopping = $state<string[]>([]);
  // The stories whose last Research or Write was stopped or failed, whose
  // rule does not fill as it ends, see lib/buttonwork.svelte.ts.
  cut = $state<string[]>([]);
  private cuts(id: string, cut: boolean) {
    if (this.cut.includes(id) !== cut) this.cut = cut ? [...this.cut, id] : this.cut.filter((s) => s !== id);
  }
  // room is how many researches run at once, as the Go side last said.
  room = $state(1);
  // The stories whose research the Go side says is done, while the press
  // that started it has no answer yet.
  private over = $state<string[]>([]);
  // The stories researched now and those that wait, for what the tabs say
  // of them, see lib/researchline.ts. One stopped before its turn is out of
  // it from the click on, and one done as soon as the Go side says so.
  line = $derived(
    this.researching
      .filter((id) => !this.leavesLine(id) && !this.over.includes(id))
      .map((id): InLine => ({ id, place: this.placeOf(id), since: Date.parse(this.liveRun(id)?.run.start ?? "") || 0 })),
  );
  // The story open that Done, Research or Write moved up the list shown,
  // and that list as it stood, so J and K go on from its place while it
  // stays open, see stepTo.
  stood = $state<{ id: string; rows: string[] } | null>(null);

  // What is typed on Today as it is saved and logged, which every act
  // waits for, see lib/saves.svelte.ts. Words that could not be saved are
  // tried again with every act, and let go of once nothing takes them any
  // more.
  readonly saves = new Saves({
    failed: (e) => toasts.say("today", errorText(e), { report: true }),
    over: ({ brief, story }) => !!this.now && !this.now.earlier && (this.now.brief !== brief || !!this.now.went || (!!story && !rowOf(this.now, story))),
    dropped: (where) => {
      this.forget(where.story);
      toasts.say("today", letGoOf(this.now, where));
    },
    shown: () => this.reading,
  });

  // unsaved waits for what is typed or said to be saved, all of it or that of
  // story, and says whether some could not be, in a toast that says where
  // it stands and what was not done for it.
  async unsaved(not: string, story?: string): Promise<boolean> {
    if (await this.saves.whole(story)) return false;
    const where = placesTyped(this.now, this.saves.places);
    toasts.say("today", `What you typed into ${where} could not be saved, so ${not}. The words still stand there, and pressing again tries once more.`);
    return true;
  }

  // A ticket on every read, so an answer older than one already shown is
  // dropped, see the interface skill.
  private asked = 0;
  private storyAsked = 0;
  // The note last saved, and the last read of its story asked for before
  // that, see noted.
  private kept = { text: "", until: 0 };

  constructor() {
    if (typeof window === "undefined") return;
    onToday((t) => this.take(t, true));
    onResearch((r) => this.heard(r));
    onDrafting((d) => (this.drafted = heardDraft(this.drafted, this.redrafting, d.story, d.fraction)));
    // A check that lands tells the preview, and the open story shows its
    // own checks, so it is read again, one under the preview once that
    // closes, see uncover.
    onPreview(() => {
      if (this.previewing) this.behind = true;
      else if (this.open) this.read(this.open);
    });
    this.load();
  }

  // readOnly says Today shows a brief that went out, or is on its way,
  // or an earlier brief chosen by the arrows or the calendar: it is only read, and
  // every act below does nothing, see review.Today's Went and Earlier,
  // but Queue and Reject on a story the newest did not send, see unsent, and
  // connecting two stories, which changes no brief.
  // The Go side refuses them too, since it acts on neither.
  get readOnly(): boolean {
    return !!this.now?.went || !!this.now?.earlier;
  }

  // go shows the brief id on Today, "" for the newest, as the arrows and
  // the calendar by the date ask. The field being typed in is let
  // go of first, and its note or wording saved, as before every act, so
  // what was typed lands in the brief it was typed into. The answer is
  // Today under the new choice, which a Today told before it no longer
  // pushes aside, see take. The view stays as it was, see follow.
  async go(id: string) {
    (document.activeElement as HTMLElement | null)?.blur?.();
    try {
      await this.saves.settled();
      this.take(await api.showBrief(id));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // The newest brief as it was last seen, whose stories the app works on while
  // an earlier one is shown, see lib/working.svelte.ts.
  newest = $state.raw<Today | null>(null);

  // The places left by goTo, the latest last. Whatever way he comes back
  // to a brief left like this, Back, Escape, T, the arrows or the
  // calendar, the story he left opens, see follow, as Tim asked on 27
  // December 2026: T opened the story that stood at the same place in the
  // list, the right one only by chance.
  left = $state.raw<Left[]>([]);
  // The place come back to, until its story is in the pane: the list and
  // the pane stand again where they stood, and the list of what research
  // did is open again, as Tim asked the same day, see Today.svelte and
  // Story.svelte.
  returned = $state.raw<Left | null>(null);
  // The list as it is drawn, whose place goTo keeps.
  list = $state.raw<HTMLElement | null>(null);

  // back goes to the place left last.
  async back() {
    const to = this.left.at(-1);
    if (to) await this.go(to.brief);
  }

  // goTo shows a story of the brief id, as a click on an earlier brief in
  // what research read does, with the pane scrolled to pane. The whole brief of that day comes with
  // it, and back brings back the place left, as Tim chose on the mockups
  // of 27 December 2026.
  async goTo(id: string, story: string, pane = 0) {
    const from: Left = { brief: this.now?.brief ?? "", story: this.open ?? "", tab: this.tab, query: this.query, pane, list: this.list?.scrollTop ?? 0 };
    await this.go(id);
    if (this.now?.brief !== id) return;
    // Kept too where the story is no more in that brief: he left all the same.
    if (from.brief !== id) this.left = [...this.left, from];
    if (!rowOf(this.now, story)) return;
    this.tab = groupOf(this.now, story) ?? "brief";
    // A search typed would leave its row out of the list.
    this.query = "";
    this.show(story);
  }

  // The latest choice of a brief, by the arrows or the calendar, Today was told under.
  private view = 0;

  // Why Today, and the story open, could not be read, which the page and
  // the pane say in their place while they have nothing to show, issue
  // 572. What was read once stays as it was last read.
  problem = $state("");
  storyProblem = $state("");

  load(): Promise<void> {
    const ticket = ++this.asked;
    return api
      .today()
      .then((t) => {
        if (ticket === this.asked) this.take(t);
      })
      .catch((e) => {
        if (ticket === this.asked && !this.now) this.problem = errorText(e);
      });
  }

  // take shows Today as the Go side says it is, and the open story with
  // it, since a judgement or an act may have changed what its pane says.
  // told is a Today the Go side told by itself, for a story judged or
  // drafted, or work that ended, an act's own being its answer alone: the
  // open story is read again only when what Today says of it changed,
  // see storyKey.
  take(t: Today, told = false) {
    // A Today told before the latest choice by the arrows or the calendar shows the
    // brief chosen before it, and is dropped.
    if ((t.view ?? 0) < this.view) return;
    // A Today made before the one shown, told during a collection and
    // come after an act's answer, is older than it, and dropped.
    if ((t.view ?? 0) === this.view && (t.made ?? 0) < (this.said?.made ?? 0)) return;
    this.view = t.view ?? 0;
    this.asked++;
    const before = this.said;
    this.now = t;
    if (!t.earlier) this.newest = t;
    this.problem = "";
    if (before?.brief !== t.brief) {
      this.last = null;
      this.follow(before, t);
      // Words of the brief before that could not be saved never will be,
      // which is said now rather than at the next act.
      if (before) void this.saves.settled();
    }
    else if (this.open && !rowOf(t, this.open)) this.gone(before, this.open);
    else if (this.open && (!told || storyKey(before, this.open) !== storyKey(t, this.open))) this.read(this.open);
  }

  // typing shows what is typed into a story in its row, and counts it in
  // the reading time, until logged.
  typing(story: string, words: Omit<Hand, "brief">) {
    const hand = { ...words, brief: this.said?.brief ?? "" };
    this.hands = { ...this.hands, [story]: hand };
    typeOver(this.shows, story, hand);
  }
  // typedInto says words typed into a story, or into any, are not logged
  // yet.
  typedInto(story?: string): boolean {
    return story ? story in this.hands : Object.keys(this.hands).length > 0;
  }

  // logged has the words typed into a story logged by done, whose answer
  // is Today with them, which takes the place of what the hand typed in
  // one step, unless he typed there again meanwhile. With no answer Today
  // goes back to what the Go side said, and is read again.
  async logged(story: string, done: () => Promise<Today>) {
    const typed = this.hands[story];
    let t: Today | null = null;
    try {
      t = await done();
    } finally {
      if (typed && this.hands[story] === typed) this.forget(story);
      if (t) this.take(t, true);
      else {
        this.now = this.said;
        this.load();
      }
    }
  }

  private forget(story: string) {
    const { [story]: _, ...rest } = this.hands;
    this.hands = rest;
  }

  // again reads the story open again, for what the Go side makes of words
  // just kept, its checks above all, while they are still typed.
  // Try again on a story that could not be read asks this too.
  again(id: string): Promise<unknown> {
    if (this.open === id && this.shown === id) this.read(id);
    return this.reading;
  }

  // gone goes on from the story open that left the list, a story of
  // Tim's own removed or taken back, to the story that took its place, as
  // an act does, see act: a story left as it came is taken back with
  // Today told and no answer, and Cmd+Z may take back the act that added it.
  // With nothing left in its list the story closes. A preview over it
  // stays, as it does in follow.
  private gone(before: Today | null, id: string) {
    const next = before ? after(before, this.now!, id, this.tab) : id;
    if (next !== id) this.choose(next);
    else {
      const previewing = this.previewing;
      this.shut();
      this.previewing = previewing;
      this.last = null;
    }
  }

  // follow keeps the view as it was when another brief comes on Today:
  // the tab, the search and the preview stay, and a story open gives its
  // place to the story at the same place in the same list of the brief
  // now shown, or the last one of a shorter list, as Tim asked, 12
  // December 2026. A list with no story closes the story, see sameRow.
  // A brief he left by goTo opens the story he left, with its list and
  // its search, see left. The newest brief come to in any other way,
  // opened by a Collect, ends the way back.
  private follow(before: Today | null, t: Today) {
    const at = this.left.findLastIndex((p) => p.brief === t.brief);
    const to = at < 0 ? null : this.left[at];
    if (to) this.left = this.left.slice(0, at);
    else if (!t.earlier) this.left = [];
    this.returned = to && rowOf(t, to.story) ? to : null;
    if (this.returned) {
      // Where the story is now, since the app may have moved it meanwhile.
      // One dropped stands under Queued as well as in Rejected.
      const { story, tab } = this.returned;
      this.tab = dropped(t, tab).some((r) => r.id === story) ? tab : (groupOf(t, story) ?? tab);
      this.query = this.returned.query;
    }
    if (!this.open && !this.returned) return;
    const id = this.returned?.story ?? sameRow(before, t, this.open!, this.tab, this.query);
    // The story before belongs to the brief before, and drawn against the
    // brief now shown it would lose its row, so the pane stands empty
    // until the story at its place has come.
    this.leave(before);
    this.story = null;
    this.shown = null;
    this.open = id;
    if (id) this.read(id);
  }

  // show opens a story in the pane, or the next one there. The preview
  // stays up until the story has come, so it gives way to that story and
  // not to the one the pane showed before it.
  show(id: string) {
    if (id === this.open && this.shown === id) {
      this.preview(false);
      return;
    }
    this.leaving = this.previewing;
    if (id !== this.open) this.choose(id);
  }

  // stand makes a story the one open while the preview stays, the story
  // typed into where it stands in the email: its row is the one marked,
  // and P goes to its page and back.
  stand(id: string) {
    this.leaving = false;
    if (id !== this.open) this.choose(id);
  }

  private choose(id: string) {
    this.leave();
    // Where the story open stood holds only while it stays open, see
    // stepTo.
    this.stood = null;
    this.last = null;
    this.open = id;
    this.read(id);
  }

  // close puts away the story open, its row marked as the place in the
  // list. A New story with nothing written, mostly pressed by accident,
  // gives way to what Tim was at as he pressed it, as he asked on 27
  // December 2026.
  close() {
    const at = this.cameFrom;
    if (at && at.id === this.open && this.unwritten(at.id)) this.backTo(at);
    else this.shut();
  }

  private shut() {
    this.leave();
    if (this.open) this.last = this.open;
    this.open = null;
    this.shown = null;
    this.story = null;
    this.previewing = false;
    this.leaving = false;
  }

  // preview shows the email in the pane, or the story again.
  preview(on: boolean) {
    this.previewing = on;
    this.leaving = false;
    if (!on) this.uncover();
  }

  // Whether a check landed under the preview that the story open has not
  // been read since.
  private behind = false;

  // uncover reads the story the preview gave way to, when a check landed
  // under it.
  private uncover() {
    if (this.behind && this.open) this.read(this.open);
  }

  // Whether the preview gives way once the story asked for has come.
  private leaving = false;

  // leave says a story of Tim's own is left whose pane never showed it,
  // chosen and gone before it came, so it is taken back if left as it
  // came, see review.Leave. A pane that showed it says so as it goes,
  // after its note, see Story.svelte.
  // on is the brief the story was open on, which follow names, since
  // this.now already holds the brief that came.
  private leave(on: Today | null = this.now) {
    this.cameFrom = null;
    const id = this.open;
    if (!id || id === this.shown || !rowOf(on, id)?.own) return;
    const brief = on?.brief ?? "";
    this.leftAsItCame(brief, id);
  }
  // A note that could not be saved is no story left as it came.
  leftAsItCame(brief: string, id: string) {
    void this.saves
      .whole(id)
      .then((kept) => (kept ? api.leaveStory(brief, id) : null))
      .catch(() => {});
  }

  // The last read of a story, ended once the pane has it.
  reading: Promise<unknown> = Promise.resolve();
  private read(id: string) {
    const ticket = ++this.storyAsked;
    this.behind = false;
    this.reading = api
      .story(id)
      .then((s) => {
        if (ticket !== this.storyAsked || this.open !== id) return;
        if (ticket <= this.kept.until) s.note = this.kept.text;
        this.story = s;
        this.storyProblem = "";
        this.shown = id;
        this.giveWay();
      })
      // A story that cannot be read shows its headline, from its row, and
      // says so under it, and one shown already stays as it was last
      // read.
      .catch((e) => {
        if (ticket !== this.storyAsked || this.open !== id || this.story?.id === id) return;
        this.storyProblem = errorText(e);
        if (this.shown === id) return;
        this.story = null;
        this.shown = id;
        this.giveWay();
      });
  }

  private giveWay() {
    if (this.leaving) this.preview(false);
  }

  // act does an act on a story and shows Today as it is after it. A
  // story that left its group goes at once, a rejected one to the top
  // of Rejected, with no card left in its place: Cmd+Z brings it back. The pane
  // goes on to the story that took its place, so the next is a key away. While
  // its note is dictated into it stays open, since the pane going would end the
  // dictation in the middle of a sentence, as it did when the user dragged a
  // story to Rejected on 29 December 2026. J and K go on from where it stood.
  async act(what: Act, id: string) {
    const before = this.now;
    const row = rowOf(before, id);
    if (!before || !row || (this.readOnly && !(UNSENT.includes(what) && unsent(row)))) return;
    // Done moves the story open up its list, so J and K go on from
    // where it stood, see stepTo.
    if (what === "accept" && this.open === id) {
      const rows = stepped(before, this.tab, this.query).map((r) => r.id);
      if (rows.includes(id)) this.stood = { id, rows };
    }
    try {
      await this.saves.settled();
      const t = await (what === "up" || what === "down" ? api.move(id, what === "up" ? -1 : 1) : api[what](id));
      const from = groupOf(before, id);
      // One dropped is in Rejected already, so X on it changes no list, and
      // takes its row from under Queued all the same.
      const was = (now: Today) => dropped(now, this.tab, this.query).some((r) => r.id === id);
      if (from && (from !== groupOf(t, id) || (was(before) && !was(t))) && this.open === id) {
        if (this.dictated()) this.stood = { id, rows: stepped(before, this.tab, this.query).map((r) => r.id) };
        else this.show(after(before, t, id, this.tab));
      }
      this.take(t);
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // dictated says the note of the story open is dictated into, or its last
  // words are being written down, as the pane knows, see Today.svelte.
  dictated: () => boolean = () => false;

  // fresh is a story of Tim's own just added, whose pane puts the
  // keyboard in its note as it opens.
  fresh = $state<string | null>(null);

  // What Tim was at as he pressed New story, for the story id it added
  // and only until that story is left, see close.
  private cameFrom: { id: string; open: string | null; last: string | null; previewing: boolean } | null = null;
  // unwritten says the New story id, the latest added, has no words,
  // none that could not be saved either. Its row is called by the first
  // line of its note at every key.
  unwritten(id: string): boolean {
    return this.cameFrom?.id === id && !rowOf(this.now, id)?.headline && !this.saves.places.some((p) => p.story === id);
  }
  private backTo(at: NonNullable<TodayState["cameFrom"]>) {
    this.cameFrom = null;
    if (at.open && rowOf(this.now, at.open)) this.choose(at.open);
    else {
      this.shut();
      this.last = at.last;
    }
    this.previewing = at.previewing;
    this.leaving = false;
  }

  // add adds a story of Tim's own to the list group, Brief or Queued,
  // and opens it with the keyboard in its note, as New story under the
  // list and C do, which Tim asked for on 13 December 2026.
  async add(group: Group) {
    if (this.readOnly || group === "left out") return;
    (document.activeElement as HTMLElement | null)?.blur?.();
    try {
      await this.saves.settled();
      const id = await api.addStory(group);
      this.take(await api.today());
      // Read only now, since another story can be clicked meanwhile.
      // Pressed again over one with nothing written, it was at what that
      // one was at.
      const at = this.open && this.unwritten(this.open) ? this.cameFrom! : { open: this.open, last: this.last, previewing: this.previewing };
      this.tab = group;
      this.fresh = id;
      this.show(id);
      this.cameFrom = { open: at.open, last: at.last, previewing: at.previewing, id };
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // setMain chooses the item a story's headline links to.
  async setMain(id: string, item: string) {
    if (this.readOnly) return;
    try {
      await this.saves.settled();
      this.take(await api.setMain(id, item));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // fixLink gives the main source of story id the link Tim typed, or
  // adds it as the main source when it is on another site, see
  // review.FixLink. What went wrong is said at the field it was typed
  // in, as a field typed wrong is, so it comes back rather than as a
  // toast: "" when the link is saved.
  async fixLink(id: string, link: string): Promise<string> {
    if (this.readOnly) return "";
    try {
      await this.saves.settled();
      this.take(await api.fixLink(id, link));
      return "";
    } catch (e) {
      return errorText(e);
    }
  }

  // taking is the tab a source held on the pane is over, which shows it
  // would take it, as it does for a story, see Story.svelte.
  taking = $state<Group | null>(null);

  // split takes a source out of a story into a story of its own, in the
  // list to, or for "" on top of Rejected with nothing decided of it.
  async split(id: string, item: string, to: Group | "" = "") {
    if (this.readOnly) return;
    try {
      await this.saves.settled();
      this.take(await api.split(id, item, to));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // merge puts the story gone into the story keep, which takes its
  // sources and note and stands in the better list of the two.
  async merge(keep: string, gone: string) {
    // Not readOnly: a brief that went out still merges the stories it did
    // not send, see merges.
    const t = this.now;
    if (!merges(t, rowOf(t, keep)) || !merges(t, rowOf(t, gone))) return;
    try {
      await this.saves.settled();
      this.take(await api.merge(keep, gone));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // connect makes the story id one running story with a story of another
  // day, and disconnect takes that one out of it, on every day. Neither
  // changes a brief, so both work on one that went out and on an earlier
  // one. They say whether it was kept.
  connect(id: string, brief: string, other: string) {
    return this.running(() => api.connect(id, brief, other));
  }
  disconnect(id: string, brief: string, other: string) {
    return this.running(() => api.disconnect(id, brief, other));
  }
  private async running(act: () => Promise<Today>): Promise<boolean> {
    try {
      await this.saves.settled();
      this.take(await act());
      return true;
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      return false;
    }
  }

  // place puts a story before another of its list, or last for "",
  // where a drag let go of it, in the brief or Queued. Rejected takes no
  // drag within it.
  async place(id: string, before: string) {
    if (this.readOnly) return;
    try {
      await this.saves.settled();
      this.take(await api.place(id, before));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // noted keeps the note of story id of brief as it was saved in the
  // story the pane shows. A Today told after a note says nothing new of
  // the story, see storyKey, so the story is not read again for it, and
  // the note the pane was given would otherwise stay as before it was
  // typed, and Cmd+Z bringing that note back would change nothing there. The
  // read of the story under way may have been answered before the note
  // was saved, so its note is not taken, issue 502.
  noted(brief: string, id: string, text: string) {
    if (this.now?.brief !== brief) return;
    if (this.story?.id === id) this.story.note = text;
    if (this.open === id) this.kept = { text, until: this.storyAsked };
  }

  // undo takes back the last act, and redo does the last one undone
  // again.
  async step(how: "undo" | "redo") {
    // The Go side says what Cmd+Z reaches: on a brief that went out, only
    // what was done after Publish, see review.Today's Undo, and on every
    // brief two stories connected or taken apart, whenever that was.
    if (!this.now?.[how]) return;
    try {
      await this.saves.settled();
      this.take(await (how === "undo" ? api.undoAct() : api.redoAct()));
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // pick puts a draft of a story into the brief, -1 for Tim's own
  // wording on the card at. Every card keeps his words whichever is
  // picked. Words of the story that could not be saved keep their card
  // picked, since saving them later would pick it again. It says whether
  // the draft was picked.
  async pick(id: string, n: number, at = n): Promise<boolean> {
    if (this.readOnly || (await this.unsaved("no other draft was picked", id))) return false;
    try {
      this.take(await api.pickDraft(id, n, at));
      return true;
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
      return false;
    }
  }

  // redraft asks the model for new drafts of a story, as asked, which
  // takes the model's time. Its Write says so meanwhile. The story
  // moves up its list among those worked on the moment Write is pressed,
  // told by the Go side before the drafts land, so the list as it stood
  // is kept from the press: J and K go on from its place, see stepTo.
  // With polish it polishes the card picked instead, on the same button
  // and rule, see api.polish.
  async redraft(id: string, asked: string, polish = false) {
    if (this.redrafting.includes(id) || this.readOnly || setup.refuses("today")) return;
    this.redrafting = [...this.redrafting, id];
    this.cuts(id, false);
    const rows = stepped(this.now, this.tab, this.query).map((r) => r.id);
    if (this.open === id && rows.includes(id)) this.stood = { id, rows };
    try {
      if (await this.unsaved(polish ? "nothing was polished" : "nothing was written", id)) return this.cuts(id, true);
      // Its note as it was saved, with the words that were still being
      // written down as Write was pressed.
      const note = this.story?.id === id ? this.story.note : asked;
      this.take(polish ? await api.polish(id) : await api.redraft(id, note));
    } catch (e) {
      this.cuts(id, true);
      toasts.say("today", errorText(e), { report: true });
    } finally {
      this.redrafting = this.redrafting.filter((r) => r !== id);
      this.stopping = this.stopping.filter((r) => r !== id);
      const done = { ...this.drafted };
      delete done[id];
      this.drafted = done;
    }
  }

  // seen puts away the marks of what the polish on card c of story id
  // changed, once Tim changes the card or leaves the story, and before is
  // what the card read before that polish while they show, or null.
  seen(id: string, c: DraftCard | undefined) {
    if (c && this.before(id, c)) this.away = [...this.away, polishOf(id, c)];
  }
  before(id: string, c: DraftCard): DraftCard["was"] {
    return c.was && !this.away.includes(polishOf(id, c)) ? c.was : null;
  }

  // draftDone is how far the Write of story has come, -1, the rule's
  // waiting strokes, until the model first answers.
  draftDone(story: string): number {
    return this.drafted[story] ?? -1;
  }

  // research reads pages beyond a story's items and drafts it from what
  // it found, minutes of the model's time. Its Research says so
  // meanwhile, and the story moves up its list at the press, as with
  // redraft. The note is read while it runs, so it waits only for
  // the note to be saved, and starts nothing on one that could not be.
  async research(id: string) {
    if (this.researching.includes(id) || this.redrafting.includes(id) || this.readOnly || setup.refuses("today")) return;
    const place = placeAtPress(this.researching, id, this.room);
    if (place > 0) this.heardOf = { ...this.heardOf, places: { ...this.heardOf.places, [id]: place } };
    this.pressed = [...this.pressed, id];
    this.cuts(id, false);
    const rows = stepped(this.now, this.tab, this.query).map((r) => r.id);
    if (this.open === id && rows.includes(id)) this.stood = { id, rows };
    try {
      if (await this.unsaved("nothing was researched", id)) return this.cuts(id, true);
      this.take(await api.research(id));
    } catch (e) {
      this.cuts(id, true);
      toasts.say("today", errorText(e), { report: true });
    } finally {
      this.pressed = this.pressed.filter((r) => r !== id);
      this.over = this.over.filter((r) => r !== id);
      this.stopping = this.stopping.filter((r) => r !== id);
      const done = { ...this.heardOf.done };
      const places = { ...this.heardOf.places };
      delete done[id];
      delete places[id];
      const drafting = this.heardOf.drafting?.filter((s) => s !== id);
      const live = { ...this.heardOf.live };
      delete live[id];
      this.heardOf = { ...this.heardOf, done, places, drafting, live };
    }
  }

  // asking is the work the box over the workspace asks about stopping,
  // until it is answered or the work has ended, see StopWork.svelte.
  asking = $state<{ id: string; work: "research" | "draft" } | null>(null);
  askStop(id: string, work: "research" | "draft") {
    if (!this.stopping.includes(id)) this.asking = { id, work };
  }

  // pressResearch is Research pressed on a story, on its pane, by its key
  // or on its mark in a list: it starts the research, and pressed again
  // stops it. Waiting its turn, nothing is done yet that a stop would
  // lose, so it leaves the line at once, as Tim asked on 17 December
  // 2026. Only research at work asks first.
  pressResearch(id: string) {
    if (this.redrafting.includes(id)) return;
    if (!this.researching.includes(id)) void this.research(id);
    else if (this.placeOf(id) > 0) void this.stop(id);
    else this.askStop(id, "research");
  }

  // heard keeps what the window heard of a research, and says why one
  // that started by itself failed, as Research says it for a press.
  heard(r: Researching) {
    if (r.room) this.room = r.room;
    this.heardOf = heardResearch(this.heardOf, this.pressed, r);
    if (r.done && this.pressed.includes(r.story)) this.over = [...this.over, r.story];
    if (r.done && !this.pressed.includes(r.story)) this.stopping = this.stopping.filter((s) => s !== r.story);
    if (!r.done && !this.stopping.includes(r.story)) this.cuts(r.story, false);
    else if (r.error) this.cuts(r.story, true);
    if (r.done && r.error) toasts.say("today", r.error, { report: true });
  }

  // stop stops the Research or the Write running on a story at once, as
  // Tim asked on 16 December 2026, once he answered Stop. Its button says
  // Stopping from the click until the work has ended and the press that
  // started it answers, with Today as it is and no toast.
  async stop(id: string) {
    if (this.stopping.includes(id)) return;
    this.stopping = [...this.stopping, id];
    this.cuts(id, true);
    try {
      await api.stopStory(id);
    } catch (e) {
      this.cuts(id, false);
      this.stopping = this.stopping.filter((s) => s !== id);
      toasts.say("today", errorText(e), { report: true });
    }
  }

  // researchDone is how far the research of story has come, -1 while it
  // waits its turn behind another.
  researchDone(story: string): number {
    return this.heardOf.done[story] ?? -1;
  }

  // placeOf is where the research of story waits in the line, 1 for the
  // next, 0 when it does not wait.
  placeOf(story: string): number {
    return this.heardOf.places?.[story] ?? 0;
  }

  // leavesLine says the research of story was stopped before its turn
  // came and is on its way out of the line. Nothing ran, so its mark goes
  // back to rest with no ring running on the way.
  leavesLine(story: string): boolean {
    return this.stopping.includes(story) && this.researching.includes(story) && this.researchDone(story) < 0;
  }

  // researchDrafts says the research of story ended and its drafts are
  // written, so Research says Writing over the same rule.
  researchDrafts(story: string): boolean {
    return !!this.heardOf.drafting?.includes(story);
  }

  // liveRun is the run of research going on story, as the Go side last
  // told it, for the line at the foot of its pane.
  liveRun(story: string): Live | undefined {
    return this.heardOf.live?.[story];
  }
}

export const today = new TodayState();
