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
  import { failedStories, failing, handLabels, handNext, later, out, publishWords, sendWords, type Hand } from "../lib/brief";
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
  const aims = [
    { value: "test", label: "Send a test", detail: "to the test tag" },
    { value: "all", label: "Publish", detail: "to everyone, asks first" },
  ];
  const checks = $derived(failing(asking));

  // With Substack in Settings the brief is handed over by the clipboard,
  // as Tim chose on 17 December 2026: the button does the next press,
  // Copy subject, Copy email, then Mark sent, and its arrow does any of
  // them again. Substack sends the email, and its own test email takes
  // the place of ours. See internal/publish's handoff.go.
  const handOver = $derived(preview.now?.through === "substack");
  const next = $derived(handNext(step));
  const hands = (["subject", "email", "mark"] as Hand[]).map((h) => ({ value: h, label: handLabels[h] }));
  const handBusy: Record<Hand, string> = { subject: "Copying", email: "Copying", mark: "Checking" };
  const empty = $derived(!t?.brief || (t?.in_brief.length ?? 0) === 0);

  // Substack sends the email, where the app cannot ask, so the checks
  // that fail are named before the email is copied, in the box Publish
  // shows for Kit. Copying sends nothing, so its button is no warning.
  let copying = $state<Preview | null>(null);
  const copyChecks = $derived(failing(copying));
  async function hand(what: Hand) {
    if (what !== "email") return preview.hand(what);
    reading = true;
    const p = await preview.load();
    reading = false;
    if (p && failing(p).failed.length > 0) copying = p;
    else if (p) void preview.hand("email");
  }
  function copyAnyway() {
    copying = null;
    void preview.hand("email");
  }
</script>

{#snippet failedList(failed: ReturnType<typeof failing>["failed"])}
  {@const stories = failedStories(failed)}
  <p>{failed.length === 1 ? "A check fails:" : "Checks that fail:"}</p>
  <ul class="failed" data-private>
    {#each stories as s, i (i)}
      <li>
        <span class="line"><span class="headline">{s.headline}</span><span class="wrong">&nbsp;· {s.wrong}</span></span>
      </li>
    {/each}
  </ul>
{/snippet}

{#if handOver}
  <span class="split">
    {#if t?.earlier && !gone && step === "email copied"}
      <!-- An earlier brief whose email was copied and whose day went by
           before it was marked sent: Mark sent still reaches it, see
           store.carryQueued, which leaves its stories with it. -->
      <button disabled={!!preview.handing} onclick={() => hand("mark")}
        >{preview.handing ? handBusy[preview.handing] : handLabels.mark}</button
      >
    {:else if t?.earlier && !gone}
      <button disabled>Not sent</button>
    {:else if gone && t?.brief}
      <button disabled>{publishWords(step, link, false)}</button>
    {:else}
      <button disabled={!!preview.handing || reading || empty} onclick={() => hand(next)}
        >{preview.handing ? handBusy[preview.handing] : reading ? "Checking" : handLabels[next]}</button
      >
    {/if}
    <Pick
      value={next}
      options={hands}
      onpick={(v) => hand(v as Hand)}
      label="What to copy"
      face="icon"
      icon="more"
      split
      disabled={empty || gone || t?.earlier || !!preview.handing || reading}
    />
    <Rule on={!!preview.handing || reading} />
  </span>
{:else}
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
{/if}
{#if (handOver || !testing) && gone && link}
  <!-- Its page on Kit once Kit gives it, or on Substack once its feed
       showed it. -->
  <button
    onclick={() => api.openBriefLink(t!.brief).catch((e) => toasts.say("today", errorText(e), { report: true }))}>On the web</button
  >
{/if}

{#if preview.missing}
  <!-- Mark sent found no post on the feed: the brief may have gone out
       under another title, or be scheduled. Marked sent, it is out, and
       the next Collect starts the next brief, so it asks first. -->
  <Confirm title="Mark the brief sent?" oncancel={() => (preview.missing = "")}>
    <p data-private>
      “{preview.now?.title}” was not found on your Substack: {preview.missing}. Mark it sent anyway, without its page? The
      next Collect then starts a new brief.
    </p>
    {#snippet actions()}
      <button onclick={() => (preview.missing = "")}>Cancel</button>
      <button class="danger" onclick={() => preview.hand("mark", true)}>Mark sent</button>
    {/snippet}
  </Confirm>
{/if}

{#if copying}
  <Confirm title="Copy the email anyway?" oncancel={() => (copying = null)}>
    <p>Substack sends what you paste, and the app cannot ask again there.</p>
    {@render failedList(copyChecks.failed)}
    {#snippet actions()}
      <button onclick={() => (copying = null)}>Cancel</button>
      <button onclick={copyAnyway}>Copy email</button>
    {/snippet}
  </Confirm>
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
      {@render failedList(checks.failed)}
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
