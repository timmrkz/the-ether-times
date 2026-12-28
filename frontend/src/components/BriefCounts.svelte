<script lang="ts">
  // The tab Briefs of Performance: how good the briefs that went out are,
  // eight cards with a bar a brief. All of them show the brief the pointer
  // is on, and a click on a bar keeps it, as the cards of the open questions
  // on Searches do, the way the user picked on 24 December 2026. Under them
  // the stories of the brief kept, which the cards are counted from. No
  // number has a colour: what is good is the user's to say. A click on a
  // kind, an area or a headline kept shows the stories that say it alone,
  // in the search of the page. See
  // lib/briefquality.ts for the words and internal/quality for the numbers.
  import Info from "./Info.svelte";
  import Stat from "./Stat.svelte";
  import Stats from "./Stats.svelte";
  import Table from "./Table.svelte";
  import ValuePill from "./ValuePill.svelte";
  import type { BriefQuality } from "../lib/api";
  import { briefAt, cards, columns, headlineSaid, headOf, kindSaid, shownStories, toldSaid } from "../lib/briefquality";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  let { counted, picked, typed = $bindable(), onpick }: { counted: BriefQuality; picked: string; typed: string; onpick: (id: string) => void } = $props();

  const briefs = $derived(counted.briefs);
  const at = $derived(briefAt(briefs, picked));
  const kept = $derived(briefs[at]);
  // The brief the pointer is on, by its place, -1 while it is on none.
  let over = $state(-1);
  const shown = $derived(over < 0 || over >= briefs.length ? at : over);

  const sorting = new Sorting("counted", { key: "changed", down: true });
  $effect(() => shows("brief counted", `${kept.id}, ${counted.measures.map((m) => `${m.key} ${m.points[at].value.toFixed(1)} of ${m.points[at].of}`).join(", ")}`));
</script>

<Stats label="How good the briefs are">
  {#each cards(counted, shown) as c (c.key)}
    <Stat
      label={c.label}
      value={c.value}
      sub={c.sub}
      legend={c.legend}
      corner={c.corner}
      bars={c.bars}
      on={at}
      {over}
      onover={(i) => (over = i)}
      onpick={(i) => onpick(briefs[i].id)}
      places={Math.max(7, briefs.length)}
      says="Brief of {c.label}"
      pressed
      info={c.info ? about : undefined}
    />
    {#snippet about()}<Info label="About {c.label}">{c.info}</Info>{/snippet}
  {/each}
</Stats>
<h2>{headOf(kept)}</h2>
<Table columns={columns(kept)} rows={shownStories(kept.stories, typed)} keyOf={(s) => s.id} {sorting} {typed} left={() => undefined} says="Words changed is of the words of the blurb that went out. Put right is of the sentences the fact check read in every draft of the story.">
  {#snippet room()}{/snippet}
  {#snippet acts()}{/snippet}
  {#snippet cells(s)}
    <td class="name"><span class="line" data-private>{s.headline}</span></td>
    <td class="muted"><ValuePill of="kind" value={kindSaid(s)} bind:typed /></td>
    <td class="muted">{#if s.area}<ValuePill of="area" value={s.area} bind:typed />{:else}—{/if}</td>
    <td class="muted"><span class="line" data-private>{s.from || "—"}</span></td>
    <td class="muted"><span class="line" data-private>{toldSaid(s, kept) || "—"}</span></td>
    <td class="muted">{#if s.edit}<ValuePill of="headline" value={headlineSaid(s)} bind:typed />{:else}—{/if}</td>
    <td class="n num">{s.edit ? `${s.edit.changed} of ${s.edit.words}` : "—"}</td>
    <td class="n num">{s.checked ? `${s.mended} of ${s.checked}` : "—"}</td>
  {/snippet}
</Table>

<style>
  h2 {
    font-size: var(--size-l);
    font-weight: 600;
  }
</style>
