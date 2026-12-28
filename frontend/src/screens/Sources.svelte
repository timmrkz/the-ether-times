<script lang="ts">
  // Sources, where the news is read from, see the spec's Sources and the
  // mockup's sources page, which this draws as it is: a bar with All,
  // Suggested and Failing, and the field that searches or adds, then the
  // cost and the health on top and a row for every source. The mockup's
  // Sync is Collect, the one collection there is, which is on Today since
  // Tim chose so on 16 December 2026. How the last collection went stays
  // here, under the bar, with the sources that failed.
  //
  // Typing narrows the rows, and Enter adds what was typed: a link, to an
  // account, a channel, a feed or a site, a list of them pasted at once,
  // or search: and words for the Exa scout. A source is a link, never an @account, as Tim asked on 17
  // December 2026.
  // Words alone only narrow the rows, since a search costs money each
  // time it runs. What cannot be added says why at the field. Why a
  // source failed is behind the info mark in its health, which shows
  // while the pointer is on its row. A source's name is typed over where
  // it stands, as Tim asked on 24 December 2026, and a click on it with
  // Cmd opens its page, see Typed.svelte. A row's trash can, always last,
  // removes the source, and the row says so in its place with Put it
  // back. A click on a source's kind or its health shows the sources that
  // say it alone, kind:forum or health:paused in the search, the way Finder
  // searches by kind, both at once too, and a second click shows every one
  // again, see ValuePill.svelte.
  //
  // The table, its sort, its columns' widths and a row's Undo, is the
  // app's one, Table.svelte.
  //
  // A source lives by its yield, see the spec's Finding new sources: the
  // app suggests sources it found, listed under Suggested with why, and a
  // row's check takes one in, on probation, while its trash can removes it
  // for good. The same two stand on one the app suggests removing for its
  // cost: the check keeps it for the 20 briefs of a probation, and the
  // trash can removes it. Every other act is a mark too: Pause and
  // Resume, the marks of a player, stop and start a source, and Bring
  // back, an arrow turning back, reads a retired one again. Add, Bring
  // back and Keep move a row out of where it was, so it says so in
  // its place with Undo, as a removed row does.
  import { onDestroy } from "svelte";

  import Collect from "../components/Collect.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import AddField from "../components/AddField.svelte";
  import Info from "../components/Info.svelte";
  import { api, errorText, type AddedSources, type SourceRow, type SourcesPage } from "../lib/api";
  import { asking } from "../lib/asking";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { findShows } from "../lib/finding";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { asked, widened } from "../lib/narrow";
  import { pageKey } from "../lib/pagekey";
  import { actSaid, buttonRoom, wires, columnsOf, numbersSaid, placesSaid, counts, dollars, lastCollected, lifeAct, agoSaid, healthOf, foundSaid, inView, readsWhen, standing, stats, type LifeAct, type Tab } from "../lib/sources";
  import { sourcesShow } from "../lib/sources.svelte";
  import { shows } from "../lib/shows";
  import { Sorting } from "../lib/sorting.svelte";
  import { withGone, type Gone } from "../lib/table";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import Typed from "../components/Typed.svelte";
  import ValuePill from "../components/ValuePill.svelte";
  import { toasts } from "../lib/toast.svelte";

  let page = $state<SourcesPage | null>(null);
  // Why the list could not be read, said in its place while there is none.
  let problem = $state("");
  let now = $state(new Date());
  let typed = $state("");
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  keepScroll(
    () => typed,
    () => here?.querySelector<HTMLElement>(".body"),
    () => sourcesShow.tab,
  );

  // The slash and Escape, see lib/pagekey.ts.
  function key(e: KeyboardEvent) {
    typed = pageKey(e, { here, field: search, typed });
  }
  // Sources removed, added or brought back, still offering themselves
  // back, each where it was. act is the act on its life, none for a
  // removal.
  let gone = $state<(Gone<SourceRow> & { act?: LifeAct; tab: Tab })[]>([]);

  // The page, asked for once at a time, see asking. An act on a row goes
  // through asks.act, so no page read before it is drawn over it, and
  // Undo waits for the page that holds the row before the row stops
  // showing Removed.
  const asks = asking(
    api.sources,
    (p) => {
      page = p;
      now = new Date();
    },
    (e) => (problem = errorText(e)),
  );
  onDestroy(asks.leave);

  // Read again as a collection reads each source and as it ends, so the
  // rows say what happened while it happens, and as Find sources ends,
  // since it writes what it found only then, see readsWhen.
  const reads = $derived(readsWhen(collecting.now, finding.now));
  $effect(() => {
    void reads;
    asks.soon();
  });

  const sorting = new Sorting("sources", { key: "name", down: false });
  // Suggested shows who found a suggestion, why, and what it said last,
  // the other tabs how each source is read, see columnsOf.
  const columns = $derived(columnsOf(sourcesShow.tab));
  const suggesting = $derived(sourcesShow.tab === "suggested");
  $effect(() => shows("sources tab", sourcesShow.tab));

  const keyOf = (r: SourceRow) => r.id;
  const placeOf = (r: SourceRow) => page?.sources.findIndex((s) => s.id === r.id) ?? 0;
  const rows = $derived(withGone(page?.sources ?? [], gone, keyOf));
  // What a row that went says in its place, and its way back.
  function left(r: SourceRow) {
    const g = gone.find((g) => g.row.id === r.id);
    if (!g) return undefined;
    const end = () => (gone = gone.filter((g) => g.row.id !== r.id));
    if (!g.act) return { undo: () => putBack(r.id), end };
    return { what: actSaid(g.act, page?.probation ?? 0), plain: true, undo: () => undoLife(r.id), end };
  }
  const tabs = $derived(page ? counts(page) : { sources: 0, suggested: 0, failing: 0, wires: 0, retired: 0 });
  // The room of the buttons of every source on the page, see buttonRoom.
  const offers = $derived(buttonRoom(page?.sources ?? [], suggesting));
  // A removed row stays in whatever tab and search it was removed from.
  // The address of the source what is typed names, as Go writes it, so a
  // link pasted from twitter.com or with a share's ?s= finds its account,
  // see SourceAddress in sources.go. An answer for text no longer typed
  // is dropped.
  let named = $state({ text: "", address: "" });
  $effect(() => {
    const text = typed.trim();
    if (!text) return;
    api
      .sourceAddress(text)
      .then((address) => {
        if (typed.trim() === text) named = { text, address };
      })
      .catch(() => {});
  });
  const typedAddress = $derived(named.text === typed.trim() ? named.address : "");
  // The row being typed in stays in its tab, whatever its name says by then.
  let typing = $state<[number, Tab] | null>(null);
  const visible = $derived(inView(rows, sourcesShow.tab, typed, new Map([...(typing ? [typing] : []), ...gone.map((g): [number, Tab] => [g.row.id, g.tab])]), typedAddress));

  // What is added on Wires is a wire, and its row shows there, as Tim
  // asked on 21 December 2026. On any other tab it is a source. Undo after
  // a paste removes what it added, see AddField.svelte.
  const add = (text: string) => {
    const wire = sourcesShow.tab === "wires";
    return api.addSources(text, wire).then((r) => ({ ...r, wire }));
  };
  function added(r: AddedSources & { wire: boolean }) {
    if (r.added) sourcesShow.tab = r.wire ? "wires" : "sources";
    asks.now();
  }
  function undoAdded(r: AddedSources) {
    asks.act(Promise.all(r.ids.map((id) => api.removeSource(id)))).catch(failed);
  }

  // The page is read again once Go has answered, so the row is gone from
  // it by the time the row stops offering itself back. It was not, and
  // the row came back from the page read before, to be removed a second
  // time, which Go refused, as Tim found on 11 December 2026.
  function remove(row: SourceRow) {
    gone = [...gone, { row, at: placeOf(row), tab: sourcesShow.tab }];
    asks.act(api.removeSource(row.id)).catch((e) => {
      gone = gone.filter((g) => g.row.id !== row.id);
      failed(e);
    });
  }

  // Why an act on a row failed is a toast, whole, with Report: the words
  // are about the row, not about what was typed, so they stay out of the
  // search field, where they were cut short (#33). Only Add says why at
  // the field.
  function failed(e: unknown) {
    toasts.say("sources", errorText(e), { report: true });
  }

  // An act on a source's life. Add, Bring back and Wire leave the row
  // saying so in its place with Undo. Pause and Resume, each the other's undo, turn
  // the row's button over in the frame of the click, and while the search
  // asks for a health, which the row then no longer says, they leave the
  // row saying so too, so none goes from under the pointer.
  function live(r: SourceRow, act: LifeAct) {
    const leaves = !(act === "pause" || act === "resume") || !!asked(typed).values.health;
    if (leaves) {
      gone = [...gone, { row: r, at: placeOf(r), act, tab: sourcesShow.tab }];
      const save = { accept: api.acceptSource, "bring back": api.bringBackSource, keep: api.keepSource, wire: api.wireSource, pause: api.pauseSource, resume: api.resumeSource }[act];
      asks.act(save(r.id)).catch((e) => {
        gone = gone.filter((g) => g.row.id !== r.id);
        failed(e);
      });
      return;
    }
    const was = { state: r.state, life: r.life };
    r.state = act === "pause" ? "paused" : "active";
    r.life = act === "pause" ? "Paused" : "";
    asks.act(act === "pause" ? api.pauseSource(r.id) : api.resumeSource(r.id)).catch((e) => {
      r.state = was.state;
      r.life = was.life;
      failed(e);
    });
  }

  function undoLife(id: number) {
    asks
      .act(api.undoSource(id))
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  function putBack(id: number) {
    asks
      .act(api.putBackSource(id))
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  // The name typed over a source's, which ends once the page says it.
  // None names it by its link again.
  function rename(r: SourceRow, words: string) {
    return asks.act(api.nameSource(r.id, words));
  }

  // A source's name, clicked with Cmd, opens its page on the web in the
  // browser: the account, the channel, the site. What went
  // wrong has no place of its own, so a toast.
  function openSource(r: SourceRow) {
    api.openSource(r.id).catch(failed);
  }

  function openNewest(r: SourceRow) {
    api.openNewest(r.id).catch(failed);
  }

  // The site whose map is open under its row, one at a time: its places,
  // what its walk could not read, which the row's Places offers on its
  // own while there is any, so Tim sees what the readers miss, and the
  // parts of the site no reader reads.
  let mapped = $state<number | null>(null);

  const lifeIcon = { accept: "check", keep: "check", pause: "pause", resume: "play", "bring back": "back", wire: "wire" } as const;

  // Another tab keeps the words typed and the kind asked for, which every
  // tab has, but not the health: what is paused is on Sources alone.
  function show(t: Tab) {
    sourcesShow.tab = t;
    typed = widened(typed, ["kind"]);
  }
  const names: [Tab, string][] = [
    ["sources", "Sources"],
    ["suggested", "Suggested"],
    ["failing", "Failing"],
    ["wires", "Wires"],
    ["retired", "Retired"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Sources" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: page ? tabs[value] : undefined }))} value={sourcesShow.tab} onpick={show} />
    </span>
    <!-- The search and Find sources stay together, beside the tabs while
         the search has room for its words and on a row of their own under
         them on a narrower window, as Tim chose on 19 December 2026. -->
    <span class="tools">
      <AddField
        bind:typed
        bind:field={search}
        label="Search sources"
        placeholder={sourcesShow.tab === "wires" ? "Search, or add links as wires" : "Search, or add links or search: words"}
        one="this source is there already"
        many="these sources are there already"
        {add}
        {added}
        undo={undoAdded}
      />
      <!-- Find sources is on every tab, as Tim asked on 16 December 2026,
           once Collect had gone to Today. What it finds lands on
           Suggested. -->
      <Find />
    </span>
  </div>

  <!-- How the run in the bar goes or how it ended, under its button, so
       the bar keeps its room for the field. -->
  <!-- Under it, how Find sources goes or went on Suggested, where what
       it finds lands, and while it runs on any tab. Elsewhere how the
       last collection went, beside the sources it read. -->
  <p class="run-line">{#if suggesting || findShows(finding.now)}<Find line />{:else}<Collect line />{/if}</p>
  {#if !page}
    {#if problem}<Failed head="Could not read the sources" why={problem} again={asks.now} report="The sources could not be read" />{/if}
  {:else if page.sources.length === 0 && gone.length === 0}
    <Empty head="No sources yet" line="Paste a link, or search: and words, into the field above, and press Enter." />
  {:else}
    <div class="body">
      <div class="stats">
        {#each stats(page) as s (s.label)}
          <div class="stat">
            <div class="label muted">{s.label}</div>
            <div class="value num">{s.value}</div>
            <div class="sub muted">{s.sub}</div>
          </div>
        {/each}
      </div>
      <Table {columns} rows={visible} {keyOf} of={(r) => `source ${r.id}`} {sorting} start={sourcesShow.tab === "retired" ? "moved" : "name"} {left} tall={suggesting} says={suggesting ? "" : numbersSaid} asks={(r) => !suggesting && !!standing(r).more} ontyping={(k) => (typing = k === null ? null : [Number(k), sourcesShow.tab])}>
        {#snippet room()}
          {#if offers.places}<button class="word" tabindex="-1">Places</button>{/if}
          {#if offers.life}<button class="quiet bin" tabindex="-1"><Icon name="pause" /></button>{/if}
          {#if offers.wire}<button class="quiet bin" tabindex="-1"><Icon name="wire" /></button>{/if}
          <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
        {/snippet}
        {#snippet cells(r, wrong)}
          {@const stands = standing(r)}
          <td class="name">
            <Typed value={r.name} field="Name" label="Name of {r.name}" save={(words) => rename(r, words)} open={r.page ? () => openSource(r) : undefined} {wrong} />
            {#if suggesting}<span class="line muted">{foundSaid(r)}</span>{/if}
          </td>
          {#if suggesting}
            <!-- Why it is suggested, said whole over two lines, and
                 the post it last wrote, which opens to be read. -->
            <td class="why"><span class="lines">{r.costly ? "Suggested to remove. " : ""}{r.life}</span></td>
            <td class="newest" data-private>
              {#if r.newest}
                <span class="line"
                  >{#if r.newest.url}<button class="link" data-log="Newest post" onclick={() => openNewest(r)}>{r.newest.title || "Untitled"}</button
                    >{:else}{r.newest.title || "Untitled"}{/if}</span
                >
                <span class="line muted num">{agoSaid(r.newest.at, now)}</span>
              {:else}<span class="muted">—</span>{/if}
            </td>
          {:else if sourcesShow.tab === "retired"}
            <!-- Why it retired, said whole, and when, with Bring
                 back at the row's end. -->
            <td class="why"><span class="lines">{r.life}</span></td>
            <td class="muted num">{r.moved ? agoSaid(r.moved, now) : "—"}</td>
          {:else}
            <td class="muted"><ValuePill of="kind" value={r.kind} bind:typed /></td>
            <!-- Where the source is in its life and why it failed,
                 behind an info mark that shows while the pointer
                 is on the row, never on hover of the words, see
                 No hover text in CLAUDE.md. -->
            <td class="health {stands.tone}"
              ><span class="says"
                ><ValuePill of="health" value={healthOf(r)} bind:typed
                  ><span class="stands"><span class="dot {stands.tone || 'ok'}"></span><span class="words">{stands.words}</span></span></ValuePill
                >{#if stands.more}<span class="ask"
                    ><Info label="About {r.name}" side="left">{stands.more}.</Info></span
                  >{/if}</span
              ></td
            >
            <td class="muted num">{lastCollected(r.checked, now)}</td>
            <td class="n num">{r.items}</td>
            <td class="n num">{r.in_briefs}</td>
            <td class="n num" class:faint={r.cost < 0}>{dollars(r.cost)}</td>
          {/if}
        {/snippet}
        {#snippet acts(r)}
          {@const life = lifeAct(r, suggesting)}
          {#if r.places}
            <button
              class="word"
              class:on={mapped === r.id}
              aria-expanded={mapped === r.id}
              onclick={() => (mapped = mapped === r.id ? null : r.id)}>Places</button
            >
          {/if}
          {#if life && r.state !== "wire"}
            <!-- Pause and Resume are the marks of a player, as
                 Tim asked on 14 December 2026, and since he asked on
                 the 24th for the same buttons in every table, every
                 act is a mark, with its word for the keyboard and
                 VoiceOver. -->
            <button class="quiet bin" data-log={life.label} aria-label="{life.label} {r.name}" onclick={() => live(r, life.act)}><Icon name={lifeIcon[life.act]} /></button>
          {:else if life}
            <!-- A wire is a source again by the other half of
                 Wire, the link crossed out, shown while the
                 pointer is on the row as Pause is. -->
            <button class="quiet bin" data-log="Make a source again" aria-label="Make {r.name} a source again" onclick={() => live(r, life.act)}><Icon name="unwire" /></button>
          {/if}
          {#if wires(r, suggesting)}
            <!-- Follow its links as a wire's, the hand's way to
                 what the app does with a source of weak stories. -->
            <button class="quiet bin" data-log="Make a wire" aria-label="Make {r.name} a wire" onclick={() => live(r, "wire")}><Icon name="wire" /></button>
          {/if}
          <button class="quiet danger bin" data-log="Remove" aria-label="Remove {r.name}" onclick={() => remove(r)}><Icon name="trash" /></button>
        {/snippet}
        {#snippet under(r)}
          {#if mapped === r.id && r.places}
            <tr class="under mapped">
              <td colspan={columns.length + 1}>
                <p>{placesSaid(r.places)}</p>
                {#if r.places.failed.length > 0}
                  <p class="head">Could not be read on the last visit</p>
                  <ul>
                    {#each r.places.failed as f (f.name)}
                      <li><span class="selectable">{f.name}</span> <span class="muted selectable">{f.why}</span></li>
                    {/each}
                  </ul>
                {/if}
                {#if r.places.unread.length > 0}
                  <p class="head">On the site, but the app cannot read these yet</p>
                  <ul>
                    {#each r.places.unread as u (u)}
                      <li class="selectable">{u}</li>
                    {/each}
                  </ul>
                {/if}
              </td>
            </tr>
          {/if}
        {/snippet}
      </Table>
    </div>
  {/if}
</section>

<style>

  /* As many numbers to a row as fit at 12em each, and a card left alone
     on its row takes the row, so a narrow window stacks them rather than
     breaking a number over lines. */
  .stats {
    display: flex;
    flex-wrap: wrap;
    gap: var(--gap);
  }

  .stat {
    flex: 1 1 12em;
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
  }

  .label,
  .sub {
    font-size: var(--size-s);
    line-height: 16px;
  }

  .value {
    font-size: var(--size-xl);
    font-weight: 600;
    line-height: 29px;
  }


  .why {
    white-space: normal;
  }

  .why .lines {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }

  /* The dot, the words and the info mark in a line, where only the words
     end in an ellipsis, so the mark that says the rest stays in reach
     in a narrow column. */
  .health .says,
  .health .stands {
    display: flex;
    align-items: center;
    height: 20px;
  }

  .health .words {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .health .dot {
    flex: none;
    margin-right: 8px;
    width: 7px;
    height: 7px;
  }

  /* The info mark after the words, which keeps its room whether it shows
     or not, so a row the pointer reaches moves nothing. It stands past the
     pill round the words, which reaches 8 px beyond them at most. */
  .health .ask {
    flex: none;
    display: inline-flex;
    margin-left: 9px;
  }

  .health.warn {
    color: var(--warn);
  }

  .health.err {
    color: var(--err);
  }

  .health.off {
    color: var(--muted);
  }

  .faint {
    color: var(--faint);
  }

  /* A site's map under its row: plain lines of the row's text, a head
     for each list, the lists without marks. */
  .mapped p,
  .mapped ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .mapped .head {
    margin-top: var(--gap);
    font-weight: 600;
  }
</style>
