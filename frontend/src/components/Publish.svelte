<script lang="ts">
  // Publish, in the bar over the list: it sends the brief through Kit to
  // every subscriber, and onto Kit's page of past briefs. It cannot be
  // taken back, so it asks first, in the one box there is, naming when
  // the brief goes out and every check that fails, see the spec's Checks
  // before publishing and CLAUDE.md's What cannot be taken back asks
  // first. The box opens on Cancel, and Send now, which cannot be taken
  // back, wears the colour of a warning. A brief on its way is never
  // offered again: the button then says how far it went, see
  // internal/publish, which sends nothing twice.
  import Confirm from "./Confirm.svelte";
  import Rule from "./Rule.svelte";
  import { failedStories, failing, later, out, publishWords, sendWords } from "../lib/brief";
  import { preview } from "../lib/preview.svelte";
  import { today } from "../lib/today.svelte";
  import type { Preview } from "../lib/api";

  let asking = $state<Preview | null>(null);
  let reading = $state(false);

  const t = $derived(today.now);
  const step = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.step : (t?.step ?? ""));
  const link = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.link : (t?.link ?? ""));
  const gone = $derived(out(step, link));
  const busy = $derived(preview.publishing || reading);

  // The box shows the brief as it is now, its checks with it, so it is
  // read before the box opens.
  async function ask() {
    if (busy || gone || !t?.brief) return;
    reading = true;
    const p = await preview.load();
    reading = false;
    if (p) asking = p;
  }

  // The brief the box showed is the one sent: one that changed since is
  // refused, see internal/publish. Sent now, it is dated today, which
  // has a version of its own.
  function send(at: string) {
    const version = (at === "" ? asking?.version_now : asking?.version) ?? "";
    asking = null;
    void preview.publish(at, version);
  }

  const now = () => new Date();
  const checks = $derived(failing(asking));
</script>

<button
  class="primary"
  disabled={busy || gone || !t?.brief || (t?.in_brief.length ?? 0) === 0}
  title={gone ? "The brief went out, see Briefs" : "Send the brief to every subscriber through Kit, now or at the send time. It asks first"}
  onclick={ask}>{publishWords(step, link, busy)}<Rule on={busy} /></button
>

{#if asking}
  {@const at = asking.send_at}
  <Confirm title="Send the brief to every subscriber?" oncancel={() => (asking = null)}>
    <p data-private>
      “{asking.title}”, {asking.stories === 1 ? "1 story" : `${asking.stories} stories`} and {asking.seconds} seconds to read, goes out
      through Kit to every subscriber and onto its page of past briefs. It cannot be taken back.
    </p>
    {#if checks.failed.length > 0}
      {@const stories = failedStories(checks.failed)}
      <p>{stories.length === 1 ? "A story has checks that fail:" : `${stories.length} stories have checks that fail:`}</p>
      <ul class="failed" data-private>
        {#each stories as s, i (i)}
          <li title={s.all}><span class="headline">{s.headline}</span> · {s.wrong}</li>
        {/each}
      </ul>
    {:else if checks.waiting.length > 0}
      <p>Some checks are still running.</p>
    {/if}
    {#snippet actions()}
      <button onclick={() => (asking = null)}>Cancel</button>
      {#if later(at, now())}
        <button class="danger" onclick={() => send(at)}>Send {sendWords(at, now())}</button>
      {/if}
      <button class="danger" onclick={() => send("")}>Send now</button>
    {/snippet}
  </Confirm>
{/if}

<style>
  /* One line for each story, cut short with an ellipsis where it is
     longer than the box: the whole of it is the line's title, and in the
     story's pane. */
  .failed {
    margin: 0;
    padding: 0;
    list-style: none;
    color: var(--err);
  }

  .failed li {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .headline {
    color: var(--text);
  }
</style>
