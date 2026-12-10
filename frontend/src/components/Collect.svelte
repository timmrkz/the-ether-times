<script lang="ts">
  // Collect, and beside it where the collection stands: running with how
  // far it came, or how the last one ended, with the sources that failed.
  // Today and Sources both show it with where it stands, since how a
  // collection ended is said where it was started. It is one component,
  // read from the one state in lib/collecting.svelte.ts. Pressed while it
  // runs it stops, saying Stopping in the frame it was pressed in, see
  // CLAUDE.md.
  import Rule from "./Rule.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { nav } from "../lib/state.svelte";
  import { sourcesShow } from "../lib/sources.svelte";

  const view = $derived(collecting.view);
</script>

<span class="status muted num">
  {view.status}{#if view.failed > 0}, <button
      class="link"
      title="Open Sources at the sources that failed"
      onclick={() => {
        sourcesShow.tab = "failing";
        nav.go({ name: "sources" });
      }}>{view.failed === 1 ? "1 source failed" : `${view.failed} sources failed`}</button
    >{/if}{#if view.noModel}, <button
      class="link"
      title="The stories were grouped, and not judged, since there is no language model yet. Open Settings to download it"
      onclick={() => nav.go({ name: "settings" })}>not judged</button
    >{/if}
</span>
<button title={view.title} disabled={!view.press} onclick={() => collecting.press()}
  >{view.button}<Rule on={view.busy} fraction={view.fraction} /></button
>

<style>
  .status {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
