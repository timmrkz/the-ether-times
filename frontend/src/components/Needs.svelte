<script lang="ts">
  // A tile of Overview for something that is wrong now, with what the user can do about it
  // as its buttons: a source no Collect can read, work that fails. It goes as soon as that
  // is over. See Overview.svelte.
  import type { Snippet } from "svelte";

  // why is what an error said, in its own words.
  let { label = "Needs you", warn = true, head, more, why = "", children }: { label?: string; warn?: boolean; head: string; more: string; why?: string; children: Snippet } = $props();
</script>

<section class="needs" aria-label={head}>
  <p class="label muted"><span class={["dot", { warn }]}></span>{label}</p>
  <h2>{head}</h2>
  <p class="more muted num">{more}</p>
  {#if why}<p class="why muted">{why}</p>{/if}
  <div class="does">{@render children()}</div>
</section>

<style>
  .needs {
    display: flex;
    flex-direction: column;
    padding: 14px 18px 12px;
    border-radius: 10px;
    background: var(--ink-2);
    border: var(--line-w) solid var(--line);
  }

  .label {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 16px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  h2 {
    margin-top: 4px;
    font-size: var(--size-m);
    font-weight: 600;
    line-height: 20px;
    overflow-wrap: anywhere;
  }

  .more {
    margin: 4px 0 10px;
    font-size: var(--size-s);
    line-height: 16px;
  }

  /* What a site answered may be long, and is whole on Sources. */
  .why {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    margin: -6px 0 10px;
    overflow: hidden;
    overflow-wrap: anywhere;
    font-size: var(--size-s);
    line-height: 16px;
  }

  .does {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: auto;
  }
</style>
