<script lang="ts">
  // Tags, the people and organisations the brief tags, a page of its own
  // in the sidebar and not a tab of Sources, since a tag lives another
  // life than a source, as Tim asked on 20 December 2026. It is drawn as
  // Sources is, its bar and tabs from listing.css, and its rows are the
  // app's one table, Table.svelte, so it does all Sources' does:
  // Tags, each a name, its account on X and on Farcaster and when a brief
  // last tagged it, and Suggested, the accounts the app met in the
  // stories of the brief that no tag has yet, with how each came up and
  // in which story. See docs/decisions/2026-12-20-tags-in-the-brief.md
  // and docs/decisions/2026-12-21-tags-suggested-from-what-the-app-reads.md.
  //
  // A row's name and handles are typed over where they stand, and a click
  // with Cmd on a handle opens the account, see Typed.svelte. What is
  // typed over a suggestion stays on it, and only its check adds it. A
  // row's acts are marks alone, as he asked, the trash can last, which
  // removes a tag or turns a suggestion down, and before it on a
  // suggestion the check, which takes it. A row removed, taken or
  // rejected says so in its place with Undo, as a source's does. The
  // field over the list finds a
  // tag, and profile links pasted into it and Return add them, one or a
  // list at once.
  import AddField from "../components/AddField.svelte";
  import Empty from "../components/Empty.svelte";
  import Failed from "../components/Failed.svelte";
  import Icon from "../components/Icon.svelte";
  import KindPill from "../components/KindPill.svelte";
  import Table from "../components/Table.svelte";
  import { shows } from "../lib/shows";
  import Tabs from "../components/Tabs.svelte";
  import Typed from "../components/Typed.svelte";
  import { api, errorText, type AddedTags, type TagField, type TagRow } from "../lib/api";
  import { keepScroll } from "../lib/keepscroll.svelte";
  import { asked, withKind } from "../lib/kindsearch";
  import { pageKey } from "../lib/pagekey";
  import { Sorting } from "../lib/sorting.svelte";
  import { withGone, type Gone } from "../lib/table";
  import { columnsOf, handleSaid, shownTags, taggedSaid, type TagsTab } from "../lib/tags";
  import { tags } from "../lib/tags.svelte";
  import { toasts } from "../lib/toast.svelte";

  const tab = $derived(tags.tab);
  let typed = $state("");
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();
  keepScroll(
    () => typed,
    () => here?.querySelector<HTMLElement>(".body"),
    () => tab,
  );

  $effect(() => {
    void tags.load(true);
  });

  // A row by its key: a tag's id, a suggestion's link.
  const keyOf = (r: TagRow) => (r.id ? `t${r.id}` : r.link);

  // Rows that say what became of them, each where it was, and how to
  // take that back.
  let gone = $state<(Gone<TagRow> & { tab: TagsTab; what: string; undo: () => Promise<void> })[]>([]);
  const goneOf = (r: TagRow) => gone.find((g) => keyOf(g.row) === keyOf(r));
  function left(r: TagRow) {
    const g = goneOf(r);
    return g && { what: g.what, plain: g.what !== "Removed", undo: () => undo(r), end: () => (gone = gone.filter((x) => x !== g)) };
  }

  const listed = $derived(tags.now?.[tab] ?? []);
  const rows = $derived(withGone(listed, gone.filter((g) => g.tab === tab), keyOf));
  const found = $derived(shownTags(rows, typed));
  // The row being typed in stays, whatever its name says by then.
  let typing = $state<string | number | null>(null);
  const visible = $derived(rows.filter((r) => goneOf(r) || keyOf(r) === typing || found.includes(r)));

  const sorting = new Sorting("tags", { key: "name", down: false });
  const columns = $derived(columnsOf(tab));

  const counts = $derived({ tags: tags.now?.tags.length ?? 0, suggested: tags.now?.suggested.length ?? 0 });

  // The slash and Escape, see lib/pagekey.ts.
  function key(e: KeyboardEvent) {
    typed = pageKey(e, { here, field: search, typed });
  }

  // Another tab keeps the words typed, but not the kind asked for: a tag
  // kept has none, so it would show no row.
  function show(t: TagsTab) {
    tags.tab = t;
    const { kind } = asked(typed);
    if (kind) typed = withKind(typed, kind);
  }

  function failed(e: unknown) {
    toasts.say("tags", errorText(e), { report: true });
  }

  function openProfile(network: "x" | "farcaster", handle: string) {
    api.openProfile(network, handle).catch(failed);
  }

  // Undo after a paste takes out the tags it made, and one that was there
  // before, removed or rejected, is that again, with its name.
  function added(r: AddedTags) {
    if (r.added) show("tags");
    void tags.load();
  }
  function undoAdded(r: AddedTags) {
    Promise.all([...r.ids.map((id) => api.forgetTag(id)), ...r.back.map((id) => api.removeTag(id, true))])
      .catch(failed)
      .finally(() => tags.load());
  }

  // A row's act, shown in the row's place with Undo, then the list read.
  function acted(r: TagRow, what: string, act: Promise<unknown>, undo: () => Promise<void>) {
    // The list the row is of, whichever tab shows by now.
    const of: TagsTab = r.id ? "tags" : "suggested";
    const at = (tags.now?.[of] ?? []).findIndex((x) => keyOf(x) === keyOf(r));
    gone = [...gone, { row: r, at: Math.max(0, at), tab: of, what, undo }];
    act.then(() => tags.load()).catch((e) => {
      gone = gone.filter((g) => keyOf(g.row) !== keyOf(r));
      failed(e);
    });
  }
  function remove(r: TagRow) {
    acted(r, "Removed", api.removeTag(r.id, true), () => api.removeTag(r.id, false));
  }
  // A suggestion taken or rejected is a tag the store keeps, whose id
  // Undo forgets, so it is suggested again.
  function decide(r: TagRow, never: boolean) {
    const act = api.addTag(r.link, r.name, never);
    acted(r, never ? "Never suggested again" : "Added to Tags", act, () => act.then((t) => api.forgetTag(t.id)));
  }
  function undo(r: TagRow) {
    const g = gone.find((x) => keyOf(x.row) === keyOf(r));
    if (!g) return;
    g.undo()
      .then(() => tags.load())
      .catch(failed)
      .finally(() => (gone = gone.filter((x) => x !== g)));
  }

  // What is typed over a field of a row, each saved on its own: a tag has
  // it from then on, and a suggestion shows it until its check or its
  // trash can. It ends once the list says it.
  function give(r: TagRow, field: TagField, words: string) {
    return (r.id ? api.editTag(r.id, field, words) : api.editSuggested(r.link, r.name, field, words)).then(() => tags.load());
  }

  $effect(() => shows("tags tab", tab));
  const networks = [
    { field: "x", label: "Handle on X" },
    { field: "farcaster", label: "Name on Farcaster" },
  ] as const;
  const names: [TagsTab, string][] = [
    ["tags", "Tags"],
    ["suggested", "Suggested"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Tags" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: tags.problem && !tags.now ? undefined : counts[value] }))} value={tab} onpick={show} />
    </span>
    <span class="tools">
      <AddField
        bind:typed
        bind:field={search}
        label="Search tags"
        placeholder="Search, or paste profile links"
        one="that account is tagged already"
        many="those accounts are tagged already"
        add={api.addTags}
        {added}
        undo={undoAdded}
      />
    </span>
  </div>
  <p class="run-line"></p>
  {#if !tags.now}
    {#if tags.problem}<Failed head="Could not read the tags" why={tags.problem} again={() => tags.load(true)} report="The tags could not be read" />{/if}
  {:else if rows.length === 0}
    {#if tab === "tags"}
      <Empty head="No tags yet" line="Take one from Suggested, or paste a link to a profile on X or Farcaster into the field above." />
    {:else}
      <Empty head="Nothing suggested" line="Accounts that post, are mentioned, linked or named in the brief's stories show here." />
    {/if}
  {:else}
    <div class="body">
      <Table {columns} rows={visible} {keyOf} {sorting} {left} ontyping={(k) => (typing = k)}>
        {#snippet room()}
          {#if tab === "suggested"}<button class="quiet bin" tabindex="-1"><Icon name="check" /></button>{/if}
          <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
        {/snippet}
        {#snippet cells(r, wrong)}
          <td class="name"><Typed value={r.name} field="Name" label="Name of {r.name}" save={(words) => give(r, "name", words)} {wrong} /></td>
          {#each networks as n (n.field)}
            {@const handle = r[n.field]}
            <td class="muted"
              ><Typed
                value={handle && handleSaid(handle)}
                field={n.label}
                label="{n.label} of {r.name}"
                placeholder={handleSaid("")}
                save={(words) => give(r, n.field, words)}
                open={handle ? () => openProfile(n.field, handle) : undefined}
                {wrong}
              /></td
            >
          {/each}
          {#if tab === "tags"}
            <td class="muted num">{taggedSaid(r.tagged)}</td>
          {:else}
            <td class="muted"><KindPill kind={r.met} bind:typed /></td>
            <td class="muted"><span class="line">{r.from}</span></td>
          {/if}
        {/snippet}
        {#snippet acts(r)}
          {#if tab === "tags"}
            <button class="quiet danger bin" data-log="Remove" aria-label="Remove {r.name}" onclick={() => remove(r)}><Icon name="trash" /></button>
          {:else}
            <button class="quiet bin" data-log="Add" aria-label="Add {r.name} to Tags" onclick={() => decide(r, false)}><Icon name="check" /></button>
            <button class="quiet danger bin" data-log="Never suggest" aria-label="Never suggest {r.name}" onclick={() => decide(r, true)}><Icon name="trash" /></button>
          {/if}
        {/snippet}
      </Table>
    </div>
  {/if}
</section>
