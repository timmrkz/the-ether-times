<script lang="ts">
  // Searches, a page of its own in the sidebar as in Speaker Trail, as
  // Tim asked on 13 December 2026, ported from its Searches screen, see
  // docs/decisions/2026-12-12-an-engine-for-primary-sources.md: every
  // search Find sources asks Exa, as Go sends them, in groups, each under
  // its head: what the next run asks, in its order, those asked before,
  // the newest first, those waiting for a run with room, then the
  // paused. Each row is the words asked, in bold, and under them what
  // made the search, when it was asked or that the next run asks it, and
  // what it found, with how many of those the user added in green first,
  // and why the last search failed in a line of its own. Pause leaves a
  // search out of the runs and Resume takes it again, each the other's
  // undo. A search of the user's, added from the one field at the top,
  // and one the app comes with are removed with their trash can, and the
  // row says so in its place with Undo. Over the list, the sites the
  // searches leave out, behind one click, see Exclusions. The one field
  // finds a search and adds one, or leaves a site out, as Tim picked on
  // 13 December 2026, so the page has one field, not three.
  import Empty from "../components/Empty.svelte";
  import Exclusions from "../components/Exclusions.svelte";
  import Find from "../components/Find.svelte";
  import Icon from "../components/Icon.svelte";
  import Removed from "../components/Removed.svelte";
  import SearchField from "../components/SearchField.svelte";
  import { api, errorText, type SearchesPage, type SearchRow } from "../lib/api";
  import { collecting } from "../lib/collecting.svelte";
  import { finding } from "../lib/finding.svelte";
  import { asleep, findKey, keysElsewhere } from "../lib/keys";
  import { keymap } from "../lib/keymap.svelte";
  import { newsShows } from "../lib/removed";
  import { actLabel, added, groups, offers, ownedByStory, searchLine, sections, shownSearches, summary, type Offer } from "../lib/searches";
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
  let picked = $state(0);
  let doing = $state<Offer | null>(null);
  const offered = $derived(page ? offers(page.searches, page.excluded.map((e) => e.site), typed) : []);
  function key(e: KeyboardEvent) {
    if (!findKey(e, keymap.chosen) || e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    e.preventDefault();
    search?.focus();
    search?.select();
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
  let gone = $state<{ row: SearchRow; at: number }[]>([]);
  const rows = $derived.by(() => {
    if (!page) return [];
    const list = page.searches.filter((r) => !gone.some((g) => g.row.key === r.key));
    for (const g of [...gone].sort((a, b) => a.at - b.at)) list.splice(Math.min(g.at, list.length), 0, g.row);
    return list;
  });
  const visible = $derived(rows.filter((r) => gone.some((g) => g.row.key === r.key) || shownSearches([r], typed).length > 0));
  const lists = $derived(sections(visible, offered.length > 0 || !typed.trim()));
  const matched = $derived(visible.filter((r) => !gone.some((g) => g.row.key === r.key)).length);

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
    gone = [...gone, { row: r, at: page.searches.indexOf(r) }];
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

<section class="page" aria-label="Searches" bind:this={here}>
  <div class="bar">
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
    <Find />
  </div>

  {#if problem}
    <Empty head="Could not read the searches" line={problem} />
  {:else if page}
    <div class="body">
      <div class="under">
        <p class="summary muted">{summary(page, typed, matched)}</p>
        <Find line />
      </div>
      <Exclusions sites={page.excluded} onchange={load} />
      {#if offered.length === 0 && visible.length === 0}
        <p class="muted">
          {page.all === 0 && !typed.trim() ? "No searches yet. Type words in the field above, like release notes of Ethereum consensus clients, and press Return." : "No search matches. Try another word."}
        </p>
      {:else}
        {#each lists as list (list.group)}
          <section class="list" aria-label={groups[list.group].label}>
            <h2>{groups[list.group].label}</h2>
            <div class="table">
              <table>
                <tbody>
                  {#if list.group === "next"}
                    {#each offered as o, i (o.kind)}
                      {@const on = i === Math.min(picked, offered.length - 1)}
                      {@const busy = doing?.kind === o.kind}
                      <tr class="offer" class:on>
                        <td colspan="2">
                          <button class="offer-act item" disabled={!!doing} onclick={() => take(o)}>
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
                        <td colspan="2" class="muted">Nothing is due. A search asked comes back once 20 briefs have gone out.</td>
                      </tr>
                    {/if}
                  {/if}
                  {#each list.rows as r (r.key)}
                    {@const left = gone.find((g) => g.row.key === r.key)}
                    {#if left}
                      <tr>
                        <td class="gone" colspan="2">
                          <Removed drain={newsShows} onputback={() => putBack(r.key)} onend={() => (gone = gone.filter((g) => g.row.key !== r.key))} />
                        </td>
                      </tr>
                    {:else}
                      <tr class:paused={r.paused}>
                        <td class="what">
                          <span class="line words" data-private={ownedByStory(r) || undefined}>{r.words || "A story of a past brief"}</span>
                          <span class="line muted" data-private={ownedByStory(r) || undefined}
                            >{#if added(r)}<span class="good">{added(r)}</span>{" · "}{/if}{searchLine(r, now)}</span
                          >
                          {#if r.failed}<span class="line note bad">{r.failed}</span>{/if}
                        </td>
                        <td class="act">
                          <div class="acts">
                            <!-- Pause and Resume, the marks of a player,
                                 as on Sources. -->
                            <button
                              class="quiet bin toggle"
                              aria-label={actLabel(r.paused ? "Resume" : "Pause", r)}
                              onclick={() => pause(r)}><Icon name={r.paused ? "play" : "pause"} /></button
                            >
                            {#if r.way === "yours" || r.way === "built"}
                              <button
                                class="quiet danger bin"
                                aria-label={actLabel("Remove", r)}
                                onclick={() => remove(r)}
                              >
                                <Icon name="trash" />
                              </button>
                            {:else}
                              <!-- The room of a trash can, so every Pause
                                   stands in one column. -->
                              <span class="bin-room"></span>
                            {/if}
                          </div>
                        </td>
                      </tr>
                    {/if}
                  {/each}
                </tbody>
              </table>
            </div>
          </section>
        {/each}
      {/if}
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

  /* The bar over the page, as Sources' and Today's: --head-h, --edge from
     the app's edge on both sides. The field that adds takes the room
     Find leaves, as Sources' search does. */
  .bar {
    flex: none;
    height: var(--head-h);
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--edge);
  }

  /* The one field takes the room Find leaves, as Sources' search does. */
  .field {
    flex: 1;
    min-width: 0;
    display: flex;
  }

  /* Under the bar: how many searches on the left, and on the right, under
     its button, how Find sources goes or how it ended. */
  .under {
    flex: none;
    display: flex;
    align-items: baseline;
    gap: var(--gap);
    height: 16px;
    line-height: 16px;
  }

  .under .summary {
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
    max-width: 0;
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

  .list + .list {
    margin-top: calc(var(--edge) - var(--gap));
  }

  h2 {
    margin: 0;
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  .body {
    flex: 1;
    min-height: 0;
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    padding: var(--under-head) var(--edge) var(--edge);
  }

  .summary {
    margin: 0;
    font-size: var(--size-s);
  }

  /* The app's one card, as Sources' table is. */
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

  /* Two lines a row, as Suggested's: its line and 62 px under it, two
     lines of 20 px and 11 px over and under them, on whole pixels. The
     first row has no line over it, since nothing stands over it. */
  td {
    height: 63px;
    box-sizing: border-box;
    padding: var(--line-w) 16px 0;
    line-height: 20px;
    box-shadow: inset 0 var(--line-w) var(--line);
    white-space: nowrap;
  }

  tr:first-child td {
    box-shadow: none;
  }

  .what {
    max-width: 0;
    width: 100%;
  }

  .line {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .words {
    font-weight: 600;
  }

  .line.muted {
    font-size: var(--size-s);
  }

  .good {
    color: var(--ok);
    font-weight: 600;
  }

  /* Why the last search failed, a line of its own under the row, as
     Speaker Trail says it, which makes the row a line taller. It wraps
     to say all of it, since nothing says it on hover. */
  .note {
    font-size: var(--size-s);
    white-space: normal;
  }

  .bad {
    color: var(--err);
  }

  .paused .what {
    opacity: 0.5;
  }

  .act {
    width: 1%;
    padding: var(--line-w) 5px 0 0;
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

  /* Pause stands in every row, as in Speaker Trail, and the trash can
     shows on hover, as on Sources. */
  tr:hover .act button,
  .act button:focus-visible,
  .act button.toggle {
    visibility: visible;
  }

  .bin-room {
    width: var(--control-h);
    flex: none;
  }

  .gone {
    padding: var(--line-w) 0 0;
    --card-h: 62px;
  }
</style>
