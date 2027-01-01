<script lang="ts">
  // What the light told of past stories, in the Laboratory: the stories on the
  // left, and of the one picked the light going through both spaces, the lines
  // it told from the words one after another, then the first blurb and the
  // writer's paragraph of it, the same out of whole sentences, and what the
  // user sent. The user asked for it on 1 January 2027, "so
  // that we can try out the whole thing in its rough shape". A click on a line
  // goes to where the light told it. It plays once, and Play again does again.
  import { onMount, untrack } from "svelte";
  import type { LabOutcome } from "../lib/api";
  import { onFrame } from "../lib/frames";
  import { at, travels, when } from "../lib/light";
  import { shows } from "../lib/shows";
  import Light from "./Light.svelte";

  let { cases }: { cases: LabOutcome[] } = $props();

  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  let picked = $state(0);
  const told = $derived(cases.find((c) => c.no === picked) ?? cases.find((c) => c.light) ?? cases[0]);
  const light = $derived(told?.light);
  const steps = $derived(light?.steps.length ?? 0);
  let seconds = $state(0);
  let playing = $state(true);
  const now = $derived(at(seconds, steps));
  // The line being told is the one the light is on its way to.
  const telling = $derived(now.gone > 0 ? now.step + 1 : now.step);
  $effect(() => shows("story told by light", told ? `case ${told.no}` : "none"));

  $effect(() => {
    void told?.no;
    untrack(play);
  });

  function play() {
    seconds = still ? when(steps) : 0;
    playing = !still;
  }

  // Seen from the line before, so the light is seen going to it.
  function go(step: number) {
    seconds = still ? when(step) : Math.max(0, when(step) - travels);
    until = when(step);
    playing = !still;
  }
  let until = Infinity;

  onMount(() => {
    let last = 0;
    return onFrame((t) => {
      const gone = last ? Math.min(0.06, t - last) : 0;
      last = t;
      if (!playing) return;
      seconds = Math.min(seconds + gone, until, when(steps));
      if (seconds >= Math.min(until, when(steps))) {
        playing = false;
        until = Infinity;
      }
    });
  });

  const site = (from: string) => {
    try {
      return new URL(from).host.replace(/^www\./, "");
    } catch {
      return "";
    }
  };
  // Where a line's connections came from: the site that gave the most, and how many pages more.
  const put = (parts: { words: number; from: string }[]) =>
    parts.length === 1 ? `Stands like this in one text${site(parts[0].from) && `, ${site(parts[0].from)}`}` : `Joined from ${parts.length} pieces, the longest has ${Math.max(...parts.map((p) => p.words))} of ${parts.reduce((n, p) => n + p.words, 0)} words`;
  const pages = (s: { from: string[]; pages: number }) => [site(s.from[0] ?? ""), s.pages > 1 ? `and ${s.pages - 1} more` : ""].filter(Boolean).join(" ");
</script>

{#snippet text(head: string, first: string, written?: string)}
  <section class="card">
    <h3>{head}</h3>
    <p class="muted">{first || "The light told nothing"}</p>
    <h3>The writer's paragraph of it</h3>
    <p>{written || "Not written"}</p>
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
  {#if light}
    <div class="told">
      <div class="spaces">
        <Light picture={light.information} step={now.step} gone={now.gone} label="Information" />
        <Light picture={light.behavior} step={now.step} gone={now.gone} label="Behavior" />
      </div>
      <section class="card">
        <div class="head">
          <h3>What the light told, line by line</h3>
          <button onclick={play}>Play again</button>
        </div>
        <ol>
          {#each light.steps as s, i (i)}
            <li>
              <button class={{ item: true, line: true, on: telling === i + 1, yet: telling < i + 1 }} data-log={`line ${i + 1}`} onclick={() => go(i + 1)}>
                <span class="said" data-private>
                  <span>{s.line}</span>
                  {#if s.parts.length}<span class="muted">{put(s.parts)}</span>{/if}
                  {#if s.parts.length > 1}
                    <span class="parts">
                      {#each s.parts as p, j (j)}<span class="part"><span>{p.text}</span><span class="muted">{site(p.from) || "a post"}</span></span>{/each}
                    </span>
                  {/if}
                </span>
                <span class="muted">{pages(s)}</span>
              </button>
            </li>
          {/each}
        </ol>
      </section>
      <div class="texts" data-private>
        {@render text("From the words", light.blurb, light.written)}
        {@render text("In the articles' own sentences", light.sentences, light.sentencesWritten)}
        <section class="card"><h3>What you sent</h3><p>{light.sent || "It did not go out"}</p></section>
      </div>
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

  .story,
  .line {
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
  .story:hover,
  .line:hover {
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

  .spaces {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--gap);
    height: round(clamp(240px, 42dvh, 560px), 1px);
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

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--gap);
  }

  h3 {
    font-size: var(--size-m);
    font-weight: 600;
  }

  ol {
    display: grid;
    margin: 0 -14px;
    padding: 0;
    list-style: none;
  }

  .line {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--gap);
    align-items: baseline;
    padding-block: 7px;
    border-radius: var(--radius-m);
    white-space: normal;
    transition: opacity 0.3s;
  }

  .line.on .said > :first-child {
    font-weight: 600;
  }

  .said {
    display: grid;
    gap: 4px;
  }

  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .part {
    display: grid;
    padding: 4px 8px;
    border-radius: var(--radius-m);
    background: var(--ink-3);
    font-size: var(--size-s);
  }

  .line.yet {
    opacity: var(--dimmed);
  }

  .line .muted {
    font-size: var(--size-s);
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
