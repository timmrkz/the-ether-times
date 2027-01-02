<script lang="ts">
  // What memory told of past stories, in the Laboratory: the stories on the
  // left, and of the one picked what the web of words alone told, each line with
  // how much of it one sentence has. Beside it stands what the memory before
  // told, and its light going through both spaces: the first blurb and the
  // writer's paragraph of it, under the name of the model that wrote it and
  // beside that of another model, the same out of whole sentences, and what the
  // user sent. LightPlay.svelte plays it, as on Memory. The user asked for it on 1 January 2027, "so
  // that we can try out the whole thing in its rough shape".
  import type { LabOutcome, LabTest } from "../lib/api";
  import { paragraphs, type Paragraph } from "../lib/laboratory";
  import { shows } from "../lib/shows";
  import LightPlay from "./LightPlay.svelte";

  let { test, cases }: { test: LabTest; cases: LabOutcome[] } = $props();

  let picked = $state(0);
  const told = $derived(cases.find((c) => c.no === picked) ?? cases.find((c) => c.light) ?? cases[0]);
  const light = $derived(told?.light);
  const wrote = $derived(told && paragraphs(test, told));
  $effect(() => shows("story told by light", told ? `case ${told.no}` : "none"));
</script>

{#snippet text(head: string, first: string, written: Paragraph[])}
  <section class="card">
    <h3>{head}</h3>
    <p class="muted">{first || "The light told nothing"}</p>
    {#each written as by, i (i)}
      <h3>{by.head}</h3>
      <p>{by.text}</p>
    {/each}
  </section>
{/snippet}

<div class="lights">
  <ul class="stories" aria-label="Stories told">
    {#each cases as c (c.no)}
      <li>
        <button class={{ item: true, story: true, on: c.no === told?.no }} aria-pressed={c.no === told?.no} data-log={`case ${c.no}`} onclick={() => (picked = c.no)}>
          <span class="lines" data-private>{c.headline}</span>
        </button>
      </li>
    {/each}
  </ul>
  {#if light && wrote}
    <div class="told">
      <div class="texts" data-private>
        {#if light.anew}
          <section class="card">
            <h3>New: the web of words alone</h3>
            {#each light.anew as l, i (i)}
              <p>{l.line} <span class="muted num">{l.near ?? 0} of {l.says ?? 0} words in one sentence</span></p>
            {:else}
              <p class="muted">The web told nothing</p>
            {/each}
          </section>
        {/if}
        {@render text(light.anew ? "Before: from the words" : "From the words", light.blurb, wrote.words)}
        {@render text("In the articles' own sentences", light.sentences, wrote.sentences)}
        <section class="card"><h3>What you sent</h3><p>{light.sent || "It did not go out"}</p></section>
      </div>
      <div class="played">{#key told.no}<LightPlay {light} />{/key}</div>
    </div>
  {:else if told}
    <p class="card muted" data-private>{told.why || "The light told nothing of this story"}</p>
  {/if}
</div>

<style>
  .lights {
    display: grid;
    grid-template-columns: minmax(180px, 260px) minmax(0, 1fr);
    gap: var(--gap);
    flex: 1;
    min-height: 0;
  }

  .stories {
    display: grid;
    align-content: start;
    margin: 0;
    padding: 0;
    overflow: hidden auto;
    border-radius: 10px;
    background: var(--ink-2);
    list-style: none;
  }

  .story {
    display: grid;
    gap: 2px;
    height: auto;
    width: 100%;
    padding: 10px 14px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }

  .story.on,
  .story:hover {
    background: var(--ink-3);
  }

  .told {
    display: grid;
    /* A card hides what runs over it, so without this its row would shrink. */
    grid-auto-rows: max-content;
    align-content: start;
    gap: var(--gap);
    min-width: 0;
    overflow: hidden auto;
    border-radius: 10px;
  }

  .played {
    display: grid;
    height: round(clamp(460px, 76dvh, 1000px), 1px);
  }

  .card {
    display: grid;
    align-content: start;
    gap: 6px;
    min-width: 0;
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--ink-2);
  }

  h3 {
    font-size: var(--size-m);
    font-weight: 600;
  }

  .texts {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    gap: var(--gap);
    user-select: text;
  }

  .lines {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    white-space: normal;
  }

  @media (max-width: 900px) {
    .lights {
      grid-template-columns: minmax(0, 1fr);
      overflow: hidden auto;
    }

    .stories,
    .told {
      overflow: visible;
    }
  }
</style>
