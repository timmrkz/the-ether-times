<script lang="ts">
  // The causation layer as light goes through it: the questions open at this beat,
  // the brightest first, which is the one asked, and what the pages answer once the
  // light arrives. Which there are and how bright says internal/lens/ask.go. They
  // lie on the dark of LightPlay.svelte, so their colours are its own.
  import type { LightBeat } from "../lib/api";
  import { question } from "../lib/light";

  let { beats, step, gone }: { beats: LightBeat[]; step: number; gone: number } = $props();

  const beat = $derived<LightBeat | undefined>(beats[gone > 0 ? step : step - 1]);
  const answered = $derived(!gone);
  const open = $derived(beat?.open ?? (beat?.slot ? [{ slot: beat.slot, of: beat.of ?? "", light: beat.light }] : []));
  const says = (n: number) => (n === 1 ? "1 page says so" : `${n} pages say so`);
</script>

{#if !beat}
  <p>The story's own words light up.</p>
{:else if beat.slot}
  <ul>
    {#each open as q, i (i)}
      <li class={{ asked: i === 0 }}>
        <span>{question(q.slot, q.of)}</span>
        <i style:width={`${q.light}%`}></i>
        {#if i === 0}
          <span class={{ answer: true, yet: !answered }}>{beat.answer}<small>{beat.pages ? `, ${says(beat.pages)}` : ""}{beat.others?.length ? `. Others: ${beat.others.join(", ")}` : ""}</small></span>
        {/if}
      </li>
    {/each}
  </ul>
{:else if beat.answer}
  <ul>
    <li class="asked">
      <span>{beat.asks || "What happened?"}</span>
      <i style:width="100%"></i>
      <span class={{ answer: true, yet: !answered }}>{beat.answer}<small>{beat.pages ? `, ${says(beat.pages)}` : ""}</small></span>
    </li>
  </ul>
{:else}
  <p>An earlier build told this line, and it asked nothing.</p>
{/if}

<style>
  ul {
    display: grid;
    gap: 9px;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: grid;
    gap: 3px;
    color: #8c93a6;
  }

  li i {
    height: 3px;
    border-radius: 2px;
    background: rgb(111 157 255 / 45%);
  }

  .asked {
    color: #f3f3f1;
    font-weight: 600;
  }

  .asked i {
    background: #6f9dff;
  }

  .answer {
    color: #ffc861;
    transition: opacity 0.15s;
  }

  .answer small {
    color: #b4b6bd;
    font-size: var(--size-s);
    font-weight: 400;
  }

  /* It keeps its place until the light is there, so no row moves. */
  .yet {
    opacity: 0;
  }

  p {
    margin: 0;
    color: #8c93a6;
  }
</style>
