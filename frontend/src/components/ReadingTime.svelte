<script lang="ts">
  // The reading time of the brief against its cap, in the head of the
  // preview of the email, beside Publish, where Tim asked for it on 15
  // December 2026. Past the cap it turns to the colour of a warning.
  // Nothing while there is no brief.
  //
  // Two looks, to try, as Tim asked: the numbers alone, or a pill the
  // height of the controls whose foot is the bar, filling to the cap.
  // A click on it switches between them, kept between runs, see
  // lib/reading.ts. Once Tim has picked one, the other and the click go.
  import { meter } from "../lib/brief";
  import { readLook, keepLook, type Look } from "../lib/reading";
  import { today } from "../lib/today.svelte";

  const t = $derived(today.now);
  const reading = $derived(meter(t?.seconds ?? 0, t?.cap ?? 0));
  let look = $state<Look>(readLook());

  function swap() {
    look = look === "pill" ? "numbers" : "pill";
    keepLook(look);
  }
</script>

{#if t?.brief}
  <button
    class="meter num"
    class:quiet={look === "numbers"}
    class:pill={look === "pill"}
    class:over={reading.over}
    aria-label="Reading time {reading.words}, as {look === 'pill' ? 'a pill' : 'numbers'}. Switch the look"
    onclick={swap}
    >{reading.words}{#if look === "pill"}<span class="rule-frame" aria-hidden="true"
        ><span class="track"></span><span class="fill" style:--fill={reading.fill}></span></span
      >{/if}</button
  >
{/if}

<style>
  .meter {
    flex: none;
    font-size: var(--size-s);
    font-weight: 500;
    color: var(--muted);
    white-space: nowrap;
  }

  /* The numbers alone are words, not a face to press: no ground and no
     edge, only the room a control keeps inside it. */
  .meter.quiet {
    color: var(--faint);
  }

  .meter.over {
    color: var(--err);
  }

  /* The pill is a control of the row's height, its foot the bar: the
     line of the rule, lying over the edge and clipped to its corners,
     see .rule-frame in app.css, standing still, since this is no work
     in hand. */
  .pill {
    position: relative;
  }

  .pill .rule-frame {
    inset: calc(-1 * var(--line-w));
  }

  .track,
  .fill {
    position: absolute;
    left: 0;
    bottom: 0;
    height: 2px;
  }

  .track {
    right: 0;
    background: var(--line);
  }

  .fill {
    width: round(calc(var(--fill) * 100%), 1px);
    background: var(--muted);
  }

  .over .fill {
    background: var(--err);
  }
</style>
