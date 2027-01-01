<script lang="ts">
  import { onDestroy, tick, untrack } from "svelte";
  import { fromAction } from "svelte/attachments";
  import { api, errorText, type DraftCard, type TagRow } from "../lib/api";
  import { cardNames, live, numberedCard, place, seconds, slots, spans, without } from "../lib/brief";
  import { chosenIn, fieldOf, keepIn } from "../lib/chosen";
  import { found, readDraft, repeated, together, type Chosen, type Field, type Span } from "../lib/facts";
  import { highlighter } from "../lib/highlight";
  import { apart, linesOf, type Line } from "../lib/lines";
  import { polished } from "../lib/polished";
  import { afterRest } from "../lib/rest";
  import type { Where, Wording } from "../lib/saves.svelte";
  import { mark, rangeOf, tagged, tagIn } from "../lib/tagmark";
  import { findCashtags, offeredIn, refusedIn, staysOut, tagEdits, taggingOf, tagsFull, typing, whyOut, type TagSpan } from "../lib/tags";
  import { tags } from "../lib/tags.svelte";
  import { Drag, type Hand } from "../lib/drag.svelte";
  import { placeUnder } from "../lib/bubble";
  import Found from "./Found.svelte";
  import Icon from "./Icon.svelte";
  import TagPop from "./TagPop.svelte";
  import { shows } from "../lib/shows";
  import { oneLine } from "../lib/today";
  import { preview } from "../lib/preview.svelte";
  import { spelling } from "../lib/spelling.svelte";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";
  import { unstated } from "../lib/unstated";

  // The drafts of a story as cards, two side by side, as the spec's Story
  // and the mockup's story pane draw them, or one under the other in a
  // pane too narrow for two: a click on a card puts it in
  // the brief, and the card picked is edited in place, its headline and
  // its blurb typed into where they stand. What is typed is Tim's own
  // wording, kept as typed and never overwritten by a redraft, see
  // internal/review's Edit. It stays on the card it was typed into, as
  // Yours, and the card's switch puts the model's Original back and his
  // words again, see review.Cards. A number key picks the card of
  // that number, E puts the keyboard in the picked one, see
  // Today.
  //
  // A story with no drafts yet shows the cards they will stand in,
  // waiting, as many as Settings' count, so the pane shows where the
  // drafts will stand from the start: they say Not written yet, and
  // Writing while the model writes, breathing, `.breathing` in app.css,
  // as Tim asked on 17 December 2026 in place of the rule along their
  // foot. How far the work has come is said once, on the button that
  // started it. The headline over them goes when the drafts come, since
  // each draft has its own.
  //
  // A number of a model's draft that no source states is in red, on
  // every card, picked or not, see lib/unstated.ts. What a polish changed
  // on its card is washed in blue until the card is changed or the story
  // left, see lib/polished.ts.
  //
  // What the picked card says already is grey on the others, so what is
  // new in them stands out, and words selected on any card are marked in
  // yellow on every other, as Tim chose on 22 December 2026, issue 421.
  // See lib/facts.ts.
  //
  // Every card shows what a story says, so the pane around it is
  // data-private.
  let {
    id: given,
    cards: told,
    waiting = 0,
    drafting = false,
    stopping = false,
    inert = false,
    // inert is a brief that takes no change: every card shows, and none takes a press or a word.
  }: { id: string; cards: DraftCard[]; waiting?: number; drafting?: boolean; stopping?: boolean; inert?: boolean } = $props();
  const id = untrack(() => given);
  // The brief the cards are of, which what is typed on them is kept on
  // though the next one opens under the hand, issue 570.
  const brief = untrack(() => today.now?.brief ?? "");

  // The cards as the Go side has them, and words typed on one that could
  // not be saved over it, until they are, issue 571.
  const where: Where = { brief, story: id, field: "wording" };
  const yours = (c: DraftCard): DraftCard => ({ ...c, n: -1, edited: c.at >= 0 });
  const lost = $derived(today.saves.lost(where) as Wording | null);
  const lostAt = $derived(lost && (told.some((c) => c.at === lost.at) ? lost.at! : live(told, null)));
  const cards = $derived(
    lost ? told.map((c) => (c.at === lostAt ? { ...yours(c), headline: lost.headline, blurb: lost.blurb, seconds: seconds(lost.headline, lost.blurb) } : c)) : told,
  );

  // The card typed into: the one being edited while that lasts, even
  // once Go says Tim's own wording is picked, so the field keeps its
  // place under the hand, and the picked one otherwise.
  let editing = $state<number | null>(null);
  const typed = $derived(live(cards, editing));

  let headline = $state<HTMLElement>();
  let blurb = $state<HTMLElement>();

  // The words of the live card are put in its fields while nobody types
  // there: once as it is made, and when Undo, a pick or drafts that land
  // changed them. A caret in the field then stands at their end. The same
  // words told again change nothing: cards come anew at every step of the
  // work on a story, and what was typed and is not saved yet stays.
  function text(el: HTMLElement, words: string) {
    el.textContent = words;
    return {
      update(next: string) {
        if (next === words) return;
        words = next;
        if (editing !== null || el.textContent === next) return;
        el.textContent = next;
        if (document.activeElement === el) caretAtEnd(el);
      },
    };
  }

  // The card with the keyboard in it stays the element it is as drafts
  // land, and so its field, the caret and what is typed stay with it: a
  // field made again lost the keyboard to Today's keys and, in WebKit,
  // which says nothing of it, the words, issue 498. Drafts that land
  // move the card typed into to another draft, at, so it keeps the key
  // it had, and editing goes with it. Words not kept yet as they land
  // stand on the draft picked for the moment it takes to keep them, at
  // once, and then on a card of their own, see review.Edit.
  let stays = $state.raw<{ at: number; key: number } | null>(null);
  const keyOf = (c: DraftCard) => (c.at === stays?.at ? stays.key : c.at);
  let before: number | null = null;
  $effect.pre(() => {
    const picked = cards.find((c) => c.picked);
    const next = picked?.at ?? null;
    untrack(() => {
      if (stays && cards.some((c) => c.at === stays!.key)) stays = null;
      const was = before;
      before = next;
      if (was === null || next === null || next === was || !headline?.closest(".card")?.contains(document.activeElement)) return;
      const kept = stays?.at === was && next === -2 - stays.key;
      if (!kept && cards.some((c) => c.at === was)) return;
      stays = { at: next, key: stays?.at === was ? stays.key : was };
      if (editing === null) {
        pop = null;
        return;
      }
      editing = next;
      if (follows) follows = { ...follows, at: next };
      if (picked!.n === -1) return;
      save();
      void saved.then(() => today.load());
    });
  });

  // What is typed is kept a moment after the last key, one save after
  // the other, and logged once the card is left. Every act waits for it,
  // see today.saves.
  let saving: number | null = null;
  let saved: Promise<unknown> = Promise.resolve();
  // The words typed and not kept yet, as the fields held them at the last
  // key, and the card they were typed into: by the time they are kept the
  // fields may be gone and other drafts may have landed.
  let unkept: { at: number; headline: string; blurb: string } | null = null;
  // Counts each time the keyboard is typed with or leaves, so a card left
  // and typed into again at once is not taken for one left.
  let turn = 0;
  function changed() {
    grip = null;
    today.seen(id, cards.find((c) => c.at === typed));
    colour();
    if (pop?.tag) pop = null;
    listAtCaret();
    if (editing === null) editing = typed;
    turn++;
    // The blurb keeps the lines typed into it, issue 322, which Go tidies,
    // see brief.Lines. Read by words, since a line break the webview puts
    // in as a <br> has no text of its own, and innerText lays the page out.
    if (editing !== null && headline && blurb) {
      unkept = { at: unkept?.at ?? editing, headline: oneLine(headline.textContent ?? ""), blurb: words(blurb).text };
      follow(editing, unkept.headline, unkept.blurb);
    }
    if (saving) clearTimeout(saving);
    saving = afterRest(() => {
      save();
      // Its checks are Go's to say, so they follow once it is kept.
      void saved.then(() => editing !== null && today.again(id));
    }, 300);
  }
  // The card whose words changed under the hand, what it reads now and
  // how long that takes, until the pane has it from Go. So the card says
  // all of it at every key, its row and the brief's reading time too, see
  // today.typing. A card of the model's is Yours from the first key on,
  // with the switch back to its Original, as Go says it once it is kept.
  let follows = $state.raw<{ at: number; headline: string; blurb: string; seconds: number } | null>(null);
  function follow(at: number, h: string, b: string) {
    preview.typed();
    const time = seconds(h, b);
    follows = { at, headline: headline?.textContent ?? h, blurb: blurb?.textContent ?? b, seconds: time };
    today.typing(id, { headline: h, seconds: time });
  }
  const changing = $derived(follows?.at ?? null);
  const asTyped = (c: DraftCard): DraftCard => (c.at === changing ? yours(c) : c);
  const names = $derived(cardNames(cards.map(asTyped)));
  function save() {
    if (saving) clearTimeout(saving);
    saving = null;
    if (!unkept) return;
    const w = unkept;
    unkept = null;
    put(w.at, w.headline, w.blurb);
  }
  function put(at: number, headline: string, blurb: string) {
    saved = today.saves.keep(where, { at, headline, blurb } satisfies Wording, () => api.editDraft(brief, id, at, headline, blurb));
  }
  function left(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (to && (e.currentTarget as HTMLElement).contains(to)) return;
    done();
  }
  // done keeps the last words and logs the card typed into, once it is
  // left or the pane goes, which WebKit tells no field of.
  function done() {
    if (editing === null) return;
    save();
    log();
  }
  // log has what was typed logged, once the last of it was kept.
  function log() {
    const n = ++turn;
    saved = today.saves.done(where, () => today.logged(id, () => api.editDone(brief, id))).then(() => void (n === turn && (editing = null)));
    void saved.then(() => today.reading).then(() => n === turn && (follows = null));
  }

  // Enter in the headline goes on to the blurb, and in the blurb, or
  // Escape anywhere, lets go of the card. Shift Enter breaks a line of
  // the blurb, as Tim asked on 19 December 2026, issue 322, and in the
  // headline goes on to the blurb too: a headline is one line. Escape
  // comes before the panel of a tag, which goes with the keyboard: one
  // that only closed the panel looked like a press that did nothing, and
  // the next ones closed the story, as Tim found on 27 December 2026.
  function key(e: KeyboardEvent, where: "headline" | "blurb") {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      // From the headline too, whose card can still have it open.
      pop = null;
      (e.currentTarget as HTMLElement).blur();
      return;
    }
    if (pop && where === "blurb" && panel?.key(e)) {
      e.preventDefault();
      e.stopPropagation();
      return;
    }
    if (e.key === "Enter" && (!e.shiftKey || where === "headline")) {
      e.preventDefault();
      if (where === "headline") caretAtEnd(blurb);
      else (e.currentTarget as HTMLElement).blur();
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
    void today.pick(id, c.n, c.at);
  }

  // The drafts as they stand, the one that changed as its fields hold it,
  // and what they say alike.
  const read = $derived(cards.map(readDraft));
  const drafts = $derived(together(cards.map((c, i) => (c.at === follows?.at ? readDraft(follows) : read[i]))));
  const known = $derived(repeated(drafts, cards.findIndex((c) => c.at === typed)));
  let chosen = $state<Chosen | null>(null);
  const alike = $derived(chosen && found(drafts, chosen));
  const nowhere = { headline: [], blurb: [] };
  const alikeIn = (i: number) => alike?.[i] ?? nowhere;
  const marked = (i: number) => alikeIn(i).headline.length + alikeIn(i).blurb.length > 0;
  type Marks = { at: Span[]; text: string };
  const grey = highlighter("repeated", (_, given: Marks) => given.at, -1);
  const yellow = highlighter("found", (_, given: Marks) => given.at, 1);
  const faded = highlighter("held", (_, given: Marks) => given.at, 2);

  // Words are selected on every card as in any text, and never dragged
  // from a card not picked: Shift is the way to drag a sentence, and the
  // browser would drop them in the middle of a word. A selection
  // that runs out of its card is cut back to it once let go of. A press
  // that selected words picks nothing, and nor do Enter and the space bar
  // on that card while they are selected.
  // The keyboard stays on the card that long: WebKit clears a selection
  // with the focus of what holds it. A double click picks the card with
  // its first click and selects with its second.
  function select() {
    const at = root && chosenIn(root);
    const draft = at ? [...root!.querySelectorAll(".card")].indexOf(at.el.closest(".card")!) : -1;
    chosen = at && draft >= 0 ? { draft, field: at.field, start: at.start, end: at.end } : null;
  }
  // Cards that changed hold other words where the selection was. With
  // none there is nothing to read, and reading it lays the page out.
  $effect(() => {
    void cards;
    untrack(() => chosen && select());
  });
  let pressed: { x: number; y: number } | null = null;
  function released() {
    if (!pressed || !root || held) return;
    keepIn(root);
  }
  const selectedIn = (card: EventTarget | null) => !!root && !!card && chosenIn(root)?.el.closest(".card") === card;
  function clickedCard(e: MouseEvent, c: DraftCard) {
    if (drag.dropped) return;
    const moved = pressed && Math.hypot(e.clientX - pressed.x, e.clientY - pressed.y) > 3;
    if (moved && selectedIn(e.currentTarget)) return;
    letGoOfCard();
    pick(c);
  }
  // A card pressed takes the keyboard, and hands it back once a card is
  // picked, by a click or by any key: left there, Enter or the space bar
  // would pick that card again.
  function letGoOfCard() {
    const on = document.activeElement;
    if (on instanceof HTMLElement && on.matches(".card:not(.on)") && root?.contains(on)) on.blur();
  }
  $effect(() => {
    void typed;
    untrack(letGoOfCard);
  });
  function pressedCard(e: KeyboardEvent, c: DraftCard) {
    if (c.at === typed || (e.key !== "Enter" && e.key !== " ") || selectedIn(e.currentTarget)) return;
    e.preventDefault();
    pick(c);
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
  type Pop = { tag: TagRow | null; span: TagSpan | null; start: number; end: number; items: TagRow[]; refused: { tag: TagRow; why: string }[]; why: string; full: boolean; top: number | null; bottom: number | null };
  // Where the story stands among the tags of its brief, as Today tells
  // it: a tag that would go out as its name is red, and the @ list
  // offers no more names once the brief has all it sends, see
  // lib/tags.ts.
  const tagging = $derived(taggingOf(today.now, id));
  const out = $derived((t: TagRow) => staysOut(t, tagging));
  // The headline and the blurb are one post, so the blurb's cashtags count
  // on from the headline's, as they stand while Tim types.
  const inHeadline = (words: string) => ({ text: words, tags: [], most: tagging.cashtags });
  const inBlurb = (words: string, over: string) => ({ text: words, tags: tags.kept, out, before: findCashtags(over).length, most: tagging.cashtags });
  function colour() {
    if (headline) mark(headline, inHeadline(""));
    if (blurb) mark(blurb, inBlurb("", headline?.textContent ?? ""));
  }
  $effect(() => {
    void [out, tagging];
    untrack(colour);
  });
  let pop = $state<Pop | null>(null);
  let panel = $state<ReturnType<typeof TagPop>>();
  // Whom the list or the menu says cannot be tagged now, and why, by the
  // tag's number, so a report tells why a name was not to be had.
  $effect(() => {
    const kept = pop?.tag && pop.why ? [{ tag: pop.tag, why: pop.why }] : (pop?.refused ?? []);
    shows("tag kept out", kept.map((r) => `${r.tag.id}, ${r.why}`).join(", ") || "none");
  });

  // Where the panel lies, under the words at the range or over them when
  // the window has no room under them, in the card's own pixels.
  function placed(range: Range, rows: number): { top: number | null; bottom: number | null } {
    const card = blurb?.closest(".card");
    if (!card) return { top: 0, bottom: null };
    return placeUnder([...range.getClientRects()], card.getBoundingClientRect(), 48 + rows * 28, innerHeight);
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
    const t = at === null || !blurb ? null : typing(blurb.textContent ?? "", at, tags.kept);
    const range = t && blurb ? rangeOf(blurb, t.start, at!) : null;
    if (!t || !range) {
      pop = null;
      return;
    }
    const items = offeredIn(tags.kept, t.query, tagging);
    const refused = refusedIn(tags.kept, t.query, tagging);
    const full = tagsFull(tagging);
    pop = { tag: null, span: null, start: t.start, end: t.end, items, refused, why: "", full, ...placed(range, full ? 1 : items.length + refused.length + 1) };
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
    const why = staysOut(span.tag, tagging) ? whyOut(span.tag, tagging) : "";
    const rows = (span.tag.x ? 1 : 0) + (span.tag.farcaster ? 1 : 0) + 1;
    pop = { tag: span.tag, span, start: span.start, end: span.end, items: [], refused: [], why, full: false, ...placed(range, rows) };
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
  // draft tags one. The list closes last: each replace is typed, so the
  // caret at the end of the handle opens it again.
  function tagWith(t: TagRow) {
    if (!pop || !blurb) return;
    const { edits, caret: at } = tagEdits(blurb.textContent ?? "", pop.start, pop.end, t, tags.kept);
    for (const e of edits) replace(e.start, e.end, e.words);
    pop = null;
    const r = rangeOf(blurb, at, at);
    if (r) (getSelection()?.removeAllRanges(), getSelection()?.addRange(r));
  }

  function untag() {
    if (!pop?.span || !blurb) return;
    const span = pop.span;
    pop = null;
    replace(span.start, span.end, span.tag.name);
  }

  // A profile link pasted in the list: its account tags the draft at once,
  // and is kept as a tag unless it is one already. Whether the draft is
  // tagged is only ever read from its words, so a tag taken out of them,
  // by Cmd+Z too, goes back in by a second paste, where the app said that
  // it was tagged already, as Tim found on 1 January 2027. The answer is
  // for the list and the words it was asked from: a second Return, a list
  // closed meanwhile or other words leave it nothing to write over.
  async function pasted(link: string) {
    const [at, field, words] = [pop, blurb, blurb?.textContent];
    try {
      const t = await api.tagAccount(link);
      await tags.load();
      if (!at || pop !== at || blurb !== field || blurb?.textContent !== words) return;
      tagWith(t);
    } catch (e) {
      toasts.say("tags", errorText(e), { report: true });
    }
  }

  // Every sentence of every draft is washed in blue under the pointer,
  // the colour macOS marks text with, and is dragged with Shift held,
  // the one way to drag a sentence, as Tim asked on 21 December 2026, so
  // a press without it is a click: on a draft not picked it picks the
  // card, in the picked card it puts the caret, and the card typed in
  // reads and washes as the others do.
  //
  // A sentence of a draft not picked is dragged onto the picked card,
  // which puts it into that card's blurb where it is let go of, before
  // one of its sentences or after the last, as Tim's own wording, Yours,
  // as he asked on 20 December 2026: he picks the draft that reads best
  // and takes the sentences he wants from the others, in the order he
  // wants them. Cmd+Z takes it back, as it takes back what he typed. Held,
  // it stays in its place, faded, while a copy of it
  // follows the hand, as a source's pill does, and over the picked card
  // a caret stands where it would go, as macOS shows where dragged text
  // goes. Let go of, it is washed in the same blue a moment where it
  // landed, and the wash fades, so it is found among the words that
  // moved. A sentence the picked card holds already is grey in its
  // draft, as all it says already is, and dragged again it moves to where
  // it is let go of, as Tim asked on 20 December 2026.
  //
  // A sentence of the picked card itself is held the same way, and let go
  // of in the card it moves there. Any sentence, of any card, let go of
  // outside every card is removed from its card: the copy that follows
  // the hand shows the bin while it would be, and fades where it is let
  // go of, so the sentence is seen going. Cmd+Z brings it back, as it takes
  // back any edit. The keyboard stays in
  // the field it was in: a sentence moved there is selected, as macOS
  // selects text dragged within a field, the caret stands where one was
  // removed, and Shift with a press that does not move marks the words
  // from the caret to the press, as Shift-click does on the Mac. Escape
  // calls a drag off, as it does on the Mac.
  //
  // A title is held the same way, as Tim asked on 30 December 2026, and
  // let go of anywhere on another card it takes the place of that card's
  // title, as a sentence of another draft goes in: the card is Yours, the
  // draft it came from keeps its own, and Cmd+Z brings the old one back. The
  // title it would replace is washed meanwhile, since text dropped on text
  // that is marked replaces it. A draft always has a title, so one let go
  // of anywhere else goes back to where it was, and no bin shows.
  //
  // Where a sentence would go: the place in the words of a card, the
  // card's place among the cards, and where on screen.
  type Caret = { at: number; x: number; y: number; to?: number };
  type Held = {
    from: number;
    field: Field;
    words: string;
    caret: Caret | null;
    // The title a title would take the place of, and the card it is on.
    over?: { card: number; boxes: Box[] } | null;
    // A sentence of the picked card itself, where its words start in its
    // card's blurb, and whether letting go now would remove it.
    own: boolean;
    start: number;
    out?: boolean;
  };
  const drag = new Drag<Held>({
    follow: move,
    drop: letGo,
    click: ({ own, el }, e) => {
      if (!own) return;
      grip = null;
      extend(el, e.clientX, e.clientY);
    },
    off: () => (grip = null),
  });
  const held = $derived(drag.held);
  // Where the words held stand in their card, faded there meanwhile.
  const holds = (c: DraftCard, field: Field) => !!held?.moved && held.from === c.at && held.field === field;
  const heldIn = (c: DraftCard, field: Field): Span[] => (holds(c, field) ? [[held!.start, held!.start + held!.words.length]] : []);
  const grabs = (c: DraftCard, field: Field) => ({ grab: grip?.card === c.at && grip.field === field && shift, grabbing: holds(c, field) });
  let root = $state<HTMLElement>();
  // The press neither marks words nor moves the keyboard, see the
  // blurb's mousedown. On the picked card the field keeps the keyboard and
  // its caret through the drag, and a press that does not move marks the
  // words to it when let go of, see extend. On another the keyboard leaves
  // the cards, what was typed kept first, as leaving the card keeps it,
  // and words selected are let go of, so nothing is marked in the picked
  // card's field as the hand passes over it.
  function hold(e: PointerEvent & { currentTarget: HTMLElement }, c: DraftCard) {
    if (e.button !== 0 || !e.shiftKey || typed === null) return;
    // The sentence washed is the one taken, also where the next reaches
    // under the hand.
    const g = onGrip(e, c) ? grip : gripAt(e.currentTarget, c, e.clientX, e.clientY);
    if (!g) return;
    e.preventDefault();
    const own = c.at === typed;
    if (!own) {
      const at = document.activeElement;
      if (at instanceof HTMLElement && root?.contains(at)) at.blur();
      getSelection()?.removeAllRanges();
    }
    grip = g;
    drag.start(e, { from: c.at, field: g.field, words: g.words, caret: null, own, start: g.start });
  }
  function move(held: Held & Hand, e: PointerEvent) {
    // Over a card, picked or not, the place in its blurb nearest the
    // pointer, read from where the words are now, only read, never
    // turned into a size, see CLAUDE.md.
    const on = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>(".card:not(.waiting)");
    const to = on && root?.contains(on) ? [...root.querySelectorAll(".card")].indexOf(on) : -1;
    if (held.field === "headline") {
      held.over = to >= 0 && cards[to] ? titleOver(on!, cards[to], held) : null;
      return;
    }
    const field = to >= 0 ? on!.querySelector<HTMLElement>(".blurb") : null;
    held.caret = field && cards[to] ? { ...nearest(field, e.clientX, e.clientY), to: cards[to].at } : null;
    held.out = !held.caret;
  }
  // The title of a card another is held over, washed, or null where
  // letting go would change nothing: its own card, and one that reads the
  // same. One emptied has no words to wash, and is washed as wide as it is.
  function titleOver(card: HTMLElement, c: DraftCard, held: Held): Held["over"] {
    const el = card.querySelector<HTMLElement>(".headline");
    if (!el || c.at === held.from) return null;
    const { text, parts } = words(el);
    if (oneLine(text) === oneLine(held.words)) return null;
    const said = spanOf(parts, 0, text.length);
    return { card: c.at, boxes: boxesOver(card, text.trim() && said ? said.getClientRects() : [el.getBoundingClientRect()]) };
  }
  function letGo(was: Held & Hand) {
    grip = null;
    if (was.field === "headline") {
      const c = cards.find((c) => c.at === was.over?.card);
      if (c) void retitle(c, oneLine(was.words));
      return;
    }
    // Where it came from, its place counts only in its own card.
    const here = was.caret?.to === was.from ? was.start : undefined;
    if (was.caret && was.caret.to !== typed) {
      const c = cards.find((c) => c.at === was.caret!.to);
      if (c) void into(c, was.words, was.caret.at, here);
    } else if (was.caret) take(was.words, was.caret.at, here);
    else if (was.own) remove(was.words, was.x, was.y, was.start);
    else {
      const c = cards.find((c) => c.at === was.from);
      if (c) void removeFrom(c, was.words, was.x, was.y, was.start);
    }
  }

  // The cards as they last stood, since the pane has none left by the
  // time it goes, whose polishes Tim has then seen.
  let last: DraftCard[] = [];
  $effect(() => {
    if (cards.length > 0) last = cards;
  });
  onDestroy(() => {
    done();
    editing = null;
    for (const c of last) today.seen(id, c);
  });

  // extend marks the words of a field from the caret to a press with
  // Shift that did not move, as Shift-click does in a field on the Mac,
  // or puts the caret there with the keyboard elsewhere.
  function extend(field: HTMLElement, px: number, py: number) {
    const to = pointIn(px, py);
    if (!to) return;
    const sel = getSelection();
    const typing = document.activeElement === field && sel?.anchorNode && field.contains(sel.anchorNode);
    if (!typing) field.focus();
    if (typing) sel!.extend(to.node, to.offset);
    else sel?.collapse(to.node, to.offset);
  }

  // The place in the text under a point, by the call the webview has.
  function pointIn(px: number, py: number): { node: Node; offset: number } | null {
    const p = document.caretPositionFromPoint?.(px, py);
    if (p) return { node: p.offsetNode, offset: p.offset };
    const r = document.caretRangeFromPoint?.(px, py);
    return r ? { node: r.startContainer, offset: r.startOffset } : null;
  }

  // The sentence or the title under the pointer, washed by boxes laid
  // over its words.
  // The blurb of every card is one run of text with no element round any
  // sentence: the picked card's is a field, whose words are Tim's to
  // change, and WebKit breaks the lines of words cut into elements
  // elsewhere than those of the same words whole, so a card reflowed as it
  // was picked, found by Tim on 22 December 2026.
  type Grip = { card: number; field: Field; words: string; start: number; boxes: Box[] };
  let grip = $state<Grip | null>(null);
  const isTitle = (el: HTMLElement) => el.matches(".headline");
  const whole = (text: string) => [{ words: text.trim(), start: text.length - text.trimStart().length, end: text.trimEnd().length }];
  function gripAt(field: HTMLElement, c: DraftCard, px: number, py: number): Grip | null {
    const card = field.closest<HTMLElement>(".card");
    if (!card) return null;
    const { text, parts } = words(field);
    const title = isTitle(field);
    // Between a line of one sentence and one of the next, the press is on
    // the next. A title is held whole, however many sentences it is.
    for (const s of title ? whole(text) : spans(text).reverse()) {
      const rects = [...(spanOf(parts, s.start, s.end)?.getClientRects() ?? [])];
      // The wash reaches 3 px beside the words and 2 px over and under
      // them, 16 px high in lines of 19, and so does the press, so
      // between two of its lines is on it too.
      if (rects.some((r) => px >= r.left - 3 && px <= r.right + 3 && py >= r.top - 2 && py <= r.bottom + 2)) {
        return { card: c.at, field: title ? "headline" : "blurb", words: s.words, start: s.start, boxes: boxesOver(card, rects) };
      }
    }
    return null;
  }
  // Other words come under a hand at rest as the pane scrolls and as the
  // cards change, by Undo or by drafts that land: the sentence there now
  // is the one washed.
  function lookAgain() {
    if (!grip || held) return;
    const field = fieldOf(document.elementFromPoint(lastX, lastY));
    const card = field && root?.contains(field) ? [...root.querySelectorAll(".card")].indexOf(field.closest(".card")!) : -1;
    grip = field && cards[card] ? gripAt(field, cards[card], lastX, lastY) : null;
  }
  $effect(() => {
    void cards;
    untrack(lookAgain);
  });
  // Whether the hand is still on the sentence washed, which is then not
  // looked for again, nor drawn again.
  function onGrip(e: PointerEvent & { currentTarget: HTMLElement }, c: DraftCard): boolean {
    const card = grip?.card === c.at && (grip.field === "headline") === isTitle(e.currentTarget) && e.currentTarget.closest<HTMLElement>(".card");
    if (!card) return false;
    const at = card.getBoundingClientRect();
    const x = e.clientX - at.left - card.clientLeft;
    const y = e.clientY - at.top - card.clientTop;
    return grip!.boxes.some((b) => x >= b.x && x <= b.x + b.w && y >= b.y && y <= b.y + b.h);
  }
  // Only a hand that moves looks again: the webview may send a move of
  // its own, where the pointer stands, as the words under it change
  // while Tim types.
  let lastX = -1;
  let lastY = -1;
  function hovered(e: PointerEvent & { currentTarget: HTMLElement }, c: DraftCard) {
    const same = e.clientX === lastX && e.clientY === lastY;
    lastX = e.clientX;
    lastY = e.clientY;
    if (held || same || onGrip(e, c)) return;
    grip = gripAt(e.currentTarget, c, e.clientX, e.clientY);
  }

  // Whether Shift is down, so a sentence shows the hand that grabs only
  // while a press would drag it.
  let shift = $state(false);
  // The words of a field as it holds them, a line the webview broke with
  // a <br> as a line, and where each of its text nodes starts in them.
  function words(el: HTMLElement): { text: string; parts: { node: Node; start: number }[] } {
    let text = "";
    const parts: { node: Node; start: number }[] = [];
    const walk = (n: Node) => {
      for (const c of n.childNodes) {
        if (c instanceof Text) {
          parts.push({ node: c, start: text.length });
          text += c.data;
        } else if (c.nodeName === "BR") text += "\n";
        else walk(c);
      }
    };
    walk(el);
    return { text, parts };
  }

  // nearest is the place in the blurb a sentence would go, of those
  // before each sentence and after the last, whose spot in the words is
  // nearest the pointer, a line away counting as much as four letters'
  // widths beside it. Each place is read off the letter it stands before,
  // or after the last.
  function nearest(el: HTMLElement, px: number, py: number): Caret {
    const { text, parts } = words(el);
    let best: (Caret & { score: number }) | null = null;
    for (const at of slots(text)) {
      const end = at >= text.trimEnd().length && at > 0;
      const i = end ? at - 1 : at;
      const part = parts.findLast((p) => p.start <= i && i < p.start + (p.node as Text).data.length);
      let box: Line | undefined;
      if (part) {
        const r = document.createRange();
        r.setStart(part.node, i - part.start);
        r.setEnd(part.node, i - part.start + 1);
        const rects = r.getClientRects();
        box = linesOf(rects)[0] ?? rects[0];
      }
      box ??= el.getBoundingClientRect();
      const x = end && part ? box.right : box.left;
      const y = (box.top + box.bottom) / 2;
      const score = Math.max(0, box.top - py, py - box.bottom) * 4 + Math.abs(px - x);
      if (!best || score < best.score) best = { at, x, y, score };
    }
    return { at: best!.at, x: best!.x, y: best!.y };
  }

  // take puts a sentence into the picked card's blurb at a place, or
  // moves it there, at once in its field, and keeps it as Tim's edit.
  function take(sentence: string, at: number, from?: number) {
    const was = blurbNow();
    if (was === null) return;
    const { text: b, start } = place(was, at, sentence, from);
    if (b === was) return;
    const typing = keep({ blurb: b });
    const length = sentence.trim().length;
    if (blurb) landed(blurb, start, length);
    if (typing) void typeOn(start, start + length);
  }

  // retitle puts the title of another draft in place of a card's own: in
  // the picked card at once in its field, and in one not picked as into
  // puts a sentence there.
  async function retitle(c: DraftCard, title: string) {
    if (c.at === typed) keep({ headline: title });
    else await rewrite(c, { headline: title });
    if (headline && words(headline).text === title) landed(headline, 0, title.length);
  }

  // into puts a sentence into a card not picked, where it is let go of,
  // or moves it there within that card, and removeFrom takes one out of
  // a card not picked, let go of outside every card. Either picks that
  // card and keeps its words as Tim's own, as typing into it would, as
  // he asked on 21 December 2026: whatever is picked, every card works
  // the same, and one he typed into before keeps his words.
  async function into(c: DraftCard, sentence: string, at: number, from?: number) {
    const { text: b, start } = place(c.blurb, at, sentence, from);
    if (b === c.blurb) return;
    await rewrite(c, { blurb: b });
    if (blurb && words(blurb).text === b) landed(blurb, start, sentence.trim().length);
  }
  async function removeFrom(c: DraftCard, sentence: string, x: number, y: number, from?: number) {
    const b = without(c.blurb, sentence, from);
    if (b === c.blurb) return;
    if (!still) going = { n: (going?.n ?? 0) + 1, words: sentence.trim(), x, y };
    await rewrite(c, { blurb: b });
  }
  async function rewrite(c: DraftCard, to: Partial<Wording>) {
    today.seen(id, c);
    // Words typed on the card left are kept first, as a click on another
    // card keeps them.
    done();
    editing = null;
    if (!(await today.pick(id, c.n, c.at))) return;
    put(c.at, to.headline ?? c.headline, to.blurb ?? c.blurb);
    log();
    await saved;
    await tick();
  }

  // remove takes a sentence of the picked card out of its blurb, at once
  // in its field, and keeps that as Tim's edit. Its copy fades where it
  // was let go of, see .going.
  function remove(sentence: string, x: number, y: number, from?: number) {
    const was = blurbNow();
    if (was === null) return;
    const b = without(was, sentence, from);
    if (b === was) return;
    const typing = keep({ blurb: b });
    if (!still) going = { n: (going?.n ?? 0) + 1, words: sentence.trim(), x, y };
    let at = 0;
    while (at < b.length && b[at] === was[at]) at++;
    if (typing) void typeOn(at, at);
  }

  // Reduce Motion shows neither the wash fading where a sentence landed
  // nor the copy of one removed fading, since a stilled animation never
  // ends, see app.css.
  const still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

  // typeOn gives the keyboard back to the blurb, the words from start to
  // end marked, once the cards show the edit.
  async function typeOn(start: number, end: number) {
    await saved;
    await tick();
    if (!blurb) return;
    const parts = words(blurb).parts;
    let r = spanOf(parts, start, end);
    if (start === end) {
      const p = parts.findLast((p) => p.start <= start);
      r = p ? document.createRange() : null;
      r?.setStart(p!.node, Math.min(start - p!.start, (p!.node as Text).data.length));
    }
    blurb.focus();
    if (!r) return;
    const sel = getSelection();
    sel?.removeAllRanges();
    sel?.addRange(r);
  }
  let going = $state<{ n: number; words: string; x: number; y: number } | null>(null);

  // The picked card's blurb as its field holds it now, or null with no
  // card picked.
  function blurbNow(): string | null {
    const c = cards.find((c) => c.at === typed);
    if (!c) return null;
    return blurb ? words(blurb).text : c.blurb;
  }

  // keep puts a blurb or a headline in the picked card's field and keeps
  // it, with the other as it stands, as Tim's edit, which Cmd+Z takes back.
  // What was typed is kept with it, so leaving the field later keeps
  // nothing again. It says whether the keyboard was in the blurb.
  function keep(to: Partial<Wording>): boolean {
    const c = cards.find((c) => c.at === typed);
    if (!c) return false;
    today.seen(id, c);
    const typing = document.activeElement === blurb;
    if (saving) clearTimeout(saving);
    saving = null;
    unkept = null;
    editing = null;
    const h = to.headline ?? (headline ? oneLine(headline.textContent ?? "") : c.headline);
    const b = to.blurb ?? blurbNow() ?? c.blurb;
    if (headline && to.headline !== undefined) headline.textContent = h;
    if (blurb && to.blurb !== undefined) blurb.textContent = b;
    colour();
    follow(c.at, h, b);
    put(c.at, h, b);
    log();
    return typing;
  }

  // spanOf is the range over a field's words from start to end, counted
  // as words counts them, or null where they are not there.
  function spanOf(parts: { node: Node; start: number }[], start: number, end: number): Range | null {
    const len = (p: { node: Node }) => (p.node as Text).data.length;
    const a = parts.find((p) => p.start <= start && start < p.start + len(p));
    const b = parts.findLast((p) => p.start < end && end <= p.start + len(p));
    if (!a || !b) return null;
    const r = document.createRange();
    r.setStart(a.node, start - a.start);
    r.setEnd(b.node, end - b.start);
    return r;
  }

  // boxesOver lays the boxes of words, a box for each of their lines,
  // over the card, 3 px wider on either side and 2 px over and under, as
  // the wash of a sentence reaches.
  function boxesOver(card: HTMLElement, rects: Iterable<Line>): Box[] {
    const at = card.getBoundingClientRect();
    return apart(linesOf(rects), 2).map((b) => {
      const y = Math.round(b.top - at.top - card.clientTop);
      return {
        x: Math.round(b.left - at.left - card.clientLeft) - 3,
        y,
        w: Math.round(b.right - b.left) + 6,
        h: Math.round(b.bottom - at.top - card.clientTop) - y,
      };
    });
  }

  // The wash over a sentence where it landed, a box for each of its
  // lines, laid over the words of the card, read off the words once
  // as it lands. It fades by itself, see .flash.
  type Box = { x: number; y: number; w: number; h: number };
  let flash = $state<{ n: number; boxes: Box[] } | null>(null);
  function landed(el: HTMLElement, start: number, length: number) {
    const card = el.closest<HTMLElement>(".card");
    const r = spanOf(words(el).parts, start, start + length);
    if (!card || !r || still) return;
    flash = { n: (flash?.n ?? 0) + 1, boxes: boxesOver(card, r.getClientRects()) };
  }

  // The switch on a card Tim typed into: his words or the model's, and
  // what it shows goes in.
  function swap(e: MouseEvent, c: DraftCard) {
    e.stopPropagation();
    void today.pick(id, c.n === -1 ? c.at : -1, c.at);
  }
</script>

<svelte:window
  onkeydown={(e) => e.key === "Shift" && (shift = true)}
  onkeyup={(e) => e.key === "Shift" && (shift = false)}
  onblur={() => {
    shift = false;
    if (!held) grip = null;
  }}
  onpointerup={released}
/>
<svelte:document onselectionchange={select} onscrollcapture={lookAgain} />

<div
  class="cards"
  {inert}
  role={cards.length > 0 ? "radiogroup" : "group"}
  aria-label="Drafts"
  bind:this={root}
  onpointermove={(e) => (shift = e.shiftKey)}
  onpointerdown={(e) => (pressed = { x: e.clientX, y: e.clientY })}
  ondragstart={(e) => !fieldOf(e.target as Node)?.isContentEditable && e.preventDefault()}
>
  {#each cards as c, i (keyOf(c))}
    {const on = $derived(c.at === typed)}
    {const was = $derived(today.before(id, c))}
    {const now = $derived(asTyped(c))}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      class={["card", { on, marked: marked(i) }]}
      role="radio"
      aria-checked={on}
      aria-label={names[i]}
      tabindex={on ? -1 : 0}
      onclick={(e) => clickedCard(e, c)}
      onkeydown={(e) => pressedCard(e, c)}
      onfocusout={on ? left : undefined}
    >
      {#if marked(i)}<Found at={alikeIn(i)} />{/if}
      <span class="top">
        <span class="name"><span class="dot" aria-hidden="true"></span>{names[i]}</span>
        <span class="end">
          {#if c.at === lostAt}<span class="lost">Not saved</span>{/if}
          {#if now.edited}
            <button
              class="swap"
              data-log="{names[i]}, show {now.n === -1 ? 'Original' : 'Yours'}"
              onclick={(e) => swap(e, now)}>{now.n === -1 ? "Original" : "Yours"}</button
            >
          {/if}
          <span class="num">{c.at === changing ? follows?.seconds : c.seconds} s</span>
        </span>
      </span>
      {#if on}
        <span
          class={["headline field", grabs(c, "headline")]}
          role="textbox"
          tabindex="0"
          aria-label="Headline"
          contenteditable="plaintext-only"
          spellcheck={spelling.on}
          bind:this={headline}
          {@attach fromAction(text, () => c.headline)}
          {@attach fromAction(tagged, () => inHeadline(c.headline))}
          {@attach fromAction(unstated, () => ({ marks: c.unstated, text: c.headline }))}
          {@attach fromAction(yellow, () => ({ at: alikeIn(i).headline, text: c.headline }))}
          {@attach fromAction(faded, () => ({ at: heldIn(c, "headline"), text: c.headline }))}
          oninput={changed}
          onpointermove={(e) => hovered(e, c)}
          onpointerleave={() => !held && (grip = null)}
          onpointerdown={(e) => hold(e, c)}
          onmousedown={(e) => e.shiftKey && grip && e.preventDefault()}
          onkeydown={(e) => key(e, "headline")}
        ></span>
        <span
          class={["blurb field", grabs(c, "blurb")]}
          role="textbox"
          tabindex="0"
          aria-label="Blurb"
          aria-multiline="true"
          contenteditable="plaintext-only"
          spellcheck={spelling.on}
          bind:this={blurb}
          {@attach fromAction(text, () => c.blurb)}
          {@attach fromAction(tagged, () => inBlurb(c.blurb, c.headline))}
          {@attach fromAction(unstated, () => ({ marks: c.unstated, text: c.blurb }))}
          {@attach fromAction(polished, () => ({ was: was?.blurb ?? null, text: c.blurb }))}
          {@attach fromAction(yellow, () => ({ at: alikeIn(i).blurb, text: c.blurb }))}
          {@attach fromAction(faded, () => ({ at: heldIn(c, "blurb"), text: c.blurb }))}
          oninput={changed}
          onclick={(e) => !drag.dropped && clicked(e)}
          onpointermove={(e) => hovered(e, c)}
          onpointerleave={() => !held && (grip = null)}
          onpointerdown={(e) => hold(e, c)}
          onmousedown={(e) => e.shiftKey && grip && e.preventDefault()}
          onkeyup={(e) => (["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key) && !pop?.tag ? listAtCaret() : undefined)}
          onkeydown={(e) => key(e, "blurb")}
          onblur={(e) => !(e.currentTarget as HTMLElement).closest(".card")?.contains(e.relatedTarget as Node | null) && (pop = null)}
        ></span>
        {#if pop}
          <TagPop
            bind:this={panel}
            tag={pop.tag}
            items={pop.items}
            refused={pop.refused}
            why={pop.why}
            full={pop.full ? tagging.most : 0}
            top={pop.top}
            bottom={pop.bottom}
            onopen={(network, handle) => {
              pop = null;
              api.openProfile(network, handle).catch((e) => toasts.say("tags", errorText(e), { report: true }));
            }}
            onremove={untag}
            onpick={tagWith}
            onpaste={pasted}
            onclose={() => (pop = null)}
          />
        {/if}
        {#if flash}
          {#key flash.n}
            {#each flash.boxes as b, k (k)}
              <span
                class="flash"
                aria-hidden="true"
                style:translate="{b.x}px {b.y}px"
                style:width="{b.w}px"
                style:height="{b.h}px"
                onanimationend={() => k === 0 && (flash = null)}
              ></span>
            {/each}
          {/key}
        {/if}
      {:else}
        <span
          class={["headline selectable", grabs(c, "headline")]}
          {@attach fromAction(unstated, () => ({ marks: c.unstated, text: c.headline }))}
          {@attach fromAction(tagged, () => inHeadline(c.headline))}
          {@attach fromAction(yellow, () => ({ at: alikeIn(i).headline, text: c.headline }))}
          {@attach fromAction(faded, () => ({ at: heldIn(c, "headline"), text: c.headline }))}
          role="presentation"
          onpointermove={(e) => hovered(e, c)}
          onpointerleave={() => !held && (grip = null)}
          onpointerdown={(e) => hold(e, c)}
          onmousedown={(e) => e.shiftKey && grip && e.preventDefault()}>{c.headline}</span
        >
        <span
          class={["blurb selectable", grabs(c, "blurb")]}
          {@attach fromAction(unstated, () => ({ marks: c.unstated, text: c.blurb }))}
          {@attach fromAction(polished, () => ({ was: was?.blurb ?? null, text: c.blurb }))}
          {@attach fromAction(tagged, () => inBlurb(c.blurb, c.headline))}
          {@attach fromAction(grey, () => ({ at: known[i], text: c.blurb }))}
          {@attach fromAction(yellow, () => ({ at: alikeIn(i).blurb, text: c.blurb }))}
          {@attach fromAction(faded, () => ({ at: heldIn(c, "blurb"), text: c.blurb }))}
          role="presentation"
          onpointermove={(e) => hovered(e, c)}
          onpointerleave={() => !held && (grip = null)}
          onpointerdown={(e) => hold(e, c)}
          onmousedown={(e) => e.shiftKey && grip && e.preventDefault()}>{c.blurb}</span
        >
      {/if}
      {#each grip?.card === c.at ? grip.boxes : [] as b, k (k)}
        <!-- The sentence under the pointer, washed, and faded while it is
             held. -->
        <span
          class={["wash", { held: held?.moved }]}
          aria-hidden="true"
          style:translate="{b.x}px {b.y}px"
          style:width="{b.w}px"
          style:height="{b.h}px"
        ></span>
      {/each}
      {#each held?.over?.card === c.at ? held.over.boxes : [] as b, k (k)}
        <!-- The title a title held over the card would take the place of. -->
        <span
          class="wash"
          aria-hidden="true"
          style:translate="{b.x}px {b.y}px"
          style:width="{b.w}px"
          style:height="{b.h}px"
        ></span>
      {/each}
    </div>
  {/each}
  {#each { length: cards.length > 0 ? 0 : waiting }, i (i)}
    <div class={["card waiting", { breathing: drafting && !stopping }]} style:--breath-in="{i * 200}ms">
      <span class="wait">{drafting ? (stopping ? "Stopping" : "Writing") : "Not written yet"}</span>
    </div>
  {/each}
</div>
{#if held?.caret}
  <!-- Where the sentence would go, a caret as high as a line of the
       blurb. -->
  <div class="caret" aria-hidden="true" style:translate="{Math.round(held.caret.x) - 1}px {Math.round(held.caret.y - 9.5)}px"></div>
{/if}
{#if held?.moved}
  <!-- The copy of the sentence held, which follows the hand. -->
  <!-- It hangs right of the hand, kept inside the window by its own
       width, so a sentence taken near the app's right edge stays whole. -->
  <!-- Out of every card, a sentence shows the bin: let go of there, it
       is removed from its card. -->
  <div
    class={["lifted", { out: held.out }]}
    data-private
    aria-hidden="true"
    style:translate="min({Math.round(held.x)}px, calc(100dvw - 100% - 2 * var(--gap))) {Math.round(held.y)}px"
  >
    {#if held.out}<span class="bin"><Icon name="trash" /></span>{/if}<span class={["said", { title: held.field === "headline" }]}>{held.words.trim()}</span>
  </div>
{/if}
{#if going}
  {#key going.n}
    <!-- The sentence removed, fading where it was let go of. -->
    <div
      class="lifted out going"
      data-private
      aria-hidden="true"
      style:translate="min({Math.round(going.x)}px, calc(100dvw - 100% - 2 * var(--gap))) {Math.round(going.y)}px"
      onanimationend={() => (going = null)}
    >
      <span class="bin"><Icon name="trash" /></span><span class="said">{going.words}</span>
    </div>
  {/key}
{/if}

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
     typed in has an edge of ink, 1.5 px, every other a line. The
     tag's menu and the @ list hang over the card's foot onto what is
     under it, so a draft card does not clip as app.css's cards do. */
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
    cursor: default;
  }

  /* The edge says the keyboard is in the card and goes with it, and the dot
     says which card is picked: an edge that stayed after Escape read as
     focus, as Tim said on 28 December 2026. */
  .card:has(.field:focus) {
    border-color: var(--text);
    box-shadow: 0 0 0 0.5px var(--text);
  }

  /* A card with words marked is a layer of its own, so the yellow lies
     behind its words and over the card, see Found. */
  .card.marked {
    isolation: isolate;
  }

  /* The ground of the page's lists, under the pointer and for as long as
     the card is picked, so a press changes nothing that shows but the
     dot, and the edge once it is typed in, and the headline and the blurb typed into have no
     ground of their own, as Tim asked on 22 December 2026. */
  .card.on,
  .card:not(.waiting):hover {
    background: var(--ink-1);
  }

  /* A card waiting for its draft: a dashed edge round the place the
     draft will stand in, about as tall as one, and what it waits for in
     its middle, with no dot and no name, since there is nothing to pick
     yet, as Tim asked on 15 December 2026. */
  .card.waiting {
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

  .lost {
    color: var(--err);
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

  /* A title emptied keeps its line, so another can be seen going there. */
  .headline.selectable {
    min-height: 21px;
  }

  .blurb {
    font-size: var(--size-m);
    line-height: 19px;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }

  /* The sentence where it landed in the picked card, washed as it was
     held and fading out. It lies over the words, as a selection does. */
  .flash {
    position: absolute;
    left: 0;
    top: 0;
    border-radius: 2px;
    background: var(--hold-wash);
    pointer-events: none;
    animation: landed 1400ms ease-out forwards;
  }

  @keyframes landed {
    0%,
    40% {
      opacity: 1;
    }
    100% {
      opacity: 0;
    }
  }

  /* Where the sentence held would go into the picked card's blurb, a
     caret 2 px wide in the blue of the sentence, as high as a line of
     the blurb, 19 px. */
  .caret {
    position: fixed;
    z-index: 30;
    left: 0;
    top: 0;
    width: 2px;
    height: 19px;
    border-radius: 1px;
    background: var(--hold);
    pointer-events: none;
  }

  /* The sentence on its way, on a raised layer under the pointer, which
     it lets through, as a story on its way to a tab is drawn, see Today,
     in the words of a blurb. */
  .lifted {
    position: fixed;
    z-index: 30;
    left: var(--gap);
    top: var(--gap);
    max-width: 320px;
    padding: 8px 12px;
    border-radius: var(--radius-m);
    background: var(--raised);
    box-shadow: var(--float);
    font-size: var(--size-m);
    line-height: 19px;
    pointer-events: none;
  }

  /* Out of every card, a sentence would be removed from its card: the
     bin before its words, in the colour of a warning, as the bin of a
     model in Settings wears it, and the words faded, as they will go. */
  .lifted.out {
    display: flex;
    gap: 8px;
    align-items: flex-start;
  }

  .lifted .bin {
    display: flex;
    flex: none;
    height: 19px;
    align-items: center;
    color: var(--warn);
  }

  /* A title on its way looks as it does on its card. */
  .said.title {
    font-family: var(--serif);
    font-size: var(--size-l);
    font-weight: 700;
    line-height: 21px;
  }

  .lifted.out .said {
    opacity: var(--dimmed);
  }

  /* Removed, it fades where it was let go of. */
  .lifted.going {
    animation: going 240ms ease-out forwards;
  }

  @keyframes going {
    to {
      opacity: 0;
      scale: 0.96;
    }
  }

  /* The sentence under the pointer, washed in blue over its words, the
     way macOS marks text, and faded with its words while it is held,
     where it stands, see ::highlight(held) in app.css. Its corners are
     2 px, as subtle as Tim asked on 20 December 2026. */
  .wash {
    position: absolute;
    left: 0;
    top: 0;
    border-radius: 2px;
    background: var(--hold-wash);
    pointer-events: none;
  }

  .wash.held {
    opacity: var(--dimmed);
  }

  .headline.grab,
  .blurb.grab {
    cursor: grab;
  }

  .headline.grabbing,
  .blurb.grabbing {
    cursor: grabbing;
  }

  /* The words of the card in the brief are typed into where they stand,
     with a caret and nothing else, whether the keyboard is in them or
     not. The press reaches 2 px over and under them and 4 px beside. */
  .field {
    display: block;
    margin: -2px -4px;
    padding: 2px 4px;
    outline: none;
    cursor: text;
    white-space: pre-wrap;
  }
</style>
