<script lang="ts">
  import { today } from "../lib/today.svelte";
  import { rowOf } from "../lib/today";
  import Confirm from "./Confirm.svelte";

  // The box that asks before Research or Write at work on a story is
  // stopped, as Tim asked on 16 December 2026. It is asked for on the
  // story's pane and on its mark in a list, where the story need not be
  // the one open, so it names the story, and stands over the workspace
  // once, see Today.
  const asking = $derived(today.asking);
  const headline = $derived(rowOf(today.now, asking?.id ?? null)?.headline);
  // Work that ended meanwhile has nothing left to stop, so the box goes
  // with it.
  $effect(() => {
    if (asking && !(asking.work === "research" ? today.researching : today.redrafting).includes(asking.id)) today.asking = null;
  });
  const keep = () => (today.asking = null);
  function stop() {
    const id = asking?.id;
    keep();
    if (id) void today.stop(id);
  }
</script>

{#if asking}
  <!-- It shows a story's headline, so the log names its buttons by their
       labels alone. -->
  <div class="private" data-private>
    <Confirm title={asking.work === "research" ? "Stop the research?" : "Stop the writing?"} oncancel={keep}>
      {#if headline}<p class="story">{headline}</p>{/if}
      {#if asking.work === "research"}
        <p>It stops at once. What it found in the rounds of reading it finished is kept, and Research goes on from there.</p>
      {:else}
        <p>It stops at once. The drafts being written are thrown away, and the story keeps what it had.</p>
      {/if}
      {#snippet actions()}
        {const work = $derived(asking.work === "research" ? "researching" : "writing")}
        <button data-log="Keep {work}" onclick={keep}>Keep {work}</button>
        <button class="danger" data-log={asking.work === "research" ? "Stop the research" : "Stop the writing"} onclick={stop}>Stop</button>
      {/snippet}
    </Confirm>
  </div>
{/if}

<style>
  .private {
    display: contents;
  }

  .story {
    margin: 0;
    font-family: var(--serif);
    font-size: var(--size-l);
    font-weight: 700;
    line-height: 22px;
    color: var(--text);
    overflow-wrap: anywhere;
  }
</style>
