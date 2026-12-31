<!--
  A sentence of Memory with the words marked that answer the question, in the yellow
  of a search, see mark in app.css. Words selected in it are the answer instead, by
  the page's own selection, so there is nothing to learn: a drag, or a double click
  for one word. See lib/answer.ts.
-->
<script lang="ts">
  import { cut, wholeWords } from "../lib/answer";
  import type { Letters } from "../lib/api";
  import { selectedIn } from "../lib/chosen";

  let { words, at, onmark }: { words: string; at?: Letters; onmark: (at: Letters) => void } = $props();

  let sentence = $state<HTMLElement>();
  const [before, answer, after] = $derived(cut(words, at));

  // Read once the pointer lets go, wherever that is.
  function selected() {
    const span = sentence && selectedIn(sentence);
    const marks = span && wholeWords(words, span);
    if (!marks) return;
    getSelection()?.removeAllRanges();
    onmark(marks);
  }
</script>

<svelte:window onpointerup={selected} />

<h2 class="selectable" bind:this={sentence}>{before}{#if answer}<mark>{answer}</mark>{/if}{after}</h2>
