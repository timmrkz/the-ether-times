<script lang="ts" generics="R">
  // The app's one table, which Sources, Searches and Tags draw their rows
  // in, as Tim asked on 22 December 2026: "make sure that all tables have
  // the same functionality". Tags had copied the look of Sources' table,
  // its stylesheet, and none of what it did. So what a table does is here
  // and in lib/table.ts, and a page gives only its columns and what its
  // cells show:
  //
  // A click on a column's head sorts by it, once more turns it round, and
  // the chevron beside the head says which way, as in Finder's list view.
  // Every column has its share of the width, given once, so nothing a row
  // says moves another column or pushes the row's buttons out of the
  // table, and a window too narrow for them scrolls it under the row's
  // name, which stays. A row removed or moved says so in its place, where
  // the sort puts it, with Undo. Words of a row that can be fixed are
  // typed over where they stand, Typed.svelte, and why they were refused
  // is said under the row. A row's buttons show while the pointer is
  // on it, in a column that keeps the room of every button the page's rows
  // offer, so narrowing the rows moves no column. The look is listing.css.
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Removed from "./Removed.svelte";
  import { newsShows } from "../lib/removed";
  import type { Sorting } from "../lib/sorting.svelte";
  import { inOrder, sorted, tracks, type Column } from "../lib/table";

  // What a row that was removed or moved says in its place, what undoes
  // it and what happens once its time ran out. plain for one only moved.
  type Left = { what?: string; plain?: boolean; undo: () => void; end: () => void };

  let {
    columns,
    rows,
    keyOf,
    of,
    sorting,
    start,
    left,
    cells,
    acts,
    room,
    before,
    under,
    says = "",
    asks,
    ontyping,
    typed = "",
    tall = false,
    bare = false,
  }: {
    // The columns, the row's name first.
    columns: Column<R>[];
    rows: R[];
    keyOf: (r: R) => string | number;
    // What a row is to the app's log, like source 12, for a press on it,
    // where its buttons do not say it. See controlOf in lib/said.ts.
    of?: (r: R) => string;
    // The page's sort, and the column this table falls to when it has
    // none of the one chosen, its first when none is named.
    sorting: Sorting;
    start?: string;
    left: (r: R) => Left | undefined;
    // The cells of a row, a td for each column, and its buttons. A cell's
    // Typed says what was wrong with its words through wrong, by its name.
    cells: Snippet<[R, (field: string, why: string) => void]>;
    // The row being typed in, by its key, until the keyboard and the
    // pointer have left the rows, so a page's search keeps it shown.
    ontyping?: (key: string | number | null) => void;
    acts: Snippet<[R]>;
    // The buttons every row on the page offers, widest first.
    room: Snippet;
    // Rows of the page's own over the others, a td across all of them.
    before?: Snippet;
    // What opens under a row, a tr.under of its own.
    under?: Snippet<[R]>;
    // What the numbers count, behind the info mark in the table's corner.
    says?: string;
    // Whether a row has an info mark of its own.
    asks?: (r: R) => boolean;
    // What the page's search says, since other words give other rows.
    typed?: string;
    // Rows of two lines, and a table with no rows to sort, without heads.
    tall?: boolean;
    bare?: boolean;
  } = $props();

  const sort = $derived(sorting.on(columns, start));
  const fresh = $derived(sorted(rows, columns, sort));

  // The rows stay where they are from the moment one is typed in or a
  // button of one is pressed until both the keyboard and the pointer have
  // left them, and only then are sorted again. A row that moved as its
  // name was saved took the keyboard out of its next field, and its check
  // out from under the press on it, so neither did what the person meant,
  // and a source paused in a list sorted by health would go from under the
  // pointer. Other words in the search give another list, which is sorted
  // from the start.
  let held = $state.raw<{ keys: (string | number)[]; typed: string } | null>(null);
  const shown = $derived(held?.typed === typed ? inOrder(fresh, held.keys, keyOf) : fresh);
  function stay() {
    if (held?.typed !== typed) held = { keys: shown.map(keyOf), typed };
  }
  let body = $state<HTMLElement>();
  function hold(e: FocusEvent, r: R) {
    if (!(e.target instanceof HTMLInputElement)) return;
    stay();
    ontyping?.(keyOf(r));
  }
  // The button last pressed with the pointer, none for one pressed with
  // the keyboard, whose click counts no press of a mouse.
  let pressed: Element | null = null;
  function press(e: MouseEvent) {
    const button = (e.target as Element).closest(".act button");
    if (!button) return;
    pressed = e.detail > 0 ? button : null;
    stay();
  }
  function release() {
    if (!held) return;
    held = null;
    ontyping?.(null);
  }
  // The window losing the keyboard leaves it in the field, so that is no
  // leaving. A button pressed with the pointer keeps the focus in Chromium
  // and not in WebKit, and is no place the keyboard is at, so there the
  // pointer leaving decides alone.
  const within = (to: EventTarget | null = null) =>
    !!body && (body.contains(to as Node | null) || (body.contains(document.activeElement) && document.activeElement !== pressed));

  // Why the words typed over a row were refused, by the row's key and the
  // field's name.
  let wrongs = $state<Record<string | number, Record<string, string>>>({});
  function wrong(key: string | number, field: string, why: string) {
    const { [field]: _, ...rest } = wrongs[key] ?? {};
    if (why) rest[field] = why;
    if (Object.keys(rest).length) wrongs[key] = rest;
    else delete wrongs[key];
  }
  // Whether Cmd is held, when a click on a row's words opens what they
  // lead to, so they show it. One listener for the table, not one a field.
  let cmd = $state(false);
</script>

<svelte:window
  onkeydowncapture={(e) => (cmd = e.metaKey)}
  onkeyupcapture={(e) => (cmd = e.metaKey)}
  onpointermovecapture={(e) => (cmd = e.metaKey)}
  onblur={() => (cmd = false)}
/>

<div class={["table", { cmd }]}>
  <div class="across">
    <table class={{ tall, bare }} style:--cols={tracks(columns)}>
      <thead>
        {#if !bare}
          <tr>
            {#each columns as c (c.key)}
              <th class={{ n: c.n }} aria-sort={sort.key === c.key ? (sort.down ? "descending" : "ascending") : undefined}
                ><button class={["sort", { on: sort.key === c.key }]} onclick={() => (release(), sorting.by(c, sort))}
                  ><span class="words">{c.label}</span><span class="way"><Icon name={sort.key === c.key && sort.down ? "descending" : "ascending"} size={12} /></span></button
                ></th
              >
            {/each}
            <!-- What the numbers count, said once in the head of the
                 buttons' column rather than in every head, while the
                 pointer is on the table, as Tim asked on 14 December
                 2026. It scrolls with the heads, so it never lies over
                 one. -->
            <th class="act"
              >{#if says}<span class="ask corner"><Info label="About the numbers" side="left">{says}</Info></span>{/if}<span class="hidden">Acts</span></th
            >
          </tr>
        {/if}
        <!-- The buttons every row on the page offers, none of them shown,
             so their column keeps its width whichever rows are shown, and
             picking a kind moves no column. -->
        <tr class="room" aria-hidden="true" inert>
          <td class="act"><div class="acts">{@render room()}</div></td>
        </tr>
      </thead>
      <tbody
        bind:this={body}
        onfocusout={(e) => !within(e.relatedTarget) && !body?.matches(":hover") && release()}
        onpointerleave={() => !within() && release()}
        onclickcapture={press}
      >
        {@render before?.()}
        {#each shown as r (keyOf(r))}
          {const gone = $derived(left(r))}
          {#if gone}
            <tr>
              <td class="gone" colspan={columns.length + 1}>
                <Removed plain={gone.plain} what={gone.what} drain={newsShows} onputback={gone.undo} onend={gone.end} />
              </td>
            </tr>
          {:else}
            <tr class={{ asks: asks?.(r) }} data-of={of?.(r)} onfocusin={(e) => hold(e, r)}>
              {@render cells(r, (field, why) => wrong(keyOf(r), field, why))}
              <td class="act"><div class="acts">{@render acts(r)}</div></td>
            </tr>
            {#if wrongs[keyOf(r)]}
              <tr class="under"><td colspan={columns.length + 1} class="bad"><span role="alert">{Object.values(wrongs[keyOf(r)]).join(". ")}</span></td></tr>
            {/if}
            {@render under?.(r)}
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
</div>
