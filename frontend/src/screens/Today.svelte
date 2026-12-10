<script lang="ts">
  // Today, where the daily work happens: the stories of the day in the
  // brief, undecided and left out, and the one chosen beside them, see
  // the spec's Today and the mockup's Today, which this draws as it is.
  // The bar over the list holds Collect. The reading time, Preview and
  // Publish come with the drafts and the brief.
  //
  // The list shows Today as the Go side tells it, see
  // internal/review/view.go and lib/today.svelte.ts. Every act is a key
  // or a click, saves at once and is undone with Z or Cmd+Z, see the
  // spec's Keys on Today. A story that leaves its group by an act keeps
  // its place there for a moment and says where it went. A story in the
  // brief is dragged to change the order, within its section.
  //
  // What a story says is data-private, so the log names a row by its
  // kind alone, see docs/LOGGING.md.
  import Collect from "../components/Collect.svelte";
  import Empty from "../components/Empty.svelte";
  import Removed from "../components/Removed.svelte";
  import Story from "../components/Story.svelte";
  import { newsShows } from "../lib/removed";
  import { workspaceKey } from "../lib/keys";
  import { dragged, dropBefore, LEAST, meta, MOST, shown, snapShare, STEP, stepTo, todayKey, walked, wentTo, type Group } from "../lib/today";
  import { today } from "../lib/today.svelte";
  import type { StoryRow } from "../lib/api";

  let page = $state<HTMLElement>();
  let pane = $state<ReturnType<typeof Story>>();

  const t = $derived(today.now);
  const empty = $derived(!!t && t.in_brief.length + t.undecided.length + t.left_out.length === 0 && today.gone.length === 0);

  // The rows of the brief, in the order a drag shows them while it lasts.
  let drag = $state<{ id: string; y: number; to: number; moved: boolean; row: HTMLElement } | null>(null);
  const brief = $derived(drag?.moved && t ? dragged(t.in_brief, drag.id, drag.to) : (t?.in_brief ?? []));

  function choose(row: StoryRow) {
    if (justDragged) return;
    today.show(row.id);
  }

  // The keys of Today, when the keyboard is the workspace's, see
  // lib/keys.ts. The space bar held dictates into the story's note.
  let talking = false;
  function key(e: KeyboardEvent) {
    if (talking && e.key === " ") {
      e.preventDefault();
      return;
    }
    // A key in a field is the field's, Escape too, which lets go of it
    // and does not put the story away, see escapeLetsGo.
    const on = e.target as HTMLElement | null;
    if (on?.tagName === "TEXTAREA" || on?.tagName === "INPUT") return;
    if (!workspaceKey(e, page, true)) return;
    if (e.key === " " && today.open && !e.shiftKey) {
      e.preventDefault();
      talking = true;
      pane?.talk(true);
      return;
    }
    const k = todayKey(e);
    if (!k) return;
    const id = today.open;
    switch (k) {
      case "next":
      case "previous": {
        const to = stepTo(walked(t, today.leftOpen), id, k === "next" ? 1 : -1);
        if (to) show(to);
        break;
      }
      case "accept":
      case "reject":
      case "up":
      case "down":
        if (id) void today.act(k, id);
        break;
      case "note":
        if (!id) return;
        pane?.focusNote();
        break;
      case "undo":
      case "redo":
        void today.step(k);
        break;
      case "close":
        if (!id) return;
        today.close();
        break;
    }
    e.preventDefault();
  }
  function keyUp(e: KeyboardEvent) {
    if (e.key !== " " || !talking) return;
    talking = false;
    e.preventDefault();
    pane?.talk(false);
  }

  // A story chosen by a key comes into view, the way a row does in Mail.
  function show(id: string) {
    today.show(id);
    requestAnimationFrame(() => document.getElementById(`story-${id}`)?.scrollIntoView({ block: "nearest" }));
  }

  // A story of the brief dragged up or down: the rows make room for it as
  // the pointer passes them, and it is placed where it is let go of. A
  // press that does not move is a click.
  let justDragged = false;
  function grab(e: PointerEvent, row: StoryRow) {
    if (e.button !== 0) return;
    drag = { id: row.id, y: e.clientY, to: brief.findIndex((r) => r.id === row.id), moved: false, row: e.currentTarget as HTMLElement };
  }
  function dragMove(e: PointerEvent) {
    if (!drag) return;
    if (!drag.moved && Math.abs(e.clientY - drag.y) < 4) return;
    // The row held takes the pointer, so it keeps the drag wherever the
    // pointer goes.
    if (!drag.moved) drag.row.setPointerCapture?.(e.pointerId);
    drag.moved = true;
    // Which row the pointer is over, read from where the rows are now.
    // Only read, never turned into a size, see CLAUDE.md.
    const rows = [...(page?.querySelectorAll<HTMLElement>(".group.brief .row") ?? [])];
    let to = 0;
    for (const [i, r] of rows.entries()) {
      const box = r.getBoundingClientRect();
      if (e.clientY > box.top + box.height / 2) to = i + (r.dataset.id === drag.id ? 0 : 1);
    }
    const from = brief.findIndex((r) => r.id === drag!.id);
    drag.to = to > from ? to - 1 : to;
  }
  function letGo() {
    const d = drag;
    drag = null;
    if (!d?.moved || !t) return;
    justDragged = true;
    requestAnimationFrame(() => (justDragged = false));
    const order = dragged(t.in_brief, d.id, d.to);
    if (order.map((r) => r.id).join() === t.in_brief.map((r) => r.id).join()) return;
    void today.place(d.id, dropBefore(order, d.id));
  }

  // The pane takes a share of the room beside the rail that Tim sets by
  // dragging its edge, in steps of 5 % up to half, kept in the webview
  // like the sidebar, see lib/today.ts.
  const SHARE = "today.share";
  let share = $state(readShare());
  let sizing = $state(false);
  function readShare(): number {
    try {
      const v = Number(localStorage.getItem(SHARE));
      return v > 0 ? snapShare(v) : MOST;
    } catch {
      return MOST;
    }
  }
  function setShare(v: number) {
    share = snapShare(v);
    try {
      localStorage.setItem(SHARE, String(share));
    } catch {
      // A webview without storage keeps the width for this run only.
    }
  }
  function startSizing(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    const edge = e.currentTarget as HTMLElement;
    edge.setPointerCapture(e.pointerId);
    sizing = true;
    const move = (ev: PointerEvent) => {
      const r = page?.getBoundingClientRect();
      if (r) setShare((r.right - ev.clientX) / r.width);
    };
    const end = () => {
      sizing = false;
      edge.removeEventListener("pointermove", move);
      edge.removeEventListener("pointerup", end);
      edge.removeEventListener("pointercancel", end);
    };
    edge.addEventListener("pointermove", move);
    edge.addEventListener("pointerup", end);
    edge.addEventListener("pointercancel", end);
  }
  // The edge answers the keyboard too: the arrows move it a step, Home and
  // End to the ends.
  function edgeKey(e: KeyboardEvent) {
    const to = { ArrowLeft: share + STEP, ArrowRight: share - STEP, Home: MOST, End: LEAST }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    setShare(to);
  }
  const percent = $derived(Math.round(share * 100));

  const heads: [Group, string][] = [
    ["brief", "In the brief"],
    ["undecided", "Undecided"],
  ];
  const rowsOf = (g: Group) => (g === "brief" ? brief : g === "undecided" ? (t?.undecided ?? []) : (t?.left_out ?? []));
</script>

<svelte:window onkeydown={key} onkeyup={keyUp} />

<div class="today" class:sizing class:open={!!today.open} style:--share={share} bind:this={page}>
  <section class="list" aria-label="Stories">
    <div class="bar">
      <span class="grow"></span>
      <Collect />
    </div>
    {#if empty || !t?.brief}
      <Empty head="No stories yet" line="The stories of the day will be here, collected from the sources, judged and ready to accept or leave out." />
    {:else}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="rows" data-private onpointermove={dragMove} onpointerup={letGo} onpointercancel={() => (drag = null)}>
        {#snippet line(row: StoryRow, group: Group)}
          <button
            id="story-{row.id}"
            class="item row"
            class:on={today.open === row.id}
            class:held={drag?.moved && drag.id === row.id}
            data-id={row.id}
            onclick={() => choose(row)}
            onpointerdown={group === "brief" ? (e) => grab(e, row) : undefined}
          >
            <span class="num">{group === "brief" ? row.number || "" : ""}</span>
            <span class="words">
              <span class="headline">{row.headline}</span>
              {#if meta(row)}<span class="meta">{meta(row)}</span>{/if}
            </span>
          </button>
        {/snippet}
        {#snippet rows(group: Group)}
          {#each shown(rowsOf(group), group, today.gone) as s (s.kind === "row" ? s.row.id : `gone-${s.gone.act}-${s.gone.row.id}`)}
            {#if s.kind === "row"}
              {@render line(s.row, group)}
            {:else}
              <div class="gone">
                <Removed
                  plain
                  what={wentTo(s.gone.went)}
                  back={s.gone.act === today.acts}
                  drain={newsShows}
                  onputback={() => today.step("undo")}
                  onend={() => today.forget(s.gone)}
                />
              </div>
            {/if}
          {/each}
        {/snippet}
        {#each heads as [group, name] (group)}
          <div class="group {group}">
            <h3 class="head">{name} <span class="count num">{rowsOf(group).length}</span></h3>
            {@render rows(group)}
          </div>
        {/each}
        <!-- Left out, folded to one row, see the spec's Today. -->
        <div class="group left">
          <button
            class="item fold"
            aria-expanded={today.leftOpen}
            title={today.leftOpen ? "Fold the stories left out" : "Show the stories left out, by the judge's score"}
            onclick={() => (today.leftOpen = !today.leftOpen)}
          >
            <span>Left out <span class="count num">{t.left_out.length}</span></span>
            <span class="chev" aria-hidden="true">›</span>
          </button>
          {#if today.leftOpen}{@render rows("left out")}{/if}
        </div>
      </div>
    {/if}
  </section>

  {#if today.open}
    <section class="pane" aria-label="Story" data-private>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class="edge"
        role="separator"
        aria-orientation="vertical"
        aria-label="Width of the story"
        aria-valuemin={Math.round(LEAST * 100)}
        aria-valuemax={Math.round(MOST * 100)}
        aria-valuenow={percent}
        aria-valuetext="{percent} % of the window"
        tabindex="0"
        title="Drag to make the story wider or narrower, in steps of 5 %. Double-click for half the window"
        onpointerdown={startSizing}
        onkeydown={edgeKey}
        ondblclick={() => setShare(MOST)}
      >
        <span class="grip"></span>
        {#if sizing}<span class="share num">{percent} %</span>{/if}
      </div>
      {#key today.open}
        <Story id={today.open} bind:this={pane} />
      {/key}
    </section>
  {/if}
</div>

<style>
  /* The list and the story beside it, each a column of its own that
     scrolls by itself, as People in Speaker Trail and Mail are laid out. */
  .today {
    position: relative;
    flex: 1;
    display: flex;
    min-height: 0;
    min-width: 0;
  }

  .list {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--ink-2);
  }

  /* The bar over the list, as the mockup draws it: 44 px, a line at its
     foot, its controls on the right. Its controls keep --edge from the
     app's edge on both sides, so they line up with what is under them. */
  .bar {
    flex: none;
    height: 44px;
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--edge);
    box-shadow: inset 0 -1px var(--line);
  }

  .grow {
    flex: 1;
  }

  .rows {
    flex: 1;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
    padding-bottom: var(--edge);
  }

  /* The head of a group, as the mockup draws it: small capitals in grey,
     and the count beside them. */
  .head,
  .fold {
    margin: 0;
    font-size: 11px;
    line-height: 16px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }

  .head {
    padding: 14px var(--edge) 6px;
  }

  .count {
    font-weight: 500;
  }

  /* A story: its number in the brief, the headline in the face of the
     headlines, and under it its section and Update, a line over each.
     How many sources told it is in the pane, not here, as the user
     asked, 10 December 2026. */
  .row {
    display: flex;
    gap: 14px;
    width: 100%;
    height: auto;
    padding: 11px var(--edge);
    border: 0;
    border-radius: 0;
    box-shadow: inset 0 var(--line-w) var(--line);
    background: transparent;
    text-align: left;
    color: var(--text);
    touch-action: none;
  }

  .row:hover {
    background: var(--ink-1);
  }

  .row.on {
    background: var(--ink-3);
  }

  /* The story being dragged, lifted off the list while it moves. */
  .row.held {
    background: var(--ink-3);
    box-shadow:
      inset 0 var(--line-w) var(--line),
      0 4px 16px var(--shade);
    position: relative;
    z-index: 1;
  }

  .row .num {
    flex: none;
    width: 16px;
    padding-top: 2px;
    color: var(--faint);
    font-weight: 500;
    line-height: 19px;
  }

  .words {
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  /* A headline breaks onto as many lines as the list's width needs, and
     keeps --edge from the story beside it like everything else. */
  .headline {
    white-space: normal;
    overflow-wrap: anywhere;
    font-family: var(--serif);
    font-size: var(--size-l);
    font-weight: 700;
    line-height: 21px;
  }

  .meta {
    font-size: var(--size-s);
    line-height: 16px;
    color: var(--faint);
  }

  /* A row gone from its group stands where it was, as tall as a row with
     one line of headline, and says where it went. */
  .gone {
    --card-h: 61px;
    box-shadow: inset 0 var(--line-w) var(--line);
    padding-top: var(--line-w);
  }

  .gone :global(.gone) {
    padding: 0 var(--edge);
  }

  /* Left out, folded to one row with a line over and under it. */
  .fold {
    display: flex;
    justify-content: space-between;
    width: 100%;
    height: auto;
    padding: 12px var(--edge);
    border: 0;
    border-radius: 0;
    box-shadow:
      inset 0 var(--line-w) var(--line),
      inset 0 calc(-1 * var(--line-w)) var(--line);
    background: transparent;
  }

  .chev {
    display: inline-block;
    transition: transform 120ms ease-out;
  }

  .fold[aria-expanded="true"] .chev {
    transform: rotate(90deg);
  }

  @media (prefers-reduced-motion: reduce) {
    .chev {
      transition: none;
    }
  }

  /* The story beside the list takes its share of the room beside the
     rail, rounded down to a whole pixel, see CLAUDE.md. */
  .pane {
    position: relative;
    flex: none;
    width: round(down, calc((100dvw - var(--rail)) * var(--share)), 1px);
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--ink-0);
    box-shadow: inset 1px 0 var(--line);
  }

  /* In a window too narrow for both, the story lies over the list,
     the whole width, and the cross takes it away again. */
  @media (max-width: 760px) {
    .pane {
      position: absolute;
      inset: 0;
      width: auto;
      z-index: 2;
    }

    .edge {
      display: none;
    }
  }

  /* The edge to drag, as the mockup draws it: a grip in the middle of the
     line, and while it is held the share it stands at. */
  .edge {
    position: absolute;
    z-index: 3;
    top: 0;
    bottom: 0;
    left: -3px;
    width: 6px;
    cursor: col-resize;
    touch-action: none;
    --wails-draggable: no-drag;
  }

  .grip {
    position: absolute;
    left: 1px;
    top: 50%;
    width: 4px;
    height: 36px;
    margin-top: -18px;
    border-radius: 2px;
    background: var(--faint);
  }

  .edge:focus-visible .grip,
  .sizing .grip {
    background: var(--text);
  }

  .share {
    position: absolute;
    top: 12px;
    left: 10px;
    padding: 2px 6px;
    border-radius: 5px;
    background: var(--text);
    color: var(--ink-0);
    font-size: 11px;
    font-weight: 500;
    white-space: nowrap;
  }

  .sizing,
  .sizing * {
    cursor: col-resize !important;
    user-select: none;
  }
</style>
