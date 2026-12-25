<script lang="ts">
  // What a page shows while it has nothing to list, in the middle of the
  // page: what would be here in the face of the headlines, and in a line
  // under it how it gets here. Today and Sources both start this way,
  // so it is one component. What can be done about it stands under the
  // line, as on a page that could not be read, see Failed.svelte. With
  // nothing to do about it, there is no line.
  import type { Snippet } from "svelte";
  let { head, line, children }: { head: string; line?: string; children?: Snippet } = $props();
</script>

<div class="empty">
  <h1>{head}</h1>
  {#if line}<p class="muted">{line}</p>{/if}
  {#if children}<div class="row acts">{@render children()}</div>{/if}
</div>

<style>
  .empty {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: var(--edge);
    text-align: center;
  }

  h1 {
    font-family: var(--serif);
    font-size: var(--size-xl);
    line-height: 28px;
    font-weight: 700;
  }

  p {
    max-width: 52ch;
    overflow-wrap: anywhere;
  }

  .acts {
    margin-top: 8px;
  }
</style>
