<script lang="ts">
  // What the app remembers of the stories told, one tab of it: a pair of
  // stories to answer at a time, all the links there are, or the questions
  // left open, as the user asked on 28 December 2026 for "a page where I can
  // grade or tick a box or answer a question or connect some links". An answer
  // is the act Connect on Today makes, so either shows in both. It says
  // nothing of how the app read a pair, since the answers are what proves it.
  // See docs/decisions/2026-12-28-a-memory-of-questions.md.
  import type { MemoryLink } from "../lib/api";
  import { countsSaid, foundBy, keyOfLeft, keyOfLink, leftColumns, linkColumns, proofSaid, saidOf, type MemoryTab } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { dayOfBrief } from "../lib/research";
  import { Sorting } from "../lib/sorting.svelte";
  import { withGone, type Gone } from "../lib/table";
  import Empty from "./Empty.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Table from "./Table.svelte";

  let { tab }: { tab: MemoryTab } = $props();

  const now = $derived(memory.now);
  const pair = $derived(memory.ask[0]);
  const links = new Sorting("memory links", { key: "said", down: false });
  const open = new Sorting("memory open", { key: "day", down: true });

  // A link cut keeps its place and offers itself back.
  let gone = $state.raw<Gone<MemoryLink>[]>([]);
  const goneOf = (l: MemoryLink) => gone.find((g) => keyOfLink(g.row) === keyOfLink(l));
  const rows = $derived(withGone(now?.links ?? [], gone, keyOfLink));
  function cut(l: MemoryLink) {
    gone = [...gone, { row: l, at: now?.links.findIndex((x) => keyOfLink(x) === keyOfLink(l)) ?? 0 }];
    void memory.say(l, "apart");
  }
  function left(l: MemoryLink) {
    const g = goneOf(l);
    if (!g) return undefined;
    const end = () => (gone = gone.filter((x) => x !== g));
    return { what: "Another matter", undo: () => void memory.say(l, l.said).then(end), end };
  }
</script>

{#snippet end(of: MemoryLink["new"], fact: MemoryLink["raised"])}
  <div class="end">
    <span class="day num muted">{dayOfBrief(of.brief)}</span>
    <h2>{of.headline}</h2>
    {#if fact.words}<p class="muted">{fact.words}</p>{/if}
  </div>
{/snippet}

{#if now}
  {#if tab === "answer"}
    <!-- Over the pair, so they stand still under the hand from one pair to the
         next, however long its words are. -->
    {#if pair || memory.answered.length}
      <div class="says">
        <button disabled={memory.answered.length === 0} onclick={() => memory.undo()}>Undo</button>
        <span class="room"></span>
        {#if pair}
          <button onclick={() => void memory.say(pair, "apart")}>Another matter</button>
          <button class="primary" onclick={() => void memory.say(pair, "one")}>Goes on</button>
        {/if}
      </div>
    {/if}
    {#if pair}
      <article class="pair" aria-label="A pair to answer" data-private>
        {@render end(pair.old, pair.raised)}
        <p class="question">{pair.question}</p>
        {@render end(pair.new, pair.answer)}
      </article>
    {:else}
      <Empty head="No pair to answer" line={now.begun ? "New ones come as your briefs tell more stories." : "Press Grow, and the pairs it finds come here."} />
    {/if}
    <div class="proof asks">
      <p class="verdict">{proofSaid(now)}</p>
      {#each countsSaid(now) as line (line)}<p class="muted num">{line}</p>{/each}
      <span class="ask"
        ><Info label="How it is proven" side="left"
          >Each pair is read twice, from the two stories alone and with what the app remembers of them. Where the two readings differ, your answer says which was right. The memory works once it is right on 15 of 20 of those. You are not told which reading a pair comes from.</Info
        ></span
      >
    </div>
  {:else if tab === "links"}
    {#if rows.length === 0}
      <Empty head="No links yet" line="A link is a question one story raised and a later one answered." />
    {:else}
      <Table columns={linkColumns} {rows} keyOf={keyOfLink} of={() => "a link"} sorting={links} {left} tall>
        {#snippet room()}
          <button class="quiet bin" tabindex="-1"><Icon name="check" /></button>
          <button class="quiet danger bin" tabindex="-1"><Icon name="trash" /></button>
        {/snippet}
        {#snippet cells(l)}
          <td class="name"><span class="two" data-private>{l.question || "—"}</span></td>
          <td class="muted"><span class="two" data-private>{l.new.headline}</span></td>
          <td class="muted"><span class="two" data-private>{l.old.headline}</span></td>
          <td class="muted">{foundBy(l)}</td>
          <td class="muted">{saidOf(l.said)}</td>
        {/snippet}
        {#snippet acts(l)}
          {#if l.said !== "one"}<button class="quiet bin" data-log="Goes on" aria-label="Goes on" onclick={() => void memory.say(l, "one")}><Icon name="check" /></button>{/if}
          <button class="quiet danger bin" data-log="Another matter" aria-label="Another matter" onclick={() => cut(l)}><Icon name="trash" /></button>
        {/snippet}
      </Table>
    {/if}
  {:else if now.open.length === 0}
    <Empty head="No open questions yet" line="Every story read leaves up to three, and later news is held against them." />
  {:else}
    <Table columns={leftColumns} rows={now.open} keyOf={keyOfLeft} of={() => "an open question"} sorting={open} left={() => undefined} tall>
      {#snippet room()}{/snippet}
      {#snippet acts()}{/snippet}
      {#snippet cells(q)}
        <td class="name"><span class="two" data-private>{q.question}</span></td>
        <td class="muted"><span class="two" data-private>{q.story.headline}</span></td>
        <td class="muted num">{dayOfBrief(q.story.brief)}</td>
        <td class="muted"><span class="two" data-private>{q.answered?.headline ?? "—"}</span></td>
      {/snippet}
    </Table>
  {/if}
{/if}

<style>
  .proof,
  .pair {
    flex: none;
    display: grid;
    gap: 4px;
    padding: 14px 18px;
    border-radius: 10px;
    background: var(--ink-2);
  }

  .proof {
    position: relative;
  }

  .proof .ask {
    position: absolute;
    top: 12px;
    right: 14px;
  }

  .verdict {
    font-weight: 600;
  }

  .pair {
    gap: var(--gap);
    padding: 18px;
    overflow: auto;
    flex: 0 1 auto;
  }

  .end {
    display: grid;
    gap: 4px;
  }

  h2 {
    font-size: var(--size-l);
    font-weight: 600;
  }

  /* What joins the two, set apart by a line on its left alone. */
  .question {
    padding: 4px 0 4px 14px;
    border-left: 2px solid var(--line);
    font-size: var(--size-l);
  }

  .says {
    flex: none;
    display: flex;
    gap: var(--gap);
  }

  .room {
    flex: 1;
  }

  .two {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    white-space: normal;
  }
</style>
