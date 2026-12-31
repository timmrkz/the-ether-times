<script lang="ts">
  // A run the user starts with a button and stops with the same one,
  // Collect and Find alike: the button with its rule, or, with
  // line, the words that say where the run stands, which each gives as
  // its children. The button stands in the bar, and the line under it, at
  // the right of the row under the bar, as Tim picked on 13 December
  // 2026, so the bar keeps its room for the field. One component, so the
  // two never come to look different, see CLAUDE.md's Work in hand looks
  // the same wherever it is. What the line cannot say in a few words, why
  // the last run failed, is behind an info mark at its end, which shows
  // while the pointer is on the line, never in hover text, see No hover
  // text in CLAUDE.md.
  import type { Snippet } from "svelte";
  import { onePress } from "../lib/press";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import Held from "./Held.svelte";
  import Info from "./Info.svelte";
  import Rule from "./Rule.svelte";

  type View = { button: string; press: string; busy: boolean; fraction: number; cut?: boolean; info: string };
  let { view, onpress, line = false, children }: { view: View; onpress: () => void; line?: boolean; children: Snippet } = $props();

  // The button goes back to what a press does next once its rule has ended,
  // see lib/buttonwork.svelte.ts.
  const work = new ButtonWork(() => ({ busy: view.busy, fraction: view.fraction, cut: view.cut, face: view }));
  const face = $derived(work.face);
  // A press while the rule ends does nothing, and leaves the button on, so
  // the keyboard stays on it.
  function press() {
    if (!work.finishing) onpress();
  }
</script>

{#if line}
  <span class="status muted num asks"
    ><span class="said">{@render children()}</span>{#if view.info}<span class="ask"><Info label="About the last run" side="left">{view.info}</Info></span>{/if}</span
  >
{:else}
  <!-- The second click of a double click does not stop the run the
       first started, see lib/press.ts. -->
  <Held on={face.press !== "stop" && !face.busy}>
    {#snippet children(held)}
      <button disabled={held || !face.press} onclick={onePress(press)}>{face.button}<Rule {...work.rule} /></button>
    {/snippet}
  </Held>
{/if}

<style>
  /* The line takes the room the row leaves and stands at its right end,
     so its box is never a hair narrower than its words, which clipped
     the last letter on Tim's Mac on 13 December 2026. */
  .status {
    flex: 1 1 auto;
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 4px;
    min-width: 0;
    font-size: var(--size-s);
  }

  .said {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
