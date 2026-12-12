<script lang="ts">
  // A run the user starts with a button and stops with the same one,
  // Collect and Find sources alike: the line that says where it stands,
  // which each gives as its children, and the button with its rule. One
  // component, so the two never come to look different, see CLAUDE.md's
  // Work in hand looks the same wherever it is.
  import type { Snippet } from "svelte";
  import Rule from "./Rule.svelte";

  type View = { button: string; press: string; busy: boolean; fraction: number; title: string };
  let { view, onpress, children }: { view: View; onpress: () => void; children: Snippet } = $props();
</script>

<span class="status muted num">{@render children()}</span>
<button title={view.title} disabled={!view.press} onclick={onpress}>{view.button}<Rule on={view.busy} fraction={view.fraction} /></button>

<style>
  .status {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
</style>
