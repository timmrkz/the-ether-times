<script lang="ts">
  // What a page works on, at the right end of its row in the open sidebar:
  // the ring the marks of Today run, and a click on it opens what runs, what
  // waits its turn and what ran before, for that page alone, as the user
  // chose on 29 December 2026. On the rail there is no room for it, and the
  // dot on the page's icon pulses instead. The pointer that comes for the
  // dot opens the sidebar, so the ring is there by the time it is reached.
  // Work can be over before the user looks, so while the pointer is on the row
  // of a page that worked since the app opened, a faint ring stands still
  // there and opens the same panel.
  // The sidebar stays open while the panel is, holds.
  //
  // The ring of a piece of work is the button that stops it, the square in it
  // under the pointer, as the mark of a story in the lists of Today is, and
  // the number of a story in line takes it out. How long all of it still takes is said
  // once, at the head of the panel, and beside the ring in the sidebar, the
  // same way for every kind of work. The user picked both on 30 December
  // 2026: the square button at the end of each row looked like a checkbox.
  import { untrack } from "svelte";
  import { Popover } from "bits-ui";
  import Mark from "./Mark.svelte";
  import { clock } from "../lib/collecting";
  import { named } from "../lib/performance";
  import { onePress } from "../lib/press";
  import { minutes } from "../lib/researchline";
  import { shows } from "../lib/shows";
  import { before, cameOf, leftOf, long, ringOf, type Work, type WorkPage } from "../lib/working";
  import { working } from "../lib/working.svelte";

  let { page, label, holds }: { page: WorkPage; label: string; holds: (open: boolean, escaped?: boolean) => void } = $props();

  const works = $derived(working.works.filter((w) => w.page === page));
  const running = $derived(works.filter((w) => w.waits === 0));
  const waiting = $derived(works.filter((w) => w.waits > 0));
  const ran = $derived(before(working.runs, page));
  const ring = $derived(ringOf(works));
  const left = $derived(minutes(leftOf(works)));
  // The piece of work whose ring is under the pointer or has the keyboard,
  // which shows the square.
  let hand = $state("");

  let open = $state(false);
  // Whether Escape closed the panel, which closes the sidebar with it.
  let escaped = false;
  $effect(() => {
    if (!open) return;
    escaped = false;
    untrack(() => holds(true));
    shows("at work", page);
    return () => {
      shows("at work", "closed");
      hand = "";
      untrack(() => holds(false, escaped));
    };
  });

  // The keyboard goes to the panel and not to its first button, which stops
  // work.
  let panel = $state<HTMLElement>();
  function opened(e: Event) {
    e.preventDefault();
    panel?.focus({ preventScroll: true });
  }

  // One ring losing the keyboard to another under the pointer leaves that
  // one its square. A ring that goes loses it too, since nothing tells of a
  // pointer that was on it.
  function letsGo(w: Work) {
    if (hand === w.key) hand = "";
  }

  function go(w: Work) {
    open = false;
    working.go(w);
  }
  function stop(w: Work) {
    // The box that asks before a story's work ends stands over the app
    // alone.
    if (w.stop === "research" || w.stop === "draft") open = false;
    working.stop(w);
  }
</script>

{#snippet row(w: Work)}
  {const headline = $derived(working.headline(w))}
  {const leads = $derived(working.leads(w))}
  <li class={{ leads }}>
    {#if w.stop}
      <button
        class="quiet ring"
        aria-label={w.stop === "line" ? "Take out of the line" : "Stop"}
        onpointerenter={() => (hand = w.key)}
        onpointerleave={() => letsGo(w)}
        onfocus={(e) => e.currentTarget.matches(":focus-visible") && (hand = w.key)}
        onblur={() => letsGo(w)}
        onclick={onePress(() => stop(w))}
        {@attach () => () => letsGo(w)}
      >
        {@render mark(w)}
      </button>
    {:else}
      <span class="ring">{@render mark(w)}</span>
    {/if}
    {#if leads}
      <button class="item what" data-log="Go to the work" onclick={() => go(w)}>{@render words(w, headline)}</button>
    {:else}
      <div class="what">{@render words(w, headline)}</div>
    {/if}
  </li>
{/snippet}

{#snippet mark(w: Work)}
  <Mark done={false} busy={w.waits === 0} label="" bare presses={!!w.stop} does={w.stop && hand === w.key ? "stop" : ""} place={w.waits} fraction={w.fraction} />
{/snippet}

<!-- A story in line has its headline alone, since the head over it says what
     it waits for. -->
{#snippet words(w: Work, headline: string)}
  {#if w.says}
    <span class="says">{w.says}</span>
    {#if headline}<span class="why headline">{headline}</span>{/if}
    {#if w.why}<span class="why">{w.why}</span>{/if}
  {:else}
    <span class="headline">{headline || "A story of another brief"}</span>
  {/if}
{/snippet}

{#snippet head(words: string, first: boolean)}
  <h3>{words}{#if first && left}<span class="num">About {left} left</span>{/if}</h3>
{/snippet}

<!-- The ring stays while the panel hangs on it, so work that ends does not
     take away what the user is reading. -->
{#if ring || open || ran.length > 0}
  <Popover.Root bind:open>
    <Popover.Trigger>
      {#snippet child({ props })}
        <button {...props} class={["quiet at-work", { idle: !ring && !open }]} aria-label={ring ? `${label}, at work` : `${label}, worked before`} data-log="{label}, at work">
          <!-- The row of Updates names the build there. -->
          {#if ring && left && page !== "updates"}<span class="num">{left}</span>{/if}
          {#if !ring}<svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><circle cx="9" cy="9" r="7.35" /></svg>{:else}
          <Mark done={false} busy={!!ring?.busy} label="" bare count={ring && !ring.waits ? ring.count : 0} place={ring?.waits ? Math.max(ring.count, 1) : 0} fraction={ring?.fraction ?? -1} />{/if}
        </button>
      {/snippet}
    </Popover.Trigger>
    <Popover.Portal>
      <Popover.Content side="right" align="start" sideOffset={10} collisionPadding={8} onEscapeKeydown={() => (escaped = true)} onOpenAutoFocus={opened} onCloseAutoFocus={(e) => e.preventDefault()}>
        {#snippet child({ props, wrapperProps, open: shownNow })}
          {#if shownNow}
            <div {...wrapperProps}>
              <!-- Keys pressed in the panel are the panel's: none reaches
                   Today behind it. Escape and Tab go on, as in the calendar. -->
              <div {...props} bind:this={panel} tabindex="-1" class="panel works" aria-label="What {label} works on" data-private onkeydown={(e) => e.key !== "Escape" && e.key !== "Tab" && e.stopPropagation()}>
                {#if works.length === 0}{@render head("Nothing runs now", false)}{/if}
                {#if running.length > 0}
                  {@render head("Now", true)}
                  <ul>{#each running as w (w.key)}{@render row(w)}{/each}</ul>
                {/if}
                {#if waiting.length > 0}
                  {@render head("Next", running.length === 0)}
                  <ul>{#each waiting as w (w.key)}{@render row(w)}{/each}</ul>
                {/if}
                {#if ran.length > 0}
                  <h3 class="before">Before</h3>
                  <ul class="ran">
                    {#each ran as w (w.id)}
                      <li><span class="name">{named(w.name)}</span><span>{cameOf(w)}</span><span class="num">{long(w.took)}</span><span class="num">{clock(new Date(w.began))}</span></li>
                    {/each}
                  </ul>
                {/if}
              </div>
            </div>
          {/if}
        {/snippet}
      </Popover.Content>
    </Popover.Portal>
  </Popover.Root>
{/if}

<style>
  /* Over the end of the page's row, whose own words end before it. */
  .at-work {
    position: absolute;
    top: 0;
    right: 0;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 calc((var(--control-h) - 18px) / 2);
    font-size: var(--size-s);
    color: var(--muted);
  }

  circle {
    fill: none;
    stroke: var(--faint);
    stroke-width: 1.3;
  }

  .works {
    width: 380px;
    max-width: calc(100dvw - var(--rail) - 16px);
    max-height: calc(100dvh - 56px);
    overflow-y: auto;
    padding: 4px 0 8px;
    outline: none;
  }

  h3 {
    display: flex;
    justify-content: space-between;
    margin: 0;
    padding: 8px 12px 4px;
    font-size: var(--size-s);
    font-weight: 600;
    color: var(--muted);
  }

  h3 .num {
    color: var(--text);
  }

  .before {
    margin-top: 8px;
    border-top: 1px solid var(--line);
    padding-top: 12px;
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 8px 0 12px;
  }

  /* Only a row that leads somewhere is lit. */
  .leads:hover {
    background: var(--row-lit);
  }

  .ring {
    display: flex;
    flex: none;
    width: 18px;
    height: 18px;
    padding: 0;
    border: 0;
    border-radius: 50%;
  }

  /* The faint round under the hand is the mark's own. */
  button.ring:hover:not(:disabled) {
    background: none;
  }

  /* The mark takes the press on a round larger than its ring, and stands on
     the ring's place. */
  .ring :global(.mark.presses) {
    flex: none;
    margin: -6px;
    display: grid;
    place-items: center;
  }

  /* The square takes the place of what stood in the ring, and a press on
     something that goes before it is let go of is no click. */
  .ring :global(svg) {
    pointer-events: none;
  }

  .what {
    display: block;
    flex: 1;
    min-width: 0;
    height: auto;
    padding: 5px 0;
    border: 0;
    background: none;
    box-shadow: none;
    text-align: left;
    font-weight: 400;
  }

  /* The whole row is lit, its ring too, so the words draw no box of
     their own in it. */
  .what:hover:not(:disabled) {
    background: none;
  }

  .says,
  .why,
  .headline {
    display: block;
    line-height: 18px;
  }

  .says {
    font-weight: 600;
  }

  .why {
    font-size: var(--size-s);
    color: var(--muted);
    white-space: normal;
  }

  .headline {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .ran li {
    display: grid;
    grid-template-columns: 1fr 56px 56px 40px;
    padding: 3px 12px;
    font-size: var(--size-s);
    line-height: 18px;
    color: var(--muted);
  }

  .ran .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
  }

  .ran .num {
    text-align: right;
  }
</style>
