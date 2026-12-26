<script lang="ts">
  // Whether a build made the app faster, on Performance: every run of one
  // part of the app in a row, with a line at the time it usually took and a
  // dashed one where that moved, by the name of the build that came in
  // there, over a table of every part that moved and of how the newest
  // build does so far. The run the pointer or the keyboard is on says what
  // it was in the line over the drawing, and a press opens it. Which times
  // moved is worked out in internal/timings/builds.go, see
  // lib/buildtimes.ts.
  //
  // Every place is a share of the width, so the drawing is laid out by the
  // stylesheet alone and grows with the window.
  import Empty from "./Empty.svelte";
  import Info from "./Info.svelte";
  import Pick from "./Pick.svelte";
  import Table from "./Table.svelte";
  import { api, errorText, type BuildChange, type Builds } from "../lib/api";
  import { after, before, buildDrawing, buildSaid, buildsSaid, changeSaid, columns, from, partSays, runsSaid } from "../lib/buildtimes";
  import { partNamed } from "../lib/performance";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";
  import { toasts } from "../lib/toast.svelte";

  let { builds, part, onpick, onopen }: { builds: Builds; part: string; onpick: (part: string) => void; onopen: (run: string) => void } = $props();

  const open = $derived(builds.parts.find((p) => p.key === part) ?? builds.parts[0]);
  const drawing = $derived(open && buildDrawing(open));
  $effect(() => {
    if (open) shows("part on Builds", open.key);
  });

  // The run looked at, by its place, -1 for none. Tab goes to one run of
  // the drawing, the last one looked at, and the arrows from run to run.
  let over = $state(-1);
  let kept = $state(-1);
  const count = $derived(drawing?.dots.length ?? 0);
  const stop = $derived(kept >= 0 && kept < count ? kept : count - 1);
  function along(e: KeyboardEvent, i: number) {
    const to = { ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: count - 1 }[e.key];
    if (to === undefined || e.metaKey || e.altKey || e.ctrlKey) return;
    e.preventDefault();
    const slots = (e.currentTarget as HTMLElement).parentElement!;
    slots.querySelectorAll<HTMLElement>(".slot")[Math.min(count - 1, Math.max(0, to))].focus();
  }

  const sorting = new Sorting("builds", { key: "at", down: true });
  const keyOf = (c: BuildChange) => `${c.key} ${c.run} ${c.moved}`;
  // The table may have been scrolled to, away from the drawing.
  let card = $state<HTMLElement>();
  function draw(key: string) {
    over = kept = -1;
    onpick(key);
    card?.scrollIntoView({ block: "nearest" });
  }
  const changes = (c: BuildChange) => api.openBuildChanges(c.from, c.build).catch((e) => toasts.say("performance", errorText(e)));
</script>

{#if !open || !drawing}
  <Empty head="No run in these days" line="Every Collect, Research, Write, Polish and Find sources is kept with the build it ran on, and shows here after the first one." />
{:else}
  <section class="card" aria-label="Every run of one part" bind:this={card}>
    <div class="title">
      <h2>
        {partNamed(open.key)}<Info label="What moved means">
          Each dot is a run, and the line is the time in the middle of the runs around it. The line steps only where at least 5 runs after a moment took another time than at least 5 before it, by a tenth or more and by more than they vary by themselves. The build named is the first with a run after it, so whatever came in since the build before may be the cause, and more sources or a busy Mac can move a time too. A small step may be named a build or two off. A step can be there and not be found, above all for Research, whose runs differ most. An amber run took far longer than its neighbours.
        </Info>
      </h2>
      <Pick label="The part shown" fit value={open.key} options={builds.parts.map((p) => ({ value: p.key, label: partNamed(p.key) }))} onpick={draw} />
    </div>
    <p class="says num" aria-live="polite">{drawing.dots[over]?.says ?? partSays(open)}</p>
    <div class="drawing">
      <div class="heights num muted" aria-hidden="true">
        {#each drawing.heights as h (h.at)}<span style:--at={h.at}>{h.says}</span>{/each}
      </div>
      <div class="plot" class:few={drawing.dots.length <= 16}>
        <div class="runs">
          {#each drawing.heights as h (h.at)}<i class="height" style:--at={h.at}></i>{/each}
          {#each drawing.moves as m (m.at)}<i class="move" style:--at={m.at}></i>{/each}
          {#each drawing.levels as l (l.from)}<i class="level" style:--from={l.from} style:--to={l.to} style:--share={l.share}></i>{/each}
          <div class="slots" role="group" aria-label="Runs of {partNamed(open.key)}" onpointerleave={() => (over = -1)}>
            {#each drawing.dots as d, i (d.run)}
              <button
                class="item slot"
                class:over={i === over}
                class:far={d.far}
                class:beyond={d.beyond}
                style:--share={d.share}
                data-log="Run of {partNamed(open.key)}"
                aria-label={d.says}
                tabindex={i === stop ? 0 : -1}
                onpointerenter={() => (over = i)}
                onfocus={() => (over = kept = i)}
                onblur={() => (over = -1)}
                onkeydown={(e) => along(e, i)}
                onclick={() => onopen(d.run)}
              >
                <span class="dot"></span>{#if d.number}<span class="number num">{d.number}</span>{/if}
              </button>
            {/each}
          </div>
        </div>
        {#each drawing.moves as m (m.at)}<span class="named" class:left={m.left} style:--at={m.at} style:--row={m.row}>{m.name}</span>{/each}
      </div>
      <div class="days num muted" aria-hidden="true">
        {#each drawing.days as d (d.at)}<span class:end={d.at > 0.95} style:--at={d.at}>{d.says}</span>{/each}
      </div>
    </div>
  </section>

  {#if builds.changes.length === 0}
    <p class="muted">Nothing to compare in these days yet. That takes 5 runs of a part before a build.</p>
  {:else}
    <Table {columns} rows={builds.changes} {keyOf} {sorting} left={() => undefined} says="Before and After are the times in the middle of so many runs each, on the left and the right of Runs. The ± is what nine in ten of the runs before stay within, so a smaller change says nothing. Newest so far is how the newest build does where no step was found, and one or two runs beyond the ± can still be chance. A build opens the commits it has and the one before it has not.">
      {#snippet room()}{/snippet}
      {#snippet acts()}{/snippet}
      {#snippet cells(c)}
        {@const b = buildsSaid(c)}
        <td class="name"><button class="link part" data-log="Draw {c.key}" onclick={() => draw(c.key)}>{partNamed(c.key)}</button></td>
        <td>
          {#if c.from === c.build}<span class="muted">No new build</span>
          {:else}
            {#if buildSaid(c.build).commit && buildSaid(c.from).commit}
              <button class="link" data-log="What a build changed" onclick={() => changes(c)}>{b.name}</button>
            {:else}{b.name}{/if}
            <span class="muted num">{b.commit} after {b.after}</span>
          {/if}
        </td>
        <td class="muted num">{from(c)}</td>
        <td class="n num">{before(c)}</td>
        <td class="n num">{after(c)}</td>
        <td class="n num" class:muted={!c.moved}>{changeSaid(c)}</td>
        <td class="n num" class:muted={!c.moved}>{runsSaid(c)}</td>
      {/snippet}
    </Table>
  {/if}
{/if}

<style>
  .card {
    display: block;
    flex: none;
    background: var(--ink-2);
    border-radius: 10px;
    padding: 14px 18px 12px;
    overflow: visible;
  }

  .title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--gap);
  }

  h2 {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: var(--size-m);
    font-weight: 600;
  }

  .says {
    height: 20px;
    margin: 4px 0 10px;
    line-height: 20px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .drawing {
    display: grid;
    grid-template-columns: 4em minmax(0, 1fr);
    column-gap: 8px;
  }

  /* The names of the builds stand over the runs, a row each where they are
     close to each other. */
  .plot,
  .heights {
    --names: 52px;
    position: relative;
    height: calc(var(--names) + max(160px, round(30dvh, 1px)));
  }

  .runs {
    position: absolute;
    inset: var(--names) 0 0;
  }

  .heights span {
    position: absolute;
    right: 0;
    bottom: calc(round(var(--at) * (100% - var(--names)), 1px) - 8px);
    font-size: var(--size-s);
    line-height: 16px;
  }

  .height,
  .level,
  .move {
    position: absolute;
    pointer-events: none;
  }

  .height {
    inset-inline: 0;
    bottom: round(calc(var(--at) * 100%), 1px);
    height: var(--line-w);
    background: var(--line);
  }

  .move {
    top: calc(-1 * var(--names));
    bottom: 0;
    left: round(calc(var(--at) * 100%), 1px);
    border-left: var(--line-w) dashed var(--muted);
  }

  .level {
    left: round(calc(var(--from) * 100%), 1px);
    width: calc(round(calc(var(--to) * 100%), 1px) - round(calc(var(--from) * 100%), 1px));
    bottom: calc(round(var(--share) * 100%, 1px) - 1px);
    height: 2px;
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .named {
    position: absolute;
    top: calc(var(--row) * 16px);
    left: calc(round(var(--at) * 100%, 1px) + 8px);
    font-size: var(--size-s);
    font-weight: 600;
    line-height: 16px;
    white-space: nowrap;
  }

  .named.left {
    left: auto;
    right: calc(round((1 - var(--at)) * 100%, 1px) + 8px);
  }

  .slots {
    position: absolute;
    inset: 0;
    display: flex;
  }

  /* A run has its share of the width, as tall as the drawing, so a low one is
     as easy to press as a high one. */
  .slot {
    position: relative;
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
    height: 100%;
    padding: 0;
    border: none;
    border-radius: 0;
    background: transparent;
  }

  /* The line between two rows of a card, which these are not. */
  .slots .slot + .slot {
    min-height: 0;
    border: none;
  }

  .slot:hover {
    background: transparent;
  }

  .dot {
    --dot: 6px;
    position: absolute;
    left: calc(50% - var(--dot) / 2);
    bottom: calc(round(var(--share) * 100%, 1px) - var(--dot) / 2);
    width: var(--dot);
    height: var(--dot);
    border-radius: 50%;
    background: color-mix(in srgb, var(--text) 60%, var(--ink-2));
  }

  .few .dot {
    --dot: 10px;
  }

  .far .dot {
    background: var(--warn);
  }

  /* One that took longer than the drawing is high points out of it. */
  .beyond .dot {
    border-radius: 0;
    clip-path: polygon(50% 0, 100% 100%, 0 100%);
  }

  .slot.over {
    z-index: 1;
  }

  .slot.over .dot {
    --dot: 12px;
    background: var(--text);
  }

  .slot.over.far .dot {
    background: var(--warn);
  }

  .number {
    position: absolute;
    left: 50%;
    bottom: calc(round(var(--share) * 100%, 1px) + 8px);
    translate: round(-50%, 1px);
    font-size: var(--size-s);
    font-weight: 400;
    line-height: 16px;
    color: var(--muted);
  }

  .over .number {
    color: var(--text);
  }

  .days {
    grid-column: 2;
    position: relative;
    height: 20px;
    margin-top: 6px;
    font-size: var(--size-s);
    line-height: 20px;
  }

  .days span {
    position: absolute;
    left: round(calc(var(--at) * 100%), 1px);
    white-space: nowrap;
  }

  .days span.end {
    translate: -100%;
  }

  td .link {
    color: var(--text);
  }

  .part {
    font-weight: 500;
  }

  @container page (width < 620px) {
    .number {
      display: none;
    }
  }
</style>
