<script lang="ts">
  // Collect, or, with line, where the collection stands, under it: running with how
  // far it came, or how the last one ended, with the sources that failed.
  // Sources shows it with where it stands, since how a collection ended
  // is said where it was started. It is one component,
  // read from the one state in lib/collecting.svelte.ts. Pressed while it
  // runs it stops, saying Stopping in the frame it was pressed in, see
  // CLAUDE.md.
  import Run from "./Run.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { nav } from "../lib/state.svelte";
  import { sourcesShow } from "../lib/sources.svelte";

  let { line = false }: { line?: boolean } = $props();
  const view = $derived(collecting.view);
</script>

<Run {view} {line} onpress={() => collecting.press()}
  >{view.status}{#if view.failed > 0}, <button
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
    >{/if}</Run
>
