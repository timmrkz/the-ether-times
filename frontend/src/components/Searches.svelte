<script lang="ts">
  // The Searches tab of Sources, ported from Speaker Trail's Searches
  // screen, as Tim asked on 12 December 2026, see
  // docs/decisions/2026-12-12-an-engine-for-primary-sources.md: every
  // search Find sources asks Exa, in the order the next run takes them,
  // then the others by when they were last asked, then the paused ones,
  // as Go sends them. Each row is the words asked, in bold, and under
  // them what made the search, when it was asked or that the next run
  // asks it, and what it found, with how many of those the user added in
  // green first, and why the last search failed in a line of its own. Pause leaves a search out of the runs and Resume takes
  // it again, each the other's undo. A search of the user's, typed in
  // the field over the page, is removed with its trash can, and the row
  // says so in its place with Undo. Over the list, the sites the
  // searches leave out, behind one click, see Exclusions.
  import Exclusions from "./Exclusions.svelte";
  import Icon from "./Icon.svelte";
  import Removed from "./Removed.svelte";
  import { api, errorText, type SearchesPage, type SearchRow } from "../lib/api";
  import { newsShows } from "../lib/removed";
  import { added, searchLine, shownSearches, summary } from "../lib/searches";

  let {
    page,
    typed,
    onchange,
    onproblem,
  }: { page: SearchesPage; typed: string; onchange: () => Promise<void>; onproblem: (text: string) => void } = $props();

  let now = $state(new Date());
  $effect(() => {
    void page;
    now = new Date();
  });

  // Searches removed, still offering themselves back, each where it was.
  let gone = $state<{ row: SearchRow; at: number }[]>([]);
  const rows = $derived.by(() => {
    const list = page.searches.filter((r) => !gone.some((g) => g.row.key === r.key));
    for (const g of [...gone].sort((a, b) => a.at - b.at)) list.splice(Math.min(g.at, list.length), 0, g.row);
    return list;
  });
  const visible = $derived(rows.filter((r) => gone.some((g) => g.row.key === r.key) || shownSearches([r], typed).length > 0));

  // Pause and Resume turn the row over in the frame of the click, and the
  // list is read again, so the row moves to where the next run puts it.
  function pause(r: SearchRow) {
    const paused = !r.paused;
    r.paused = paused;
    api
      .pauseSearch(r.key, paused)
      .then(onchange)
      .catch((e) => {
        r.paused = !paused;
        onproblem(errorText(e));
      });
  }

  function remove(r: SearchRow) {
    gone = [...gone, { row: r, at: page.searches.indexOf(r) }];
    api
      .removeSearch(r.key)
      .finally(onchange)
      .catch((e) => {
        gone = gone.filter((g) => g.row.key !== r.key);
        onproblem(errorText(e));
      });
  }

  function putBack(key: string) {
    api
      .putBackSearch(key)
      .then(onchange)
      .catch((e) => onproblem(errorText(e)))
      .finally(() => (gone = gone.filter((g) => g.row.key !== key)));
  }
</script>

<div class="body">
  <Exclusions sites={page.excluded} {onchange} />
  {#if page.all === 0 && gone.length === 0}
    <p class="muted">
      No searches yet. Find sources asks Exa where your stories started. Type a search of your own above, like release notes of Ethereum consensus clients, and
      press Enter.
    </p>
  {:else}
    <p class="summary muted">{summary(page)}</p>
    <div class="table">
      <table>
        <tbody>
          {#each visible as r (r.key)}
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
                    {#if r.way === "yours"}
                      <button class="quiet danger bin" title="Remove your search. Runs no longer ask it" aria-label="Remove {r.words}" onclick={() => remove(r)}>
                        <Icon name="trash" />
                      </button>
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
</div>

<style>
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

  .gone {
    padding: var(--line-w) 0 0;
    --card-h: 62px;
  }
</style>
