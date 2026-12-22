<script lang="ts">
  // A page of the app, or the report window's one, that says so in its
  // place when it fails while it is drawn. Without it Svelte takes the
  // page away and leaves nothing: Tim opened Searches on 22 December 2026
  // and it was empty, with no word of why but a line in the log, issue
  // 446. The sidebar and the toasts are outside it and carry on. Try
  // again draws the page anew, from what Go says now. A new page starts
  // whole, so what draws this keys it on the page shown.
  import type { Snippet } from "svelte";
  import { api, errorText } from "../lib/api";
  import { reporting } from "../lib/reporting.svelte";
  import { said, text } from "../lib/said";
  import Empty from "./Empty.svelte";

  // name is the page as the sidebar names it. The report window's page
  // offers no Report, since that is the page that failed.
  let { name, report = true, children }: { name: string; report?: boolean; children: Snippet } = $props();

  // Svelte hands the error here in place of the window, so the line the
  // window's own listener would write is written here, see lib/said.ts.
  function log(e: unknown) {
    said(`page: ${name} could not be drawn: ${text([e])}`, { level: "error" });
  }
</script>

<svelte:boundary onerror={log}>
  {@render children()}

  {#snippet failed(e, again)}
    <Empty head="Could not draw {name}" line={errorText(e)}>
      <button onclick={again}>Try again</button>
      {#if report}
        <button disabled={reporting.open} onclick={() => api.reportAbout(`${name} could not be drawn. ${errorText(e)}`).catch(() => {})}>Report</button>
      {/if}
    </Empty>
  {/snippet}
</svelte:boundary>
