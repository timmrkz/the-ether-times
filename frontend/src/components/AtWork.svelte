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
  import { untrack } from "svelte";
  import { Popover } from "bits-ui";
  import Icon from "./Icon.svelte";
  import Mark from "./Mark.svelte";
  import { clock } from "../lib/collecting";
  import { named } from "../lib/performance";
  import { onePress } from "../lib/press";
  import { shows } from "../lib/shows";
  import { rowOf } from "../lib/today";
  import { today } from "../lib/today.svelte";
  import { before, cameOf, long, ringOf, type Work, type WorkPage } from "../lib/working";
  import { working } from "../lib/working.svelte";

  let { page, label, holds }: { page: WorkPage; label: string; holds: (open: boolean, escaped?: boolean) => void } = $props();

  const works = $derived(working.works.filter((w) => w.page === page));
  const running = $derived(works.filter((w) => w.waits === 0));
  const waiting = $derived(works.filter((w) => w.waits > 0));
  const ran = $derived(before(working.runs, page));
  const ring = $derived(ringOf(works));

  let open = $state(false);
  // Whether Escape closed the panel, which closes the sidebar with it.
  let escaped = false;
  $effect(() => {
    if (!open) return;
    escaped = false;
    untrack(() => holds(true));
    const still = working.tick();
    shows("at work", page);
    return () => {
      still();
      shows("at work", "closed");
      untrack(() => holds(false, escaped));
    };
  });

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
  {const headline = $derived(rowOf(today.now, w.story)?.headline)}
  <li>
    <span class="ring"><Mark done={false} busy={w.waits === 0} label="" bare place={w.waits} fraction={w.fraction} /></span>
    <button class="item what" data-log="Go to the work" onclick={() => go(w)}>
      <span class="says">{w.says}</span>
      {#if headline}<span class="why headline">{headline}</span>{/if}
      {#if w.why}<span class="why">{w.why}</span>{/if}
    </button>
    {#if w.began > 0}<span class="num since">{long(working.clock - w.began)}</span>{/if}
    <span class="end">
      {#if w.stop}<button class="quiet stop" aria-label="Stop" onclick={onePress(() => stop(w))}><Icon name="stop" size={14} /></button>{/if}
    </span>
  </li>
{/snippet}

<!-- The ring stays while the panel hangs on it, so work that ends does not
     take away what the user is reading. -->
{#if ring || open || ran.length > 0}
  <Popover.Root bind:open>
    <Popover.Trigger>
      {#snippet child({ props })}
        <button {...props} class={["quiet at-work", { idle: !ring && !open }]} aria-label={ring ? `${label}, at work` : `${label}, worked before`} data-log="{label}, at work">
          {#if !ring}<svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><circle cx="9" cy="9" r="7.35" /></svg>{:else}
          <Mark done={false} busy={!!ring?.busy} label="" bare count={ring && !ring.waits ? ring.count : 0} place={ring?.waits ? Math.max(ring.count, 1) : 0} fraction={ring?.fraction ?? -1} />{/if}
        </button>
      {/snippet}
    </Popover.Trigger>
    <Popover.Portal>
      <Popover.Content side="right" align="start" sideOffset={10} collisionPadding={8} onEscapeKeydown={() => (escaped = true)} onCloseAutoFocus={(e) => e.preventDefault()}>
        {#snippet child({ props, wrapperProps, open: shownNow })}
          {#if shownNow}
            <div {...wrapperProps}>
              <!-- Keys pressed in the panel are the panel's: none reaches
                   Today behind it. Escape and Tab go on, as in the calendar. -->
              <div {...props} class="panel works" aria-label="What {label} works on" data-private onkeydown={(e) => e.key !== "Escape" && e.key !== "Tab" && e.stopPropagation()}>
                <h3>{running.length > 0 ? "Now" : "Nothing runs now"}</h3>
                {#if running.length > 0}
                  <ul>{#each running as w (w.key)}{@render row(w)}{/each}</ul>
                {/if}
                {#if waiting.length > 0}
                  <h3>Next</h3>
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
    display: grid;
    place-items: center;
    width: var(--control-h);
    padding: 0;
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
  }

  h3 {
    margin: 0;
    padding: 8px 12px 4px;
    font-size: var(--size-s);
    font-weight: 600;
    color: var(--muted);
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

  li:hover {
    background: var(--row-lit);
  }

  .ran li:hover {
    background: none;
  }

  .ring {
    display: flex;
    flex: none;
    width: 18px;
  }

  .what {
    display: block;
    flex: 1;
    min-width: 0;
    height: auto;
    padding: 7px 0;
    border: 0;
    background: none;
    box-shadow: none;
    text-align: left;
    font-weight: 400;
  }

  /* The whole row is lit, its square too, so the words draw no box of
     their own in it. */
  .what:hover:not(:disabled) {
    background: none;
  }

  .says,
  .why {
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

  .why.headline {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .since {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .end {
    flex: none;
    width: 24px;
  }

  .stop {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    padding: 0;
    color: var(--muted);
  }

  .stop:hover {
    color: var(--text);
  }

  /* Filled, as the square in the mark of a story is. */
  .stop :global(svg) {
    fill: currentColor;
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
