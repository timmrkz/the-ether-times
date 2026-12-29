<script lang="ts">
  // A source no Collect could read for days, on Overview: since when, what it costs, and
  // the two things to be done about it. "And what are we doing about it?", as the user
  // asked of the list this stands in for, 29 December 2026. The app goes on trying by itself.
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

<section class="lost" aria-label="Needs you">
  <p class="label muted"><span class="dot" class:warn={!paused}></span>{paused ? "Paused" : "Needs you"}</p>
  <h2>{says.head}</h2>
  <p class="more muted num">{paused ? "No Collect reads it until you resume it." : says.more}</p>
  <div class="does">
    <button disabled={saving} onclick={turn}>{paused ? "Resume it" : "Pause it"}</button>
    <button onclick={open}>Open in Sources</button>
  </div>
</section>

<style>
  .lost {
    display: flex;
    flex-direction: column;
    padding: 14px 18px 12px;
    border-radius: 10px;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
  }

  .label {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 16px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  h2 {
    margin-top: 4px;
    font-size: var(--size-m);
    font-weight: 600;
    line-height: 20px;
    overflow-wrap: anywhere;
  }

  .more {
    margin: 4px 0 10px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  .does {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: auto;
  }
</style>
