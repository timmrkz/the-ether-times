<script lang="ts">
  // What a page shows while it has nothing to list, in the middle of the
  // page: what would be here in the face of the headlines, and in a line
  // under it how it gets here. Today and Sources both start this way,
  // so it is one component, used twice.
  let { head, line }: { head: string; line: string } = $props();
</script>

<div class="empty">
  <h1>{head}</h1>
  <p class="muted">{line}</p>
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
  }
</style>
