<script lang="ts">
  import { onMount } from "svelte";
  import { errorText } from "../lib/api";
  import { Dictate } from "../lib/dictate.svelte";
  import { afterRest } from "../lib/rest";
  import { Undo } from "../lib/undo";
  import { toasts } from "../lib/toast.svelte";
  import DictateButton from "./Dictate.svelte";

  // A note with Dictate in its corner, the one notes field there is, on a
  // story and a source, see the spec's Notes everywhere. It
  // is kept as it is typed or dictated, a moment after the last change,
  // through save, and logged once the field is left or the note goes,
  // through done. What it shows is a note, so whoever uses it marks it
  // data-private.
  let {
    value,
    label = "Note",
    placeholder,
    save: keep,
    done: logged,
    track,
    tall = false,
    blank = $bindable(true),
  }: {
    // The note as the Go side has it, null until it is read, while the
    // field takes no typing.
    value: string | null;
    label?: string;
    placeholder: string;
    save: (text: string) => Promise<unknown>;
    done: () => Promise<unknown>;
    // track hears each save and log as it is made, so an act can wait for
    // them, see today.notes.
    track?: (p: Promise<unknown>) => void;
    // tall is a note that is what its story is, on a story of Tim's own,
    // where pages are pasted in whole: it starts taller and grows
    // further.
    tall?: boolean;
    // blank says the field holds no words, as it stands, typed, said
    // or put back by Undo.
    blank?: boolean;
  } = $props();

  let field = $state<HTMLTextAreaElement>();
  let text = "";
  let filled = false;
  // The note as the Go side last had it. Put in the field once it is
  // read, and again when Undo or Redo of a note changed it, unless the
  // field is being typed in or holds what is not saved yet: a note read
  // meanwhile is older than the field, issue 502.
  let known = "";
  $effect(() => {
    if (value === null || !field) return;
    if (filled && (value === known || unsaved || keeping || failed || document.activeElement === field || d.listening || d.hearing)) return;
    filled = true;
    known = value;
    blank = !value.trim();
    if (field.value === value) return;
    field.value = text = value;
    d.steps = new Undo();
  });

  let saving: number | null = null;
  let unsaved = false;
  function changed() {
    if (!field || !filled) return;
    text = field.value;
    blank = !text.trim();
    unsaved = true;
    if (saving) clearTimeout(saving);
    saving = afterRest(save, 300);
  }
  // The saves go one after the other, and the note is logged after the
  // last of them, so the log never has a note older than the one kept.
  let saved: Promise<unknown> = Promise.resolve();
  // How many saves are still to be answered.
  let keeping = 0;
  // Whether the last save failed, so settled tries it again.
  let failed = false;
  function save() {
    if (saving) clearTimeout(saving);
    saving = null;
    if (!unsaved) return;
    unsaved = false;
    known = text;
    const words = text;
    keeping++;
    saved = saved
      .then(() => keep(words))
      .then(() => (failed = false))
      .catch((e) => {
        failed = true;
        toasts.say("today", errorText(e), { report: true });
      })
      .finally(() => keeping--);
    track?.(saved);
  }
  // done saves what is left and has the note logged, once the field is
  // left or the note goes.
  function done() {
    save();
    if (filled) saved = saved.then(() => logged()).catch(() => {});
    track?.(saved);
  }

  // Whether the last dictation broke off, so what was said may not all be
  // in the note.
  let cut = false;
  const d = new Dictate({
    place: "note",
    field: () => field!,
    changed,
    ended: () => save(),
    pressed: () => (cut = false),
    problem: (words) => {
      cut = true;
      toasts.say("today", words, { report: true });
    },
    home: () => {
      const at = document.activeElement;
      if (!at || at === document.body) field?.focus({ preventScroll: true });
    },
  });
  // gone comes once the field went while words were still to come.
  let left = () => {};
  const gone = new Promise<boolean>((yes) => (left = () => yes(false)));
  onMount(() => {
    const stop = d.follows();
    return () => {
      if (talking()) left();
      stop();
      done();
    };
  });

  // Dictate keeps the focus in the field when pressed with the mouse, so
  // the field's ring does not flash at every press.
  function stay(e: MouseEvent) {
    if (document.activeElement === field) e.preventDefault();
  }

  // focus puts the keyboard in the note, and talk dictates into it while
  // M is held on Today, see the spec's Keys on Today.
  export function focus() {
    field?.focus();
  }
  // words is the note as it stands in the field, for Redraft to take as
  // what to change.
  export function words(): string {
    return field?.value ?? "";
  }
  // talking says it is dictated into, or its last words are being
  // written down.
  export function talking(): boolean {
    return d.listening || d.hearing;
  }
  // settled ends a dictation in hand, waits for its last words, and says
  // whether the note is kept with all of them: false when a save failed,
  // the dictation broke off, or the field went before the words came.
  export async function settled(): Promise<boolean> {
    const spoken = talking();
    if (d.listening) d.keep().catch(() => {});
    if (!(await Promise.race([d.writing.then(() => true), gone]))) return false;
    if (failed) unsaved = true;
    save();
    await saved;
    return !failed && !(spoken && cut);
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

<div class="note">
  <textarea
    bind:this={field}
    class:tall
    aria-label={label}
    rows="3"
    readonly={value === null}
    placeholder={d.listening ? "" : placeholder}
    spellcheck="true"
    oninput={() => d.typed(text)}
    onbeforeinput={(e) => d.editing(e)}
    onkeydown={d.moving}
    onblur={done}
    oncompositionstart={d.compose}
    oncompositionend={d.composed}
  ></textarea>
  <span class="mic"><DictateButton {d} onmousedown={stay} /></span>
</div>
{#if d.listening && d.unheard}
  <p class="said err">{d.unheard}</p>
{:else if !d.listening && !d.hearing && d.note}
  <p class="said">{d.note}</p>
{/if}

<style>
  /* The note, with Dictate in its top right corner, as the mockup draws
     it. */
  .note {
    position: relative;
    display: flex;
  }

  /* Three lines to start with, and it grows with what is said or typed,
     up to six, twice that, then scrolls. Tim found three and a half
     lines too few for a dictated note, 11 December 2026. The browser
     sizes it, nothing measures it, see CLAUDE.md's The layout is the
     stylesheet's work. */
  textarea {
    flex: 1;
    box-sizing: border-box;
    resize: none;
    field-sizing: content;
    min-height: calc(3 * 19px + 20px + 2 * var(--line-w));
    max-height: calc(6 * 19px + 20px + 2 * var(--line-w));
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-2);
    color: var(--text);
    padding: 10px 44px 10px 12px;
    font: inherit;
    line-height: 19px;
  }

  /* The note of a story of Tim's own is the story: eight lines to start
     with, up to twenty. */
  textarea.tall {
    min-height: calc(8 * 19px + 20px + 2 * var(--line-w));
    max-height: calc(20 * 19px + 20px + 2 * var(--line-w));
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
