<script lang="ts">
  // Find sources, on Suggested in Collect's place, where what it finds
  // lands, as Tim picked on 12 December 2026, and beside it how the run
  // goes or how the last one ended. It is Collect's twin, the button with
  // its rule and the line before it, read from the one state in
  // lib/finding.svelte.ts. Pressed while it runs it stops, saying
  // Stopping in the frame it was pressed in.
  import Rule from "./Rule.svelte";
  import { finding } from "../lib/finding.svelte";

  const view = $derived(finding.view);
</script>

<span class="status muted num">{view.status}</span>
<button title={view.title} disabled={!view.press} onclick={() => finding.press()}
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
