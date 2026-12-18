<!--
  A text with the letters that answer a search marked, as Chrome marks
  them in its settings, see lib/match.ts. held marks only where the text
  holds what was typed as it stands, for the words behind an info mark.
  With nothing typed it is the text alone.
-->
<script lang="ts">
  import { heldAt, marked, matchedAt } from "../lib/match";

  let { text, typed = "", held = false }: { text: string; typed?: string; held?: boolean } = $props();

  const pieces = $derived(typed.trim() === "" ? [] : marked(text, held ? heldAt(text, typed) : matchedAt(text, typed)));
</script>

{#if pieces.length === 0}{text}{:else}{#each pieces as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{/if}
