<script lang="ts">
  import { untrack } from "svelte";
  import { laps } from "../lib/onward";

  // Work running in the button it was started from: the spec's ring, 12 px
  // in a button, as the Controls and motion artboard draws it,
  // docs/mockups/motion.py.
  //
  //   waiting  the length is not known: an arc grows and shrinks on one
  //            clock, 1.9 s, while the ring turns on another, 1.37 s, so
  //            the shape never comes round the same way twice in a row
  //   known    fraction from 0 to 1: the arc fills the ring as work lands
  //   done     the ring fades and a check in the colour of good news draws
  //            itself, once
  //
  // It stands before the button's word, in the button's own colour, so it
  // is ink on a button and paper on a primary one. A share that falls is
  // work starting over, a new ring where the share is, never the old one
  // going back, see onward.ts. Under Reduce Motion nothing turns or draws,
  // and the button's word says what is happening.
  let {
    fraction = -1,
    done = false,
    size = 12,
  }: {
    fraction?: number;
    done?: boolean;
    size?: number;
  } = $props();

  // The length of the ring, 2π × 9.
  const round = 56.5;
  const next = laps();
  const lap = $derived(next(fraction));
  const share = $derived(Math.min(Math.max(fraction, 0), 1));
  // A ring that comes up done still draws its check: the check is drawn
  // undrawn once, by reading its style, before it is told to draw, or it
  // would start no transition and stand drawn at once.
  let drawn = $state(false);
  function arm(node: SVGPathElement) {
    void getComputedStyle(node).strokeDashoffset;
    untrack(() => (drawn = true));
  }
  const finished = $derived(done && drawn);
</script>

{#if fraction < 0 && !done}
  <svg class="ring turn" width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
    <circle class="track" cx="12" cy="12" r="9"></circle>
    <circle class="arc" cx="12" cy="12" r="9"></circle>
  </svg>
{:else}
  {#key lap}
    <span class="ring known" style="width: {size}px; height: {size}px" aria-hidden="true">
      <svg class="box" class:gone={finished} width={size} height={size} viewBox="0 0 24 24">
        <circle class="track" cx="12" cy="12" r="9"></circle>
        <circle class="fill" cx="12" cy="12" r="9" style="stroke-dashoffset: {round * (1 - (done ? 1 : share))}"
        ></circle>
      </svg>
      <svg class="check" width={size} height={size} viewBox="0 0 24 24">
        <path d="M5 12.5l4.5 4.5L19 7.5" style="stroke-dashoffset: {finished ? 0 : 24}" {@attach arm}></path>
      </svg>
    </span>
  {/key}
{/if}

<style>
  .ring {
    flex: none;
    display: inline-block;
  }

  circle {
    fill: none;
    stroke: currentColor;
    stroke-width: 2.6;
  }

  /* The ring the arc runs on: the button's colour, faint. */
  .track {
    stroke-opacity: 0.18;
  }

  .turn {
    animation: turn 1.37s linear infinite;
  }

  /* Still, under Reduce Motion, the arc stands at its longest. */
  .arc {
    stroke-linecap: round;
    stroke-dasharray: 38 57;
    stroke-dashoffset: -10;
    animation: arc 1.9s cubic-bezier(0.45, 0, 0.2, 1) infinite;
  }

  @keyframes turn {
    to {
      transform: rotate(360deg);
    }
  }

  @keyframes arc {
    0% {
      stroke-dasharray: 1 57;
      stroke-dashoffset: 0;
    }
    50% {
      stroke-dasharray: 38 57;
      stroke-dashoffset: -10;
    }
    100% {
      stroke-dasharray: 1 57;
      stroke-dashoffset: -56;
    }
  }

  .known {
    position: relative;
  }

  .box {
    position: absolute;
    inset: 0;
    transform: rotate(-90deg);
    transition: opacity 240ms ease;
  }

  .box.gone {
    opacity: 0;
  }

  .fill {
    stroke-linecap: round;
    stroke-dasharray: 56.5;
    transition: stroke-dashoffset 560ms cubic-bezier(0.2, 0, 0, 1);
  }

  .check {
    position: absolute;
    inset: 0;
  }

  .check path {
    fill: none;
    stroke: var(--ok);
    stroke-width: 2.6;
    stroke-linecap: round;
    stroke-linejoin: round;
    stroke-dasharray: 24;
    transition: stroke-dashoffset 420ms cubic-bezier(0.2, 0, 0, 1) 180ms;
  }
</style>
