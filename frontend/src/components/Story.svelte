<script lang="ts">
  import { untrack } from "svelte";
  import { api, errorText } from "../lib/api";
  import { today } from "../lib/today.svelte";
  import { actWords, day, rowOf } from "../lib/today";
  import { toasts } from "../lib/toast.svelte";
  import Drafts from "./Drafts.svelte";
  import Icon from "./Icon.svelte";
  import Note from "./Note.svelte";
  import Pick from "./Pick.svelte";
  import Rule from "./Rule.svelte";

  // The story chosen on Today, in the pane beside the list, see the
  // spec's Story and the mockup's story pane. Its head is level with the
  // bar over the list and works the same way: the status on the left,
  // and Sources, Remove or Add, Redraft and the cross on the right. Under
  // it the drafts as cards, or the headline of a story with none, the
  // note with Dictate in its corner, which Redraft takes as what to
  // change, and what was done with the story before. What the judge said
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

  const row = $derived(rowOf(today.now, id));
  const story = $derived(today.story?.id === id ? today.story : null);
  const inBrief = $derived(row?.group === "brief");
  const cards = $derived(story?.cards ?? []);
  const redrafting = $derived(today.redrafting.includes(id));

  // The posts and pages the story was built from, in the one list there
  // is to pick from. A pick opens it in the browser, read by the Go side
  // from the brief, never from here, see OpenItem.
  const items = $derived(
    (story?.items ?? []).map((it, n) => ({
      value: String(n),
      label: it.title || it.text.slice(0, 80) || it.url,
      detail: [it.source, it.author].filter(Boolean).join(" · "),
    })),
  );
  // The list hangs under the head along the text of the pane, from the
  // headline's left edge to the note's right edge, see Pick's under.
  let under = $state<HTMLElement>();
  function openItem(n: string) {
    api.openItem(id, Number(n)).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }

  // The note on the story, logged once the field is left, see
  // review.NoteDone, and the acts wait for it, see today.notes.
  let note = $state<Note>();
  const track = (p: Promise<unknown>) => (today.notes = p);

  // N on Today puts the keyboard in the note, and the space bar held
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
    if (!inBrief || redrafting) return;
    void today.redraft(id, note?.words() ?? "");
  }
  // edit puts the keyboard in the picked draft, as E does.
  export function edit() {
    drafts?.edit();
  }
</script>

<div class="head">
  <span class="status">{story?.status ?? row?.status ?? ""}</span>
  <Pick
    private
    fit
    label="Sources"
    title="The posts and pages this story was built from. A pick opens it in the browser"
    placeholder={`Sources ${items.length || row?.sources || ""}`.trim()}
    options={items}
    onpick={openItem}
    {under}
  />
  {#if row}
    <button
      onclick={() => today.act(inBrief ? "reject" : "accept", id)}
      title={inBrief ? "Leave this story out of the brief. X does the same, and Z undoes it" : "Take this story into the brief. A does the same, and Z undoes it"}
      >{inBrief ? "Remove" : "Add"}</button
    >
  {/if}
  {#if inBrief}
    <button
      disabled={redrafting}
      onclick={redraft}
      title={cards.length > 0
        ? "Ask the language model for new drafts, doing what the note says. R does the same, and Z undoes it"
        : "Ask the language model to draft this story, doing what the note says. R does the same"}
      >{redrafting ? (cards.length > 0 ? "Redrafting" : "Drafting") : cards.length > 0 ? "Redraft" : "Draft"}<Rule on={redrafting} /></button
    >
  {/if}
  <button class="quiet close" aria-label="Close" title="Close the story. Escape does the same" onclick={() => today.close()}>
    <Icon name="close" />
  </button>
  <span class="under" bind:this={under} aria-hidden="true"></span>
</div>
<div class="body">
  {#if story && cards.length > 0}
    <Drafts bind:this={drafts} {id} {cards} asked={story.asked} />
  {:else}
    <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
  {/if}
  <Note
    bind:this={note}
    value={story ? story.note : null}
    placeholder={inBrief ? "Note. Say or type what to change, Redraft uses it." : "Note. Say or type why, and the judge learns from it"}
    save={(text) => api.note(id, text)}
    done={() => api.noteDone(id)}
    {track}
  />
  {#if story && story.earlier.length > 0}
    <section class="earlier" aria-label="Looking back">
      <h3 class="area">Looking back</h3>
      {#each story.earlier as e, i (i)}
        <p class="was"><span class="when num">{day(e.at)}</span> {actWords(e.act)}{e.updated ? ", on the story this updates" : ""}{e.note ? `: ${e.note}` : ""}</p>
      {/each}
    </section>
  {/if}
</div>

<style>
  /* Level with the bar over the list, 44 px and a line at its foot, as
     the mockup draws it: the status in one line on the left, the controls
     on the right, the cross last. */
  .head {
    position: relative;
    flex: none;
    height: 44px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px 0 var(--edge);
    box-shadow: inset 0 -1px var(--line);
  }

  /* What the sources list hangs under: the foot of the head, as wide as
     the text of the pane under it. */
  .under {
    position: absolute;
    left: var(--edge);
    right: var(--edge);
    bottom: 0;
    height: 0;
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
    gap: 14px;
    padding: 20px var(--edge);
  }

  /* The headline in the face of the headlines, see the spec's Type. */
  .headline {
    margin: 0;
    font-family: var(--serif);
    font-size: var(--size-xl);
    line-height: 28px;
    font-weight: 700;
  }

  /* The head of an area of the pane, as the head of a group of the
     list, see Consistency over novelty. */
  .area {
    margin: 0;
    font-size: var(--size-s);
    font-weight: 600;
    color: var(--muted);
  }

  .earlier {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .was {
    margin: 0;
    font-size: var(--size-s);
    line-height: 17px;
  }

  .when {
    color: var(--muted);
  }
</style>
