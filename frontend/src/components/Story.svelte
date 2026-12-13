<script lang="ts">
  import { saysKey } from "../lib/keymap.svelte";
  import { onMount, untrack } from "svelte";
  import { api, errorText, type StoryRow } from "../lib/api";
  import { findingWords, paneChecks } from "../lib/brief";
  import { today } from "../lib/today.svelte";
  import { rowOf, sourceNames } from "../lib/today";
  import { toasts } from "../lib/toast.svelte";
  import Drafts from "./Drafts.svelte";
  import Icon from "./Icon.svelte";
  import Note from "./Note.svelte";
  import Pick from "./Pick.svelte";
  import Rule from "./Rule.svelte";

  // The story chosen on Today, in the pane beside the list, see the
  // spec's Story and the mockup's story pane. Its head is level with the
  // bar over the list and works the same way: the status on the left,
  // and Reject, Draft, Done and the cross on the right, in the order Tim
  // gave on the mockup, 11 December 2026. Reject and Done stay pressed
  // for a story Tim decided, and pressed again leave it to the votes.
  // Under the head the sources: the main one, which the headline links
  // to, in the email too, picked from a list, and the others each a
  // link. Then the drafts as cards, or the headline of a story with none,
  // which links to its main source, the note with Dictate in its corner,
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

  // The row keeps what it last said once the story has left the list, a
  // story of Tim's own removed, while the pane stands until the next story
  // has come, see today.shown, so its head and its note do not change
  // for the moment it gives way.
  let kept: StoryRow | undefined;
  const row = $derived.by(() => (kept = rowOf(today.now, id) ?? kept));
  const story = $derived(today.story?.id === id ? today.story : null);
  const inBrief = $derived(row?.group === "brief");
  const cards = $derived(story?.cards ?? []);
  const redrafting = $derived(today.redrafting.includes(id));
  // A brief that went out stays on Today, read only, as Tim chose on 11
  // December 2026, and so does an earlier one chosen by the arrows or the calendar:
  // the pane shows the wording in the brief, the one that went out, and
  // offers no act, no other draft and no note to write.
  const readOnly = $derived(today.readOnly);
  const went = $derived(cards.find((c) => c.picked) ?? null);

  // The posts and pages the story was built from, each named by its
  // source, and by its author too where one source gave two. The first
  // is the one the headline links to, in the email too. A click opens it
  // in the browser, read by the Go side from the brief, never from here,
  // see OpenItem.
  const items = $derived(sourceNames(story?.items ?? []));
  // The line of the sources, which the list to pick the main one from
  // hangs under, as wide as the pane's text, see Pick's under.
  let line = $state<HTMLElement>();
  function openItem(n: number) {
    api.openItem(id, n).catch((e) => toasts.say("today", errorText(e), { report: true }));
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
  export function redraft() {
    if (!row || redrafting || empty) return;
    void today.redraft(id, note?.words() ?? "");
  }
  // edit puts the keyboard in the picked draft, as E does.
  export function edit() {
    drafts?.edit();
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
    queueMicrotask(() => void today.notes.then(() => api.leaveStory(id)).catch(() => {}));
  });
</script>

<div class="head">
  <span class="status">{story?.status ?? row?.status ?? ""}</span>
  {#if row && !readOnly}
    {#if own}
      <!-- A story of Tim's own is removed, not rejected: it is no verdict
           on what the app found, as he asked on 13 December 2026. -->
      <button
        onclick={() => today.act("remove", id)}
        title={`Remove this story of your own.${saysKey("reject")}${saysKey("undo", "brings it back")}`}>Remove</button
      >
    {:else}
      <button
        class:on={row.rejected}
        aria-pressed={row.rejected}
        onclick={() => today.act(row.rejected ? "reopen" : "reject", id)}
        title={row.rejected
          ? `Rejected by you. Press again to leave it to the editors' votes.${saysKey("undo", "undoes it too")}`
          : `Reject this story: it goes to the top of Rejected.${saysKey("reject")}${saysKey("undo", "undoes it")}`}>Reject</button
      >
    {/if}
    <button
      disabled={redrafting || empty}
      onclick={redraft}
      title={empty
        ? `Write what the story is in its note first, with its links: Draft writes it from them.${saysKey("draft")}`
        : cards.length > 0
        ? `Ask the language model for new drafts, doing what the note says.${saysKey("draft")}${saysKey("undo", "undoes it")}`
        : `Ask the language model to draft this story, doing what the note says, in the brief or not.${saysKey("draft")}`}
      >{redrafting ? "Drafting" : "Draft"}<Rule on={redrafting} /></button
    >
    <button
      class="done"
      class:on={row.accepted}
      class:data={row.data}
      aria-pressed={row.accepted}
      onclick={() => today.act(row.accepted ? "reopen" : "accept", id)}
      title={row.accepted
        ? `Done: in the brief by your hand. Press again to leave it to the editors' votes.${saysKey("done", "does it too")}${saysKey("undo", "undoes it")}`
        : `Done: take this story into the brief, by your hand.${saysKey("done")}${saysKey("undo", "undoes it")}`}><Icon name="check" size={14} />Done</button
    >
  {/if}
  <button class="quiet close" aria-label="Close" title="Close the story. Escape does the same" onclick={() => today.close()}>
    <Icon name="close" />
  </button>
</div>
<div class="body">
  {#if items.length > 0}
    <p class="sources" bind:this={line}>
      {#if items.length > 1 && !readOnly && !own}
        <span class="main">
          <Pick
            label="The source the headline links to"
            title="The source the headline links to, in the email too. Pick another of the story's sources"
            value={story?.items[0]?.id ?? ""}
            options={(story?.items ?? []).map((it, n) => ({ value: it.id, label: items[n].name, detail: it.kind }))}
            onpick={(item) => today.setMain(id, item)}
            fit
            private
            under={line}
          />
        </span>
      {/if}
      {#each items.length > 1 && !readOnly && !own ? items.slice(1) : items as it (it.n)}<button
          class="link"
          title={`${it.title}. Opens in the browser`}
          onclick={() => openItem(it.n)}>{it.name}</button
        >{/each}
    </p>
  {/if}
  {#if readOnly && went}
    <h2 class="headline">
      <button class="link" title="Open its source in the browser" onclick={() => openItem(0)}>{went.headline}</button>
    </h2>
    <p class="blurb">{went.blurb}</p>
  {:else if story && cards.length > 0 && !readOnly}
    <Drafts bind:this={drafts} {id} {cards} />
  {:else if own}
    <!-- A story of Tim's own has no headline until Draft writes one: its
         note says what it is. -->
  {:else if items.length > 0}
    <h2 class="headline">
      <button class="link" title="Open its source in the browser" onclick={() => openItem(0)}>{story?.headline ?? row?.headline ?? ""}</button>
    </h2>
  {:else}
    <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
  {/if}
  {#if checks.length > 0 && !readOnly}
    <!-- The checks of a story in the brief, where the story is: what is
         wrong in red, a check still running in the muted ink. -->
    <ul class="checks" aria-label="Checks">
      {#each checks as f, i (i)}
        <li class:waiting={f.waiting}>{findingWords(f)}</li>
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
      save={(text) => api.note(id, text)}
      done={() => api.noteDone(id)}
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
</div>

<style>
  /* Level with the bar over the list, --head-h with no line at its foot:
     the status in one line on the left, the controls on the right, the
     cross last, its stroke over the right edge of the cards under it.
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

  .status {
    flex: 1;
    min-width: 0;
    font-size: var(--size-s);
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .done {
    --tint: var(--ok);
    --tint-wash: var(--ok-wash);
    display: inline-flex;
    align-items: center;
    gap: 6px;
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

  /* The headline in the face of the headlines, see the spec's Type. */
  .headline {
    margin: 0;
    font-family: var(--serif);
    font-size: var(--size-xl);
    line-height: 28px;
    font-weight: 700;
  }

  /* The headline that links to its source reads as the headline, in ink,
     and is underlined under the hand like every link. */
  .headline .link {
    color: inherit;
    text-align: left;
  }

  /* The sources in one line, a dot between two, like the links under a
     story in the email. */
  /* The blurb that went out, under its headline, and the note on the
     story as it was left, both only read. */
  .blurb,
  .note {
    margin: 0;
    font-size: var(--size-m);
    line-height: 19px;
    overflow-wrap: anywhere;
  }

  .note {
    color: var(--muted);
    white-space: pre-wrap;
  }

  .sources {
    margin: 0;
    min-height: var(--control-h);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 0;
    font-size: var(--size-s);
    line-height: 17px;
  }

  /* The main source, a list to pick another from, then the rest. */
  .main {
    display: inline-flex;
    margin-right: var(--gap);
  }

  .sources .link + .link::before {
    content: "·";
    display: inline-block;
    margin: 0 6px;
    color: var(--muted);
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

  .checks .waiting {
    color: var(--muted);
  }
</style>
