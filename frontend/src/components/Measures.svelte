<script lang="ts">
  // The cards of Performance, one for each part of the app that is
  // measured: its last run or day against what is usual for it, with a bar
  // for each before it, one to look at in the colour of a warning. The card
  // shows the bar the pointer is on, and a press on one opens its run, the
  // slowest of its day where a bar is a day. See lib/performance.ts.
  import Stat from "./Stat.svelte";
  import Stats from "./Stats.svelte";
  import type { Snippet } from "svelte";
  import type { Measure, MeasurePoint } from "../lib/api";
  import { card } from "../lib/performance";

  // why says what a point took longer for, which needs a second line, and first are
  // cards of another kind that stand before these.
  let { label, measures, columns = 4, onopen, why, first }: { label: string; measures: Measure[]; columns?: 1 | 4; onopen: (run: string) => void; why?: (p: MeasurePoint) => string; first?: Snippet } = $props();

  // The bar the pointer is on, by its measure and its place.
  let over = $state({ key: "", i: -1 });
</script>

<Stats {label} {columns}>
  {@render first?.()}
  {#each measures as m (m.key)}
    {const at = $derived(over.key === m.key ? over.i : -1)}
    {const c = $derived(card(m, at, why))}
    <Stat
      label={c.label}
      value={c.value}
      sub={c.sub}
      corner={c.change}
      far={c.far}
      bars={c.bars}
      on={c.bars.length - 1}
      over={at}
      onover={(i) => (over = { key: m.key, i })}
      onpick={(i) => onopen(c.bars[i].run)}
      tall={!!why}
      places={Math.max(7, c.bars.length)}
      says="Run of {c.label}"
    />
  {/each}
</Stats>
