<script lang="ts">
  // Cards of numbers beside each other, Stat.svelte each, four to a row,
  // or two, or one, all of one width, so no row ends in a strip of
  // nothing. columns is how many a wide page has.
  import type { Snippet } from "svelte";
  let { label, columns = 4, children }: { label: string; columns?: 1 | 4; children: Snippet } = $props();
</script>

<div class="room">
  <div class={["stats", { one: columns === 1 }]} role="group" aria-label={label}>{@render children()}</div>
</div>

<style>
  .room {
    flex: none;
    container: stats / inline-size;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--gap);
  }

  @container stats (width < 1080px) {
    .stats {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }

  @container stats (width < 432px) {
    .stats {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .stats.one {
    grid-template-columns: minmax(0, 1fr);
  }
</style>
