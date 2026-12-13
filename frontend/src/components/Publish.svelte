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
  //
  // It is one split button, as GitHub's merge button is, which Tim asked
  // for on 11 December 2026: its arrow half picks what the button does,
  // and the pick is kept between runs, see lib/preview.svelte.ts. Send a
  // test sends the email to the test tag in Kit only, at once and as
  // often as he likes, exactly the email Send now would send, a sent
  // brief as it went. Publish sends to every subscriber and asks first.
  // The rule of its work runs along the foot of both halves, since the
  // two are one button, and stopping at the arrow read as broken, Tim
  // found on 12 December 2026.
  import Pick from "./Pick.svelte";
  import Confirm from "./Confirm.svelte";
  import Rule from "./Rule.svelte";
  import { api, errorText } from "../lib/api";
  import { failedStories, failing, later, out, publishWords, sendWords, wentWords } from "../lib/brief";
  import { toasts } from "../lib/toast.svelte";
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
  const testing = $derived(preview.to === "test");
  const tested = $derived(
    preview.tested ? `Test sent at ${preview.tested.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}` : "",
  );
  const aims = [
    { value: "test", label: "Send a test", detail: "to the test tag" },
    { value: "all", label: "Publish", detail: "to everyone, asks first" },
  ];
  const checks = $derived(failing(asking));
</script>

<!-- The test sent last is the newest brief's, so an earlier brief does
     not say it. -->
{#if testing && tested && !t?.earlier}
  <span class="went">{tested}</span>
{/if}
<span class="split">
  {#if t?.earlier && !gone}
    <!-- An earlier brief that never went out, chosen by the arrows or the calendar:
         only the newest is published or tested, so the button says so. -->
    <button disabled title="An earlier brief that never went out. Only the newest brief is sent, go to it with the arrow beside the date">Not sent</button>
  {:else if testing}
    <button
      class="primary"
      disabled={preview.testing || !t?.brief}
      title={gone
        ? "Send the email as it went out to the test tag in Kit only, again, not to the subscribers. The tag is in Settings"
        : "Send the email as Send now would send it to the test tag in Kit only, not to the subscribers. The tag is in Settings"}
      onclick={() => preview.test()}>{preview.testing ? "Sending a test" : "Send a test"}</button
    >
  {:else if gone && t?.brief}
    <!-- Sent, the brief stays on Today, read only, and Publish gives way
         to how it went out, as Tim picked on 11 December 2026, see
         review.Today's Went. Its time is in the head of the preview and
         in the title, as Tim asked on 12 December 2026: on the button it
         squeezed the search. -->
    <button disabled title={wentWords(step, t.sent_at, now())}>{publishWords(step, link, false)}</button>
  {:else}
    <button
      class="primary"
      disabled={busy || !t?.brief || (t?.in_brief.length ?? 0) === 0}
      title="Send the brief to every subscriber through Kit, now or at the send time. It asks first"
      onclick={ask}>{publishWords(step, link, busy)}</button
    >
  {/if}
  <Pick
    value={preview.to}
    options={aims}
    onpick={(v) => preview.aim(v === "all" ? "all" : "test")}
    label="What the button does"
    face="icon"
    icon="more"
    split={(!testing && gone) || (t?.earlier && !gone) ? "plain" : "ink"}
    align="right"
    disabled={!t?.brief || (t?.earlier && !gone)}
    title="Pick what the button does: Send a test, to the test tag in Kit only, or Publish, to every subscriber. The pick is kept"
  />
  <Rule on={testing ? preview.testing : busy} />
</span>
{#if !testing && gone && link}
  <!-- Its page on Kit once Kit gives it. -->
  <button
    title="Open the brief on Kit's page of past briefs, in the browser"
    onclick={() => api.openBriefLink(t!.brief).catch((e) => toasts.say("today", errorText(e), { report: true }))}>On the web</button
  >
{/if}

{#if asking}
  {@const at = asking.send_at}
  {@const scheduled = later(at, now())}
  {@const size = `${asking.stories === 1 ? "1 story" : `${asking.stories} stories`} and ${asking.seconds} seconds to read`}
  <Confirm title="Send the brief to every subscriber?" oncancel={() => (asking = null)}>
    <!-- Each button sends an email of its own: by Settings it is dated
         the send day, sent now it is dated today, so the box names the
         subject of each, see review.Preview's TitleNow. -->
    {#if !scheduled || asking.title === asking.title_now}
      <p data-private>
        “{scheduled ? asking.title : asking.title_now}”, {size}, goes out through Kit to every subscriber and onto its page of past
        briefs. It cannot be taken back.
      </p>
    {:else}
      <p>The brief, {size}, goes out through Kit to every subscriber and onto its page of past briefs. It cannot be taken back.</p>
      <p data-private>
        Sent {sendWords(at, now())}, its subject is “{asking.title}”. Sent now, it is “{asking.title_now}”.
      </p>
    {/if}
    {#if checks.failed.length > 0}
      {@const stories = failedStories(checks.failed)}
      <p>{checks.failed.length === 1 ? "A check fails:" : "Checks that fail:"}</p>
      <ul class="failed" data-private>
        {#each stories as s, i (i)}
          <li title={s.all}>
            <span class="line"><span class="headline">{s.headline}</span><span class="wrong">&nbsp;· {s.wrong}</span></span>
            {#if s.ran}<span class="ran">{s.ran}</span>{/if}
          </li>
        {/each}
      </ul>
    {:else if checks.waiting.length > 0}
      <p>Some checks are still running.</p>
    {/if}
    {#snippet actions()}
      <button onclick={() => (asking = null)}>Cancel</button>
      {#if scheduled}
        <button class="danger" onclick={() => send(at)}>Send {sendWords(at, now(), true)}</button>
      {/if}
      <button class="danger" onclick={() => send("")}>Send now</button>
    {/snippet}
  </Confirm>
{/if}

<style>
  /* How the brief went out, in the muted ink of a status, where Publish
     stood. */
  .went {
    font-size: var(--size-s);
    color: var(--muted);
    white-space: nowrap;
  }

  /* The two halves of the split button meet with no corners between
     them, the arrow's side in Pick.svelte. */
  .split {
    display: flex;
    border-radius: var(--radius-s);
  }

  .split > button {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }

  /* One line for each story. A long headline is cut short with an
     ellipsis, what is wrong never is: the whole of it is the line's
     title, and in the story's pane. The space over the list is the
     box's, see Confirm.svelte. */
  .failed {
    margin-bottom: 0;
    padding: 0;
    list-style: none;
    color: var(--err);
  }

  .failed .line {
    display: flex;
    overflow: hidden;
    white-space: nowrap;
  }

  /* Which story of which brief a repeat repeats, on a line of its own
     under it, in the muted ink of what explains. */
  .ran {
    display: block;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--muted);
  }

  .headline {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text);
  }

  .wrong {
    flex: none;
  }
</style>
