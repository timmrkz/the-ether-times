<script lang="ts">
  // What searching the web for the questions research left open brings and
  // costs, four cards at the top of Searches, as Tim picked on 24 December
  // 2026: how many were answered, how many of the answers a draft told,
  // what the searches cost and what an answer did, for the last seven
  // days, with a bar for each week. A click on a bar shows its week on all
  // four. Nothing is there before the first search. See
  // lib/openquestions.ts for the words.
  import Info from "./Info.svelte";
  import type { OpenQuestions } from "../lib/api";
  import { cards, daysOf, weeksShown } from "../lib/openquestions";
  import { shows } from "../lib/shows";

  let { open }: { open: OpenQuestions } = $props();

  // The week picked, by its first day, since the weeks move on at midnight,
  // the last seven days while none is.
  let picked = $state("");
  const weeks = $derived(weeksShown(open));
  const at = $derived.by(() => {
    const i = weeks.findIndex((w) => w.from === picked);
    return i < 0 ? weeks.length - 1 : i;
  });
  $effect(() => {
    const w = weeks[at];
    if (w) shows("open questions", `${w.from} to ${w.to}, ${w.answered} of ${w.searched} answered, ${w.drafted} in drafts, ${w.micros} micros`);
  });
</script>

{#if weeks.length > 0}
  <section class="group" aria-label="Open questions">
    <h2>
      Open questions<Info label="What open questions are">
        Before research on a story ends, the app searches the web once for the question left open that its drafts need most, and reads what it finds. Reached a draft counts the answers a draft tells. They have a share of Exa's monthly budget, so your own searches always keep the rest.
      </Info>
    </h2>
    <div class="stats">
      {#each cards(open, weeks, at) as c (c.label)}
        <div class="stat">
          <div class="label muted">{c.label}</div>
          <div class="value">{c.value}</div>
          <div class="sub" class:muted={!c.warn} class:warn={c.warn}>{c.sub}</div>
          <div class="bars">
            {#each weeks as w, i (w.from)}
              <button class="bar" class:on={i === at} data-log="Week of open questions" aria-label="{c.label}, {daysOf(w)}" aria-pressed={i === at} onclick={() => (picked = w.from)}>
                <span style:--share={c.shares[i]}></span>
              </button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  </section>
{/if}

<style>
  .group {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    margin-bottom: calc(var(--edge) - var(--gap));
    container: open / inline-size;
  }

  /* The head of an area, as over each list of Searches. */
  h2 {
    margin: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  /* Four cards to a row, or two, or one, all of one width, so no row
     ends in a strip of nothing. */
  .stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--gap);
  }

  @container open (width < 876px) {
    .stats {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  @container open (width < 432px) {
    .stats {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .stat {
    padding: 14px 18px 12px;
    border-radius: 10px;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
  }

  .label,
  .sub {
    font-size: var(--size-s);
    line-height: 16px;
  }

  .value {
    font-size: var(--size-xl);
    font-weight: 600;
    line-height: 29px;
    font-variant-numeric: tabular-nums;
  }

  .warn {
    color: var(--warn);
  }

  /* A bar has an eighth of the card, one for each week kept, so the first
     week's is as wide as it stays. Its button is as tall as the highest
     bar, so a low one is as easy to press. */
  .bars {
    display: flex;
    margin: 6px -3px 0;
  }

  .bar {
    flex: 0 0 12.5%;
    height: 44px;
    display: flex;
    align-items: flex-end;
    padding: 0 3px;
    border: none;
    border-radius: 0;
    background: transparent;
  }

  .bar span {
    width: 100%;
    height: max(2px, round(var(--share) * 40px, 1px));
    border-radius: 3px 3px 0 0;
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  .bar:hover span {
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .bar.on span {
    background: var(--text);
  }
</style>
