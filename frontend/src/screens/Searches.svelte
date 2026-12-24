<script lang="ts">
  // Searches, a page of its own in the sidebar as in Speaker Trail, as
  // Tim asked on 13 December 2026, ported from its Searches screen, see
  // docs/decisions/2026-12-12-an-engine-for-primary-sources.md: every
  // search Find sources asks Exa, as Go sends them, in groups, each under
  // its head: what the next run asks, in its order, those a later run
  // asks, the paused, and last those that are over, the newest first.
  // Each list is the app's one table, Table.svelte, and a head clicked
  // sorts them all. A row is one line: what the search is about, its
  // kind, when it was asked and what it found, with how many of those the
  // user added in green, and why the last search failed under it. Pause
  // leaves a search out of the runs and Resume takes it again, each the
  // other's undo, on every row of every list but Asked. A search of the user's, added from the one field at the top,
  // and one the app comes with are removed with their trash can, and the
  // row says so in its place with Undo. Over the lists, what searching the
  // questions research left open brings and costs, and those questions, see
  // OpenQuestions. Under
  // the lists, the sites the
  // searches leave out, behind one click, see Exclusions: over them they
  // were lost in the middle of the page, as Tim said on 24 December
  // 2026. The one field
  // finds a search and adds one, or leaves a site out, as Tim picked on
  // 13 December 2026, so the page has one field, not three.
  import Empty from "../components/Empty.svelte";
  import Exclusions from "../components/Exclusions.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import KindPill from "../components/KindPill.svelte";
  import OpenQuestions from "../components/OpenQuestions.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import { api, errorText, type SearchesPage, type SearchRow } from "../lib/api";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { pageKey } from "../lib/pagekey";
  import { actLabel, answered, canPause, columns, groups, isQuestion, kindOf, nameOf, numbersSaid, offers, ownedByStory, sections, shownSearches, summary, type Offer } from "../lib/searches";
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
  // that fails says why in the page's place.
  let asked = 0;
  function load(): Promise<void> {
    const ticket = ++asked;
    return api
      .searches()
      .then((p) => {
        if (ticket !== asked) return;
        page = p;
        problem = "";
        now = new Date();
      })
      .catch((e) => {
        if (ticket !== asked) return;
        page = null;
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
    () => "searches",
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
    const asked = o.kind === "add" ? api.addSearch(o.words) : api.addExcluded(o.site);
    Promise.resolve(asked)
      .then(() => {
        typed = "";
        picked = 0;
        return load();
      })
      .catch(failed)
      .finally(() => (doing = null));
  }

  // Searches removed, still offering themselves back, each where it was.
  let gone = $state<Gone<SearchRow>[]>([]);
  const keyOf = (r: SearchRow) => r.key;
  const isGone = (r: SearchRow) => gone.some((g) => g.row.key === r.key);
  const left = (r: SearchRow) => (isGone(r) ? { undo: () => putBack(r.key), end: () => (gone = gone.filter((g) => g.row.key !== r.key)) } : undefined);
  const rows = $derived(withGone(page?.searches.filter((r) => !isQuestion(r)) ?? [], gone, keyOf));
  const visible = $derived(rows.filter((r) => isGone(r) || shownSearches([r], typed).length > 0));
  const sorting = new Sorting("searches", { key: "asked", down: true });
  const lists = $derived(sections(visible, offered.length > 0 || !typed.trim()));
  const matched = $derived(visible.filter((r) => !isGone(r)).length);

  // What went wrong on a row has no place of its own, so a toast.
  function failed(e: unknown) {
    toasts.say("sources", errorText(e), { report: true });
  }

  // Pause and Resume turn the row over in the frame of the click, and the
  // list is read again, so the row moves to the group it now belongs to.
  function pause(r: SearchRow) {
    const paused = !r.paused;
    r.paused = paused;
    api
      .pauseSearch(r.key, paused)
      .then(load)
      .catch((e) => {
        r.paused = !paused;
        failed(e);
      });
  }

  function remove(r: SearchRow) {
    if (!page) return;
    gone = [...gone, { row: r, at: page.searches.filter((x) => !isQuestion(x)).indexOf(r) }];
    api
      .removeSearch(r.key)
      .finally(load)
      .catch((e) => {
        gone = gone.filter((g) => g.row.key !== r.key);
        failed(e);
      });
  }

  function putBack(key: string) {
    api
      .putBackSearch(key)
      .then(load)
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.row.key !== key)));
  }
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Searches" bind:this={here}>
  <div class="bar">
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

  {#if problem}
    <Empty head="Could not read the searches" line={problem} />
  {:else if page}
    <div class="body">
      <div class="over">
        <p class="summary muted">{summary(page, typed, matched)}</p>
        <Find line />
      </div>
      <OpenQuestions open={page.open} searches={page.searches} {now} bind:typed />
      {#if offered.length === 0 && visible.length === 0 && (!typed.trim() || !page.searches.some((r) => isQuestion(r) && shownSearches([r], typed).length > 0))}
        <p class="muted">
          {page.all === 0 && !typed.trim() ? "No searches yet. Type words in the field above, like release notes of Ethereum consensus clients, and press Return." : "No search matches. Try another word."}
        </p>
      {:else}
        {#each lists as list (list.group)}
          <section class="list" aria-label={groups[list.group].label}>
            <h2>{groups[list.group].label}</h2>
            <Table {columns} rows={list.rows} {keyOf} {sorting} {left} says={numbersSaid} bare={list.rows.length === 0}>
              {#snippet room()}
                <button class="quiet bin" tabindex="-1"><Icon name="pause" /></button>
                <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
              {/snippet}
              {#snippet before()}
                {#if list.group === "next"}
                  {#each offered as o, i (o.kind)}
                    {@const on = i === Math.min(picked, offered.length - 1)}
                    {@const busy = doing?.kind === o.kind}
                    <tr class="offer" class:on>
                      <td colspan={columns.length + 1}>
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
                  {#if list.rows.length === 0 && offered.length === 0}
                    <tr class="none">
                      <td colspan={columns.length + 1} class="muted">Nothing is due. The next story you take in writes a search.</td>
                    </tr>
                  {/if}
                {/if}
              {/snippet}
              {#snippet cells(r)}
                {@const mine = ownedByStory(r) || undefined}
                <td class="name">
                  <span class="line words" class:paused={r.paused} data-private={mine}>{nameOf(r)}</span>
                </td>
                <td class="muted"><span class:paused={r.paused}><KindPill kind={kindOf(r)} bind:typed /></span></td>
                <td class="muted num"><span class:paused={r.paused}>{lastCollected(r.asked, now)}</span></td>
                <td class="n num"><span class:paused={r.paused}>{answered(r) ? r.pages : "—"}</span></td>
                <td class="n num"><span class:paused={r.paused}>{r.asked ? r.found : "—"}</span></td>
                <td class="n num" class:good={r.added > 0}><span class:paused={r.paused}>{r.asked ? r.added : "—"}</span></td>
              {/snippet}
              {#snippet acts(r)}
                {#if canPause(r)}
                  <!-- Pause and Resume, the marks of a player, as on
                       Sources. -->
                  <button class="quiet bin shown" data-log={r.paused ? "Resume" : "Pause"} aria-label={actLabel(r.paused ? "Resume" : "Pause", r)} onclick={() => pause(r)}><Icon name={r.paused ? "play" : "pause"} /></button>
                {/if}
                {#if r.way === "yours" || r.way === "built"}
                  <button class="quiet danger bin" data-log="Remove" aria-label={actLabel("Remove", r)} onclick={() => remove(r)}><Icon name="trash" /></button>
                {:else}
                  <!-- The room of a trash can, so every Pause stands in
                       one column. -->
                  <span class="bin-room"></span>
                {/if}
              {/snippet}
              {#snippet under(r)}
                {#if r.failed}
                  <tr class="under"><td colspan={columns.length + 1} class="bad">{r.failed}</td></tr>
                {/if}
              {/snippet}
            </Table>
          </section>
        {/each}
      {/if}
      <div class="last"><Exclusions sites={page.excluded} onchange={load} /></div>
    </div>
  {/if}
</section>

<style>
  /* Under the bar: how many searches on the left, and on the right, under
     its button, how Find sources goes or how it ended. */
  .over {
    flex: none;
    display: flex;
    align-items: baseline;
    gap: var(--gap);
    height: 16px;
    line-height: 16px;
  }

  .over .summary {
    flex: none;
  }

  /* What the field offers for what is typed, rows over the list on its
     card, each one click, the one Return takes highlighted as a picked
     row is, --ink-3. */
  .none td {
    height: 40px;
    font-size: var(--size-s);
  }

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

  /* Each list is a card of its own under its head, as a group of
     Settings is, so Next and Asked read apart, as Tim asked on 13
     December 2026. Two lists stand --edge apart, further than a head
     from its card, as Settings' groups do. */
  .list {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  .list + .list,
  .list + .last {
    margin-top: calc(var(--edge) - var(--gap));
  }

  .last {
    flex: none;
  }

  h2 {
    margin: 0;
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  /* The first line stands in the body, not under the bar as on Sources. */
  .page .body {
    gap: var(--gap);
    padding-top: var(--under-head);
  }

  .summary {
    margin: 0;
    font-size: var(--size-s);
  }

  .words {
    font-weight: 600;
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }

  /* Why the last search failed, under its row, whole, since nothing says
     it on hover. */
  .bad {
    font-size: var(--size-s);
    color: var(--err);
  }

  /* Every word of a paused search is dimmed, and none of its row, whose
     line and buttons stand as every row's do. */
  .paused {
    opacity: 0.5;
  }

  .bin-room {
    width: var(--control-h);
    flex: none;
  }
</style>
