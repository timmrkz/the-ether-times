<script lang="ts">
  // What research did on a story, at the very foot of its pane, under
  // the note, as Tim chose on the canvas of the work queue, 17 December
  // 2026: one line, closed at first, Research · 2 runs · last 13:34, with
  // no mark before it, since the story's row has the mark. Open, it lists
  // what each run did, the newest first, in the words of lib/research.ts:
  // a run's start with the bigger dot, each page read with a smaller one,
  // filled for a page that found something, hollow for one with nothing
  // new, and red for one that could not be read, the one colour, what
  // it came to that is no page, what the note asks and why the story
  // happened, each found or not, here and nowhere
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
  // down while open, the whole width of the pane.
  //
  // The stories of other days one with this stand in the same line, the later
  // ones on top and the earlier ones under the oldest run, each with its day,
  // and at its foot a plus that says Connect a story under the hand and opens
  // the search over the pane, Connect.svelte, as Tim chose on 27 December 2026.
  // The trash can at the end of a day's row takes that story out of the running
  // story on every day, and its place offers it back. Beside the plus, once the
  // story goes on over three days or more, Take this story out does it to the
  // one that is open: a wrong tie is met on the page of the story that does not
  // belong, where taking out the others would break what is right among them. It is the same on a brief
  // that went out and on an earlier one, so a running story is put right from
  // any of its days. A story with no draft and no research shows none of it.
  import { untrack } from "svelte";
  import { Popover } from "bits-ui";
  import { api, errorText, type Continued, type StoryView } from "../lib/api";
  import { newsShows } from "../lib/removed";
  import { earlier, history, line, shortLink, type Now, type Row, type Running } from "../lib/research";
  import { shows } from "../lib/shows";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";
  import Connect from "./Connect.svelte";
  import Icon from "./Icon.svelte";
  import Removed from "./Removed.svelte";

  let { of, now, scroller }: { of: StoryView; now: Now; scroller: HTMLElement | undefined } = $props();
  const story = $derived(of.id);
  const research = $derived(of.research);

  // Come back to from a story of an earlier brief, the list is open again,
  // see TodayState's left.
  let open = $state(untrack(() => today.returned?.story === story));
  const words = $derived(line(research, now, new Date(), of, of.cards.length > 0));

  // The stories just taken out, each in the place it had for a moment. Its
  // Undo is that of the act, so it goes once another act came after it.
  let gone = $state.raw<{ told: Continued; when: keyof Running; act?: number }[]>([]);
  const same = (a: Continued, b: Continued) => a.brief === b.brief && a.story === b.story;
  const left = $derived(gone.filter((g) => !of[g.when]?.some((t) => same(t, g.told))));
  const withGone = (when: keyof Running) => [...(of[when] ?? []), ...left.filter((g) => g.when === when).map((g) => g.told)].sort((a, b) => b.brief.localeCompare(a.brief));
  // The other days as they stood while the story open was just taken out of them.
  let alone = $state.raw<{ was: Required<Running>; act?: number } | null>(null);
  const apart = $derived(alone && !of.later?.length && !of.earlier?.length ? alone : null);
  const running = $derived(apart?.was ?? { later: withGone("later"), earlier: withGone("earlier") });
  const days = $derived((of.later?.length ?? 0) + (of.earlier?.length ?? 0));
  const rows = $derived(open ? history(research, now.researching ? now.live : undefined, new Date(), running) : []);
  // Where the runs end, since a run adds its rows on top.
  const foot = $derived(rows.length - running.earlier.length);
  const opens = $derived(words.length > 0 && !(now.researching && !now.live && !research?.runs.length && of.cards.length === 0));

  async function takeOut(told: Continued) {
    const when = of.later?.some((t) => same(t, told)) ? "later" : "earlier";
    if (await today.disconnect(story, told.brief, told.story)) gone = [...gone.filter((g) => !same(g.told, told)), { told, when, act: today.now?.last }];
  }
  async function takeThisOut() {
    const was = { later: of.later ?? [], earlier: of.earlier ?? [] };
    if (await today.disconnect(story, today.now?.brief ?? "", story)) alone = { was, act: today.now?.last };
  }
  const ended = (told: Continued) => (gone = gone.filter((g) => !same(g.told, told)));

  let connecting = $state(false);
  $effect(() => shows("search to connect", connecting ? "open" : "closed"));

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

  function visit(link: string, to: Continued | null = null) {
    const told = to ?? earlier(link);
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
        ><span class={["turn", { open }]}><Icon name="chevron" size={12} /></span>{@render said()}</button
      >
    {:else}
      <div class="head">{@render said()}</div>
    {/if}
    {#if open && opens}
      <ol class="history">
        {#each rows as r, i (r.told ? `${r.told.brief}/${r.told.story}` : r.kind === "now" ? "now" : foot - i)}
          {const out = $derived(r.told && left.find((g) => same(g.told, r.told!)))}
          {#if out}
            <li class="row out">
              <Removed drain={newsShows} back={!!out.act && out.act === today.now?.last} onputback={() => today.step("undo")} onend={() => ended(out.told)} />
            </li>
          {:else}
          <li class={[`row ${r.kind}`, { answer: r.answer }]}>
            <span class="gutter">
              {#if r.up}<span class="up"></span>{/if}
              <span class="down"></span>
              {#if r.kind === "told"}<span class="plane"><Icon name="today" size={12} /></span>{:else}<span class={["mark", { dot: r.kind === "now", busy: r.kind === "now" }]}></span>{/if}
            </span>
            {#if r.timed}<span class="time num">{r.time}</span>{/if}
            <span class="words"
              >{#if r.whole}{@render brief(r)}{:else if r.link}<button class="link page" data-log={r.told ? "A story of another day" : "A page research read"} onclick={() => visit(r.link, r.told)}>{r.words}</button
                >{:else}<span class="name">{r.words}</span>{/if}{#if r.more}<span class="more">{` · ${r.more}`}</span>{/if}</span
            >
            {#if r.told && !apart}
              <button class="quiet away" aria-label={`Remove the story of ${r.time}`} data-log="Take a story out of the running story" onclick={() => takeOut(r.told!)}><Icon name="trash" size={14} /></button>
            {/if}
          </li>
          {/if}
        {/each}
        <li class="foot">
          {#if apart}
            <div class="out">
              <Removed what="Taken out" drain={newsShows} back={!!apart.act && apart.act === today.now?.last} onputback={() => today.step("undo")} onend={() => (alone = null)} />
            </div>
          {:else}
          <button class="add" data-log="Connect a story" aria-haspopup="dialog" aria-expanded={connecting} onclick={() => (connecting = true)}
            ><span class="gutter">{#if rows.length > 0}<span class="up"></span>{/if}<span class="plane"><Icon name="plus" size={12} /></span></span><span class="say">Connect a story</span></button
          >
          {#if days > 1}
            <button class="quiet this" data-log="Take this story out of the running story" onclick={takeThisOut}><span>Take this story out</span><Icon name="trash" size={14} /></button>
          {/if}
          {/if}
        </li>
      </ol>
    {/if}
    {#if connecting}<Connect {story} onclose={() => (connecting = false)} />{/if}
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
    >{#each words as w, i (i)}{#if i > 0}<span class="sep">{" · "}</span>{/if}<span class={{ first: i === 0 }}>{w}</span>{/each}</span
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
  }

  /* Words cut with three dots where they are too long for the line. The
     Mac paints a long line a little wider than WebKit measured it, 2 px
     over a question of 400 px, so a box just as wide as its words cut off
     the question mark at their end, as Tim found on 31 December 2026. The
     room behind them is taken back by the margin, so nothing moves. */
  .said,
  .name,
  .page {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    padding-right: 4px;
    margin-right: -4px;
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
  .row,
  .foot {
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

  /* Under the hand the whole row is one, with the trash can at its end over
     what the headline leaves, as in a table. */
  .told:hover::before,
  .told:focus-within::before {
    content: "";
    position: absolute;
    z-index: -1;
    inset: 0 -4px 0 -6px;
    border-radius: var(--radius-s);
    background: var(--ink-3);
  }

  .told {
    isolation: isolate;
  }

  .away {
    flex: none;
    display: none;
    place-items: center;
    width: 24px;
    height: 24px;
    padding: 0;
  }

  .told:hover .away,
  .told:focus-within .away {
    display: grid;
  }

  .away:hover {
    color: var(--err);
  }

  /* One taken out keeps its place, as high as the row it was. */
  .out {
    flex: 1;
    --card-h: 24px;
    --control-h: 20px;
    display: block;
    margin: 0 -4px 0 -6px;
    border-radius: var(--radius-s);
    overflow: hidden;
  }

  /* The plus the line ends at, whose words come under the hand. */
  .add {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 24px;
    padding: 0 8px 0 0;
    border: 0;
    background: none;
    color: var(--muted);
    font-size: var(--size-s);
  }

  .add .plane {
    color: inherit;
  }

  .add .up {
    height: 5px;
  }

  /* At the end of the plus's row, as the trash can of every row stands last. */
  .this {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    margin-left: auto;
    padding: 0 5px;
    font-size: var(--size-s);
    opacity: 0;
  }

  .foot:hover .this,
  .foot:hover .say,
  .this:focus-visible {
    opacity: 1;
  }

  .this:hover {
    color: var(--err);
  }

  .add:hover,
  .add:focus-visible,
  .add[aria-expanded="true"] {
    color: var(--text);
  }

  .say {
    opacity: 0;
  }

  .add:hover .say,
  .add:focus-visible .say,
  .add[aria-expanded="true"] .say {
    opacity: 1;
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
