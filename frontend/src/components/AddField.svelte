<script lang="ts" generics="A extends Added">
  // The field over a table that finds a row and adds what is pasted, one
  // on Sources and on Tags, so a list of links pasted does the same on
  // both, as Tim asked on 21 and 22 December 2026. Return adds: what was
  // added takes the words out of the field, a link refused stays in it
  // with why, and Undo beside several takes back what they added. What a
  // link is and what is added is Go's to say, see AddSources and AddTags.
  import Info from "./Info.svelte";
  import SearchField from "./SearchField.svelte";
  import { addedProblem, oneLine } from "../lib/added";
  import { errorText, type Added } from "../lib/api";
  import { narrowed } from "../lib/narrow";

  let {
    typed = $bindable(),
    field = $bindable(),
    label,
    placeholder,
    one,
    many,
    add,
    added,
    undo,
  }: {
    typed: string;
    field?: HTMLInputElement;
    label: string;
    placeholder: string;
    // What the field says of one that was there already, and of several.
    one: string;
    many: string;
    add: (text: string) => Promise<A>;
    // What the page does once Go answered, and takes back after Undo.
    added: (r: A) => void;
    undo: (r: A) => void;
  } = $props();

  let problem = $state("");
  let adding = $state(false);
  // What the last paste of several links added, for Undo.
  let pasted = $state.raw<A | null>(null);

  // A search for a value, kind:forum or health:paused, only narrows the
  // rows, as words do, and adds nothing.
  function take() {
    const text = typed.trim();
    if (!text || adding || narrowed(text)) return;
    adding = true;
    problem = "";
    add(text)
      .then((r) => {
        typed = r.left;
        problem = addedProblem(r, one, many);
        pasted = r.added > 1 ? r : null;
        added(r);
      })
      .catch((e) => (problem = errorText(e)))
      .finally(() => (adding = false));
  }

  function takeBack() {
    const r = pasted;
    pasted = null;
    if (r) undo(r);
  }

  // A paste of several lines lands on one line, its lines parted by a
  // space, see oneLine.
  function paste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData("text/plain") ?? "";
    const input = e.currentTarget as HTMLInputElement;
    if (!/[\r\n]/.test(text)) return;
    e.preventDefault();
    input.setRangeText(oneLine(text), input.selectionStart ?? input.value.length, input.selectionEnd ?? input.value.length, "end");
    typed = input.value;
    problem = "";
  }
</script>

<span class={["field", { wrong: !!problem }]}>
  <SearchField
    framed
    bind:value={typed}
    bind:field
    aria-label={label}
    {placeholder}
    readonly={adding}
    oninput={() => ((problem = ""), (pasted = null))}
    onpaste={paste}
    onkeydown={(e: KeyboardEvent) => e.key === "Enter" && take()}
  >
    {#if adding}<span class="muted">Adding</span>{:else}
      {#if pasted}<span class="muted">Added {pasted.added}</span><button class="quiet back" onclick={takeBack}>Undo</button>{/if}
      {#if problem}<span class="problem">{problem}</span><Info label="Why it was not added" side="left">{problem}</Info>{/if}
    {/if}
  </SearchField>
</span>
