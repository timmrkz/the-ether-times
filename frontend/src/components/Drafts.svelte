<script lang="ts">
  import { untrack } from "svelte";
  import { api, errorText, type DraftCard, type TagRow } from "../lib/api";
  import { cardNames, live, numberedCard } from "../lib/brief";
  import { afterRest } from "../lib/rest";
  import { mark, rangeOf, tagged, tagIn } from "../lib/tagmark";
  import { findTags, offered, typing, type TagSpan } from "../lib/tags";
  import { tags } from "../lib/tags.svelte";
  import TagPop from "./TagPop.svelte";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";

  // The drafts of a story as cards, two side by side, as the spec's Story
  // and the mockup's story pane draw them, or one under the other in a
  // pane too narrow for two: a click on a card puts it in
  // the brief, and the card picked is edited in place, its headline and
  // its blurb typed into where they stand. What is typed is Tim's own
  // wording, kept as typed and never overwritten by a redraft, see
  // internal/review's Edit. It stays on the card it was typed into, as
  // Yours, and the card's switch puts the model's Original back and his
  // words again, see review.Cards. V picks the next card, a number key
  // the card of that number, E puts the keyboard in the picked one, see
  // Today.
  //
  // A story with no drafts yet shows the cards they will stand in,
  // waiting, as many as Settings' count, so the pane shows where the
  // drafts will stand from the start: they say Not drafted yet, and
  // Drafting while the model writes, breathing, `.breathing` in app.css,
  // as Tim asked on 17 December 2026 in place of the rule along their
  // foot. How far the work has come is said once, on the button that
  // started it. The headline over them goes when the drafts come, since
  // each draft has its own.
  //
  // Every card shows what a story says, so the pane around it is
  // data-private.
  let {
    id: given,
    cards,
    waiting = 0,
    drafting = false,
    stopping = false,
  }: { id: string; cards: DraftCard[]; waiting?: number; drafting?: boolean; stopping?: boolean } = $props();
  const id = untrack(() => given);

  const names = $derived(cardNames(cards));
  // The card typed into: the one being edited while that lasts, even
  // once Go says Tim's own wording is picked, so the field keeps its
  // place under the hand, and the picked one otherwise.
  let editing = $state<number | null>(null);
  const typed = $derived(live(cards, editing));

  let headline = $state<HTMLElement>();
  let blurb = $state<HTMLElement>();

  // The words of the live card are put in its fields while nobody types
  // there: once as it is made, and when Undo or a pick changed them.
  function text(el: HTMLElement, words: string) {
    el.textContent = words;
    return {
      update(next: string) {
        if (editing === null && el.textContent !== next) el.textContent = next;
      },
    };
  }

  // What is typed is kept a moment after the last key, one save after
  // the other, and logged once the card is left. Every act waits for it,
  // see today.notes.
  let saving: number | null = null;
  let saved: Promise<unknown> = Promise.resolve();
  function changed() {
    if (blurb) mark(blurb, tags.kept);
    if (pop?.tag) pop = null;
    listAtCaret();
    if (editing === null) editing = typed;
    if (saving) clearTimeout(saving);
    saving = afterRest(save, 300);
  }
  function save() {
    if (saving) clearTimeout(saving);
    saving = null;
    if (editing === null) return;
    const h = oneLine(headline?.textContent ?? "");
    // The blurb keeps the lines typed into it, issue 322, which Go tidies,
    // see brief.Lines. innerText, since a line break the webview puts in
    // as a <br> has no text of its own.
    const b = blurb?.innerText ?? "";
    saved = saved.then(() => api.editDraft(id, h, b)).catch((e) => toasts.say("today", errorText(e), { report: true }));
    today.notes = saved;
  }
  function left(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (to && (e.currentTarget as HTMLElement).contains(to)) return;
    if (editing === null) return;
    save();
    saved = saved
      .then(() => api.editDone(id))
      .catch((err) => toasts.say("today", errorText(err), { report: true }))
      .finally(() => (editing = null));
    today.notes = saved;
  }
  const oneLine = (s: string) => s.replace(/\s+/g, " ").trim();

  // Enter in the headline goes on to the blurb, and in the blurb, or
  // Escape anywhere, lets go of the card. Shift Enter breaks a line of
  // the blurb, as Tim asked on 19 December 2026, issue 322, and in the
  // headline goes on to the blurb too: a headline is one line.
  function key(e: KeyboardEvent, where: "headline" | "blurb") {
    if (pop && where === "blurb" && panel?.key(e)) {
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    if (e.key === "Enter" && (!e.shiftKey || where === "headline")) {
      e.preventDefault();
      if (where === "headline") caretAtEnd(blurb);
      else (e.currentTarget as HTMLElement).blur();
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      (e.currentTarget as HTMLElement).blur();
    }
  }

  function caretAtEnd(el: HTMLElement | undefined) {
    if (!el) return;
    el.focus();
    const range = document.createRange();
    range.selectNodeContents(el);
    range.collapse(false);
    const sel = getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
  }

  // edit puts the keyboard at the end of the picked card's headline, as
  // E does.
  export function edit() {
    caretAtEnd(headline);
  }

  // A card not picked is picked by a click or by Enter and the space bar
  // on it.
  function pick(c: DraftCard) {
    if (c.at === typed) return;
    void today.pick(id, c.n);
  }

  // pickAt picks the card of number n, the way a click on it does, as
  // the number key does. A number with no card does nothing.
  export function pickAt(n: number) {
    const c = numberedCard(cards, n);
    if (c) pick(c);
  }

  // A tag in the picked draft, as Tim chose on 20 December 2026: a click
  // on it opens its menu, and an @ typed where a word starts opens the
  // list of the names free to tag, both lying over the card, see
  // TagPop. Both are put in by the field's own editing, insertText, so
  // Cmd+Z takes them back like anything typed, and the input it sends
  // saves them as typed.
  type Pop = { tag: TagRow | null; span: TagSpan | null; start: number; end: number; items: TagRow[]; top: number | null; bottom: number | null };
  let pop = $state<Pop | null>(null);
  let panel = $state<ReturnType<typeof TagPop>>();

  // Where the panel lies, under the words at the range or over them when
  // the window has no room under them, in the card's own pixels.
  function placed(range: Range, rows: number): { top: number | null; bottom: number | null } {
    const card = blurb?.closest(".card");
    const at = range.getClientRects()[0] ?? range.getBoundingClientRect();
    if (!card) return { top: 0, bottom: null };
    const box = card.getBoundingClientRect();
    const tall = 48 + rows * 32;
    if (innerHeight - at.bottom < tall + 8 && at.top > tall + 8) return { top: null, bottom: Math.round(box.bottom - at.top + 4) };
    return { top: Math.round(at.bottom - box.top + 4), bottom: null };
  }

  // The caret's place in the blurb, counted as its text is, or null.
  function caret(): number | null {
    const sel = getSelection();
    if (!blurb || !sel || !sel.isCollapsed || !sel.focusNode || !blurb.contains(sel.focusNode)) return null;
    const r = document.createRange();
    r.selectNodeContents(blurb);
    r.setEnd(sel.focusNode, sel.focusOffset);
    return r.toString().length;
  }

  // The @ list for the handle typed at the caret, or none.
  function listAtCaret() {
    const at = caret();
    const t = at === null || !blurb ? null : typing(blurb.textContent ?? "", at);
    const range = t && blurb ? rangeOf(blurb, t.start, at!) : null;
    if (!t || !range) {
      pop = null;
      return;
    }
    const items = offered(tags.kept, t.query);
    pop = { tag: null, span: null, start: t.start, end: at!, items, ...placed(range, items.length + 1) };
  }

  // A click on the tag of the picked draft opens its menu.
  function clicked(e: MouseEvent) {
    if (!blurb) return;
    const span = tagIn(blurb, tags.kept);
    const range = span && rangeOf(blurb, span.start, span.end);
    const hit = range && [...range.getClientRects()].some((r) => e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom);
    if (!span || !hit) {
      if (pop?.tag) pop = null;
      listAtCaret();
      return;
    }
    const rows = (span.tag.x ? 1 : 0) + (span.tag.farcaster ? 1 : 0) + 1;
    pop = { tag: span.tag, span, start: span.start, end: span.end, items: [], ...placed(range, rows) };
  }

  // replace puts words in place of the blurb's text from start to end,
  // as the field's own typing would.
  function replace(start: number, end: number, words: string) {
    if (!blurb) return;
    const range = rangeOf(blurb, start, end);
    if (!range) return;
    blurb.focus();
    const sel = getSelection();
    sel?.removeAllRanges();
    sel?.addRange(range);
    document.execCommand("insertText", false, words);
  }

  // A name picked from the @ list: its token in place of what was typed,
  // and the draft's tag before, if it had one, back to its name, since a
  // draft tags one.
  function tagWith(t: TagRow) {
    if (!pop || !blurb) return;
    const { start, end } = pop;
    const text = blurb.textContent ?? "";
    const put = `@${t.handle}` + (text[end] === " " ? "" : " ");
    const had = findTags(text, tags.kept).find((s) => s.end <= start || s.start >= end);
    pop = null;
    if (had && had.start >= end) replace(had.start, had.end, had.tag.name);
    replace(start, end, put);
    if (had && had.end <= start) {
      const at = caret();
      replace(had.start, had.end, had.tag.name);
      const moved = at === null ? null : at + had.tag.name.length - (had.end - had.start);
      if (moved !== null) {
        const r = rangeOf(blurb, moved, moved);
        if (r) (getSelection()?.removeAllRanges(), getSelection()?.addRange(r));
      }
    }
  }

  function untag() {
    if (!pop?.span || !blurb) return;
    const span = pop.span;
    pop = null;
    replace(span.start, span.end, span.tag.name);
  }

  // A profile link pasted in the list: its account is kept as a tag and
  // tags the draft at once.
  async function pasted(link: string) {
    const at = pop;
    try {
      const t = await api.addTag(link, false);
      await tags.load();
      pop = at;
      tagWith(t);
    } catch (e) {
      toasts.say("tags", errorText(e), { report: true });
    }
  }

  // The switch on a card Tim typed into: his words or the model's, and
  // what it shows goes in.
  function swap(e: MouseEvent, c: DraftCard) {
    e.stopPropagation();
    void today.pick(id, c.n === -1 ? c.at : -1);
  }
</script>

<div class="cards" role={cards.length > 0 ? "radiogroup" : "group"} aria-label="Drafts">
  {#each cards as c, i (c.at)}
    {@const on = c.at === typed}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      class="card"
      class:on
      role="radio"
      aria-checked={on}
      aria-label={names[i]}
      tabindex={on ? -1 : 0}
      onclick={() => pick(c)}
      onkeydown={(e) => !on && (e.key === "Enter" || e.key === " ") && (e.preventDefault(), pick(c))}
      onfocusout={on ? left : undefined}
    >
      <span class="top">
        <span class="name"><span class="dot" aria-hidden="true"></span>{names[i]}</span>
        <span class="end">
          {#if c.edited}
            <button
              class="swap"
              onclick={(e) => swap(e, c)}>{c.n === -1 ? "Original" : "Yours"}</button
            >
          {/if}
          <span class="num">{c.seconds} s</span>
        </span>
      </span>
      {#if on}
        <span
          class="headline field"
          role="textbox"
          tabindex="0"
          aria-label="Headline"
          contenteditable="plaintext-only"
          spellcheck="true"
          bind:this={headline}
          use:text={c.headline}
          oninput={changed}
          onkeydown={(e) => key(e, "headline")}
        ></span>
        <span
          class="blurb field"
          role="textbox"
          tabindex="0"
          aria-label="Blurb"
          aria-multiline="true"
          contenteditable="plaintext-only"
          spellcheck="true"
          bind:this={blurb}
          use:text={c.blurb}
          use:tagged={{ text: c.blurb, tags: tags.kept }}
          oninput={changed}
          onclick={clicked}
          onkeyup={(e) => e.key.startsWith("Arrow") || e.key === "Home" || e.key === "End" ? (pop?.tag ? undefined : listAtCaret()) : undefined}
          onkeydown={(e) => key(e, "blurb")}
          onblur={(e) => !(e.currentTarget as HTMLElement).closest(".card")?.contains(e.relatedTarget as Node | null) && (pop = null)}
        ></span>
        {#if pop}
          <TagPop
            bind:this={panel}
            tag={pop.tag}
            items={pop.items}
            top={pop.top}
            bottom={pop.bottom}
            onopen={(link) => void api.openLink(link)}
            onremove={untag}
            onpick={tagWith}
            onpaste={pasted}
            onclose={() => (pop = null)}
          />
        {/if}
      {:else}
        <span class="headline">{c.headline}</span>
        <span class="blurb" use:tagged={{ text: c.blurb, tags: tags.kept }}>{c.blurb}</span>
      {/if}
    </div>
  {/each}
  {#each { length: cards.length > 0 ? 0 : waiting }, i (i)}
    <div class="card waiting" class:breathing={drafting && !stopping} style:--breath-in="{i * 200}ms">
      <span class="wait">{drafting ? (stopping ? "Stopping" : "Drafting") : "Not drafted yet"}</span>
    </div>
  {/each}
</div>

<style>
  /* Two cards side by side, so four fit at half the window without
     scrolling, as the mockup draws them. In a pane too narrow for two
     cards of a readable width, about 240 px of words each, they stand
     one under the other, the whole width of the pane, as Tim asked on
     15 December 2026. */
  .cards {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  @container pane (width < 600px) {
    .cards {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  /* A card as the mockup draws it: its name and reading time on top, the
     headline in the face of the headlines, the blurb under it. The one
     in the brief has an edge of ink, 1.5 px, the others a line. */
  /* The tag's menu and the @ list hang over the card's foot onto what
     is under it, so a draft card does not clip as app.css's cards do. */
  .card {
    position: relative;
    overflow: visible;
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
    padding: 12px 14px;
    border-radius: 10px;
    border: var(--line-w) solid var(--line);
    background: var(--ink-2);
    cursor: pointer;
    text-align: left;
  }

  .card.on {
    border-color: var(--text);
    box-shadow: 0 0 0 0.5px var(--text);
    cursor: default;
  }

  .card:not(.on, .waiting):hover {
    background: var(--ink-1);
  }

  /* A card waiting for its draft: a dashed edge round the place the
     draft will stand in, about as tall as one, and what it waits for in
     its middle, with no dot and no name, since there is nothing to pick
     yet, as Tim asked on 15 December 2026. */
  .card.waiting {
    position: relative;
    min-height: 110px;
    border-style: dashed;
    background: none;
    cursor: default;
  }

  .wait {
    margin: auto 0;
    text-align: center;
    font-size: var(--size-m);
    color: var(--faint);
  }

  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 11px;
    font-weight: 500;
    line-height: 14px;
    color: var(--faint);
  }

  .name,
  .end {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  /* The switch between Tim's words and the model's: a word in the
     card's head, quiet until the pointer is on it, as a link in a pane
     is. */
  .swap {
    height: auto;
    padding: 0;
    border: none;
    background: none;
    font: inherit;
    color: var(--muted);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }

  .swap:hover {
    color: var(--text);
  }

  /* The dot of a radio button, filled on the card in the brief. */
  .dot {
    box-sizing: border-box;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 1.5px solid var(--btn-line);
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .on .dot {
    border-color: var(--text);
  }

  .on .dot::after {
    content: "";
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--text);
  }

  .headline {
    font-family: var(--serif);
    font-size: var(--size-l);
    font-weight: 700;
    line-height: 21px;
    overflow-wrap: anywhere;
  }

  .blurb {
    font-size: var(--size-m);
    line-height: 19px;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }

  /* The words of the card in the brief are typed into where they stand,
     with a caret and nothing else, until the pointer is on them. */
  .field {
    display: block;
    margin: -2px -4px;
    padding: 2px 4px;
    border-radius: var(--radius-s);
    outline: none;
    cursor: text;
    white-space: pre-wrap;
  }

  .field:hover {
    background: var(--ink-1);
  }

  /* A field the keyboard is in, as every field to type in shows it, see
     app.css. */
  .field:focus-visible,
  .field:focus {
    outline: none;
    background: var(--ink-2);
    box-shadow:
      0 0 0 var(--line-w) var(--muted),
      0 0 0 3px var(--accent-wash);
  }
</style>
