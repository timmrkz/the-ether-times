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
  // A row's acts are marks alone, as he asked, the pencil to edit, the
  // cross to remove, and on a suggestion the check to take it, the check
  // last. The pencil makes the row's words fields, Return saves and
  // Escape leaves them. A row removed, taken or rejected says so in its
  // place with Undo, as a source's does. The field over the list finds a
  // tag, and profile links pasted into it and Return add them, one or a
  // list at once.
  import Empty from "../components/Empty.svelte";
  import Icon from "../components/Icon.svelte";
  import Info from "../components/Info.svelte";
  import KindPill from "../components/KindPill.svelte";
  import SearchField from "../components/SearchField.svelte";
  import Table from "../components/Table.svelte";
  import Tabs from "../components/Tabs.svelte";
  import { api, errorText, type TagRow } from "../lib/api";
  import { asked, withKind } from "../lib/kindsearch";
  import { pageKey } from "../lib/pagekey";
  import { Sorting } from "../lib/sorting.svelte";
  import { oneLine } from "../lib/sources";
  import { withGone, type Gone } from "../lib/table";
  import { columnsOf, handleSaid, pieces, profileLink, shownTags, taggedSaid, type TagsTab } from "../lib/tags";
  import { tags } from "../lib/tags.svelte";
  import { toasts } from "../lib/toast.svelte";

  const tab = $derived(tags.tab);
  let typed = $state("");
  let problem = $state("");
  let adding = $state(false);
  // The tags the last paste of several links added, which Undo at the
  // field takes back, as on Sources.
  let pasted = $state<number[]>([]);
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  $effect(() => {
    void tags.load();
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
  const visible = $derived(rows.filter((r) => goneOf(r) || found.includes(r)));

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
    editing = null;
    const { kind } = asked(typed);
    if (kind) typed = withKind(typed, kind);
  }

  function failed(e: unknown) {
    toasts.say("tags", errorText(e), { report: true });
  }

  function openProfile(network: "x" | "farcaster", handle: string) {
    api.openProfile(network, handle).catch(failed);
  }

  // Return in the field adds the profiles pasted there, one after the
  // other. A link not added stays in the field with why. Words alone only
  // find, and say so at the field when Return is pressed.
  async function add() {
    if (adding || !typed.trim() || asked(typed).kind) return;
    problem = "";
    if (!pieces(typed).some(profileLink)) {
      problem = "Paste a link to a profile on X or Farcaster";
      return;
    }
    adding = true;
    const ids: number[] = [];
    const stay: string[] = [];
    for (const p of pieces(typed)) {
      try {
        ids.push((await api.addTag(p, "", false)).id);
      } catch (e) {
        stay.push(p);
        problem ||= errorText(e);
      }
    }
    typed = stay.join(" ");
    pasted = ids.length > 1 ? ids : [];
    if (ids.length) show("tags");
    await tags.load();
    adding = false;
  }
  function undoPaste() {
    const ids = pasted;
    pasted = [];
    Promise.all(ids.map((id) => api.forgetTag(id)))
      .catch(failed)
      .finally(() => tags.load());
  }
  // A list of links pasted lands on one line, see oneLine.
  function paste(e: ClipboardEvent) {
    const text = e.clipboardData?.getData("text/plain") ?? "";
    const field = e.currentTarget as HTMLInputElement;
    if (!/[\r\n]/.test(text)) return;
    e.preventDefault();
    field.setRangeText(oneLine(text), field.selectionStart ?? field.value.length, field.selectionEnd ?? field.value.length, "end");
    typed = field.value;
    problem = "";
  }

  // A row's act, shown in the row's place with Undo, then the list read.
  function acted(r: TagRow, what: string, act: Promise<unknown>, undo: () => Promise<void>) {
    const at = listed.findIndex((x) => keyOf(x) === keyOf(r));
    gone = [...gone, { row: r, at: Math.max(0, at), tab, what, undo }];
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
    let id = 0;
    const act = api.addTag(r.link, r.name, never).then((t) => {
      id = t.id;
      if (!never && editing && keyOf(editing.row) === keyOf(r)) return api.editTag(t.id, editing.name, editing.x, editing.farcaster);
    });
    editing = null;
    acted(r, never ? "Never suggested again" : "Added to Tags", act, () => act.then(() => api.forgetTag(id)));
  }
  function undo(r: TagRow) {
    const g = gone.find((x) => keyOf(x.row) === keyOf(r));
    if (!g) return;
    g.undo()
      .then(() => tags.load())
      .catch(failed)
      .finally(() => (gone = gone.filter((x) => x !== g)));
  }

  // The row being edited, its words as typed.
  let editing = $state<{ row: TagRow; name: string; x: string; farcaster: string } | null>(null);
  let wrong = $state("");
  function edit(r: TagRow) {
    editing = { row: r, name: r.name, x: r.x, farcaster: r.farcaster };
    wrong = "";
  }
  function fieldKey(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      editing = null;
    } else if (e.key === "Enter") {
      e.preventDefault();
      save();
    }
  }
  function save() {
    const ed = editing;
    if (!ed) return;
    if (!ed.row.id) {
      decide(ed.row, false);
      return;
    }
    api
      .editTag(ed.row.id, ed.name, ed.x, ed.farcaster)
      .then(() => {
        editing = null;
        return tags.load();
      })
      .catch((e) => (wrong = errorText(e)));
  }
  const focus = (el: HTMLInputElement) => el.focus();

  const names: [TagsTab, string][] = [
    ["tags", "Tags"],
    ["suggested", "Suggested"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Tags" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: counts[value] }))} value={tab} onpick={show} />
    </span>
    <span class="tools">
      <span class="field" class:wrong={!!problem}>
        <SearchField
          framed
          bind:value={typed}
          bind:field={search}
          aria-label="Search tags"
          placeholder="Search, or paste profile links"
          readonly={adding}
          oninput={() => ((problem = ""), (pasted = []))}
          onpaste={paste}
          onkeydown={(e: KeyboardEvent) => e.key === "Enter" && add()}
        >
          {#if adding}<span class="muted">Adding</span>{:else}
            {#if pasted.length}<span class="muted">Added {pasted.length}</span><button class="quiet back" onclick={undoPaste}>Undo</button>{/if}
            {#if problem}<span class="problem">{problem}</span><Info label="Why it was not added" side="left">{problem}</Info>{/if}
          {/if}
        </SearchField>
      </span>
    </span>
  </div>
  <p class="run-line"></p>
  {#if tags.now && rows.length === 0}
    {#if tab === "tags"}
      <Empty head="No tags yet" line="Take one from Suggested, or paste a link to a profile on X or Farcaster into the field above." />
    {:else}
      <Empty head="Nothing suggested" line="Accounts that post, are mentioned, linked or named in the brief's stories show here." />
    {/if}
  {:else if tags.now}
    <div class="body">
      <Table {columns} rows={visible} {keyOf} {sorting} {left}>
        {#snippet room()}
          <button class="quiet bin" tabindex="-1"><Icon name="edit" /></button>
          <button class="quiet bin" tabindex="-1"><Icon name="close" /></button>
          {#if tab === "suggested"}<button class="quiet bin" tabindex="-1"><Icon name="check" /></button>{/if}
        {/snippet}
        {#snippet cells(r)}
          {#if editing && keyOf(editing.row) === keyOf(r)}
            <td class="name edit"><input class="cell" aria-label="Name" bind:value={editing.name} onkeydown={fieldKey} use:focus /></td>
            <td class="edit"><input class="cell" aria-label="Handle on X" placeholder="handle" bind:value={editing.x} onkeydown={fieldKey} /></td>
            <td class="edit"><input class="cell" aria-label="Name on Farcaster" placeholder="name" bind:value={editing.farcaster} onkeydown={fieldKey} /></td>
            <td class="muted rest">{#if wrong}<span class="problem">{wrong}</span>{:else}Return saves, Esc leaves{/if}</td>
          {:else}
            <td class="name"><span class="line selectable">{r.name}</span></td>
            <td class="muted">{#if r.x}<button class="link" onclick={() => openProfile("x", r.x)}>{handleSaid(r.x)}</button>{:else}—{/if}</td>
            <td class="muted">{#if r.farcaster}<button class="link" onclick={() => openProfile("farcaster", r.farcaster)}>{handleSaid(r.farcaster)}</button>{:else}—{/if}</td>
            {#if tab === "tags"}
              <td class="muted num">{taggedSaid(r.tagged)}</td>
            {:else}
              <td class="muted"><KindPill kind={r.met} bind:typed /></td>
              <td class="muted"><span class="line">{r.from}</span></td>
            {/if}
          {/if}
        {/snippet}
        {#snippet acts(r)}
          {#if editing && keyOf(editing.row) === keyOf(r)}
            <button class="quiet bin shown" aria-label="Leave {r.name} as it was" onclick={() => (editing = null)}><Icon name="close" /></button>
            <button class="quiet bin shown" aria-label="Save {r.name}" onclick={save}><Icon name="check" /></button>
          {:else}
            <button class="quiet bin" class:shown={tab === "suggested"} aria-label="Edit {r.name}" onclick={() => edit(r)}><Icon name="edit" /></button>
            {#if tab === "tags"}
              <button class="quiet bin" aria-label="Remove {r.name}" onclick={() => remove(r)}><Icon name="close" /></button>
            {:else}
              <button class="quiet bin shown" aria-label="Never suggest {r.name}" onclick={() => decide(r, true)}><Icon name="close" /></button>
              <button class="quiet bin shown" aria-label="Add {r.name} to Tags" onclick={() => decide(r, false)}><Icon name="check" /></button>
            {/if}
          {/if}
        {/snippet}
      </Table>
    </div>
  {/if}
</section>

<style>
  /* A row's words made fields by its pencil: as tall as the line they
     stand in, so the row keeps its height. */
  .cell {
    box-sizing: border-box;
    width: 100%;
    height: 22px;
    margin: -1px 0;
    padding: 0 6px;
    font: inherit;
  }

  .edit {
    padding-top: calc(var(--line-w) + 10px);
  }

  /* What the keys do while a row is edited takes the columns left. */
  .rest {
    grid-column: 4 / -2;
  }

  .link {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    text-align: left;
  }
</style>
