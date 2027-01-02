<script lang="ts">
  // Light, the tab of Memory that shows how the light of a story goes through the
  // memory, as the user asked on 1 January 2027: every story of every brief on the
  // left, the newest first and the closest to what is typed, and the light of the
  // one picked beside it, see LightPlay.svelte. Looking changes nothing, neither the
  // memory nor a story. J and K go down and up the list, as on Today.
  import { onMount } from "svelte";
  import { offered } from "../lib/connect";
  import { asleep, keysElsewhere, pressedAlone } from "../lib/keys";
  import { dayOfBrief } from "../lib/research";
  import { shows } from "../lib/shows";
  import { pageKey } from "../lib/pagekey";
  import { sameStory, storyLight } from "../lib/storylight.svelte";
  import Empty from "./Empty.svelte";
  import Failed from "./Failed.svelte";
  import LightPlay from "./LightPlay.svelte";
  import Mark from "./Mark.svelte";
  import SearchField from "./SearchField.svelte";
  import StoryHit from "./StoryHit.svelte";

  let here = $state<HTMLElement>();
  let field = $state<HTMLInputElement>();
  let list = $state<HTMLElement>();
  const hits = $derived(offered(storyLight.all ?? [], storyLight.typed));
  const picked = $derived(storyLight.picked);

  onMount(() => storyLight.open());
  $effect(() => shows("story told by light", picked ? `story ${picked.story} of ${picked.brief}` : "none"));
  $effect(() => {
    void storyLight.typed;
    if (list) list.scrollTop = 0;
  });

  function go(by: 1 | -1) {
    const at = hits.findIndex((h) => sameStory(picked, h.of));
    const to = at < 0 ? 0 : Math.max(0, Math.min(hits.length - 1, at + by));
    if (!hits[to] || to === at) return;
    void storyLight.pick(hits[to].of);
    list?.children[to]?.scrollIntoView({ block: "nearest" });
  }
  function key(e: KeyboardEvent) {
    storyLight.typed = pageKey(e, { here, field, typed: storyLight.typed });
    if (e.defaultPrevented || keysElsewhere() || asleep(here) || !pressedAlone(e)) return;
    if (e.key !== "j" && e.key !== "k") return;
    e.preventDefault();
    go(e.key === "j" ? 1 : -1);
  }
  // In the field the arrows go along what it found, and Return shows the first.
  function typing(e: KeyboardEvent) {
    if (e.isComposing) return;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") go(e.key === "ArrowDown" ? 1 : -1);
    else if (e.key === "Enter") {
      if (hits[0] && !hits.some((h) => sameStory(picked, h.of))) void storyLight.pick(hits[0].of);
      field?.blur();
    } else return;
    e.preventDefault();
  }
</script>

<svelte:window onkeydown={key} />

<div class="light" bind:this={here}>
  {#if storyLight.problem}
    <Failed head="Could not read the stories" why={storyLight.problem} again={storyLight.load} report="The stories for Light could not be read" />
  {:else if storyLight.all?.length === 0}
    <Empty head="No brief has a story yet" line="Once one does, you can watch how its light goes through the memory." />
  {:else if storyLight.all}
    <div class="side">
      <SearchField framed bind:value={storyLight.typed} bind:field aria-label="Find a story" placeholder="Find a story" autocomplete="off" onkeydown={typing} />
      <div class="list" role="group" aria-label="Stories" bind:this={list} data-private>
        {#each hits as h (`${h.of.brief}/${h.of.story}`)}
          <StoryHit {h} lit={sameStory(picked, h.of)} aria-pressed={sameStory(picked, h.of)} log="A story to watch" onclick={() => void storyLight.pick(h.of)} />
        {:else}
          <p class="muted none">Nothing matches</p>
        {/each}
      </div>
    </div>
    {#if storyLight.told}
      {#key storyLight.told}<LightPlay light={storyLight.told} />{/key}
    {:else if storyLight.why}
      <Failed head="Could not follow its light" why={storyLight.why} again={storyLight.again} report="The light of a story could not be followed" />
    {:else if storyLight.stopped}
      <Empty head="Stopped"><button onclick={() => void storyLight.again()}>Continue</button></Empty>
    {:else if !picked}
      <Empty head="Pick a story" line="Its light then goes through the memory as it stood that day." />
    {:else}
      <p class="waits muted" role="status"><Mark done={false} busy label="" bare /><span>Following its light through the memory of {dayOfBrief(picked.brief)}. The first story of a day takes longest, since the memory is filled the way it was that day.</span></p>
    {/if}
  {/if}
</div>

<style>
  .light {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(220px, 320px) minmax(0, 1fr);
    gap: var(--gap);
    padding: var(--under-head) var(--edge) var(--edge);
  }

  /* What stands alone, with no list beside it. */
  .light > :global(.empty:first-child) {
    grid-column: 1 / -1;
  }

  .side {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    min-width: 0;
    min-height: 0;
  }

  .side > :global(.framed) {
    flex: none;
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow: hidden auto;
    border-radius: 10px;
    background: var(--ink-2);
  }

  .none {
    padding: 10px 14px;
  }

  .waits {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
  }

  @media (max-width: 900px) {
    .light {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: 200px minmax(0, 1fr);
    }
  }
</style>
