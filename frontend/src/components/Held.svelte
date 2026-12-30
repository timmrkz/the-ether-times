<script lang="ts">
  // Around a button that starts work, while something the app needs is missing:
  // the button stands at rest and takes no press, and why is in a bubble while
  // the pointer rests on it, or after a tap, as the user asked on 30 December
  // 2026. Each thing missing leads to its row in Settings, which says the same,
  // so nothing is said in hover alone. A button that stops work is never held.
  import type { Snippet } from "svelte";
  import { setup } from "../lib/setup.svelte";
  import Bubble from "./Bubble.svelte";

  let { on = true, side = "left", children }: { on?: boolean; side?: "left" | "right"; children: Snippet<[boolean]> } = $props();

  const held = $derived(on && setup.blocks.length > 0);
  let nearButton = $state(false);
  let nearBubble = $state(false);
  let root = $state<HTMLSpanElement>();
  const shown = $derived(held && (nearButton || nearBubble));

  $effect(() => {
    if (!held) nearButton = nearBubble = false;
  });

  // Escape takes the bubble alone, and a press elsewhere closes one a tap
  // opened, as Info.svelte does.
  $effect(() => {
    if (!shown) return;
    const shut = () => (nearButton = nearBubble = false);
    const away = (e: PointerEvent) => {
      if (!nearBubble && !root?.contains(e.target as Node)) shut();
    };
    const key = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented) return;
      shut();
      e.preventDefault();
    };
    window.addEventListener("pointerdown", away);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointerdown", away);
      window.removeEventListener("keydown", key, true);
    };
  });
</script>

<!-- Nothing stands around the button while it is free, so it is what it was
     to the row it stands in. A finger that lifts leaves the button, and the
     bubble it opened stays. -->
{#if held}
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <span
    class="around"
    role="group"
    aria-label="Set up first in Settings: {setup.blocks.map((n) => n.name).join(', ')}"
    tabindex="0"
    onfocus={(e) => (nearButton = e.currentTarget.matches(":focus-visible"))}
    onblur={() => (nearButton = false)}
    bind:this={root}
    onpointerenter={() => (nearButton = true)}
    onpointerleave={(e) => e.pointerType !== "touch" && (nearButton = false)}>{@render children(true)}</span
  >
{:else}
  {@render children(false)}
{/if}
{#if shown && root}
  <Bubble {root} {side} onnear={(near) => (nearBubble = near)}>
    <span class="says">Set up first in Settings</span>
    {#each setup.blocks as n (n.id)}
      <span class="need"><button class="link" data-log="Set up {n.id}" onclick={() => setup.show(n)}>{n.name}</button> {n.why}</span>
    {/each}
  </Bubble>
{/if}

<style>
  .around {
    display: flex;
    flex: none;
  }

  /* The button at rest takes no pointer, so the pointer on it is on what
     stands around it, in every engine. */
  .around > :global(*) {
    pointer-events: none;
  }

  .says {
    display: block;
    color: var(--muted);
  }

  .need {
    display: block;
    margin-top: 4px;
    color: var(--muted);
  }

  /* A link among words that say why, so it looks like one. */
  .need .link {
    color: var(--text);
    text-decoration: underline;
  }
</style>
