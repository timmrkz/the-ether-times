<script lang="ts">
  // Searches, a page of its own in the sidebar as in Speaker Trail, as
  // Tim asked on 13 December 2026, ported from its Searches screen, see
  // docs/decisions/2026-12-12-an-engine-for-primary-sources.md: every
  // search Find sources asks Exa. It is drawn as Sources and Tags are, one
  // list on each tab, as Tim asked on 24 December 2026, when six lists
  // stood under each other on one long page, see tabs in lib/searches.ts.
  // Each list is the app's one table, Table.svelte, and a head clicked
  // sorts it. A row is one line: what the search is about, its kind, when
  // it was asked and what it found, with how many of those the user added
  // in green, and why the last search failed under it. Pause leaves a
  // search out of the runs and Resume takes it again, on every tab but
  // Asked. A search of the user's and one the app comes with are removed
  // with their trash can. A row paused, resumed or removed says so in its
  // place with Undo, as a source's does. The tab Questions holds what
  // searching the questions research left open brings and costs, see
  // OpenQuestions, and the last tab the sites left out, see Exclusions.
  // The one field finds a search and adds one, or leaves a site out, on
  // every tab, as Tim picked on 13 December 2026, so the page has one
  // field, not three, and what it adds is shown on the tab it goes to.
  import Empty from "../components/Empty.svelte";
  import Exclusions from "../components/Exclusions.svelte";
  import Failed from "../components/Failed.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import KindPill from "../components/KindPill.svelte";
  import OpenQuestions from "../components/OpenQuestions.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { api, errorText, type SearchesPage, type SearchRow } from "../lib/api";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { asked, withKind } from "../lib/kindsearch";
  import { questionsOf, weekAt } from "../lib/openquestions";
  import { actLabel, answered, canPause, columns, counts, groupOf, kindOf, listOf, nameOf, nothing, numbersSaid, offers, ownedByStory, shownSearches, tabs, type Offer, type SearchesTab } from "../lib/searches";
  import { searchesShow } from "../lib/searches.svelte";
  import { shows } from "../lib/shows";
  import { pageKey } from "../lib/pagekey";
  import { Sorting } from "../lib/sorting.svelte";
  import { lastCollected } from "../lib/sources";
  import { withGone, type Gone } from "../lib/table";
  import { toasts } from "../lib/toast.svelte";

  let page = $state<SearchesPage | null>(null);
  let problem = $state("");
  let now = $state(new Date());
  let here = $state<HTMLElement>();

  // Read as the page opens, and as a collection or Find sources starts
  // and ends, which bring stories to ask and ask them. Only a start or an
  // end: every job event replaces the job, so the effect reads two
  // booleans that change only then, never the job. A ticket on every
  // read, so an answer older than one already shown is dropped. A read
  // that fails says why in the page's place, until one was shown.
  let reads = 0;
  function load(): Promise<void> {
    const ticket = ++reads;
    return api
      .searches()
      .then((p) => {
        if (ticket !== reads) return;
        page = p;
        problem = "";
        now = new Date();
      })
      .catch((e) => {
        if (ticket !== reads) return;
        problem = errorText(e);
      });
  }
  const collectingNow = $derived(!!collecting.now?.running);
  const findingNow = $derived(!!finding.now?.running);
  $effect(() => {
    void collectingNow;
    void findingNow;
    load();
  });

  // The tab shown, and on Questions the week picked on the cards, by its
  // first day, the last seven days while none is. Another tab keeps the
  // words typed, but not the kind asked for, as on Tags.
  const tab = $derived(searchesShow.tab);
  let week = $state("");
  function show(t: SearchesTab) {
    searchesShow.tab = t;
    week = "";
    const { kind } = asked(typed);
    if (kind) typed = withKind(typed, kind);
  }
  $effect(() => shows("searches tab", tab));

  // The one field at the top, as Tim picked on 13 December 2026: what is
  // typed narrows the list, and the rows over the list act on it, see
  // offers: leave a site out, or add the words as a search of the user's.
  // Return takes the row picked, the first until the arrow keys pick
  // another. Escape empties the field, and the next Escape leaves it, as
  // every search field on the Mac. Nothing typed offers nothing, so there
  // is no empty search to refuse. What goes wrong has no place of its
  // own, so it is a toast, and the field keeps what was typed. The slash
  // puts the keyboard in it, as on Sources.
  let typed = $state("");
  let search = $state<HTMLInputElement>();
  keepScroll(
    () => typed,
    () => here?.querySelector<HTMLElement>(".body"),
    () => tab,
  );
  let picked = $state(0);
  let doing = $state<Offer | null>(null);
  const offered = $derived(page ? offers(page.searches, page.excluded.map((e) => e.site), typed) : []);
  function key(e: KeyboardEvent) {
    typed = pageKey(e, { here, field: search, typed });
  }
  function fieldKey(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      const o = offered[Math.min(picked, offered.length - 1)];
      if (o) take(o);
    } else if ((e.key === "ArrowDown" || e.key === "ArrowUp") && offered.length > 1) {
      e.preventDefault();
      picked = (picked + (e.key === "ArrowDown" ? 1 : offered.length - 1)) % offered.length;
    }
  }
  function take(o: Offer) {
    if (doing) return;
    doing = o;
    // What is added is shown on the tab it goes to: a search of the
    // user's on the one the next run or a later one says.
    const taken = o.kind === "add" ? api.addSearch(o.words).then((r) => r.key) : api.addExcluded(o.site).then(() => "");
    taken
      .then(async (key) => {
        typed = "";
        picked = 0;
        await load();
        const row = page?.searches.find((r) => r.key === key);
        show(o.kind === "leave" ? "sites" : row ? groupOf(row) : "next");
      })
      .catch(failed)
      .finally(() => (doing = null));
  }

  // Searches removed, paused or resumed, each where it was on its tab,
  // saying so until its time ran out.
  let gone = $state<(Gone<SearchRow> & { tab: SearchesTab; what: string; undo: () => Promise<void> })[]>([]);
  const keyOf = (r: SearchRow) => r.key;
  const goneOf = (r: SearchRow) => gone.find((g) => g.row.key === r.key && g.tab === tab);
  function left(r: SearchRow) {
    const g = goneOf(r);
    return g && { what: g.what, plain: g.what !== "Removed", undo: () => undo(g), end: () => (gone = gone.filter((x) => x !== g)) };
  }

  const listed = $derived(listOf(page?.searches ?? [], tab));
  const rows = $derived(withGone(listed, gone.filter((g) => g.tab === tab), keyOf));
  const visible = $derived(rows.filter((r) => goneOf(r) || shownSearches([r], typed).length > 0));
  const sorting = new Sorting("searches", { key: "asked", down: true });

  const at = $derived(weekAt(page?.open.weeks ?? [], week));
  const weekQuestions = $derived(questionsOf(page?.searches ?? [], page?.open.weeks[at], ""));
  const questions = $derived(typed.trim() ? questionsOf(page?.searches ?? [], page?.open.weeks[at], typed) : weekQuestions);
  const count = $derived(page ? counts(page, weekQuestions.length) : { next: 0, waiting: 0, asked: 0, paused: 0, questions: 0, sites: 0 });
  // A tab with nothing on it says so, unless the field offers a row.
  const empty = $derived(offered.length === 0 && (tab === "sites" ? page?.excluded.length === 0 : tab !== "questions" && rows.length === 0));

  // What went wrong on a row has no place of its own, so a toast.
  function failed(e: unknown) {
    toasts.say("sources", errorText(e), { report: true });
  }

  // An act on a row, shown in its place with Undo while the page is read
  // again, which lists a row paused or resumed on another tab.
  function acted(r: SearchRow, what: string, act: Promise<void>, undo: () => Promise<void>) {
    const g = { row: r, at: listed.indexOf(r), tab, what, undo };
    gone = [...gone, g];
    act.then(load).catch((e) => {
      gone = gone.filter((x) => x.row.key !== r.key);
      failed(e);
    });
  }
  function pause(r: SearchRow) {
    const paused = !r.paused;
    acted(r, paused ? "Paused" : "Resumed", api.pauseSearch(r.key, paused), () => api.pauseSearch(r.key, !paused));
  }
  function remove(r: SearchRow) {
    acted(r, "Removed", api.removeSearch(r.key), () => api.putBackSearch(r.key));
  }
  function undo(g: (typeof gone)[number]) {
    g.undo()
      .then(load)
      .catch(failed)
      .finally(() => (gone = gone.filter((x) => x.row.key !== g.row.key)));
  }
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Searches" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={tabs.map(([value, label]) => ({ value, label, count: page ? count[value] : undefined }))} value={tab} onpick={show} />
    </span>
    <span class="tools">
      <span class="field">
        <SearchField
          framed
          bind:value={typed}
          bind:field={search}
          aria-label="Find or add a search"
          placeholder="Find or add a search"
          autocomplete="off"
          oninput={() => (picked = 0)}
          onkeydown={fieldKey}
        />
      </span>
      <Find from="searches" />
    </span>
  </div>
  <p class="run-line"><Find line /></p>

  {#if !page && problem}
    <Failed head="Could not read the searches" why={problem} again={load} report="The searches could not be read" />
  {:else if page && empty && tab !== "questions"}
    <Empty head={nothing[tab].head} line={nothing[tab].line} />
  {:else if page}
    <div class="body">
      {#if tab === "questions"}
        <OpenQuestions open={page.open} {questions} {at} {now} bind:typed onpick={(from) => (week = from)} before={offered.length > 0 ? offerRows : undefined} />
      {:else if tab === "sites"}
        <Exclusions sites={page.excluded} {typed} onchange={load} before={offered.length > 0 ? offerRows : undefined} />
      {:else}
        <Table {columns} rows={visible} {keyOf} {sorting} {left} says={numbersSaid} before={offerRows} bare={offered.length > 0 && visible.length === 0}>
          {#snippet room()}
            <button class="quiet bin" tabindex="-1"><Icon name="pause" /></button>
            <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
          {/snippet}
          {#snippet cells(r)}
            {@const mine = ownedByStory(r) || undefined}
            <td class="name"><span class="line words" data-private={mine}>{nameOf(r)}</span></td>
            <td class="muted"><KindPill kind={kindOf(r)} bind:typed /></td>
            <td class="muted num">{lastCollected(r.asked, now)}</td>
            <td class="n num">{answered(r) ? r.pages : "—"}</td>
            <td class="n num">{r.asked ? r.found : "—"}</td>
            <td class="n num" class:good={r.added > 0}>{r.asked ? r.added : "—"}</td>
          {/snippet}
          {#snippet acts(r)}
            {#if canPause(r)}
              <!-- Pause and Resume, the marks of a player, as on
                   Sources. -->
              <button class="quiet bin" data-log={r.paused ? "Resume" : "Pause"} aria-label={actLabel(r.paused ? "Resume" : "Pause", r)} onclick={() => pause(r)}><Icon name={r.paused ? "play" : "pause"} /></button>
            {/if}
            {#if r.way === "yours" || r.way === "built"}
              <button class="quiet danger bin" data-log="Remove" aria-label={actLabel("Remove", r)} onclick={() => remove(r)}><Icon name="trash" /></button>
            {:else}
              <!-- The room of a trash can, so every Pause stands in one
                   column. -->
              <span class="bin-room"></span>
            {/if}
          {/snippet}
          {#snippet under(r)}
            {#if r.failed}
              <tr class="under"><td colspan={columns.length + 1} class="bad">{r.failed}</td></tr>
            {/if}
          {/snippet}
        </Table>
      {/if}
    </div>
  {/if}
</section>

<!-- What the field offers for what is typed, rows over the list of every
     tab. A cell with a colspan goes across the whole table, however many
     columns it has, see listing.css. -->
{#snippet offerRows()}
  {#each offered as o, i (o.kind)}
    {@const on = i === Math.min(picked, offered.length - 1)}
    {@const busy = doing?.kind === o.kind}
    <tr class="offer" class:on>
      <td colspan="2">
        <button class="offer-act item" data-log={o.kind === "add" ? "Add as a search" : "Leave out in every search"} disabled={!!doing} onclick={() => take(o)}>
          {#if o.kind === "add"}
            <Icon name="plus" size={14} />
            <span class="offer-words">{busy ? "Adding" : "Add"} <b>“{o.words}”</b> as a search</span>
          {:else}
            <Icon name="leave" size={14} />
            <span class="offer-words">{busy ? "Leaving out" : "Leave out"} <b>{o.site}</b> in every search</span>
          {/if}
          {#if on}<span class="key muted"><Icon name="return" size={12} />Return</span>{/if}
        </button>
      </td>
    </tr>
  {/each}
{/snippet}

<style>
  /* What the field offers for what is typed, rows over the list on its
     card, each one click, the one Return takes highlighted as a picked
     row is, --ink-3. */
  .offer td {
    height: 40px;
    padding: var(--line-w) 0 0;
  }

  .offer-act {
    width: 100%;
    height: 39px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 16px;
    border: none;
    border-radius: 0;
    background: transparent;
    color: var(--text);
    text-align: left;
    font-weight: 400;
  }

  /* The highlight is the cell's, so it fills the row to the card's edge
     and the line over it, with no strip of the card between, which Tim
     found on 13 December 2026. */
  .offer.on td,
  .offer:hover td {
    background: var(--ink-3);
  }

  .offer-act :global(svg) {
    flex: none;
    color: var(--muted);
  }

  .offer-words {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .offer-words b {
    font-weight: 600;
  }

  .key {
    margin-left: auto;
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--size-s);
  }

  .words {
    font-weight: 600;
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }

  .bin-room {
    width: var(--control-h);
    flex: none;
  }
</style>
