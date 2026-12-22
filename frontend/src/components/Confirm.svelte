<script lang="ts">
  // Asks before something that cannot be taken back. A real modal, because
  // a click that throws work away has to be a click you meant.
  import { untrack, type Snippet } from "svelte";
  import { shell } from "../lib/state.svelte";
  import { keyFocus } from "../lib/keys";
  import { shows } from "../lib/shows";

  let {
    title,
    oncancel,
    children,
    actions,
  }: {
    // The question, in the app's own words alone, since the log says it.
    title: string;
    oncancel: () => void;
    // What is about to happen, in plain words.
    children: Snippet;
    // The buttons, the one that does the thing last.
    actions: Snippet;
  } = $props();

  let panel: HTMLDialogElement;

  // While the box is open, nothing dropped on the app is added, see
  // App.svelte. Untracked, since an effect that reads what it writes runs
  // again on its own write, a thousand times, until Svelte throws.
  $effect(() => {
    untrack(() => shell.asking++);
    return () => untrack(() => shell.asking--);
  });

  // The log says which box a press opened, by its title, which the app
  // writes, and that it closed.
  $effect(() => {
    shows("box", title);
    return () => shows("box", "closed");
  });

  $effect(() => {
    if (!panel) return;
    panel.showModal();
    // The safe answer is where the keyboard starts.
    panel.querySelector("button")?.focus();
  });

  // macOS only tabs between buttons when full keyboard access is on, so the
  // box moves the focus itself. The arrow keys do the same, because the
  // buttons sit in a row and that is what a row of buttons looks like.
  function move(event: KeyboardEvent) {
    const steps: Record<string, number> = {
      ArrowLeft: -1,
      ArrowUp: -1,
      ArrowRight: 1,
      ArrowDown: 1,
      Tab: event.shiftKey ? -1 : 1,
    };
    const step = steps[event.key];
    if (!step) return;
    const buttons = [...panel.querySelectorAll("button")];
    if (buttons.length < 2) return;
    event.preventDefault();
    const here = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const next = (here + step + buttons.length) % buttons.length;
    keyFocus(buttons[next]);
  }
</script>

<dialog bind:this={panel} onkeydown={move} oncancel={oncancel} onclose={oncancel}>
  <h2>{title}</h2>
  <div class="body">{@render children()}</div>
  <div class="row buttons">
    <span class="grow"></span>
    {@render actions()}
  </div>
</dialog>

<style>
  /* Never taller than the window: what it says scrolls, and the buttons
     stay in sight under it. */
  dialog[open] {
    display: flex;
    flex-direction: column;
  }

  /* In the middle of the window, on a whole pixel. The browser's own
     centring, margin: auto, puts the top between two pixels whenever the
     room left over is odd or the box's height is not whole, and then the
     edges and the words of the box look soft, issue #30. So the box is
     placed from the stylesheet: its top left corner at the middle of the
     window, rounded down, and moved back by half its own size, rounded.
     Each of the two is a whole pixel, so the sum is too. A webview that
     cannot round a share of the box's own size still puts it in the
     middle, between pixels as before. */
  dialog {
    inset: auto;
    top: 50%;
    left: 50%;
    margin: 0;
    translate: -50% -50%;
    width: min(440px, calc(100vw - 48px));
    max-height: calc(100dvh - 2 * var(--edge));
    padding: 18px 20px 16px;
    border: 1px solid var(--btn-line);
    border-radius: var(--radius-m);
    background: var(--raised);
    color: var(--text);
    box-shadow: var(--float-high);
  }

  @supports (translate: round(-50%, 1px)) {
    dialog {
      top: round(down, 50%, 1px);
      left: round(down, 50%, 1px);
      translate: round(-50%, 1px) round(-50%, 1px);
    }
  }

  dialog::backdrop {
    background: var(--backdrop);
  }

  h2 {
    font-size: var(--size-l);
    font-weight: 600;
    margin: 0 0 8px;
  }

  .body {
    min-height: 0;
    overflow-y: auto;
    color: var(--muted);
    margin-bottom: 16px;
  }

  /* One space between the paragraphs and lists of what it says, the
     space under the title too. */
  .body > :global(* + *) {
    margin-top: 8px;
  }

  /* A row of buttons longer than the box wraps, the last button stays
     at the right edge, and no button ever runs past the box. */
  .buttons {
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
  }

  .grow {
    flex: 1;
  }
</style>
