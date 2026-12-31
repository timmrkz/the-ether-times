<script lang="ts">
  // Which build of the app this is, and what is happening about the next
  // one, in one card: the build and the channel it follows on top, and
  // under it one line that says where things stand, with the one thing to
  // do about it at its end. A newer build downloads by itself, so that
  // thing is Relaunch once it is here, and Check the rest of the time a
  // channel is followed. A build made on the Mac follows nothing until a
  // channel is chosen, and with nothing to look for there is no Check.
  // Relaunch is Chrome's word for it: a newer version downloads by itself,
  // the mark on Updates says it is here, and one click relaunches into it.
  // Reached from Updates at the foot of the sidebar and from Check for
  // Updates in the app menu. See docs/UPDATES.md.
  import { onDestroy, onMount } from "svelte";
  import { api, errorText } from "../lib/api";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import Failed from "../components/Failed.svelte";
  import Icon from "../components/Icon.svelte";
  import Info from "../components/Info.svelte";
  import Pick from "../components/Pick.svelte";
  import Split from "../components/Split.svelte";
  import { buildShare, channelName, conflicted as conflictedIn, ended as endedIn, following as followingIn, standing as standingOf, updates, updatesDot } from "../lib/updates.svelte";

  // What is on screen, which the sidebar's dot on Updates is read from
  // too, so the two say the same, see lib/updates.svelte.ts.
  const update = $derived(updates.shown);
  let restarting = $state(false);
  let problem = $state("");
  // Now, a few times a minute, so "just now" becomes a time by itself.
  let now = $state(Date.now());

  // A click shows at once. The Go side's own word that it is looking
  // follows a moment later and changes nothing.
  async function check() {
    if (!update) return;
    problem = "";
    updates.heard({ ...update, notIn: "", phase: "checking" });
    try {
      await api.checkForUpdates();
    } catch (e) {
      problem = errorText(e);
    }
  }

  // A pick shows at once too: the channel in the list and looking under
  // it, before the Go side has said a word. Should it say no, what it
  // says is true is asked for again.
  async function follow(channel: string) {
    if (!update) return;
    problem = "";
    updates.heard({ ...update, picked: channel, gone: "", ended: "", building: "", failed: "", notIn: "", next: "", phase: "checking" });
    try {
      await api.followChannel(channel);
    } catch (e) {
      problem = errorText(e);
      updates.ask();
    }
  }

  // What the system said copies with one click, so it can go into a
  // report or a message. The button says it copied in the same frame as
  // the click, and goes back a moment later, the way the key ID in the
  // settings does.
  let copied = $state(false);
  let copyRefused = $state("");
  let copiedTimer: ReturnType<typeof setTimeout> | undefined;
  onDestroy(() => clearTimeout(copiedTimer));
  async function copyDetail(text: string) {
    copied = true;
    copyRefused = "";
    clearTimeout(copiedTimer);
    copiedTimer = setTimeout(() => (copied = false), 1500);
    try {
      await api.copy(text);
    } catch (e) {
      copied = false;
      copyRefused = errorText(e);
    }
  }

  // The icon beside Check says how a newer build comes and turns it over:
  // downloaded from GitHub, or built here from the channel's newest
  // commit, as Tim asked on 17 December 2026, see Split.svelte.
  // Everything else works the same. The pick shows at once and looks in
  // the new way. It takes a click while a build is looked for, downloaded
  // or built too, which ends that work, so a slow one is never waited
  // out.
  const modes = [
    { value: "github", label: "Update from GitHub", icon: "update-github" },
    { value: "build", label: "Build on this Mac", icon: "update-here" },
  ];
  async function pickMode(value: string) {
    if (!update) return;
    const mode = value === "build" ? "build" : "";
    if (mode === update.mode) return;
    problem = "";
    updates.heard({ ...update, mode, phase: "checking", step: "" });
    try {
      await api.setUpdateMode(mode);
    } catch (e) {
      problem = errorText(e);
      updates.ask();
    }
  }

  async function install() {
    problem = "";
    restarting = true;
    try {
      await api.restartToUpdate();
    } catch (e) {
      restarting = false;
      problem = errorText(e);
    }
  }

  const following = $derived(followingIn(update));
  const followingName = $derived(following ? channelName(following) : "");
  const conflicted = $derived(conflictedIn(update));
  const ended = $derived(endedIn(update));
  const channelOptions = $derived.by(() => {
    // A pull request that no longer merges into main says so in its name,
    // the way a merged or closed one does. Its build is of the branch as it is, so
    // it is still there to try. One with no build published yet says so
    // too, and can be followed, so its first build comes in by itself.
    const listed = (update?.channels ?? []).map((c) => ({
      value: c.id,
      label: c.noBuild
        ? `${channelName(c.id)}, no build yet`
        : c.conflict
        ? `${channelName(c.id)}, conflicts`
        : channelName(c.id),
    }));
    // A pull request that was followed and has since gone stays in the
    // list for as long as it is followed, so the trigger never names
    // nothing and says what became of it: merged, closed or not open, only
    // when the channels that were read say it has gone. The Go side sets
    // gone from them alone. With none read yet, because the check did not
    // get through, the channel is missing from an empty list, and an open
    // pull request was called closed.
    const kept = following;
    if (kept && !listed.some((o) => o.value === kept)) {
      const label = update?.gone === kept ? `${channelName(kept)}, ${ended.word}` : channelName(kept);
      listed.push({ value: kept, label });
    }
    // Nothing is not in the list. A build made on the Mac follows nothing
    // until a channel is picked, which is a state and not a choice, so the
    // trigger says Choose a channel, and once one is picked another channel
    // is what follows it.
    return listed;
  });

  // Work running or waiting to, which Relaunch waits for.
  // The work Relaunch would wait for. Nothing the app runs yet holds it:
  // a model download carries on from where it stopped, see idle in
  // main.go. Collect will, in batch 1.
  const working = "";

  const short = (commit: string) => commit.slice(0, 7);

  // What the system said when a check did not get through.
  const detail = $derived(update?.phase === "failed" ? update.detail : "");

  const looking = $derived(update?.phase === "checking");
  const downloading = $derived(update?.phase === "downloading");
  const building = $derived(update?.phase === "building");
  // The pick is there only on a Mac that has what a build needs, and
  // only for a build that updates itself from a channel.
  const ways = $derived(update?.canBuild && !update.off && following ? modes : []);

  // Work the page started is the rule along the foot of its button,
  // waiting while Check looks or Relaunch restarts, filling while a build
  // downloads, as Tim asked. While GitHub builds a newer commit it fills
  // too, as far as that build is, under a Check that can still be pressed.
  const atGitHub = $derived(buildShare(update));
  const share = $derived(downloading && update && update.total > 0 ? update.written / update.total : atGitHub);
  // The button that says what to do next, Relaunch once a build is ready,
  // which stands there once the rule has ended, see lib/buttonwork.svelte.ts.
  const ready = $derived(update?.phase === "ready");
  const work = new ButtonWork(() => ({
    busy: restarting || looking || downloading || building || atGitHub >= 0,
    fraction: ready ? -1 : share,
    cut: !ready,
    face: {
      update,
      ready,
      says: ready
        ? restarting
          ? "Relaunching"
          : "Relaunch"
        : building
          ? "Building"
          : downloading
            ? "Downloading"
            : looking
              ? "Checking"
              : update?.phase === "failed"
                ? "Retry"
                : "Check",
    },
  }));
  const face = $derived(work.face);

  // Where things stand, in the words of the line under the build, with
  // the mark the sidebar's dot is made from. It goes with the button, so the
  // build is never ready beside Downloading.
  const standing = $derived(standingOf(face.update, { working, now }));
  // The dot before that line, the one Updates wears in the sidebar.
  const dot = $derived(updatesDot(face.update));

  onMount(() => {
    // The app listens from its start, see App.svelte. Opening the page
    // asks again, so what it shows is never older than the opening.
    updates.ask();
    const tick = setInterval(() => (now = Date.now()), 15_000);
    return () => clearInterval(tick);
  });
</script>

<section class="scroll">
  {#if problem}<p class="error selectable">{problem}</p>{/if}

  {#if update}
    <div class="card asks">
      <!-- The build, and where the next one comes from. Its version
           starts at the card's edge, with no mark before it: the arrow
           of the sidebar stood there, meant nothing in this place, and
           Tim asked what it was. A row with nothing to mark has no mark,
           as the first row of the logs in the settings. -->
      <div class="item build">
        <div class="words">
          <span class="version num selectable">{update.version}</span>
          <span class="muted small num">
            {#if update.commit}Commit <button
                class="link num"
                style="--custom-contextmenu: commit"
                onclick={() => api.openCommit().catch((e) => (problem = errorText(e)))}>{short(update.commit)}</button
              >{#if update.here}, built on this Mac{/if}{:else}Built on this Mac{/if}
          </span>
        </div>
        <span class="grow"></span>
        <!-- A word in front of the list, Follows, said nothing the list
             does not say. How updates work is behind the mark beside it,
             which shows while the pointer is on the card. It is not in the
             card's corner, as a mark usually is, because the list is: a
             mark there sat on the list's edge. And a title on the list
             alone was not seen, since macOS shows one only after the
             pointer has rested a second. -->
        {#if !update.off}
          <span class="ask">
            <Info label="How updates work" side="right">
              The list says where this app updates from: main, or one pull request. Every push to
              it makes a new build. The app looks when it starts, when you choose a channel and every
              minute, every twenty seconds while a newer commit is being built, and downloads the
              newest build by itself. How long GitHub still needs for a build is a guess from the last ones. <b>Relaunch</b> restarts the app into it, and if you quit instead,
              it goes in on the way out. A build made on this Mac follows nothing until you choose a
              channel. The commit under the version opens on GitHub. The icon beside <b>Check</b>, on a
              Mac with Xcode's tools, Go and Node, says how a newer build comes, and a click turns it over: the arrow down
              downloads GitHub's build, the laptop builds the newest commit here instead, without
              waiting for GitHub's build.
            </Info>
          </span>
          <Pick
            value={following}
            options={channelOptions}
            onpick={follow}
            id="channel"
            label="Channel"
            placeholder="Choose a channel"
            align="right"
            fit
            tone={update.phase === "gone" ? ended.tone : conflicted ? "warn" : undefined}
            disabled={channelOptions.length === 0}
          />
        {/if}
      </div>

      <!-- Where things stand, and the one thing to do about it. -->
      {#snippet act()}
        {#if update.phase === "ready" || (!update.off && following)}
          <Split
            options={ways}
            value={update.mode === "build" ? "build" : "github"}
            onpick={pickMode}
            disabled={restarting || work.finishing}
            rule={work.rule}
          >
            {#if face.ready}
              <button class={{ primary: ways.length === 0 }} onclick={install} disabled={restarting || !!working || work.finishing}
                >{face.says}</button
              >
            {:else}
              <button onclick={check} disabled={looking || downloading || building || work.finishing}>{face.says}</button>
            {/if}
          </Split>
        {/if}
      {/snippet}
      <div class={["item", { told: !!detail }]}>
        <!-- Work running pulses, the same dot as Updates in the sidebar,
             read from the same updatesDot, so the page never looks idle
             while the sidebar says work runs. Tim saw a newer commit being
             built pulse in the sidebar and stand still in grey here. A
             build waiting to be picked up is the dot in the accent.
             Something that needs a look is the triangle, the way the
             settings mark a missing key, in the colour of a warning or of
             a failure. Work on a pull request in conflict keeps its dot,
             in the colour of a warning. -->
        <span class="mark {standing.mark}" aria-hidden="true">
          {#if standing.mark === "ok"}
            <Icon name="check" />
          {:else if standing.mark === "warn" || standing.mark === "err"}
            <Icon name="warn" />
          {:else}
            <span class="dot {dot}"></span>
          {/if}
        </span>
        <div class="words">
          <span class={["head", { warned: standing.warned }]}>{standing.head}</span>
          <span class="muted small selectable"
            >{standing.more}</span
          >
          {#if standing.note}
            <span class="small note"><Icon name="warn" size={12} />{standing.note}</span>
          {/if}
        </div>
        {#if detail}
          <!-- What the system said, apart from the words above it, on one
               line that scrolls sideways, so a long address never wraps
               the row into a wall of text, and Retry on the same row
               as it, the way a field and its button sit in the settings.
               Tim saw it as the reason itself, over three lines, and then
               the field under the words with Retry beside them both,
               lined up with neither. -->
          <div class="said">
            <div class="detail">
              <code class="selectable">{detail}</code>
              <button
                class={["quiet copy", { copied }]}
                aria-label={copied ? "Copied" : "Copy what the system said"}
                onclick={() => copyDetail(detail)}><Icon name={copied ? "check" : "copy"} size={14} /></button
              >
            </div>
            {@render act()}
          </div>
          {#if copyRefused}<span class="small error refused">{copyRefused}</span>{/if}
        {:else}
          {@render act()}
        {/if}
      </div>
    </div>
  {:else if updates.problem}
    <Failed head="Could not read the updates" why={updates.problem} again={() => updates.ask()} report="The updates could not be read" />
  {/if}
</section>

<style>
  /* The same page as the settings, kept to a width that reads, in the
     middle of the app. */
  section {
    padding: var(--gap) var(--edge) var(--edge);
    display: flex;
    flex-direction: column;
    gap: var(--gap);
    flex: 1;
    min-height: 0;
    width: 100%;
    max-width: 880px;
    margin: 0 auto;
  }

  /* The build is the head of the page, so its version is set larger. The
     card, its rows and the mark before the words are app.css's .card, the
     same as the settings. */
  .version {
    font-size: var(--size-l);
    font-weight: 600;
  }

  .grow {
    flex: 1;
  }



  /* The version keeps its width, and where the channel list beside it
     would have to shrink, the list goes to a row of its own under it, at
     the right. The info mark stays at the end of the version's row, the
     card's top right corner. */
  .item.build {
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .build .words {
    flex: 1 0 auto;
  }

  /* GitHub not answering, as Tim picked on 20 December 2026: Up to date
     turns into it, its head in the colour of a warning, and any other
     state says it in a short note under the row's words. */
  .head.warned {
    color: var(--warn);
  }

  .note {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--warn);
  }

  /* A row that says what the system said wraps: the mark and the words
     on its first line, as in every other row, and under them the field
     and Retry on a line of their own, starting where the words start,
     past the mark's 24 px and the row's 12 px gap, both from .card in
     app.css, which the walk holds them to. */
  .item.told {
    flex-wrap: wrap;
    row-gap: var(--gap);
  }

  .told > .said,
  .told > .refused {
    flex-basis: calc(100% - 24px - 12px);
    margin-left: calc(24px + 12px);
  }

  .said {
    display: flex;
    align-items: center;
    gap: var(--gap);
    min-width: 0;
  }

  /* What the system said: a field at the height of every control, its
     words at one width the way code is, on one line that scrolls, and
     the button that copies them at its end. */
  .detail {
    display: flex;
    align-items: center;
    flex: 1;
    height: var(--control-h);
    border: 1px solid var(--line);
    border-radius: var(--radius-s);
    background: var(--ink-2);
    box-sizing: border-box;
    min-width: 0;
  }

  .detail code {
    flex: 1;
    min-width: 0;
    overflow-x: auto;
    white-space: pre;
    padding: 0 var(--control-pad);
    font-family: ui-monospace, "SF Mono", Menlo, monospace;
    font-size: var(--size-s);
    line-height: calc(var(--control-h) - 2px);
    color: var(--muted);
    /* No scroll bar: with macOS set to show them always, or a mouse
       plugged in, WebKit draws one about 15 px high inside the line and
       pushes the words up. It scrolls with the trackpad, the wheel with
       Shift and a drag across it, and Copy takes the whole of it. */
    scrollbar-width: none;
  }

  .detail code::-webkit-scrollbar {
    display: none;
  }

  /* Square, the way the trash can is, inside the field's own line. */
  .detail .copy {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: calc(var(--control-h) - 2px);
    height: calc(var(--control-h) - 2px);
    padding: 0;
    color: var(--muted);
  }

  .detail .copy.copied {
    color: var(--ok);
  }

</style>
