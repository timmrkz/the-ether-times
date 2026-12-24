<script lang="ts">
  // A list behind one click, with how much it holds in its head: the
  // sites left out and the questions searched for, both on Searches. The
  // chevron is that of a disclosure in Finder's list view, pointing right
  // while closed and down while open.
  import type { Snippet } from "svelte";
  import Icon from "./Icon.svelte";

  let { head, count, open = $bindable(false), children }: { head: string; count: number; open?: boolean; children: Snippet } = $props();
</script>

<details bind:open>
  <summary>
    <span class="turn"><Icon name="chevron" size={12} /></span>
    <span class="head">{head}</span>
    <span class="muted num">{count}</span>
  </summary>
  {@render children()}
</details>

<style>
  details {
    flex: none;
  }

  summary {
    display: flex;
    align-items: center;
    gap: 6px;
    cursor: default;
    list-style: none;
  }

  summary::-webkit-details-marker {
    display: none;
  }

  .turn {
    display: inline-grid;
    color: var(--muted);
  }

  details[open] .turn {
    transform: rotate(90deg);
  }

  .head {
    font-weight: 600;
  }

  details[open] > summary {
    margin-bottom: var(--gap);
  }
</style>
