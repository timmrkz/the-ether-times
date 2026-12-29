<script lang="ts">
  // A source no Collect could read for days, on Overview: since when, what it failed with,
  // what it costs, and the two things to be done about it. "And what are we doing about it?", as the user
  // asked of the list this stands in for, 29 December 2026. The app goes on trying by itself.
  import Needs from "./Needs.svelte";
  import { api, errorText, type LostSource, type PerformancePage } from "../lib/api";
  import { lostSaid } from "../lib/timedruns";
  import { nav } from "../lib/state.svelte";
  import { sourcesShow } from "../lib/sources.svelte";
  import { toasts } from "../lib/toast.svelte";

  let { lost, page, more, paused, onpaused }: { lost: LostSource; page: PerformancePage; more: number; paused: boolean; onpaused: (is: boolean) => void } = $props();

  const says = $derived(lostSaid(lost, page, more));
  let saving = $state(false);
  function turn() {
    saving = true;
    const to = !paused;
    (to ? api.pauseSource(lost.id) : api.resumeSource(lost.id))
      .then(() => onpaused(to))
      .catch((e) => toasts.say("performance", errorText(e), { report: true }))
      .finally(() => (saving = false));
  }
  function open() {
    sourcesShow.tab = paused ? "sources" : "failing";
    nav.go({ name: "sources" });
  }
</script>

<Needs label={paused ? "Paused" : "Needs you"} warn={!paused} head={says.head} more={paused ? "No Collect reads it until you resume it." : says.more} why={paused ? "" : lost.why}>
  <button disabled={saving} onclick={turn}>{paused ? "Resume it" : "Pause it"}</button>
  <button onclick={open}>Open in Sources</button>
</Needs>
