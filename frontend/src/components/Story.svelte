<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { api, errorText, type StoryRow } from "../lib/api";
  import { findingWords, paneChecks } from "../lib/brief";
  import { today } from "../lib/today.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { busyIn, inLine, lifted, rowOf, sourceNames, unsent, workOn } from "../lib/today";
  import { onePress } from "../lib/press";
  import { toasts } from "../lib/toast.svelte";
  import Confirm from "./Confirm.svelte";
  import Drafts from "./Drafts.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Note from "./Note.svelte";
  import Pick from "./Pick.svelte";
  import ResearchLine from "./ResearchLine.svelte";
  import Rule from "./Rule.svelte";

  // The story chosen on Today, in the pane beside the list, see the
  // spec's Story and the mockup's story pane. Its head is level with the
  // bar over the list: Queue, Reject, Draft and Done on the left, in the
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
  // which Draft takes as what to change, and what was done with the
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
  // Draft is a split button on every story, as Tim asked on 21
  // December 2026: with his own wording picked it shows Polish first, as
  // he chose on 20 December 2026, on any other card Draft, and its arrow
  // picks the other, see stories.Polish. What the arrow picked holds for
  // the story while the app runs, as the merge button on GitHub keeps
  // it, as long as the card picked is of the same kind: his own wording
  // picked again shows Polish first again.
  const polishes = $derived(!!story?.polishes);
  let aims = $state<Record<string, string>>({});
  const aim = $derived(aims[`${id}:${polishes}`] ?? (polishes ? "polish" : "draft"));
  const polishing = $derived(aim === "polish");
  const draftAims = [
    { value: "polish", label: "Polish", detail: "the card picked, as one piece" },
    { value: "draft", label: "Draft", detail: "new drafts from the research" },
  ];
  const redrafting = $derived(today.redrafting.includes(id));
  const researching = $derived(today.researching.includes(id));
  // Tim stopped its Research or Draft, which has not ended yet.
  const stopping = $derived(today.stopping.includes(id));
  // Where its research waits in the line, 1 for the next, 0 when it
  // does not wait, and whether its research ended and drafts now.
  const place = $derived(researching ? today.placeOf(id) : 0);
  const researchDrafts = $derived(researching && today.researchDrafts(id));
  // Drafted now, asked for, after its research or by the work after a
  // collection, as the row's mark says it, so the cards waiting say
  // Drafting with it.
  const working = $derived(
    researchDrafts || (!!row && workOn(today.now, row, today.redrafting, collecting.now, busyIn(collecting.now)) === "Drafting"),
  );
  // What Research says: its place while it waits its turn, then
  // Researching to the end of its turn, its drafts too, one rule, as Tim
  // asked on 17 December 2026: the line at the foot of the pane says the
  // step at work, Drafting among them.
  const researchWord = $derived(!researching ? "Research" : stopping ? "Stopping" : place ? inLine(place) : "Researching");
  // A brief that went out stays on Today, read only, as Tim chose on 11
  // December 2026, and so does an earlier one chosen by the arrows or the calendar:
  // the pane shows the wording in the brief, the one that went out, and
  // offers no act, no other draft and no note to write, but Queue and
  // Reject on a story the newest brief did not send, see unsent.
  const readOnly = $derived(today.readOnly);
  const went = $derived(cards.find((c) => c.picked) ?? null);

  // The posts and pages the story was built from, each named by its
  // source, and by its author too where one source gave two. The first
  // is the one the headline links to, in the email too. A click opens it
  // in the browser, read by the Go side from the brief, never from here,
  // see OpenItem.
  const items = $derived(sourceNames(story?.items ?? []));
  function openItem(n: number) {
    // An item of a brief older than 60 days has no page any more, see
    // store.Forget, so a click on it asks for nothing.
    if (story && !story.items[n]?.url) return;
    api.openItem(id, n).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }

  // A source dragged to the front of the pills becomes the main one. The
  // pill stays in its place, faded, while a copy of it follows the hand,
  // and the front opens a place for it while the hand is over the main
  // pill, or before it. A press that does not move is a click, which
  // opens the source: the pill held takes the pointer once it moves, so
  // the click is the pill's own let go, see the interface skill's What a
  // hand feels. The hand is followed on the window, as a row's drag is,
  // so a press near a pill's edge that leaves it at once is still a drag.
  // Home on a pill makes it the main one from the keyboard. A pill
  // dragged out of the line, as a tab is dragged out of a window on the
  // Mac, or Delete on it, takes that source out of the story into a story
  // of its own, which waits in Rejected until the judge has read it, as
  // Tim asked on 15 December 2026: grouping joins generously, and he
  // splits what it joined wrong. Z puts it back. The copy that follows
  // the hand says New story while letting go would split it. The main
  // pill, a brief read only and a story of Tim's own, whose sources are
  // the links of its note, take no drag.
  const sorts = $derived(items.length > 1 && !readOnly && !row?.own);
  // A story dragged from the list onto the pane merges into this one,
  // the counterpart of a source dragged out, see Today. Not on a brief
  // read only, and not into a story of Tim's own, whose sources are the
  // links of its note, so the info mark says so only where it can.
  const merges = $derived(!readOnly && !row?.own);
  type Held = { n: number; x: number; y: number; left: number; top: number; moved: boolean; front: boolean; out: boolean; width: number; height: number };
  let line = $state<HTMLElement>();
  let held = $state<Held | null>(null);
  let first = $state<HTMLElement>();
  function pillDown(e: PointerEvent, n: number) {
    if (e.button !== 0) return;
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    held = { n, x: e.clientX, y: e.clientY, left: box.left, top: box.top, moved: false, front: false, out: false, width: box.width, height: box.height };
  }
  let pillEls: HTMLElement[] = $state([]);
  function pillMove(e: PointerEvent) {
    if (!held || held.n === 0 || !sorts) return;
    if (!held.moved && !lifted(held.x, held.y, e)) return;
    if (!held.moved) pillEls[held.n]?.setPointerCapture?.(e.pointerId);
    held.moved = true;
    held.left += e.clientX - held.x;
    held.top += e.clientY - held.y;
    held.x = e.clientX;
    held.y = e.clientY;
    const main = first?.getBoundingClientRect();
    held.front = !!main && e.clientX < main.right && e.clientY > main.top - main.height && e.clientY < main.bottom + main.height;
    // Out of the line: further from it than two pills are high.
    const room = line?.getBoundingClientRect();
    held.out = !held.front && !!room && (e.clientY > room.bottom + 2 * held.height || e.clientY < room.top - 2 * held.height);
  }
  function pillUp(n: number) {
    const was = held;
    held = null;
    if (!was || was.n !== n) return;
    if (!was.moved) return openItem(n);
    if (was.front) makeMain(n);
    else if (was.out) void splitOff(n);
  }
  function splitOff(n: number) {
    const item = story?.items[n]?.id;
    return item && n > 0 && sorts ? today.split(id, item) : Promise.resolve();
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
  // and the source keeps its place, see review.FixLink. Z takes it back.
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
  // review.NoteDone, and the acts wait for it, see today.notes.
  let note = $state<Note>();
  const track = (p: Promise<unknown>) => (today.notes = p);

  // N on Today puts the keyboard in the note, and M held
  // dictates into it until it is let go of, see the spec's Keys on Today.
  export function focusNote() {
    note?.focus();
  }
  export function talk(down: boolean) {
    note?.talk(down);
  }

  // Redraft asks the model for new drafts, with the note as what to
  // change, as R does, see the spec's Redraft.
  let drafts = $state<Drafts>();
  // Pressed again while it drafts, it asks whether to stop, as Tim asked
  // on 16 December 2026.
  export function redraft() {
    if (!row || empty || researching) return;
    if (redrafting) {
      if (!stopping) asking = "draft";
      return;
    }
    void today.redraft(id, polishing ? "" : (note?.words() ?? ""), polishing, polishing ? (drafts?.reads() ?? null) : null);
  }
  // Research reads further than the story's items, the questions the
  // note asks first, then drafts the story from what it found, as S does.
  // Pressed again while it runs, or waits its turn, it asks whether to
  // stop, the same way.
  export function research() {
    if (!row || empty || redrafting) return;
    if (researching) {
      // Waiting its turn, nothing is done yet that a stop would lose, so
      // it leaves the line at once, as Tim asked on 17 December 2026.
      // Only research at work asks first.
      if (place > 0) void today.stop(id);
      else if (!stopping) asking = "research";
      return;
    }
    void today.research(id);
  }
  // The work the box over the workspace asks about stopping, until it is
  // answered. Work that ended meanwhile has nothing left to stop, so the
  // box goes with it.
  let asking = $state<"research" | "draft" | null>(null);
  $effect(() => {
    if ((asking === "research" && !researching) || (asking === "draft" && !redrafting)) asking = null;
  });
  function stop() {
    asking = null;
    void today.stop(id);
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
  const own = $derived(!!row?.own);
  // A story of Tim's own with nothing in its note has nothing to draft
  // from yet, so Draft waits for its first words.
  let blank = $state(true);
  const empty = $derived(own && blank);
  const checks = $derived(paneChecks(story?.checks ?? [], own));
  $effect(() => {
    if (today.fresh === id && story) {
      today.fresh = null;
      note?.focus();
    }
  });
  onMount(() => () => {
    if (!untrack(() => own)) return;
    queueMicrotask(() => void today.notes.then(() => api.leaveStory(brief, id)).catch(() => {}));
  });
</script>

<!-- A pill held is followed on the window, see pillMove. -->
<svelte:window onpointermove={pillMove} />

<div class="head">
  {#if row && (!readOnly || unsent(row))}
    <button
      class:on={row.queued}
      aria-pressed={row.queued}
      onclick={() => today.act(row.queued ? "reopen" : "queue", id)}><Icon name="queue" /><span class="word">Queue</span></button
    >
    {#if own}
      <!-- A story of Tim's own is removed, not rejected: it is no verdict
           on what the app found, as he asked on 13 December 2026. -->
      <button onclick={() => today.act("remove", id)}><Icon name="trash" /><span class="word">Remove</span></button>
    {:else}
      <button
        class:on={row.rejected}
        aria-pressed={row.rejected}
        onclick={() => today.act(row.rejected ? "reopen" : "reject", id)}><Icon name="reject" /><span class="word">Reject</span></button
      >
    {/if}
  {/if}
  {#if row && !readOnly}
    <!-- Each, pressed again while its work runs, asks whether to stop it,
         and says Stopping from the answer until the work has ended. The
         second click of a double click is no press again, see
         lib/press.ts. -->
    <!-- In a pane too narrow for words, Research in line shows its
         place in place of its icon, as Tim asked on 17 December 2026. -->
    <button disabled={redrafting || stopping || empty} onclick={onePress(research)}
      >{#if place}<span class="place num" class:two={place > 9} aria-hidden="true">{place}</span>{:else}<Icon name="research" />{/if}<span
        class="word">{researchWord}</span
      ><Rule on={researching && !place} fraction={today.researchDone(id)} /></button
    >
    <span class="split">
      <button disabled={researching || stopping || empty} onclick={onePress(redraft)}
        ><Icon name="draft" /><span class="word">{redrafting ? (stopping ? "Stopping" : polishing ? "Polishing" : "Drafting") : polishing ? "Polish" : "Draft"}</span></button
      >
      <Pick
        value={aim}
        options={draftAims}
        onpick={(v) => (aims = { ...aims, [`${id}:${polishes}`]: v })}
        label="What Draft does"
        face="icon"
        icon="more"
        split
        disabled={redrafting || researching || stopping || empty}
      />
      <Rule on={redrafting} fraction={today.draftDone(id)} />
    </span>
    <button
      class="done"
      class:on={row.accepted}
      class:data={row.data}
      aria-pressed={row.accepted}
      onclick={() => today.act(row.accepted ? "undone" : "accept", id)}><Icon name="check" size={14} /><span class="word">Done</span></button
    >
  {/if}
  <button class="quiet close" aria-label="Close" onclick={() => today.close()}>
    <Icon name="close" />
  </button>
</div>
<div class="body">
  {#if items.length > 0}
    <p class="sources" aria-label="Sources" bind:this={line}>
      {#if fixing}
        <!-- The row is the field while the link is fixed, as wide as the
             row and shaped like a pill. -->
        <span class="fix" class:wrong={!!wrong}>
          <input
            class="selectable"
            type="url"
            aria-label="Link of the main source"
            aria-invalid={!!wrong}
            spellcheck="false"
            autocomplete="off"
            bind:value={typed}
            use:grab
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
        <span class="lead asks">
          <button
            class="pill main"
            data-item={story?.items[0]?.id}
            class:giving={held?.moved && held.front}
            bind:this={first}
            onpointerdown={(e) => pillDown(e, 0)}
            onpointerup={() => pillUp(0)}
            onpointercancel={() => (held = null)}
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
                  Drag another to the front, or press Home on it, to make it the main one. Drag one out of the line, or press
                  Delete on it, to make it a story of its own.{/if} Drag a story from the list onto this one to merge it in.</Info
              >
            </span>
          {/if}
        </span>
        {#if items.length > 1}
          <!-- The rest scroll sideways in the room the main one leaves,
               and fade at the edge while there is more. -->
          <span class="rest" onwheel={sideways}>
            {#each items.slice(1) as it (it.n)}
              <button
                class="pill"
                data-item={story?.items[it.n]?.id}
                class:held={held?.moved && held.n === it.n}
                bind:this={pillEls[it.n]}
                onpointerdown={(e) => pillDown(e, it.n)}
                onpointerup={() => pillUp(it.n)}
                onfocus={reveal}
                onkeydown={(e) => {
                  if (e.key === "Home") (e.preventDefault(), makeMain(it.n));
                  else if (e.key === "Delete" || e.key === "Backspace") (e.preventDefault(), e.stopPropagation(), deletePill(it.n));
                }}
                onpointercancel={() => (held = null)}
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
      <span class="pill lifted" class:out={held.out} aria-hidden="true" style:transform="translate({held.left}px, {held.top}px)"
        >{held.out ? "New story: " : ""}{items[held.n]?.name}{#if items[held.n]?.nth}<span class="nth">{items[held.n].nth}</span>{/if}</span
      >
    {/if}
  {/if}
  {#if readOnly && went}
    <h2 class="headline">
      <button class="link" onclick={() => openItem(0)}>{went.headline}</button>
    </h2>
    <p class="blurb">{went.blurb}</p>
  {:else if story && cards.length > 0 && !readOnly}
    <Drafts bind:this={drafts} {id} {cards} />
  {:else}
    <!-- A story of Tim's own has no headline until Draft writes one: its
         note says what it is. -->
    {#if own}{:else if items.length > 0}
      <h2 class="headline">
        <button class="link" onclick={() => openItem(0)}>{story?.headline ?? row?.headline ?? ""}</button>
      </h2>
    {:else}
      <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
    {/if}
    {#if story && !readOnly}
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
  {#if readOnly}
    {#if story?.note}
      <p class="note">{story.note}</p>
    {/if}
  {:else}
    <Note
      bind:this={note}
      value={story ? story.note : null}
      placeholder={own
        ? "What is the story? Paste, type or say it, with its links: Draft writes it from them"
        : "Note. Say or type why, or what to change, with links to read: Draft uses it, and the judge learns from it"}
      tall={own}
      bind:blank
      save={(text) => api.note(brief, id, text).then(() => today.noted(id, text))}
      done={() => api.noteDone(brief, id)}
      {track}
    />
    {#if story && story.unread.length > 0}
      <!-- The links of the note that Draft could not read, under the
           note, where they were written, until the next Draft. -->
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
      story={id}
      research={story.research}
      now={{ researching, place, drafting: researchDrafts, live: today.liveRun(id) }}
    />
  {/if}
</div>

{#if asking === "research"}
  <Confirm title="Stop the research?" oncancel={() => (asking = null)}>
    <p>It stops at once. What it found in the rounds of reading it finished is kept, and Research goes on from there.</p>
    {#snippet actions()}
      <button onclick={() => (asking = null)}>Keep researching</button>
      <button class="danger" onclick={stop}>Stop</button>
    {/snippet}
  </Confirm>
{:else if asking === "draft"}
  <Confirm title="Stop the drafting?" oncancel={() => (asking = null)}>
    <p>It stops at once. The drafts being written are thrown away, and the story keeps what it had.</p>
    {#snippet actions()}
      <button onclick={() => (asking = null)}>Keep drafting</button>
      <button class="danger" onclick={stop}>Stop</button>
    {/snippet}
  </Confirm>
{/if}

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
     the bin for Remove, a pencil for Draft and the check for Done. The
     line is where the longest words of every act no longer fit, Remove,
     Researching and Polishing with Draft's arrow at once, with the cross
     and the room round them, about 521 px, so the head never changes
     while work runs, see the walk of Today. Draft's arrow stays an arrow
     at every width. No button gives up its width to the others. */
  .head > button,
  .head > .split {
    flex: none;
  }

  .head > button:not(.close),
  .head > .split > button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }

  .head > button:not(.done, .close) > :global(svg),
  .head > .split > button > :global(svg),
  .head > button > .place {
    display: none;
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
    .head > button:not(.close),
    .head > .split > button {
      width: var(--control-h);
      padding: 0;
    }

    .head > button:not(.done, .close) > :global(svg),
    .head > .split > button > :global(svg),
    .head > button > .place {
      display: block;
    }

    .word {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
      white-space: nowrap;
    }
  }

  .done {
    --tint: var(--ok);
    --tint-wash: var(--ok-wash);
  }

  /* A story told from a dashboard's numbers wears the blue of its mark. */
  .done.data {
    --tint: var(--data);
    --tint-wash: var(--data-wash);
  }

  /* Done pressed wears the colour of the check on its row. */
  .done.on,
  .done.on:hover:not(:disabled) {
    border-color: var(--tint);
    background: var(--tint-wash);
  }

  .done.on :global(svg) {
    color: var(--tint);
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

  /* The blurb that went out, under its headline, and the note on the
     story as it was left, both only read. */
  .blurb,
  .note {
    margin: 0;
    font-size: var(--size-m);
    line-height: 19px;
    overflow-wrap: anywhere;
  }

  /* The blurb keeps the lines Tim broke it into, issue 322. */
  .blurb {
    white-space: pre-line;
  }

  /* The note of a brief that went out, in the frame of the note that
     takes typing, Note.svelte, with nothing to type in, so a story
     reads the same on every brief, found by Tim. */
  .note {
    box-sizing: border-box;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-2);
    color: var(--text);
    padding: 10px 12px;
    white-space: pre-wrap;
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
     While there is more to the right, the row fades out over its last
     40 px, as Tim chose on 16 December 2026, and nothing stands at its
     end: the scroll itself moves the fade, see the keyframes, so nothing
     measures the row. A row that fits has no scroll and no fade. */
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
    mask-image: linear-gradient(to right, #000 calc(100% - var(--fade)), transparent);
    animation: fade linear both;
    animation-timeline: scroll(self inline);
  }

  @property --fade {
    syntax: "<length>";
    inherits: false;
    initial-value: 0px;
  }

  @keyframes fade {
    from,
    95% {
      --fade: 40px;
    }
    to {
      --fade: 0px;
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
