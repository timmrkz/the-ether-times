<script lang="ts">
  // Words hidden in real text, in the Laboratory: how often memory expected
  // the right one before it practised, by the words beside the gap alone, and
  // after, then the sentences themselves, and which words came together. The
  // user asked on 2 January 2027 for experiments they can see for themselves.
  import type { LabGuess, LabHidden } from "../lib/api";
  import { around, asked, means, share } from "../lib/hidden";
  import { shows } from "../lib/shows";
  import Info from "./Info.svelte";

  let { hidden }: { hidden: LabHidden } = $props();

  let picked = $state(0);
  const gap = $derived(hidden.gaps[picked] ?? hidden.gaps[0]);
  $effect(() => shows("hidden word", gap ? `sentence ${picked + 1}` : "none"));
</script>

{#snippet expected(head: string, said: LabGuess[], right: string)}
  <section>
    <h3>{head}</h3>
    {#each said as g, i (i)}
      <p class={{ guess: true, right: g.word.toLowerCase() === right.toLowerCase() }}>
        <span>{g.word}</span><span class="sure" style:--sure={g.sure}></span>
      </p>
    {:else}
      <p class="muted">Nothing</p>
    {/each}
  </section>
{/snippet}

<div class="tried">
  <section class="card">
    <h3>{means[hidden.verdict]} <Info label="What held and failed mean">{asked}</Info></h3>
    <p class="muted num">Practised on {hidden.practised.toLocaleString("en-US")} texts, tried on {hidden.apart.toLocaleString("en-US")} it never saw.</p>
    <div class="measures num">
      <span></span><b>Before</b><b>Better neighbour</b><b>Both neighbours</b><b>After</b>
      {#each hidden.measures as m (m.what)}
        <span>{m.what}</span><span>{share(m.before, m.of)}</span><span>{share(m.neighbour, m.of)}</span><span>{share(m.both, m.of)}</span><b>{share(m.after, m.of)}</b>
      {/each}
    </div>
  </section>

  {#if gap}
    <div class="places">
      <ul class="sentences" aria-label="Sentences with a word hidden">
        {#each hidden.gaps as g, i (i)}
          {const [before, behind] = $derived(around(g))}
          <li>
            <button class={{ sentence: true, on: g === gap }} aria-pressed={g === gap} data-log={`sentence ${i + 1}`} onclick={() => (picked = i)}>
              <span class="lines" data-private>{before} <span class="gap">{g === gap ? g.words[g.at] : "?"}</span> {behind}</span>
            </button>
          </li>
        {/each}
      </ul>
      <div class="card both" data-private>
        {@render expected("Before it practised", gap.before, gap.words[gap.at] ?? "")}
        {@render expected("After", gap.after, gap.words[gap.at] ?? "")}
      </div>
    </div>
  {/if}

  <section class="card" data-private>
    <h3>Which words are nearest</h3>
    <div class="near">
      <b>Word</b><b>Before it practised</b><b>After</b>
      {#each hidden.near as n (n.word)}
        <b>{n.word}</b><span class="muted">{n.before.map((g) => g.word).join(", ") || "—"}</span><span>{n.after.map((g) => g.word).join(", ") || "—"}</span>
      {/each}
    </div>
  </section>
</div>

<style>
  .tried {
    display: grid;
    grid-auto-rows: max-content;
    gap: var(--gap);
    flex: 1;
    min-height: 0;
    overflow: hidden auto;
    border-radius: 10px;
    user-select: text;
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

  .measures {
    display: grid;
    grid-template-columns: minmax(0, 2fr) repeat(4, minmax(0, 1fr));
    gap: 6px var(--gap);
  }

  .near {
    display: grid;
    grid-template-columns: minmax(0, 1fr) repeat(2, minmax(0, 3fr));
    gap: 6px var(--gap);
  }

  .places {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    gap: var(--gap);
    height: round(clamp(360px, 52dvh, 720px), 1px);
  }

  .sentences {
    margin: 0;
    padding: 0;
    overflow: hidden auto;
    border-radius: 10px;
    background: var(--ink-2);
    list-style: none;
  }

  .sentence {
    display: block;
    height: auto;
    width: 100%;
    padding: 10px 14px;
    border: 0;
    border-radius: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    white-space: normal;
  }

  .sentence.on,
  .sentence:hover {
    background: var(--ink-3);
  }

  .gap {
    padding: 0 4px;
    border-radius: 4px;
    background: var(--data-wash);
    color: var(--data);
    font-weight: 600;
  }

  .both {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--gap);
    overflow: hidden auto;
  }

  .guess {
    display: grid;
    gap: 2px;
    margin: 0;
    padding: 3px 0;
  }

  .guess > span:first-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sure {
    height: 3px;
    border-radius: 2px;
    background: linear-gradient(var(--faint), var(--faint)) no-repeat 0 / calc(100% * var(--sure)) 100%;
  }

  .right {
    color: var(--ok);
    font-weight: 600;
  }

  @media (max-width: 900px) {
    .places {
      grid-template-columns: minmax(0, 1fr);
      height: auto;
    }

    .sentences {
      max-height: 320px;
    }
  }
</style>
