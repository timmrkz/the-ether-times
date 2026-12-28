<script lang="ts">
  // The sites the searches leave out, the last tab of Searches, a row
  // each in the app's one table, as every list has been there since 24
  // December 2026. A site is added from the one field at the top. They
  // are the built-in sites that retell news, sources.Retellers, but those
  // the user removed, and the user's own, see store.Exclusions. A site
  // removed says so in its place with Undo, which puts it back where it
  // stood.
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  import Table from "./Table.svelte";
  import { api, errorText, type ExcludedSite } from "../lib/api";
  import { shownSites, siteColumns } from "../lib/searches";
  import { Sorting } from "../lib/sorting.svelte";
  import { withGone, type Gone } from "../lib/table";
  import { toasts } from "../lib/toast.svelte";

  let { sites, typed, onchange, before }: { sites: ExcludedSite[]; typed: string; onchange: () => Promise<void>; before?: Snippet } = $props();

  // Sites removed, still offering themselves back, each where it was in
  // the list, and the removal, which gives where it stood among the kept
  // ones, -1 for a built-in one, so Undo pressed at once waits for it.
  let gone = $state<(Gone<ExcludedSite> & { removal: Promise<number> })[]>([]);
  const keyOf = (s: ExcludedSite) => s.site;
  const goneOf = (s: ExcludedSite) => gone.find((g) => g.row.site === s.site);
  const end = (s: ExcludedSite) => (gone = gone.filter((g) => g.row.site !== s.site));
  const left = (s: ExcludedSite) => (goneOf(s) ? { undo: () => putBack(s), end: () => end(s) } : undefined);
  const rows = $derived(withGone(sites, gone, keyOf).filter((s) => goneOf(s) || shownSites([s], typed).length > 0));
  const sorting = new Sorting("sites left out", { key: "site", down: false });

  // What goes wrong has no place of its own, so a toast, as on every row
  // of Searches.
  function failed(err: unknown) {
    toasts.say("sources", errorText(err), { report: true });
  }

  function remove(s: ExcludedSite) {
    const removal = api.removeExcluded(s.site);
    gone = [...gone, { row: s, at: sites.indexOf(s), removal }];
    removal.then(onchange).catch((err) => {
      end(s);
      failed(err);
    });
  }

  function putBack(s: ExcludedSite) {
    goneOf(s)
      ?.removal.then((kept) => api.putBackExcluded(s.site, kept))
      .then(onchange)
      .catch(failed)
      .finally(() => end(s));
  }
</script>

<Table columns={siteColumns} {rows} {keyOf} {sorting} {typed} {left} {before} bare={!!before && rows.length === 0}>
  {#snippet room()}
    <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
  {/snippet}
  {#snippet cells(s)}
    <td class="name"><span class="line">{s.site}</span></td>
  {/snippet}
  {#snippet acts(s)}
    <button class="quiet danger bin" data-log="Remove" aria-label="Remove {s.site}" onclick={() => remove(s)}><Icon name="trash" /></button>
  {/snippet}
</Table>
