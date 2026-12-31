<script lang="ts">
  // What stands in the place of what failed: a page that could not be
  // drawn, see Page.svelte, or read, and a story whose read failed. It
  // says so and why, never as if there were nothing, issue 572: Today
  // said No stories yet and Updates was empty when their read failed.
  // Try again does it anew and says Trying again until that has ended,
  // and Report opens Report a Problem with what failed in it. Both are
  // named for the log, since a story's pane is private.
  import { api } from "../lib/api";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import { reporting } from "../lib/reporting.svelte";
  import Empty from "./Empty.svelte";
  import Rule from "./Rule.svelte";

  // report is what the report says failed, none on the report window's
  // own page, which offers no Report.
  let { head, why, again, report = "" }: { head: string; why: string; again: () => unknown; report?: string } = $props();

  let trying = $state(false);
  async function retry() {
    trying = true;
    await again();
    trying = false;
  }
  const work = new ButtonWork(() => ({ busy: trying, face: trying ? "Trying again" : "Try again" }));
</script>

<Empty {head} line={why}>
  <button data-log="Try again" disabled={trying || work.finishing} onclick={retry}>{work.face}<Rule {...work.rule} /></button>
  {#if report}
    <button data-log="Report" disabled={reporting.open} onclick={() => api.reportAbout(`${report}. ${why}`).catch(() => {})}>Report</button>
  {/if}
</Empty>
