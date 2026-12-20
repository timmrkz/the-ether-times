<script lang="ts">
  import Icon from "./Icon.svelte";

  // The place something held is let go of, drawn while the hand is over
  // it: a dashed frame --gap in from its edges, over a soft wash, with
  // what letting go does in its middle, as Tim chose on 16 December 2026
  // for a story dragged onto the pane of another. A sentence of a draft
  // dragged onto the picked card says it the same way, see Drafts. What
  // it stands over fades, which its parent says, since only the parent
  // knows what it holds. Its parent is positioned.
  let { icon, words }: { icon: string; words: string } = $props();
</script>

<div class="drop" aria-hidden="true"><span class="say"><Icon name={icon} />{words}</span></div>

<style>
  .drop {
    position: absolute;
    inset: var(--gap);
    display: flex;
    align-items: center;
    justify-content: center;
    border: var(--line-w) dashed var(--muted);
    border-radius: var(--radius-m);
    background: var(--accent-wash);
    pointer-events: none;
  }

  /* The words stand on the app's own paper, so what fades under them
     does not run through them. */
  .say {
    height: var(--control-h);
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 var(--control-pad);
    border-radius: calc(var(--control-h) / 2);
    background: var(--ink-0);
    box-shadow: 0 0 0 var(--line-w) var(--line);
    color: var(--text);
    font-size: var(--size-m);
    font-weight: 600;
    white-space: nowrap;
  }
</style>
