<script lang="ts">
  // A tag's menu and the @ list, as Tim chose on 20 December 2026, one
  // panel for both: it lies over the draft card, its left and right
  // edges on the card's, under the tag or over it when there is no room
  // under it, and in the email preview the same, narrower, see
  // docs/decisions/2026-12-20-tags-in-the-brief.md.
  //
  // The menu, on a click on a tag: whom it tags, their account on X and
  // on Farcaster, each opening the profile, and Remove tag, which puts
  // the name back. No Change: to tag someone else, remove it and type @.
  // The list, while a handle is typed after an @: the names free to tag,
  // each with its handle, and last a field a profile link is pasted
  // into, which adds the account as a tag. Once the brief tags full, as
  // many as it sends, the list says so and offers nothing, as Tim asked
  // on 21 December 2026. A name typed that cannot be tagged now stands
  // under the ones that can with why, refused, and the menu of a red tag
  // says the same, why, as he missed on 27 December 2026, beside the name
  // and in the red of the tag, as he asked the day after. The keyboard stays where it
  // types, and the arrow keys and Return reach the panel through
  // key, which the field calls. Escape leaves the words, and the panel
  // goes with them, from its field for a link too. A press on a line that
  // only says something leaves the keyboard in the words, and where the
  // panel has the keyboard all the same, Escape closes the panel and never
  // the story under it, as Tim found on 31 December 2026.
  import Icon from "./Icon.svelte";
  import { handleSaid } from "../lib/tags";
  import type { TagRow } from "../lib/api";

  type Row = { kind: "x" | "farcaster" | "remove" } | { kind: "tag"; tag: TagRow } | { kind: "paste" };

  let {
    tag = null,
    items = [],
    refused = [],
    why = "",
    top = null,
    bottom = null,
    left = null,
    narrow = false,
    readonly = false,
    full = 0,
    onopen,
    onremove,
    onpick,
    onpaste,
    onclose,
  }: {
    tag?: TagRow | null;
    items?: TagRow[];
    refused?: { tag: TagRow; why: string }[];
    why?: string;
    top?: number | null;
    bottom?: number | null;
    left?: number | null;
    narrow?: boolean;
    readonly?: boolean;
    full?: number;
    onopen?: (network: "x" | "farcaster", handle: string) => void;
    onremove?: () => void;
    onpick?: (t: TagRow) => void;
    onpaste?: (link: string) => void;
    onclose?: () => void;
  } = $props();

  const rows = $derived.by((): Row[] => {
    if (tag) {
      const r: Row[] = [];
      if (tag.x) r.push({ kind: "x" });
      if (tag.farcaster) r.push({ kind: "farcaster" });
      if (!readonly) r.push({ kind: "remove" });
      return r;
    }
    // A brief that tags all it sends takes no more, by a name or by a
    // link pasted, and the list says so in place of them.
    if (full) return [];
    return [...items.map((t) => ({ kind: "tag" as const, tag: t })), { kind: "paste" as const }];
  });
  // The row the keyboard is on: the first of the list, and none of the
  // menu a click opened until an arrow key is pressed, so Return there
  // still lets go of the words rather than opening a profile.
  let active = $state(-1);
  $effect(() => {
    void items;
    active = tag ? -1 : 0;
  });
  let pasted = $state("");
  let field = $state<HTMLInputElement>();

  function take(r: Row) {
    if (r.kind === "x") onopen?.("x", tag!.x);
    else if (r.kind === "farcaster") onopen?.("farcaster", tag!.farcaster);
    else if (r.kind === "remove") onremove?.();
    else if (r.kind === "tag") onpick?.(r.tag);
    else field?.focus();
  }

  // key takes the arrow keys, Return and Tab while the panel is
  // open, and says whether it took the key.
  export function key(e: KeyboardEvent): boolean {
    if ((e.key === "ArrowDown" || e.key === "ArrowUp") && rows.length === 0) return true;
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      const from = active < 0 ? (e.key === "ArrowDown" ? -1 : 0) : active;
      active = (from + (e.key === "ArrowDown" ? 1 : rows.length - 1)) % rows.length;
      if (rows[active]?.kind === "paste") field?.focus();
      return true;
    }
    if ((e.key === "Enter" || (e.key === "Tab" && !tag)) && active >= 0) {
      const r = rows[active];
      if (r) take(r);
      return true;
    }
    return false;
  }

  function fieldKey(e: KeyboardEvent) {
    e.stopPropagation();
    if (e.key === "Enter") {
      e.preventDefault();
      if (pasted.trim()) onpaste?.(pasted.trim());
    } else if (e.key === "Escape" || e.key === "ArrowUp") {
      e.preventDefault();
      if (e.key === "Escape") {
        // Left before it goes, so its card hears that it was left: WebKit
        // says nothing of a field that is taken away.
        field?.blur();
        onclose?.();
      } else active = Math.max(0, rows.length - 2);
    }
  }

  // The keyboard is let go of before the panel goes, as in fieldKey.
  function panelKey(e: KeyboardEvent) {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    (e.currentTarget as HTMLElement).blur();
    onclose?.();
  }
</script>

<!-- A press anywhere on the panel but its field for a link keeps the
     keyboard in the field typed into, so the caret stays where the tag
     goes, and the app's handOverFocus, which blurs whatever has the
     keyboard on a press elsewhere, never hears a press on the panel: it
     belongs to the words it lies over. -->
<div
  class={["pop panel", { narrow }]}
  role={tag ? "menu" : "listbox"}
  aria-label={tag ? `Tag ${tag.name}` : "Tags"}
  tabindex="-1"
  onpointerdown={(e) => e.stopPropagation()}
  onmousedown={(e) => !(e.target instanceof HTMLInputElement) && e.preventDefault()}
  onkeydown={panelKey}
  style:top={top === null ? null : `${top}px`}
  style:bottom={bottom === null ? null : `${bottom}px`}
  style:left={left === null ? null : `${left}px`}
>
  {#if tag}
    <div class="head"><span class="who">{tag.name}</span>{#if why}<span class="why">{why}</span>{/if}</div>
  {/if}
  {#if !tag && full}
    <div class="row said">The brief tags {full} already</div>
  {/if}
  {#each rows as r, i (i)}
    {#if r.kind === "paste"}
      {#each refused as out (out.tag.id)}
        <div class="row said"><span class="who">{out.tag.name}</span><span class="why">{out.why}</span></div>
      {/each}
      <label class={["row paste", { on: i === active }]}>
        <Icon name="plus" />
        <input bind:this={field} bind:value={pasted} spellcheck="false" placeholder="Paste a profile link" aria-label="Paste a profile link" onfocus={() => (active = i)} onkeydown={fieldKey} />
      </label>
    {:else}
      <button
        class={["row", { on: i === active, remove: r.kind === "remove" }]}
        data-log={r.kind}
        role={tag ? "menuitem" : "option"}
        aria-selected={tag ? undefined : i === active}
        tabindex="-1"
        onmouseenter={() => (active = i)}
        onclick={() => take(r)}
      >
        {#if r.kind === "x"}
          <span class="what">X</span><span class="handle">{handleSaid(tag!.x)}</span><Icon name="out" />
        {:else if r.kind === "farcaster"}
          <span class="what">Farcaster</span><span class="handle">{handleSaid(tag!.farcaster)}</span><Icon name="out" />
        {:else if r.kind === "remove"}
          <span class="what">Remove tag</span>
        {:else if r.kind === "tag"}
          <span class="what">{r.tag.name}</span><span class="handle">{handleSaid(r.tag.handle)}</span>
        {/if}
      </button>
    {/if}
  {/each}
</div>

<style>
  /* Over the card, its edges on the card's own, as a menu of the Mac
     lies over what it belongs to. The rows run from edge to edge, the
     first's highlight from the line under the head and the last's to the
     foot, see A menu's rows run from edge to edge in CLAUDE.md. */
  /* The look is the one panel of app.css, the colour, line, corners and
     shadow the lists of Pick.svelte wear, and a row is Pick's row, as
     tall as a control and lit the same. It is a panel of its own, not
     Pick, because it belongs to a caret in words being typed, which
     keep the keyboard, where Pick belongs to a trigger it takes the
     keyboard into. */
  .pop {
    position: absolute;
    left: calc(-1 * var(--line-w));
    right: calc(-1 * var(--line-w));
    z-index: 5;
    display: flex;
    flex-direction: column;
    overflow: hidden;
    font-size: var(--size-m);
    cursor: default;
  }

  .pop.narrow {
    right: auto;
    width: 260px;
  }

  .head {
    display: flex;
    gap: 8px;
    padding: 8px;
    font-weight: 600;
    border-bottom: var(--line-w) solid var(--line);
  }

  .row {
    all: unset;
    box-sizing: border-box;
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--control-h);
    padding: 0 8px;
    color: var(--text);
    user-select: none;
  }

  .row.on {
    background: var(--row-lit);
  }

  .row.remove {
    border-top: var(--line-w) solid var(--line);
  }

  .row.said {
    color: var(--muted);
  }

  .what,
  .why {
    flex: none;
  }

  .why {
    font-weight: 400;
    color: var(--err);
  }

  /* A long name gives way to why it is refused. */
  .who {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .handle {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
  }

  .paste {
    border-top: var(--line-w) solid var(--line);
    color: var(--muted);
  }

  .paste input {
    flex: 1;
    min-width: 0;
    height: 24px;
    border: 0;
    background: none;
    box-shadow: none;
    padding: 0;
    font: inherit;
    color: var(--text);
  }
</style>
