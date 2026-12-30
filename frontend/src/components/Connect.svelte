<script lang="ts">
  // The search for the story of another day the one open is connected with, as
  // Tim chose on 27 December 2026: over the middle of the pane, as wide as what
  // stands under its head, opened by the plus at the foot of what research did,
  // see ResearchLine.svelte. Titles alone are too alike, so each story shows its
  // headline, its day and the first two lines it was told in. The closest come
  // first until something is typed, see review.Connectable, and then those whose
  // headline answers it, in pieces too, before those whose blurb holds it, see
  // lib/match.ts. The arrow keys and Return pick one, and Escape or a press
  // beside it closes the search alone.
  //
  // It is no Pick, the app's one list, on purpose: that list hangs on its
  // trigger, a line a row, and this one is a page of stories to read, two lines
  // of words each, over the middle of the pane.
  import { onMount, untrack } from "svelte";
  import { api, errorText, type Connectable } from "../lib/api";
  import { offered } from "../lib/connect";
  import { marked } from "../lib/match";
  import { dayOfBrief } from "../lib/research";
  import { today } from "../lib/today.svelte";
  import Failed from "./Failed.svelte";
  import SearchField from "./SearchField.svelte";

  let { story, onclose }: { story: string; onclose: () => void } = $props();

  let all = $state.raw<Connectable[] | null>(null);
  let problem = $state("");
  let typed = $state("");
  let lit = $state(0);
  let field = $state<HTMLInputElement>();
  let box = $state<HTMLElement>();
  let list = $state<HTMLElement>();
  const hits = $derived(offered(all ?? [], typed));

  function read() {
    problem = "";
    api
      .connectable(untrack(() => story))
      .then((a) => (all = a))
      .catch((e) => (problem = errorText(e)));
  }
  $effect(() => {
    void typed;
    lit = 0;
    if (list) list.scrollTop = 0;
  });
  onMount(() => {
    read();
    field?.focus({ preventScroll: true });
  });

  function pick(to: Connectable | undefined) {
    if (!to) return;
    onclose();
    void today.connect(story, to.brief, to.story);
  }
  // Every key is the search's while it is open, so none reaches Today behind
  // it, where X would reject the story.
  function key(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.isComposing) return;
    if (e.key === "Escape") onclose();
    else if (e.key === "Enter") pick(hits[lit]?.of);
    else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      lit = Math.max(0, Math.min(hits.length - 1, lit + (e.key === "ArrowDown" ? 1 : -1)));
      list?.children[lit]?.scrollIntoView({ block: "nearest" });
    } else if (e.key !== "Tab") return;
    e.preventDefault();
  }
  function away(e: PointerEvent) {
    if (!box?.contains(e.target as Node)) onclose();
  }
</script>

<svelte:window onpointerdowncapture={away} />

{#snippet words(text: string, at: number[])}{#each marked(text, at) as p, i (i)}{#if p.hit}<mark>{p.text}</mark>{:else}{p.text}{/if}{/each}{/snippet}

<div class="over"></div>
<div class="connect panel" bind:this={box} role="dialog" aria-label="Connect a story" tabindex="-1" onkeydown={key}>
  <SearchField bind:value={typed} bind:field placeholder="Search the stories of other days" aria-label="Search the stories of other days" role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls="connectable" aria-activedescendant={hits.length > 0 ? `connectable-${lit}` : undefined} />
  {#if problem}
    <Failed head="Could not read the stories" why={problem} again={read} report="The stories to connect could not be read" />
  {:else}
    <div class="list" id="connectable" role="listbox" aria-label="Stories of other days" bind:this={list}>
      {#each hits as h, i (`${h.of.brief}/${h.of.story}`)}
        <button id={`connectable-${i}`} class={["hit", { lit: i === lit }]} role="option" aria-selected={i === lit} tabindex="-1" data-log="A story to connect" onpointermove={() => (lit = i)} onclick={() => pick(h.of)}>
          <span class="top"><span class="headline">{@render words(h.of.headline, h.headline)}</span><span class="day num">{dayOfBrief(h.of.brief)}</span></span>
          <span class="blurb">{@render words(h.of.blurb, h.blurb)}</span>
        </button>
      {:else}
        {#if all}<p class="none">{typed.trim() ? "Nothing matches" : "No other day has a story to connect"}</p>{/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .over {
    position: absolute;
    z-index: 5;
    inset: var(--head-h) 0 0;
    background: var(--backdrop);
  }

  /* In the middle of what stands under the pane's head, --edge from its sides,
     where the buttons and the cards begin and end. */
  .connect {
    position: absolute;
    z-index: 6;
    inset: calc(var(--head-h) + var(--edge)) var(--edge) var(--edge);
    height: round(min(516px, 100% - var(--head-h) - 2 * var(--edge)), 1px);
    margin: auto 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    padding: 0;
  }

  .connect:focus {
    outline: none;
  }

  .connect > :global(.search) {
    height: 44px;
    padding: 0 14px;
    font-size: var(--size-m);
  }

  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .hit {
    display: block;
    width: 100%;
    height: auto;
    padding: 10px 14px;
    border: 0;
    border-radius: 0;
    background: none;
    text-align: left;
    white-space: normal;
  }

  .hit.lit {
    background: var(--ink-3);
  }

  .top {
    display: flex;
    align-items: baseline;
    gap: 12px;
  }

  .headline {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--serif);
    font-size: var(--size-m);
    font-weight: 700;
    line-height: 20px;
    color: var(--text);
  }

  .day {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .blurb {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    margin-top: 2px;
    font-size: var(--size-s);
    font-weight: 400;
    line-height: 17px;
    color: var(--muted);
  }

  .none {
    margin: 0;
    padding: 14px;
    color: var(--muted);
  }
</style>
