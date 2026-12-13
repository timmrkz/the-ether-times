<script lang="ts">
  // A run the user starts with a button and stops with the same one,
  // Collect and Find sources alike: the line that says where it stands,
  // which each gives as its children, and the button with its rule. One
  // component, so the two never come to look different, see CLAUDE.md's
  // Work in hand looks the same wherever it is. What the line cannot say
  // in a few words, why the last run failed or what its count means, is
  // behind an info mark at its end, which shows while the pointer is on
  // the line, never in hover text, see No hover text in CLAUDE.md.
  import type { Snippet } from "svelte";
  import Info from "./Info.svelte";
  import Rule from "./Rule.svelte";

  type View = { button: string; press: string; busy: boolean; fraction: number; info: string };
  let { view, onpress, children }: { view: View; onpress: () => void; children: Snippet } = $props();
</script>

<span class="status muted num asks"
  ><span class="said">{@render children()}</span>{#if view.info}<span class="ask"><Info label="About the last run" side="left">{view.info}</Info></span>{/if}</span
>
<button disabled={!view.press} onclick={onpress}>{view.button}<Rule on={view.busy} fraction={view.fraction} /></button>

<style>
  .status {
    display: flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
  }

  .said {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
