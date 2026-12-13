<script lang="ts">
  // The sites the searches leave out, ported from Speaker Trail's
  // Exclusions: behind one click, each a chip with how many stories of
  // the last run had a post that linked to it, so a site that no longer
  // earns its place shows it. A site is added from the one field at the
  // top of Searches, as Tim picked on 13 December 2026. They are the
  // built-in sites that retell news, sources.Retellers, but those the
  // user removed, and the user's own, see store.Exclusions. A site
  // removed says so in its place with Undo, as a removed row does, see
  // Removed, and Undo puts it back where it stood.
  import Icon from "./Icon.svelte";
  import RunDown from "./RunDown.svelte";
  import { api, errorText, type ExcludedSite } from "../lib/api";
  import { newsShows } from "../lib/removed";
  import { toasts } from "../lib/toast.svelte";

  let { sites, onchange }: { sites: ExcludedSite[]; onchange: () => Promise<void> } = $props();

  let open = $state(false);
  // Sites removed, still offering themselves back, each where it was in
  // the list, and the removal, which gives where it stood among the kept
  // ones, -1 for a built-in one, so Undo pressed at once waits for it.
  let gone = $state<{ site: ExcludedSite; at: number; removal: Promise<number> }[]>([]);

  const shown = $derived.by(() => {
    const list = sites.filter((s) => !gone.some((g) => g.site.site === s.site));
    for (const g of [...gone].sort((a, b) => a.at - b.at)) list.splice(Math.min(g.at, list.length), 0, g.site);
    return list;
  });

  // What goes wrong has no place of its own, so a toast, as on a row of
  // Searches.
  function failed(err: unknown) {
    toasts.say("sources", errorText(err), { report: true });
  }

  function remove(s: ExcludedSite) {
    const removal = api.removeExcluded(s.site);
    gone = [...gone, { site: s, at: sites.indexOf(s), removal }];
    removal.then(onchange).catch((err) => {
      gone = gone.filter((g) => g.site.site !== s.site);
      failed(err);
    });
  }

  function putBack(s: ExcludedSite) {
    const g = gone.find((g) => g.site.site === s.site);
    if (!g) return;
    g.removal
      .then((kept) => api.putBackExcluded(s.site, kept))
      .then(onchange)
      .catch(failed)
      .finally(() => (gone = gone.filter((g) => g.site.site !== s.site)));
  }
</script>

<details class="exclusions" bind:open>
  <summary title="Sites the searches and the stories' own links leave out, because news there is retold, not where it started. Type a site in the field at the top to leave it out too">
    <span class="turn"><Icon name="chevron" size={12} /></span>
    <span class="title">Sites left out</span>
    <span class="muted num">{sites.length}</span>
  </summary>
  <ul class="sites">
    {#each shown as s (s.site)}
      {@const isGone = gone.some((g) => g.site.site === s.site)}
      <li class="site" class:gone={isGone}>
        <span class="name">{s.site}</span>
        {#if isGone}
          <button class="quiet back" title="Leave it out again" onclick={() => putBack(s)}>Undo</button>
          <RunDown drain={newsShows} onend={() => (gone = gone.filter((g) => g.site.site !== s.site))} />
        {:else}
          {#if s.left}<span class="muted num" title="Stories of the last run with a post that linked to it">{s.left}</span>{/if}
          <button class="quiet x" aria-label="Remove {s.site}" title="Remove it from the sites left out. Searches find it again, and Undo leaves it out again" onclick={() => remove(s)}
            ><Icon name="close" size={12} /></button
          >
        {/if}
      </li>
    {/each}
  </ul>
</details>

<style>
  .exclusions {
    flex: none;
  }

  /* The chevron of a disclosure in Finder's list view, pointing right
     while closed and down while open. */
  summary {
    display: flex;
    align-items: center;
    gap: 6px;
    cursor: default;
    list-style: none;
  }

  summary::-webkit-details-marker {
    display: none;
  }

  .turn {
    display: inline-grid;
    color: var(--muted);
  }

  details[open] .turn {
    transform: rotate(90deg);
  }

  .title {
    font-weight: 600;
  }

  details[open] > summary {
    margin-bottom: var(--gap);
  }

  .sites {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 var(--gap);
    padding: 0;
    list-style: none;
  }

  /* Shaped like a chip, but a name with its own button to let it in. */
  .site {
    position: relative;
    overflow: hidden;
    height: var(--control-h);
    box-sizing: border-box;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0 2px 0 var(--control-pad);
    border-radius: 999px;
    border: var(--line-w) solid var(--line);
    background: var(--ink-2);
    font-size: var(--size-s);
  }

  .site.gone {
    background: var(--ink-3);
    color: var(--muted);
  }

  .site.gone .name {
    text-decoration: line-through;
  }

  .x,
  .back {
    height: 22px;
    padding: 0 6px;
    border-radius: 999px;
  }

  .x {
    width: 22px;
    padding: 0;
    display: inline-grid;
    place-items: center;
    color: var(--muted);
  }
</style>
