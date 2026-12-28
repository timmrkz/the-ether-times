<script lang="ts">
  // One of the things the app learns, a question and what is needed to
  // answer it and no more, as the user laid them out on 28 December 2026: "that
  // the app can try itself, that I can help steer. It's very simple." What the
  // app had guessed is said only once the answer is in, so it sways none. The
  // last tab says how the app does.
  // See docs/decisions/2026-12-28-a-memory-of-questions.md.
  import { asks, doing, lastSaid, NO, nothing, proofSaid, YES, type MemoryTab } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { dayOfBrief } from "../lib/research";
  import Empty from "./Empty.svelte";
  import Failed from "./Failed.svelte";
  import Info from "./Info.svelte";

  let { tab }: { tab: MemoryTab } = $props();

  const now = $derived(memory.now);
  const task = $derived(tab === "doing" ? null : tab);
  const next = $derived(task && memory.next(task));
  const last = $derived(task && now?.last[task]);

  $effect(() => {
    if (task) void memory.prepare();
  });
</script>

{#if now && task}
  {#if next}
    <div class="says">
      <h1>{asks[task].ask}</h1>
      {#if task !== "stranger"}
        <button onclick={() => void memory.say(next.key, NO)}>No</button>
        <button onclick={() => void memory.say(next.key, YES)}>Yes</button>
      {/if}
    </div>
    <div class="cards" data-private>
      <!-- The question comes first, as the user asked the same day. -->
      {#if next.question}
        <article class="card">
          <span class="muted">The question</span>
          <h2 class="question">{next.question}</h2>
        </article>
      {/if}
      {#each next.stories as s, i (s.story)}
        {#if task === "stranger"}
          <button class="card" data-log={`Headline ${i + 1}`} onclick={() => void memory.say(next.key, i + 1)}>
            <span class="muted num">{dayOfBrief(s.brief)}</span>
            <h2>{s.headline}</h2>
          </button>
        {:else}
          <article class="card">
            <span class="muted num">{task === "storyline" ? (i ? "Later" : "Earlier") : "The story"}, {dayOfBrief(s.brief)}</span>
            <h2>{s.headline}</h2>
            <p>{s.blurb}</p>
          </article>
        {/if}
      {/each}
    </div>
  {:else if now.error}
    <Failed head="The next ones did not come" why={now.error} again={memory.prepare} report="The Laboratory could not answer the next ones" />
  {:else}
    <Empty {...nothing(now)} />
  {/if}
  {#if last}
    <div class="last">
      <span class="muted" data-private>{lastSaid(task, last)}</span>
      <button onclick={() => void memory.say(last.key, 0)}>Undo</button>
    </div>
  {/if}
{:else if now}
  <div class="proof">
    <p class="verdict">{proofSaid(now)}</p>
    <Info label="How it is proven" side="left"
      >The app answers each one twice before you see it, once knowing what you said of others like it and once not. Where the two differ, your answer says which was right. It learns once the one that knows your answers is right on 15 of 20 of those.</Info
    >
  </div>
  <div class="table" role="table" aria-label="How it is doing">
    <div class="line muted" role="row">
      <span role="columnheader">Task</span><span role="columnheader">You answered</span><span role="columnheader">App right, first 20</span><span role="columnheader">App right, last 20</span><span role="columnheader">Last 20 without your answers</span>
    </div>
    {#each doing(now) as t (t.task)}
      <div class="line num" role="row">
        <b role="cell">{t.name}</b><span role="cell">{t.said}</span><span role="cell">{t.first}</span><span role="cell">{t.last}</span><span role="cell">{t.alone}</span>
      </div>
    {/each}
  </div>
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

  button.card {
    height: auto;
    min-height: 112px;
    align-items: flex-start;
    justify-content: flex-start;
    text-align: left;
    white-space: normal;
    border: 1px solid var(--line);
  }

  button.card:hover {
    background: var(--ink-3);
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

  .question {
    font-family: inherit;
    font-weight: 600;
  }

  .verdict {
    flex: 1;
    font-weight: 600;
  }

  .table {
    flex: none;
    display: grid;
    grid-template-columns: 1.4fr repeat(4, minmax(max-content, 1fr));
    column-gap: 20px;
    padding: 4px 20px;
    border-radius: 10px;
    background: var(--ink-2);
    overflow-x: auto;
  }

  .line {
    display: grid;
    grid-template-columns: subgrid;
    grid-column: 1 / -1;
    padding: 12px 0;
  }

  .line + .line {
    border-top: 1px solid var(--line);
  }

  .line > :not(:first-child) {
    text-align: right;
  }
</style>
