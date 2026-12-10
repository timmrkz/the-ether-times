<script lang="ts">
  import { untrack } from "svelte";
  import { api, errorText } from "../lib/api";
  import { today } from "../lib/today.svelte";
  import { actWords, day, ordinal, rowOf } from "../lib/today";
  import { toasts } from "../lib/toast.svelte";
  import Icon from "./Icon.svelte";
  import Note from "./Note.svelte";
  import Pick from "./Pick.svelte";

  // The story chosen on Today, in the pane beside the list, see the
  // spec's Story and the mockup's story pane. Its head is level with the
  // bar over the list and works the same way: the status on the left,
  // and Sources, Remove or Add and the cross on the right. Under it the
  // headline, what the judge said of it, and the note with Dictate in its
  // corner. The drafts come with the next batch.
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

  // The editors the votes were counted from, each with what it made of
  // this story. A click opens the note on that editor's simulation. Its
  // note is saved and logged through the editor of its own row, so one
  // closed as the next opens is logged as itself.
  let chosen = $state<string | null>(null);
  const place = (n: number) => (n === 0 ? "Did not pick it" : `Picked it ${ordinal(n)}`);

  // N on Today puts the keyboard in the note, and the space bar held
  // dictates into it until it is let go of, see the spec's Keys on Today.
  export function focusNote() {
    note?.focus();
  }
  export function talk(down: boolean) {
    note?.talk(down);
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
  <button class="quiet close" aria-label="Close" title="Close the story. Escape does the same" onclick={() => today.close()}>
    <Icon name="close" />
  </button>
  <span class="under" bind:this={under} aria-hidden="true"></span>
</div>
<div class="body">
  <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
  {#if story?.why}<p class="why">{story.why}</p>{/if}
  <Note
    bind:this={note}
    value={story ? story.note : null}
    placeholder="Note. Say or type why, and the judge learns from it"
    save={(text) => api.note(id, text)}
    done={() => api.noteDone(id)}
    {track}
  />
  {#if story && story.editors.length > 0}
    <section class="editors" aria-label="Editors">
      <h3 class="area">Editors</h3>
      {#each story.editors as e (e.id)}
        <button class="editor" class:on={e.id === chosen} aria-expanded={e.id === chosen} title="What this editor made of the story. A click opens your note on it" onclick={() => (chosen = chosen === e.id ? null : e.id)}>
          <span class="lens">{e.lens}</span>
          <span class="place">{place(e.place)}</span>
          {#if e.why}<span class="line">{e.why}</span>{/if}
        </button>
        {#if e.id === chosen}
          <Note
            value={e.note}
            label="Note on {e.lens}"
            placeholder="Note on this editor. Say or type what it should weigh otherwise"
            save={(text) => api.simulationNote(e.id, text)}
            done={() => api.simulationNoteDone(e.id)}
            {track}
          />
        {/if}
      {/each}
    </section>
  {/if}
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

  .why {
    margin: 0;
    color: var(--muted);
    line-height: 19px;
  }

  /* The head of an area of the pane, as the head of a group of the
     list, see Consistency over novelty. */
  .area {
    margin: 0;
    font-size: var(--size-s);
    font-weight: 600;
    color: var(--muted);
  }

  .editors,
  .earlier {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  /* An editor, a row from edge to edge of the pane's text, its lens and
     its place on one line and its why under it. */
  .editor {
    height: auto;
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 2px 8px;
    padding: 6px 8px;
    text-align: left;
    border: none;
    background: none;
    border-radius: var(--radius-m);
  }

  .editor:hover,
  .editor.on {
    background: var(--ink-3);
  }

  .lens {
    font-weight: 600;
  }

  .place {
    color: var(--muted);
    font-size: var(--size-s);
  }

  .line {
    grid-column: 1 / -1;
    color: var(--muted);
    font-size: var(--size-s);
    line-height: 17px;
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
