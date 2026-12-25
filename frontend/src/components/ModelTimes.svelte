<script lang="ts">
  // The language model on Performance: which asks its time went into, how
  // fast it writes, how much of a prompt it had read before and how long
  // asks wait for it, and what they waited behind. See
  // lib/performance.ts.
  import Info from "./Info.svelte";
  import Measures from "./Measures.svelte";
  import type { PerformancePage, StepSum } from "../lib/api";
  import { seconds, shares } from "../lib/performance";

  let { page, onopen }: { page: PerformancePage; onopen: (run: string) => void } = $props();

  const measures = $derived(page.measures.filter((m) => m.key === "speed" || m.key === "kept" || m.key === "slot"));
</script>

{#snippet bars(of: StepSum[], none: string)}
  {#each shares(of) as s (s.name)}
    <div class="share">
      <span class="name">{s.name}</span>
      <span class="track"><i style:--bar={s.bar}></i></span>
      <span class="num">{seconds(s.ms)}</span>
      <span class="num muted">{s.part} %</span>
      <span class="num muted times">{s.times === 1 ? "once" : `${s.times.toLocaleString("en-US")} times`}</span>
    </div>
  {:else}
    <p class="muted">{none}</p>
  {/each}
{/snippet}

<div class="model">
  <div class="lists">
    <section class="card" aria-label="What its time goes into">
      <h2>What its time goes into<Info label="What its time goes into">Reading the prompt and writing the answer, by what was asked, without the wait before it. Two asks at once count both.</Info></h2>
      {@render bars(page.asks, "Nothing was asked of it in these days.")}
    </section>
    <section class="card" aria-label="What asks waited behind">
      <h2>What asks waited behind<Info label="What asks waited behind">The language model answers two asks at a time on this Mac. A third waits until one is done, and this is whose they were.</Info></h2>
      {@render bars(page.behind, "No ask had to wait for another.")}
    </section>
  </div>
  <div class="cards"><Measures label="The language model" {measures} columns={1} {onopen} /></div>
</div>

<style>
  .model {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(280px, 340px);
    gap: var(--gap);
    align-items: start;
  }

  .lists {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  .card {
    background: var(--ink-2);
    border-radius: 10px;
    padding: 14px 18px 12px;
    overflow: visible;
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 4px;
    height: 20px;
    margin-bottom: 8px;
    font-size: var(--size-m);
    font-weight: 600;
  }

  .share {
    display: grid;
    grid-template-columns: minmax(8em, 17em) minmax(0, 1fr) 5.5em 3em 6em;
    align-items: center;
    column-gap: var(--gap);
    height: 26px;
  }

  .share > .num {
    text-align: right;
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .track i {
    display: block;
    width: max(2px, round(calc(var(--bar) * 100%), 1px));
    height: 10px;
    border-radius: 0 3px 3px 0;
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  @container page (width < 900px) {
    .model {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  @container page (width < 620px) {
    .share {
      grid-template-columns: minmax(8em, 17em) minmax(0, 1fr) 5.5em 3em;
    }

    .times {
      display: none;
    }
  }
</style>
