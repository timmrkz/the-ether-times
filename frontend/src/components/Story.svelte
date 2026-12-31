<script lang="ts">
  import { onDestroy, onMount, untrack } from "svelte";
  import { fromAction } from "svelte/attachments";
  import { api, errorText, type StoryRow } from "../lib/api";
  import { findingWords, paneChecks, wentWords } from "../lib/brief";
  import { today } from "../lib/today.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { busyIn, firstLine, inLine, rowOf, sourceNames, takesDone, unsent, workOn, type Group } from "../lib/today";
  import { Drag, tabAt, type Hand } from "../lib/drag.svelte";
  import { onePress } from "../lib/press";
  import { toasts } from "../lib/toast.svelte";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import Drafts from "./Drafts.svelte";
  import Failed from "./Failed.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Note from "./Note.svelte";
  import ResearchLine from "./ResearchLine.svelte";
  import Rule from "./Rule.svelte";
  import Held from "./Held.svelte";
  import Split from "./Split.svelte";
  import type { Where } from "../lib/saves.svelte";
  import { shows } from "../lib/shows";

  // The story chosen on Today, in the pane beside the list, see the
  // spec's Story and the mockup's story pane. Its head is level with the
  // bar over the list: Queue, Reject, Research, Write and Done on the left, in the
  // order Tim gave on the mockups of 11 and 14 December 2026, and the
  // cross on the right. Queue keeps the story for the next brief.
  // No line of what the model made of the story stands beside them, how
  // many editors picked it or that it is not about Ethereum: Tim found
  // those judgements of no use and mostly wrong, and had them taken out
  // on 14 December 2026. Queue, Reject and Done stay pressed
  // for a story Tim decided, and pressed again leave it in Rejected, by
  // its score, or in the brief for Done.
  // Under the head the sources as pills, each a link, the first filled:
  // the main one, which the headline links to, in the email too, and
  // another is made the main one by dragging it to the front, as Tim
  // picked on 15 December 2026. They stand in one row, never two: the
  // main one stays at its start, always there to drop on, and the rest
  // scroll sideways in the room it leaves, as Tim chose on 15 December
  // 2026, since a second row lay under the cards. Then the drafts as cards, or for a story
  // with none its headline, which links to its main source, over the
  // cards waiting for its drafts, the note with Dictate in its corner,
  // which Write takes as what to change, and what was done with the
  // story before. What the judge said
  // of a story is not shown: it is the model's reason for a score, and
  // the user read it as a blurb, 10 December 2026.
  //
  // Everything here shows what a story, an item or a note says, so the
  // pane is data-private and the log names its controls by their labels
  // alone, see docs/LOGGING.md.
  let { id: given }: { id: string } = $props();
  // The pane is made again for each story, see Today, so the story is
  // the one it was made for. Read once: as the pane goes, the prop
  // already names the next story, and what is left of this note must
  // not be saved there.
  const id = untrack(() => given);
  // The brief the story is on, which its note is kept and logged on
  // though H or L show another brief before the pane goes, issue #77.
  const brief = untrack(() => today.now?.brief ?? "");

  // The row keeps what it last said once the story has left the list, a
  // story of Tim's own removed, while the pane stands until the next story
  // has come, see today.shown, so its head and its note do not change
  // for the moment it gives way.
  let kept: StoryRow | undefined;
  const row = $derived.by(() => (kept = rowOf(today.now, id) ?? kept));
  const story = $derived(today.story?.id === id ? today.story : null);
  const inBrief = $derived(row?.group === "brief");
  const cards = $derived(story?.cards ?? []);
  // Write is a split button on every story, as Tim asked on 21
  // December 2026: with his own wording picked it shows Polish first, as
  // he chose on 20 December 2026, on any other card Write, and its icon
  // turns it over to the other, see Split.svelte and stories.Polish.
  // Turned over, it stays so for the story while the app runs, as long as
  // the card picked is of the same kind: his own wording picked again
  // shows Polish first again.
  const polishes = $derived(!!story?.polishes);
  let aims = $state<Record<string, string>>({});
  const aim = $derived(aims[`${id}:${polishes}`] ?? (polishes ? "polish" : "draft"));
  const polishing = $derived(aim === "polish");
  $effect(() => shows("Write", `turned to ${polishing ? "Polish" : "Write"}`));
  const draftAims = [
    { value: "draft", label: "Write", icon: "draft" },
    { value: "polish", label: "Polish", icon: "polish" },
  ];
  const redrafting = $derived(today.redrafting.includes(id));
  const researching = $derived(today.researching.includes(id));
  // Tim stopped its Research or Write, which has not ended yet.
  const stopping = $derived(today.stopping.includes(id));
  // Where its research waits in the line, 1 for the next, 0 when it
  // does not wait, and whether its research ended and drafts now.
  const place = $derived(researching ? today.placeOf(id) : 0);
  const researchDrafts = $derived(researching && today.researchDrafts(id));
  // Drafted now, asked for, after its research or by the work after a
  // collection, as the row's mark says it, so the cards waiting say
  // Writing with it.
  const doing = $derived(row ? workOn(today.now, row, today.redrafting, collecting.now, busyIn(collecting.now), today.researching) : "");
  const working = $derived(researchDrafts || doing === "Writing");
  // What Research says: its place while it waits its turn, then
  // Researching to the end of its turn, its drafts too, one rule, as Tim
  // asked on 17 December 2026: the line at the foot of the pane says the
  // step at work, Writing among them.
  const researchWord = $derived(!researching ? "Research" : stopping ? "Stopping" : place ? inLine(place) : "Researching");
  const draftWord = $derived(redrafting ? (stopping ? "Stopping" : polishing ? "Polishing" : "Writing") : polishing ? "Polish" : "Write");
  // The two go back to what a press does next once their rule has ended, see
  // lib/buttonwork.svelte.ts. Waiting in line nothing runs yet.
  const researched = new ButtonWork(() => ({
    busy: researching && !place,
    fraction: today.researchDone(id),
    cut: today.cut.includes(id),
    face: { word: researchWord, place },
  }));
  const drafted = new ButtonWork(() => ({ busy: redrafting, fraction: today.draftDone(id), cut: today.cut.includes(id), face: { word: draftWord, aim } }));
  // A brief that went out stays on Today, read only, as Tim chose on 11
  // December 2026, and so does an earlier one chosen by the arrows or the calendar.
  // Its pane is the one the story had before it was sent, every draft, the
  // note and what research did, as he asked on 27 December, with its buttons
  // grey and its words out of reach, but Queue and Reject on a story the
  // newest brief did not send, see unsent, and connecting it with a story of
  // another day, which changes no brief.
  const readOnly = $derived(today.readOnly);

  // The posts and pages the story was built from, each named by its
  // source, and by its author too where one source gave two. The first
  // is the one the headline links to, in the email too. A click opens it
  // in the browser, read by the Go side from the brief, never from here,
  // see OpenItem.
  // While the note of a story of Tim's own is typed into, the row of them
  // neither comes nor goes, since the note stands under it and would move
  // under the hand. What the row says follows.
  const read = $derived(sourceNames(story?.items ?? []));
  let stood = $state.raw<ReturnType<typeof sourceNames> | null>(null);
  const items = $derived(stood && (stood.length === 0) !== (read.length === 0) ? stood : read);
  function openItem(n: number) {
    // An item of a brief older than 60 days has no page any more, see
    // store.Forget, so a click on it asks for nothing.
    if (story && !story.items[n]?.url) return;
    api.openItem(id, n).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }

  // A source dragged to the front of the pills becomes the main one. The
  // pill stays in its place, faded, while a copy of it follows the hand,
  // and the front opens a place for it while the hand is over the main
  // pill, or before it. A press let go of on the pill without a drag
  // opens the source, see lib/drag.svelte.ts.
  // Home on a pill makes it the main one from the keyboard. A pill
  // dragged out of the line, as a tab is dragged out of a window on the
  // Mac, or Delete on it, takes that source out of the story into a story
  // of its own, as Tim asked on 15 December 2026: grouping joins
  // generously, and he splits what it joined wrong. Let go over a tab it
  // goes to that list, as a story does, and over none to the top of
  // Rejected. Cmd+Z puts it back. The main pill goes the same way, and the next
  // source leads. Over the tabs, beside the line, a source meant for
  // Rejected became the main one, and the main one could not be dragged at
  // all, which the user called a complete disaster on 29 December 2026. The
  // copy that follows the hand says New story while letting go would split
  // it, and its name alone over a tab, which lights up. A brief read only and
  // a story of Tim's own, whose sources are the links of its note, take no
  // drag.
  const sorts = $derived(items.length > 1 && !readOnly && !row?.own);
  // A story dragged from the list onto the pane merges into this one,
  // the counterpart of a source dragged out, see Today. Not on a brief
  // read only, and not into a story of Tim's own, whose sources are the
  // links of its note, so the info mark says so only where it can.
  const merges = $derived(!readOnly && !row?.own);
  let line = $state<HTMLElement>();
  // What scrolls under the head, whose place the way back keeps, see
  // TodayState's left.
  let body = $state<HTMLElement>();
  onMount(() => {
    if (body && today.returned?.story === id) body.scrollTop = today.returned.pane;
    today.returned = null;
  });
  type Pill = { n: number; front: boolean; out: boolean; over: Group | null };
  const pillDrag = new Drag<Pill>({
    lifts: () => sorts,
    follow: pillMove,
    drop: ({ n, front, out, over }) => (letGoOf(), front ? makeMain(n) : out ? void splitOff(n, over ?? "") : undefined),
    off: letGoOf,
    click: ({ n, el }, e) => el.contains(e.target as Node) && !(e.target as Element).closest(".tools") && openItem(n),
  });
  const held = $derived(pillDrag.held);
  let first = $state<HTMLElement>();
  function pillMove(held: Pill & Hand, e: PointerEvent) {
    held.over = today.taking = tabAt(e.clientX, e.clientY);
    const main = first?.getBoundingClientRect();
    const beside = !!body && e.clientX < body.getBoundingClientRect().left;
    held.front =
      held.n > 0 && !held.over && !beside && !!main && e.clientX < main.right && e.clientY > main.top - main.height && e.clientY < main.bottom + main.height;
    // Out of the line: beside the pane, or further from it than two pills
    // are high.
    const room = line?.getBoundingClientRect();
    const far = !!room && (e.clientY > room.bottom + 2 * held.height || e.clientY < room.top - 2 * held.height);
    held.out = !held.front && (!!held.over || beside || far);
  }
  function letGoOf() {
    today.taking = null;
  }
  onDestroy(letGoOf);
  function splitOff(n: number, to: Group | "" = "") {
    const item = story?.items[n]?.id;
    return item && sorts ? today.split(id, item, to) : Promise.resolve();
  }
  // Delete on a pill splits it off and leaves the keyboard on the pills:
  // on the one that takes its place, which is the same button, since the
  // pills are kept by their place, or on the one before when it was the
  // last.
  function deletePill(n: number) {
    const pills = line?.querySelectorAll<HTMLElement>(".pill");
    if (pills && n === pills.length - 1) pills[n - 1]?.focus();
    void splitOff(n);
  }
  // A wheel that only turns up and down scrolls the row sideways while
  // the pointer is on it, as the tabs of a browser do, so a mouse reaches
  // the last pill too. A trackpad's sideways swipe scrolls it by itself.
  function sideways(e: WheelEvent) {
    const row = e.currentTarget as HTMLElement;
    if (e.deltaX !== 0 || e.deltaY === 0 || row.scrollWidth <= row.clientWidth) return;
    e.preventDefault();
    row.scrollLeft += e.deltaY;
  }
  // A pill the keyboard takes is scrolled into view. One a press takes
  // stays where it is, under the hand that may be about to drag it.
  function reveal(e: FocusEvent) {
    const pill = e.currentTarget as HTMLElement;
    if (pill.matches(":focus-visible")) pill.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
  function makeMain(n: number) {
    const item = story?.items[n]?.id;
    if (item && n > 0 && sorts) void today.setMain(id, item);
  }

  // The main source's link is fixed by hand, as Tim chose on 16 December
  // 2026, issue #119: the pencil on the main pill, laid over the end of
  // its name with the info mark while the pointer is on it, or Cmd+K,
  // turns the row into a field with the link in it, selected. Return
  // saves it as typed, and Escape, or a click away, leaves it as it was.
  // Whatever link is given takes the place of the main source's link,
  // and the source keeps its place, see review.FixLink. Cmd+Z takes it back.
  // Only the main source is fixed: another is made the main one first.
  // Adding a source of his own Tim left for later. What
  // is no link is said at the field, in red, and nothing is saved.
  const fixes = $derived(merges && !!story?.items[0]?.url);
  let fixing = $state(false);
  let typed = $state("");
  let wrong = $state("");
  let saving = false;
  export function fixLink(): boolean {
    if (!fixes || held) return false;
    typed = story?.items[0]?.url ?? "";
    wrong = "";
    fixing = true;
    return true;
  }
  // The field takes the keyboard as it comes, its link selected, so a
  // link pasted takes its place at once.
  function grab(field: HTMLInputElement) {
    field.focus();
    field.select();
  }
  async function saveLink() {
    if (saving) return;
    const link = typed.trim();
    if (link === "" || link === story?.items[0]?.url) return void (fixing = false);
    saving = true;
    const err = await today.fixLink(id, link);
    saving = false;
    if (err) wrong = err.charAt(0).toUpperCase() + err.slice(1);
    else fixing = false;
  }
  function linkKey(e: KeyboardEvent) {
    if (e.key !== "Enter" || e.isComposing) return;
    e.preventDefault();
    void saveLink();
  }

  // The note on the story, logged once the field is left, see
  // review.NoteDone, and the acts wait for it, see today.saves.
  let note = $state<Note>();
  const where: Where = { brief, story: id, field: "note" };
  const lost = $derived(today.saves.lost(where) as string | null);
  // A story of Tim's own that Write has not worded yet is called by the
  // first line of its note, and its sources are the links there, so its
  // row follows every key and its pills every time the note is kept. The
  // links are asked for only once it is left, see checking on the Go side.
  const own = $derived(!!row?.own);
  const namedByNote = $derived(own && !row?.drafted);
  const sendNote = async (text: string) => {
    await api.note(brief, id, text);
    today.noted(brief, id, text);
    if (own) today.again(id);
  };
  const keepNote = (text: string | Promise<string>) =>
    typeof text === "string" ? today.saves.keep(where, text, () => sendNote(text)) : today.saves.comes(where, text, sendNote);
  // Opened again before the last words said into the note are written
  // down, it stands as it was kept and takes no others until they are in.
  const coming = $derived(today.saves.coming(where));
  function noteTyped(text: string) {
    if (own) stood ??= items;
    if (namedByNote) today.typing(id, { headline: firstLine(text) });
  }
  function noteDone() {
    const kept = today.saves.done(where, () => today.logged(id, () => api.noteDone(brief, id)));
    if (own) void kept.then(() => today.again(id)).then(() => (stood = null));
    return kept;
  }

  // N on Today puts the keyboard in the note.
  export function focusNote() {
    note?.focus();
  }

  // talking says the note is dictated into, or its last words are being
  // written down, and would be lost with the pane.
  export function talking(): boolean {
    return note?.talking() ?? false;
  }

  // Write asks the model for new drafts, with the note as what to
  // change, as W does, see the spec's Redraft.
  let drafts = $state<Drafts>();
  // Pressed again while it drafts, it asks whether to stop, as Tim asked
  // on 16 December 2026. While the button still says the work that just
  // ended, a press of it or its key does nothing, and so for Research.
  export function redraft() {
    if (!row || empty || researching || drafted.finishing) return;
    if (redrafting) return today.askStop(id, "draft");
    void today.redraft(id, polishing ? "" : (note?.words() ?? ""), polishing);
  }
  // Research reads further than the story's items, the questions the
  // note asks first, then drafts the story from what it found, as R does.
  // Pressed again it stops, see pressResearch, as a press on the story's
  // mark in a list does.
  export function research() {
    if (row && !empty && !researched.finishing) today.pressResearch(id);
  }
  // edit puts the keyboard in the picked draft, as E does.
  export function edit() {
    drafts?.edit();
  }
  // pickAt puts the draft of number n into the brief, as the number key
  // does.
  export function pickAt(n: number) {
    drafts?.pickAt(n);
  }

  // A story of Tim's own opens with the keyboard in its note, once, as
  // it is added. Left as it came, with nothing in its note and no draft,
  // it is taken back once the pane goes, see review.Leave: after the
  // note has its last word saved, which the note does as it goes.
  // A story of Tim's own with nothing in its note has nothing to draft
  // from yet, so Write waits for its first words.
  let blank = $state(true);
  const empty = $derived(own && blank);
  // Escape in the note of a New story with nothing written goes straight
  // back to what Tim was at, see today.close.
  function putAway(): boolean {
    if (!today.unwritten(id)) return false;
    today.close();
    return true;
  }
  const checks = $derived(paneChecks(story?.checks ?? [], own));
  $effect(() => {
    if (today.fresh === id && story) {
      today.fresh = null;
      note?.focus();
    }
  });
  onMount(() => () => {
    if (!untrack(() => own)) return;
    queueMicrotask(() => today.leftAsItCame(brief, id));
  });
</script>

<div class={["head", { visited: today.left.length > 0 }]}>
  {#if today.left.length > 0}
    <!-- The way back from a story of an earlier brief, opened from what
         research did, as Tim chose on 27 December 2026. Escape and T do
         the same. -->
    <button class="back" data-log="Back" onclick={() => today.back()}><Icon name="back-list" size={14} /><span class="word">Back</span></button>
    {#if today.now?.went}<span class="went">{wentWords(today.now.step, today.now.sent_at, new Date())}</span>{/if}
  {/if}
  {#if row}
    {const settled = $derived(readOnly && !unsent(row))}
    <button
      class={{ on: row.queued }}
      disabled={settled}
      data-log="Queue"
      aria-pressed={row.queued}
      onclick={() => today.act(row.queued ? "reopen" : "queue", id)}><Icon name="queue" /><span class="word">Queue</span></button
    >
    {#if own}
      <!-- A story of Tim's own is removed, not rejected: it is no verdict
           on what the app found, as he asked on 13 December 2026. -->
      <button data-log="Remove" disabled={settled} onclick={() => today.act("remove", id)}><Icon name="trash" /><span class="word">Remove</span></button>
    {:else}
      <button
        class={{ on: row.rejected }}
        disabled={settled}
        data-log="Reject"
        aria-pressed={row.rejected}
        onclick={() => today.act(row.rejected ? "reopen" : "reject", id)}><Icon name="reject" /><span class="word">Reject</span></button
      >
    {/if}
  {/if}
  {#if row}
    <!-- Each, pressed again while its work runs, asks whether to stop it,
         and says Stopping from the answer until the work has ended. The
         second click of a double click is no press again, see
         lib/press.ts. -->
    <!-- In a pane too narrow for words, Research in line shows its
         place in place of its icon, as Tim asked on 17 December 2026. -->
    <Held on={!readOnly && !researching}>
      {#snippet children(held)}
        {const face = $derived(researched.face)}
        <button data-log={face.word} disabled={held || readOnly || redrafting || stopping || empty} onclick={onePress(research)}
          >{#if face.place}<span class={["place num", { two: face.place > 9 }]} aria-hidden="true">{face.place}</span>{:else}<Icon name="research" />{/if}<span
            class="word">{face.word}</span
          ><Rule {...researched.rule} /></button
        >
      {/snippet}
    </Held>
    <Held on={!readOnly && !redrafting}>
      {#snippet children(held)}
        <Split
          options={draftAims}
          value={drafted.face.aim}
          onpick={(v) => (aims = { ...aims, [`${id}:${polishes}`]: v })}
          disabled={held || readOnly || redrafting || researching || stopping || empty || drafted.finishing}
          rule={drafted.rule}
        >
          <button data-log={drafted.face.word} disabled={held || readOnly || researching || stopping || empty} onclick={onePress(redraft)}
            ><span class="word">{drafted.face.word}</span></button
          >
        </Split>
      {/snippet}
    </Held>
    <!-- Done, which with its key is the one way to mark a story done,
         waits while the story is researched or drafted, as Tim asked on
         23 December 2026. A Done put on before is still taken off. -->
    <button
      class={["done", { on: row.accepted }]}
      data-log="Done"
      data-kind={row.kind}
      aria-pressed={row.accepted}
      disabled={readOnly || (!row.accepted && !takesDone(doing))}
      onclick={() => today.act(row.accepted ? "undone" : "accept", id)}><Icon name="check" size={14} /><span class="word">Done</span></button
    >
  {/if}
  <button class="quiet close" aria-label="Close" onclick={() => today.close()}>
    <Icon name="close" />
  </button>
</div>
<div class="body" bind:this={body}>
  {#if items.length > 0}
    <p class="sources" aria-label="Sources" bind:this={line}>
      {#if fixing}
        <!-- The row is the field while the link is fixed, as wide as the
             row and shaped like a pill. -->
        <span class={["fix", { wrong: !!wrong }]}>
          <input
            class="selectable"
            type="url"
            aria-label="Link of the main source"
            aria-invalid={!!wrong}
            spellcheck="false"
            autocomplete="off"
            bind:value={typed}
            {@attach fromAction(grab)}
            oninput={() => (wrong = "")}
            onkeydown={linkKey}
            onblur={() => !saving && (fixing = false)}
          />
          {#if wrong}<span class="said" role="alert">{wrong}</span>{/if}
        </span>
      {:else}
        {#if held?.moved && held.front}
          <span class="room" style:--held-w="{held.width}px"></span>
        {/if}
        <!-- The main source, with its pencil and the mark that explains
             the row laid over the end of its name while the pointer is
             on it: nothing moves, and no room is kept for them. -->
        <!-- Held anywhere, under the pencil and the info mark too, which lie
             over most of a short name. -->
        <span class="lead asks" role="presentation" onpointerdown={(e) => pillDrag.start(e, { n: 0, front: false, out: false, over: null })}>
          <button
            class={["pill main", { giving: held?.moved && held.front, held: held?.moved && held.n === 0 }]}
            data-log="Source 1"
            data-item={story?.items[0]?.id}
            bind:this={first}
            onkeydown={(e) => {
              if (e.key === "Delete" || e.key === "Backspace") (e.preventDefault(), e.stopPropagation(), deletePill(0));
            }}
            onclick={(e) => e.detail === 0 && openItem(0)}
            >{items[0].name}{#if items[0].nth}<span class="nth">{items[0].nth}</span>{/if}</button
          >
          {#if merges && !held?.moved}
            <span class="tools ask">
              {#if fixes}
                <button class="tool" aria-label="Fix the link" onclick={fixLink}><Icon name="edit" size={13} /></button>
              {/if}
              <Info label="About the sources" side="left"
                >The filled source is the one the headline links to, in the email too. The pencil, or Cmd+K, fixes its
                link.{#if sorts}
                  Drag another to the front, or press Home on it, to make it the main one. Drag any of them onto Brief, Queued or
                  Rejected to take it out of this story and into that list. Dropped elsewhere, or with Delete, it goes to the
                  top of Rejected, and what was drafted from it goes with it.{/if} Drag a story from the list onto this one to merge it in.</Info
              >
            </span>
          {/if}
        </span>
        {#if items.length > 1}
          <!-- The rest scroll sideways in the room the main one leaves,
               and fade at either edge while there is more. -->
          <span class="rest" onwheel={sideways}>
            {#each items.slice(1) as it (it.n)}
              <button
                class={["pill", { held: held?.moved && held.n === it.n }]}
                data-log="Source {it.n + 1}"
                data-item={story?.items[it.n]?.id}
                onpointerdown={(e) => pillDrag.start(e, { n: it.n, front: false, out: false, over: null })}
                onfocus={reveal}
                onkeydown={(e) => {
                  if (e.key === "Home") (e.preventDefault(), makeMain(it.n));
                  else if (e.key === "Delete" || e.key === "Backspace") (e.preventDefault(), e.stopPropagation(), deletePill(it.n));
                }}
                onclick={(e) => e.detail === 0 && openItem(it.n)}
                >{it.name}{#if it.nth}<span class="nth">{it.nth}</span>{/if}</button
              >
            {/each}
          </span>
        {/if}
      {/if}
    </p>
    {#if held?.moved}
      <!-- The copy of the pill held, which follows the hand. -->
      <span class={["pill lifted", { out: held.out }]} aria-hidden="true" style:transform="translate({held.x - held.dx}px, {held.y - held.dy}px)"
        >{held.out && !held.over ? "New story: " : ""}{items[held.n]?.name}{#if items[held.n]?.nth}<span class="nth">{items[held.n].nth}</span>{/if}</span
      >
    {/if}
  {/if}
  {#if story && cards.length > 0}
    <Drafts bind:this={drafts} {id} {cards} inert={readOnly} />
  {:else}
    <!-- A story of Tim's own has no headline until Write drafts one: its
         note says what it is. -->
    {#if own}{:else if items.length > 0}
      <h2 class="headline">
        <button class="link" data-log="Headline, open the source" onclick={() => openItem(0)}>{story?.headline ?? row?.headline ?? ""}</button>
      </h2>
    {:else}
      <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
    {/if}
    {#if !story && today.storyProblem}
      <Failed head="Could not read the story" why={today.storyProblem} again={() => today.again(id)} report="A story could not be read" />
    {:else if story && !readOnly}
      <Drafts {id} cards={[]} waiting={today.now?.drafts ?? 0} drafting={working} stopping={stopping && (redrafting || researchDrafts)} />
    {/if}
  {/if}
  {#if checks.length > 0 && !readOnly}
    <!-- The checks of a story in the brief that found something wrong,
         where the story is, in red. -->
    <ul class="checks" aria-label="Checks">
      {#each checks as f, i (i)}
        <li>{findingWords(f)}</li>
      {/each}
    </ul>
  {/if}
  {#if readOnly && story}
    <Note value={story.note} placeholder="No note" tall={own} save={async () => {}} done={async () => {}} inLine inert />
  {:else if !readOnly && (story || !today.storyProblem)}
    <Note
      bind:this={note}
      value={story ? (lost ?? story.note) : null}
      waits={coming}
      placeholder={own
        ? "What is the story? Paste, type or say it, with its links: Write drafts it from them"
        : "Note. Say or type why, or what to change, with links to read: Write uses it, and the judge learns from it"}
      tall={own}
      bind:blank
      {putAway}
      typed={noteTyped}
      save={keepNote}
      done={noteDone}
      inLine
      lost={lost !== null}
    />
    {#if story && story.unread.length > 0}
      <!-- The links of the note that Write could not read, under the
           note, where they were written, until the next Write. -->
      <ul class="checks" aria-label="Links not read">
        {#each story.unread as u, i (i)}
          <li>Not read: {u}</li>
        {/each}
      </ul>
    {/if}
  {/if}
  <!-- What research did, at the very foot of the pane, under the note,
       as Tim asked on 17 December 2026: on every story, Tim's own too,
       and on a brief that went out. -->
  {#if story}
    <ResearchLine
      of={story}
      scroller={body}
      now={{ researching, place, drafting: researchDrafts, written: cards.length > 0, live: today.liveRun(id) }}
    />
  {/if}
</div>

<style>
  /* Level with the bar over the list, --head-h with no line at its foot:
     the controls on the left, where the text under them starts, and the
     cross on the right, its stroke over the right edge of the cards
     under it.
     What is under the head starts level with the list's tabs, and the
     cards level with the list's first row. */
  .head {
    position: relative;
    flex: none;
    height: var(--head-h);
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 var(--close-in) 0 var(--edge);
  }

  /* The acts say what they do in their words, and Done has its check
     beside them. In a pane too narrow for the words, each act is its
     icon alone, a square as high as every control, and its words stay
     for the screen reader, as Tim asked on 15 December 2026: a clock
     for Queue, for later, as Mail's Remind Me has it, eject for Reject,
     the bin for Remove and the check for Done. Write keeps its word, since
     its icon stands beside it at every width. The line is where the
     longest words of every act no longer fit, Remove, Researching and
     Polishing with Write's icon at once, with the cross and the room
     round them, about 521 px, so the head never changes while work runs,
     see the walk of Today. No button gives up its width to the others.
     Research held stands in what holds it, Held.svelte, so none is named as
     the child of the head. Write is Split's to draw. */
  .head button:where(:not(:global(.split *))) {
    flex: none;
  }

  .head button:where(:not(:global(.split *))):not(.close) {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }

  .head button:where(:not(:global(.split *))):not(.done, .back, .close) > :global(svg),
  .head button:where(:not(:global(.split *))) > .place {
    display: none;
  }

  /* When the earlier brief went out, beside the way back from it. */
  .went {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
  }

  /* The place in line, in the square of Research, a size smaller for two
     digits so they fit it. */
  .place {
    font-size: var(--size-m);
    font-weight: 500;
    line-height: 1;
  }

  .place.two {
    font-size: var(--size-s);
  }

  @container pane (width < 524px) {
    .head {
      --icons: 1;
    }
  }

  /* Back takes a button's room of its own beside them. */
  @container pane (width < 604px) {
    .visited {
      --icons: 1;
    }
  }

  /* Between the two, the time it went out would be cut to a word or two.
     The day stands over the list. */
  @container pane (604px <= width < 700px) {
    .went {
      display: none;
    }
  }

  @container style(--icons: 1) {
    .head button:where(:not(:global(.split *))):not(.close) {
      width: var(--control-h);
      padding: 0;
    }

    .head button:where(:not(:global(.split *))):not(.done, .close) > :global(svg),
    .head button:where(:not(:global(.split *))) > .place {
      display: block;
    }

    .head button:where(:not(:global(.split *))) .word {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
  }

  /* Done pressed wears the colour of the check on its row, --kind. */
  .done.on,
  .done.on:hover:not(:disabled) {
    border-color: var(--kind);
    background: var(--kind-wash);
  }

  .done.on :global(svg) {
    color: var(--kind);
  }

  .close {
    margin-left: auto;
    width: var(--control-h);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
  }

  .body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    padding: var(--under-head) var(--edge) var(--edge);
  }

  /* The headline in the face of the headlines, see the spec's Type, as
     large as the headlines of the rows and of the drafts, as Tim asked on
     15 December 2026. */
  .headline {
    margin: 0;
    font-family: var(--serif);
    font-size: var(--size-l);
    line-height: 22px;
    font-weight: 700;
  }

  /* The headline that links to its source reads as the headline, in ink,
     and is underlined under the hand like every link. It wraps, as a
     headline does, where a button keeps its words on one line. */
  .headline .link {
    color: inherit;
    text-align: left;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  /* One row as high as a pill, whatever the number of sources, so the
     cards start at the same place under it. */
  .sources {
    flex: none;
    margin: 0;
    height: var(--control-h);
    display: flex;
    align-items: center;
    gap: 6px;
  }

  /* The pills after the main one, in the room it leaves, scrolled
     sideways with no bar. The room reaches 4 px past the row on every
     side, so the focus ring of a pill, 4 px out, is not clipped, and
     gives it back in its margin, so the pills stand where they would.
     While there is more on a side, the row fades out there, as Tim chose
     on 16 December 2026, the same on both, as he asked on 22 December:
     over 16 px, and gone at the line the pills stand to, the edge of the
     cards under them on the right, not 4 px past it. A fade is as long as
     the way left to scroll, up to those 16 px, so it grows out of nothing
     and never comes or goes at once. The scroll itself moves it, see the
     keyframes, so nothing measures the row. A row that fits has no scroll
     and no fade. */
  .rest {
    flex: 0 1 auto;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    margin: -4px -4px -4px -4px;
    padding: 4px;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
    /* Where each side is gone, and with no fade nothing is cut, so the
       focus ring of the first and the last pill shows whole. */
    --cut-start: min(4px, var(--fade-start));
    --cut-end: min(4px, var(--fade-end));
    mask-image: linear-gradient(
      to right,
      transparent var(--cut-start),
      #000 calc(var(--cut-start) + var(--fade-start)),
      #000 calc(100% - var(--cut-end) - var(--fade-end)),
      transparent calc(100% - var(--cut-end))
    );
    /* The scroll keeps the time, whatever length is named. With none, the
       build writes 0s, and WebKit then jumps to the end of each. */
    animation:
      fade-start 1ms linear both,
      fade-end 1ms linear both;
    animation-timeline: scroll(self inline);
    animation-range:
      0px 16px,
      calc(100% - 16px) 100%;
  }

  @property --fade-start {
    syntax: "<length>";
    inherits: false;
    initial-value: 0px;
  }

  @property --fade-end {
    syntax: "<length>";
    inherits: false;
    initial-value: 0px;
  }

  @keyframes fade-start {
    from {
      --fade-start: 0px;
    }
    to {
      --fade-start: 16px;
    }
  }

  @keyframes fade-end {
    from {
      --fade-end: 16px;
    }
    to {
      --fade-end: 0px;
    }
  }

  .rest::-webkit-scrollbar {
    display: none;
  }

  /* A source as a pill, a link to it. The main one, first, is filled
     with ink, as what is chosen is. While another is held over the
     front, the main one lets go of its fill and a place opens before it,
     as wide as the pill held. */
  /* A second source from one site is numbered, the number faint, as
     Finder numbers a copy. */
  .nth {
    margin-left: 4px;
    color: var(--faint);
  }

  .main .nth {
    color: var(--on-ink);
    opacity: 0.6;
  }

  /* The main pill and what is laid over its end while the pointer is on
     it: the pencil and the mark, on the pill's own fill, which runs into
     the name over 12 px, so the end of the name hides under them
     and nothing moves. Their fill follows the pill's, at rest and under
     the pointer. */
  /* Over the rest, whose fade makes it a layer of its own painted after
     the main pill, so the tools of a short name, which reach past the
     pill, lie over the next pill and not under it. */
  .lead {
    --fill: var(--accent);
    flex: none;
    position: relative;
    z-index: 1;
    display: flex;
  }

  .lead:hover {
    --fill: var(--accent-hi);
  }

  /* Over the end of the name, and past the pill's end for a short name,
     so the start of a name always shows: x.com keeps its x. */
  .tools.ask {
    --tools-w: 60px;
    position: absolute;
    top: 0;
    left: max(calc(100% - var(--tools-w)), 26px);
    width: var(--tools-w);
    box-sizing: border-box;
    height: var(--control-h);
    padding: 0 4px 0 12px;
    gap: 2px;
    border-radius: 0 calc(var(--control-h) / 2) calc(var(--control-h) / 2) 0;
    background: linear-gradient(to right, transparent, var(--fill) 12px);
    color: var(--on-ink);
  }

  .tool {
    width: 22px;
    height: 22px;
    padding: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border: none;
    border-radius: 50%;
    background: transparent;
    color: inherit;
    opacity: 0.75;
  }

  .tool:hover:not(:disabled) {
    background: transparent;
    opacity: 1;
  }

  .tools :global(.mark),
  .tools :global(.info:hover .mark) {
    color: inherit;
    opacity: 0.75;
  }

  .tools :global(.mark:hover) {
    opacity: 1;
  }

  /* The row as a field while the main source's link is fixed: a pill
     the whole row wide, framed as a field the keyboard is in. What is
     no link is said in it, at its end, in red, and its edge turns red. */
  .fix {
    flex: 1;
    min-width: 0;
    position: relative;
    display: flex;
  }

  .fix input {
    flex: 1;
    min-width: 0;
    height: var(--control-h);
    box-sizing: border-box;
    padding: 0 var(--control-pad);
    border-radius: calc(var(--control-h) / 2);
    font-size: var(--size-s);
  }

  .fix.wrong input,
  .fix.wrong input:focus-visible {
    border-color: var(--err);
    padding-right: 120px;
  }

  .said {
    position: absolute;
    top: 0;
    right: var(--control-pad);
    height: var(--control-h);
    display: flex;
    align-items: center;
    font-size: var(--size-s);
    font-weight: 500;
    color: var(--err);
    pointer-events: none;
  }

  .pill {
    flex: none;
    padding: 0 var(--control-pad);
    border-radius: calc(var(--control-h) / 2);
    font-size: var(--size-s);
    font-weight: 400;
    touch-action: none;
  }

  .pill.main {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--on-ink);
  }

  .lead:hover .pill.main:not(.giving) {
    background: var(--accent-hi);
    border-color: var(--accent-hi);
  }

  .pill.main.giving {
    background: var(--btn);
    border-color: var(--btn-line);
    color: var(--text);
  }

  .pill.held {
    opacity: var(--dimmed);
  }

  .room {
    width: var(--held-w);
    height: var(--control-h);
    box-sizing: border-box;
    border: var(--line-w) dashed var(--faint);
    border-radius: calc(var(--control-h) / 2);
  }

  /* The copy that follows the hand lies over the app, as a list does. */
  .lifted {
    position: fixed;
    left: 0;
    top: 0;
    z-index: 30;
    height: var(--control-h);
    display: inline-flex;
    align-items: center;
    box-sizing: border-box;
    border: var(--line-w) solid var(--text);
    background: var(--raised);
    box-shadow: var(--float);
    pointer-events: none;
    white-space: nowrap;
  }

  .checks {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--size-s);
    line-height: 17px;
    color: var(--err);
  }
</style>
