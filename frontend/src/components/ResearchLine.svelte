<script lang="ts">
  // What research did on a story, at the very foot of its pane, under
  // the note, as Tim chose on the canvas of the work queue, 17 December
  // 2026: one line, closed at first, Research · 2 runs · last 13:34, with
  // no mark before it, since the story's row has the mark. Open, it lists
  // what each run did, the newest first, in the words of lib/research.ts:
  // a run's start with the bigger dot, each page read with a smaller one,
  // filled for a page that found something, hollow for one with nothing
  // new, and red for one that could not be read, the one colour, what
  // it came to that is no page, what the note asks, why the story happened
  // and the bridges between its facts, each found or not, here and nowhere
  // else on the pane, as Tim asked on 25 December 2026, and the drafts
  // landing. A question is one line and its answer in brief the next, and
  // a click on the answer opens the page's whole sentence and its link in a
  // bubble over the log, so no row moves, as Tim chose the same day: two
  // lines of a sentence cut short answered nothing. A click on a question
  // of the note opens the words of his it was made from the same way, since
  // he asked how anybody can be sure that the two mean the same. A thin line joins the dots of one run. The run going
  // shows as it goes: on top the step it is at, with the time it began
  // and the sidebar's pulsing dot, and the closed line says the same
  // step, as Tim asked on 17 December 2026. Each page read is a link,
  // underlined, and opens in the browser, the run going's too, but for a
  // story of an earlier brief, which opens on Today, whose Back comes
  // back here. It is a disclosure as
  // Finder's list view has it, its chevron pointing right while closed and
  // down while open, the whole width of the pane. A story never researched
  // shows none of it.
  import { untrack } from "svelte";
  import { Popover } from "bits-ui";
  import { api, errorText, type ResearchLine } from "../lib/api";
  import { earlier, history, line, shortLink, type Now, type Row } from "../lib/research";
  import { shows } from "../lib/shows";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";
  import Icon from "./Icon.svelte";

  let { story, research, now, scroller }: { story: string; research: ResearchLine | undefined; now: Now; scroller: HTMLElement | undefined } = $props();

  // Come back to from a story of an earlier brief, the list is open again,
  // see TodayState's left.
  let open = $state(untrack(() => today.returned?.story === story));
  const words = $derived(line(research, now));
  const rows = $derived(open ? history(research, now.researching ? now.live : undefined) : []);
  const opens = $derived((research?.runs.length ?? 0) > 0 || !!(now.researching && now.live));

  // The answer whose bubble is open, by its run and words, one at a time,
  // so it stays open as a run adds rows over it.
  let whole = $state("");
  const key = (r: Row) => `${r.run} ${r.words} ${r.whole}`;

  $effect(() => shows("what research did", open && opens ? "open" : "closed"));
  const bubble = $derived(whole !== "" && rows.some((r) => key(r) === whole));
  $effect(() => shows("answer of research", bubble ? "open" : "closed"));

  // Keys pressed while the bubble is open are the bubble's, from the frame
  // it opens and before the keyboard is in it: none reaches Today behind it,
  // where X would reject the story open. Escape and Tab go on, to close it
  // and leave it.
  function keep(e: KeyboardEvent) {
    if (bubble && e.key !== "Escape" && e.key !== "Tab") e.stopPropagation();
  }

  function visit(link: string) {
    const told = earlier(link);
    if (told) {
      void today.goTo(told.brief, told.story, scroller?.scrollTop);
      return;
    }
    api.openReadPage(story, link).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }
</script>

<svelte:window onkeydowncapture={keep} />

{#if words.length > 0}
  <section class="research" aria-label="Research" data-private>
    {#if opens}
      <button class="quiet head" data-log="What research did" aria-expanded={open} onclick={() => (open = !open)}
        ><span class="turn" class:open><Icon name="chevron" size={12} /></span>{@render said()}</button
      >
    {:else}
      <div class="head">{@render said()}</div>
    {/if}
    {#if open && opens}
      <ol class="history">
        <!-- By their place from the foot, since a run adds rows on top. -->
        {#each rows as r, i (r.kind === "now" ? "now" : rows.length - i)}
          <li class="row {r.kind}" class:answer={r.answer}>
            <span class="gutter">
              {#if r.up}<span class="up"></span>{/if}
              {#if r.down}<span class="down"></span>{/if}
              {#if r.kind === "told"}<span class="plane"><Icon name="today" size={12} /></span>{:else}<span class="mark" class:dot={r.kind === "now"} class:busy={r.kind === "now"}></span>{/if}
            </span>
            {#if r.timed}<span class="time num">{r.time}</span>{/if}
            <span class="words"
              >{#if r.whole}{@render brief(r)}{:else if r.link}<button class="link page" data-log={r.kind === "told" ? "A story this one goes on from" : "A page research read"} onclick={() => visit(r.link)}>{r.words}</button
                >{:else}<span class="name">{r.words}</span>{/if}{#if r.more}<span class="more">{` · ${r.more}`}</span>{/if}</span
            >
          </li>
        {/each}
      </ol>
    {/if}
  </section>
{/if}

{#snippet brief(r: Row)}
  <Popover.Root bind:open={() => whole === key(r), (on) => (whole = on ? key(r) : whole === key(r) ? "" : whole)}>
    <Popover.Trigger>
      {#snippet child({ props })}
        <button {...props} class="quiet brief" data-log={r.answer ? "An answer of research" : "A question of research"}><span class="name">{r.words}</span><Icon name={whole === key(r) ? "ascending" : "descending"} size={12} /></button>
      {/snippet}
    </Popover.Trigger>
    <Popover.Portal>
      <Popover.Content sideOffset={4} align="start" collisionPadding={8} onCloseAutoFocus={(e) => e.preventDefault()}>
        {#snippet child({ props, wrapperProps, open: shownNow })}
          {#if shownNow}
            <div {...wrapperProps}>
              <div {...props} class="panel whole selectable" aria-label={r.answer ? "The whole answer" : "The whole question"} data-private>
                {#if r.question}<p class="question">{r.question}</p>{/if}
                <p>{r.whole}</p>
                {#if r.note}<p class="noted">{`From your note: “${r.note}”`}</p>{/if}
                {#if r.link}<button class="link page" data-log="A page research read" onclick={() => visit(r.link)}>{shortLink(r.link)}</button>{/if}
              </div>
            </div>
          {/if}
        {/snippet}
      </Popover.Content>
    </Popover.Portal>
  </Popover.Root>
{/snippet}

{#snippet said()}
  <span class="said num"
    >{#each words as w, i (i)}{#if i > 0}<span class="sep">{" · "}</span>{/if}<span class:first={i === 0}>{w}</span>{/each}</span
  >
{/snippet}

<style>
  .research {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  /* The head runs the whole width of the pane, its words a control's
     padding in, so its hover is a row of its own, found by Tim. */
  .head {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: var(--control-h);
    padding: 0 var(--control-pad);
    min-width: 0;
    text-align: left;
  }

  .said {
    white-space: pre;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .first {
    color: var(--text);
    font-weight: 500;
  }

  .sep {
    color: var(--faint);
  }

  .turn {
    display: inline-grid;
    color: var(--muted);
  }

  .turn.open {
    transform: rotate(90deg);
  }

  /* The rows start where the head's words do, the line of dots under
     the chevron. */
  .history {
    list-style: none;
    margin: 0;
    padding: 0 var(--control-pad) 4px;
    font-variant-numeric: tabular-nums;
  }

  /* Each row 24 px high, the dots in a column 12 px wide, the line on
     its 6th pixel, so a dot of an odd size sits whole on it: 7 px for
     a page, the drafts and the step at work, 11 px for a run's start,
     the bigger dots Tim asked for on 17 December 2026. */
  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 24px;
    min-width: 0;
  }

  .gutter {
    position: relative;
    flex: none;
    width: 12px;
    align-self: stretch;
  }

  .up,
  .down {
    position: absolute;
    left: 5px;
    width: 0;
    border-left: 1px solid var(--btn-line);
  }

  /* The line stops at the edge of each dot, so a hollow dot stays
     hollow. */
  .up {
    top: 0;
    height: 9px;
  }

  .down {
    top: 16px;
    bottom: 0;
  }

  .start .up {
    height: 7px;
  }

  .start .down {
    top: 18px;
  }

  /* A story of an earlier brief: the paper plane of Today and Publish where
     a page has its dot, the line stopping a pixel short of it. */
  .plane {
    position: absolute;
    left: 0;
    top: 6px;
    display: block;
    width: 12px;
    height: 12px;
    color: var(--text);
  }

  .plane :global(svg) {
    display: block;
  }

  /* The headline it was told under, in ink, since it is what the user looks
     for here. */
  .told .page {
    color: var(--text);
  }

  .told .up {
    height: 5px;
  }

  .told .down {
    top: 19px;
  }

  .mark {
    position: absolute;
    left: 2px;
    top: 9px;
    width: 7px;
    height: 7px;
    box-sizing: border-box;
    border-radius: 50%;
    background: var(--muted);
  }

  /* A page with nothing new: the dot hollow, its edge the found dot's
     grey. */
  .nothing .mark {
    background: none;
    border: 1px solid var(--muted);
  }

  .failed .mark {
    background: var(--err);
  }

  /* The step at work: the sidebar's dot, .dot.busy in app.css, its
     ring widening and fading, at the size of the dots here. */
  .now .mark {
    position: absolute;
    width: 7px;
    height: 7px;
    background: var(--accent);
  }

  /* A run's start: the bigger dot, in ink. */
  .start .mark {
    left: 0;
    top: 7px;
    width: 11px;
    height: 11px;
    background: var(--text);
  }

  .time {
    flex: none;
    width: 44px;
    white-space: nowrap;
    color: var(--faint);
  }

  /* The words of a row: a page's name gives way first, cut at its
     end, so what the page gave always shows. */
  .words {
    flex: 1;
    display: flex;
    min-width: 0;
    white-space: pre;
    color: var(--muted);
  }

  /* An answer in brief is a line like every other, in ink, its words
     where the question's are and its face a pad wider on either side. */
  .brief {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    height: 24px;
    margin-left: -6px;
    padding: 0 6px;
    color: var(--text);
    font-weight: 500;
  }

  .brief > :global(svg) {
    flex: none;
    color: var(--muted);
  }

  /* The answer whole, over the log, so no row moves, as wide as a line of
     it reads well and never past the app's edge. */
  .whole {
    box-sizing: border-box;
    max-width: min(460px, var(--bits-popover-content-available-width));
    max-height: var(--bits-popover-content-available-height);
    overflow: auto;
    padding: 10px 12px;
    font-size: var(--size-s);
    line-height: 18px;
    overflow-wrap: anywhere;
  }

  .whole:focus {
    outline: none;
  }

  .whole p {
    margin: 0;
  }

  .whole p.question {
    margin-bottom: 6px;
    color: var(--muted);
  }

  .whole p.noted {
    margin-top: 6px;
    color: var(--muted);
  }

  .whole .page {
    display: block;
    max-width: 100%;
    margin-top: 6px;
  }

  .nothing.answer .words {
    color: var(--faint);
  }

  .name,
  .page {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* A page is a link, button.link in app.css, and keeps a faint
     underline at rest too, since a list of names in the link's ink did
     not say they open, found by Tim on 17 December 2026. */
  .page {
    color: var(--muted);
    text-decoration: underline;
    text-decoration-color: var(--faint);
    text-underline-offset: 3px;
  }

  .page:hover {
    color: var(--text);
    text-decoration-color: currentColor;
  }

  .more {
    flex: none;
    color: var(--faint);
  }

  .start .words,
  .now .words,
  .told .time {
    color: var(--text);
  }

  .start .words {
    font-weight: 500;
  }
</style>
