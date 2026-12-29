<script lang="ts">
  // The preview of the email, in the pane in place of a story, as the
  // mockup's Today with the preview draws it, see the spec's Today:
  // Preview shows the email in the same place. What it shows is the very
  // HTML Ghost sends, made from the brief's Markdown, see internal/brief,
  // so the preview equals what goes out. It is drawn as a mail app draws
  // an email, on a page of its own in the app's theme, dark in the dark
  // one as Mail shows an email, which Tim asked for, 11 December 2026.
  //
  // Over it only the subject, one line as a mail app shows it, the text
  // itself, edited where it stands, and back to the Subject in Settings
  // once emptied. Tim found a blank field to retype the whole subject in
  // no use, 11 December 2026. The checks
  // are in each story's pane and behind the count beside Publish, so the
  // email has the pane, as Tim asked on 11 December 2026. Publish is first in
  // the head, and only there, as Tim asked on 15 December 2026: the brief
  // is sent from where it is read. A test is sent from it, with Send a
  // test picked on its icon, see Publish.svelte, and the head says when
  // the last went.
  //
  // A copy button shows at the end of the subject and in the top right
  // corner of the email while the pointer is on either, on every brief,
  // sent or not, whatever Settings publishes to, as Tim asked on 28
  // December 2026. With Substack on, which lets no app post, it is also
  // how the brief gets there. It says it copied in the same frame, as the
  // copy on Updates does.
  //
  // Everything here is what the brief says, so the pane is data-private.
  import { onDestroy, onMount, untrack } from "svelte";
  import { Popover } from "bits-ui";
  import { api, errorText, onUndo, type TagRow } from "../lib/api";
  import { live, out, places, placeWords, socialWords, stepWords, SUBSTACK, testWords, toCheck, wentWords, type Place } from "../lib/brief";
  import { reporting } from "../lib/reporting.svelte";
  import { preview } from "../lib/preview.svelte";
  import type { Where, Wording } from "../lib/saves.svelte";
  import { SubjectTyping } from "../lib/subject.svelte";
  import { act } from "../lib/said";
  import { findTags, marksIn, taggingOf, tagOf, withoutTag } from "../lib/tags";
  import { caretLeaves } from "../lib/keys";
  import { emailFrame, type FromFrame, type ToFrame } from "../lib/emailframe";
  import { tags } from "../lib/tags.svelte";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";
  import { keymap } from "../lib/keymap.svelte";
  import { cmdKeys } from "../lib/today";
  import { mailTyping } from "../lib/typing.svelte";
  import Icon from "./Icon.svelte";
  import Reword from "./Reword.svelte";
  import TagPop from "./TagPop.svelte";
  import Publish from "./Publish.svelte";
  import ReadingTime from "./ReadingTime.svelte";

  // Whether the app wears its dark theme, from Settings or the system,
  // see lib/theme.ts, followed as it changes, and the colours of the pane
  // in it, which the email's page wears so it is no box in the pane: its
  // paper, and its ink, which the email's words take, as they take the
  // mail template's in a mail app and the site's on the web.
  let dark = $state(false);
  let paper = $state("#ffffff");
  let ink = $state("#111214");
  let edge = $state("24px");
  let err = $state("#d0021b");
  // The email of the brief on Today, read again when another brief comes
  // on, so the preview stays open from day to day, as Tim asked, 12
  // December 2026.
  const brief = $derived(today.now?.brief);
  // Whether the email read last is from before something changed on Today,
  // a word typed on a card above all: it is not shown then, but the one
  // read now, once what was typed is kept, as Tim asked on 24 December
  // 2026. The page is made meanwhile, so nothing waits for it.
  let old = $state(untrack(() => !!preview.now && (preview.left !== today.now || today.typedInto())));
  onDestroy(() => (preview.left = today.now));
  $effect(() => {
    void brief;
    untrack(() => void today.saves.settled().then(() => preview.load()).finally(() => (old = false)));
  });
  // The Go side tells the email again while it is open, see
  // preview.watch.
  onMount(() => {
    preview.watch(true);
    return () => preview.watch(false);
  });
  onMount(() => {
    const system = matchMedia("(prefers-color-scheme: dark)");
    const read = () => {
      const theme = document.documentElement.dataset.theme;
      dark = theme ? theme === "dark" : system.matches;
      const root = getComputedStyle(document.documentElement);
      paper = root.getPropertyValue("--ink-0").trim() || "#ffffff";
      ink = root.getPropertyValue("--text").trim() || "#111214";
      err = root.getPropertyValue("--err").trim() || "#d0021b";
      edge = root.getPropertyValue("--edge").trim() || "24px";
    };
    read();
    system.addEventListener("change", read);
    const watch = new MutationObserver(read);
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    return () => {
      system.removeEventListener("change", read);
      watch.disconnect();
    };
  });

  const p = $derived(preview.now);

  // The subject as Tim types it, see lib/subject.svelte.ts. Once it is
  // left, the field takes the subject as saved, the one Settings makes
  // when it was emptied: the preview read after the last key came while he
  // was still typing, and the Go side tells it again only when it changed.
  // One that could not be saved stays in the field.
  let title = $state<HTMLInputElement>();
  const subject = new SubjectTyping();
  const lost = $derived(p ? subject.lost(p.brief) : null);
  $effect(() => {
    if (!p || subject.on || old) return;
    const now = lost ?? p.title;
    if (title && title.value !== now) title.value = now;
  });
  $effect(() => {
    const now = p?.brief;
    if (now) untrack(() => subject.shows(now));
  });
  // A pane that goes says nothing of its fields in WebKit.
  onDestroy(() => subject.left());
  function key(e: KeyboardEvent) {
    if (e.key === "Enter") {
      e.preventDefault();
      (e.currentTarget as HTMLElement).blur();
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      (e.currentTarget as HTMLElement).blur();
    }
  }

  // The email on a page of its own, with the room round it a mail app
  // gives it. A link followed inside the frame left it blank. Listening
  // for clicks from here, into a frame that runs no script, worked in
  // Chromium but not on the Mac: WebKit calls no listener at all in a
  // document whose scripts are off, whoever added it. So the frame runs
  // one script of ours and nothing else: a click on a link is stopped
  // there and its link sent here. The frame has an origin of its own,
  // so the script reaches nothing of the app, and the email itself is
  // made by Go with every text escaped. Go opens only a link the email
  // has, see review.EmailLink. A content security policy holds the frame
  // to that one script, by a nonce made here that the email cannot know,
  // and to no network but its pictures, so a slip in how Go escapes the
  // email would still run nothing.
  //
  // A click in the frame gives it the keyboard, and the keys pressed in
  // it never reach the app's, so J, K, P, Z and Escape did nothing until
  // a click outside it, issue 229. So the script says each click, and
  // the app takes the keyboard back, the way a pressed button lets go of
  // it, see letButtonGo in App.svelte. A click that leaves words selected
  // leaves the keyboard in the frame, so Cmd+C copies them.
  //
  // The words of a story are typed into where they stand, as the user
  // asked on 22 December 2026: a click on a headline or a blurb puts the
  // caret there, and only the field typed into changes, by a line under
  // it as the subject has. So the frame's page is told a new email
  // rather than made again, which would lose the caret and the place
  // scrolled to, and nothing while a story is typed into, see
  // lib/typing.svelte.ts. A click on a headline with Cmd opens its
  // source. See lib/emailframe.ts for the script and what it says.
  let frame = $state<HTMLIFrameElement>();
  // How often the frame's page was made, each time to be told the email.
  let made = $state(0);
  const tell = (m: ToFrame) => frame?.contentWindow?.postMessage(m, "*");
  // What stories of the brief read whose words could not be saved, typed
  // here or on a card, which the email shown holds until they are.
  const lostIn = (brief: string) =>
    today.saves.places.filter((s) => s.brief === brief && s.field === "wording").map((s) => {
      const { headline, blurb } = today.saves.lost(s) as Wording;
      return { story: s.story, headline, blurb };
    });
  $effect(() => {
    if (!made || !p || old) return;
    if (mailTyping.holds) return tell({ kind: "ethertimes-line", html: p.html });
    tell({ kind: "ethertimes-show", brief: p.brief, html: p.html, fields: today.readOnly ? [] : $state.snapshot(p.fields ?? []), most: p.cashtags_a_post, keys: ["f", ...cmdKeys(keymap.now)], lost: lostIn(p.brief) });
  });
  // A press in the frame reaches no listener of the window, so it is said
  // to the log here, before what it does, or that would be read as done by
  // the press before it.
  const hand = (on: string, story = "") => act(`pressed ${on} in the email${story ? ` of story ${story}` : ""}`);
  function heard(e: MessageEvent) {
    if (!frame || e.source !== frame.contentWindow) return;
    const m = e.data as FromFrame;
    switch (m.kind) {
      case "ethertimes-ready":
        // A page made again, as when the theme changes, has no caret.
        mailTyping.left();
        made++;
        break;
      case "ethertimes-typing":
        tagMenu = null;
        if (m.story && !today.readOnly) hand("the words", m.story);
        mailTyping.into(p?.brief ?? "", today.readOnly ? "" : m.story, m.draft, m.words);
        if (!m.story) letGo();
        break;
      case "ethertimes-typed":
        mailTyping.typed(m.story, m.words);
        // A tag and a cashtag take their colour as they are typed, as on a
        // card.
        if (m.letters) tell({ kind: "ethertimes-marks", story: m.story, letters: m.letters, marks: marksIn(m.letters, tags.kept, taggingOf(today.now, m.story)) });
        break;
      case "ethertimes-key":
        // The words are kept and logged before what the key does.
        mailTyping.left();
        letGo();
        window.dispatchEvent(new KeyboardEvent("keydown", { key: m.key, shiftKey: m.shift, metaKey: true, cancelable: true }));
        break;
      case "ethertimes-tag":
        hand("a tag");
        tagAt(m.handle, m.link, m.x, m.y);
        break;
      case "ethertimes-clicked":
        tagMenu = null;
        letGo();
        break;
      case "ethertimes-scroll":
        if (p) preview.place = { brief: p.brief, top: m.top };
        break;
      case "ethertimes-open":
        hand("a link");
        api.openLink(m.link).catch((err) => toasts.say("today", errorText(err), { report: true }));
    }
  }
  // letGo takes the keyboard back from the frame. blur lets go of it by
  // the standard. Should an engine keep the keyboard there all the same,
  // the app's window takes it.
  function letGo() {
    if (document.activeElement === frame) frame?.blur();
    if (document.activeElement === frame) window.focus();
  }
  // Whether Cmd is held is said to the frame, which hears no key while
  // the keyboard is the app's.
  let cmd = false;
  function held(on: boolean) {
    if (on === cmd) return;
    cmd = on;
    tell({ kind: "ethertimes-cmd", on });
  }
  // Undo and Redo of the Edit menu, which takes Cmd+Z before any page
  // hears it, are the frame's while a story is typed into there, issue
  // 499: they take back the typing, as in every field of the app.
  onMount(() => onUndo((what) => mailTyping.story && tell({ kind: "ethertimes-undo", what })));
  onDestroy(() => mailTyping.left());
  // getRandomValues, not randomUUID, which a page that is not a secure
  // context lacks.
  const nonce = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join("");
  const policy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; img-src https: data:; font-src data:; base-uri 'none'; form-action 'none'">`;
  const script = `<script nonce="${nonce}">(${caretLeaves})();(${emailFrame})()<\/script>`;
  // The email as a page of the pane, not a box in it, as Tim asked, 12
  // December 2026: no frame round it, the pane's own colour under it, no
  // room of its own round it, and its column the width of the pane, so
  // its words start where the subject's do. A little smaller than it goes
  // out, so its headlines are the size of the rows', 20 px at 0.8. Only
  // the app's frame: what goes out keeps its own sizes and width, the
  // way it keeps its colours below. Zoom, not a transform, so the
  // frame's text lands on whole pixels and the page scrolls as tall as
  // it is drawn. Scrolled to its end, the email keeps the room under it
  // that the pane keeps at its sides, --edge, on the page itself, which
  // the zoom does not touch: with the email's own margin taken away it
  // ran into the foot of the pane, Tim found on 12 December 2026.
  //
  // The app's own faces are carried into the frame, which reaches no file
  // of the app: without them the email fell back to Georgia and the
  // system's face, and its headlines looked smaller than the rows', Tim
  // saw, 12 December 2026. Only the ones the email uses, read the first
  // time the preview opens rather than with the app, so the 98 KB of
  // them is not parsed at every start. The email waits for them, so it
  // never changes its face under the eye.
  let faces = $state("");
  onMount(() => {
    void Promise.all([
      import("@fontsource/libre-caslon-text/files/libre-caslon-text-latin-700-normal.woff2?inline"),
      import("@fontsource-variable/inter/files/inter-latin-wght-normal.woff2?inline"),
    ]).then(([caslon, inter]) => {
      faces =
        `@font-face{font-family:'Libre Caslon Text';font-weight:700;src:url(${caslon.default}) format('woff2')}` +
        `@font-face{font-family:Inter;font-weight:100 900;src:url(${inter.default}) format('woff2')}`;
    });
  });
  // A field typed into lights the line under it as the subject's does,
  // 2 px of the ink, and nothing round it moves. Its place is said in the
  // frame's pixels, which the zoom makes 0.8 of the app's. The colours of
  // a tag lie over its words, see dress in lib/emailframe.ts.
  const fields = `[data-lost]{position:relative}[data-lost]::before{content:'Not saved';position:absolute;left:0;bottom:100%;font:400 15px/18px Inter,sans-serif}[data-field]{outline:none;cursor:text;white-space:pre-wrap;overflow-wrap:break-word}[data-field]:focus{box-shadow:0 2.5px currentColor}[data-field] a[data-tag]{color:inherit!important;cursor:pointer}[data-field]:empty{min-height:1lh}.cmd [data-link]:not(a):hover{cursor:pointer;text-decoration:underline}::highlight(tag){color:#1d9bf0}`;
  const fit = (paper: string, ink: string, faces: string, edge: string) =>
    `<style>${faces}html,body{background:${paper}!important;color:${ink}}html{padding-bottom:${edge}}body{margin:0;zoom:0.8}body *{background-color:transparent!important}table[role=presentation]{width:100%!important;max-width:none!important;margin:0!important}${fields}</style>`;
  // The email names no colour of its own, see internal/brief. A brief that
  // went out before 13 December 2026 still has the dark greys it went out
  // with, so in the dark theme its words, too, take the page's colour, as
  // Mail shows an email in dark mode, and its light grey lines turn dark.
  // A tag keeps X's blue, which the email gives it, in the dark too.
  const darkStyle = `<style>body *{color:inherit!important}body [style*="#e3e3df"]{border-color:#34353a!important}body a[data-tag],body [data-cashtag]{color:#1d9bf0!important}</style>`;
  // A story's cashtags past those X takes in a post, in the red of a tag
  // that does not go out: they are why Publish waits, as Tim asked on 21
  // December 2026. Only the app's frame, the email itself has them blue.
  const over = (most: number, err: string) =>
    most > 0 ? `<style>body [data-cashtag]${Array.from({ length: most }, (_, i) => `:not([data-cashtag="${i + 1}"])`).join("")}{color:${err}!important}</style>` : "";

  // A click on a tag in the email opens the menu a tag has in a draft,
  // narrower, by where the click was, as Tim chose on 20 December 2026:
  // whom it tags, their accounts, each opening the profile, and Remove
  // tag, which puts the name back in the draft that tags them. A brief
  // that went out keeps its tags, so its menu has no Remove tag.
  let mail = $state<HTMLElement>();
  let tagMenu = $state<{ tag: TagRow; story: string; top: number | null; bottom: number | null; left: number } | null>(null);
  const handleKey = (h: string) => h.toLowerCase();
  function tagAt(handle: string, link: string, x: number, y: number) {
    if (!frame || !mail) return;
    const known = tagOf(tags.kept, handle);
    const onX = /^https:\/\/x\.com\//.test(link);
    const tag: TagRow = known ?? { id: 0, name: `@${handle}`, x: onX ? handle : "", farcaster: onX ? "" : handle, handle, link, tagged: null, free: false, again: null, from: "", met: "" };
    const story = today.readOnly ? "" : (preview.now?.tags?.find((t) => handleKey(t.handle) === handleKey(handle))?.story ?? "");
    const box = mail.getBoundingClientRect();
    const at = frame.getBoundingClientRect();
    const px = at.left - box.left + x;
    const py = at.top - box.top + y;
    const tall = 48 + 28 * ((tag.x ? 1 : 0) + (tag.farcaster ? 1 : 0) + (story ? 1 : 0));
    const left = Math.round(Math.max(0, Math.min(px - 16, box.width - 260)));
    tagMenu = box.height - py < tall + 24 && py > tall + 24 ? { tag, story, top: null, bottom: Math.round(box.height - py + 12), left } : { tag, story, top: Math.round(py + 14), bottom: null, left };
  }
  // Remove tag in the email takes the tag out of the words of the draft
  // in the brief, as Remove tag on its card does, and Z takes it back.
  async function untagStory(story: string, handle: string) {
    tagMenu = null;
    const brief = p?.brief ?? "";
    if (await today.unsaved("the tag stays", story)) return;
    try {
      const s = await api.story(story);
      const at = live(s.cards, null);
      const c = s.cards.find((c) => c.at === at);
      const span = c && findTags(c.blurb, tags.kept).find((t) => handleKey(t.tag.handle) === handleKey(handle));
      if (!c || !span) return;
      const { at: card, headline } = c;
      const blurb = withoutTag(c.blurb, span);
      const where: Where = { brief, story, field: "wording" };
      void today.saves.keep(where, { at: card, headline, blurb } satisfies Wording, () => api.editDraft(brief, story, card, headline, blurb));
      await today.saves.done(where, () => api.editDone(brief, story));
      today.load();
    } catch (e) {
      toasts.say("today", errorText(e), { report: true });
    }
  }
  // The menu closes on a press anywhere but on it, and on Escape.
  function away(e: PointerEvent) {
    if (tagMenu && !(e.target as Element | null)?.closest?.(".pop")) tagMenu = null;
    // A press outside the email lets go of the story typed into it, at
    // once: what the press does then finds its words kept.
    if (mailTyping.story) {
      mailTyping.left();
      letGo();
    }
  }
  function escape(e: KeyboardEvent) {
    if (tagMenu && e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      tagMenu = null;
    }
  }
  // It is made with the email as it is then, so it is never blank, and
  // again only when what it wears changes: a new email is told to it.
  // Only what it wears is read here, never the preview, which is another
  // at every read: a page made again loses the caret and the words typed.
  const most = $derived(p?.cashtags_a_post ?? 0);
  const page = $derived.by(() => {
    const worn = `${fit(paper, ink, faces, edge)}${dark ? darkStyle : ""}${over(most, err)}<style>::highlight(tag-out),[data-lost]::before{color:${err}}</style>`;
    return untrack(() => {
      const { brief, top } = preview.place;
      return `<!doctype html><html data-brief="${p?.brief ?? ""}" data-top="${brief === p?.brief ? top : 0}"><head><meta charset="utf-8">${policy}${script}${worn}</head><body>${old ? "" : (p?.html ?? "")}</body></html>`;
    });
  });

  // How far publishing got, and once the brief went out, when, which
  // Publish no longer says on the button, see Publish.svelte. From the
  // press on Publish until all of it is out it says where the brief goes
  // instead, since the button says Undo and then Sending. The app only marks
  // what the user sent on Substack, so with Ghost off it names the social
  // networks alone.
  const goes = $derived(p && (preview.going || preview.held?.brief === p.brief) && !preview.thread ? (p.places.ghost ? placeWords(p.places) : socialWords(p.places)) : "");
  const went = $derived(
    goes ? `To ${goes}` : !p?.step || p.stopped ? "" : out(p.step, p.link) ? wentWords(p.step, today.now?.brief === p.brief ? today.now.sent_at : undefined, new Date()) : stepWords(p.step),
  );
  // Which of the two the pointer is on, for its copy button, read from the
  // one thing under the pointer, so never both and never one it left. The
  // email's frame said so itself until 29 December 2026, and WebKit never
  // told it that the pointer went from it onto the button over it, so
  // the email's button stayed on after that, over the subject's. While
  // another app is in front neither shows, and what the pointer is on is
  // kept for when the app comes back, as after a copy pasted elsewhere:
  // a pointer that stayed on the email tells the app nothing.
  let on = $state<"" | "subject" | "email">("");
  let front = $state(true);
  const pointed = $derived(front ? on : "");
  function under(e: PointerEvent) {
    const at = e.target instanceof Element ? e.target : null;
    on = at?.closest(".subject") ? "subject" : at?.closest(".mail") ? "email" : "";
    front = document.hasFocus();
  }
  let copied = $state<"" | "subject" | "email">("");
  let copiedTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(copiedTimer));
  async function copy(what: "subject" | "email") {
    copied = what;
    clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => (copied = ""), 1500);
    if (!(await preview.copy(what))) copied = "";
  }

  const tested = $derived(p?.test ? testWords(p.test) : "");
  const refused = $derived(p?.test?.status === "refused");
  // An email Ghost stopped is said here for as long as it is, in the
  // colour of what went wrong, and so is a test the inbox refused.
  const halted = $derived([p?.stopped ? "Ghost stopped the email" : "", refused ? tested : ""].filter(Boolean).join(" · "));
  const said = $derived([went, refused ? "" : tested].filter(Boolean).join(" · "));

  // How the brief's thread on X stands, after the time it went out, and
  // only while a post of it is not out, as Tim chose on 17 December 2026
  // in the mockup "When X stops": nothing about X while all went. While
  // it posts the status counts the posts. Once it stopped, or for a brief
  // scheduled, which is never posted by itself, the status is a button
  // that hangs a panel of its posts over the email, the way a list hangs
  // from its button, the email under it not moving. Publish says Post
  // again meanwhile, see Publish.svelte.
  const thread = $derived(p && out(p.step, p.link) ? preview.thread : null);
  // The pages the brief went out to, its own and the first post of each
  // thread, listed at the top of the same panel, so the time it went out
  // opens it once anything is out, as Tim asked on 19 December 2026: a
  // click there and a click on a place opens it in the browser.
  const pages = $derived(places(p));
  let open = $state(false);
  // What there is to look at before the brief goes out, the checks that
  // fail and a brief two places both email, counted beside Publish and listed in
  // the same panel. A box named them after the press until 29 December
  // 2026. Before it is pressed there is still time to put them right.
  const check = $derived(toCheck(p));
  // The panel's groups, one for each network with a post left, so one
  // that stopped is never hidden behind another: what became of its
  // thread, the posts that are out, the one it stopped at with why under
  // it, and how many more wait after it.
  const groups = $derived.by(() => {
    if (!thread) return [];
    return thread.each.map((e) => {
      const posts = e.thread.posts;
      const at = posts.findIndex((post) => !post.posted);
      // A brief sent at a set time, which is never posted by itself, or
      // one the app quit on before its first post.
      const lead = e.stopped ? `The thread on ${e.network} stopped after ${e.posted} of its ${e.total} posts.` : `Its thread on ${e.network} is not posted yet. Post the rest posts it.`;
      return { e, lead, why: e.thread.failed, out: posts.slice(0, at), stop: posts[at], first: at === 0, left: posts.length - at - 1 };
    });
  });
  // The panel opens from the status while there is something to show
  // and no thread is posting, whose count the status says.
  // While a post's words are dictated in it, it stays until the last of
  // them are written down, whatever closes it otherwise, so Post the rest
  // pressed meanwhile posts them whole.
  let talking = $state<Record<string, boolean>>({});
  const dictated = $derived(Object.values(talking).some(Boolean));
  const opens = $derived((!thread?.posting || dictated) && (groups.length > 0 || pages.length > 0 || check.length > 0));
  $effect(() => {
    if (!opens) open = false;
  });
  // The arrow keys walk the rows of the pages, as they walk a list's,
  // and stop at either end, while the keyboard is on one of them.
  function step(e: KeyboardEvent) {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>(".pages button.page")];
    const at = rows.indexOf(document.activeElement as HTMLButtonElement);
    if (at < 0) return;
    const next = rows[Math.max(0, Math.min(rows.length - 1, at + (e.key === "ArrowDown" ? 1 : -1)))];
    e.preventDefault();
    next?.focus();
  }
  function visit(place: Place) {
    open = false;
    if (!p) return;
    const brief = p.brief;
    const own = place.network === "" || place.network === SUBSTACK;
    (own ? api.openBriefLink(brief, place.network === SUBSTACK) : api.openThread(brief, place.network)).catch((e) => toasts.say("today", errorText(e), { report: true }));
  }
  // A brief posted on the social networks alone had no email to tell of,
  // whatever Settings says now.
  const email = $derived(!p || p.no_email ? "" : p.stopped ? "Ghost stopped the email, so readers may not have it. Look at it in Ghost, which can try again." : p.step === "sent" ? "The email went out to every subscriber." : "The email is on its way to every subscriber.");
</script>

<svelte:window
  onmessage={heard}
  onpointerdowncapture={away}
  onkeydowncapture={(e) => {
    held(e.metaKey);
    escape(e);
  }}
  onkeyupcapture={(e) => held(e.metaKey)}
  onpointerovercapture={under}
  onpointermovecapture={under}
  onfocus={() => (front = true)}
  onblur={() => {
    held(false);
    // The keyboard going into the email's frame is a blur too, and the
    // app is still in front then.
    front = document.hasFocus();
  }}
/>
<svelte:body onpointerleave={() => (on = "")} />

<div class="head">
  <!-- Publish first, where the pane's head starts, the only place it is,
       as Tim asked on 15 December 2026, then the reading time beside it,
       and after them how far publishing got. No title: the pane shows
       the preview, which Tim found said nothing, 12 December 2026. -->
  <Publish />
  <ReadingTime />
  {#if opens}
    <span class="status told-in">
      <Popover.Root bind:open={() => open, (on) => (open = on || dictated)}>
        <Popover.Trigger>
          {#snippet child({ props })}
            <button {...props} class="quiet told" data-log={check.length > 0 ? "What to check" : "Where the brief went out"}
              ><span class="words"
                >{#if halted}<span class="stopped">{halted}</span>{said || thread || check.length > 0 ? " · " : ""}{/if}{#if check.length > 0}<span class="check">{check.length} to check</span>{said ? " · " : ""}{/if}{said}{#if thread}{said ? " · " : ""}<span class:stopped={thread.stopped}>{thread.words}</span>{/if}</span
              ><Icon
                name={open ? "ascending" : "descending"}
                size={14}
              /></button
            >
          {/snippet}
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content sideOffset={6} align="start" onCloseAutoFocus={(e) => e.preventDefault()}>
            {#snippet child({ props, wrapperProps, open: shownNow })}
              {#if shownNow && (groups.length > 0 || pages.length > 0 || check.length > 0)}
                <div {...wrapperProps}>
                  <!-- Keys pressed in the panel are the panel's: none
                       reaches Today behind it, where X would reject the
                       story open. Escape and Tab go on, to close it and
                       leave it, as in the calendar of the date. -->
                  <div {...props} class="panel thread" data-private onkeydown={(e) => {
                      step(e);
                      if (e.key !== "Escape" && e.key !== "Tab") e.stopPropagation();
                    }}>
                    {#if check.length > 0}
                      <!-- A line each, the headline cut short where it is
                           long, what is wrong with it never. -->
                      <ul class="checks">
                        {#each check as c, i (i)}
                          <li><span class="what-of">{c.headline}</span><span class="check">{c.wrong}</span></li>
                        {/each}
                      </ul>
                    {/if}
                    {#if pages.length > 0}
                      <!-- Where the brief is out, a row each, from edge to
                           edge as a menu's rows run, opening in the browser. -->
                      <ul class="pages" class:over={groups.length > 0}>
                        {#each pages as place (place.network)}
                          <li>
                            <button class="quiet page" data-log="Open the brief on {place.network}" onclick={() => visit(place)}
                              ><span class="sign done"><Icon name="check" size={14} /></span><span class="line">{place.words}</span><span class="site"
                                >{place.site}</span
                              ></button
                            >
                          </li>
                        {/each}
                      </ul>
                    {/if}
                    {#each groups as g, gi (g.e.network)}
                      <p class="lead">{gi === 0 && email ? `${email} ${g.lead}` : g.lead}</p>
                      <ul>
                        {#each g.out as post, i (i)}
                          <li class="row"><span class="sign done"><Icon name="check" size={14} /></span><span class="line">{post.line}{i === 0 ? ", the first post" : ""}</span></li>
                        {/each}
                        {#if g.stop}
                          <li class="row">
                            <span class="sign" class:failed={!!g.why}>{#if g.why}<Icon name="close" size={14} />{:else}·{/if}</span><span class="line"
                              >{g.stop.line}{g.first ? ", the first post" : ""}</span
                            >
                          </li>
                          {#if g.why}
                            <li class="why selectable">{g.why}</li>
                          {/if}
                          {#if g.stop.words && p}
                            <li class="reword">
                              {#key p.brief}
                                <Reword brief={p.brief} network={g.e.network} words={g.stop.words} bind:talking={talking[g.e.network]} />
                              {/key}
                            </li>
                          {/if}
                        {/if}
                        {#if g.left > 0}
                          <li class="row"><span class="sign">·</span><span class="line muted">{g.left === 1 ? "1 more waits" : `${g.left} more wait`}, in the brief’s order</span></li>
                        {/if}
                      </ul>
                      {#if g.why}
                        <!-- Report a Problem with these words, as a toast's Report opens it. -->
                        <div class="foot">
                          <button
                            data-log="Report"
                            disabled={reporting.open}
                            onclick={() => {
                              api.reportAbout(`${g.e.words}. ${g.why}`).catch(() => {});
                              open = false;
                            }}>Report</button
                          >
                        </div>
                      {/if}
                    {/each}
                  </div>
                </div>
              {/if}
            {/snippet}
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
    </span>
  {:else}
    <span class="status">{#if halted}<span class="stopped">{halted}</span>{said || thread ? " · " : ""}{/if}{[said, thread?.words].filter(Boolean).join(" · ")}</span>
  {/if}
  <button class="quiet close" aria-label="Close" onclick={() => today.preview(false)}>
    <Icon name="close" />
  </button>
</div>
<div class="body">
  <div class="subject">
    <label class="line">
      <span class="what">Subject</span>
      <input
        bind:this={title}
        aria-label="Subject"
        readonly={today.readOnly}
        spellcheck="true"
        oninput={(e) => subject.typed(p?.brief ?? "", e.currentTarget.value)}
        onblur={() => subject.left()}
        onkeydown={key}
      />
    </label>
    {#if lost !== null}<span class="lost">Not saved</span>{/if}
    {#if p}
      <button
        class="quiet copy"
        class:shown={pointed === "subject"}
        class:copied={copied === "subject"}
        aria-label={copied === "subject" ? "Copied" : "Copy the subject"}
        onclick={() => copy("subject")}
        >{#if copied === "subject"}<Icon name="check" size={14} />{:else}<Icon name="copy" size={14} />{/if}</button
      >
    {/if}
  </div>
  {#if p && faces}
    <div class="mail" bind:this={mail}>
      <!-- Named by its aria-label, never a title, whose tooltip macOS opens over the words of the email. -->
      <!-- svelte-ignore a11y_missing_attribute -->
      <iframe bind:this={frame} class="email" aria-label="The email" sandbox="allow-scripts" srcdoc={page}></iframe>
      {#if tagMenu}
        {@const m = tagMenu}
        <TagPop
          tag={m.tag}
          narrow
          readonly={!m.story}
          top={m.top}
          bottom={m.bottom}
          left={m.left}
          onopen={(network, handle) => {
            tagMenu = null;
            api.openProfile(network, handle).catch((err) => toasts.say("today", errorText(err), { report: true }));
          }}
          onremove={() => void untagStory(m.story, m.tag.handle)}
          onclose={() => (tagMenu = null)}
        />
      {/if}
      <!-- The same button as the subject's, a copy icon that turns
           into a check, with no words, as Tim asked on 18 December 2026. -->
      <button
        class="quiet copy corner"
        class:shown={pointed === "email"}
        class:copied={copied === "email"}
        aria-label={copied === "email" ? "Copied" : "Copy the email"}
        onclick={() => copy("email")}
        >{#if copied === "email"}<Icon name="check" size={14} />{:else}<Icon name="copy" size={14} />{/if}</button
      >
    </div>
  {/if}
</div>

<style>
  /* Level with the bar over the list, as the story's head is, and the
     subject level with the list's tabs, the email with its first row. */
  .head {
    flex: none;
    height: var(--head-h);
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--close-in) 0 var(--edge);
  }

  .status {
    flex: 1;
    min-width: 0;
    font-size: var(--size-s);
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* The status as a button, once X stopped: its words where the status
     stands, the wash under the pointer and while its panel is open, as
     the date in the head of Today has, and the arrow after them saying
     it opens. */
  /* The status reaches out to the left by the button's padding, so the
     words stand where the status's words stood, and the wash under the
     pointer is not cut off by the status's own edge. */
  .told-in {
    margin-left: calc(-1 * var(--control-pad));
  }

  .told {
    box-sizing: border-box;
    max-width: 100%;
    height: var(--control-h);
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0 var(--control-pad);
    font-size: var(--size-s);
    color: var(--muted);
  }

  .told:focus-visible {
    outline: none;
  }

  .told[data-state="open"] {
    background: var(--ink-3);
  }

  .words {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .stopped {
    color: var(--err);
  }

  /* The panel of the thread's posts, a row each as tall as a control, the
     width the mockup gives it, room for a headline before its ellipsis. In
     a window too low for all of it, it scrolls, so the field of the post
     it stopped at is always reached. */
  .thread {
    overflow: hidden auto;
    max-height: calc(100dvh - var(--head-h) - 2 * var(--edge));
    width: 30em;
    max-width: calc(100dvw - 2 * var(--edge));
    font-size: var(--size-s);
  }

  .check {
    color: var(--warn);
  }

  /* A headline keeps 12em to be read, and where that and what is wrong do
     not fit on one line, what is wrong goes under it. */
  .thread .checks {
    padding: 6px 0;
  }

  .checks li {
    display: flex;
    flex-wrap: wrap;
    column-gap: 10px;
    padding: 4px 10px;
    line-height: 1.5;
  }

  .what-of {
    flex: 1 1 12em;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* The pages the brief is out on, a row each, from edge to edge, the
     site it opens on after its words in the muted ink. Over the threads
     left, a line parts them. */
  .pages {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .pages.over {
    border-bottom: 1px solid var(--line);
  }

  .page {
    box-sizing: border-box;
    width: 100%;
    height: var(--control-h);
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 10px;
    border: 0;
    border-radius: 0;
    color: var(--text);
    text-align: left;
  }

  /* Lit under the pointer and under the keyboard as a list's row is,
     see Pick.svelte, the panel's corners clipping it. */
  .pages button.page:hover,
  .pages button.page:focus-visible {
    outline: none;
    background: var(--row-lit);
  }

  .site {
    flex: none;
    color: var(--muted);
  }

  .lead {
    margin: 0;
    padding: 10px 10px 8px;
    color: var(--muted);
    line-height: 1.5;
  }

  .thread ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .row {
    height: var(--control-h);
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 10px;
  }

  .sign {
    flex: none;
    width: 14px;
    display: inline-flex;
    justify-content: center;
    color: var(--muted);
  }

  .sign.done {
    color: var(--ok);
  }

  .sign.failed {
    color: var(--err);
  }

  .line {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .muted {
    color: var(--muted);
  }

  .why {
    padding: 2px 10px 10px 32px;
    color: var(--err);
    line-height: 1.5;
  }

  .reword {
    padding: 2px 10px 10px 32px;
  }

  .foot {
    display: flex;
    justify-content: flex-end;
    padding: 8px 10px;
    border-top: 1px solid var(--line);
  }

  .close {
    width: var(--control-h);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    padding: var(--under-head) var(--edge) 0;
  }

  /* The subject, one line as a mail app shows it over an email: the word
     Subject in the muted ink, then the subject itself, and a line under
     it. */
  .subject {
    flex: none;
    display: flex;
    align-items: center;
    gap: 10px;
    height: var(--control-h);
    box-shadow: inset 0 -1px var(--line);
  }

  .subject .line {
    flex: 1;
    min-width: 0;
    height: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
  }

  /* The copy buttons show while the pointer is on what they copy, or the
     keyboard is on them, and take no room from it. Both belong to the line
     between the subject and the email: at its end, one over it and one
     under it, as far from it, as Tim asked on 29 December 2026. An icon
     alone, brighter under the pointer, as the info mark is: with a
     ground of its own it touched the line under the subject and the words
     under the headline, as Tim saw on 29 December 2026. The icon is 3 px
     in from its box, which is moved out as far, so it ends where the line
     does. */
  .copy {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    margin-right: -3px;
    padding: 0;
    border: 0;
    position: relative;
    color: var(--muted);
    opacity: 0;
  }

  /* A press a little beside the icon is one on it, as far as the line. */
  .copy::after {
    content: "";
    position: absolute;
    inset: -3px;
  }

  .copy.shown,
  .copy:focus-visible {
    opacity: 1;
  }

  .copy:hover:not(:disabled) {
    background: transparent;
    color: var(--text);
  }

  .copy.copied,
  .copy.copied:hover:not(:disabled) {
    color: var(--ok);
  }

  .mail {
    flex: 1;
    min-height: 0;
    position: relative;
    display: flex;
  }

  /* What is under the line is the email's, the room over its first words
     too, so its button shows from the line on. */
  .mail::before {
    content: "";
    position: absolute;
    inset: calc(-1 * var(--gap)) 0 100%;
  }

  /* Under the line by what the subject's stands over it: that is centred
     in its row, whose last pixel is the line. It reaches a little into
     the email, so no word scrolled there shows through it. */
  .copy.corner {
    position: absolute;
    top: calc((var(--control-h) - 20px) / 2 - 1px - var(--gap));
    right: 0;
  }

  .copy.corner,
  .copy.corner:hover:not(:disabled) {
    background: var(--ink-0);
  }

  /* The keyboard in the subject lights its line, no ring round it, the
     way a field on one line of a mail app shows it, as Tim asked. */
  .subject:focus-within {
    box-shadow: inset 0 -2px var(--text);
  }

  .subject input:focus-visible {
    outline: none;
    box-shadow: none;
  }

  .what {
    flex: none;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .lost {
    flex: none;
    font-size: var(--size-s);
    color: var(--err);
  }

  .subject input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-weight: 600;
  }

  /* The email, the rest of the pane under the subject, with nothing
     round it: it scrolls under the subject as a mail app's email does
     under its head. */
  .email {
    flex: 1;
    min-height: 0;
    width: 100%;
    border: 0;
    background: var(--ink-0);
  }
</style>
