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
  // undo. A search of the user's, added in the field at the top, and one
  // the app comes with are removed with their trash can, and the row
  // says so in its place with Undo. Over the list, the sites the
  // searches leave out, behind one click, see Exclusions, and past eight
  // searches the field that finds one, as in Speaker Trail.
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
  import { added, groupOf, groups, searchLine, shownSearches, summary } from "../lib/searches";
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

  // A search of the user's, typed at the top and added with Enter or
  // Add. What is wrong with it says so under the field, and the field
  // keeps the keyboard.
  let words = $state("");
  let adding = $state(false);
  let addProblem = $state("");
  let field = $state<HTMLInputElement>();
  function add(e: SubmitEvent) {
    e.preventDefault();
    if (adding) return;
    adding = true;
    addProblem = "";
    api
      .addSearch(words)
      .then(() => {
        words = "";
        return load();
      })
      .catch((err) => {
        addProblem = errorText(err);
        field?.focus();
      })
      .finally(() => (adding = false));
  }

  // The field that finds a search, shown past eight searches, or while it
  // holds something. The slash puts the keyboard in it, as on Sources, or
  // in the field that adds when it is not shown.
  let typed = $state("");
  let search = $state<HTMLInputElement>();
  function key(e: KeyboardEvent) {
    if (!findKey(e, keymap.chosen) || e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    e.preventDefault();
    const to = search ?? field;
    to?.focus();
    to?.select();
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
    <form class="add" onsubmit={add} novalidate>
      <input
        bind:this={field}
        bind:value={words}
        type="text"
        aria-label="New search"
        placeholder="release notes of Ethereum consensus clients"
        autocomplete="off"
        disabled={adding}
        class:wrong={!!addProblem}
        title="Words for Exa to search, like the opening of the page you want. The next Find sources asks it first"
        oninput={() => (addProblem = "")}
      />
      <button type="submit" disabled={adding}><Icon name="plus" size={14} />{adding ? "Adding" : "Add"}</button>
    </form>
    <Find />
  </div>

  {#if problem}
    <Empty head="Could not read the searches" line={problem} />
  {:else if page}
    <div class="body">
      {#if addProblem}<p class="problem">{addProblem}</p>{/if}
      <Exclusions sites={page.excluded} onchange={load} />
      {#if page.all === 0 && gone.length === 0}
        <p class="muted">No searches yet. Add one above, like release notes of Ethereum consensus clients.</p>
      {:else}
        {#if page.all > 8 || typed}
          <span class="find">
            <SearchField framed bind:value={typed} bind:field={search} aria-label="Find a search" placeholder="Find a search" />
          </span>
        {/if}
        <p class="summary muted">{summary(page, typed, matched)}</p>
        {#if visible.length === 0}
          <p class="muted">No search matches. Try another word.</p>
        {:else}
          <div class="table">
            <table>
              <tbody>
                {#each visible as r, i (r.key)}
                  {@const left = gone.find((g) => g.row.key === r.key)}
                  {@const group = groupOf(r)}
                  {#if i === 0 || groupOf(visible[i - 1]) !== group}
                    <tr class="head">
                      <th colspan="2" title={groups[group].title}>{groups[group].label}</th>
                    </tr>
                  {/if}
                  {#if left}
                    <tr>
                      <td class="gone" colspan="2">
                        <Removed drain={newsShows} onputback={() => putBack(r.key)} onend={() => (gone = gone.filter((g) => g.row.key !== r.key))} />
                      </td>
                    </tr>
                  {:else}
                    <tr class:paused={r.paused}>
                      <td class="what">
                        <span class="line words" data-private={r.way === "story" ? true : undefined}>{r.words || "A story of a past brief"}</span>
                        <span class="line muted" data-private={r.way === "story" ? true : undefined}
                          >{#if added(r)}<span class="good">{added(r)}</span>{" · "}{/if}{searchLine(r, now)}</span
                        >
                        {#if r.failed}<span class="line note bad" title={r.failed}>{r.failed}</span>{/if}
                      </td>
                      <td class="act">
                        <div class="acts">
                          <button
                            class="replies toggle"
                            title={r.paused ? "Runs take this search again" : "Runs leave this search out until you resume it"}
                            aria-label="{r.paused ? 'Resume' : 'Pause'} {r.words}"
                            onclick={() => pause(r)}>{r.paused ? "Resume" : "Pause"}</button
                          >
                          {#if r.way === "yours" || r.way === "built"}
                            <button
                              class="quiet danger bin"
                              title={r.way === "yours" ? "Remove your search. Runs no longer ask it" : "Remove this search the app comes with. Runs no longer ask it"}
                              aria-label="Remove {r.words}"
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
        {/if}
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

  .add {
    flex: 1;
    min-width: 240px;
    display: flex;
    gap: var(--gap);
  }

  .add input {
    flex: 1;
    min-width: 0;
  }

  .add input.wrong {
    border-color: var(--err);
  }

  .add button {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }

  .problem {
    margin: 0;
    color: var(--err);
    font-size: var(--size-s);
  }

  .find {
    flex: none;
    display: flex;
    max-width: 420px;
  }

  .find > :global(*) {
    flex: 1;
    min-width: 0;
  }

  /* The head of a group, as small as the line under a search, over its
     rows on the card. */
  .head th {
    height: 32px;
    box-sizing: border-box;
    padding: var(--line-w) 16px 0;
    text-align: left;
    font-weight: 600;
    font-size: var(--size-s);
    color: var(--muted);
    box-shadow: inset 0 var(--line-w) var(--line);
  }

  tr:first-child th {
    box-shadow: none;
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
     Speaker Trail says it, which makes the row a line taller. */
  .note {
    font-size: var(--size-s);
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
