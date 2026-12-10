<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { api, errorText } from "../lib/api";
  import { Dictate } from "../lib/dictate.svelte";
  import { afterRest } from "../lib/rest";
  import { Undo } from "../lib/undo";
  import { today } from "../lib/today.svelte";
  import { rowOf } from "../lib/today";
  import { toasts } from "../lib/toast.svelte";
  import DictateButton from "./Dictate.svelte";
  import Icon from "./Icon.svelte";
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
  function openItem(n: string) {
    api.openItem(id, Number(n)).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }

  // The note, kept as it is typed or dictated, a moment after the last
  // change, and logged once the field is left, see review.NoteDone.
  let field = $state<HTMLTextAreaElement>();
  let text = "";
  let filled = false;
  // The note as the Go side last had it. Put in the field once the story
  // is read, and again when Undo or Redo of a note changed it, unless
  // the field is being typed in or holds what is not saved yet.
  let known = "";
  $effect(() => {
    if (!story || !field) return;
    if (filled && (story.note === known || unsaved || document.activeElement === field || d.listening || d.hearing)) return;
    filled = true;
    known = story.note;
    if (field.value === story.note) return;
    field.value = text = story.note;
    d.steps = new Undo();
  });

  let saving: number | null = null;
  let unsaved = false;
  function changed() {
    if (!field || !filled) return;
    text = field.value;
    unsaved = true;
    if (saving) clearTimeout(saving);
    saving = afterRest(save, 300);
  }
  // The saves go one after the other, and the note is logged after the
  // last of them, so the log never has a note older than the one kept.
  let saved: Promise<unknown> = Promise.resolve();
  function save() {
    if (saving) clearTimeout(saving);
    saving = null;
    if (!unsaved) return;
    unsaved = false;
    known = text;
    const words = text;
    saved = saved.then(() => api.note(id, words)).catch((e) => toasts.say("today", errorText(e), { report: true }));
    today.notes = saved;
  }
  // done saves what is left and has the note logged, once the field is
  // left or the story is.
  function done() {
    save();
    if (filled) saved = saved.then(() => api.noteDone(id)).catch(() => {});
    today.notes = saved;
  }

  const d = new Dictate({
    field: () => field!,
    changed,
    ended: () => save(),
    problem: (words) => toasts.say("today", words, { report: true }),
    home: () => {
      const at = document.activeElement;
      if (!at || at === document.body) field?.focus({ preventScroll: true });
    },
  });
  onMount(() => {
    const stop = d.follows();
    return () => {
      stop();
      done();
    };
  });

  // Dictate keeps the focus in the field when pressed with the mouse, so
  // the field's ring does not flash at every press.
  function stay(e: MouseEvent) {
    if (document.activeElement === field) e.preventDefault();
  }

  // N on Today puts the keyboard in the note, and the space bar held
  // dictates into it until it is let go of, see the spec's Keys on Today.
  export function note() {
    field?.focus();
  }
  export function talk(down: boolean) {
    if (down && !d.listening) {
      field?.focus({ preventScroll: true });
      void d.press();
    } else if (!down && d.listening) void d.keep();
  }
</script>

<!-- Enter and Escape keep what was said while the note is dictated, and
     Tab waits, see Dictate.key. -->
<svelte:window onkeydowncapture={(e) => d.key(e)} />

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
</div>
<div class="body">
  <h2 class="headline">{story?.headline ?? row?.headline ?? ""}</h2>
  {#if story?.why}<p class="why">{story.why}</p>{/if}
  <div class="note">
    <textarea
      bind:this={field}
      aria-label="Note"
      rows="3"
      readonly={!story}
      placeholder={d.listening ? "" : "Note. Say or type why, and the judge learns from it"}
      spellcheck="true"
      oninput={() => d.typed(text)}
      onbeforeinput={(e) => d.editing(e)}
      onkeydown={d.moving}
      onblur={done}
      oncompositionstart={d.compose}
      oncompositionend={d.composed}
    ></textarea>
    <span class="mic"><DictateButton {d} what="Say your note." onmousedown={stay} /></span>
  </div>
  {#if d.listening && d.unheard}
    <p class="said err">{d.unheard}</p>
  {:else if !d.listening && !d.hearing && d.note}
    <p class="said">{d.note}</p>
  {/if}
</div>

<style>
  /* Level with the bar over the list, 44 px and a line at its foot, as
     the mockup draws it: the status in one line on the left, the controls
     on the right, the cross last. */
  .head {
    flex: none;
    height: 44px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px 0 var(--edge);
    box-shadow: inset 0 -1px var(--line);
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

  /* The note, with Dictate in its top right corner, as the mockup draws
     it. */
  .note {
    position: relative;
    display: flex;
  }

  textarea {
    flex: 1;
    box-sizing: border-box;
    resize: none;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-2);
    color: var(--text);
    padding: 10px 44px 10px 12px;
    font: inherit;
    line-height: 19px;
  }

  textarea::placeholder {
    color: var(--muted);
  }

  .mic {
    position: absolute;
    top: 8px;
    right: 8px;
  }

  .mic :global(.dictate) {
    border-color: transparent;
    background: var(--ink-3);
  }

  .said {
    margin: 0;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .said.err {
    color: var(--err);
  }
</style>
