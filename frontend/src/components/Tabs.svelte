<script lang="ts" generics="T extends string">
  import Rule from "./Rule.svelte";

  // A choice of the list a page shows, each tab with how many it holds,
  // the chosen one raised from the well around them, the way a segmented
  // control on the Mac shows it. Sources and Today both have one, so it is
  // one component, see Consistency over novelty in CLAUDE.md.
  //
  // over names a tab something dragged is over, so it shows it would take
  // it, see Today. Every tab says its value as data-tab, so a drag finds
  // the tab under the pointer.
  //
  // A tab whose stories the language model works on wears the rule along
  // its foot, on, filled to fraction, as Tim asked on 14 December 2026,
  // so the work shows on Today too, see tabWork in lib/today.ts.
  let {
    tabs,
    value,
    onpick,
    label = "Show",
    over = null,
  }: {
    tabs: { value: T; label: string; count: number; on?: boolean; fraction?: number }[];
    value: T;
    onpick: (value: T) => void;
    label?: string;
    over?: T | null;
  } = $props();
</script>

<div class="switch" role="group" aria-label={label}>
  {#each tabs as t (t.value)}
    <button
      class:on={value === t.value}
      class:over={over === t.value}
      aria-pressed={value === t.value}
      data-tab={t.value}
      onclick={() => onpick(t.value)}
      >{t.label} <span class="count num">{t.count}</span><Rule on={!!t.on} fraction={t.fraction ?? -1} /></button
    >
  {/each}
</div>

<style>
  .switch {
    flex: none;
    display: flex;
    gap: 2px;
    width: 100%;
    padding: 3px;
    box-sizing: border-box;
    border-radius: var(--radius-m);
    background: var(--ink-1);
  }

  .switch button {
    flex: 1;
    height: calc(var(--control-h) - 6px);
    border: 0;
    border-radius: 5px;
    background: transparent;
    color: var(--muted);
    font-size: var(--size-s);
    font-weight: 500;
  }

  /* A tab under the pointer darkens its words and takes half the face of
     the chosen one, so it shows it can be chosen, as Tim asked. */
  .switch button:hover:not(.on, :disabled) {
    color: var(--text);
    background: color-mix(in srgb, var(--ink-2) 55%, transparent);
  }

  .switch button.on {
    background: var(--ink-2);
    color: var(--text);
    font-weight: 600;
    box-shadow: 0 0 0 var(--line-w) var(--line);
  }

  /* A tab something dragged is over, ready to take it: edged in ink, as
     a field with the keyboard in it is. */
  .switch button.over {
    color: var(--text);
    box-shadow:
      0 0 0 var(--line-w) var(--muted),
      0 0 0 3px var(--accent-wash);
  }

  /* A tab has no edge, so the rule lies along its own foot, clipped to
     its corners. */
  .switch button > :global(.rule-frame) {
    inset: 0;
  }

  .count {
    color: var(--faint);
    font-weight: 500;
  }
</style>
