<script lang="ts">
  // The tab Runs of Performance: the kinds of work, the ones the user presses first, beside
  // a bar for each run of the one picked, the oldest first, with a dashed line at what is
  // usual, and of the run picked what happened in words and what its time went into, each
  // part over what it usually takes. A press on a bar picks its run, and with the keyboard
  // the arrows do. See lib/timedruns.ts.
  //
  // Every place is a share of the room, so the drawing is laid out by the stylesheet alone
  // and grows with the window.
  import Info from "./Info.svelte";
  import { along } from "../lib/along";
  import { api, type PerformancePage } from "../lib/api";
  import { at, inSeconds } from "../lib/performance";
  import { reporting } from "../lib/reporting.svelte";
  import { shows } from "../lib/shows";
  import { kindNamed, kindRows, partRows, runBars, runSaid } from "../lib/timedruns";

  let { page, days, run, kind, onpick }: { page: PerformancePage; days: string; run: string; kind: string; onpick: (kind: string, run: string) => void } = $props();

  const kinds = $derived(kindRows(page, page.runs.find((r) => r.key === run)?.kind));
  // A run opened from a card is of its kind, and with none the newest of the kind is shown.
  const picked = $derived(page.runs.find((r) => r.key === run));
  const of = $derived(kinds.find((k) => k.key === (picked?.kind ?? kind)) ?? kinds[0]);
  const open = $derived(picked ?? page.runs.find((r) => r.kind === of?.key));
  const drawing = $derived(runBars(page, of?.key ?? "", days, run));
  const story = $derived(open?.story ? page.stories[open.story] : "");
  const says = $derived(open && runSaid(open, page));
  const parts = $derived(open ? partRows(open, page) : []);
  // Every number of both columns has the same decimals.
  const digits = $derived(parts.some((p) => Math.max(p.ms, p.usual) >= 10_000) ? 1 : 2);
  $effect(() => {
    if (open) shows("timed run", `${open.name} ${open.key}`);
  });
</script>

<div class="two">
  <div class="card kinds" role="group" aria-label="Kinds of work">
    {#each kinds as k (k.key)}
      <button class="item kind" class:on={k.key === of?.key} aria-pressed={k.key === of?.key} data-log="Runs of {k.label}" onclick={() => onpick(k.key, "")}>
        <span class="what">{k.label}</span><span class="num muted">{k.runs.toLocaleString("en-US")}</span>
        <span class="usual num muted">{k.usual}</span>{#if k.look}<span class="dot warn" role="img" aria-label={k.look}></span>{/if}
      </button>
    {/each}
  </div>
  {#if of && open && says}
    <div class="card one">
      <div class="title">
        <h2>{drawing.head}</h2>
        <span class="muted">{drawing.of}</span>
        <span class="mark"><Info label="What Runs shows" side="left">Each bar is a run, and the dashed line is the time in the middle of all of them, on Research of the first one of each story. An amber one took at least half as long again and more than they vary, or failed with none gone through since. A hollow one was not done to its end. Where work ran side by side its time is shared, and where every ask of a run waited, it was waiting. What a story stood in line behind others is not in its time.</Info></span>
      </div>
      <div class="bars" role="group" aria-label="Runs of {of.label}" style:--usual={drawing.usual}>
        {#each drawing.bars as b (b.key)}
          <button class="item bar-of" class:on={b.key === open.key} class:far={b.far || b.stuck} class:hollow={!b.ended} style:--share={b.share} data-log="Run of {of.label}" aria-label={b.says} aria-pressed={b.key === open.key} tabindex={b.key === open.key ? 0 : -1} onkeydown={along} onfocus={() => onpick(of.key, b.key)} onclick={() => onpick(of.key, b.key)}><i></i></button>
        {/each}
        {#if drawing.usual > 0}<i class="line"></i>{/if}
      </div>
      <div class="days num muted" aria-hidden="true" style:--runs={drawing.bars.length}><span>{drawing.from}</span>{#if drawing.to !== drawing.from}<span>{drawing.to}</span>{/if}</div>
      <h3 class:story={!!story} data-private={story ? true : undefined}>{story || kindNamed(open.kind)}</h3>
      <p class="muted num">{at(open.began)}</p>
      <p class="says num" aria-live="polite">{says.words}</p>
      {#if says.stuck}
        <button disabled={reporting.open} onclick={() => api.reportAbout(`${of.label} failed on ${at(open.began)}, and none has gone through since.`).catch(() => {})}>Report</button>
      {/if}
      {#if parts.length > 0}
        <div class="went" role="group" aria-label="What its time went into">
          <span class="head muted">What its time went into</span><span></span><span class="head n muted">This one, s</span><span class="head n muted">Usually, s</span>
          {#each parts as p (p.name)}
            <span>{p.name}</span>
            <span class="pair" class:waits={p.waits}><i style:--share={p.share}></i><i class="usually" style:--share={p.usually}></i></span>
            <span class="n num">{p.ms > 0 ? inSeconds(p.ms, digits) : "—"}</span>
            <span class="n num muted">{p.usual > 0 ? inSeconds(p.usual, digits) : "—"}</span>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
</div>

<style>
  .two {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(210px, 250px) minmax(0, 1fr);
    gap: var(--gap);
  }

  .card {
    min-height: 0;
    background: var(--ink-2);
    border-radius: 10px;
    overflow: auto;
  }

  .card .kind {
    flex: none;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-content: center;
    align-items: center;
    gap: 2px 8px;
    width: 100%;
    height: 58px;
    min-height: 58px;
    padding: 0 14px;
    border: none;
    border-top: var(--line-w) solid var(--line);
    border-radius: 0;
    background: transparent;
    text-align: left;
    font-weight: 400;
    line-height: 18px;
  }

  .card .kind:first-child {
    border-top: none;
  }

  .card .kind.on,
  .card .kind:hover {
    border-color: var(--line);
    background: var(--ink-3);
  }

  .what {
    overflow: hidden;
    text-overflow: ellipsis;
    font-weight: 600;
  }

  .usual {
    font-size: var(--size-s);
  }

  .kind .dot {
    justify-self: end;
  }

  .one {
    display: block;
    padding: 14px 18px;
  }

  .title {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 0 var(--gap);
  }

  .mark {
    margin-left: auto;
  }

  h2 {
    font-size: var(--size-m);
    font-weight: 600;
  }

  .bars {
    position: relative;
    display: flex;
    height: max(110px, round(18dvh, 1px));
    margin-top: var(--gap);
    border-bottom: var(--line-w) solid var(--line);
  }

  /* A run has its share of the width, as tall as the drawing, so a low one is as
     easy to press as a high one. */
  .bars .bar-of {
    flex: 1 1 0;
    min-width: 0;
    max-width: 90px;
    height: 100%;
    min-height: 0;
    display: flex;
    align-items: flex-end;
    padding: 0 clamp(0px, 8%, 3px);
    border: none;
    border-radius: 0;
    background: transparent;
  }

  .bar-of i {
    width: 100%;
    height: max(2px, round(var(--share) * 100%, 1px));
    border-radius: 2px 2px 0 0;
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  .bar-of:hover {
    background: transparent;
  }

  .bar-of:hover i {
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .bar-of.on i {
    background: var(--text);
  }

  .bar-of.far i {
    background: color-mix(in srgb, var(--warn) 70%, transparent);
  }

  .bar-of.far.on i,
  .bar-of.far:hover i {
    background: var(--warn);
  }

  .bar-of.hollow i {
    background: transparent;
    border: 1px solid var(--faint);
    border-bottom: none;
  }

  .bar-of.hollow.on i,
  .bar-of.hollow:hover i {
    border-color: var(--text);
  }

  .bar-of.hollow.far i {
    border-color: var(--warn);
  }

  .line {
    position: absolute;
    inset-inline: 0;
    bottom: round(calc(var(--usual) * 100%), 1px);
    border-top: var(--line-w) dashed var(--muted);
    pointer-events: none;
  }

  .days {
    display: flex;
    justify-content: space-between;
    max-width: calc(var(--runs) * 90px);
    height: 20px;
    margin-bottom: var(--gap);
    font-size: var(--size-s);
    line-height: 20px;
  }

  h3 {
    font-size: var(--size-l);
    line-height: 22px;
    font-weight: 600;
  }

  h3.story {
    font-family: var(--serif);
    font-weight: 700;
  }

  .says {
    max-width: 90ch;
    margin: 6px 0 var(--gap);
  }

  .went {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) 6em 6em;
    grid-auto-rows: 26px;
    align-items: center;
    column-gap: 16px;
    margin-top: var(--gap);
    white-space: nowrap;
  }

  .head {
    font-size: var(--size-s);
  }

  .n {
    text-align: right;
  }

  .pair i {
    display: block;
    width: round(up, calc(var(--share) * 100%), 1px);
    height: 8px;
    border-radius: 0 2px 2px 0;
    background: var(--text);
  }

  .pair .usually {
    height: 4px;
    margin-top: 2px;
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .pair.waits i:first-child {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--faint);
  }

  /* Too narrow for both beside each other, the run stands under the list. */
  @container page (width < 720px) {
    .two {
      flex: none;
      grid-template-columns: minmax(0, 1fr);
    }

    .kinds {
      max-height: 40dvh;
    }
  }
</style>
