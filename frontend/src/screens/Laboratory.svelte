<script lang="ts">
  // The Laboratory: the tests a build brings, run on this Mac with its own
  // model and what it read, "a bunch of automated tests in the app as a
  // separate page and step", as the user asked on 27 December 2026. Before a
  // run the line beside the button says how long it takes and what it costs,
  // and a press while it runs stops it and keeps what was tried. A tab for each test, what came of its
  // cases as each ends, and nothing here changes a story. A build without
  // tests has no such page. The field finds a case, and a click on what
  // came of one shows all it came of, as in every table. For the rest, see cmd/ethertimes-app/laboratory.go.
  import Run from "../components/Run.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import ValuePill from "../components/ValuePill.svelte";
  import { cameSaid, chart, columns, liveOf, percent, shownCases, summary, valuesAt } from "../lib/laboratory";
  import { laboratory } from "../lib/laboratory.svelte";
  import { widened } from "../lib/narrow";
  import { pageKey } from "../lib/pagekey";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";

  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  let typed = $state("");
  // Another test has words of its own for what came of a case.
  function show(key: string) {
    laboratory.tab = key;
    typed = widened(typed);
  }

  const now = $derived(laboratory.now);
  const test = $derived(now?.tests.find((t) => t.key === laboratory.tab) ?? now?.tests[0]);
  const sorting = new Sorting("laboratory", { key: "came", down: true });
  $effect(() => shows("laboratory tab", test?.key ?? "none"));
  // The curves of the memories as they learn, in a box of 1000 by 100 that
  // the stylesheet stretches to the card.
  const drawn = $derived(now && test ? chart(liveOf(now, test), 1000, 100) : null);
  const memories = $derived(drawn ? [...new Set(drawn.lines.map((l) => l.key))] : []);
  const of = (key: string) => drawn?.lines.filter((l) => l.key === key) ?? [];
  // The memory the pointer is on, in the chart or its legend, stands out, and
  // where the pointer is over the chart, what each stood at there is read out
  // beside it. The pointer's place is only read, a share of the plot's width,
  // and never lays anything out.
  let lit = $state<string>();
  let pointer = $state<number>();
  const shown = $derived(liveOf(now ?? ({} as never), test ?? ({} as never)));
  const readout = $derived(drawn && pointer !== undefined ? valuesAt(shown, Math.round(pointer * drawn.to)) : []);
  function point(e: PointerEvent) {
    const box = (e.currentTarget as HTMLElement).getBoundingClientRect();
    pointer = Math.min(1, Math.max(0, (e.clientX - box.left) / box.width));
  }
  $effect(() => shows("laboratory lines", String(drawn?.lines.length ?? 0)));
</script>

<svelte:window onkeydown={(e) => (typed = pageKey(e, { here, field: search, typed }))} />

<section class="page listing" aria-label="Laboratory" bind:this={here}>
  {#if now && test && laboratory.view}
    {const view = $derived(laboratory.view)}
    <div class="bar">
      <span class="tabs"><Tabs tabs={now.tests.map((t) => ({ value: t.key, label: t.tab, count: t.came.length }))} value={test.key} onpick={show} /></span>
      <!-- On a narrow window the field and the run go on a row of their own,
           so the line that says how long a run takes is never cut. -->
      <span class="tools">
        <span class="field"><SearchField framed bind:value={typed} bind:field={search} aria-label="Find a story" placeholder="Find a story" autocomplete="off" /></span>
        <Run {view} onpress={() => laboratory.press()} line>{view.status}</Run>
        <Run {view} onpress={() => laboratory.press()}>{view.button}</Run>
      </span>
    </div>
    <div class="body">
      <div class="about">
        <h2>{test.name}</h2>
        <p class="muted">{test.does}</p>
        <p class="num">{summary(test)}</p>
        {#if drawn}
          <figure class={["chart", { lighting: lit !== undefined }]} aria-label="Found among ten guesses, by texts poured in">
            <div class="plot">
              <span class="up num muted">{percent(drawn.hi)}</span>
              <span class="down num muted">{percent(drawn.lo)}</span>
              <div class="area" role="img" aria-label="Learning curves" data-log="laboratory chart" onpointermove={point} onpointerleave={() => ((pointer = undefined), (lit = undefined))}>
                <svg viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden="true">
                  {#each drawn.lines as l (`${l.key} ${l.order}`)}
                    <path d={l.asked} class={[`memory-${memories.indexOf(l.key)}`, { second: l.order > 1, lit: lit === l.key }]} />
                  {/each}
                  <!-- A wide stroke nobody sees takes the pointer, so a thin
                       line is easy to find. -->
                  {#each drawn.lines as l (`${l.key} ${l.order}`)}
                    <path d={l.asked} class="catch" role="presentation" onpointerenter={() => (lit = l.key)} />
                  {/each}
                </svg>
                <!-- The points of texts never learned from stand over the
                     stretched drawing, so they stay round. -->
                {#each drawn.lines as l (`${l.key} ${l.order}`)}
                  {#each l.held as p, i (i)}
                    <span class={["held", `memory-${memories.indexOf(l.key)}`, { second: l.order > 1, lit: lit === l.key }]} style:left={`${p.x / 10}%`} style:top={`${p.y}%`}></span>
                  {/each}
                {/each}
                {#if pointer !== undefined}
                  <span class="cursor" style:left={`${pointer * 100}%`}></span>
                  <div class={["readout", { flip: pointer > 0.6 }]} style:left={`${pointer * 100}%`}>
                    <p class="num">{Math.round(pointer * drawn.to).toLocaleString("en-GB")} texts poured</p>
                    {#each memories as key, i (key)}
                      {const at = $derived(readout.filter((r) => r.key === key))}
                      <p class={{ lit: lit === key }}>
                        <svg class="swatch" viewBox="0 0 24 8" aria-hidden="true"><path d="M0,4 L24,4" class="memory-{i}" /></svg>
                        <span>{at[0]?.name}</span>
                        <span class="num">{at.map((r) => percent(r.asked)).join(" · ")}</span>
                        <span class="num muted">unseen {at.map((r) => percent(r.held)).join(" · ")}</span>
                      </p>
                    {/each}
                  </div>
                {/if}
              </div>
            </div>
            <ul class="legend">
              {#each memories as key, i (key)}
                {const mine = $derived(of(key))}
                <li class={{ lit: lit === key }} onpointerenter={() => (lit = key)} onpointerleave={() => (lit = undefined)} data-log="laboratory legend">
                  <svg class="swatch" viewBox="0 0 24 8" aria-hidden="true"><path d="M0,4 L24,4" class="memory-{i}" /></svg>
                  <span>{mine[0]?.name}</span>
                  <span class="num">{mine.map((l) => percent(l.last)).join(" · ")}</span>
                  <span class="num muted">unseen {mine.map((l) => percent(l.heldLast)).join(" · ")}</span>
                  <span class="muted">{mine[0]?.done ? "judged" : `covers ${mine[0]?.size}`}</span>
                </li>
              {/each}
            </ul>
            <figcaption class="muted">
              Up: how often a covered word was among the memory's first ten guesses. The line asks each text just before it is poured in, the dots ask texts it never learns from, "unseen". Each memory is poured twice in another order of chance, the second line faded, so what differs only between the two is luck, and the two numbers are the two orders. Across: texts poured in, {drawn.to.toLocaleString("en-GB")} of {drawn.of.toLocaleString("en-GB")} so far.
            </figcaption>
          </figure>
        {/if}
        {#if now.error}<p class="bad" role="alert">{now.error}</p>{/if}
      </div>
      {#if test.came.length}
        <Table columns={columns(test)} rows={shownCases(test, typed)} keyOf={(o) => o.no} of={(o) => `case ${o.no}`} {sorting} {typed} left={() => undefined} says={`${test.means} Failed is work that went wrong.`} tall>
          {#snippet room()}{/snippet}
          {#snippet acts()}{/snippet}
          {#snippet cells(o)}
            <td class="name"><span class="lines words" data-private>{o.headline}</span></td>
            <td class={{ good: o.came === "told", bad: o.came === "failed", muted: o.came === "whole" || o.came === "gone" }}><ValuePill of="came" value={cameSaid(test, o.came)} bind:typed /></td>
            <td class="muted"><span class={(o.said ?? "").includes("\n") ? "each" : "lines"} data-private>{o.why || o.said || "—"}</span></td>
            <td class="n num">{Math.round(o.ms / 1000)}</td>
          {/snippet}
        </Table>
      {/if}
    </div>
  {/if}
</section>

<style>
  .body {
    gap: var(--gap);
    padding-top: var(--under-head);
  }

  .about {
    flex: none;
    display: grid;
    gap: 4px;
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--ink-2);
  }

  h2 {
    font-size: var(--size-l);
    font-weight: 600;
  }

  /* A question, its story and the answer over two lines, as a question is
     on Searches. */
  .lines {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    white-space: normal;
  }

  .words {
    font-weight: 600;
  }

  /* A report of a line for each memory says every line whole. */
  .each {
    white-space: pre-line;
  }

  .chart {
    display: grid;
    gap: 6px;
    margin: 8px 0 0;
  }

  .plot {
    position: relative;
    height: 180px;
    padding-left: 44px;
  }

  .area {
    position: relative;
    height: 100%;
    border-left: 1px solid var(--line);
    border-bottom: 1px solid var(--line);
    cursor: crosshair;
  }

  /* Only the drawing fills the chart, not the small lines of the readout. */
  .area > svg {
    display: block;
    width: 100%;
    height: 100%;
    overflow: visible;
  }

  .catch {
    stroke: transparent;
    stroke-width: 12;
    pointer-events: stroke;
  }

  /* While the pointer is on a memory, the others step back. */
  .lighting path:not(.catch, .lit),
  .lighting .held:not(.lit) {
    opacity: 0.15;
  }

  path.lit {
    stroke-width: 3;
  }

  .cursor {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 1px;
    background: var(--line);
    pointer-events: none;
  }

  .readout {
    position: absolute;
    top: 0;
    display: grid;
    gap: 2px;
    margin-left: 12px;
    padding: 8px 10px;
    border-radius: 8px;
    background: var(--ink-3);
    font-size: var(--size-s);
    white-space: nowrap;
    pointer-events: none;
  }

  .readout.flip {
    transform: translateX(calc(-100% - 24px));
  }

  .readout p {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .readout .lit,
  .legend .lit {
    font-weight: 600;
  }

  .up,
  .down {
    position: absolute;
    left: 0;
    font-size: var(--size-s);
  }

  .up {
    top: 0;
  }

  .down {
    bottom: 0;
  }

  path {
    fill: none;
    stroke-width: 2;
    vector-effect: non-scaling-stroke;
    stroke: var(--text);
  }

  .held {
    position: absolute;
    pointer-events: none;
    width: 6px;
    height: 6px;
    margin: -3px 0 0 -3px;
    border-radius: 50%;
    background: var(--text);
  }

  /* One ink, told apart by how the line is drawn: the memory with no
     learner faint and dashed, each learner after it in its own stroke. The
     second order of chance is the same line, fainter. */
  .memory-0 {
    stroke: var(--muted);
    stroke-dasharray: 6 4;
  }

  .held.memory-0,
  .held.memory-1 {
    background: var(--muted);
  }

  .memory-1 {
    stroke: var(--muted);
  }

  .memory-3 {
    stroke-dasharray: 1 3;
    stroke-linecap: round;
  }

  .second {
    opacity: 0.45;
  }

  figcaption {
    font-size: var(--size-s);
  }

  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--gap);
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--size-s);
  }

  .legend li {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .swatch {
    width: 24px;
    height: 8px;
    flex: none;
  }

  .bad {
    color: var(--err);
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }
</style>
