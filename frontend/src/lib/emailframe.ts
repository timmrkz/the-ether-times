// The one script the email's frame runs, put into its page as text by
// BriefPreview.svelte. The frame has an origin of its own, so the script
// reaches nothing of the app: it says what a hand did there and is told
// what to show, in messages.
//
// The email is the HTML that goes out, and stays it. What is typed into
// is the page the frame holds: the headline of a story and its blurb
// each become a field where they stand, with no word moved, and what is
// typed is said to the app, which keeps it in the story's draft, see
// review.EditEmail. The app then shows the email made from it, put in in
// one step with the page where it was scrolled to.

import type { EmailWords, PreviewField } from "./api";
import type { Mark } from "./tags";

// What the frame says, by kind.
export type FromFrame =
  // The page is there, and shows what it is told from now on.
  | { kind: "ethertimes-ready" }
  // The story gone into, the draft it shows and what it reads, "" once it
  // is left.
  | { kind: "ethertimes-typing"; story: string; draft: number; words: EmailWords }
  // What the email reads there now, and its letters as the page counts
  // them, which its marks are named by, see ethertimes-marks, null where
  // there is nothing to colour and was nothing before.
  | { kind: "ethertimes-typed"; story: string; words: EmailWords; letters: EmailWords | null }
  // Cmd and a key that is Today's, pressed in a field.
  | { kind: "ethertimes-key"; key: string; shift: boolean }
  // A click on a tag, on a link, and on nothing that takes it.
  | { kind: "ethertimes-tag"; handle: string; link: string; x: number; y: number }
  | { kind: "ethertimes-open"; link: string }
  | { kind: "ethertimes-clicked" }
  // The pointer came onto the email, or left it.
  | { kind: "ethertimes-pointer"; on: boolean }
  | { kind: "ethertimes-scroll"; top: number };

// What the frame is told: the email of a brief to show, the stories to
// type into, how many cashtags a story may hold, 0 for as many as it
// likes, and the keys that with Cmd are Today's from a field too, see
// cmdKeys, what is coloured in the letters of a story as they were typed,
// its tag and its cashtags, the email as it reads by now while a story is
// typed into, of which only the line under its heading is taken, whether Cmd is held while the keyboard is the
// app's, and Undo or Redo of the Edit menu, chosen while a story is typed
// into. lost is what stories read whose words could not be saved, shown
// in place of what the email has of them, see lib/saves.svelte.ts.
export type ToFrame =
  | { kind: "ethertimes-show"; brief: string; html: string; fields: PreviewField[]; most: number; keys: string[]; lost: ({ story: string } & EmailWords)[] }
  | { kind: "ethertimes-marks"; story: string; letters: EmailWords; marks: { headline: Mark[]; blurb: Mark[] } }
  | { kind: "ethertimes-line"; html: string }
  | { kind: "ethertimes-cmd"; on: boolean }
  | { kind: "ethertimes-undo"; what: "undo" | "redo" };

// emailFrame is the script itself. It is written out as text, so it uses
// nothing of this file or any other but types.
export function emailFrame() {
  const say = (m: FromFrame) => parent.postMessage(m, "*");
  const root = document.documentElement;
  const fieldOf = (at: EventTarget | null) => (at instanceof Element ? at.closest<HTMLElement>("[data-field]") : null);
  const byStory = (story: string, name: string) => document.querySelector<HTMLElement>(`[data-field="${name}"][data-story="${CSS.escape(story)}"]`);

  // innerText, as a card's blurb is read: a paragraph is an empty line
  // apart from the next, and a line broken is one.
  const words = (story: string): EmailWords => ({ headline: byStory(story, "headline")?.textContent ?? "", blurb: byStory(story, "blurb")?.innerText ?? "" });

  // The letters of a field and where each of its texts starts in them, a
  // line broken with a <br> as a line and a paragraph a line apart from
  // the one before.
  function read(el: HTMLElement | null) {
    let text = "";
    const parts: { node: Text; start: number }[] = [];
    const walk = (n: Node) => {
      for (const c of n.childNodes) {
        if (c instanceof Text) {
          parts.push({ node: c, start: text.length });
          text += c.data;
        } else if (c.nodeName === "BR") text += "\n";
        else {
          if (c.nodeName === "P" && text) text += "\n";
          walk(c);
        }
      }
    };
    if (el) walk(el);
    return { text, parts };
  }
  const letters = (story: string): EmailWords | null => {
    const [h, b] = [byStory(story, "headline"), byStory(story, "blurb")];
    const bare = [h, b].every((el) => !el || (!marked.get(el)?.length && !/[$@]/.test(el.textContent ?? "")));
    return bare ? null : { headline: read(h).text, blurb: read(b).text };
  };

  // The story typed into, "" for none.
  let typing = "";
  // What it read as it was gone into, whether it was typed into since and
  // how many steps of that Undo took back.
  let entry = "";
  let typedSince = false;
  let undone = 0;
  let stepping = false;
  // What the app said last to show, and whether a hand changed the page
  // since, which then is not what the email reads any more.
  let shown = "";
  let brief = root.dataset.brief ?? "";
  let touched = false;
  // The keys that with Cmd are Today's from a field too, as told.
  let keys: string[] = [];
  // An email told while the caret was already on its way into a field,
  // shown once the field is left, unless what is typed there makes it old.
  let later: Extract<ToFrame, { kind: "ethertimes-show" }> | null = null;

  function show(d: Extract<ToFrame, { kind: "ethertimes-show" }>) {
    later = null;
    if (typing && document.hasFocus() && fieldOf(document.activeElement)) {
      later = d;
      return;
    }
    typing = "";
    const now = JSON.stringify([d.html, d.fields, d.most, d.lost]);
    if (now === shown && !touched) return;
    // A page made with no email in it yet starts where it was left once
    // the first comes, see BriefPreview.svelte.
    const blank = document.body.childElementCount === 0;
    const top = d.brief !== brief ? 0 : blank ? Number(root.dataset.top ?? 0) : scrollY;
    shown = now;
    brief = d.brief;
    touched = false;
    document.body.innerHTML = d.html;
    dress(d.fields, d.most);
    for (const was of d.lost) {
      // The mark over them is the page's stylesheet's, so it is no letter
      // of theirs.
      byStory(was.story, "headline")?.setAttribute("data-lost", "");
      for (const name of ["headline", "blurb"] as const) {
        const el = byStory(was.story, name);
        if (!el) continue;
        marked.delete(el);
        el.textContent = was[name];
      }
    }
    if (d.lost.length > 0) paint();
    scrollTo(0, top);
    if (blank && top > 0) void document.fonts.ready.then(() => scrollTo(0, top));
  }

  // dress makes fields of the stories that may be typed into. A story's
  // blurb is the paragraphs after its headline, in one field. The app
  // names each story by its headline too: a page that does not read as
  // it says takes no typing there, rather than on another story.
  function dress(fields: PreviewField[], most: number) {
    marked.clear();
    const heads = [...document.querySelectorAll("h3")];
    for (const f of fields) {
      const head = heads[f.at];
      if (!head || head.textContent !== f.headline) continue;
      const paragraphs: Element[] = [];
      for (let p = head.nextElementSibling; p?.nodeName === "P"; p = p.nextElementSibling) paragraphs.push(p);
      // The headline is the link to the story's source, which a click
      // with Cmd opens, as in every editor on the Mac.
      const link = head.querySelector("a[href]");
      if (link) {
        head.dataset.link = link.getAttribute("href") ?? "";
        link.replaceWith(...link.childNodes);
      }
      field(head, f, "headline", "Headline");
      if (paragraphs.length > 0) {
        const blurb = document.createElement("div");
        // The words' own type, for those typed once the paragraphs that
        // carry it are gone.
        blurb.style.cssText = paragraphs[0].getAttribute("style") ?? "";
        head.after(blurb);
        blurb.append(...paragraphs);
        for (const br of blurb.querySelectorAll("br")) br.replaceWith("\n");
        // A tag is an element still, which a click opens the menu of, and
        // no link, which would be dragged as one.
        for (const a of blurb.querySelectorAll<HTMLElement>("a[data-tag]")) {
          a.dataset.link = a.getAttribute("href") ?? "";
          a.removeAttribute("href");
          mark(blurb, a.firstChild, false);
        }
        field(blurb, f, "blurb", "Blurb");
      }
      // The colour of a tag and a cashtag lies over the words, as on a
      // draft's card, so what is typed after one is not of its colour.
      for (const el of [head, ...paragraphs]) {
        for (const cash of el.querySelectorAll<HTMLElement>("[data-cashtag]")) {
          const words = cash.firstChild;
          cash.replaceWith(...cash.childNodes);
          mark(fieldOf(el) ?? head, words, most > 0 && Number(cash.dataset.cashtag) > most);
        }
      }
    }
    paint();
  }
  // The words coloured in each field, in the blue of a tag, or out, in the
  // red of what does not go out as it stands.
  const marked = new Map<HTMLElement, { range: Range; out: boolean }[]>();
  function paint() {
    if (!("highlights" in CSS)) return;
    const all = [...marked.values()].flat();
    for (const [name, out] of [["tag", false], ["tag-out", true]] as const) CSS.highlights.set(name, new Highlight(...all.filter((m) => m.out === out).map((m) => m.range)));
  }
  function mark(el: HTMLElement, words: Node | null, out: boolean) {
    if (!(words instanceof Text)) return;
    const range = document.createRange();
    range.setStart(words, 0);
    range.setEnd(words, words.length);
    marked.set(el, [...(marked.get(el) ?? []), { range, out }]);
  }
  // recolour colours a story as it is typed into, as the app says of the
  // letters it was told, which are typed on when they are not the page's
  // any more, and then the next answer is on its way.
  function recolour(d: Extract<ToFrame, { kind: "ethertimes-marks" }>) {
    for (const name of ["headline", "blurb"] as const) {
      const el = byStory(d.story, name);
      const { text, parts } = read(el);
      if (!el || text !== d.letters[name]) continue;
      marked.set(
        el,
        d.marks[name].flatMap(({ start, end, out }) => {
          const from = parts.findLast((p) => p.start <= start);
          const to = parts.findLast((p) => p.start < end);
          if (!from || !to) return [];
          const range = document.createRange();
          range.setStart(from.node, start - from.start);
          range.setEnd(to.node, end - to.start);
          return [{ range, out }];
        }),
      );
    }
    paint();
  }
  // reline puts the line under the heading as the email has it by now,
  // whose {minutes} follows the words typed. Nothing else is taken over.
  function reline(html: string) {
    const line = document.querySelector("h2");
    const now = new DOMParser().parseFromString(html, "text/html").querySelector("h2");
    if (line && now && line.textContent !== now.textContent) line.textContent = now.textContent;
  }
  function field(el: HTMLElement, f: PreviewField, name: "headline" | "blurb", label: string) {
    el.dataset.field = name;
    el.dataset.story = f.story;
    el.dataset.draft = String(f.draft);
    el.setAttribute("contenteditable", "plaintext-only");
    el.setAttribute("role", "textbox");
    el.setAttribute("aria-label", label);
    if (name === "blurb") el.setAttribute("aria-multiline", "true");
    el.spellcheck = true;
  }

  addEventListener("message", (e: MessageEvent<ToFrame>) => {
    if (e.source !== parent) return;
    if (e.data.kind === "ethertimes-show") {
      keys = e.data.keys;
      show(e.data);
    } else if (e.data.kind === "ethertimes-marks") recolour(e.data);
    else if (e.data.kind === "ethertimes-line") reline(e.data.html);
    else if (e.data.kind === "ethertimes-cmd") root.classList.toggle("cmd", e.data.on);
    else if (e.data.kind === "ethertimes-undo") step(e.data.what);
  });

  // Undo and Redo go no further back than to where the story was gone
  // into. The page keeps one line of steps for every field, so Undo went
  // on into the story typed into before, whose words were kept already.
  function step(what: "undo" | "redo") {
    if (!typing || (what === "undo" ? !typedSince : undone === 0)) return;
    stepping = true;
    document.execCommand(what);
    stepping = false;
    undone += what === "undo" ? 1 : -1;
    typedSince = JSON.stringify(words(typing)) !== entry;
  }

  document.addEventListener("focusin", (e) => {
    const { story = "", draft } = fieldOf(e.target)?.dataset ?? {};
    if (story === typing) return;
    typing = story;
    entry = JSON.stringify(words(story));
    typedSince = false;
    undone = 0;
    say({ kind: "ethertimes-typing", story, draft: Number(draft ?? -1), words: words(story) });
  });
  document.addEventListener("focusout", (e) => {
    if (!typing || fieldOf(e.relatedTarget)) return;
    typing = "";
    say({ kind: "ethertimes-typing", story: "", draft: -1, words: words("") });
    if (later && !touched) show(later);
  });
  document.addEventListener("input", (e) => {
    const story = fieldOf(e.target)?.dataset.story;
    if (!story) return;
    touched = true;
    byStory(story, "headline")?.removeAttribute("data-lost");
    if (!stepping) {
      typedSince = true;
      undone = 0;
    }
    say({ kind: "ethertimes-typed", story, words: words(story), letters: letters(story) });
  });

  // The keys of a field are those of a card, see Drafts.svelte: Enter in
  // the headline goes on to the blurb, and in the blurb, or Escape
  // anywhere, lets go. Shift Enter breaks a line of the blurb.
  document.addEventListener("keydown", (e) => {
    held(e);
    const at = fieldOf(e.target);
    if (!at || e.isComposing) return;
    const headline = at.dataset.field === "headline";
    if (e.key === "Escape" || (e.key === "Enter" && (headline || !e.shiftKey))) {
      e.preventDefault();
      const blurb = headline && e.key === "Enter" ? byStory(at.dataset.story ?? "", "blurb") : null;
      if (blurb) caretAtEnd(blurb);
      else at.blur();
    } else if (e.metaKey && !e.altKey && !e.ctrlKey && keys.includes(cmdKey(e))) {
      // Today's own, which work in every field of the app.
      e.preventDefault();
      say({ kind: "ethertimes-key", key: e.key, shift: e.shiftKey });
    }
  });
  // The key as the app writes it, see written in lib/shortcuts.ts: Shift
  // counts with a letter alone.
  function cmdKey(e: KeyboardEvent) {
    const key = e.key.toLowerCase();
    return (e.shiftKey && key !== e.key.toUpperCase() ? "shift+" : "") + key;
  }
  function caretAtEnd(el: HTMLElement) {
    el.focus();
    const sel = getSelection();
    sel?.selectAllChildren(el);
    sel?.collapseToEnd();
  }

  // A link let go of outside a field would open in place of the app, see
  // drop.ts, whose rule this is.
  for (const kind of ["dragover", "drop"] as const) {
    document.addEventListener(kind, (e) => {
      if (fieldOf(e.target instanceof Text ? e.target.parentElement : e.target)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "none";
    });
  }

  // While Cmd is held, a headline under the pointer shows the link it is.
  function held(e: KeyboardEvent | PointerEvent) {
    root.classList.toggle("cmd", e.metaKey);
  }
  document.addEventListener("keyup", held);
  document.addEventListener("pointermove", held);

  // What a press is about when it is no typing: a tag, whose menu a
  // click opens, and with Cmd held a headline, whose source it opens.
  const tagOf = (e: MouseEvent) => (e.target instanceof Element ? e.target.closest<HTMLElement>("a[data-tag]") : null);
  const sourceOf = (e: MouseEvent) => (e.metaKey ? (fieldOf(e.target)?.dataset.link ?? "") : "");
  document.addEventListener("mousedown", (e) => {
    if (e.button === 0 && (tagOf(e) || sourceOf(e))) e.preventDefault();
  });
  document.addEventListener("click", (e) => {
    const tag = tagOf(e);
    const source = sourceOf(e);
    const link = e.target instanceof Element ? e.target.closest("a[href]") : null;
    if (tag || source || link) e.preventDefault();
    if (tag || source) fieldOf(document.activeElement)?.blur();
    if (tag) {
      say({ kind: "ethertimes-tag", handle: tag.dataset.tag ?? "", link: tag.dataset.link ?? tag.getAttribute("href") ?? "", x: e.clientX, y: e.clientY });
      return;
    }
    const open = source || link?.getAttribute("href");
    if (open) say({ kind: "ethertimes-open", link: open });
    const sel = getSelection();
    if (!fieldOf(document.activeElement) && (!sel || sel.isCollapsed)) say({ kind: "ethertimes-clicked" });
  });

  for (const kind of ["mouseenter", "mouseleave"]) root.addEventListener(kind, () => say({ kind: "ethertimes-pointer", on: kind === "mouseenter" }));
  addEventListener("scroll", () => say({ kind: "ethertimes-scroll", top: scrollY }), { passive: true });

  // The page starts where it was left, before it is first painted, and
  // again once its faces are in, which make it as tall as it was.
  document.addEventListener("DOMContentLoaded", () => {
    const top = Number(root.dataset.top ?? 0);
    if (top > 0) {
      scrollTo(0, top);
      void document.fonts.ready.then(() => scrollTo(0, top));
    }
    say({ kind: "ethertimes-ready" });
  });
}
