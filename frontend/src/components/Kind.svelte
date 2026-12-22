<script lang="ts" module>
  import type { StoryKind } from "../lib/api";

  // The icon of each kind and its word. The bars take a line near twice
  // as thick, so they carry as much colour as the two that are filled.
  const kinds: Record<StoryKind, { icon: string; word: string; line?: number }> = {
    news: { icon: "news", word: "News" },
    data: { icon: "data", word: "Data", line: 2.7 },
    bookmark: { icon: "bookmark", word: "Bookmark" },
  };
</script>

<script lang="ts">
  import Icon from "./Icon.svelte";

  // Where a story came from, at the end of its row on Today, in the same
  // colour as the mark at its start, --kind in app.css, so the three tell
  // apart at a glance down the list, as Tim chose on 22 December 2026. It
  // stands still: he tried a bounce and wanted none.
  //
  // With no kind it draws nothing on screen but holds the three icons,
  // once for the page, which every row then points at. Built anew for each
  // row they took half as long as the rest of a list of 300 rows.
  let { kind }: { kind?: StoryKind } = $props();
</script>

{#if kind}
  <svg class="kind" width="18" height="18" role="img" aria-label={kinds[kind].word}><use href="#kind-{kind}" /></svg>
{:else}
  <svg class="held" width="0" height="0" aria-hidden="true">
    {#each Object.entries(kinds) as [k, { icon, line }] (k)}<g id="kind-{k}"><Icon name={icon} size={18} {line} /></g>{/each}
  </svg>
{/if}

<style>
  .kind {
    display: block;
    flex: none;
    color: var(--kind);
  }

  .held {
    position: absolute;
  }
</style>
