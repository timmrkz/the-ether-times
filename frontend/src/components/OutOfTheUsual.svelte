<script lang="ts">
  // What stands out on Performance, at the head of the page: what failed,
  // what held something up and what took far longer than usual, what cost
  // the most first, and what leaves memory behind, each a line that opens
  // the run, the step or the start of the app it was in.
  // It is on this page and nowhere else, and with nothing to say there is
  // no list, only that nothing does. See internal/timings/outliers.go.
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import type { PerformancePage } from "../lib/api";
  import { outLine, type OutLine } from "../lib/performance";

  let { page, onopen }: { page: PerformancePage; onopen: (to: OutLine["to"]) => void } = $props();
</script>

<section class="card" aria-label="What stands out">
  <div class="top muted">
    What stands out<Info label="What stands out">
      What failed or was cut off, a source that kept a Collect waiting after the others were read, a story that waited behind others for longer than it was worked on, an ask that waited for the language model for over half a minute, a run far slower than usual, and work after which the app holds at least 200 MB more until it closes, in most of the starts in which it ran with nothing beside it. Usual is the one in the middle of all the runs the app still has the times of, about five weeks.
    </Info>
  </div>
  {#each page.out as o (`${o.kind} ${o.name} ${o.source}`)}
    {@const l = outLine(o, page)}
    <button class="item line" data-log="What stands out, {o.kind}" onclick={() => onopen(l.to)}>
      <span class="dot {o.kind === 'failed' || o.kind === 'cut' ? 'err' : 'warn'}"></span>
      <span class="what">{l.what}</span>
      <span class="num">{l.amount}</span>
      <span class="num muted when">{l.when}</span>
      <Icon name="chevron" size={14} />
    </button>
  {:else}
    <p class="none muted">Nothing took far longer than usual, and nothing failed.</p>
  {/each}
</section>

<style>
  .card {
    flex: none;
    background: var(--ink-2);
    border-radius: 10px;
  }

  .top {
    display: flex;
    align-items: center;
    gap: 4px;
    height: 36px;
    padding: 0 18px;
    font-size: var(--size-s);
  }

  /* A row is a line and what stands on it, from edge to edge of the card. */
  .card .line {
    display: flex;
    align-items: center;
    gap: var(--gap);
    width: 100%;
    height: 40px;
    min-height: 40px;
    padding: 0 14px 0 18px;
    border: none;
    border-top: var(--line-w) solid var(--line);
    border-radius: 0;
    background: transparent;
    text-align: left;
    font-weight: 400;
  }

  .what {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    font-weight: 600;
  }

  .when {
    min-width: 12em;
    text-align: right;
  }

  .none {
    padding: 10px 18px;
    border-top: var(--line-w) solid var(--line);
  }

  /* A page too narrow for all three keeps what it was and how much. */
  @container page (width < 720px) {
    .when {
      display: none;
    }
  }
</style>
