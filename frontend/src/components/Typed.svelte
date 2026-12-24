<script lang="ts">
  // Words of a table's row that are typed over where they stand, as Tim
  // chose on 24 December 2026 over a pencil on the row: a click puts the
  // caret there, and a line under the words is all that changes, as under
  // the subject of the email and the words typed in it. Return or a click
  // elsewhere saves, Escape puts back what was there, and Tab goes on to
  // the next words of the row. Return only saves them: what takes a row in
  // or away is its buttons.
  //
  // open is what the words lead to, a source's page or an account. A
  // click with Cmd opens it, and while Cmd is held the words under the
  // pointer show the link they are, as a headline in the email does.
  // Table.svelte says when it is held.
  //
  // What Go refuses stays as typed, with the keyboard still in it, and
  // wrong says why under the row, see Table.svelte.
  import { onDestroy, untrack } from "svelte";
  import { errorText } from "../lib/api";
  import { saving } from "../lib/typed";

  let {
    value,
    label,
    placeholder = "",
    save,
    open,
    wrong,
  }: {
    // What stands there.
    value: string;
    // The field's name, for VoiceOver and the app's log.
    label: string;
    placeholder?: string;
    // Saves the words, and ends once the row shows what became of them.
    save: (words: string) => Promise<unknown>;
    open?: () => void;
    wrong: (why: string) => void;
  } = $props();

  let field = $state<HTMLInputElement>();
  let text = $state(untrack(() => value));
  let refused = false;
  let busy = false;

  // The row is read again while the person types, at every source a
  // collection reads, and that never takes their words from under them,
  // nor words that are being saved or were refused.
  const free = () => !busy && !refused && document.activeElement !== field;
  $effect(() => {
    const now = value;
    if (free()) text = now;
  });

  function say(why: string) {
    if (why || refused) wrong(why);
    refused = !!why;
  }
  onDestroy(() => say(""));

  async function leave() {
    // Its start is what names it, so the field left shows that again.
    field?.setSelectionRange(0, 0);
    const words = saving(text, value);
    if (words === null) {
      text = value;
      say("");
      return;
    }
    busy = true;
    try {
      await save(words);
      busy = false;
      say("");
      if (free()) text = value;
    } catch (e) {
      busy = false;
      say(errorText(e));
      // Back to the words, unless the person is typing elsewhere by now.
      if (document.activeElement === document.body) field?.focus();
    }
  }

  function key(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "Enter") {
      e.preventDefault();
      field?.blur();
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      text = value;
      field?.blur();
    }
  }
</script>

<!-- With Cmd held the press is the link's, so it puts no caret here. -->
<input
  bind:this={field}
  class="typed"
  class:leads={!!open}
  type="text"
  spellcheck="false"
  autocomplete="off"
  aria-label={label}
  {placeholder}
  bind:value={text}
  onkeydown={key}
  onblur={leave}
  onmousedown={(e) => open && e.metaKey && e.preventDefault()}
  onclick={(e) => open && e.metaKey && open()}
/>

<style>
  /* The words as the row says them, with no box: as tall as their line,
     so the row keeps its height, and the line under them is drawn over
     the 1 px below. */
  input.typed,
  input.typed:focus-visible {
    box-sizing: border-box;
    display: block;
    width: 100%;
    height: 22px;
    margin: -1px 0;
    padding: 0;
    border: none;
    border-bottom: 1px solid transparent;
    border-radius: 0;
    background: none;
    box-shadow: none;
    outline: none;
    font: inherit;
    line-height: 20px;
    color: inherit;
    text-overflow: ellipsis;
    cursor: text;
  }

  input.typed:focus {
    border-bottom-color: var(--faint);
    color: var(--text);
    text-overflow: clip;
  }

  input.typed::placeholder {
    color: inherit;
  }

  :global(.listing .table.cmd) input.typed.leads:hover {
    cursor: pointer;
    text-decoration: underline;
  }
</style>
