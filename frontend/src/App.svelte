<script lang="ts">
  import { onMount } from "svelte";
  import { keymap } from "./lib/keymap.svelte";
  import { toasts } from "./lib/toast.svelte";
  import { api, onAcknowledgements, onUndo, onShowUpdates, onQuit, onDamaged, onSendStopped, onSendNews } from "./lib/api";
  import { nav, shell } from "./lib/state.svelte";
  import { shows } from "./lib/shows";
  import { opened } from "./lib/opening";
  import { buildName, updatesDot, updates } from "./lib/updates.svelte";
  import { models } from "./lib/downloads.svelte";
  import { setup } from "./lib/setup.svelte";
  import Icon from "./components/Icon.svelte";
  import AtWork from "./components/AtWork.svelte";
  import Bar from "./components/Bar.svelte";
  import { titleBar } from "./lib/chrome.svelte";
  import Page from "./components/Page.svelte";
  import StopWork from "./components/StopWork.svelte";
  import Toasts from "./components/Toasts.svelte";
  import { reporting } from "./lib/reporting.svelte";
  import Today from "./screens/Today.svelte";
  import Sources from "./screens/Sources.svelte";
  import Searches from "./screens/Searches.svelte";
  import Tags from "./screens/Tags.svelte";
  import { storyLight } from "./lib/storylight.svelte";
  import MemoryScreen from "./screens/Memory.svelte";
  import SettingsScreen from "./screens/Settings.svelte";
  import PerformanceScreen from "./screens/Performance.svelte";
  import LaboratoryScreen from "./screens/Laboratory.svelte";
  import Acknowledgements from "./screens/Acknowledgements.svelte";
  import UpdatesScreen from "./screens/Updates.svelte";
  import { keysElsewhere, typing } from "./lib/keys";
  import { mailTyping } from "./lib/typing.svelte";
  import { hand } from "./lib/hand";
  import { followTheme } from "./lib/theme";
  import { today } from "./lib/today.svelte";
  import { preview } from "./lib/preview.svelte";
  import { working } from "./lib/working.svelte";
  import { atWork, type WorkPage } from "./lib/working";
  import { laboratory } from "./lib/laboratory.svelte";
  import { spelling } from "./lib/spelling.svelte";
  import { tags } from "./lib/tags.svelte";
  import { guiding } from "./lib/guiding.svelte";

  // The sidebar is a rail until the pointer reaches it, and stays open when
  // it is pinned. Open, it lies over the workspace rather than pushing it,
  // so the page never changes size while you reach for another.
  let near = $state(false);
  // Which page shows, for the app's log, see lib/shows.ts.
  $effect(() => shows("page", nav.view.name));
  $effect(() => shows("setup", { err: "not set up", warn: "something to set up", "": "all set up" }[setup.dot]));
  $effect(() => shows("sidebar", shell.pinned ? "kept open" : "a rail"));
  // The app opens on Today, so it is open once Today is there, or says why
  // not, see lib/opening.ts.
  $effect(() => {
    if (today.now || today.problem) opened();
  });
  // What the sidebar opens over the app lies outside the
  // sidebar, so moving onto one is leaving the sidebar as far as the
  // pointer can tell, and so is the keyboard going into it. The sidebar
  // stays open while one of its own is. They are counted, not a yes or
  // no: one opened while another is open may hear itself open
  // before the other hears itself close, and a yes and no let the second
  // close the sidebar under the one that was opening, which Tim saw as
  // a menu squeezed into the rail.
  let holding = $state(false);
  let holds = 0;
  const open = $derived(shell.pinned || near || holding);
  // The open sidebar says how long the work still takes, see AtWork.svelte.
  $effect(() => {
    if (open) return working.tick();
  });
  let aside = $state<HTMLElement>();

  // Whether the pointer or the keyboard is on the sidebar. Its opening
  // and closing is not written to the log: hover opens it every time the
  // pointer passes the rail, and a line for each said nothing Tim did,
  // 9 December 2026.
  function reach(to: boolean) {
    near = to;
  }

  // Once what it opened closes, the sidebar stays only for a pointer that is
  // on it, by its last move, as after a second click on the ring. Escape
  // closes both at once, wherever the pointer is, as the user asked on 30
  // December 2026: the sidebar stood there until the pointer moved.
  function hold(isOpen: boolean, escaped = false) {
    holds = Math.max(0, holds + (isOpen ? 1 : -1));
    holding = holds > 0;
    if (!holding) reach(inside && !escaped);
  }

  // Whether the next move of the pointer says where it is, wherever it was.
  let asking = false;

  // Another window taking the focus takes the pointer with it, the report
  // window above all, which Bugs opens. The app's window hears nothing of
  // the pointer going, so the sidebar it was on stayed open until Tim
  // clicked back in and moved. It closes when the app's window loses the
  // focus, and the next move of the pointer, once it is back, says where
  // the pointer is.
  function away() {
    if (holding) return;
    reach(false);
    asking = true;
  }

  // Only the keyboard going into the sidebar opens it. Focus that comes
  // back to the button last clicked, when the app's window has the focus
  // again, is not the person reaching for the sidebar.
  function focusIn(e: FocusEvent) {
    if ((e.target as Element).matches?.(":focus-visible")) reach(true);
  }

  // The sidebar opens when the hand moves the pointer onto it, and for
  // nothing else. Tim had the pointer on the sidebar, swiped up for
  // Mission Control, and saw it open and close over and over until they
  // clicked back into the app: the moves WebKit made of the system's mouse
  // entered and exited answered the sidebar opening and closing under a
  // still pointer. Only a move of the hand counts, see lib/hand.ts, and
  // the sidebar only answers the pointer while the app is in front, or it
  // took the pointer for already there and stayed a rail when the app came
  // back to the front. WebKit hands the app moves while another app is in
  // front only on a Mac that shows scroll bars always, see
  // trackingAreaOptions in WebKit's WebViewImpl.mm. Where the pointer was
  // at its last real move, so it opens on the way in and not again while
  // it stays, and closes on the way out.
  let inside = false;
  const handMoved = hand();
  function pointerMoved(e: PointerEvent) {
    if (!handMoved(e)) return;
    const now = !!aside?.contains(e.target as Node);
    const came = now && !inside;
    const went = !now && inside;
    inside = now;
    if (holding) return;
    if (asking) {
      asking = false;
      reach(now);
    } else if (came) reach(true);
    else if (went) reach(false);
  }

  // The sidebar closes by the rule that opens it: a move of the hand that
  // ends outside it, above, or the pointer leaving the app altogether,
  // which is a leave to nothing. A leave to somewhere in the app with no
  // move is no hand: WebKit sends one when what lies under a still
  // pointer changes, and Tim's logs showed the sidebar opened by the
  // pointer closing again within 100 ms one time in three. A leave
  // made by the hand comes with its move, which closes the sidebar in the
  // same task. A leave at a point outside the app is leaving it too,
  // whatever WebKit names as what the pointer went to.
  function pointerLeft(e: PointerEvent) {
    const out = e.clientX < 0 || e.clientY < 0 || e.clientX >= innerWidth || e.clientY >= innerHeight;
    if (e.relatedTarget && !out) return;
    inside = false;
    reach(false);
  }

  // Escape closes one thing at a time, the way a menu on the Mac does. A panel
  // the sidebar opened and the sidebar under it are one thing, which the panel
  // closes, see hold. A field being typed in is a
  // layer too: the press lets go of it, see escapeLetsGo. A box is one too.
  // Nor does the page hear it, which would close the story or clear the
  // search with the same press. The question of Cmd+Q lies over all of it, so
  // while it asks the press is its own.
  function escape(e: KeyboardEvent) {
    if (e.key !== "Escape" || leaving || holding || shell.pinned || !near || keysElsewhere()) return;
    e.preventDefault();
    reach(false);
    asking = false;
  }

  // The button keeps the sidebar open or lets it go, the one thing hover
  // cannot do, so it acts on the pin and not on whether the sidebar is
  // open. Not kept, a click keeps it, whether hovering opened it or it was
  // a rail. Kept, a click closes it at once, even with the pointer still
  // on it, and hover opens it again once the pointer has left and come
  // back. Tim clicked it on a sidebar hovering opened, to keep it, and it
  // closed.
  function toggleBar() {
    const keep = !shell.pinned;
    shell.set(keep);
    if (!keep) near = false;
  }

  // The pages at the top of the sidebar, in the order of the day's work.
  const pages = [
    { name: "today", label: "Today" },
    { name: "sources", label: "Sources" },
    { name: "searches", label: "Searches" },
    { name: "tags", label: "Tags" },
    { name: "memory", label: "Memory" },
  ] as const;

  // Every page by its name, for the words of one that could not be drawn.
  const titles: Record<typeof nav.view.name, string> = {
    today: "Today",
    sources: "Sources",
    searches: "Searches",
    tags: "Tags",
    memory: "Memory",
    settings: "Settings",
    performance: "Performance",
    laboratory: "Laboratory",
    updates: "Updates",
    acknowledgements: "Acknowledgements",
  };

  // Where the app's updates stand, which the rail marks on Updates with
  // the dot the Updates page's own mark makes. See
  // docs/UPDATES.md.
  const update = $derived(updates.shown);
  const updateDot = $derived(updatesDot(update));
  // The dot on a page's icon while the app works on something of that page,
  // whoever started it, so nothing works unseen, see lib/working.ts. Open,
  // the sidebar has the ring at the end of the row in its place, see
  // AtWork.svelte.
  const pulsing = $derived.by(() => {
    const on = (page: WorkPage) => atWork(working.works.filter((w) => w.page === page));
    return { today: on("today"), sources: on("sources"), memory: on("memory"), settings: on("settings"), laboratory: on("laboratory") };
  });
  const hasWork = (page: string): page is keyof typeof pulsing => page in pulsing;

  // Cmd+Q heard: the app dims at once and says what happens next. See
  // quit.go for why the first press only asks while work runs.
  let leaving = $state<"ask" | "going" | null>(null);
  const quitKey = /Mac/.test(navigator.userAgent) ? "⌘Q" : "Ctrl+Q";
  // The question taken away, with Escape or a click. The Go side hears it
  // too, so the next Cmd+Q asks again: the question went from the screen
  // and the press still counted, so the next one quit on what looked like
  // the first press.
  function stayOpen() {
    if (leaving !== "ask") return;
    leaving = null;
    api.stayOpen().catch(() => {});
  }

  // A pointer that lands anywhere else takes the keyboard with it. Clicking
  // the arrows of a number field leaves that field holding the keyboard, and
  // then D types into it instead of marking the story done, however much
  // else you did in between. A press in the field's own label stays with
  // the field: the label is the field to the hand, and the cross that
  // clears a search stands in it, see SearchField.svelte. The keyboard leaving
  // the sidebar closes it, but not under a press in it: it closed between the
  // press on a ring and its release, and the click was lost.
  function handOverFocus(event: PointerEvent) {
    const on = document.activeElement as HTMLElement | null;
    if (!on || on === document.body) return;
    if (event.target instanceof Node && (on.contains(event.target) || on.closest("label")?.contains(event.target))) return;
    const stays = near && !!aside?.contains(event.target as Node);
    on.blur();
    if (stays) reach(true);
  }

  // A button pressed with the pointer does not keep the keyboard, the way
  // a button on the Mac does not. WebKit on the Mac gives it none, and
  // Chromium, on Windows and in the preview, does, and then the space
  // bar, which marks the story done, pressed the button again instead. A
  // button pressed with the keyboard keeps it, and so does one that opens
  // a list, which hands the keyboard on to the list itself.
  function letButtonGo(event: MouseEvent) {
    if (event.detail === 0) return;
    const button = (event.target as Element | null)?.closest?.("button");
    if (!button || button !== document.activeElement) return;
    if (button.hasAttribute("aria-haspopup")) return;
    button.blur();
  }


  onMount(() => {
    const noChrome = titleBar.follow("app");
    const noTheme = followTheme();
    const noAcknowledgements = onAcknowledgements(() => nav.go({ name: "acknowledgements" }));
    // Undo and Redo in the Edit menu. A field being typed in answers them
    // itself, or Cmd+Z in it would do nothing. Otherwise on Today they take
    // back the last act on a story and do it again, see the spec's decision
    // log. The menu is the one way there: Z alone does nothing anywhere, as
    // Tim asked on 31 December 2026. While a story is typed into in the
    // email, whose frame is all this page sees, the frame answers them,
    // see BriefPreview.svelte.
    const noUndo = onUndo((what) => {
      if (typing()) document.execCommand(what);
      else if (mailTyping.story) return;
      else if (shell.asking) return;
      // Publish, waiting out its countdown, is the last thing done, on
      // whatever page.
      else if (what === "undo" && preview.undo()) return;
      else if (nav.view.name === "today") void today.step(what);
      else if (nav.view.name === "memory" && what === "undo" && !storyLight.on) guiding.undo();
    });
    // The keys Today's acts have, chosen in Settings, see lib/shortcuts.ts.
    void keymap.load();
    // The tags, for the drafts on Today and their @ list, see
    // lib/tags.svelte.ts.
    void tags.load();
    // Whether the words typed are checked, see lib/spelling.svelte.ts.
    void spelling.load();
    // Bugs is lit while the report window is open, see bugs.go.
    const noReport = reporting.listen();
    // Where updates stand, heard from the start for the dot on Updates and
    // kept for the Updates page, see lib/updates.svelte.ts.
    const noUpdates = updates.listen();
    // The models and their downloads, heard from the start, so Settings
    // opened during a download picks it up, see lib/downloads.svelte.ts.
    const noModels = models.listen();
    // What is still to be set up, for the dot on Settings and the buttons
    // that wait for it.
    const noSetup = setup.listen();
    // What the app works on, for the dots and the rings of the sidebar.
    const noWorking = working.listen();
    const noDamaged = onDamaged((text) => toasts.say("app", text, { report: true }));
    const noStopped = onSendStopped((text) => toasts.say("app", text, { report: true }));
    const noNews = onSendNews((text) => toasts.say("app", text));
    // Check for Updates in the app menu shows the answer where it is kept.
    const noShowUpdates = onShowUpdates(() => nav.go({ name: "updates" }));
    preview.closedOn();
    // The question lasts as long as the Go side waits for the second
    // press, quitAgain in quit.go.
    let asked: ReturnType<typeof setTimeout> | undefined;
    const dismiss = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || leaving !== "ask") return;
      e.preventDefault();
      stayOpen();
    };
    // Before the page hears it, so the press takes the question alone.
    window.addEventListener("keydown", dismiss, true);
    const noQuit = onQuit((what) => {
      clearTimeout(asked);
      leaving = what;
      // On the way out nothing is sent any more.
      if (what === "going") preview.quits();
      if (what === "ask") asked = setTimeout(() => (leaving = null), 3000);
    });
    window.addEventListener("pointerdown", handOverFocus);
    window.addEventListener("click", letButtonGo);
    return () => {
      clearTimeout(asked);
      window.removeEventListener("keydown", dismiss, true);
      noQuit();
      window.removeEventListener("pointerdown", handOverFocus);
      window.removeEventListener("click", letButtonGo);
      noChrome();
      noTheme();
      noAcknowledgements();
      noReport();
      noUndo();
      noUpdates();
      noModels();
      noSetup();
      noWorking();
      noDamaged();
      noStopped();
      noNews();
      noShowUpdates();
    };
  });
</script>

<!-- Beside the row's button and not in it, since it is a button too. -->
{#snippet ring(page: WorkPage, label: string)}
  <span class="ring"><AtWork {page} {label} holds={hold} /></span>
{/snippet}

<svelte:window onpointermove={pointerMoved} onkeydowncapture={escape} onblur={away} />

<div class="shell" style={titleBar.style}>
  <Bar />

  <div class="body">
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <aside
    bind:this={aside}
    class={{ open }}
    onpointerleave={pointerLeft}
    onfocusin={focusIn}
    onfocusout={() => reach(false)}
  >
    <div class="head row">
      <button
        class="quiet glyph"
        onclick={toggleBar}
        aria-pressed={shell.pinned}
        aria-label={shell.pinned ? "Close the sidebar" : "Keep the sidebar open"}
      >
        <Icon name={shell.pinned ? "sidebar-close" : "sidebar-keep"} />
      </button>
    </div>
    <!-- The pages of the daily work, at the top. -->
    <nav class="pages">
      {#each pages as page (page.name)}
        <div class="item">
        <button
          class={["quiet nav", { current: nav.view.name === page.name }]}
          aria-label={page.label}
          onclick={() => {
            nav.go({ name: page.name });
            // Today brings back the newest brief, after the arrows or the
            // calendar went to an earlier one, as Tim asked on 12
            // December 2026.
            if (page.name === "today" && today.now?.earlier) void today.go("");
          }}
        >
          <span class="mark">
            <Icon name={page.name} />
            {#if hasWork(page.name) && pulsing[page.name]}<span class="dot busy"></span>{/if}
          </span>
          <span class="label">{page.label}</span>
        </button>
        {#if hasWork(page.name)}{@render ring(page.name, page.label)}{/if}
        </div>
      {/each}
    </nav>
    <div class="foot">
      <div class="item">
      <button
        class={["quiet nav", { current: nav.view.name === "settings" }]}
        aria-label="Settings"
        onclick={() => nav.go({ name: "settings" })}
      >
        <span class="mark">
          <Icon name="sliders" />
          <!-- Whatever a row of Settings warns about, by the worst of it, in the
               open sidebar too, see lib/setup.svelte.ts. -->
          {#if pulsing.settings || setup.dot}<span class={["dot", setup.dot, { busy: pulsing.settings, stays: setup.dot }]}></span>{/if}
        </span>
        <span class="label">Settings</span>
      </button>
      {@render ring("settings", "Settings")}
      </div>
      <!-- How the app is doing, "at a glance when I want to", as the user
           said on 25 December 2026, so it marks nothing here, whatever
           stands out on it. -->
      <button
        class={["quiet nav", { current: nav.view.name === "performance" }]}
        aria-label="Performance"
        onclick={() => nav.go({ name: "performance" })}
      >
        <span class="mark"><Icon name="performance" /></span>
        <span class="label">Performance</span>
      </button>
      <!-- The tests a build brings, for the user to run on their Mac, as
           they asked on 27 December 2026. A build without any has no such
           page. -->
      {#if laboratory.now?.tests.length}
        <div class="item">
        <button
          class={["quiet nav", { current: nav.view.name === "laboratory" }]}
          aria-label="Laboratory"
          onclick={() => nav.go({ name: "laboratory" })}
        >
          <span class="mark">
            <Icon name="laboratory" />
            {#if pulsing.laboratory}<span class="dot busy"></span>{/if}
          </span>
          <span class="label">Laboratory</span>
        </button>
        {@render ring("laboratory", "Laboratory")}
        </div>
      {/if}
      <!-- Report a Problem, in a window of its own, one at a time, so a
           person can talk about a problem while going through it here.
           Lit while that window is open. -->
      <button class={["quiet nav bugs", { current: reporting.open }]} aria-label="Bugs" onclick={() => api.openReport("bugs").catch(() => {})}>
        <Icon name="report" />
        <span class="label">Bugs</span>
      </button>
      <!-- The build that is running, which is also the way to its updates.
           It names the pull request or branch the build came from, so a
           report from testing names what was tested. The commit is at the
           head of the Updates page, with the whole version. -->
      <div class="item">
      <button
        class={["quiet nav", { current: nav.view.name === "updates" }]}
        aria-label="Updates"
        onclick={() => nav.go({ name: "updates" })}
      >
        <span class="mark">
          <Icon name="update" />
          <!-- Whatever the Updates page marks, the rail marks too, with a
               dot in the colour the page wears it in: work on a build
               with the pulse, a build ready to relaunch in ink, a pull request in
               conflict, a check that failed. Up to date is nothing. -->
          {#if updateDot}<span class="dot {updateDot}"></span>{/if}
        </span>
        <span class="label">Updates</span>
        <span class="label muted small num build">{buildName(update)}</span>
      </button>
      {@render ring("updates", "Updates")}
      </div>
    </div>
  </aside>

  <main>
    <!-- Keyed, so a page that could not be drawn is left behind with the
         next one opened, see Page.svelte. -->
    {#key nav.view.name}
      <Page name={titles[nav.view.name]}>
        {#if nav.view.name === "today"}
          <Today />
        {:else if nav.view.name === "sources"}
          <Sources />
        {:else if nav.view.name === "searches"}
          <Searches />
        {:else if nav.view.name === "tags"}
          <Tags />
        {:else if nav.view.name === "memory"}
          <MemoryScreen />
        {:else if nav.view.name === "updates"}
          <UpdatesScreen />
        {:else if nav.view.name === "settings"}
          <SettingsScreen />
        {:else if nav.view.name === "performance"}
          <PerformanceScreen />
        {:else if nav.view.name === "laboratory"}
          <LaboratoryScreen />
        {:else if nav.view.name === "acknowledgements"}
          <Acknowledgements />
        {/if}
      </Page>
    {/key}
  </main>
  </div>

  {#if leaving}
    <!-- Over everything, the moment the key is heard. A click or Escape
         takes the question away, the same as waiting does. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div
      class="leaving"
      role="status"
      onpointerdown={stayOpen}
    >
      <!-- Publish pressed a moment ago has sent nothing while it can be
           taken back, and quitting sends nothing, see lib/preview.svelte.ts.
           Closing the window then asks here too, see quit.go. -->
      <p>
        {leaving === "ask" ? `Press ${quitKey} again to quit` : "Quitting"}{#if leaving === "ask" && preview.held}<span>The brief has not gone out yet</span>{/if}
      </p>
    </div>
  {/if}

  <!-- Asked for on Today and from the panel of what runs, on any page. -->
  <StopWork />

  <!-- What went wrong with nothing on screen about it, over the app. -->
  <Toasts />
</div>

<style>
  /* Cmd+Q heard. The dim is the one a box over the workspace brings,
     Confirm.svelte, so the app looks the same whenever it is waiting on
     an answer. The words are the size of a box's title. */
  .leaving {
    position: fixed;
    inset: 0;
    z-index: 1000;
    display: grid;
    place-items: center;
    background: var(--backdrop);
  }

  /* The words on a ground of their own, the way macOS shows the volume,
     because the dim alone leaves them over the page. No line round it and
     nothing to press: a box over the page is Confirm.svelte, and it only
     asks about what cannot be taken back. */
  .leaving p {
    margin: 0;
    padding: 12px 20px;
    border-radius: var(--radius-m);
    background: var(--ink-0);
    font-size: var(--size-l);
    font-weight: 600;
    text-align: center;
  }

  .leaving span {
    display: block;
    margin-top: 4px;
    font-size: var(--size-m);
    font-weight: 400;
    color: var(--muted);
  }

  /* The rail keeps its own column, so nothing of the page ever hides
     under it. The sidebar grows over the page from there. */
  .shell {
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
  }

  .body {
    position: relative;
    display: grid;
    grid-template-columns: var(--rail) 1fr;
    flex: 1;
    min-height: 0;
  }

  aside {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    z-index: 10;
    width: var(--rail);
    display: flex;
    flex-direction: column;
    background: var(--ink-1);
    /* The line at the edge is drawn inside rather than as a border, so the
       rail is 44px of room for the icons and not 43. That way an icon and
       its highlight sit on whole pixels in the middle of the rail. */
    box-shadow: inset -1px 0 var(--line);
    min-height: 0;
    overflow: hidden;
    transition: width 180ms cubic-bezier(0.2, 0, 0, 1);
  }

  /* As wide as the longest of its rows needs, Updates with its build,
     and no wider. */
  aside.open {
    width: var(--sidebar-w);
    box-shadow:
      inset -1px 0 var(--line),
      8px 0 24px var(--shade);
    /* The shadow falls on the workspace to the right and nowhere else. Its
       blur reached up over the title bar too, which Tim saw as a shadow
       cast on the bar the sidebar hangs from. Only the right side is let
       out, as far as the blur goes. */
    clip-path: inset(0 -40px 0 0);
  }

  @media (prefers-reduced-motion: reduce) {
    aside {
      transition: none;
    }
  }

  /* What there is no room for on the rail waits until the sidebar opens.
     An icon on the rail has to be exactly where its row is when the
     sidebar opens, or the sidebar opens and moves it out from under the
     pointer that came for it. So a row keeps its height and only its
     words go, and each button keeps its name in its aria-label. */
  aside:not(.open) .label {
    display: none;
  }

  /* The sidebar slides open, so for as long as it moves its contents are
     narrower than the room they will have. Nothing in it may reflow on the
     way, or a line wraps, a row grows and the icons jump out from under the
     pointer that came for them. Every line in the sidebar stays one line and
     what does not fit yet is clipped by the sidebar. */
  .nav .label {
    white-space: nowrap;
  }

  .nav .label {
    min-width: 0;
    overflow: hidden;
  }

  /* Never squeezed by the rail, or the glyph would sit somewhere else on
     the rail than it does when the sidebar is open. */
  .glyph {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 36px;
    padding: 0;
    color: var(--muted);
  }

  .glyph:hover:not(:disabled) {
    color: var(--text);
  }

  /* 4px each side of a 36px box leaves the icon in the middle of the rail,
     and the same box holds the rows in the foot. The button is all the
     head holds: the name of the app is in the Mac's menu bar, so Tim had
     the masthead beside it taken out, 11 December 2026. */
  .head {
    padding: 8px 4px;
  }

  /* The pages of the day's work, at the top, one row each, the rows of
     the foot, so the rail is one column of icons. What is left of the
     height lies between them and the foot. */
  .pages {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 2px;
    padding: 0 4px;
    flex: 1;
    min-height: 0;
  }

  /* The page on screen, lit a step darker than a chosen row, as the
     rail is a step darker than the paper, see --rail-on. */
  .nav.current {
    background: var(--rail-on);
  }

  .small {
    font-size: var(--size-s);
  }

  .foot {
    border-top: 1px solid var(--line);
    padding: 8px 4px;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 2px;
  }

  /* The icon of a foot row sits where the sidebar glyph at the head sits,
     so the rail is one column of icons and every one of them is in the
     same place when the sidebar opens over it. */
  .nav {
    text-align: left;
    display: flex;
    align-items: center;
    /* 9px and the button's own 1px border put the icon where the glyph at
       the head has it, in the middle of the rail. */
    gap: 8px;
    padding: 0 9px;
  }

  .nav .label {
    flex: 1;
  }

  /* A page's row, and over its end the ring of what the app works on
     there, for which the row leaves room. */
  .item {
    position: relative;
    display: flex;
    flex-direction: column;
  }

  /* The build stands clear of the ring whether it is there or not, so it
     never moves as a check begins. */
  .item .nav {
    padding-right: calc(var(--control-h) + 4px);
  }

  aside:not(.open) .nav {
    padding-right: 9px;
  }

  /* A page that is done shows its still ring only under the hand or the
     keyboard. */
  .item:not(:hover, :focus-within) :global(.at-work.idle) {
    opacity: 0;
  }

  aside:not(.open) .ring,
  aside.open .dot.busy:not(.stays) {
    display: none;
  }

  .mark {
    position: relative;
    display: flex;
    flex: none;
  }

  /* The dot on Settings and on Updates, in the corner of its icon,
     whatever its colour. */
  .mark .dot {
    position: absolute;
    top: -2px;
    right: -3px;
    width: 7px;
    height: 7px;
  }

  /* The build stands at the far end of its row, where a count stands in
     a list, and whole: it names what is being tested, so it keeps its own
     width and Updates has what is left. Shared out evenly, the two had
     half the row each, and 0.3.0-pr29.db33a28 lost its last letters.
     Whole, that version left Updates too little, so the row names the
     channel, PR #174, see buildName. */
  .nav .build {
    flex: none;
    margin-left: auto;
  }

  /* The sidebar is out of the flow, so the page has to be told to stay
     in the second column and leave the rail alone. */
  main {
    position: relative;
    grid-column: 2;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }

</style>
