<script lang="ts" generics="T extends string">
  import Mark from "./Mark.svelte";

  // A choice of the list a page shows, each tab with how many it holds,
  // the chosen one raised from the well around them, the way a segmented
  // control on the Mac shows it. Sources and Today both have one, so it is
  // one component, see Consistency over novelty in CLAUDE.md.
  //
  // over names a tab something dragged is over, so it shows it would take
  // it, see Today. Every tab says its value as data-tab, so a drag finds
  // the tab under the pointer.
  //
  // A tab whose stories the language model works on, busy, shows the
  // ring of a story's mark beside its name while that lasts, the strokes
  // running round it, see Mark.svelte and tabWork in lib/today.ts. Tim
  // asked for it on 15 December 2026, over the rule along the tab's foot.
  // It stands outside the words, so they never move as it comes and goes.
  //
  // of names whose lists the tabs count, the brief on Today. When it
  // changes, the tabs count other lists, and a ring stops at once rather
  // than running off and filling, since the work did not end, it is only
  // not on what is shown. Tim saw it play out on another day, 16
  // December 2026.
  let {
    tabs,
    value,
    onpick,
    label = "Show",
    over = null,
    of = "",
  }: {
    tabs: { value: T; label: string; count: number; busy?: boolean }[];
    value: T;
    onpick: (value: T) => void;
    label?: string;
    over?: T | null;
    of?: string;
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
      ><span class="words"
        >{#if t.busy !== undefined}{#key of}<span class="ring"><Mark done={false} busy={t.busy} label="" bare /></span>{/key}{/if}{t.label}
        <span class="count num">{t.count}</span></span
      ></button
    >
  {/each}
</div>

<style>
  /* The tabs fill the well, each as tall as a button, with a button's
     words, as the segments of a Mac's segmented control fill it, so they
     read at the size of Collect and the source pills beside them. In a
     padded well they were 22 px high with smaller words, and Tim found
     them small, issue 95. */
  .switch {
    flex: none;
    display: flex;
    width: 100%;
    height: var(--control-h);
    box-sizing: border-box;
    border-radius: var(--radius-m);
    background: var(--ink-1);
    box-shadow: inset 0 0 0 var(--line-w) var(--btn-line);
  }

  .switch button {
    flex: 1;
    height: var(--control-h);
    border: 0;
    border-radius: var(--radius-m);
    background: transparent;
    color: var(--muted);
    font-size: var(--size-m);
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
    box-shadow: inset 0 0 0 var(--line-w) var(--muted);
  }

  /* A tab something dragged is over, ready to take it: edged in ink, as
     a field with the keyboard in it is. */
  .switch button.over {
    color: var(--text);
    box-shadow:
      0 0 0 var(--line-w) var(--muted),
      0 0 0 3px var(--accent-wash);
  }

  /* The ring stands left of the words, one small space from them, and
     takes no room of its own. */
  .words {
    position: relative;
  }

  .ring {
    position: absolute;
    right: calc(100% + 6px);
    top: 50%;
    translate: 0 -50%;
    line-height: 0;
  }

  .count {
    color: var(--faint);
    font-weight: 500;
  }
</style>
