<script lang="ts">
  // What the app remembers of the stories told, one tab of it: a pair of
  // stories to answer at a time, those answered, or the questions left open, as
  // the user asked on 28 December 2026 for "a page where I can grade or tick a
  // box or answer a question or connect some links". It says nothing of how the
  // app read a pair, since the answers are what proves it.
  // See docs/decisions/2026-12-28-a-memory-of-questions.md.
  import type { MemoryLink } from "../lib/api";
  import { asked, countsSaid, keyOfLeft, keyOfLink, leftColumns, linkColumns, proofSaid, saidOf, shownLeft, shownLinks, type MemoryTab } from "../lib/memory";
  import { memory } from "../lib/memory.svelte";
  import { dayOfBrief } from "../lib/research";
  import { Sorting } from "../lib/sorting.svelte";
  import Empty from "./Empty.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Table from "./Table.svelte";
  import ValuePill from "./ValuePill.svelte";

  let { tab, typed = $bindable() }: { tab: MemoryTab; typed: string } = $props();

  const now = $derived(memory.now);
  const pair = $derived(memory.ask[0]);
  const links = new Sorting("memory links", { key: "said", down: false });
  const open = new Sorting("memory open", { key: "day", down: true });
</script>

{#snippet end(which: string, of: MemoryLink["new"], fact: MemoryLink["raised"])}
  <div class="end">
    <span class="num muted">{which}, {dayOfBrief(of.brief)}</span>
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
        <!-- The one question on the page, which the two buttons answer, as the
             user asked on 28 December 2026. The question the app found between
             the two stories is not said here: it read as the one to answer,
             and it leans towards Yes. -->
        <h1>{pair ? asked : ""}</h1>
        <button disabled={memory.answered.length === 0} onclick={() => memory.undo()}>Undo</button>
        {#if pair}
          <button onclick={() => void memory.say(pair, "apart")}>{saidOf("apart")}</button>
          <button onclick={() => void memory.say(pair, "one")}>{saidOf("one")}</button>
        {/if}
      </div>
    {/if}
    {#if pair}
      <article class="pair" aria-label="A pair to answer" data-private>
        {@render end("Earlier", pair.old, pair.raised)}
        {@render end("Later", pair.new, pair.answer)}
      </article>
    {:else}
      <Empty head="No pair to answer" line={now.begun ? "New ones come as your briefs tell more stories." : "Press Grow, and the pairs it finds come here."} />
    {/if}
    <div class="proof asks">
      <p class="verdict">{proofSaid(now)}</p>
      {#each countsSaid(now) as line (line)}<p class="muted num">{line}</p>{/each}
      <span class="ask"
        ><Info label="How it is proven" side="left"
          >The app looks for stories that go on in two ways, with its memory of links and of your answers, and without. Both read as many pairs, with the same words. Where one takes a pair for a link and the other does not, your answer says which was right. The memory works once it is right on 15 of 20 of those. The page does not tell you which way found a pair.</Info
        ></span
      >
    </div>
  {:else if tab === "links"}
    {#if now.links.length === 0}
      <Empty head="Nothing answered yet" line="The pairs you answered stand here, and each answer can be turned round." />
    {:else}
      <!-- A wrong answer is put right in its row, whichever it was. -->
      <Table columns={linkColumns} rows={shownLinks(now.links, typed)} keyOf={keyOfLink} of={() => "a pair"} sorting={links} {typed} left={() => undefined} tall>
        {#snippet room()}
          <button class="quiet bin" tabindex="-1"><Icon name="check" /></button>
        {/snippet}
        {#snippet cells(l)}
          <td class="name"><span class="two" data-private>{l.question || "—"}</span></td>
          <td class="muted"><span class="two" data-private>{l.new.headline}</span></td>
          <td class="muted"><span class="two" data-private>{l.old.headline}</span></td>
          <td class="muted"><ValuePill of="answer" value={saidOf(l.said)} bind:typed /></td>
        {/snippet}
        {#snippet acts(l)}
          {#if l.said === "one"}
            <button class="quiet danger bin" data-log="Change to No" aria-label="Change to No" onclick={() => void memory.say(l, "apart")}><Icon name="trash" /></button>
          {:else}
            <button class="quiet bin" data-log="Change to Yes" aria-label="Change to Yes" onclick={() => void memory.say(l, "one")}><Icon name="check" /></button>
          {/if}
        {/snippet}
      </Table>
    {/if}
  {:else if now.open.length === 0}
    <Empty head="No open questions yet" line="Every story read leaves up to three, and later news is held against them." />
  {:else}
    <Table columns={leftColumns} rows={shownLeft(now.open, typed)} keyOf={keyOfLeft} of={() => "an open question"} sorting={open} {typed} left={() => undefined} tall>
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

  .says {
    flex: none;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  h1 {
    flex: 1;
    font-size: var(--size-l);
    font-weight: 600;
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
