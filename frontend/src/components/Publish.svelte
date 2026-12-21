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
  //
  // It sends to every place switched on under Publish to in Settings, as
  // Tim chose on 18 December 2026: Kit by its API, and Substack, which
  // lets no app post, by the copy buttons on the subject and the email,
  // see BriefPreview.svelte. With Kit off it is Mark sent, done once the
  // brief went out on Substack. With neither on, it posts the brief on
  // the social networks alone, now, as Tim chose on 19 December 2026. Its box says only where the brief goes
  // and what needs Tim, which he found too noisy before, the same day.
  import Pick from "./Pick.svelte";
  import Confirm from "./Confirm.svelte";
  import Rule from "./Rule.svelte";
  import { api } from "../lib/api";
  import { cashtagsHold, failedStories, failing, later, out, placeWords, postWords, publishWords, sendWords, socialWords } from "../lib/brief";
  import { toasts } from "../lib/toast.svelte";
  import { preview } from "../lib/preview.svelte";
  import { today } from "../lib/today.svelte";
  import type { Preview } from "../lib/api";

  let asking = $state<Preview | null>(null);
  let reading = $state(false);
  // The account on X a thread is posted as, read as Post again asks
  // before a thread's first post, so its box names who posts it.
  let xAccount = $state("");

  const t = $derived(today.now);
  const step = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.step : (t?.step ?? ""));
  const link = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.link : (t?.link ?? ""));
  const gone = $derived(out(step, link));
  const busy = $derived(preview.publishing || preview.marking || reading);
  const places = $derived(preview.now?.places ?? { kit: true, substack: false, x: false, farcaster: false });
  // The social networks the brief is posted on once its email went out,
  // or alone with no email.
  const social = $derived(socialWords(places));
  // With Kit off and Substack on, Publish marks the brief sent, even an
  // earlier one whose day went by after its email was copied.
  const markOnly = $derived(!places.kit && places.substack);
  // With no email place switched on, Publish posts the brief on the
  // social networks alone, now, as Tim chose on 19 December 2026: each
  // place switched on gets it by its own rules, email or not.
  const noEmail = $derived(!places.kit && !places.substack);
  const socialOnly = $derived(noEmail && !!social);
  const noPlace = $derived(noEmail && !social);
  // A story with more cashtags than X takes keeps the brief from going
  // out, as Tim asked on 21 December 2026: the preview shows them in red.
  const held = $derived(preview.now?.brief === t?.brief && cashtagsHold(preview.now));
  const earlierCopied = $derived(!!t?.earlier && markOnly && step === "email copied");
  // The brief's thread on X once the email went out, while a post of it
  // is not out, so Publish offers Post again in its place, and says
  // Posting with its rule filling post by post, as the mockup "When X
  // stops" draws it.
  const thread = $derived(gone ? preview.thread : null);
  // A thread none of whose posts is out yet, a brief sent at a set time,
  // was never named in the box Publish asked in, so Post again asks
  // first, as everything that goes out in Tim's name does. Post again
  // posts every thread left, so the box names them all.
  let askingPost = $state(false);
  const left = $derived((preview.now?.threads ?? []).filter((t) => t.posts.some((p) => !p.posted)));
  async function postAgain() {
    if (!thread || thread.posting) return;
    if (left.every((t) => t.posts.some((p) => p.posted))) {
      void preview.postAgain();
      return;
    }
    const keys = await api.keys().catch(() => []);
    xAccount = keys.find((k) => k.kind === "x-posting" && k.saved)?.account ?? "";
    askingPost = true;
  }

  // The box shows the brief as it is now, its checks with it, so it is
  // read before the box opens.
  async function ask() {
    if (busy || gone || !t?.brief || noPlace || held) return;
    // Marked sent before the email was copied, there is nothing yet that
    // went out: said in a toast, since the box is for what can't be taken
    // back.
    if (markOnly && step !== "email copied") {
      toasts.say("today", "Copy the email first, with the pointer on it in the preview, and send it on Substack. Then Publish marks the brief sent.");
      return;
    }
    reading = true;
    const p = await preview.load();
    reading = false;
    if (p && !cashtagsHold(p)) asking = p;
  }

  // The brief the box showed is the one sent: one that changed since is
  // refused, see internal/publish. Sent now, it is dated today, which
  // has a version of its own.
  function send(at: string) {
    const version = (at === "" ? asking?.version_now : asking?.version) ?? "";
    asking = null;
    void preview.publish(at, version);
  }

  function mark() {
    asking = null;
    void preview.mark();
  }

  const now = () => new Date();
  const testing = $derived(preview.to === "test" && places.kit);
  const aims = [
    { value: "test", label: "Send a test", detail: "to the test tag" },
    { value: "all", label: "Publish", detail: "to everyone, asks first" },
  ];
  const checks = $derived(failing(asking));
</script>

{#if markOnly}
  {#if t?.earlier && !gone && !earlierCopied}
    <button disabled>Not sent</button>
  {:else if thread}
    <!-- What is left of the brief's thread on X, posted where it stopped,
         or the thread of a brief scheduled, never posted by itself. -->
    <button disabled={thread.posting} onclick={postAgain}
      >{thread.posting ? "Posting" : "Post again"}<Rule on={thread.posting} fraction={thread.posting ? thread.posted / thread.total : -1} /></button
    >
  {:else if gone && t?.brief}
    <button disabled>{publishWords(step, link, false)}</button>
  {:else}
    <button disabled={busy || held || !t?.brief || (!earlierCopied && (t?.in_brief.length ?? 0) === 0)} onclick={ask}
      >{preview.marking ? "Marking" : "Publish"}<Rule on={busy} /></button
    >
  {/if}
{:else}
  <span class="split">
    {#if t?.earlier && !gone}
      <!-- An earlier brief that never went out, chosen by the arrows or the calendar:
           only the newest is published or tested, so the button says so. -->
      <button disabled>Not sent</button>
    {:else if thread}
      <!-- What is left of the brief's thread on X, posted where it
           stopped, or the thread of a brief scheduled, never posted by
           itself. It stands whatever the arrow picked, so a stopped
           thread is never hidden behind Send a test. -->
      <button disabled={thread.posting} onclick={postAgain}>{thread.posting ? "Posting" : "Post again"}</button>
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
        disabled={busy || noPlace || held || !t?.brief || (t?.in_brief.length ?? 0) === 0}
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
      disabled={!t?.brief || (t?.earlier && !gone) || noEmail}
    />
    <Rule
      on={thread ? thread.posting : testing ? preview.testing : busy}
      fraction={thread?.posting ? thread.posted / thread.total : -1}
    />
  </span>
{/if}

{#if askingPost && thread}
  {@const words = postWords(left, xAccount)}
  <Confirm title={words.title} oncancel={() => (askingPost = false)}>
    <p>{words.text}</p>
    {#snippet actions()}
      <button onclick={() => (askingPost = false)}>Cancel</button>
      <button
        class="danger"
        onclick={() => {
          askingPost = false;
          void preview.postAgain();
        }}>Post</button
      >
    {/snippet}
  </Confirm>
{/if}

{#if asking}
  {@const at = asking.send_at}
  {@const scheduled = !markOnly && !socialOnly && later(at, now())}
  <Confirm title={markOnly ? "Sent on Substack?" : "Publish the brief?"} oncancel={() => (asking = null)}>
    <!-- Where it goes and that it cannot be taken back, and nothing more
         unless it needs Tim: a check that fails, or two places that both
         email. The subject, the stories and the reading time are in the
         preview behind the box. -->
    {#if markOnly}
      <!-- The app cannot send on Substack nor see the post go, so Tim
           says it went, which he found unclear worded as an order on 18
           December 2026. -->
      <p>
        The app can't send on Substack or see the post go out. Once you've sent it there, Mark sent closes the brief and links it to the
        post{social ? `, and posts it on ${social}` : ""}.
      </p>
    {:else}
      <p>To {placeWords(places)}. It can't be taken back.</p>
      {#if social && scheduled}
        <!-- Only Send now posts by itself, as Tim chose on 18 December
             2026: nothing runs on a timer. -->
        <p>Sent at a set time, {social} {places.x && places.farcaster ? "wait" : "waits"} for Post again.</p>
      {/if}
    {/if}
    {#if checks.failed.length > 0}
      <ul class="failed" data-private>
        {#each failedStories(checks.failed) as s, i (i)}
          <li>
            <span class="line"><span class="headline">{s.headline}</span><span class="wrong">&nbsp;· {s.wrong}</span></span>
          </li>
        {/each}
      </ul>
    {:else if checks.waiting.length > 0}
      <p>Some checks are still running.</p>
    {/if}
    {#if places.kit && places.substack}
      <p class="twice">Kit and Substack both email. A reader on both lists gets the brief twice.</p>
    {/if}
    {#snippet actions()}
      <button onclick={() => (asking = null)}>Cancel</button>
      {#if markOnly}
        <button class="danger" onclick={mark}>Mark sent</button>
      {:else}
        {#if scheduled}
          <button class="danger" onclick={() => send(at)}>Send {sendWords(at, now(), true)}</button>
        {/if}
        <button class="danger" onclick={() => send("")}>{socialOnly ? "Post now" : "Send now"}</button>
      {/if}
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
    color: var(--warn);
  }

  .twice {
    color: var(--warn);
  }

  /* A headline keeps 12em to be read, and where that and why it failed
     do not fit on one line, the why goes under it. A long headline in a
     wide box is cut at its end, as before. */
  .failed .line {
    display: flex;
    flex-wrap: wrap;
    overflow: hidden;
    white-space: nowrap;
  }

  .headline {
    flex: 1 1 12em;
    min-width: 0;
    max-width: max-content;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .wrong {
    flex: none;
  }
</style>
