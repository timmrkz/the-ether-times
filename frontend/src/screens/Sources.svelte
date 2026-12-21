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
  // while the pointer is on its row. A row's trash can removes the source,
  // and the row says so in its place with Put it back. A click on a
  // source's kind shows the sources of that kind alone, kind:forum in the
  // search, the way Finder searches by kind, and a second click shows
  // every kind again.
  //
  // Every column has its share of the width, given once, see columnsOf,
  // so nothing a source says moves another column or pushes the row's
  // buttons out of the table.
  //
  // A source lives by its yield, see the spec's Finding new sources: the
  // app suggests sources it found, listed under Suggested with why, and a
  // row's Add takes one in, on probation, while its trash can removes it
  // for good. On every suggestion the trash can removes the suggestion
  // and the button in words acts on the source: Add, or Remove on one
  // the app suggests removing for its cost, whose trash can keeps it for
  // the 20 briefs of a probation, as Tim asked. Pause and Resume, the
  // marks of a player, stop and start a source, and Bring back reads a retired one again. Add,
  // Bring back and Keep move a row out of where it was, so it says so in
  // its place with Undo, as a removed row does.
  import Collect from "../components/Collect.svelte";
  import Empty from "../components/Empty.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import Info from "../components/Info.svelte";
  import Removed from "../components/Removed.svelte";
  import SearchField from "../components/SearchField.svelte";
  import { api, errorText, type SourceRow, type SourcesPage } from "../lib/api";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { asleep, findKey, keysElsewhere, pressedAlone } from "../lib/keys";
  import { keymap } from "../lib/keymap.svelte";
  import { newsShows } from "../lib/removed";
  import { actSaid, addedProblem, oneLine, asked as askedOf, buttonRoom, wires, cannotRead, columnsOf, numbersSaid, tracks, withKind, placesSaid, counts, dollars, keptSort, lastCollected, lifeAct, agoSaid, foundSaid, nextSort, inView, readsWhen, sortOn, sorted, standing, stats, type LifeAct, type Sort, type SortKey, type Tab } from "../lib/sources";
  import { sourcesShow } from "../lib/sources.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { toasts } from "../lib/toast.svelte";

  let page = $state<SourcesPage | null>(null);
  let now = $state(new Date());
  let typed = $state("");
  let adding = $state(false);
  let problem = $state("");
  // The sources the last paste of several links added, which Undo at
  // the field removes again, since removing each by its row would take
  // a click a source.
  let pasted = $state<number[]>([]);
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  // The slash puts the keyboard in the search, as on Today, or the key
  // Settings gave Search, see findKey. Escape outside the field shows
  // every kind again while one kind is shown, and keeps the words typed,
  // as Tim asked on 14 December 2026. In the field Escape empties it, as
  // it does everywhere.
  function key(e: KeyboardEvent) {
    if (e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    const kind = askedOf(typed).kind;
    if (e.key === "Escape" && kind && pressedAlone(e)) {
      e.preventDefault();
      typed = withKind(typed, kind);
      return;
    }
    if (!findKey(e, keymap.chosen)) return;
    e.preventDefault();
    search?.focus();
    search?.select();
  }
  // Sources removed, added or brought back, still offering themselves
  // back, each where it was. act is the act on its life, none for a
  // removal.
  let gone = $state<{ row: SourceRow; at: number; act?: LifeAct; tab: Tab }[]>([]);

  // A ticket on every read, so an answer older than one already shown is
  // dropped, see the interface skill. It gives the read, so Undo can wait
  // for the page that holds the row before the row stops showing Removed.
  let asked = 0;
  function load(): Promise<void> {
    const ticket = ++asked;
    return api
      .sources()
      .then((p) => {
        if (ticket !== asked) return;
        page = p;
        now = new Date();
      })
      .catch(() => {});
  }

  // Read again as a collection reads each source and as it ends, so the
  // rows say what happened while it happens, and as Find sources ends,
  // since it writes what it found only then, see readsWhen.
  const reads = $derived(readsWhen(collecting.now, finding.now));
  $effect(() => {
    void reads;
    load();
  });

  // The column the rows are sorted by, kept on this Mac as the sidebar's
  // state is, so Sources opens as it was left.
  let sort = $state<Sort>(keptSort(localStorage.getItem("sources-sort")));
  function sortBy(key: SortKey) {
    sort = nextSort(shownSort, key);
    localStorage.setItem("sources-sort", JSON.stringify(sort));
  }
  // Suggested shows who found a suggestion, why, and what it said last,
  // the other tabs how each source is read, see columnsOf.
  const columns = $derived(columnsOf(sourcesShow.tab));
  const shownSort = $derived(sortOn(columns, sort));
  const suggesting = $derived(sourcesShow.tab === "suggested");

  // The rows on screen, sorted, the removed ones among them: a removed
  // row keeps what it had, so it sorts into the place it had.
  const rows = $derived.by(() => {
    const list = [...(page?.sources ?? [])].filter((r) => !gone.some((g) => g.row.id === r.id));
    return sorted([...list, ...gone.map((g) => g.row)], shownSort);
  });
  const tabs = $derived(page ? counts(page) : { sources: 0, suggested: 0, failing: 0, wires: 0, retired: 0 });
  // The room of the buttons of every source on the page, see buttonRoom.
  const room = $derived(buttonRoom(page?.sources ?? [], suggesting));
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
  const visible = $derived(inView(rows, sourcesShow.tab, typed, new Map(gone.map((g) => [g.row.id, g.tab])), typedAddress));

  // A search for a kind, kind:forum, only narrows the rows, as words do,
  // and adds nothing.
  // A list of links pasted at once adds a source for each, and the links
  // not added stay in the field with why, see AddSources in sources.go.
  function add() {
    const text = typed.trim();
    if (!text || adding || askedOf(text).kind) return;
    adding = true;
    problem = "";
    api
      .addSources(text)
      .then((r) => {
        typed = r.left;
        problem = addedProblem(r);
        pasted = r.ids.length > 1 ? r.ids : [];
        if (r.added) sourcesShow.tab = "sources";
        load();
      })
      .catch((e) => (problem = errorText(e)))
      .finally(() => (adding = false));
  }

  // Undo after a paste removes what it added, and the rows go as a row
  // removed by hand goes.
  function undoPaste() {
    const ids = pasted;
    pasted = [];
    Promise.all(ids.map((id) => api.removeSource(id)))
      .catch(failed)
      .finally(load);
  }

  // A paste of several lines lands on one line, its lines parted by a
  // space, see oneLine.
  function paste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData("text/plain") ?? "";
    const field = e.currentTarget as HTMLInputElement;
    if (!/[\r\n]/.test(text)) return;
    e.preventDefault();
    field.setRangeText(oneLine(text), field.selectionStart ?? field.value.length, field.selectionEnd ?? field.value.length, "end");
    typed = field.value;
    problem = "";
  }

  // The page is read again once Go has answered, so the row is gone from
  // it by the time the row stops offering itself back. It was not, and
  // the row came back from the page read before, to be removed a second
  // time, which Go refused, as Tim found on 11 December 2026.
  function remove(row: SourceRow) {
    gone = [...gone, { row, at: rows.indexOf(row), tab: sourcesShow.tab }];
    api.removeSource(row.id).finally(load).catch((e) => {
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
  // the row's button over in the frame of the click.
  function live(r: SourceRow, act: LifeAct) {
    if (act === "accept" || act === "bring back" || act === "keep" || act === "wire") {
      gone = [...gone, { row: r, at: rows.indexOf(r), act, tab: sourcesShow.tab }];
      ({ accept: api.acceptSource, "bring back": api.bringBackSource, keep: api.keepSource, wire: api.wireSource })[act](r.id).then(load).catch((e) => {
        gone = gone.filter((g) => g.row.id !== r.id);
        failed(e);
      });
      return;
    }
    const was = { state: r.state, life: r.life };
    r.state = act === "pause" ? "paused" : "active";
    r.life = act === "pause" ? "Paused" : "";
    (act === "pause" ? api.pauseSource(r.id) : api.resumeSource(r.id)).then(load).catch((e) => {
      r.state = was.state;
      r.life = was.life;
      failed(e);
    });
  }

  function undoLife(id: number) {
    api
      .undoSource(id)
      .then(load)
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  function putBack(id: number) {
    api
      .putBackSource(id)
      .then(load)
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  // A source's name opens its page on the web in the browser: the
  // account, the repository, the channel, the site, as Tim asked on 11
  // December 2026. What went wrong has no place of its own, so a toast.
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

  const names: [Tab, string][] = [
    ["sources", "Sources"],
    ["suggested", "Suggested"],
    ["failing", "Failing"],
    ["wires", "Wires"],
    ["retired", "Retired"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page" aria-label="Sources" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: tabs[value] }))} value={sourcesShow.tab} onpick={(t) => (sourcesShow.tab = t)} />
    </span>
    <!-- The search and Find sources stay together, beside the tabs while
         the search has room for its words and on a row of their own under
         them on a narrower window, as Tim chose on 19 December 2026. -->
    <span class="tools">
      <span class="field" class:wrong={!!problem}>
        <SearchField
          framed
          bind:value={typed}
          bind:field={search}
          aria-label="Search sources"
          placeholder="Search, or add links or search: words"
          readonly={adding}
          oninput={() => ((problem = ""), (pasted = []))}
          onpaste={paste}
          onkeydown={(e: KeyboardEvent) => e.key === "Enter" && add()}
        >
          {#if adding}<span class="muted">Adding</span>{:else}
            {#if pasted.length}<span class="muted">Added {pasted.length}</span><button class="quiet back" onclick={undoPaste}>Undo</button>{/if}
            {#if problem}<span class="problem">{problem}</span><Info label="Why it was not added" side="left">{problem}</Info>{/if}
          {/if}
        </SearchField>
      </span>
      <!-- Find sources is on every tab, as Tim asked on 16 December 2026,
           once Collect had gone to Today. What it finds lands on
           Suggested. -->
      <Find />
    </span>
  </div>

  <!-- How the run in the bar goes or how it ended, under its button, as
       on Searches, so the bar keeps its room for the field. -->
  <!-- Under it, how Find sources goes or went on Suggested, where what
       it finds lands, and while it runs on any tab. Elsewhere how the
       last collection went, beside the sources it read. -->
  <p class="run-line">{#if suggesting || finding.now?.running}<Find line />{:else}<Collect line />{/if}</p>
  {#if page && page.sources.length === 0 && gone.length === 0}
    <Empty head="No sources yet" line="Paste a link, or search: and words, into the field above, and press Enter." />
  {:else if page}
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
      <div class="table">
        <div class="across">
          <table class:tall={suggesting} style:--cols={tracks(columns)}>
            <thead>
              <tr>
                {#each columns as c (c.key)}
                  <th class:n={c.n} aria-sort={shownSort.key === c.key ? (shownSort.down ? "descending" : "ascending") : undefined}
                    ><button class="sort" class:on={shownSort.key === c.key} onclick={() => sortBy(c.key)}
                      ><span class="words">{c.label}</span><span class="way"><Icon name={shownSort.key === c.key && shownSort.down ? "descending" : "ascending"} size={12} /></span></button
                    ></th
                  >
                {/each}
                <!-- What the numbers count, said once in the head of the
                     buttons' column rather than in every head, while the
                     pointer is on the table, as Tim asked on 14 December
                     2026. It scrolls with the heads, so it never lies over
                     one. Suggested has no numbers. -->
                <th class="act"
                  >{#if !suggesting}<span class="ask corner"><Info label="About the numbers" side="left">{numbersSaid}</Info></span>{/if}<span class="hidden"
                    >Remove</span
                  ></th
                >
              </tr>
              <!-- The buttons every source on the page offers, none of them
                   shown, so their column keeps its width whichever rows are
                   shown, and picking a kind moves no column. -->
              <tr class="room" aria-hidden="true" inert>
                <td class="act">
                  <div class="acts">
                    {#if room.places}<button class="word" tabindex="-1">Places</button>{/if}
                    {#if room.word}<button class="word" tabindex="-1">{room.word}</button>{:else if room.mark}<button class="quiet bin" tabindex="-1"><Icon name="pause" /></button>{/if}
                    {#if room.wire}<button class="quiet bin" tabindex="-1"><Icon name="wire" /></button>{/if}
                    <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
                  </div>
                </td>
              </tr>
            </thead>
            <tbody>
              {#each visible as r (r.id)}
                {@const left = gone.find((g) => g.row.id === r.id)}
                {#if left}
                  <tr>
                    <td class="gone" colspan={columns.length + 1}>
                      {#if left.act}
                        <Removed
                          plain={left.act !== "keep"}
                          what={actSaid(left.act, page.probation)}
                          drain={newsShows}
                          onputback={() => undoLife(r.id)}
                          onend={() => (gone = gone.filter((g) => g.row.id !== r.id))}
                        />
                      {:else}
                        <Removed drain={newsShows} onputback={() => putBack(r.id)} onend={() => (gone = gone.filter((g) => g.row.id !== r.id))} />
                      {/if}
                    </td>
                  </tr>
                {:else}
                  {@const stands = standing(r)}
                  {@const life = lifeAct(r, suggesting)}
                  {@const asked = r.costly && suggesting}
                  <tr class:asks={!!stands.more && !suggesting}>
                    <td class="name">
                      <span class="line"
                        >{#if r.page}<button class="link" onclick={() => openSource(r)}>{r.name}</button
                          >{:else}<span class="selectable">{r.name}</span>{/if}</span
                      >
                      {#if suggesting}<span class="line muted">{foundSaid(r)}</span>{/if}
                    </td>
                    {#if suggesting}
                      <!-- Why it is suggested, said whole over two lines, and
                           the post it last wrote, which opens to be read. -->
                      <td class="why"><span class="lines">{r.life}</span></td>
                      <td class="newest" data-private>
                        {#if r.newest}
                          <span class="line"
                            >{#if r.newest.url}<button class="link" onclick={() => openNewest(r)}>{r.newest.title || "Untitled"}</button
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
                      <td class="muted"
                        ><button class="quiet kind" class:on={askedOf(typed).kind === r.kind.toLowerCase()} aria-pressed={askedOf(typed).kind === r.kind.toLowerCase()} onclick={() => (typed = withKind(typed, r.kind))}
                          >{r.kind}</button
                        ></td
                      >
                      <!-- Where the source is in its life and why it failed,
                           behind an info mark that shows while the pointer
                           is on the row, never on hover of the words, see
                           No hover text in CLAUDE.md. -->
                      <td class="health {stands.tone}"
                        ><span class="says"
                          ><span class="dot {stands.tone || 'ok'}"></span><span class="words">{stands.words}</span>{#if stands.more}<span class="ask"
                              ><Info label="About {r.name}" side="left">{stands.more}.</Info></span
                            >{/if}</span
                        ></td
                      >
                      <td class="muted num">{lastCollected(r.checked, now)}</td>
                      <td class="n num">{r.items}</td>
                      <td class="n num">{r.in_briefs}</td>
                      <td class="n num" class:faint={r.cost < 0}>{dollars(r.cost)}</td>
                    {/if}
                    <td class="act">
                      <div class="acts">
                        {#if r.places}
                          <button
                            class="word"
                            class:on={mapped === r.id}
                            class:shown={mapped === r.id || cannotRead(r.places).length > 0}
                            aria-expanded={mapped === r.id}
                            onclick={() => (mapped = mapped === r.id ? null : r.id)}>Places</button
                          >
                        {/if}
                        {#if life && (life.act === "pause" || life.act === "resume")}
                          <!-- Pause and Resume are the marks of a player, as
                               Tim asked on 14 December 2026, with their words
                               for the keyboard and VoiceOver. -->
                          <button
                            class="quiet bin"
                            class:shown={life.act === "resume"}
                            aria-label="{life.label} {r.name}"
                            onclick={() => live(r, life.act)}><Icon name={life.act === "pause" ? "pause" : "play"} /></button
                          >
                        {:else if life && r.state === "wire"}
                          <!-- A wire is a source again by the other half of
                               Wire, the link crossed out, shown while the
                               pointer is on the row as Pause is. -->
                          <button class="quiet bin" aria-label="Make {r.name} a source again" onclick={() => live(r, life.act)}><Icon name="unwire" /></button>
                        {:else if life}
                          <button
                            class="word shown"
                            aria-label="{life.label} {r.name}"
                            onclick={() => live(r, life.act)}>{life.label}</button
                          >
                        {/if}
                        {#if wires(r, suggesting)}
                          <!-- Follow its links as a wire's, the hand's way to
                               what the app does with a source of weak stories. -->
                          <button class="quiet bin" aria-label="Make {r.name} a wire" onclick={() => live(r, "wire")}><Icon name="wire" /></button>
                        {/if}
                        {#if asked}
                          <button class="word shown" aria-label="Remove {r.name}" onclick={() => remove(r)}
                            >Remove</button
                          >
                        {/if}
                        <button
                          class="quiet danger bin"
                          class:shown={r.state === "suggested" || asked}
                          aria-label={asked ? `Remove the suggestion to remove ${r.name}` : `Remove ${r.name}`}
                          onclick={() => (asked ? live(r, "keep") : remove(r))}
                        >
                          <Icon name="trash" />
                        </button>
                      </div>
                    </td>
                  </tr>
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
                {/if}
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  {/if}
</section>

<style>
  .page {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  /* The bar over the page, as the mockup draws it, the switch on the
     left and the field and Find sources on the right. --head-h, with no line
     at its foot since 11 December 2026: Tim found it one too many. The
     same bar as Today's, --edge from the app's edge on both sides, so the
     switch lines up with the cards' left edge and the field or Find
     sources with their right. It is --head-h high on one row, the
     controls centred in it, and a row taller for each row it wraps
     onto. */
  .bar {
    flex: none;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--gap);
    padding: calc((var(--head-h) - var(--control-h)) / 2) var(--edge);
  }

  /* The tabs, one of them on: a button each, see Tabs.svelte. They are
     as wide as their words and
     counts, never a width of its own: a fixed 340px held four tabs, and
     the fifth, Wires, ran into the search, as Tim found on 16 December
     2026. The search gives up the room. */
  .tabs {
    flex: 0 1 max-content;
    min-width: 0;
    display: flex;
  }

  /* A window narrower than the tabs wraps them, the way the bar wraps
     the search under them, rather than cut the last one off. */
  .tabs :global(.switch) {
    flex-wrap: wrap;
  }

  /* The search and Find sources, which leave the tabs' row once the
     search would be narrower than its words, 20em, and then take the
     whole row under them. */
  .tools {
    flex: 1 1 max-content;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  /* The search takes all the room between the tabs and the buttons, as
     Tim asked on 12 December 2026. */
  .field {
    flex: 1 1 auto;
    width: 20em;
    min-width: 0;
    display: flex;
  }

  .field > :global(*) {
    flex: 1;
    min-width: 0;
  }

  .field.wrong > :global(*) {
    border-color: var(--err);
  }

  .problem {
    color: var(--err);
    max-width: 140px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* The run's line, at the right under its button, as tall as the
     summary line on Searches, and the body starts a gap under it. */
  .run-line {
    flex: none;
    display: flex;
    justify-content: flex-end;
    height: 16px;
    line-height: 16px;
    margin: var(--under-head) var(--edge) 0;
  }

  .body {
    flex: 1;
    min-height: 0;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: 16px;
    padding: var(--gap) var(--edge) var(--edge);
  }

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

  .table {
    position: relative;
    container-type: inline-size;
    flex: none;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
    border-radius: 10px;
    overflow: hidden;
  }

  /* The mark about the numbers shows while the pointer is on the table,
     and only that mark: each row's own mark waits for its row. It stands
     in the head of the buttons' column, which holds no words, centred on
     the head row of 36 px, 8 px from its top, and over the trash cans,
     28 px wide and 7 px in, 11 px in. */
  .table:hover .ask.corner,
  .table:focus-within .ask.corner {
    opacity: 1;
    pointer-events: auto;
  }

  th.act {
    position: relative;
  }

  .ask.corner {
    top: 8px;
    right: 11px;
  }

  /* A window too narrow for every column's floor scrolls the table
     sideways, as Tim chose on 19 December 2026, rather than cut a column
     to nothing, and the source's name stays where it is, see .name
     below. The scroll is inside the card, so its corners stay put, and
     what the keyboard reaches is scrolled out from under the name, 12em
     wide at its narrowest.

     --pad is the room round the words in a cell, 16 px on a wide table,
     8 px on a narrower one and 4 px on a narrow one, so every column
     holds what it says whole on as narrow a table as can before it
     scrolls. In steps, not in proportion to the width: room that changes
     with every pixel of a drag lays every cell out again each frame, and
     resizing took twice as long. */
  .across {
    overflow-x: auto;
    overflow-y: hidden;
    scroll-padding-left: 12em;
    --pad: 16px;
  }

  @container (width < 920px) {
    .across {
      --pad: 8px;
    }
  }

  @container (width < 810px) {
    .across {
      --pad: 4px;
    }
  }

  /* The table is a grid whose rows share its columns, --cols, each
     column its share of the width the buttons leave, see tracks. A table
     laid out by the browser's own rules gives a column what its longest
     words need, and on a narrow window that pushed the buttons past the
     table's edge, where they were cut off, as Tim found on 14 December
     2026. Columns past the table's width spill out of it into the
     scroll, which costs less to lay out than a table sized to them. */
  table {
    display: grid;
    grid-template-columns: var(--cols);
    width: 100%;
  }

  thead,
  tbody {
    display: contents;
  }

  tr {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
  }

  /* What does not fit its column ends in an ellipsis there. */
  th,
  td {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* The row that keeps the room of the buttons takes none of its own: no
     height and nothing to see, in the last column alone. */
  tr.room td.act {
    grid-column: -2;
    height: 0;
    padding-block: 0;
    overflow: hidden;
    visibility: hidden;
    box-shadow: none;
  }

  /* A row that stands for its source, a removed one or a site's map,
     runs across every column, as wide as the card shows, and stays where
     it is while the table scrolls. */
  td[colspan] {
    grid-column: 1 / -1;
    position: sticky;
    left: 0;
    max-width: 100cqi;
  }

  /* A column head is a button that sorts by it, plain as the head was,
     its words brighter while the rows are sorted by it, and the chevron
     of which way beside them, as in Finder's list view. The chevron
     stands in the head's padding, beside the words, so it takes no room
     from the columns and a click moves no words. */
  .sort {
    all: unset;
    position: relative;
    display: inline-block;
    max-width: 100%;
    vertical-align: top;
    cursor: default;
    color: inherit;
  }

  .sort .words {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .sort.on {
    color: var(--text);
  }

  .sort .way {
    display: none;
    position: absolute;
    top: 2px;
    left: calc(100% + 2px);
  }

  .sort.on .way {
    display: block;
  }

  th {
    text-align: left;
    padding: 10px var(--pad);
    font-size: var(--size-s);
    line-height: 16px;
    font-weight: 500;
    color: var(--faint);
    white-space: nowrap;
  }

  /* Every row is its line and 42 px under it, so a removed source keeps
     exactly the place it had, and what stands in a row is centred on the
     42 px under the line: a line of text of 20 px 11 px from each, a
     control of 28 px 7 px from each, on whole pixels. The line was once
     inside the 42 px, which put every trash can half a pixel low. */
  td {
    height: 43px;
    box-sizing: border-box;
    padding: calc(var(--line-w) + 11px) var(--pad) 0;
    line-height: 20px;
    box-shadow: inset 0 var(--line-w) var(--line);
  }

  .n {
    text-align: right;
  }

  .name {
    font-weight: 500;
  }

  /* On a table narrow enough to scroll, the source's name and its
     column's head stay at the left while the rest scrolls under them, on
     the card's own colour, with a line along their right edge where the
     rest goes under, so a row is always read by its name. Only there:
     cells that stay put cost every layout of the table, and on a wider
     one opening Sources took over a third longer. */
  @container (width < 810px) {
    th:first-child,
    td.name {
      position: sticky;
      left: 0;
      z-index: 1;
      background: var(--ink-2);
    }

    th:first-child {
      box-shadow: inset calc(-1 * var(--line-w)) 0 var(--line);
    }

    td.name {
      box-shadow:
        inset 0 var(--line-w) var(--line),
        inset calc(-1 * var(--line-w)) 0 var(--line);
    }
  }

  /* Suggested is two lines a row: a source's name over its kind and who
     found it, why over two lines, and its latest post over how long ago.
     Its rows are its line and 62 px under it, two lines of 20 px and
     11 px over and under them, on whole pixels. */
  .tall td {
    height: 63px;
  }

  .line {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* A name or a post that opens is a button, which the line's ellipsis
     does not reach: it was cut mid-letter at the column's edge, as Tim
     found on 16 December 2026. The button ends in its own ellipsis. */
  .line > .link {
    display: block;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    text-align: left;
  }

  /* The line under a name or a post is said the way a card's line under
     its number is, smaller and in no weight of its own, so the name is
     read first. */
  .line.muted {
    font-size: var(--size-s);
    font-weight: 400;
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
  .health .says {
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
     or not, so a row the pointer reaches moves nothing. */
  .health .ask {
    flex: none;
    display: inline-flex;
    margin-left: 4px;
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

  /* A source's kind is a button that shows that kind alone: a pill
     round its words, faint under the hand and filled with the selected
     row's --ink-3 while it is the kind shown, as Tim asked on 14
     December 2026. The pill stands in the cell's padding, no wider than
     it, so its words stay where the column's words start, and it is as
     tall as the line and a pixel over and under it, so the row keeps its
     height. */
  button.quiet.kind {
    display: inline-block;
    height: auto;
    padding: 1px min(8px, var(--pad));
    margin: -1px calc(-1 * min(8px, var(--pad)));
    border: 0;
    border-radius: 11px;
    line-height: 20px;
    color: inherit;
  }

  button.quiet.kind.on {
    background: var(--ink-3);
    color: var(--text);
  }

  /* The row's own controls, Pause and the trash can, only show on the
     row the pointer is on, or that has the keyboard, so the list is not
     a column of marks. What waits on Tim, Resume, Add or Bring back,
     stays. Their column is as wide as the widest row of them, and they
     stand centred on the row under its line, as far from the right as
     from the line and the foot, and never cut off, since a focus ring
     goes past the button. */
  td.act {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    padding: var(--line-w) 7px 0;
    overflow: visible;
  }

  .acts {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 4px;
  }

  .act button {
    visibility: hidden;
  }

  tr:hover .act button,
  .act button:focus-visible,
  .act button.shown {
    visibility: visible;
  }

  .hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }

  /* A site's map open under its row, the width of the table and no line
     between them, so the two read as one. */
  .under td {
    height: auto;
    padding: 0 var(--pad) 12px;
    white-space: normal;
    box-shadow: none;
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

  .gone {
    padding: var(--line-w) 0 0;
    --card-h: 42px;
  }
</style>
