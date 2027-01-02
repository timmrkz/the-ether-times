<script lang="ts">
  // Today, where the daily work happens: the stories of the day, one list
  // at a time under its tab, Brief, Queued and Rejected, and the story
  // chosen beside them. Tim chose this layout, A on the mockup, on 11
  // December 2026: the tabs and the search in the bar with Preview, only
  // the list of the tab chosen shown, and while a search
  // runs each tab counts what it holds of it. With no story open the list
  // stands in the middle of the window, as wide as it is beside a story,
  // and moves to the side when one opens. Collect is in the bar beside
  // Preview, where its stories land, as Tim chose on 16 December 2026,
  // and the app collects only when it is pressed.
  //
  // The list shows Today as the Go side tells it, see
  // internal/review/view.go and lib/today.svelte.ts. Every act is a key,
  // a click or a drag, saves at once and is undone with Cmd+Z, see
  // the spec's Keys on Today. A story in the brief is dragged to change
  // the order, and any story is dragged onto a tab to move it there.
  //
  // What a story says is data-private, so the log names a row by its
  // kind alone, see docs/LOGGING.md.
  import BriefPreview from "../components/BriefPreview.svelte";
  import Collect from "../components/Collect.svelte";
  import DayStep from "../components/DayStep.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Icon from "../components/Icon.svelte";
  import Mark from "../components/Mark.svelte";
  import Kind from "../components/Kind.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Story from "../components/Story.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { collecting } from "../lib/collecting.svelte";
  import { hand } from "../lib/hand";
  import { asking, asleep, typing } from "../lib/keys";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { asked, withOnly } from "../lib/narrow";
  import { escapeClears } from "../lib/pagekey";
  import { keymap } from "../lib/keymap.svelte";
  import { Drag, tabAt, type Hand } from "../lib/drag.svelte";
  import { busyIn, cards, dragged, dropAct, dropBefore, dropped, LEAST, markAct, merges, MOST, inLine, rowOf, searched, snapShare, STEP, stepped, stepTo, tally, TAB_OF, tabOf, TABS, tabWork, takesDone, keyActName, todayKey, typedOver, unsent, walked, workOn, type Group, type TodayKey } from "../lib/today";
  import { preview } from "../lib/preview.svelte";
  import { today } from "../lib/today.svelte";
  import { onePress } from "../lib/press";
  import { lineSaid } from "../lib/researchline";
  import { working as inHand } from "../lib/working.svelte";
  import { keysMean, said } from "../lib/said";
  import { shows } from "../lib/shows";
  import { onMount } from "svelte";
  import type { StoryRow } from "../lib/api";

  let page = $state<HTMLElement>();
  let pane = $state<ReturnType<typeof Story>>();
  today.dictated = () => pane?.talking() ?? false;
  let search = $state<HTMLInputElement>();

  const t = $derived(today.now);
  const empty = $derived(!!t && t.in_brief.length + t.queued.length + t.left_out.length === 0);
  // The rows of every tab that answer the search, looked at once a key
  // for the counts on the tabs and the list shown, see searched.
  const hits = $derived(searched(t, today.query));
  const held = $derived(tally(hits));
  // The kind of story the search asks for, news, data or bookmark, which
  // a click on a row's icon puts there, and none for every kind.
  const kind = $derived(asked(today.query).values.kind);
  keepScroll(
    () => today.query,
    () => page?.querySelector<HTMLElement>(".rows"),
    () => `${t?.brief}/${today.tab}`,
  );
  // Come back to from an earlier brief, the list stands where he left it,
  // once its rows are drawn, see TodayState's returned.
  $effect(() => {
    if (today.returned && today.list) today.list.scrollTop = today.returned.list;
  });
  // What Today shows, for the app's log, see lib/shows.ts.
  $effect(() => shows("brief", t?.brief || "none"));
  $effect(() => shows("tab", today.tab));
  $effect(() => shows("story", today.open ?? "none"));
  $effect(() => shows("way back", today.left.length ? `to story ${today.left.at(-1)!.story} of ${today.left.at(-1)!.brief}` : "none"));
  $effect(() => shows("preview", today.previewing ? "open" : "closed"));
  // The stories the language model works on now, and what each tab shows
  // of that work, see lib/today.ts.
  const busy = $derived(busyIn(collecting.now));
  const work = $derived(tabWork(t, today.redrafting, collecting.now, busy, today.researching));
  // How many stories of each tab are in the line of research, and the
  // minutes until the last of them is ready. The time runs on by itself,
  // so the minutes count down while no news of a research comes.
  // They are the sidebar's minutes too, so both go by its clock.
  onMount(() => inHand.tick(15_000));
  const line = $derived(lineSaid(t, today.line, inHand.usual("research"), today.room, inHand.clock));
  const tabs = $derived(
    TABS.map(([value, label]) => ({
      value,
      label,
      count: held[value],
      busy: work[value],
      running: line[value].count,
      left: line[value].left,
    })),
  );
  // What the tabs say of the line, for the app's log.
  $effect(() => shows("research line", TABS.flatMap(([g, label]) => (line[g].count ? [`${label} ${line[g].count}${line[g].left && `, ${line[g].left}`}`] : [])).join(", ") || "none"));

  // A story dragged: from its tab, where the pointer went, and the tab it
  // is over, if any. In the brief, with no search, the rows make room for
  // it as the pointer passes them.
  // top is where the lifted story stands in the list, read as the pointer
  // moves. into is the story open
  // on the pane when the pointer is anywhere over the pane, which the
  // story held merges into once let go of, as Tim asked on 15 December
  // 2026: the whole pane is the place to throw it, not only its sources.
  type Lifted = { id: string; from: Group; top: number; to: number; over: Group | null; into: string | null };
  const rowDrag = new Drag<Lifted>({ follow: dragMove, drop: letGo });
  const drag = $derived(rowDrag.held);
  // Brief and Queued are sorted by a drag, Tim's ask, 13 December 2026.
  // Rejected is in the order of the judge's score under the stories
  // moved there, as he asked on 14 and 17 December 2026, so a story
  // there is dragged only onto a tab.
  const sorting = $derived(!!drag?.moved && !drag.over && !drag.into && !today.query && drag.from !== "left out" && !today.readOnly);
  // The rows of the tab chosen that answer the search, in the order a
  // drag shows them while it lasts.
  const shown = $derived.by(() => {
    const rows = hits[today.tab];
    return sorting && drag ? dragged(rows, drag.id, drag.to) : rows;
  });
  // The stories the app took out of Queued in this brief, at the foot of
  // Queued under a line that says so, so none is gone without a word, as
  // Tim asked on 1 January 2027 of the five that went at once.
  const gone = $derived(dropped(t, today.tab, today.query));
  $effect(() => shows("dropped from Queued", gone.map((r) => r.id).join(", ") || "none"));
  const dragging = $derived(drag?.moved ? rowOf(t, drag.id) : undefined);
  // The rows on their cards: the brief breaks after the least and the
  // most stories Settings asks for, each break a line with its number,
  // as Tim chose on 16 December 2026. A drag moves the rows past the
  // breaks, which stay where the counts are, see cards in lib/today.ts.
  // A brief that went out keeps no lines: Settings now is not what it
  // went out under, see TestASentBriefKeepsItsCap.
  const laid = $derived(today.tab === "brief" ? cards(shown, !today.query && !today.readOnly && t ? [t.least, t.most] : []) : []);

  // New story, the last row of Brief and of Queued, adds a story of
  // Tim's own to the list shown, as he asked on 13 December 2026, "a
  // little plus or add thingy under every list". Not under Rejected, where nothing is added, not while a
  // search narrows the list, and not on a brief that is only read.
  const canAdd = $derived(!!t?.brief && !today.readOnly && !today.query && (today.tab === "brief" || today.tab === "queued"));
  // The story open, one of Tim's own still called New story with
  // nothing in its note yet, is one being added, so the slot under the
  // list stays out of sight and takes no click until he has written it,
  // as he asked on 17 December 2026. Only the one open: an empty one
  // left behind, done or kept over a restart, is no story being added.
  // Its row takes its name as he types, and until he is done typing it is
  // still being written.
  const adding = $derived(shown.some((row) => row.id === today.open && row.own && (!row.headline || (!row.drafted && today.typedInto(row.id)))));

  // New story shows while the hand has the pointer on it and goes when it
  // leaves, as Tim asked on 14 December 2026. Not :hover: while another
  // app is in front, WebKit on a Mac takes no move of the pointer, so the
  // slot the pointer was on when the app went to the back stays hovered.
  // So it is the hand's last move that says, see lib/hand.ts, and the app
  // going to the back, or a leave of any kind, puts it away.
  let onSlot = $state(false);
  // The story whose mark the hand is on, which shows what a press on it
  // does, by the hand's last move too.
  let onMark = $state<string | null>(null);
  const handMoved = hand();
  // add adds a story of Tim's own under the tab shown, from the slot, C
  // or Cmd+N. Its row takes the slot's place under a pointer that may
  // not move, so no move would put the slot away: the add does.
  function add() {
    onSlot = false;
    void today.add(today.tab);
  }
  function pointerMoved(e: PointerEvent) {
    if (!handMoved(e)) return;
    const on = e.target as Element | null;
    onSlot = !!on?.closest?.(".slot");
    onMark = on?.closest?.(".mark")?.closest<HTMLElement>(".rows .row")?.dataset.id ?? null;
  }

  // What the language model does with a story now, whose row's mark
  // runs while it lasts and says so, see lib/today.ts.
  const working = (row: StoryRow) => workOn(t, row, today.redrafting, collecting.now, busy, today.researching);
  // How far the turn on a story came, for its mark: Research and Write
  // pressed on it say, the work after a collection does not, -1.
  const turnOf = (id: string, doing: string) =>
    doing === "Researching" ? today.researchDone(id) : doing === "Writing" && today.redrafting.includes(id) ? today.draftDone(id) : -1;

  // How wide Collect and Preview are together, which the search grows
  // over while it has the keyboard beside an open story, see .find. It
  // changes only with their words, Collect to Collecting, never with the
  // window, so it is set where it changes, as CLAUDE.md's The layout is
  // the stylesheet's work allows.
  let actsWidth = $state(0);

  // Whether the list is scrolled under the tabs, read from the list as it
  // scrolls. It only puts on the fade under them.
  let under = $state(false);

  // Whether the words of a lifted headline are cut, read once as it
  // comes. Nothing is laid out from it, it only puts on the fade.
  function cut(node: HTMLElement) {
    node.classList.toggle("cut", node.scrollWidth > node.clientWidth);
  }

  // A click on a row opens its story, on its mark starts its research or
  // stops the work on it, as Tim asked on 23 December 2026, and on the icon at its end shows
  // the stories of its kind alone, kind:data in the search, a second click
  // every kind again, as a kind does on Sources and as Tim asked on 22
  // December 2026.
  function choose(e: MouseEvent, row: StoryRow) {
    if (rowDrag.dropped) return;
    if ((e.target as Element | null)?.closest?.(".kind")) {
      today.query = withOnly(today.query, "kind", row.kind);
      return;
    }
    if ((e.target as Element | null)?.closest?.(".mark") && markDoes(row)) {
      // The press sends its row up the list from under a still pointer,
      // so no move would say the hand left the mark: the press does.
      onMark = null;
      // The second click of a double click may land on the mark of the
      // story that took its place, and is none of its own either.
      onePress(() => pressMark(row))(e);
      return;
    }
    today.show(row.id);
  }

  // What a press on the mark of a story does now, see markAct in
  // lib/today.ts, and the press. The story open stays open, so research
  // starts on several in a row from the list.
  const markDoes = (row: StoryRow) =>
    markAct(row, {
      readOnly: today.readOnly,
      running: today.researching.includes(row.id) || today.redrafting.includes(row.id),
      stopping: today.stopping.includes(row.id),
    });
  function pressMark(row: StoryRow) {
    if (markDoes(row) === "stopping") return;
    if (today.redrafting.includes(row.id)) today.askStop(row.id, "draft");
    else today.pressResearch(row.id);
  }

  // The keys of Today, when the keyboard is the workspace's, see
  // lib/keys.ts, on the keys each act has now, see lib/shortcuts.ts.
  //
  // The act a key asks for here, or null for a key that is not Today's
  // now. The app's log asks it too, so its line says the act and the
  // story open, see keysMean in lib/said.ts.
  function meant(e: KeyboardEvent): TodayKey | null {
    // A key held down repeating does nothing more.
    if (e.repeat || e.defaultPrevented || asking() || asleep(page)) return null;
    const k = todayKey(e, keymap.chosen);
    // A key in a field is the field's, Escape too, which lets go of it
    // and does not put the story away, see escapeLetsGo. With Cmd held it
    // types nothing, so Cmd+N adds a story and Cmd+1 to 3 goes to a tab
    // from a field too, as they do in every app on the Mac.
    const on = e.target as HTMLElement | null;
    const field = typing() || on?.tagName === "TEXTAREA" || on?.tagName === "INPUT" || on?.isContentEditable;
    if (field && !(e.metaKey && typedOver(k))) return null;
    // A brief that went out, or an earlier one, is only read: moving
    // through it and to the briefs either side, its search, preview and
    // closing are all its keys do, but for Q and X on a story the newest
    // did not send, see unsent.
    const reads = ["next", "previous", "dayBefore", "dayAfter", "newest", "search", "preview", "close"];
    if (k && today.readOnly && !reads.includes(k) && !tabOf(k) && !(["queue", "reject"].includes(k) && unsent(rowOf(t, today.open)))) return null;
    return k;
  }
  onMount(() =>
    keysMean((e) => {
      const k = meant(e);
      return k && `${keyActName(k)}${today.open ? ` of story ${today.open}` : ""}`;
    }),
  );

  function key(e: KeyboardEvent) {
    // The space bar does nothing on Today, as Tim asked on 23 December
    // 2026, so it does not scroll the page by a screen either. On a
    // button Tab went to it presses that button, as on every Mac.
    if (e.key === " " && !typing() && !(document.activeElement instanceof HTMLButtonElement) && !asleep(page)) {
      e.preventDefault();
      return;
    }
    // Cmd+F puts the keyboard in the search, as it does in every app on
    // the Mac, and so does the slash, below.
    if (e.key === "f" && e.metaKey && !e.shiftKey && !e.altKey && !e.ctrlKey && t?.brief) {
      e.preventDefault();
      search?.focus();
      search?.select();
      return;
    }
    const k = meant(e);
    if (!k) return;
    const id = today.open;
    // The keys that reach into the pane wait for it to show the story
    // open: for the moment its read takes it still shows the one before.
    const inPane = !!id && today.shown === id && !today.previewing;
    switch (k) {
      case "next":
      case "previous": {
        // From the story open, or with none the one closed last.
        const from = id ?? today.last;
        const to = stepTo([...shown, ...gone], from, k === "next" ? 1 : -1, today.stood?.id === from ? today.stood.rows : []);
        if (to) show(to);
        break;
      }
      case "dayBefore":
      case "dayAfter": {
        // H and L step to the brief either side, as the arrows beside the
        // date do, which Tim asked for on 12 December 2026.
        const to = k === "dayBefore" ? t?.prev : t?.next;
        if (!to) return;
        void today.go(to);
        break;
      }
      case "newest":
        // T goes to today's brief, the newest, as Today in the sidebar
        // does, which Tim asked for on 12 December 2026, and to the story
        // left there for an earlier brief, see TodayState's left.
        if (!t?.earlier) return;
        void today.go("");
        break;
      case "done": {
        const row = rowOf(t, id);
        if (!id || !row || today.previewing) return;
        // A story worked on takes no Done, as its button takes none.
        // One put on before is still taken off.
        if (!row.accepted && !takesDone(working(row))) {
          said("Done does nothing while the story is researched or drafted", { level: "info" });
          break;
        }
        void today.act(row.accepted ? "undone" : "accept", id);
        break;
      }
      case "add":
        if (!canAdd) return;
        add();
        break;
      case "tabBrief":
      case "tabQueued":
      case "tabRejected":
        // Cmd and 1, 2 or 3 goes to the tab of that place, as a click on
        // it does. Tim went between them by 213 clicks in nine days.
        if (!t?.brief) return;
        today.tab = TAB_OF[k];
        break;
      case "takeIn":
        // A takes the story into the brief, done only if it was: Done is D's.
        if (id) void today.act("takeIn", id);
        break;
      case "queue":
        // Q queues the story for the next brief, and on a queued story
        // takes the queue back, as the pane's Queue does.
        if (id) void today.act(rowOf(t, id)?.queued ? "reopen" : "queue", id);
        break;
      case "search":
        // The slash puts the keyboard in the search, see findKey.
        if (!t?.brief) return;
        search?.focus();
        search?.select();
        break;
      case "reject":
        // X removes a story of Tim's own, as its pane's Remove does.
        if (id) void today.act(rowOf(t, id)?.own ? "remove" : "reject", id);
        break;
      case "up":
      case "down":
        if (id) void today.act(k, id);
        break;
      case "note":
        if (!inPane) return;
        pane?.focusNote();
        break;
      case "edit":
        if (!inPane) return;
        pane?.edit();
        break;
      case "draft":
        if (!inPane) return;
        pane?.redraft();
        break;
      case "research":
        if (!inPane) return;
        pane?.research();
        break;
      case "link":
        if (!inPane || !pane?.fixLink()) return;
        break;
      case "pickDraft":
        // 2 picks Draft 2, in the pane, which knows the cards and the one
        // typed into.
        if (!inPane || !rowOf(t, id)?.drafted) return;
        pane?.pickAt(Number(e.key));
        break;
      case "preview":
        if (!t?.brief) return;
        today.preview(!today.previewing);
        break;
      case "close":
        // Escape puts away what is open, and only then the search that
        // found it, as Tim asked on 29 December 2026: he looks for a story,
        // opens one that is not it, and wants back to what was found. No
        // story whose note is still being written down is put away: the
        // first Escape ended the dictation, and its words are to be seen
        // landing. On an earlier brief opened from what research did it
        // goes back to the story left. In the preview it takes back a Publish
        // that waits first, as it cancelled the box that asked before.
        if (today.previewing) preview.undo() || today.preview(false);
        else if (pane?.talking()) return;
        else if (today.left.length > 0) void today.back();
        else if (id) today.close();
        else if (today.query) today.query = escapeClears(today.query, search);
        else return;
        break;
    }
    e.preventDefault();
  }
  // The app going to the back leaves nothing under the pointer.
  function toTheBack() {
    onSlot = false;
    onMark = null;
  }

  // A story chosen by a key comes into view, the way a row does in Mail.
  function show(id: string) {
    today.show(id);
    requestAnimationFrame(() => document.getElementById(`story-${id}`)?.scrollIntoView({ block: "nearest" }));
  }

  // A story dragged: in the brief the rows make room for it as the
  // pointer passes them, and it is placed where it is let go of. Over a
  // tab it goes to that list once let go of, as Tim asked, 11 December
  // 2026: Brief takes it in, Queued queues it for the next brief,
  // Rejected rejects it.
  function grab(e: PointerEvent, row: StoryRow) {
    // On a brief that went out, a story it did not send is still dragged
    // between Queued and Rejected, see unsent.
    if (today.readOnly && !unsent(row)) return;
    rowDrag.start(e, { id: row.id, from: gone.includes(row) ? "left out" : today.tab, top: 0, to: shown.findIndex((r) => r.id === row.id), over: null, into: null });
  }
  function dragMove(drag: Lifted & Hand, e: PointerEvent) {
    // Which tab and which row the pointer is over, read from where they
    // are now. Only read, never turned into a size, see CLAUDE.md.
    const at = document.elementFromPoint(e.clientX, e.clientY);
    const tab = tabAt(e.clientX, e.clientY);
    drag.over = tab && dropAct(drag.from, tab) && !(today.readOnly && tab === "brief") ? tab : null;
    // Over the pane of the story open, the story held merges into it. A
    // story of Tim's own has no sources to give or take, and on a brief
    // read only only the stories it did not send merge, see unsent.
    const onto = at?.closest<HTMLElement>("[data-merge]")?.dataset.merge ?? null;
    drag.into = !drag.over && onto && onto !== drag.id && merges(t, rowOf(t, drag.id)) && merges(t, rowOf(t, onto)) ? onto : null;
    if (drag.over || drag.into || today.query) return;
    const stack = page?.querySelector<HTMLElement>(".rows .stack");
    if (stack) drag.top = e.clientY - drag.dy - stack.getBoundingClientRect().top;
    const rows = [...(page?.querySelectorAll<HTMLElement>(".rows .row[data-id]") ?? [])];
    let to = 0;
    for (const [i, r] of rows.entries()) {
      const box = r.getBoundingClientRect();
      if (e.clientY > box.top + box.height / 2) to = i + (r.dataset.id === drag.id ? 0 : 1);
    }
    const from = shown.findIndex((r) => r.id === drag.id);
    drag.to = to > from ? to - 1 : to;
  }
  function letGo(d: Lifted & Hand) {
    if (!t) return;
    if (d.into) {
      void today.merge(d.into, d.id);
      return;
    }
    if (d.over) {
      const act = dropAct(d.from, d.over);
      if (act) void today.act(act, d.id);
      return;
    }
    if (today.query || d.from === "left out" || today.readOnly) return;
    const list = walked(t, d.from);
    const order = dragged(list, d.id, d.to);
    if (order.map((r) => r.id).join() === list.map((r) => r.id).join()) return;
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

<svelte:window onkeydown={key} onpointermove={pointerMoved} onblur={toTheBack} />
<svelte:body onpointerleave={() => (onMark = null)} />

<div class={["today", { sizing, open: !!today.open || today.previewing }]} style:--share={share} bind:this={page}>
  <!-- The icons the rows point at, see Kind.svelte. -->
  <Kind />
  <section class="list" aria-label="Stories">
    <!-- The head of the list, level with the story's head beside it: the
         day of the brief with its arrows and calendar, the search,
         Collect and Preview. Publish is in the head of the preview, see
         BriefPreview.svelte. The tabs stand under it, as Speaker Trail's
         People has them, Tim's example, 11 December 2026. The day came
         down out of the title bar, first in the row, 12 December. -->
    <div class="bar">
      <div class="lane">
        <DayStep />
        <!-- With a story or the email open the list is narrow, so the
             search, while it has the keyboard, grows over Collect and
             Preview to the end of the row, which stay where they are, as
             Tim asked on 14 and again on 16 December 2026. -->
        <div class="find" style:--acts="{actsWidth}px">
          {#if t?.brief}
            <SearchField
              framed
              bind:value={today.query}
              bind:field={search}
              aria-label="Search the stories"
              placeholder="Search the stories, their drafts and sources"
            />
          {:else}
            <span class="grow"></span>
          {/if}
          <div class="acts" bind:offsetWidth={actsWidth}>
            <Collect />
            <button
              class={["preview", { on: today.previewing }]}
              aria-pressed={today.previewing}
              disabled={!t?.brief}
              onclick={() => today.preview(!today.previewing)}>Preview</button
            >
          </div>
        </div>
      </div>
    </div>
    {#if t?.brief}
      <div class={["tabs", { under }]}>
        <div class="lane">
          <Tabs {tabs} value={today.tab} onpick={(v) => (today.tab = v)} over={drag?.over ?? today.taking} of={t.brief} share />
        </div>
      </div>
    {/if}
    <!-- No stories yet only once Today was read and has none: while it is
         read for the first time the list says nothing, issue 572. -->
    {#if !t}
      {#if today.problem}<Failed head="Could not read Today" why={today.problem} again={() => today.load()} report="Today could not be read" />{/if}
    {:else if empty || !t.brief}
      <Empty head="No stories yet" line="The stories of the day will be here, collected from the sources, judged and ready to add or reject." />
    {:else if shown.length === 0 && gone.length === 0 && !canAdd}
      {#if today.query}
        <Empty
          head={kind && !asked(today.query).words ? "No story of that kind here" : "Nothing here says that"}
          line="The tabs say how many stories under each of them do."
        />
      {:else}
        <!-- Brief comes here only on a brief that is read only, since New
             story stands in an empty one that is not, and an earlier brief
             takes no story on any tab, issue 503. -->
        <Empty
          head={today.tab === "brief" ? "No story in the brief" : today.tab === "queued" ? "Nothing queued" : "Nothing rejected"}
          line={today.tab === "brief" || t.earlier ? undefined : "Drag a story onto this tab to move it here."}
        />
      {/if}
    {:else}
      <div class={["rows", { "one-kind": !!kind, sorting: !!drag?.moved }]} bind:this={today.list} data-private onscroll={(e) => {
        under = e.currentTarget.scrollTop > 0;
        onMark = null;
      }}>
        <div class="lane">
          {#snippet story(row: StoryRow, faint = false)}
            {const doing = $derived(working(row))}
            {const place = $derived(doing === "Researching" ? today.placeOf(row.id) : 0)}
            <button
              id="story-{row.id}"
              class={[
                "item row",
                {
                  open: (today.open ?? today.last) === row.id,
                  held: drag?.moved && drag.id === row.id,
                  // Work on it shows as on any other row.
                  faint: faint && !doing,
                },
              ]}
              data-id={row.id}
              data-log="Row"
              data-of="story {row.id}"
              data-kind={row.kind}
              data-drafted={row.drafted}
              onclick={(e) => choose(e, row)}
              onpointerdown={(e) => grab(e, row)}
            >
              <!-- How the story stands, first on the row, as Reminders
                   puts its check, on every tab so every headline starts
                   in one column: Tim chose it, 12 December 2026. -->
              <!-- A story waiting its turn of research shows its place,
                   one at work how far its turn came, and one researched
                   before a dot, as Tim chose on 17 December 2026. -->
              <Mark
                done={row.accepted}
                busy={!!doing && !place && !today.leavesLine(row.id)}
                {place}
                fraction={turnOf(row.id, doing)}
                before={!!row.research_runs}
                presses
                does={onMark === row.id ? markDoes(row) : ""}
                label={place ? inLine(place) : (doing && today.stopping.includes(row.id) ? "Stopping" : doing) || (row.accepted ? "Done" : today.tab === "brief" ? "Not done yet" : "")}
              />
              <span class="words">
                {#if row.headline}
                  <span class="headline">{row.headline}</span>
                {:else}
                  <span class="headline untitled">New story</span>
                {/if}
              </span>
              <Kind kind={row.kind} />
            </button>
          {/snippet}
          <!-- Every row is keyed by the brief too: a story queued into the
               next brief keeps its id, and its mark on another brief is
               another mark, at rest, not the last one running off. -->
          {const over = $derived(shown.length === 0 && gone.length > 0)}
          {#if over}{@render slot()}{/if}
          {#if shown.length > 0 || gone.length > 0}<div class="stack">{#if today.tab === "brief"}{#each laid as e (`${t?.brief}/${e.key}`)}
            {#if "at" in e}
              <!-- A break in the brief at the least or the most stories
                   Settings asks for, the number in the middle of its line. -->
              <div class={["break", { end: e.end }]} role="separator" aria-label="{e.at} stories"><span class="num">{e.at}</span></div>
            {:else}
              <!-- On Brief each row stands on a piece of the app's one
                   card, the pieces joined into one card between two
                   breaks, so a row a drag moves past a break stays the
                   same element. The other lists, long, are one card. -->
              <div class={["card piece", { top: e.top, foot: e.foot }]}>{@render story(e.row)}</div>
            {/if}
          {/each}{:else if shown.length > 0}<div class="card">
            {#each shown as row (`${t?.brief}/${row.id}`)}{@render story(row)}{/each}
          </div>{/if}
          {#if gone.length > 0}
            {const said = $derived(`Dropped after ${t.dropped_after} days`)}
            <div class="break" role="separator" aria-label={said}><span class="num">{said}</span></div>
            <div class="card">
              {#each gone as row (`${t.brief}/${row.id}`)}{@render story(row, true)}{/each}
            </div>
          {/if}
          {#if dragging && !drag?.over && !drag?.into && !today.query}
            <!-- The story held, lifted under the pointer while the rows
                 make room for it. -->
            <div class="card float" style:translate="0 {Math.round(drag?.top ?? 0)}px" aria-hidden="true">
              <div class="item row" data-kind={dragging.kind}>
                <Mark done={dragging.accepted} busy={!!working(dragging)} label="" />
                <span class="words"><span class={["headline", { untitled: !dragging.headline }]}>{dragging.headline || "New story"}</span></span>
                <Kind kind={dragging.kind} />
              </div>
            </div>
          {/if}</div>{/if}
          {#if !over}{@render slot()}{/if}
          {#snippet slot()}{#if canAdd}
            <!-- New story, a slot the size of a row under the card, as a
                 place to drop into: drawn while the pointer is on it, or
                 the keyboard is, and always on a list with nothing in
                 it, as Tim asked on 13 December 2026. -->
            <button
              class={["quiet slot", { alone: shown.length === 0, on: onSlot }]}
              data-log="New story"
              disabled={adding}
              onpointerleave={() => (onSlot = false)}
              onclick={add}
            >
              <svg width="14" height="14" viewBox="0 0 16 16" aria-hidden="true"><path d="M8 3.5v9M3.5 8h9" /></svg>New story
            </button>
          {/if}{/snippet}
        </div>
      </div>
    {/if}
  </section>
  {#if dragging && (drag?.over || drag?.into || today.query)}
    <!-- The story dragged, raised off the list under the pointer, on its
         way to a tab, or to the story open, whose pane then says what
         letting go does. -->
    <div class="ghost" data-private style:translate="{Math.round(drag?.x ?? 0)}px {Math.round(drag?.y ?? 0)}px" aria-hidden="true"
      ><span class="lifted" {@attach cut}>{dragging.headline}</span></div
    >
  {/if}

  {#if today.open || today.previewing}
    <!-- The whole pane of a story is where a row is let go of to merge
         it in: while one is over it, what it shows fades under a dashed
         frame that says Drop to merge, as Tim asked on 15 and 16 December 2026, see
         .drop. On a brief that went
         out, a story it did not send still takes one, see unsent. -->
    <section
      class={["pane", { taking: !!drag?.into }]}
      aria-label={today.previewing ? "Preview" : "Story"}
      data-private
      data-of={today.previewing ? `brief ${t?.brief}` : `story ${today.shown ?? today.open}`}
      data-merge={!today.previewing && today.shown && merges(t, rowOf(t, today.shown)) ? today.shown : undefined}
    >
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
        onpointerdown={startSizing}
        onkeydown={edgeKey}
        ondblclick={() => setShare(MOST)}
      >
        <span class="grip"></span>
        {#if sizing}<span class="share num">{percent} %</span>{/if}
      </div>
      {#if today.previewing}
        <BriefPreview />
      {:else if today.shown}
        <!-- The story shown, which is the story open once what the pane
             shows of it has come, see today.shown. A pane is of one
             story on one brief, which its note is kept on, so another
             brief with the same story makes it again. -->
        {#key `${today.now?.brief ?? ""}/${today.shown}`}
          <Story id={today.shown} bind:this={pane} />
        {/key}
      {/if}
      {#if drag?.into}
        <div class="drop" aria-hidden="true"><span class="say"><Icon name="merge" />Drop to merge</span></div>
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
    /* How the story's pane shares --room, the room beside the rail, with
       the list. Beside the list it takes its --share, as long as the
       list keeps --list-least, the room its head needs: the date with its
       arrows, a search with room for a few words, Collect and Preview.
       With less room than --at, where the list would get narrower than
       that, the pane stops taking room from the list and lies over it,
       as wide as it was there, as Speaker Trail's People does and as Tim
       asked on 19 December 2026. Once the list would show less than
       --list-glimpse beside it, --edge, its margin with no story in it,
       the pane covers the whole room, held to the rail's edge and the
       app's, as one with them, see .pane, as Tim asked the same evening.
       --beside is 1 while it stands beside the list and 0 while it lies
       over it, --cover is 1 while it covers the room. They are worked
       out here once, see @property below, so every part reads the same
       numbers. */
    --room: calc(100dvw - var(--rail));
    --list-least: 40em;
    --list-glimpse: var(--edge);
    --at: calc(var(--list-least) / (1 - var(--share)));
    --beside: max(0, sign(var(--room) - var(--at)));
    --over: min(var(--room), max(var(--room) * var(--share), var(--at) * var(--share)));
    --cover: max(0, sign(var(--list-glimpse) - (var(--room) - var(--over))));
    --pane-w: round(down, var(--over), 1px);
  }

  /* Typed, so each is worked out once on .today, its em from .today's
     size, and passed down as a number and a length rather than as words
     every part works out again from its own size. */
  @property --beside {
    syntax: "<number>";
    inherits: true;
    initial-value: 1;
  }

  @property --cover {
    syntax: "<number>";
    inherits: true;
    initial-value: 0;
  }

  @property --pane-w {
    syntax: "<length>";
    inherits: true;
    initial-value: 0px;
  }

  /* Beside the story the list keeps clear of it. */
  .today.open .list {
    margin-right: calc(var(--pane-w) * var(--beside));
  }

  .list {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--ink-0);
  }

  /* The head of the list, --head-h with no line at its foot, level with
     the story's head beside it. Not --bar-h, which is the title bar's and
     is what macOS gives it, 28 on Tim's Mac: the two heads stood apart. */
  .bar {
    flex: none;
    height: var(--head-h);
  }

  .bar .lane {
    height: 100%;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  /* The search, which takes the room the row leaves, and Collect and
     Preview after it, as wide as their words. While the search has the
     keyboard beside an open story, it grows over them to the end of the
     row: its right margin goes as far below zero as the buttons and the
     gap before them are wide, so the row gives it their room, and it lies
     over them, its frame and its ring growing with it. The buttons never
     move. Hidden under it they take no Tab, and they are back the moment
     the search lets go, uncovered as it narrows. Tim found buttons that
     slid away and back over the search broken, on 16 December 2026. */
  .find {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .find :global(.search) {
    position: relative;
    z-index: 1;
    margin-right: 0;
  }

  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .today.open .find:has(:global(.search:focus-within)) :global(.search) {
    margin-right: calc(-1 * (var(--acts) + var(--gap)));
  }

  .today.open .find:has(:global(.search:focus-within)) .acts {
    visibility: hidden;
  }

  @media (prefers-reduced-motion: no-preference) {
    .find :global(.search) {
      transition: margin-right 180ms cubic-bezier(0.2, 0, 0, 1);
    }

    .today.open .find:has(:global(.search:focus-within)) .acts {
      transition: visibility 0s linear 180ms;
    }
  }

  /* The list, with its head and its tabs, stands in a column of its own,
     the way Speaker Trail's People does. With no story open the column
     is as wide as a list reads well, 1040 px, in the middle of the
     window. Beside a story it is the whole of the room left. */
  .lane {
    box-sizing: border-box;
    width: 100%;
    padding: 0 var(--edge);
    margin-inline: auto;
  }

  .today:not(.open) .lane {
    max-width: calc(1040px + 2 * var(--edge));
  }

  /* The tabs, as wide as the column, each an even share of it. */
  .tabs {
    flex: none;
    padding-top: var(--under-head);
  }

  /* No line under a head. While the list is scrolled under the tabs it
     fades out as it goes under them, as Tim asked on 14 December 2026: a
     line there read as one more thing on screen. The fade is as tall as
     the room over the tabs, --gap from the foot of the buttons, and the
     bar's ground stays whole over its first part, so the tabs stand in
     the middle of the two, as Tim asked on 15 December 2026: a fade of a
     button's padding read as no room at all. It comes and goes eased, as
     the list leaves its top and comes back to it. */
  .tabs {
    position: relative;
    z-index: 1;
  }

  .tabs::after {
    content: "";
    position: absolute;
    top: 100%;
    left: 0;
    right: 0;
    height: var(--gap);
    background: linear-gradient(var(--ink-0) 50%, transparent);
    opacity: 0;
    pointer-events: none;
  }

  .tabs.under::after {
    opacity: 1;
  }

  @media (prefers-reduced-motion: no-preference) {
    .tabs::after {
      transition: opacity 120ms ease-out;
    }
  }

  .tabs .lane {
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
    padding: var(--gap) 0 var(--edge);
  }

  /* A story: whether it is done or being drafted, then the headline in
     the face of the headlines. No grip: the whole row is held to drag it,
     and lifts as it moves, as in Reminders and Mail, Tim chose it, 12
     December 2026. Nothing under the headline, so every row of every
     brief is as high as its headline:
     no number and no section, as Tim asked, 11 December 2026, and no
     Update or Rejected by you either, 12 December. */
  /* The stories stand on the app's one card, .card and .item in app.css,
     the rows of Settings and Report a Problem, as Speaker Trail draws a
     list: its height, its padding and the line between two rows. */
  .row {
    width: 100%;
    height: auto;
    border-inline: 0;
    border-bottom: 0;
    border-radius: 0;
    background: transparent;
    text-align: left;
    color: var(--text);
    touch-action: none;
  }

  .row:first-child {
    border-top: 0;
  }

  /* The app's own grey steps, Tim's pick A, 13 December 2026: under the
     pointer a row takes --lift, a shade darker in light and lighter in
     dark, and the story open the grey of the page chosen in the sidebar,
     --rail-on, as does the story closed last while none is open, so
     the list keeps the place, issue 314. The lines over and under the open row give way to it, so
     its fill never meets a line of another grey, on Brief see .piece
     below. The open row is named
     open, not on: button.on in app.css is a pressed toggle, whose edge
     drew a dark line over the row under the pointer, found by Tim, 13
     December 2026. */
  .row:hover {
    background: var(--lift);
  }

  .row.open {
    background: var(--rail-on);
  }

  .row.open,
  .row.open + .row {
    border-top-color: transparent;
  }

  /* The story being dragged leaves its room in the list, tinted with
     --accent-wash, where it lands when let go of, and the rows make room
     for it as it passes. Tim's pick 3, 13 December 2026. */
  .row.held {
    background: var(--accent-wash);
  }

  .row.held > :global(*) {
    visibility: hidden;
  }

  /* The pieces of card a list's rows stand on, one row each, joined
     into one card between two breaks: the card's edge and corners only
     at its top and foot, and between two rows the line of .card .item +
     .item, here the top edge of the piece under it. A row is then 64 px
     under a line of 1 px, as on one card. The open row's fill meets no
     line: the lines over and under it give way, as before. */
  .piece:not(.top) {
    border-top-left-radius: 0;
    border-top-right-radius: 0;
  }

  .piece:not(.foot) {
    border-bottom: 0;
    border-bottom-left-radius: 0;
    border-bottom-right-radius: 0;
  }

  .piece:not(.top):has(.row.open),
  .piece:has(.row.open) + .piece:not(.top) {
    border-top-color: transparent;
  }

  /* A break between two cards of the brief: a line of the colour of the
     lines between rows, --gap from the card over it and the one under
     it, its number in the middle in the figures of a tab's count. It is
     as high as the number's line, 16 px, and its line stands at 8 px,
     on a whole pixel. */
  .break {
    display: flex;
    gap: var(--gap);
    height: 16px;
    margin-block: var(--gap);
    color: var(--faint);
    font-size: var(--size-s);
    font-weight: 500;
    line-height: 16px;
  }

  /* A break the brief ends on keeps no room of its own under it: New
     story stands --gap below it, as below a card. */
  .break.end {
    margin-bottom: 0;
  }

  .break::before,
  .break::after {
    content: "";
    flex: 1;
    height: var(--line-w);
    margin-top: 8px;
    background: var(--line);
  }

  /* A break that says something keeps its words on one line, and stands at
     the top of a list with nothing over it. */
  .break > span {
    flex: none;
  }

  .stack:first-child > .break:first-child {
    margin-top: 0;
  }

  /* A story dropped is over, so its row stands back, its words and its
     colours, as Tim asked on 1 January 2027, and comes forward under the
     pointer and once it is the one open. */
  .row.faint > :global(*) {
    opacity: 0.38;
  }

  .row.faint > :global(:not(.words)) {
    filter: saturate(0.25);
  }

  .row.faint:hover > :global(*),
  .row.faint.open > :global(*) {
    opacity: 0.75;
  }

  /* The story itself, lifted off the list as a card of one row under
     the pointer: the raised surface of a list or a menu, its corners and
     the float shadow. It keeps to the list's column, 6 px wider than the
     card on either side, its words in line with the rows', and lets the
     pointer through. */
  .stack {
    position: relative;
  }

  .float {
    position: absolute;
    z-index: 2;
    top: 0;
    left: -6px;
    right: -6px;
    border-color: transparent;
    background: var(--raised);
    box-shadow: var(--float);
    opacity: 0.96;
    pointer-events: none;
  }

  .float .row {
    padding-inline: 22px;
  }

  .words {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 3px;
    min-width: 0;
  }

  /* A headline stays on one line, so every row is one height whatever
     it says, and one too long for the list fades out over its last 48 px,
     as Safari ends the title of a tab: Tim chose it, 12 December 2026.
     The fade is the list's, not the headline's, so a short headline is
     untouched and only one that reaches into the last 48 px of the row
     fades there. A 22 px line keeps the words on a whole pixel in the
     row's 36 px. The whole of it is in the story pane. */
  .headline {
    display: block;
    white-space: nowrap;
    overflow: hidden;
    mask-image: linear-gradient(to right, #000 calc(100% - 48px), transparent);
    font-family: var(--serif);
    font-size: var(--size-l);
    font-weight: 700;
    line-height: 22px;
  }

  /* A story of Tim's own with nothing in its note yet is called New
     story, in the muted ink, until he writes. */
  .headline.untitled {
    color: var(--muted);
    font-weight: 400;
  }

  /* New story: a slot as tall as a row and as wide as the card, a
     place to drop a story of one's own into. It keeps its room under the
     card at all times, so nothing moves when it comes. It shows only
     with the hand's pointer on it, .on and never :hover, see onSlot, its
     words in the faded colour of its dashed edge, as Tim asked on 13
     December 2026, and in full ink with the keyboard on it or while
     pressed. On a list with nothing in it, it always shows. */
  .slot {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    box-sizing: border-box;
    width: 100%;
    height: 64px;
    margin-top: var(--gap);
    border: var(--line-w) dashed var(--faint);
    border-radius: var(--radius-m);
    background: transparent;
    color: var(--faint);
    font-weight: 400;
    opacity: 0;
    transition:
      opacity 160ms ease,
      color 120ms ease,
      border-color 120ms ease;
  }

  .slot svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 1.6;
    stroke-linecap: round;
  }

  .slot.on,
  .slot:focus-visible,
  .slot.alone {
    opacity: 1;
  }

  .slot:hover:not(:disabled) {
    background: transparent;
  }

  .slot:focus-visible,
  .slot:active {
    border-color: var(--text);
    color: var(--text);
  }

  /* Out of the way while a story is dragged, and while one is being
     added, see adding. */
  .rows.sorting .slot,
  .slot:disabled {
    opacity: 0;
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
    pointer-events: none;
  }

  /* A lifted headline too long for it fades out at its end as the row's
     does. The layer is as wide as its words, so the fade is put on only
     when the words are cut, read once as the layer comes. */
  .lifted {
    display: block;
    overflow: hidden;
  }

  .lifted:global(.cut) {
    mask-image: linear-gradient(to right, #000 calc(100% - 48px), transparent);
  }

  /* The story stands at the right, --pane-w wide, rounded down to a
     whole pixel, see CLAUDE.md, beside the list or over it, see .today.
     What is in it reads the pane's width, not the window's, to lay
     itself out: its acts and its drafts, see Story and Drafts. Over the
     list it is raised over the list's rows, a row held in a drag too,
     and beside it, under them, as it was. */
  .pane {
    container: pane / inline-size;
    position: absolute;
    z-index: calc(2 - 2 * var(--beside));
    top: 0;
    right: 0;
    bottom: 0;
    width: var(--pane-w);
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--ink-0);
    box-shadow: inset 1px 0 var(--line);
  }

  /* Covering the room, it is held to both of its edges, the rail's and
     the app's, rather than given a width worked out from the window, so
     its left edge cannot fall a pixel off the rail's as the window is
     dragged, and the rail's line is the one line between them, as Tim
     asked on 19 December 2026. */
  @container style(--cover: 1) {
    .pane {
      left: 0;
      width: auto;
      box-shadow: none;
    }
  }

  /* While a row is over the pane, what it shows fades, its acts all the
     way, so the dashed frame 12 px in, over a soft wash, crosses none of
     them, with what letting go does in its middle, as Tim chose on 16
     December 2026. */
  .pane.taking > :global(:not(.drop, .edge)) {
    opacity: var(--dimmed);
  }

  .pane.taking > :global(.head) {
    opacity: 0;
  }

  .drop {
    position: absolute;
    inset: var(--gap);
    display: flex;
    align-items: center;
    justify-content: center;
    border: var(--line-w) dashed var(--muted);
    border-radius: var(--radius-m);
    background: var(--accent-wash);
    pointer-events: none;
  }

  /* The words stand on the pane's own paper, so the faded story under
     them does not run through them. */
  .say {
    height: var(--control-h);
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 var(--control-pad);
    border-radius: calc(var(--control-h) / 2);
    background: var(--ink-0);
    box-shadow: 0 0 0 var(--line-w) var(--line);
    color: var(--text);
    font-size: var(--size-m);
    font-weight: 600;
  }

  /* The edge to drag, as the mockup draws it: a grip in the middle of the
     line, and while it is held the share it stands at. Over the list
     there is no share to drag, so it is gone, from the keyboard too, as
     in Speaker Trail. */
  @container style(--beside: 0) {
    .edge {
      display: none;
    }
  }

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
