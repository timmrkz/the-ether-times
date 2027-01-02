<script lang="ts">
  // What memory told of past stories, in the Laboratory, as the user asked on 2
  // January 2027: the story picked in one row over all of it, and under it every
  // version side by side, so they are compared without scrolling. A column for
  // the new memory, one for the memory before and one for what the user sent.
  // The writer's paragraphs stand first, each cell saying the memory and the
  // model it came from, and under them what each memory told alone, which is all
  // the writer was handed. The light of the memory before, LightPlay.svelte, has
  // the same room behind the second of two tabs. What the test does is behind
  // the mark at the end of the row, and J and K go to the next story and the one before.
  import type { LabOutcome, LabTest } from "../lib/api";
  import { asleep, keysElsewhere, pressedAlone } from "../lib/keys";
  import { together, versions } from "../lib/laboratory";
  import { shows } from "../lib/shows";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import LightPlay from "./LightPlay.svelte";
  import Pick from "./Pick.svelte";
  import Tabs from "./Tabs.svelte";

  let { test, cases }: { test: LabTest; cases: LabOutcome[] } = $props();

  let here = $state<HTMLElement>();
  let picked = $state(0);
  let view = $state<"texts" | "light">("texts");
  const told = $derived(cases.find((c) => c.no === picked) ?? cases.find((c) => c.light) ?? cases[0]);
  const at = $derived(cases.indexOf(told));
  const light = $derived(told?.light);
  $effect(() => shows("story told by light", told ? `case ${told.no}, ${view}` : "none"));

  function go(by: number) {
    const to = cases[at + by];
    if (to) picked = to.no;
  }
  function key(e: KeyboardEvent) {
    const by = { j: 1, k: -1 }[e.key];
    if (e.defaultPrevented || !by || !pressedAlone(e) || keysElsewhere() || asleep(here)) return;
    e.preventDefault();
    go(by);
  }
</script>

<svelte:window onkeydown={key} />

{#snippet cell(head: string, text: string, none: string, place = "")}
  <section class={["card", place]}>
    <h3>{head}</h3>
    {#if text}<p>{text}</p>{:else}<p class="muted">{none}</p>{/if}
  </section>
{/snippet}

<div class="lights" bind:this={here}>
  {#if told}
    <div class="row">
      <button class="icon" aria-label="Story before" disabled={at <= 0} onclick={() => go(-1)}><Icon name="back-day" /></button>
      <button class="icon" aria-label="Next story" disabled={at >= cases.length - 1} onclick={() => go(1)}><Icon name="next-day" /></button>
      <span class="story" data-private>
        <Pick private label="Story" value={String(told.no)} options={cases.map((c, i) => ({ value: String(c.no), label: `${i + 1}. ${c.headline}` }))} onpick={(no) => (picked = Number(no))} />
      </span>
      <span><Tabs label="View" tabs={[{ value: "texts", label: "Side by side" }, { value: "light", label: "Light of the old memory" }]} value={view} onpick={(v) => (view = v)} /></span>
      <Info label="What the test does">{test.does}</Info>
    </div>
  {/if}
  {#if light && view === "light"}
    <div class="played">{#key told.no}<LightPlay {light} />{/key}</div>
  {:else if light}
    {const wrote = $derived(versions(test, told))}
    <div class="texts" style:--writers={wrote.length} data-private>
      {#each wrote as v, i (i)}
        {@render cell(`New memory + ${v.writer}`, v.anew, "Not written", "first")}
        {@render cell(`Old memory + ${v.writer}`, v.old, "Not written", "second")}
      {/each}
      <section class="card first">
        <h3>New memory alone{#if light.anew?.length}<span class="muted num">{together(light.anew)} % of a line stands in one sentence</span>{/if}</h3>
        {#each light.anew ?? [] as l, i (i)}<p>{l.line}</p>{:else}<p class="muted">It told nothing</p>{/each}
      </section>
      <section class="card second">
        <h3>Old memory alone{#if light.steps.length}<span class="muted num">{together(light.steps)} % of a line stands in one sentence</span>{/if}</h3>
        {#each light.steps as l, i (i)}<p>{l.line}</p>{:else}<p class="muted">It told nothing</p>{/each}
      </section>
      {@render cell("What you sent", light.sent ?? "", "It did not go out", "sent")}
    </div>
  {:else if told}
    <p class="card muted" data-private>{told.why || "The light told nothing of this story"}</p>
  {/if}
</div>

<style>
  .lights {
    display: grid;
    grid-template-rows: auto minmax(0, 1fr);
    gap: var(--gap);
    flex: 1;
    min-height: 0;
  }

  .row {
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .story {
    flex: 1;
    min-width: 0;
  }

  /* The writer's paragraphs are as tall as their words, and what each memory
     told has the rest of the window. A text too long for its place scrolls in
     it, so the page never does. */
  .texts {
    display: grid;
    grid-template-columns: minmax(0, 6fr) minmax(0, 5fr) minmax(0, 3fr);
    grid-template-rows: repeat(var(--writers), fit-content(60%)) minmax(0, 1fr);
    gap: var(--gap);
    min-height: 0;
    user-select: text;
  }

  .first {
    grid-column: 1;
  }

  .second {
    grid-column: 2;
  }

  .sent {
    grid-row: 1 / -1;
    grid-column: 3;
  }

  .card {
    display: grid;
    align-content: start;
    gap: 2px;
    min-width: 0;
    min-height: 0;
    padding: 12px 14px;
    overflow: hidden auto;
    border-radius: 10px;
    background: var(--ink-2);
  }

  h3 {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    column-gap: var(--gap);
    font-size: var(--size-m);
    font-weight: 600;
  }

  h3 span {
    font-size: var(--size-s);
    font-weight: 400;
  }

  .played {
    display: grid;
    min-height: 0;
  }

  @media (max-width: 900px) {
    .row {
      flex-wrap: wrap;
    }

    .story {
      flex-basis: 60%;
    }
  }
</style>
