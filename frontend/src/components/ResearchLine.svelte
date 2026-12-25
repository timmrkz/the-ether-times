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
  // landing. A thin line joins the dots of one run. The run going
  // shows as it goes: on top the step it is at, with the time it began
  // and the sidebar's pulsing dot, and the closed line says the same
  // step, as Tim asked on 17 December 2026. Each page read is a link,
  // underlined, and opens in the browser, the run going's
  // too. It is a disclosure as Finder's list view has it, its chevron
  // pointing right while closed and down while open, the whole width of
  // the pane. A story never researched shows none of it.
  import { api, errorText, type ResearchLine } from "../lib/api";
  import { history, line, type Now } from "../lib/research";
  import { shows } from "../lib/shows";
  import { toasts } from "../lib/toast.svelte";
  import Icon from "./Icon.svelte";

  let { story, research, now }: { story: string; research: ResearchLine | undefined; now: Now } = $props();

  let open = $state(false);
  const words = $derived(line(research, now));
  const rows = $derived(open ? history(research, now.researching ? now.live : undefined) : []);
  const opens = $derived((research?.runs.length ?? 0) > 0 || !!(now.researching && now.live));

  $effect(() => shows("what research did", open && opens ? "open" : "closed"));

  function visit(link: string) {
    api.openReadPage(story, link).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }
</script>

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
        {#each rows as r, i (i)}
          <li class="row {r.kind}" class:step={r.answer}>
            <span class="gutter">
              {#if r.up}<span class="up"></span>{/if}
              {#if r.down}<span class="down"></span>{/if}
              <span class="mark" class:dot={r.kind === "now"} class:busy={r.kind === "now"}></span>
            </span>
            {#if r.timed}<span class="time num">{r.time}</span>{/if}
            <span class="words"
              >{#if r.answer}<span class="asked">{r.words}</span>{#if r.link}<button class="link page" data-log="A page research read" onclick={() => visit(r.link)}
                    ><span class="answer">{r.answer}</span></button
                  >{:else}<span class="answer">{r.answer}</span>{/if}{:else if r.link}<button class="link page" data-log="A page research read" onclick={() => visit(r.link)}>{r.words}</button>{:else}<span class="name"
                  >{r.words}</span
                >{/if}{#if r.more}<span class="more">{` · ${r.more}`}</span>{/if}</span
            >
          </li>
        {/each}
      </ol>
    {/if}
  </section>
{/if}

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

  /* A step that is no page says what it looked for and under it what it
     found, each line 18 px in a row with 3 px over and under it, so one
     line is as high as a row and its dot and time stay on the first. */
  .step {
    height: auto;
    align-items: flex-start;
    padding-block: 3px;
    line-height: 18px;
  }

  .step .gutter {
    margin-block: -3px;
  }

  .step .words {
    display: block;
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .step .asked,
  .step .page {
    display: block;
  }

  /* A button's words stay on one line, see app.css, and an answer may take
     two. */
  .step .page {
    width: 100%;
    white-space: normal;
    line-height: inherit;
  }

  /* The answer is a sentence of a page, cut after two lines, and a click
     opens the page. */
  .answer {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    text-align: left;
  }

  .step.found .answer {
    color: var(--text);
  }

  .step.nothing .answer {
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
  .now .words {
    color: var(--text);
  }

  .start .words {
    font-weight: 500;
  }
</style>
