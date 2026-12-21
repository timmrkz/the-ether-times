<script lang="ts">
  // A button that does one of two things: Publish or Send a test, Draft or
  // Polish, and a newer build from GitHub or made on this Mac. Its word
  // half, handed in, does what the button shows. Its icon half wears the
  // icon of that, and a click on it turns the button over to the other at
  // once, with no list between, as Tim asked on 21 December 2026, issue
  // 418: an arrow said nothing, and a list of two is one click too many.
  // The icons are his picks of 22 December 2026, see Icon.svelte.
  //
  // With one thing to do there is no icon half and the word half is a
  // plain button. Both halves are plain buttons in every state, and the
  // rule of the work runs along the foot of both, since the two are one
  // button. Each half stands at rest while that work runs, see
  // button:disabled in app.css.
  import type { Snippet } from "svelte";
  import { fly } from "svelte/transition";
  import Icon from "./Icon.svelte";
  import Rule from "./Rule.svelte";

  type Option = { value: string; label: string; icon: string };
  let {
    options,
    value = "",
    onpick,
    disabled = false,
    on = false,
    fraction = -1,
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
    // The word half, a button.
    children: Snippet;
  } = $props();

  const now = $derived(options.find((o) => o.value === value) ?? options[0]);
  const other = $derived(options.find((o) => o !== now));
  const roll = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches ? 0 : 180;
</script>

<span class="split">
  {@render children()}
  {#if now && other}
    <button class="flip" aria-label="{now.label}. Switch to {other.label}" {disabled} onclick={() => onpick(other.value)}>
      {#key now.icon}
        <!-- The icon now rolls up and out, and the other comes after it. -->
        <span in:fly={{ y: 20, opacity: 1, duration: roll }} out:fly={{ y: -20, opacity: 1, duration: roll }}><Icon name={now.icon} /></span>
      {/key}
    </button>
  {/if}
  <Rule {on} {fraction} />
</span>

<style>
  .split {
    display: flex;
    flex: none;
    border-radius: var(--radius-s);
  }

  /* The two halves share one edge and meet with no corners. */
  .split > :global(button:has(+ .flip)) {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }

  .flip {
    display: grid;
    margin-left: calc(-1 * var(--line-w));
    padding: 0 6px;
    border-top-left-radius: 0;
    border-bottom-left-radius: 0;
    overflow: hidden;
  }

  .flip > span {
    grid-area: 1 / 1;
    align-self: center;
  }
</style>
