<script lang="ts">
  // The card of one kind of model in the settings, the language model's
  // and the speech model's: the choice, with the mark before it and the
  // one line under it, Download beside it when the one chosen is not here,
  // Cancel with the rule filling along its foot while it comes, and under it,
  // folded, the models of this kind on this Mac with the room they take
  // and the tick on the one in use, which is the tick of the choice too,
  // the way a pop-up in the Mac's own settings changes the rows beneath
  // it. Ported from the video app as it is, where the two were found drawn
  // two ways and made one card used twice, never two copies. What only
  // one kind has, llama-server, is a row the caller hands in.
  //
  // Left out of the port: the shake of a card a running job holds, since
  // nothing here holds a model while it works yet.
  import type { Snippet } from "svelte";
  import type { ModelKind, ModelRow } from "../lib/api";
  import type { Install } from "../lib/install.svelte";
  import type { Line, ModelOption } from "../lib/standing";
  import { ButtonWork } from "../lib/buttonwork.svelte";
  import { onePress } from "../lib/press";
  import Rule from "./Rule.svelte";
  import Icon from "./Icon.svelte";
  import ModelList from "./ModelList.svelte";
  import Pick from "./Pick.svelte";
  import Choices from "./Choices.svelte";
  import Marked from "./Marked.svelte";

  let {
    // What the choice is, Judge and write with or Dictate with.
    head,
    // The line under it, and how the choice stands, which the mark before
    // it and the frame round the list both show.
    line: told,
    install,
    // Download, where the one chosen is not here: what it does. Left out
    // while there is nothing to fetch.
    download = undefined,
    oncancel,
    pick,
    // The models of this kind on this Mac, folded, and the room they take
    // together. No fold without them.
    rows,
    room,
    list,
    children = undefined,
  }: {
    head: string;
    line: Line;
    install: Install;
    download?: { onclick: () => void };
    oncancel: () => void;
    pick: {
      value: string;
      options: ModelOption[];
      onpick?: (value: string) => void;
      label: string;
      // What the list says while nothing in it is chosen.
      placeholder?: string;
    };
    rows: ModelRow[];
    room: string;
    list: {
      kind: ModelKind;
      oninstall: (name: string) => Promise<void>;
      oncancel: () => Promise<void>;
      onchange: () => void;
      onremove: (name: string) => Promise<void>;
      removeSays?: string;
    };
    children?: Snippet;
  } = $props();

  // The models on this Mac are only about the room they take, so they
  // stay folded until somebody wants some of it back.
  let open = $state(false);

  // Cancel, and what the card says beside it, stay until its rule has ended,
  // see lib/buttonwork.svelte.ts. A download that came whole is no longer
  // told of, and one that stopped or failed is.
  const work = new ButtonWork(() => ({
    busy: !!install.running || install.starting,
    fraction: install.running ? install.fraction : -1,
    cut: !!install.download || !!install.failed,
    face: { line: told, running: !!install.running, says: install.running ? (install.cancelling ? "Cancelling" : "Cancel") : install.starting ? "Starting" : "Download" },
  }));
  const face = $derived(work.face);
  const line = $derived(face.line);

  const plural = (n: number) => `${n.toLocaleString("en")} ${n === 1 ? "model" : "models"}`;
</script>

<div class="card">
  <div class="item">
    <span class="mark {line.state}" aria-hidden="true">
      {#if line.state === "busy"}
        <span class="dot off"></span>
      {:else if line.state === "ok"}
        <Icon name="check" />
      {:else if line.state}<Icon name="warn" />
      {/if}
    </span>
    <div class="words">
      <span class="head"><Marked text={head} /></span>
      <span
        class={["small line", { whole: line.whole, muted: !line.tone, warn: line.tone === "warn", error: line.tone === "err" }]}><Marked text={line.text} kind="line" /></span
      >
      <Choices choices={pick.options.map((o) => o.label)} chosen={pick.options.find((o) => o.value === pick.value)?.label} />
    </div>
    {#if face.running}
      <!-- Cancel stands where Download was, so the second click of a
           double click on Download lands on it and is no press, see
           lib/press.ts. -->
      <button
        class="act"
        disabled={install.cancelling || work.finishing}
        onclick={onePress(() => oncancel())}
      >
        {face.says}
        <!-- The download is the rule along the foot of the one control
             that can do something about it, filling as it comes in. -->
        <Rule {...work.rule} />
      </button>
    {:else if download}
      <button class="act" disabled={install.starting || work.finishing} onclick={download.onclick}
        >{face.says}<Rule {...work.rule} /></button
      >
    {/if}
    <Pick
      value={pick.value}
      options={pick.options}
      onpick={pick.onpick}
      label={pick.label}
      placeholder={pick.placeholder}
      align="right"
      tone={line.state === "warn" || line.state === "err" ? line.state : undefined}
      disabled={!!install.running || install.starting}
    />
  </div>
  {@render children?.()}
  {#if rows.length > 0}
    <button class="item disclose-row" aria-expanded={open} onclick={() => (open = !open)}>
      <span class="mark" aria-hidden="true"><Icon name="folder" /></span>
      <span class="words">
        <span class="head">Downloaded models</span>
        <span class="small muted">{plural(rows.filter((r) => !r.helper).length)} on this Mac, {room}.</span>
      </span>
      <span class={["chevron", { open }]}><Icon name="chevron" size={14} /></span>
    </button>
    {#if open}
      <ModelList
        bare
        models={rows}
        kind={list.kind}
        oninstall={list.oninstall}
        oncancel={list.oncancel}
        onchange={list.onchange}
        onremove={list.onremove}
        removeSays={list.removeSays}
      />
    {/if}
  {/if}
</div>

<style>
  .act {
    flex: none;
  }

  /* A line under a name is one line. It is cut short rather than
     wrapped, because a line that wraps when a
     button arrives beside it moves the card. */
  .line {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* Why a download failed is read whole, so it wraps. It comes once the
     work is over, when no button arrives beside it. */
  .line.whole {
    white-space: normal;
  }

  .warn {
    color: var(--warn);
  }

  /* The list is as wide as the longest name in it, and hangs from the
     card's right edge. */
  .card :global(button.pick) {
    width: max-content;
    flex: none;
  }

  /* A row that opens what is under it: the whole row is the button, and
     the chevron at its end turns, the way a row in the Mac's own settings
     leads on. */
  .disclose-row {
    width: 100%;
    height: auto;
    border: none;
    border-radius: 0;
    background: transparent;
    text-align: left;
    white-space: normal;
  }

  .disclose-row:hover:not(:disabled) {
    background: var(--ink-2);
  }

  .chevron {
    display: flex;
    color: var(--muted);
    transition: transform 0.12s ease;
  }

  .chevron.open {
    transform: rotate(90deg);
  }

  @media (prefers-reduced-motion: reduce) {
    .chevron {
      transition: none;
    }
  }
</style>
