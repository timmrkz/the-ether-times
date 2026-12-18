<script lang="ts">
  // Publish, first in the head of the preview of the email and nowhere
  // else, as Tim asked on 15 December 2026, so the brief is sent from
  // where it is read. When the last test went is said beside it, in the
  // head, see BriefPreview.svelte. It sends the brief through Kit to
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
  // found on 12 December 2026. Both halves are plain buttons, as Preview
  // is, in every state: the white of a highlighted button in
  // the dark theme stood on one half and not the other, and came and went
  // as stories came into the brief during a collection, found by Tim on
  // 14 December 2026. A half that cannot be pressed says so by its words.
  import Pick from "./Pick.svelte";
  import Confirm from "./Confirm.svelte";
  import Rule from "./Rule.svelte";
  import { api, errorText } from "../lib/api";
  import { failedStories, failing, later, out, publishWords, sendWords } from "../lib/brief";
  import { toasts } from "../lib/toast.svelte";
  import { preview } from "../lib/preview.svelte";
  import { today } from "../lib/today.svelte";
  import type { Preview } from "../lib/api";

  let asking = $state<Preview | null>(null);
  let reading = $state(false);
  // The account on X the brief is posted as when it is sent now, "" while
  // X is not connected in Settings, read as the box opens, so the box
  // names every place the brief goes, see publish.Share. A brief sent
  // later is posted by Post again, as Tim chose on 18 December 2026.
  let xAccount = $state("");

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
    const [p, keys] = await Promise.all([preview.load(), api.keys().catch(() => [])]);
    reading = false;
    xAccount = keys.find((k) => k.kind === "x-posting" && k.saved)?.account ?? "";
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
  const aims = [
    { value: "test", label: "Send a test", detail: "to the test tag" },
    { value: "all", label: "Publish", detail: "to everyone, asks first" },
  ];
  const checks = $derived(failing(asking));
</script>

<span class="split">
  {#if t?.earlier && !gone}
    <!-- An earlier brief that never went out, chosen by the arrows or the calendar:
         only the newest is published or tested, so the button says so. -->
    <button disabled>Not sent</button>
  {:else if testing}
    <button
      disabled={preview.testing || !t?.brief}
      onclick={() => preview.test()}>{preview.testing ? "Sending a test" : "Send a test"}</button
    >
  {:else if gone && t?.brief}
    <!-- Sent, the brief stays on Today, read only, and Publish gives way
         to how it went out, as Tim picked on 11 December 2026, see
         review.Today's Went. Its time is in the head of the preview, as
         Tim asked on 12 December 2026: on the button it squeezed the
         search. -->
    <button disabled>{publishWords(step, link, false)}</button>
  {:else}
    <button
      disabled={busy || !t?.brief || (t?.in_brief.length ?? 0) === 0}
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
    split
    disabled={!t?.brief || (t?.earlier && !gone)}
  />
  <Rule on={testing ? preview.testing : busy} />
</span>
{#if !testing && gone && link}
  <!-- Its page on Kit once Kit gives it. -->
  <button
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
    {#if xAccount && asking.stories > 0}
      <p>Sent now, it is posted on X too, as @{xAccount}, a thread of {asking.stories + 1} posts.</p>
    {/if}
    {#if checks.failed.length > 0}
      {@const stories = failedStories(checks.failed)}
      <p>{checks.failed.length === 1 ? "A check fails:" : "Checks that fail:"}</p>
      <ul class="failed" data-private>
        {#each stories as s, i (i)}
          <li>
            <span class="line"><span class="headline">{s.headline}</span><span class="wrong">&nbsp;· {s.wrong}</span></span>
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
