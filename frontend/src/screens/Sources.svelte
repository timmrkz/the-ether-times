<script lang="ts">
  // Sources, where the news is read from, see the spec's Sources and the
  // mockup's sources page, which this draws as it is: a bar with All,
  // Suggested and Failing, the field that searches or adds, and Collect,
  // then the cost and the health on top and a row for every source. The
  // mockup's Sync is Collect, the one collection there is.
  //
  // Typing narrows the rows, and Enter adds what was typed: an @account,
  // a Farcaster /channel, a link, or search: and words for the Exa scout.
  // Words alone only narrow the rows, since a search costs money each
  // time it runs. What cannot be added says why at the field. Why a
  // source failed is in the title of its health. A row's trash can removes the source,
  // and the row says so in its place with Put it back. A row's Note opens
  // the note on the source under it, with Dictate in its corner, see the
  // spec's Notes everywhere.
  //
  // A source lives by its yield, see the spec's Finding new sources: the
  // app suggests sources it found, listed under Suggested with why, and a
  // row's Add takes one in, on probation, while its trash can removes it
  // for good. On every suggestion the trash can removes the suggestion
  // and the button in words acts on the source: Add, or Remove on one
  // the app suggests removing for its cost, whose trash can keeps it for
  // the 20 briefs of a probation, as Tim asked. Pause and Resume stop
  // and start a source, and Bring back reads a retired one again. Add,
  // Bring back and Keep move a row out of where it was, so it says so in
  // its place with Undo, as a removed row does.
  import Collect from "../components/Collect.svelte";
  import Empty from "../components/Empty.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import Note from "../components/Note.svelte";
  import Removed from "../components/Removed.svelte";
  import SearchField from "../components/SearchField.svelte";
  import { api, errorText, type SourceRow, type SourcesPage } from "../lib/api";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { asleep, findKey, keysElsewhere } from "../lib/keys";
  import { keymap } from "../lib/keymap.svelte";
  import { newsShows } from "../lib/removed";
  import { actSaid, cannotRead, columnsOf, placesSaid, counts, dollars, keptSort, lastCollected, lifeAct, agoSaid, foundSaid, nextSort, shown, sortOn, sorted, standing, stats, type LifeAct, type Sort, type SortKey, type Tab } from "../lib/sources";
  import { sourcesShow } from "../lib/sources.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { toasts } from "../lib/toast.svelte";

  let page = $state<SourcesPage | null>(null);
  let now = $state(new Date());
  let typed = $state("");
  let adding = $state(false);
  let problem = $state("");
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  // The slash puts the keyboard in the search, as on Today, or the key
  // Settings gave Search, see findKey.
  function key(e: KeyboardEvent) {
    if (!findKey(e, keymap.chosen) || e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    e.preventDefault();
    search?.focus();
    search?.select();
  }
  // Sources removed, added or brought back, still offering themselves
  // back, each where it was. act is the act on its life, none for a
  // removal.
  let gone = $state<{ row: SourceRow; at: number; act?: LifeAct }[]>([]);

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
  // since it writes what it found only then.
  $effect(() => {
    void collecting.now?.done;
    void collecting.now?.running;
    void finding.now?.running;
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
  const tabs = $derived(page ? counts(page) : { all: 0, suggested: 0, failing: 0 });
  const isGone = (id: number) => gone.some((g) => g.row.id === id);
  // A removed row stays in whatever tab and search it was removed from.
  const visible = $derived(rows.filter((r) => isGone(r.id) || shown([r], sourcesShow.tab, typed).length > 0));

  function add() {
    const text = typed.trim();
    if (!text || adding) return;
    adding = true;
    problem = "";
    api
      .addSource(text)
      .then(() => {
        typed = "";
        sourcesShow.tab = "all";
        load();
      })
      .catch((e) => (problem = errorText(e)))
      .finally(() => (adding = false));
  }

  // The page is read again once Go has answered, so the row is gone from
  // it by the time the row stops offering itself back. It was not, and
  // the row came back from the page read before, to be removed a second
  // time, which Go refused, as Tim found on 11 December 2026.
  function remove(row: SourceRow) {
    gone = [...gone, { row, at: rows.indexOf(row) }];
    api.removeSource(row.id).finally(load).catch((e) => {
      gone = gone.filter((g) => g.row.id !== row.id);
      problem = errorText(e);
    });
  }

  // An act on a source's life. Add and Bring back leave the row saying so
  // in its place with Undo. Pause and Resume, each the other's undo, turn
  // the row's button over in the frame of the click.
  function live(r: SourceRow, act: LifeAct) {
    problem = "";
    if (act === "accept" || act === "bring back" || act === "keep") {
      gone = [...gone, { row: r, at: rows.indexOf(r), act }];
      ({ accept: api.acceptSource, "bring back": api.bringBackSource, keep: api.keepSource })[act](r.id).then(load).catch((e) => {
        gone = gone.filter((g) => g.row.id !== r.id);
        problem = errorText(e);
      });
      return;
    }
    const was = { state: r.state, life: r.life };
    r.state = act === "pause" ? "paused" : "active";
    r.life = act === "pause" ? "Paused" : "";
    (act === "pause" ? api.pauseSource(r.id) : api.resumeSource(r.id)).then(load).catch((e) => {
      r.state = was.state;
      r.life = was.life;
      problem = errorText(e);
    });
  }

  function undoLife(id: number) {
    api
      .undoSource(id)
      .then(load)
      .catch((e) => (problem = errorText(e)))
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  function putBack(id: number) {
    api
      .putBackSource(id)
      .then(load)
      .catch((e) => (problem = errorText(e)))
      .finally(() => (gone = gone.filter((g) => g.row.id !== id)));
  }

  // A source's name opens its page on the web in the browser: the
  // account, the repository, the channel, the site, as Tim asked on 11
  // December 2026. What went wrong has no place of its own, so a toast.
  function openSource(r: SourceRow) {
    api.openSource(r.id).catch((e) => toasts.say("sources", errorText(e), { report: true }));
  }

  function openNewest(r: SourceRow) {
    api.openNewest(r.id).catch((e) => toasts.say("sources", errorText(e), { report: true }));
  }

  // An X account's replies let in or left out again, shown at once.
  function toggleReplies(r: SourceRow) {
    const on = !r.replies;
    r.replies = on;
    api.setReplies(r.id, on).catch((e) => {
      r.replies = !on;
      problem = errorText(e);
    });
  }

  // The site whose map is open under its row, one at a time: its places,
  // what its walk could not read, which the row's Places offers on its
  // own while there is any, so Tim sees what the readers miss, and the
  // parts of the site no reader reads.
  let mapped = $state<number | null>(null);

  // The source whose note is open under its row, one at a time. The note
  // is kept as it is typed and logged once the field is left, through
  // the source of its own row, and the row keeps the words it was given.
  let noted = $state<number | null>(null);
  function keepNote(r: SourceRow, text: string) {
    r.note = text;
    return api.sourceNote(r.id, text);
  }

  const names: [Tab, string][] = [
    ["all", "All"],
    ["suggested", "Suggested"],
    ["failing", "Failing"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page" aria-label="Sources" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: tabs[value] }))} value={sourcesShow.tab} onpick={(t) => (sourcesShow.tab = t)} />
    </span>
    <span class="field" class:wrong={!!problem}>
      <SearchField
        framed
        bind:value={typed}
        bind:field={search}
        aria-label="Search sources"
        placeholder="Search or paste a link to add"
        title="Narrows the list. Enter adds an @account, a /channel, a link, or search: and words, which Exa searches at a cost"
        disabled={adding}
        oninput={() => (problem = "")}
        onkeydown={(e: KeyboardEvent) => e.key === "Enter" && add()}
      >
        {#if adding}<span class="muted">Adding</span>{:else if problem}<span class="problem" title={problem}>{problem}</span>{/if}
      </SearchField>
    </span>
    <!-- Find sources stands in Collect's place on Suggested, where what
         it finds lands, as Tim picked on 12 December 2026. -->
    {#if suggesting}<Find />{:else}<Collect />{/if}
  </div>

  <!-- How the run in the bar goes or how it ended, under its button, as
       on Searches, so the bar keeps its room for the field. -->
  <p class="run-line">{#if suggesting}<Find line />{:else}<Collect line />{/if}</p>
  {#if page && page.sources.length === 0 && gone.length === 0}
    <Empty head="No sources yet" line="Paste a link, an @account, a /channel, or search: and words into the field above, and press Enter." />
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
        <table class:tall={suggesting}>
          <thead>
            <tr>
              {#each columns as c (c.key)}
                <th class:n={c.n} aria-sort={shownSort.key === c.key ? (shownSort.down ? "descending" : "ascending") : undefined}
                  ><button class="sort" class:on={shownSort.key === c.key} title={c.title ?? `Sort by ${c.label.split(",")[0].toLowerCase()}`} onclick={() => sortBy(c.key)}
                    >{c.label}<span class="way"><Icon name={shownSort.key === c.key && shownSort.down ? "descending" : "ascending"} size={12} /></span></button
                  ></th
                >
              {/each}
              <th class="act"><span class="hidden">Remove</span></th>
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
                {@const life = lifeAct(r, suggesting, page.probation)}
                {@const asked = r.costly && suggesting}
                <tr>
                  <td class="name" title={r.page ? undefined : r.address}>
                    <span class="line"
                      >{#if r.page}<button class="link" title={`${r.page}. Opens in the browser`} onclick={() => openSource(r)}>{r.name}</button
                        >{:else}<span class="selectable">{r.name}</span>{/if}</span
                    >
                    {#if suggesting}<span class="line muted">{foundSaid(r)}</span>{/if}
                  </td>
                  {#if suggesting}
                    <!-- Why it is suggested, said whole over two lines, and
                         the post it last wrote, which opens to be read. -->
                    <td class="why" title={r.life || undefined}><span class="lines">{r.life}</span></td>
                    <td class="newest" data-private>
                      {#if r.newest}
                        <span class="line"
                          >{#if r.newest.url}<button class="link" title="Opens the post in the browser" onclick={() => openNewest(r)}>{r.newest.title || "Untitled"}</button
                            >{:else}{r.newest.title || "Untitled"}{/if}</span
                        >
                        <span class="line muted num">{agoSaid(r.newest.at, now)}</span>
                      {:else}<span class="muted">—</span>{/if}
                    </td>
                  {:else}
                    <td class="muted">{r.kind}</td>
                    <td class="health {stands.tone}" title={stands.title || undefined}
                      ><span class="dot {stands.tone || 'ok'}"></span>{stands.words}</td
                    >
                    <td class="muted num">{lastCollected(r.checked, now)}</td>
                    <td class="n num">{r.items}</td>
                    <td class="n num">{r.in_briefs}</td>
                    <td class="n num" class:faint={r.cost < 0}>{dollars(r.cost)}</td>
                  {/if}
                  <td class="act">
                    <div class="acts">
                    {#if r.replies !== null}
                      <button
                        class="replies"
                        class:on={r.replies}
                        class:shown={r.replies}
                        aria-pressed={r.replies}
                        title={r.replies ? "Replies are let in. Reposts stay out" : "Let this account's replies in. Reposts stay out"}
                        onclick={() => toggleReplies(r)}>Replies</button
                      >
                    {/if}
                    {#if r.places}
                      <button
                        class="replies"
                        class:on={mapped === r.id}
                        class:shown={mapped === r.id || cannotRead(r.places).length > 0}
                        aria-expanded={mapped === r.id}
                        onclick={() => (mapped = mapped === r.id ? null : r.id)}>Places</button
                      >
                    {/if}
                    <button
                      class="replies"
                      class:on={noted === r.id}
                      class:shown={noted === r.id || r.note !== ""}
                      aria-expanded={noted === r.id}
                      title={r.note ? "Your note on this source. A click opens it" : "Write or say a note on this source"}
                      onclick={() => (noted = noted === r.id ? null : r.id)}>Note</button
                    >
                    {#if life}
                      <button
                        class="replies"
                        class:shown={life.act !== "pause"}
                        title={life.title}
                        aria-label="{life.label} {r.name}"
                        onclick={() => live(r, life.act)}>{life.label}</button
                      >
                    {/if}
                    {#if asked}
                      <button class="replies shown" title="Remove the source. Collections leave it out" aria-label="Remove {r.name}" onclick={() => remove(r)}
                        >Remove</button
                      >
                    {/if}
                    <button
                      class="quiet danger bin"
                      class:shown={r.state === "suggested" || asked}
                      title={asked
                        ? `Remove the suggestion. The source stays, and is not suggested for removal again for ${page.probation} briefs`
                        : r.state === "suggested"
                          ? "Remove the suggestion. It is not suggested again"
                          : "Remove the source. Collections leave it out"}
                      aria-label={asked ? `Remove the suggestion to remove ${r.name}` : `Remove ${r.name}`}
                      onclick={() => (asked ? live(r, "keep") : remove(r))}
                    >
                      <Icon name="trash" />
                    </button>
                    </div>
                  </td>
                </tr>
                {#if mapped === r.id && r.places}
                  <tr class="noted mapped">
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
                {#if noted === r.id}
                  <tr class="noted" data-private>
                    <td colspan={columns.length + 1}>
                      <Note
                        value={r.note}
                        label="Note on {r.name}"
                        placeholder="Note on this source. Say or type what it is worth to the brief"
                        save={(text) => keepNote(r, text)}
                        done={() => api.sourceNoteDone(r.id)}
                      />
                    </td>
                  </tr>
                {/if}
              {/if}
            {/each}
          </tbody>
        </table>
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
     left and the field and Collect on the right. --head-h, with no line
     at its foot since 11 December 2026: Tim found it one too many. The
     same bar as Today's, --edge from the app's edge on both sides, so the
     switch lines up with the cards' left edge and Collect with their
     right. */
  .bar {
    flex: none;
    height: var(--head-h);
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--edge);
  }

  /* All, Suggested and Failing, one of them on: the mockup's switch, its
     three parts sharing a well as tall as a control. */
  .tabs {
    flex: none;
    display: flex;
    width: 340px;
  }

  /* The search takes all the room between the tabs and the buttons, as
     Tim asked on 12 December 2026. */
  .field {
    flex: 1;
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

  .stats {
    display: flex;
    gap: var(--gap);
  }

  .stat {
    flex: 1;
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
    flex: none;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
    border-radius: 10px;
    overflow: hidden;
  }

  table {
    width: 100%;
    border-collapse: collapse;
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
    cursor: default;
    color: inherit;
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
    padding: 10px 16px;
    font-size: var(--size-s);
    line-height: 16px;
    font-weight: 500;
    color: var(--faint);
    white-space: nowrap;
  }

  /* Every row is its line and 42 px under it, so a removed source keeps
     exactly the place it had, and what stands in a row is centred on the
     42 px under the line, a control of 32 px 5 px from each, on whole
     pixels. The line was once inside the 42 px, which put every trash can
     half a pixel low. */
  td {
    height: 43px;
    box-sizing: border-box;
    padding: var(--line-w) 16px 0;
    line-height: 20px;
    box-shadow: inset 0 var(--line-w) var(--line);
    white-space: nowrap;
  }

  .n {
    text-align: right;
  }

  .name {
    font-weight: 500;
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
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

  /* The line under a name or a post is said the way a card's line under
     its number is, smaller and in no weight of its own, so the name is
     read first. */
  .line.muted {
    font-size: var(--size-s);
    font-weight: 400;
  }

  .why {
    white-space: normal;
    min-width: 240px;
  }

  .why .lines {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }

  .newest {
    max-width: 360px;
  }

  .health .dot {
    margin-right: 8px;
    width: 7px;
    height: 7px;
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

  /* The row's own controls, Replies on an X account and the trash can,
     only show on the row the pointer is on, or that has the keyboard, so
     the list is not a column of marks. Replies let in stays, since it is
     a state of the account. */
  .act {
    width: 1%;
    /* As far from the right as from the line over it and the foot. */
    padding: var(--line-w) 5px 0 0;
  }

  /* The controls stand side by side in a box of their own, centred on
     the row, never on the line of text a button sits on, which put
     Replies and the trash can at two heights. */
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

  /* The note open under its row, the width of the table and no line
     between them, so the two read as one. Its field is a story's. */
  .noted td {
    height: auto;
    padding: 0 16px 12px;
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
