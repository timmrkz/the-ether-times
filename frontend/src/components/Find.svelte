<script lang="ts">
  // Find sources, on Suggested in Collect's place, where what it finds
  // lands, as Tim picked on 12 December 2026, and, with line, how the run
  // goes or how the last one ended, under it, read from the one state in
  // lib/finding.svelte.ts. Pressed while it runs it stops, saying
  // Stopping in the frame it was pressed in. On Searches it says Find
  // alone, and the sidebar's pulse is on the page it was pressed on, as
  // Tim asked on 24 December 2026.
  import Run from "./Run.svelte";
  import { short } from "../lib/finding";
  import { finding } from "../lib/finding.svelte";

  let { line = false, from = "sources" }: { line?: boolean; from?: "sources" | "searches" } = $props();
  const view = $derived(from === "searches" ? short(finding.view) : finding.view);
</script>

<Run {view} {line} onpress={() => finding.press(from)}>{view.status}</Run>
