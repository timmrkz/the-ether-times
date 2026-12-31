<script lang="ts">
  // Publish, first in the head of the preview of the email and nowhere
  // else, as Tim asked on 15 December 2026, so the brief is sent from
  // where it is read. When the last test went is said beside it, in the
  // head, see BriefPreview.svelte. It sends the brief through Ghost to
  // every subscriber, and onto Ghost's page of past briefs.
  //
  // A press does it, and can be taken back for five seconds, as Gmail does
  // with an email and as Tim asked on 29 December 2026 in place of a box
  // that asked first: the button says Undo meanwhile, its time running down
  // along its foot, and Cmd+Z takes it back too. Nothing is sent before that
  // time is over, not to a social network either. Then it says Sending, its
  // rule running until the email and every post are out and it filled to its
  // end, and then Sent. The
  // countdown is kept in lib/preview.svelte.ts. What the box warned of is
  // said nowhere here, as Tim asked on 30 December 2026.
  // A brief on its way is never offered again, see internal/publish, which
  // sends nothing twice.
  //
  // It is one split button, which Tim asked for on 11 December 2026: its
  // icon half turns it over between Send a test and Publish, see
  // Split.svelte, and which it shows is kept between runs, see
  // lib/preview.svelte.ts. A test goes by email, so with Ghost off there is
  // nothing to turn over to and no icon half, and none on a brief that
  // cannot go out any more or whose thread stopped. Send a test sends the
  // email to his own address in Ghost only, at once and as often as he likes,
  // exactly the email Publish would send, a sent brief as it went. The rule
  // of its work runs along the foot of both halves, since stopping at the
  // second read as broken, Tim found on 12 December 2026. Both halves are plain
  // buttons, as Preview is, in every state: the white of a highlighted button in
  // the dark theme stood on one half and not the other, and came and went
  // as stories came into the brief during a collection, found by Tim on
  // 14 December 2026. A half that cannot be pressed says so by its words.
  //
  // It sends to every place switched on under Publish to in Settings, as
  // Tim chose on 18 December 2026: Ghost by its API, and Substack, which
  // lets no app post, by the copy buttons on the subject and the email,
  // see BriefPreview.svelte. With Ghost off it is Mark sent, done once the
  // brief went out on Substack. With neither on, it posts the brief on
  // the social networks alone, now, as Tim chose on 19 December 2026.
  import Split from "./Split.svelte";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import { cashtagsHold, out, publishWords, socialWords } from "../lib/brief";
  import { works } from "../lib/collecting";
  import { collecting } from "../lib/collecting.svelte";
  import { onePress } from "../lib/press";
  import { toasts } from "../lib/toast.svelte";
  import { preview, undoLasts } from "../lib/preview.svelte";
  import { today } from "../lib/today.svelte";
  import { shows } from "../lib/shows";

  const t = $derived(today.now);
  const step = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.step : (t?.step ?? ""));
  const link = $derived(preview.now?.brief === t?.brief && preview.now ? preview.now.link : (t?.link ?? ""));
  const gone = $derived(out(step, link));
  // The press waiting out its countdown, on the brief it was made on.
  const held = $derived(preview.held && preview.held.brief === t?.brief ? preview.held : null);
  const places = $derived(preview.now?.places ?? { ghost: true, substack: false, x: false, farcaster: false });
  // With Ghost off and Substack on, Publish marks the brief sent, even an
  // earlier one whose day went by after its email was copied.
  const markOnly = $derived(!places.ghost && places.substack);
  // With no email place switched on, Publish posts the brief on the
  // social networks alone, now, as Tim chose on 19 December 2026: each
  // place switched on gets it by its own rules, email or not.
  const noPlace = $derived(!places.ghost && !places.substack && !socialWords(places));
  // A story with more cashtags than X takes keeps the brief from going
  // out, as Tim asked on 21 December 2026: the preview shows them in red.
  const tagsHold = $derived(preview.now?.brief === t?.brief && cashtagsHold(preview.now));
  // While the app works on the brief it may still change, so Publish
  // cannot be pressed, as Tim asked on 25 December 2026. Go refuses it
  // too. Send a test can, and so can the mark of an earlier brief, which
  // no work changes.
  const working = $derived(works(collecting.now, today.redrafting.length + today.researching.length));
  const earlierCopied = $derived(!!t?.earlier && markOnly && step === "email copied");
  // The brief's thread on X once the email went out, while a post of it
  // is not out, so Publish offers Post the rest in its place, and says
  // Posting with its rule filling post by post, as the mockup "When X
  // stops" draws it.
  const thread = $derived(gone ? preview.thread : null);
  // A thread none of whose posts is out yet can be taken back as Publish
  // can. One that stopped on the way posts what is left at once, since it
  // was let go before.
  function postAgain() {
    if (!thread || thread.posting) return;
    const begun = (preview.now?.threads ?? []).every((t) => t.posts.some((p) => p.posted));
    if (begun) void preview.postAgain();
    else preview.press("post");
  }

  function publish() {
    if (!canPublish) return;
    // Marked sent before the email was copied, there is nothing yet that
    // went out.
    if (markOnly && step !== "email copied") {
      toasts.say("today", "Copy the email first, with the pointer on it in the preview, and send it on Substack. Then Publish marks the brief sent.");
      return;
    }
    preview.press(markOnly ? "mark" : "publish");
  }

  const testing = $derived(preview.to === "test" && places.ghost && !held);
  const aims = [
    { value: "test", label: "Send a test", icon: "test" },
    { value: "all", label: "Publish", icon: "publish" },
  ];
  // An earlier brief that never went out, chosen by the arrows or the
  // calendar: only the newest is published or tested.
  const missed = $derived(!!t?.earlier && !gone && !earlierCopied);
  // What the button may be turned over to. A thread that stopped, or was
  // never posted, is one button until it is out, so it is never hidden
  // behind Send a test, and Posting stands where Post the rest was pressed.
  const sides = $derived(!places.ghost || missed || thread ? [] : aims);
  const canPublish = $derived(!!t?.brief && !preview.going && !gone && !noPlace && !held && !tagsHold && (earlierCopied || (!working && (t?.in_brief.length ?? 0) > 0)));
  // What the word half says of the brief, for the log too.
  const word = $derived(
    held ? "Undo" : preview.marking ? "Marking" : publishWords(step, link, preview.going, !!preview.now?.stopped && preview.now.brief === t?.brief),
  );
  // Which button it is, and what it says. It keeps both once all is out,
  // until its rule has ended, see lib/buttonwork.svelte.ts.
  const kind = $derived(missed ? "missed" : thread && !held ? "thread" : testing ? "test" : "publish");
  const says = $derived(
    { missed: "Not sent", thread: thread?.posting ? "Posting" : "Post the rest", test: preview.testing ? "Sending a test" : "Send a test", publish: word }[kind],
  );
  const work = new ButtonWork(() => ({
    busy: thread ? thread.posting : testing ? preview.testing : preview.going,
    fraction: thread ? thread.posted / thread.total : testing ? -1 : preview.share,
    cut: !!thread || step !== "sent" || !!preview.now?.stopped,
    of: t?.brief,
    face: { kind, says, sides },
  }));
  const face = $derived(work.face);
  // sending says the brief is still on its way for whoever reads the
  // button, so its time does not stand beside Sending yet, see
  // BriefPreview.svelte. Post the rest came after the brief went out.
  export function sending(): boolean {
    return work.finishing && face.kind === "publish";
  }
  $effect(() => shows("Publish", `turned to ${testing ? "Send a test" : "Publish"}`));
  $effect(() => shows("Publish's word", face.says));
</script>

<Split
  options={face.sides}
  value={preview.to}
  onpick={(v) => preview.aim(v === "all" ? "all" : "test")}
  disabled={!t?.brief || !!held || preview.publishing || preview.marking || preview.testing || work.finishing}
  drain={held ? undoLasts : 0}
  spent={held ? (Date.now() - held.at) / 1000 : 0}
  rule={work.rule}
>
  {#if face.kind === "missed"}
    <button data-log="Not sent" disabled>{face.says}</button>
  {:else if face.kind === "thread"}
    <!-- What is left of the brief's thread on X, posted where it
         stopped, or a thread never posted. -->
    <button data-log="Post the rest" disabled={thread?.posting || work.finishing} onclick={onePress(postAgain)}>{face.says}</button>
  {:else if face.kind === "test"}
    <button data-log="Send a test" disabled={preview.testing || work.finishing || !t?.brief} onclick={() => preview.test()}>{face.says}</button>
  {:else}
    <!-- Sent, the brief stays on Today, read only, and Publish gives way
         to how it went out, as Tim picked on 11 December 2026, see
         review.Today's Went. Its time is in the head of the preview, as
         Tim asked on 12 December 2026: on the button it squeezed the
         search. One button from Publish to Sent, so the keyboard on it
         stays for Undo. -->
    <button data-log={held ? "Undo Publish" : "Publish"} disabled={!held && (!canPublish || work.finishing)} onclick={onePress(held ? () => preview.undo() : publish)}>{face.says}</button>
  {/if}
</Split>
