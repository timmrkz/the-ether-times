<script lang="ts">
  // What the app learns of how the stories it told belong together: two stories
  // and one question, as the user laid it out on 28 December 2026, "It's very
  // simple", and beside it what it learned, from the daily work first and from
  // the answers. What the app had guessed is said only once the answer is in,
  // so it sways none. See docs/decisions/2026-12-28-a-memory-of-links.md.
  import type { MemoryShown } from "../lib/api";
  import { knows, lastSaid, NO, nothing, proofSaid, share, ways, YES, type MemoryTab, type Way } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { dayOfBrief } from "../lib/research";
  import { Sorting } from "../lib/sorting.svelte";
  import type { Column } from "../lib/table";
  import Empty from "./Empty.svelte";
  import Failed from "./Failed.svelte";
  import Info from "./Info.svelte";
  import Table from "./Table.svelte";

  let { tab }: { tab: MemoryTab } = $props();

  const now = $derived(memory.now);
  const next = $derived(now?.next);
  const sorting = new Sorting("memory", { key: "right", down: false });
  const columns: Column<Way>[] = [
    { key: "name", label: "How it guesses", share: 40, least: 12, words: (w) => w.name },
    { key: "right", label: "Right", share: 20, fit: true, n: true, given: true, amount: (w) => w.right },
    { key: "found", label: "Chapters found", share: 20, fit: true, n: true, given: true, amount: (w) => w.found },
    { key: "let_in", label: "Others let in", share: 20, fit: true, n: true, given: true, amount: (w) => w.let_in },
  ];

  $effect(() => void memory.open());
</script>

{#snippet card(when: string, s: MemoryShown)}
  <article class="card">
    <span class="muted num">{when}, {dayOfBrief(s.brief)}</span>
    <h2>{s.headline}</h2>
    <p>{s.blurb}</p>
  </article>
{/snippet}

{#snippet failed(why: string)}
  <Failed head="The app could not read your briefs" {why} again={memory.open} report="The Laboratory could not read the briefs" />
{/snippet}

{#if now && !now.read}
  {#if now.error}
    {@render failed(now.error)}
  {:else}
    <Empty {...nothing(now)} />
  {/if}
{:else if now && tab === "storyline"}
  {#if next}
    <div class="says">
      <h1>Does the later story continue the earlier one?</h1>
      <button onclick={() => void memory.say(next.key, NO)}>No</button>
      <button onclick={() => void memory.say(next.key, YES)}>Yes</button>
    </div>
    <div class="cards" data-private>
      {@render card("Earlier", next.earlier)}
      {@render card("Later", next.later)}
    </div>
  {:else if now.error}
    {@render failed(now.error)}
  {:else}
    <Empty {...nothing(now)} />
  {/if}
  {#if now.last}
    {@const last = now.last}
    {@const said = lastSaid(last)}
    <div class="last">
      <span class="muted" data-private>{said.did} <span class="guess" class:same={said.same}>{said.guessed}</span></span>
      <button onclick={() => void memory.say(last.key, 0)}>Undo</button>
    </div>
  {/if}
{:else if now}
  {@const score = now.score}
  <div class="proof">
    <div class="verdict">
      <p>{proofSaid(now)}</p>
      <p class="muted">{knows(now)}</p>
    </div>
    <Info label="How it is proven" side="left"
      >The app guesses before you answer, the way Today does it now and with what it learned, each time only from what you had told by that day. Where the two differ, your answer says which was right, once for each storyline. It learns once what it learned is right so often that a coin would manage that one time in 200.</Info
    >
  </div>
  <Table {columns} rows={ways(now)} keyOf={(w) => w.key} of={(w) => `way ${w.key}`} {sorting} left={() => undefined} says="Of the pairs of stories you answered, before you had seen the app's guess.">
    {#snippet room()}{/snippet}
    {#snippet acts()}{/snippet}
    {#snippet cells(w)}
      <td class="name">{w.name}</td>
      <td class="n num">{share(w.right, score.said)}</td>
      <td class="n num">{share(w.found, score.yes)}</td>
      <td class="n num">{share(w.let_in, score.said - score.yes)}</td>
    {/snippet}
  </Table>
{/if}

<style>
  .says,
  .last,
  .proof {
    flex: none;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  h1 {
    flex: 1;
    font-size: var(--size-xl);
    font-weight: 600;
  }

  /* Two in a row, and one under the other where the window is narrow. */
  .cards {
    flex: 0 1 auto;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, max(320px, 40%)), 1fr));
    gap: var(--gap);
    overflow: auto;
  }

  .card {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 18px 20px;
    border-radius: 10px;
    background: var(--ink-2);
  }

  h2 {
    font-family: var(--serif);
    font-size: var(--size-xl);
    line-height: 28px;
    font-weight: 700;
    overflow-wrap: anywhere;
  }

  .card p {
    font-size: var(--size-l);
    line-height: 24px;
  }

  .guess {
    color: var(--err);
    font-weight: 600;
  }

  .guess.same {
    color: var(--ok);
  }

  .verdict {
    flex: 1;
    display: grid;
    gap: 4px;
  }

  .verdict p:first-child {
    font-weight: 600;
  }
</style>
