<script lang="ts">
  // The sites the searches leave out, ported from Speaker Trail's
  // Exclusions: behind one click, each a chip with how many stories of
  // the last run had a post that linked to it, so a site that no longer
  // earns its place shows it, and a field that adds one. They are the
  // built-in sites that retell news, sources.Retellers, but those the
  // user removed, and the user's own, see store.Exclusions. A site
  // removed says so in its place with Undo, as a removed row does, see
  // Removed, and Undo puts it back where it stood.
  import Icon from "./Icon.svelte";
  import RunDown from "./RunDown.svelte";
  import { api, errorText, type ExcludedSite } from "../lib/api";
  import { newsShows } from "../lib/removed";

  let { sites, onchange }: { sites: ExcludedSite[]; onchange: () => Promise<void> } = $props();

  let open = $state(false);
  let typed = $state("");
  let busy = $state(false);
  let problem = $state("");
  let field = $state<HTMLInputElement>();
  // Sites removed, still offering themselves back, each where it was in
  // the list, and the removal, which gives where it stood among the kept
  // ones, -1 for a built-in one, so Undo pressed at once waits for it.
  let gone = $state<{ site: ExcludedSite; at: number; removal: Promise<number> }[]>([]);

  const shown = $derived.by(() => {
    const list = sites.filter((s) => !gone.some((g) => g.site.site === s.site));
    for (const g of [...gone].sort((a, b) => a.at - b.at)) list.splice(Math.min(g.at, list.length), 0, g.site);
    return list;
  });

  function add(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !typed.trim()) return;
    busy = true;
    problem = "";
    api
      .addExcluded(typed)
      .then(() => {
        typed = "";
        return onchange();
      })
      .catch((err) => {
        problem = errorText(err);
        field?.focus();
      })
      .finally(() => (busy = false));
  }

  function remove(s: ExcludedSite) {
    problem = "";
    const removal = api.removeExcluded(s.site);
    gone = [...gone, { site: s, at: sites.indexOf(s), removal }];
    removal.then(onchange).catch((err) => {
      gone = gone.filter((g) => g.site.site !== s.site);
      problem = errorText(err);
    });
  }

  function putBack(s: ExcludedSite) {
    const g = gone.find((g) => g.site.site === s.site);
    if (!g) return;
    g.removal
      .then((kept) => api.putBackExcluded(s.site, kept))
      .then(onchange)
      .catch((err) => (problem = errorText(err)))
      .finally(() => (gone = gone.filter((g) => g.site.site !== s.site)));
  }
</script>

<details class="exclusions" bind:open>
  <summary title="Sites the searches and the stories' own links leave out, because news there is retold, not where it started">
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
  <form class="add" onsubmit={add} novalidate>
    <input bind:this={field} bind:value={typed} type="text" aria-label="Site to leave out" placeholder="coindesk.com" autocomplete="off" disabled={busy}
      class:wrong={!!problem} oninput={() => (problem = "")} />
    <button type="submit" disabled={busy}>{busy ? "Adding" : "Add"}</button>
  </form>
  {#if problem}<p class="problem">{problem}</p>{/if}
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

  .add {
    display: flex;
    gap: var(--gap);
    max-width: 420px;
  }

  .add input {
    flex: 1;
    min-width: 0;
  }

  .add input.wrong {
    border-color: var(--err);
  }

  .problem {
    margin: 6px 0 0;
    color: var(--err);
    font-size: var(--size-s);
  }
</style>
