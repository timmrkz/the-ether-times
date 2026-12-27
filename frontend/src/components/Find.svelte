<script lang="ts">
  // Find sources, on every tab of Sources, where what it finds lands, on
  // Suggested, and nowhere else, as the user chose on 27 December 2026
  // when it stood on Searches too, and, with line, how the run goes or
  // how the last one ended, under it, read from the one state in
  // lib/finding.svelte.ts. Pressed while it runs it stops, saying
  // Stopping in the frame it was pressed in.
  import Run from "./Run.svelte";
  import { finding } from "../lib/finding.svelte";

  let { line = false }: { line?: boolean } = $props();
</script>

<Run view={finding.view} {line} onpress={() => finding.press()}>{finding.view.status}</Run>
