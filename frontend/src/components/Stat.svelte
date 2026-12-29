<script lang="ts">
  // One number of a page, large, with what it is over it, a line under it
  // and a bar for each time it was measured, its number on top where
  // there is room for one: the cards of the open questions on Searches, as
  // the user picked them on 24 December 2026, and every card of
  // Performance. The page says which bar the pointer is on and which is
  // kept, since the cards of Searches show the same week together. A
  // press on a bar is onpick.
  import type { Snippet } from "svelte";
  import type { StoryKind } from "../lib/api";

  let {
    label,
    value,
    sub,
    legend,
    warn = false,
    corner = "",
    far = false,
    bars = [],
    on = -1,
    over = -1,
    onover = () => {},
    onpick = () => {},
    says = "",
    pressed = false,
    places = 8,
    tall = false,
    info,
    foot,
  }: {
    label: string;
    value: string;
    // The line under the number, in the colour of a warning when warn.
    sub: string;
    warn?: boolean;
    // In the place of sub, what the parts of a bar are, each in the colour
    // of where its stories came from.
    legend?: { kind: StoryKind; says: string }[];
    // What stands at the right of the label, with a dot in the colour of a
    // warning when far.
    corner?: string;
    far?: boolean;
    // A bar: its share of the highest, from 0 to 1, its number, "" for
    // none, its words for who cannot see it, and far, one to look at. Parts
    // are what it is made of from the foot up, each its share of the bar.
    bars?: { share: number; says: string; label: string; far?: boolean; parts?: { kind: StoryKind; share: number }[] }[];
    // The bar kept and the one the pointer is on, by their places, -1 for
    // none.
    on?: number;
    over?: number;
    onover?: (i: number) => void;
    onpick?: (i: number) => void;
    // What a press on a bar is to the app's log, and whether a bar stays
    // pressed.
    says?: string;
    pressed?: boolean;
    // How many bars the card is laid out for, so the first ones are as wide
    // as they stay.
    places?: number;
    // Room for two lines under the number, on every card beside one whose
    // line may be long.
    tall?: boolean;
    // The mark after the label, and what stands in the place of the line and
    // the bars.
    info?: Snippet;
    foot?: Snippet;
  } = $props();
</script>

<div class="stat">
  <div class="label muted">
    {label}{@render info?.()}
    {#if corner}<span class="corner" class:far>{corner}</span>{/if}
  </div>
  <div class="value">{value}</div>
  {#if foot}{@render foot()}{:else}
  <div class="sub" class:tall class:muted={!warn} class:warn>
    {#if legend}{#each legend as l (l.kind)}<span class="part" data-kind={l.kind}>{l.says}</span>{/each}{:else}{sub}{/if}
  </div>
  <div class="bars" style:--places={places} role="presentation" onpointerleave={() => onover(-1)}>
    {#each bars as b, i (i)}
      <button class="point" class:kept={i === on} class:over={i === over} class:far={b.far} data-log={says} aria-label={b.label} aria-pressed={pressed ? i === on : undefined} onpointerenter={() => onover(i)} onclick={() => onpick(i)}>
        <span class="says">{b.says}</span>
        <span class="fill" class:parted={b.parts} style:--share={b.share}>
          {#each b.parts ?? [] as p (p.kind)}<span class="part" data-kind={p.kind} style:--part={p.share}></span>{/each}
        </span>
      </button>
    {/each}
  </div>
  {/if}
</div>

<style>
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

  /* An info mark is taller than the line, and moves nothing under it. */
  .label {
    display: flex;
    align-items: center;
    gap: 4px;
    height: 16px;
    white-space: nowrap;
  }

  .corner {
    margin-left: auto;
    display: flex;
    align-items: center;
    gap: 6px;
    font-variant-numeric: tabular-nums;
  }

  .corner.far::before {
    content: "";
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
  }

  .value {
    font-size: var(--size-xl);
    font-weight: 600;
    line-height: 29px;
    font-variant-numeric: tabular-nums;
  }

  .sub {
    min-height: 16px;
    font-variant-numeric: tabular-nums;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sub.tall {
    height: 32px;
    white-space: normal;
  }

  .warn {
    color: var(--warn);
  }

  /* A bar has its place of the card, an eighth on Searches, one for each
     week kept, so the first week's is as wide as it stays. Its button is as tall as the highest bar and its number, so a low one is
     as easy to press. */
  .bars {
    display: flex;
    height: 60px;
    margin: 6px -3px 0;
  }

  .point {
    flex: 0 1 calc(100% / var(--places));
    min-width: 0;
    height: 60px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: flex-end;
    padding: 0 clamp(1px, 8%, 3px);
    border: none;
    border-radius: 0;
    background: transparent;
  }

  .fill {
    width: 100%;
    height: max(2px, round(var(--share) * 40px, 1px));
    border-radius: 3px 3px 0 0;
    background: color-mix(in srgb, var(--text) 24%, transparent);
  }

  /* The parts of a bar stand on each other in its height, as faint as a bar
     beside the one kept, and as strong as it on that one. */
  .fill.parted {
    display: flex;
    flex-direction: column-reverse;
    overflow: hidden;
  }

  .fill .part {
    flex: var(--part) 0 0;
    background: color-mix(in srgb, var(--kind) 45%, var(--ink-2));
  }

  .point.over .part {
    background: color-mix(in srgb, var(--kind) 70%, var(--ink-2));
  }

  .point.kept .part {
    background: var(--kind);
  }

  .sub .part {
    color: var(--kind);
  }

  .sub .part + .part {
    margin-left: 10px;
  }

  .says {
    height: 16px;
    font-size: var(--size-s);
    line-height: 16px;
    font-weight: 400;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    color: var(--muted);
  }

  /* The bar the pointer is on is told by itself and by the numbers over
     it, not by a box behind it. The one kept is named kept and not on, the
     name app.css has for a button switched on, whose wash stood behind it
     under the pointer and behind no other bar. */
  .point:hover {
    background: transparent;
  }

  .point.over .fill {
    background: color-mix(in srgb, var(--text) 45%, transparent);
  }

  .point.kept .fill {
    background: var(--text);
  }

  .point.far .fill {
    background: color-mix(in srgb, var(--warn) 70%, transparent);
  }

  .point.far.kept .fill,
  .point.far.over .fill {
    background: var(--warn);
  }

  .point.kept .says,
  .point.over .says {
    color: var(--text);
  }
</style>
