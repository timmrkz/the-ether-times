<script lang="ts">
  // Find sources, on Suggested in Collect's place, where what it finds
  // lands, as Tim picked on 12 December 2026, and, with line, how the run
  // goes or how the last one ended, under it, read from the one state in
  // lib/finding.svelte.ts. Pressed while it runs it stops, saying
  // Stopping in the frame it was pressed in.
  // On Suggested, compared is what the user added of each search of the
  // comparison, which the line says after the run that asked both ways.
  import Run from "./Run.svelte";
  import type { Comparison } from "../lib/api";
  import { findView } from "../lib/finding";
  import { finding } from "../lib/finding.svelte";

  let { line = false, compared = null }: { line?: boolean; compared?: Comparison | null } = $props();
  const view = $derived(compared ? findView(finding.now, new Date(), compared) : finding.view);
</script>

<Run {view} {line} onpress={() => finding.press()}>{view.status}</Run>
