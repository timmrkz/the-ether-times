<script lang="ts">
  // Memory, where the user guides what the app links by itself, see
  // lib/guiding.ts: a tab for each kind of question and never two in one, one
  // card at a time, and under it the same five buttons in the same place on every
  // tab, the middle one chosen, as they asked on 29 December 2026. A click
  // on a button answers at once, and with the keyboard it is chosen first and
  // taken with Return. What was said last stands beside Undo.
  import Answer from "../components/Answer.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Info from "../components/Info.svelte";
  import StoryLight from "../components/StoryLight.svelte";
  import Tabs from "../components/Tabs.svelte";
  import type { MemoryKind, MemorySide } from "../lib/api";
  import { BAD, did, fromSaid, GRADES, GUIDED, guidedOf, saidOf, keyDoes } from "../lib/guiding";
  import { guiding } from "../lib/guiding.svelte";
  import { asleep, keysElsewhere, pressedAlone } from "../lib/keys";
  import { onePress } from "../lib/press";
  import { shows } from "../lib/shows";
  import { storyLight } from "../lib/storylight.svelte";
  import { onMount } from "svelte";

  let here = $state<HTMLElement>();
  const now = $derived(guidedOf(guiding.tab));
  // Light stands last and asks nothing: it shows how the light of a story goes through
  // the memory, see StoryLight.svelte.
  const LIGHT = "light";
  const light = { value: LIGHT, label: "Light", about: "How the light of a story goes through the memory and what it tells on the way. You only watch, and nothing changes." } as const;
  const tabs: { value: MemoryKind | typeof LIGHT; label: string; about: string; count?: number }[] = $derived([...GUIDED.map((g) => ({ value: g.kind, label: g.tab, about: g.about, count: guiding.waiting(g.kind) })), light]);
  function show(tab: MemoryKind | typeof LIGHT) {
    storyLight.on = tab === LIGHT;
    if (tab !== LIGHT) guiding.show(tab);
  }
  const card = $derived(guiding.card);

  onMount(() => void guiding.open());
  $effect(() => shows("memory tab", storyLight.on ? light.label : now.tab));

  function key(e: KeyboardEvent) {
    if (storyLight.on || e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    if (e.key === "Escape" && guiding.marked) {
      e.preventDefault();
      return guiding.unmark();
    }
    const does = keyDoes(e.key);
    if (!does || !pressedAlone(e) || !card) return;
    // Return on a button the keyboard went to presses that button.
    if (does === "take" && document.activeElement?.closest("button")) return;
    e.preventDefault();
    if (does === "take") guiding.take();
    else if (does === BAD) guiding.take(BAD);
    else guiding.move(does);
  }
</script>

<svelte:window onkeydown={key} />

{#snippet side(name: string, s: MemorySide, asked = false)}
  <article class="card">
    <p class="from muted">
      <span>{name}</span>
      {#if s.page && s === card?.other}
        <button class="link" data-log="Open the page" onclick={() => guiding.read()}>{fromSaid(s)}</button>
      {:else}
        <span class="num">{fromSaid(s)}</span>
      {/if}
    </p>
    {#if !asked && card?.kind === "answers"}
      <Answer words={s.words} at={guiding.marked ?? s.answer} onmark={(at) => guiding.mark(at)} />
    {:else}
      <h2>{s.words}</h2>
    {/if}
    {#if s.more}<p class="more">{s.more}</p>{/if}
    {#if asked && card?.story}
      <dl>
        <dt class="muted">Asked of the story</dt>
        <dd>{card.story}</dd>
        {#if card.grew && card.grew !== card.story}
          <dt class="muted">Because of this sentence</dt>
          <dd>{card.grew}</dd>
        {/if}
      </dl>
      <button class="bad" onclick={onePress(() => guiding.take(BAD))}>Bad question</button>
    {/if}
  </article>
{/snippet}

<section class="page listing" aria-label="Memory" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs {tabs} value={storyLight.on ? LIGHT : guiding.tab} onpick={show} />
    </span>
  </div>
  {#if storyLight.on}
    <StoryLight />
  {:else if card}
    <div class="asks">
      <h1>{now.asks}</h1>
      <Info label="What this does" side="left"
        >{now.about} Wrong and Right settle the pair until you undo it, Farther and Closer move it a step, and Leave it moves nothing. {card.kind === "answers" ? "The yellow words are what the app takes for the answer itself. Select others in the sentence to say that it is those, and Escape takes that back. " : ""}H and L or the arrow keys choose, Return takes it and brings the next card{card.kind === "answers" ? ", B says the question itself is a bad one" : ""}, and Cmd+Z brings the last one back.</Info
      >
    </div>
    <div class="cards" data-private>
      {@render side(now.one, card.one, card.kind === "answers")}
      {@render side(now.other, card.other)}
    </div>
    <div class="scale" role="group" aria-label={now.asks}>
      {#each GRADES as g (g.grade)}
        <button class={{ on: guiding.grade === g.grade }} aria-pressed={guiding.grade === g.grade} data-log={g.label} onclick={onePress(() => guiding.take(g.grade))}>{g.label}</button>
      {/each}
    </div>
  {:else if guiding.problem}
    <Failed head="Could not read what the app linked" why={guiding.problem} again={guiding.load} report="Memory could not be read" />
  {:else if guiding.cards}
    <Empty head="Nothing to do on {now.tab} right now" line={now.about} />
  {/if}
  {#if !storyLight.on}<div class="last muted">
    {#if guiding.marked}
      <span><strong>You marked the answer.</strong></span>
      <button class="quiet" onclick={onePress(() => guiding.undo())}>Undo</button>
    {:else if guiding.last}
      <span><strong>Last card: {saidOf(guiding.last.grade)}.</strong> {did(guiding.last.card, guiding.last.grade)}</span>
      <button class="quiet" onclick={onePress(() => guiding.undo())}>Undo</button>
    {/if}
  </div>{/if}
</section>

<style>
  .asks {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: var(--under-head) var(--edge) var(--gap);
  }

  h1 {
    font-size: var(--size-l);
    line-height: 24px;
    font-weight: 600;
  }

  /* The two sides share the room there is, so the buttons under them stand in one
     place whatever a card says, and a side with more words than fit scrolls. */
  .cards {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr));
    grid-auto-rows: minmax(0, 1fr);
    gap: var(--gap);
    padding: 0 var(--edge);
  }

  .card {
    min-height: 0;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 18px 20px;
    border: var(--line-w) solid var(--line);
    border-radius: 10px;
    background: var(--ink-2);
  }

  .from {
    display: flex;
    justify-content: space-between;
    gap: var(--gap);
    font-size: var(--size-s);
    line-height: 16px;
  }

  /* The answer of a card is in Answer.svelte, and looks as every other side does. */
  .card :global(h2) {
    font-family: var(--serif);
    font-size: var(--size-xl);
    line-height: 30px;
    font-weight: 700;
    overflow-wrap: anywhere;
  }

  .more {
    font-size: var(--size-l);
    line-height: 24px;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }

  dl,
  dd {
    margin: 0;
  }

  dt {
    font-size: var(--size-s);
    line-height: 16px;
  }

  dd {
    margin: 4px 0 12px;
    font-size: var(--size-l);
    line-height: 24px;
    overflow-wrap: anywhere;
  }

  /* At the foot of its card, so it stands in one place whatever the card says. */
  .bad {
    flex: none;
    align-self: flex-start;
    margin-top: auto;
  }

  /* Five of one width, sharing the row, so each is where the hand left it. */
  .scale {
    flex: none;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: var(--gap);
    padding: var(--gap) var(--edge) 0;
  }

  .last {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: calc(var(--control-h) + 2 * var(--gap));
  }
</style>
