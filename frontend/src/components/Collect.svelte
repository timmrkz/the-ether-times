<script lang="ts">
  // Collect, and beside it where the collection stands: running with how
  // far it came, or how the last one ended, with the sources that failed.
  // Today and Sources both show it, so it is one component, read from the
  // one state in lib/collecting.svelte.ts. Pressed while it runs it stops,
  // saying Stopping in the frame it was pressed in, see CLAUDE.md.
  import Busy from "./Busy.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { nav } from "../lib/state.svelte";
  import { sourcesShow } from "../lib/sources.svelte";

  // status off leaves the words out, where the page says it in its rows.
  let { status = true }: { status?: boolean } = $props();
  const view = $derived(collecting.view);
</script>

{#if status}<span class="status muted num">
  {view.status}{#if view.failed > 0}, <button
      class="link"
      title="Open Sources at the sources that failed"
      onclick={() => {
        sourcesShow.tab = "failing";
        nav.go({ name: "sources" });
      }}>{view.failed === 1 ? "1 source failed" : `${view.failed} sources failed`}</button
    >{/if}
</span>{/if}
<button title={view.title} disabled={!view.press} onclick={() => collecting.press()}
  >{#if view.busy}<Busy fraction={view.fraction} />{/if}{view.button}</button
>

<style>
  .status {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
