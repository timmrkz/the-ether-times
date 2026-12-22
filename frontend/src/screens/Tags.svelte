<script lang="ts">
  // Tags, the people and organisations the brief tags, a page of its own
  // in the sidebar and not a tab of Sources, since a tag lives another
  // life than a source, as Tim asked on 20 December 2026. It is drawn as
  // Sources is, its bar, tabs and table from listing.css, as he asked:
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
  // tag, and a profile link pasted into it and Return add one.
  import Empty from "../components/Empty.svelte";
  import Icon from "../components/Icon.svelte";
  import Info from "../components/Info.svelte";
  import Removed from "../components/Removed.svelte";
  import SearchField from "../components/SearchField.svelte";
  import { shows } from "../lib/shows";
  import Tabs from "../components/Tabs.svelte";
  import { api, errorText, type TagRow } from "../lib/api";
  import { asleep, findKey, keysElsewhere } from "../lib/keys";
  import { keymap } from "../lib/keymap.svelte";
  import { newsShows } from "../lib/removed";
  import { tracks } from "../lib/sources";
  import { handleSaid, metSaid, profileLink, taggedSaid } from "../lib/tags";
  import { tags } from "../lib/tags.svelte";
  import { toasts } from "../lib/toast.svelte";

  type Tab = "tags" | "suggested";
  let tab = $state<Tab>("tags");
  let typed = $state("");
  let problem = $state("");
  let adding = $state(false);
  let here = $state<HTMLElement>();
  let search = $state<HTMLInputElement>();

  $effect(() => {
    void tags.load();
  });

  // A row by its key: a tag's id, a suggestion's link.
  const keyOf = (r: TagRow) => (r.id ? `t${r.id}` : r.link);

  // Rows that say what became of them, each where it was, and how to
  // take that back.
  let gone = $state<{ row: TagRow; at: number; tab: Tab; what: string; undo: () => Promise<void> }[]>([]);

  const listed = $derived(tab === "tags" ? tags.now?.tags ?? [] : tags.now?.suggested ?? []);
  const rows = $derived.by(() => {
    const list = listed.filter((r) => !gone.some((g) => keyOf(g.row) === keyOf(r)));
    for (const g of gone.filter((g) => g.tab === tab).sort((a, b) => a.at - b.at)) list.splice(Math.min(g.at, list.length), 0, g.row);
    return list;
  });
  const words = $derived(typed.trim().toLowerCase());
  const visible = $derived(
    profileLink(typed) || !words
      ? rows
      : rows.filter((r) => gone.some((g) => keyOf(g.row) === keyOf(r)) || [r.name, r.x, r.farcaster, r.from].some((w) => w.toLowerCase().includes(words))),
  );

  const columns = $derived<{ key: string; label: string; share: number; least?: number; fit?: boolean }[]>(
    tab === "tags"
      ? [
          { key: "name", label: "Name", share: 34, least: 10 },
          { key: "x", label: "X", share: 22, least: 8 },
          { key: "farcaster", label: "Farcaster", share: 22, least: 8 },
          { key: "tagged", label: "Last tagged", share: 22, fit: true },
        ]
      : [
          { key: "name", label: "Name", share: 24, least: 10 },
          { key: "x", label: "X", share: 18, least: 8 },
          { key: "farcaster", label: "Farcaster", share: 18, least: 8 },
          { key: "from", label: "From the story", share: 40, least: 12 },
        ],
  );

  const counts = $derived({ tags: tags.now?.tags.length ?? 0, suggested: tags.now?.suggested.length ?? 0 });

  // The slash puts the keyboard in the field, as on Sources.
  function key(e: KeyboardEvent) {
    if (e.defaultPrevented || keysElsewhere() || asleep(here) || !findKey(e, keymap.chosen)) return;
    e.preventDefault();
    search?.focus();
    search?.select();
  }

  function failed(e: unknown) {
    toasts.say("tags", errorText(e), { report: true });
  }

  function openProfile(network: "x" | "farcaster", handle: string) {
    api.openProfile(network, handle).catch(failed);
  }

  // Return in the field adds the profile pasted there. Words alone only
  // find, and say so at the field when Return is pressed.
  function add() {
    if (adding || !typed.trim()) return;
    if (!profileLink(typed)) {
      problem = "Paste a link to a profile on X or Farcaster";
      return;
    }
    adding = true;
    api
      .addTag(typed, "", false)
      .then(() => {
        typed = "";
        tab = "tags";
        return tags.load();
      })
      .catch((e) => (problem = errorText(e)))
      .finally(() => (adding = false));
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

  $effect(() => shows("tags tab", tab));
  const names: [Tab, string][] = [
    ["tags", "Tags"],
    ["suggested", "Suggested"],
  ];
</script>

<svelte:window onkeydown={key} />

<section class="page listing" aria-label="Tags" bind:this={here}>
  <div class="bar">
    <span class="tabs">
      <Tabs tabs={names.map(([value, label]) => ({ value, label, count: counts[value] }))} value={tab} onpick={(t) => ((tab = t), (editing = null))} />
    </span>
    <span class="tools">
      <span class="field" class:wrong={!!problem}>
        <SearchField
          framed
          bind:value={typed}
          bind:field={search}
          aria-label="Search tags"
          placeholder="Search, or paste a profile link"
          readonly={adding}
          oninput={() => (problem = "")}
          onkeydown={(e: KeyboardEvent) => e.key === "Enter" && add()}
        >
          {#if adding}<span class="muted">Adding</span>{:else if problem}<span class="problem">{problem}</span><Info label="Why it was not added" side="left">{problem}</Info>{/if}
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
      <div class="table">
        <div class="across">
          <table style:--cols={tracks(columns)}>
            <thead>
              <tr>
                {#each columns as c (c.key)}<th>{c.label}</th>{/each}
                <th class="act"><span class="hidden">Acts</span></th>
              </tr>
              <!-- The marks every row offers, none shown, so their column
                   keeps its width. -->
              <tr class="room" aria-hidden="true" inert>
                <td class="act">
                  <div class="acts">
                    <button class="quiet bin" tabindex="-1"><Icon name="edit" /></button>
                    <button class="quiet bin" tabindex="-1"><Icon name="close" /></button>
                    {#if tab === "suggested"}<button class="quiet bin" tabindex="-1"><Icon name="check" /></button>{/if}
                  </div>
                </td>
              </tr>
            </thead>
            <tbody>
              {#each visible as r (keyOf(r))}
                {@const left = gone.find((g) => keyOf(g.row) === keyOf(r))}
                {#if left}
                  <tr>
                    <td class="gone" colspan={columns.length + 1}>
                      <Removed plain={left.what !== "Removed"} what={left.what} drain={newsShows} onputback={() => undo(r)} onend={() => (gone = gone.filter((g) => g !== left))} />
                    </td>
                  </tr>
                {:else if editing && keyOf(editing.row) === keyOf(r)}
                  <tr class="editing">
                    <td class="name"><input class="cell" aria-label="Name" bind:value={editing.name} onkeydown={fieldKey} use:focus /></td>
                    <td><input class="cell" aria-label="Handle on X" placeholder="handle" bind:value={editing.x} onkeydown={fieldKey} /></td>
                    <td><input class="cell" aria-label="Name on Farcaster" placeholder="name" bind:value={editing.farcaster} onkeydown={fieldKey} /></td>
                    <td class="muted">{#if wrong}<span class="problem">{wrong}</span>{:else}Return saves, Esc leaves{/if}</td>
                    <td class="act">
                      <div class="acts">
                        <button class="quiet bin shown" aria-label="Leave {r.name} as it was" onclick={() => (editing = null)}><Icon name="close" /></button>
                        <button class="quiet bin shown" aria-label="Save {r.name}" onclick={save}><Icon name="check" /></button>
                      </div>
                    </td>
                  </tr>
                {:else}
                  <tr>
                    <td class="name">
                      <span class="line selectable">{r.name}</span>
                    </td>
                    <td class="muted">{#if r.x}<button class="link" onclick={() => openProfile("x", r.x)}>{handleSaid(r.x)}</button>{:else}—{/if}</td>
                    <td class="muted">{#if r.farcaster}<button class="link" onclick={() => openProfile("farcaster", r.farcaster)}>{handleSaid(r.farcaster)}</button>{:else}—{/if}</td>
                    {#if tab === "tags"}
                      <td class="muted num">{taggedSaid(r.tagged)}</td>
                    {:else}
                      <td class="muted"><span class="line">{metSaid(r)}</span></td>
                    {/if}
                    <td class="act">
                      <div class="acts">
                        <button class="quiet bin" class:shown={tab === "suggested"} aria-label="Edit {r.name}" onclick={() => edit(r)}><Icon name="edit" /></button>
                        {#if tab === "tags"}
                          <button class="quiet bin" aria-label="Remove {r.name}" onclick={() => remove(r)}><Icon name="close" /></button>
                        {:else}
                          <button class="quiet bin shown" aria-label="Never suggest {r.name}" onclick={() => decide(r, true)}><Icon name="close" /></button>
                          <button class="quiet bin shown" aria-label="Add {r.name} to Tags" onclick={() => decide(r, false)}><Icon name="check" /></button>
                        {/if}
                      </div>
                    </td>
                  </tr>
                {/if}
              {/each}
            </tbody>
          </table>
        </div>
      </div>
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

  .editing td {
    padding-top: calc(var(--line-w) + 10px);
  }

  .link {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    text-align: left;
  }
</style>
