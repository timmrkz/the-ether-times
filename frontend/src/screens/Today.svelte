<script lang="ts">
  // Today, where the daily work happens: the stories of the day, one list
  // at a time under its tab, Brief, Undecided and Rejected, and the story
  // chosen beside them. Tim chose this layout, A on the mockup, on 11
  // December 2026: the tabs and the search in the bar with Preview and
  // Publish, only the list of the tab chosen shown, and while a search
  // runs each tab counts what it holds of it. With no story open the list
  // stands in the middle of the window, as wide as it is beside a story,
  // and moves to the side when one opens. Collect is on Sources only: the
  // app collects as it starts, and Tim took it off Today.
  //
  // The list shows Today as the Go side tells it, see
  // internal/review/view.go and lib/today.svelte.ts. Every act is a key,
  // a click or a drag, saves at once and is undone with Z or Cmd+Z, see
  // the spec's Keys on Today. A story in the brief is dragged to change
  // the order, and any story is dragged onto a tab to move it there.
  //
  // What a story says is data-private, so the log names a row by its
  // kind alone, see docs/LOGGING.md.
  import BriefPreview from "../components/BriefPreview.svelte";
  import Empty from "../components/Empty.svelte";
  import Publish from "../components/Publish.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Story from "../components/Story.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { meter } from "../lib/brief";
  import { workspaceKey } from "../lib/keys";
  import { counts, dragged, dropAct, dropBefore, LEAST, meta, MOST, rowOf, snapShare, STEP, stepTo, TABS, todayKey, walked, type Group } from "../lib/today";
  import { today } from "../lib/today.svelte";
  import type { StoryRow } from "../lib/api";

  let page = $state<HTMLElement>();
  let pane = $state<ReturnType<typeof Story>>();
  let search = $state<HTMLInputElement>();

  const t = $derived(today.now);
  const reading = $derived(meter(t?.seconds ?? 0, t?.cap ?? 0));
  const empty = $derived(!!t && t.in_brief.length + t.undecided.length + t.left_out.length === 0);
  const held = $derived(counts(t, today.query));
  const tabs = $derived(
    TABS.map(([value, label]) => ({
      value,
      label,
      count: held[value],
      title: today.query ? `${held[value]} of what you searched for is under ${label}` : undefined,
    })),
  );

  // A story dragged: from its tab, where the pointer went, and the tab it
  // is over, if any. In the brief, with no search, the rows make room for
  // it as the pointer passes them.
  type Drag = { id: string; from: Group; x: number; y: number; to: number; moved: boolean; row: HTMLElement; over: Group | null };
  let drag = $state<Drag | null>(null);
  const sorting = $derived(!!drag?.moved && drag.from === "brief" && !drag.over && !today.query);
  // The rows of the tab chosen that answer the search, in the order a
  // drag shows them while it lasts.
  const shown = $derived.by(() => {
    const rows = walked(t, today.tab, today.query);
    return sorting && drag ? dragged(rows, drag.id, drag.to) : rows;
  });
  const dragging = $derived(drag?.moved ? rowOf(t, drag.id) : undefined);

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
    // Cmd+F puts the keyboard in the search, as it does in every app on
    // the Mac.
    if (e.key === "f" && e.metaKey && !e.shiftKey && !e.altKey && !e.ctrlKey && t?.brief) {
      e.preventDefault();
      search?.focus();
      search?.select();
      return;
    }
    // A key in a field is the field's, Escape too, which lets go of it
    // and does not put the story away, see escapeLetsGo.
    const on = e.target as HTMLElement | null;
    if (on?.tagName === "TEXTAREA" || on?.tagName === "INPUT" || on?.isContentEditable) return;
    if (!workspaceKey(e, page, true)) return;
    if (e.key === " " && today.open && !today.previewing && !e.shiftKey) {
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
        const to = stepTo(shown, id, k === "next" ? 1 : -1);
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
        if (!id || today.previewing) return;
        pane?.focusNote();
        break;
      case "edit":
        if (!id || today.previewing) return;
        pane?.edit();
        break;
      case "redraft":
        if (!id || today.previewing) return;
        pane?.redraft();
        break;
      case "variant":
        if (!id || today.previewing || !rowOf(t, id)?.drafted) return;
        void today.pick(id, "next");
        break;
      case "preview":
        if (!t?.brief) return;
        today.preview(!today.previewing);
        break;
      case "undo":
      case "redo":
        void today.step(k);
        break;
      case "close":
        if (today.previewing) today.preview(false);
        else if (id) today.close();
        else return;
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

  // A story dragged: in the brief the rows make room for it as the
  // pointer passes them, and it is placed where it is let go of. Over a
  // tab it goes to that list once let go of, as Tim asked, 11 December
  // 2026: Brief takes it in, Undecided leaves it to be decided, Rejected
  // rejects it. A press that does not move is a click.
  let justDragged = false;
  function grab(e: PointerEvent, row: StoryRow) {
    if (e.button !== 0) return;
    drag = {
      id: row.id,
      from: today.tab,
      x: e.clientX,
      y: e.clientY,
      to: shown.findIndex((r) => r.id === row.id),
      moved: false,
      row: e.currentTarget as HTMLElement,
      over: null,
    };
  }
  function dragMove(e: PointerEvent) {
    if (!drag) return;
    if (!drag.moved && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < 4) return;
    // The row held takes the pointer, so it keeps the drag wherever the
    // pointer goes.
    if (!drag.moved) drag.row.setPointerCapture?.(e.pointerId);
    drag.moved = true;
    drag.x = e.clientX;
    drag.y = e.clientY;
    // Which tab and which row the pointer is over, read from where they
    // are now. Only read, never turned into a size, see CLAUDE.md.
    const under = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>("[data-tab]");
    const tab = (under?.dataset.tab as Group | undefined) ?? null;
    drag.over = tab && dropAct(drag.from, tab) ? tab : null;
    if (drag.from !== "brief" || drag.over || today.query) return;
    const rows = [...(page?.querySelectorAll<HTMLElement>(".rows .row") ?? [])];
    let to = 0;
    for (const [i, r] of rows.entries()) {
      const box = r.getBoundingClientRect();
      if (e.clientY > box.top + box.height / 2) to = i + (r.dataset.id === drag.id ? 0 : 1);
    }
    const from = shown.findIndex((r) => r.id === drag!.id);
    drag.to = to > from ? to - 1 : to;
  }
  function letGo() {
    const d = drag;
    drag = null;
    if (!d?.moved || !t) return;
    justDragged = true;
    requestAnimationFrame(() => (justDragged = false));
    if (d.over) {
      const act = dropAct(d.from, d.over);
      if (act) void today.act(act, d.id);
      return;
    }
    if (d.from !== "brief" || today.query) return;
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

</script>

<!-- A drag is followed on the window: the row held moves in the list as
     the others make room, which lets go of the pointer it captured, and
     it is let go of over a tab, outside the list. -->
<svelte:window onkeydown={key} onkeyup={keyUp} onpointermove={dragMove} onpointerup={letGo} onpointercancel={() => (drag = null)} />

<div class="today" class:sizing class:open={!!today.open || today.previewing} style:--share={share} bind:this={page}>
  <section class="list" aria-label="Stories">
    <div class="bar">
      <div class="lane">
        {#if t?.brief}
          <span class="tabs">
            <Tabs {tabs} value={today.tab} onpick={(v) => (today.tab = v)} over={drag?.over ?? null} />
          </span>
          <SearchField
            framed
            bind:value={today.query}
            bind:field={search}
            aria-label="Search the stories"
            placeholder="Search"
            title="Narrows the list to the stories that say it, in their headlines, drafts, sources or authors. Each tab counts what it holds of it. Cmd+F does the same"
          />
          <span class="meter num" class:over={reading.over} title="The reading time of the brief. The most it may take is in Settings"
            ><span class="words">{reading.words}</span><span class="track" aria-hidden="true"><span class="fill" style:--fill={reading.fill}></span></span
            ></span
          >
        {:else}
          <span class="grow"></span>
        {/if}
        <button
          class:on={today.previewing}
          aria-pressed={today.previewing}
          disabled={!t?.brief}
          title={today.previewing ? "Close the preview of the email. P does the same" : "Show the email as it goes out, with its checks. P does the same"}
          onclick={() => today.preview(!today.previewing)}>Preview</button
        >
        <Publish />
      </div>
    </div>
    {#if t?.went && !t.brief}
      <Empty
        head={t.step === "scheduled" ? "The brief is scheduled" : "The brief went out"}
        line="It is on the Briefs page with its link. The stories of the next brief will be here after the next collection."
      />
    {:else if empty || !t?.brief}
      <Empty head="No stories yet" line="The stories of the day will be here, collected from the sources, judged and ready to add or reject." />
    {:else if shown.length === 0}
      {#if today.query}
        <Empty head="Nothing here says that" line="The tabs say how many stories under each of them do." />
      {:else}
        <Empty
          head={today.tab === "brief" ? "No story in the brief yet" : today.tab === "undecided" ? "Nothing undecided" : "Nothing rejected"}
          line={today.tab === "brief" ? "Drag a story onto Brief, or press Done on it." : "Drag a story onto this tab to move it here."}
        />
      {/if}
    {:else}
      <div class="rows" data-private>
        <div class="lane">
          {#each shown as row (row.id)}
            <button
              id="story-{row.id}"
              class="item row"
              class:on={today.open === row.id}
              class:held={drag?.moved && drag.id === row.id}
              data-id={row.id}
              data-drafted={row.drafted}
              onclick={() => choose(row)}
              onpointerdown={(e) => grab(e, row)}
            >
              <span class="handle" aria-hidden="true">
                <svg width="10" height="16" viewBox="0 0 10 16"
                  ><circle cx="3" cy="4" r="1.2" /><circle cx="7" cy="4" r="1.2" /><circle cx="3" cy="8" r="1.2" /><circle cx="7" cy="8" r="1.2" /><circle
                    cx="3"
                    cy="12"
                    r="1.2"
                  /><circle cx="7" cy="12" r="1.2" /></svg
                >
              </span>
              <span class="words">
                <span class="headline">{row.headline}</span>
                {#if meta(row)}<span class="meta">{meta(row)}</span>{/if}
              </span>
              {#if today.tab === "brief"}
                <!-- Done, a solid check: Tim decided it. A dashed ring: the
                     editors put it in and Tim has not decided yet. -->
                <span class="mark" class:done={row.accepted} title={row.accepted ? "Done" : "In by the editors' votes, not done yet"}>
                  <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true">
                    {#if row.accepted}
                      <circle cx="9" cy="9" r="8" class="disc" /><path d="M5.2 9.3l2.4 2.4 5-5.2" class="tick" />
                    {:else}
                      <circle cx="9" cy="9" r="7.5" class="ring" />
                    {/if}
                  </svg>
                </span>
              {/if}
            </button>
          {/each}
        </div>
      </div>
    {/if}
  </section>
  {#if dragging && (drag?.from !== "brief" || drag?.over || today.query)}
    <!-- The story dragged, raised off the list under the pointer, on its
         way to a tab. -->
    <div class="ghost" data-private style:translate="{Math.round(drag?.x ?? 0)}px {Math.round(drag?.y ?? 0)}px" aria-hidden="true">{dragging.headline}</div>
  {/if}

  {#if today.open || today.previewing}
    <section class="pane" aria-label={today.previewing ? "Preview" : "Story"} data-private>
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
      {#if today.previewing}
        <BriefPreview />
      {:else if today.open}
        {#key today.open}
          <Story id={today.open} bind:this={pane} />
        {/key}
      {/if}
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
     foot, the tabs and the search on the left, the meter, Preview and
     Publish on the right. Its controls keep --edge from the list's edge
     on both sides, so they line up with the rows under them. */
  .bar {
    flex: none;
    height: var(--bar-h);
    box-shadow: inset 0 -1px var(--line);
    container-type: inline-size;
  }

  .bar .lane {
    height: 100%;
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--edge);
  }

  /* The list, or the bar over it, as wide as it is beside an open story,
     in the middle of the room while none is open, as Tim asked on the
     mockup, 11 December 2026. Beside a story it is the whole column. */
  .lane {
    box-sizing: border-box;
    width: 100%;
    margin-inline: auto;
  }

  .today:not(.open) .lane {
    width: round(down, calc((100dvw - var(--rail)) * (1 - var(--share))), 1px);
  }

  .tabs {
    flex: none;
    display: flex;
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

  /* A story: a grip to drag it by, the headline in the face of the
     headlines, and under it Update or Rejected by you, a line over each,
     and in the brief whether it is done. No number and no section, as
     Tim asked, 11 December 2026. */
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: var(--card-h);
    height: auto;
    padding: 8px var(--edge) 8px 12px;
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

  .handle {
    flex: none;
    display: flex;
    width: 12px;
    justify-content: center;
    fill: var(--faint);
    cursor: grab;
  }

  .words {
    flex: 1;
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

  /* Done or not, on the right of a row of the brief, as the mockup draws
     it: a solid disc with a tick, or a dashed ring. */
  .mark {
    flex: none;
    display: flex;
    width: 18px;
  }

  .disc {
    fill: var(--text);
  }

  .tick {
    fill: none;
    stroke: var(--ink-0);
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .ring {
    fill: none;
    stroke: var(--faint);
    stroke-width: 1.3;
    stroke-dasharray: 2.4 2;
  }

  /* The story on its way to a tab: its headline on a raised layer under
     the pointer, which it lets through. */
  .ghost {
    position: fixed;
    z-index: 10;
    left: 12px;
    top: 12px;
    max-width: 320px;
    padding: 8px 12px;
    border-radius: var(--radius-m);
    background: var(--raised);
    box-shadow: var(--float);
    font-family: var(--serif);
    font-size: var(--size-m);
    font-weight: 700;
    line-height: 18px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    pointer-events: none;
  }

  /* The reading time of the brief against its cap, and under it a short
     bar that fills to it, as the mockup's meter draws it. Past the cap
     its words turn to the colour of a warning. */
  .meter {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--size-s);
    font-weight: 500;
    color: var(--muted);
    white-space: nowrap;
  }

  .meter.over {
    color: var(--err);
  }

  /* In a narrow bar the meter keeps its bar and leaves its words to its
     title, so the search keeps room to type in. */
  @container (max-width: 720px) {
    .meter .words {
      display: none;
    }
  }

  .track {
    display: flex;
    width: 56px;
    height: 2px;
    background: var(--line);
  }

  .fill {
    width: round(calc(var(--fill) * 56px), 1px);
    background: var(--text);
  }

  .over .fill {
    background: var(--err);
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

    .today:not(.open) .lane {
      width: 100%;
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
