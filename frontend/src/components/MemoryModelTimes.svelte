<script lang="ts">
  // The memory of words on Performance, as the user asked on 1 January 2027: "how
  // much more efficient is this memory model compared to a normal large language
  // model and the way the app worked so far?" A card for each thing it does, over
  // the runs, and under them what it takes beside the language model. What was not
  // timed yet says so. See lib/performance.ts.
  import Info from "./Info.svelte";
  import Measures from "./Measures.svelte";
  import type { PerformancePage } from "../lib/api";
  import { models } from "../lib/downloads.svelte";
  import { besideTheModel, ofTheMemory } from "../lib/performance";

  let { page, onopen }: { page: PerformancePage; onopen: (run: string) => void } = $props();

  const measures = $derived(page.measures.filter((m) => ofTheMemory.includes(m.key)));
  const rows = $derived(besideTheModel(page, models.state?.language.find((m) => m.inUse)));
</script>

{#snippet cell(says: string)}
  <span role="cell" class={{ muted: !says }}>{says || "Not timed yet"}</span>
{/snippet}

<Measures label="The memory model" {measures} {onopen} />
<section class="card" aria-label="Beside the language model">
  <h2>Beside the language model</h2>
  <div role="table" aria-label="The memory model beside the language model">
    <div class="row head muted" role="row">
      <span role="columnheader"></span>
      <span role="columnheader">Memory model</span>
      <span role="columnheader">Language model, as the app works today</span>
    </div>
    {#each rows as r (r.name)}
      <div class="row" role="row">
        <span class="name" role="rowheader">{r.name}<Info label={r.name}>{r.why}</Info></span>
        {@render cell(r.memory)}
        {@render cell(r.language)}
      </div>
    {/each}
  </div>
</section>

<style>
  .card {
    flex: none;
    background: var(--ink-2);
    border-radius: 10px;
    padding: 14px 18px 12px;
  }

  h2 {
    height: 20px;
    margin-bottom: 8px;
    font-size: var(--size-m);
    font-weight: 600;
  }

  .row {
    display: grid;
    grid-template-columns: minmax(0, 4fr) minmax(0, 5fr) minmax(0, 5fr);
    align-items: center;
    column-gap: var(--gap);
    min-height: 32px;
    font-variant-numeric: tabular-nums;
  }

  .row + .row {
    border-top: var(--line-w) solid var(--line);
  }

  .head {
    font-size: var(--size-s);
    min-height: 24px;
  }

  .name {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  @container page (width < 620px) {
    .row {
      padding: 6px 0;
      align-items: start;
    }
  }
</style>
