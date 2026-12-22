<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { StoryKind } from "../lib/api";

  // Where a story came from, at the end of its row on Today, in the same
  // colour as the mark at its start, --kind in app.css, so the three tell
  // apart at a glance down the list, as Tim chose on 22 December 2026. It
  // stands still: he tried a bounce and wanted none. The bars take a line
  // near twice as thick, so they carry as much colour as the two that are
  // filled.
  let { kind }: { kind: StoryKind } = $props();

  const kinds: Record<StoryKind, { icon: string; word: string; line?: number }> = {
    news: { icon: "news", word: "News" },
    data: { icon: "data", word: "Data", line: 2.7 },
    bookmark: { icon: "bookmark", word: "Bookmark" },
  };
  const k = $derived(kinds[kind]);
</script>

<span class="kind" role="img" aria-label={k.word}><Icon name={k.icon} size={18} line={k.line} /></span>

<style>
  .kind {
    flex: none;
    color: var(--kind);
  }
</style>
