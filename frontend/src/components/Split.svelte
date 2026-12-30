<script lang="ts">
  // A button that does one of two things: Publish or Send a test, Write or
  // Polish, and a newer build from GitHub or made on this Mac. Its word
  // half, handed in, does what the button shows. Its icon half wears the
  // icon of that, and a click on it turns the button over to the other at
  // once, with no list between, as Tim asked on 21 December 2026, issue
  // 418: an arrow said nothing, and a list of two is one click too many.
  // The icons are his picks of 22 December 2026, see Icon.svelte.
  //
  // The icon stands at the end of the button that stays put, as Tim asked
  // on 22 December 2026, so it is still under the pointer once the words
  // change length and the next click turns the button back. Nobody says
  // which end that is for a button: it is where the row it stands in has
  // its room. A row that packs its controls from the left lets the button
  // grow to the right, so the icon is on the left. A row whose room comes
  // before them, as in a card, lets it grow to the left, so the icon is
  // on the right, see --room-before in app.css. The word half comes first
  // for the keyboard either way, since it is the act.
  //
  // With one thing to do there is no icon half and the word half is a
  // plain button. Both halves are plain buttons in every state, and the
  // rule of the work runs along the foot of both, since the two are one
  // button. Each half stands at rest while that work runs, see
  // button:disabled in app.css.
  import type { Snippet } from "svelte";
  import { cubicOut } from "svelte/easing";
  import Icon from "./Icon.svelte";
  import RunDown from "./RunDown.svelte";
  import Rule from "./Rule.svelte";

  type Option = { value: string; label: string; icon: string };
  let {
    options,
    value = "",
    onpick,
    disabled = false,
    on = false,
    fraction = -1,
    ondrained,
    drain = 0,
    spent = 0,
    children,
  }: {
    // What the button may do, two of them, or none or one where there is
    // nothing to turn over to.
    options: Option[];
    // Which of them it does now. It goes one way only: the caller sets it
    // on onpick, so the icon never says what the button does not do.
    value?: string;
    onpick: (value: string) => void;
    // Whether the icon half takes no click.
    disabled?: boolean;
    // The work the button started and how far it is, see Rule.svelte.
    on?: boolean;
    fraction?: number;
    // The work is over and its rule filled and ran off.
    ondrained?: () => void;
    // How many seconds a press can still be taken back in, 0 for none, and
    // how many of them went by, see RunDown.svelte. It runs on under the
    // pointer, which just pressed the button.
    drain?: number;
    spent?: number;
    // The word half, a button.
    children: Snippet;
  } = $props();

  const now = $derived(options.find((o) => o.value === value) ?? options[0]);
  const other = $derived(options.find((o) => o !== now));
  const rolls = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 180;

  // An icon rolls in from below its half and out above it, by top and not
  // by a transform. On macOS 27.3 Tim saw a split button with no icon, on
  // 23 December 2026: its icon stood a frame into the roll, below the edge
  // of its half. The best explanation, never seen in a session, is that
  // this WebKit moves a transform on a thread of its own, apart from the
  // page. top is moved by the page itself. See WebKit in
  // docs/INTERFACE.md.
  const roll = (_: Element, from: number) => ({
    duration: rolls,
    easing: cubicOut,
    css: (_t: number, left: number) => `top: ${left * from}px`,
  });
</script>

<span class="split">
  {@render children()}
  {#if now && other}
    <button class="flip" aria-label="{now.label}. Switch to {other.label}" {disabled} onclick={() => onpick(other.value)}>
      {#key now.icon}
        <!-- The icon now rolls up and out, and the other comes after it. -->
        <span in:roll={20} out:roll={-20}><Icon name={now.icon} /></span>
      {/key}
    </button>
  {/if}
  <Rule {on} {fraction} {ondrained} />
  {#if drain > 0}
    <RunDown {drain} {spent} holds={false} />
  {/if}
</span>

<style>
  .split {
    display: flex;
    flex: none;
    border-radius: var(--radius-s);
  }

  /* The two halves share one edge and meet with no corners. Each keeps
     the corners of its own end: the icon half's are on the right where
     --room-before is 1, and on the left where it is 0. */
  .split > :global(button:has(+ .flip)) {
    --left: calc(var(--radius-s) * var(--room-before));
    --right: calc(var(--radius-s) * (1 - var(--room-before)));
    border-radius: var(--left) var(--right) var(--right) var(--left);
  }

  .flip {
    --left: calc(var(--radius-s) * (1 - var(--room-before)));
    --right: calc(var(--radius-s) * var(--room-before));
    order: calc(2 * var(--room-before) - 1);
    display: grid;
    margin-left: calc(-1 * var(--line-w) * var(--room-before));
    margin-right: calc(-1 * var(--line-w) * (1 - var(--room-before)));
    padding: 0 6px;
    border-radius: var(--left) var(--right) var(--right) var(--left);
    overflow: hidden;
  }

  .flip > span {
    position: relative;
    grid-area: 1 / 1;
    align-self: center;
  }
</style>
