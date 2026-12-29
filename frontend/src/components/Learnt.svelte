<script lang="ts">
  // The tab Progress of Memory: a card for each kind of question, how often the app
  // had it right by itself on what the user pressed, by brief, and how far its
  // lessons are. All of them show the brief the pointer is on, and a click on a bar
  // keeps it, as the cards on Searches and Performance do, and one more click lets
  // it go. See lib/learnt.ts for the words.
  import Info from "./Info.svelte";
  import Stat from "./Stat.svelte";
  import Stats from "./Stats.svelte";
  import type { MemoryLearnt } from "../lib/api";
  import { briefsOf, learntCards } from "../lib/learnt";
  import { shows } from "../lib/shows";

  let { learnt }: { learnt: MemoryLearnt[] } = $props();

  const briefs = $derived(briefsOf(learnt));
  let kept = $state(-1);
  let over = $state(-1);
  const cards = $derived(learntCards(learnt, briefs, over < 0 ? kept : over));
  $effect(() => shows("memory progress", learntCards(learnt, briefs, -1).map((c) => `${c.kind} ${c.value}, ${c.corner}`).join(", ")));
</script>

<div class="learnt">
  <Stats label="What came of your presses">
    {#each cards as c (c.kind)}
      <Stat label={c.label} value={c.value} sub={c.sub} corner={c.corner} bars={c.bars} on={kept} {over} onover={(i) => (over = i)} onpick={(i) => (kept = kept === i ? -1 : i)} says="Brief of {c.label}" pressed info={about} />
      {#snippet about()}<Info label="About {c.label}">{c.about}</Info>{/snippet}
    {/each}
  </Stats>
</div>

<style>
  .learnt {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: var(--under-head) var(--edge) 0;
  }
</style>
