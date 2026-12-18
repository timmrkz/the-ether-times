<!--
  A text with the letters a search in Settings found marked, as Chrome
  marks them in its settings, by the rule that chose what shows, see
  lib/settingsearch.ts and lib/sought.ts. note is for the words behind an
  info mark. Outside a search it is the text alone.
-->
<script lang="ts">
  import { marked } from "../lib/match";
  import { marksOf } from "../lib/settingsearch";
  import { takeSought } from "../lib/sought";

  let { text, note = false }: { text: string; note?: boolean } = $props();

  const sought = takeSought();
  const pieces = $derived.by(() => {
    const { typed, mode } = sought();
    const at = marksOf(text, typed, mode, note);
    return at === null ? [] : marked(text, at);
  });
</script>

{#if pieces.length === 0}{text}{:else}{#each pieces as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{/if}
