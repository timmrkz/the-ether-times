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
  // A click on it shows the stories of its kind alone, see Today. It is
  // no button of its own: it stands in the row, which is one, and a second
  // for each row would be three hundred more to draw.
  //
  // With no kind it draws nothing on screen but holds the three icons,
  // once for the page, which every row then points at. Built anew for each
  // row they took as long as the rest of a list of 300 rows.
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
    /* A round of 30 px to press, which takes only the icon's 18 px of
       the row, so the headline ends where it did. */
    box-sizing: content-box;
    padding: 6px;
    margin: -6px;
    border-radius: 50%;
  }

  /* A faint round under the hand and while its kind is the one shown, as
     a kind on Sources has a pill. --lift lies over whatever the row wears,
     its own under the hand and its face when open. The list says once that
     it shows one kind, .one-kind, since then every row is of it. */
  .kind:hover,
  :global(.one-kind) .kind {
    background: var(--lift);
  }

  .held {
    position: absolute;
  }
</style>
