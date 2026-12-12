<script lang="ts">
  // The reading time of the brief against its cap, in the head of the
  // preview of the email, where Tim asked for it on 12 December 2026, so
  // the title bar holds only the date, its arrows and the calendar. It
  // was in the title bar before, and on Today's list before that. The
  // words, and a short bar that fills to the cap. Past the cap both turn
  // to the colour of a warning. Nothing while there is no brief.
  import { meter } from "../lib/brief";
  import { today } from "../lib/today.svelte";

  const t = $derived(today.now);
  const reading = $derived(meter(t?.seconds ?? 0, t?.cap ?? 0));
</script>

{#if t?.brief}
  <span class="meter num" class:over={reading.over} title="The reading time of the brief. The most it may take is in Settings"
    >{reading.words}<span class="track" aria-hidden="true"><span class="fill" style:--fill={reading.fill}></span></span></span
  >
{/if}

<style>
  .meter {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--size-s);
    font-weight: 500;
    color: var(--faint);
    white-space: nowrap;
    --wails-draggable: no-drag;
  }

  .meter.over {
    color: var(--err);
  }

  .track {
    display: flex;
    width: 56px;
    height: 2px;
    background: var(--line);
  }

  .fill {
    width: round(calc(var(--fill) * 56px), 1px);
    background: var(--muted);
  }

  .over .fill {
    background: var(--err);
  }
</style>
