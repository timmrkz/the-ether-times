<script lang="ts">
  // Find sources, on Suggested in Collect's place, where what it finds
  // lands, as Tim picked on 12 December 2026, and beside it how the run
  // goes or how the last one ended, read from the one state in
  // lib/finding.svelte.ts. Pressed while it runs it stops, saying
  // Stopping in the frame it was pressed in.
  import Run from "./Run.svelte";
  import { finding } from "../lib/finding.svelte";

  const view = $derived(finding.view);
</script>

<Run {view} onpress={() => finding.press()}>{view.status}</Run>
