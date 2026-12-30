<script lang="ts">
  // A list of models that can be installed, and installing one. The speech
  // models and the language models are the same kind of thing on screen,
  // so they are one list.
  //
  // No model ships with the app, so every copy fetches what it needs. The
  // list is a card of rows, one model each, one line each, read like a
  // table without its lines: the name, who made it, the memory it needs,
  // its size and what can be done with it, each in a column of its own.
  //
  // A download is work in hand like any other, so it wears what all work
  // wears: the button says Cancel while it runs, with the rule along its
  // foot for how far it has come. Its memory turns into
  // how far the download has come and its size into how long is left.
  //
  // An installed model can be removed again, to give its room back. It
  // asks first, because getting it back means fetching gigabytes again.
  import { clock, errorText, type Download, type ModelKind, type ModelRow } from "../lib/api";
  import { models as known } from "../lib/downloads.svelte";
  import { sentence } from "../lib/steps";
  import Count from "./Count.svelte";
  import { onePress } from "../lib/press";
  import Rule from "./Rule.svelte";
  import Confirm from "./Confirm.svelte";
  import Icon from "./Icon.svelte";

  let {
    models,
    // Which downloads belong to this list, the speech model's or the
    // language model's.
    kind,
    // How to start one.
    oninstall,
    // How to stop one.
    oncancel,
    // Called when a model was removed, so whoever asked can read again
    // what is installed.
    onchange,
    // How to remove one.
    onremove,
    // What removing a model means beyond the room it gives back, said in
    // the box that asks first.
    removeSays = "",
    // Rows only, for a card that already holds the list: the models on
    // this Mac, opened under the choice of which one the app runs.
    bare = false,
  }: {
    models: ModelRow[];
    kind: ModelKind;
    oninstall: (name: string) => Promise<void>;
    oncancel: () => Promise<void>;
    onchange: () => void;
    onremove?: (name: string) => Promise<void>;
    removeSays?: string;
    bare?: boolean;
  } = $props();

  // The model a download was just asked for, so the row says so before
  // the first news of it arrives. A click shows at once.
  let asked = $state("");
  let problem = $state("");

  // The download as the Go side last said it, see lib/downloads.svelte.ts.
  const download = $derived(known.of(kind));
  const running = $derived(download?.state === "running" ? download : undefined);
  $effect(() => {
    if (download) asked = "";
  });

  // Cancelling takes a moment to reach the download, so the button says so
  // at once. The part that arrived stays, and the next Download carries on
  // from it.
  let cancelling = $state(false);
  $effect(() => {
    if (!running) cancelling = false;
  });
  async function cancel() {
    cancelling = true;
    try {
      await oncancel();
    } catch (err) {
      problem = errorText(err);
    }
  }

  // What a running download says in place of the memory it needs: how
  // far it has come, the way the size is said. A step with no bytes to
  // count says what it is doing.
  function said(d: Download): string {
    const text = d.said ?? "";
    const far = /[\d.]+ [KMG]B of [\d.]+ [KMG]B/.exec(text);
    return far ? far[0] : sentence(text) || "Starting";
  }

  // And in place of its size, how long is left.
  const left = (d: Download) => (d.remaining > 0 ? `${clock(d.remaining)} left` : "");
  const share = (d: Download) => (d.fraction >= 0 ? d.fraction : -1);

  // The model the box is asking about.
  let removing = $state<ModelRow | null>(null);

  async function remove(model: ModelRow) {
    removing = null;
    problem = "";
    try {
      await onremove?.(model.name);
    } catch (err) {
      problem = errorText(err);
    }
    onchange();
  }

  async function install(name: string) {
    asked = name;
    problem = "";
    try {
      await oninstall(name);
    } catch (err) {
      asked = "";
      problem = errorText(err);
    }
  }
</script>

{#if problem}<p class="error selectable">{problem}</p>{/if}
<ul class={["models", { card: !bare, bare }]}>
  {#each models as model (model.name)}
    {const mine = $derived(running?.name === model.name ? running : undefined)}
    {const failed = $derived(!mine && download?.name === model.name && download.state === "failed")}
    <li class={["item", { helper: model.helper }]}>
      <!-- The tick is the one in use, as in the list of the choice, and
           stands in the column of the marks of the card's other rows. -->
      <span class="name">
        <span class="mark" role={model.inUse ? "img" : undefined} aria-label={model.inUse ? "In use" : undefined}>
          {#if model.inUse}<Icon name="check" />{/if}
        </span>
        <span class={model.helper ? "small muted title" : "head title"}>{model.title}</span>
      </span>
      <span class="facts">
        <span class="small muted cell">{model.maker}</span>
        {#if mine}
          {const far = $derived(said(mine))}
          <span class="small muted num cell"><Count text={far} /></span>
          <span class="small muted num size cell"><Count text={left(mine)} /></span>
        {:else}
          <span class={["small cell", { muted: !model.warn, warn: model.warn }]}>{model.memory}</span>
          <span class="small muted num size cell">{model.size}</span>
        {/if}
      </span>
      <span class="end">
        {#if !model.installed}
          {#if mine}
            <!-- Cancel stands where Download was, so the second click of
                 a double click on Download is no press, see lib/press.ts. -->
            <button
              class="act"
              disabled={cancelling}
              onclick={onePress(() => void cancel())}
            >
              {cancelling ? "Cancelling" : "Cancel"}
              <!-- A model on its way wears the rule of work in hand along
                   the foot of the button that can stop it. -->
              <Rule fraction={share(mine)} />
            </button>
          {:else}
            <button
              class="act"
              disabled={asked === model.name || !!running}
              onclick={() => install(model.name)}
            >
              {asked === model.name ? "Starting" : "Download"}
              <Rule on={asked === model.name} />
            </button>
          {/if}
        {:else if onremove}
          <!-- Quiet until it is reached, then the colour of what it does,
               the way every trash can is. -->
          <button
            class="quiet danger bin"
            aria-label="Remove {model.label}"
            aria-haspopup="dialog"
            disabled={!!running}
            onclick={() => (removing = model)}
          >
            <Icon name="trash" />
          </button>
        {/if}
      </span>
      {#if failed}
        <span class="small error selectable whole">{download?.error}</span>
      {/if}
    </li>
  {/each}
</ul>

{#if removing}
  {const gone = $derived(removing)}
  <Confirm title="Remove {gone.label}?" oncancel={() => (removing = null)}>
    <p>
      It leaves this machine and gives back {gone.room}. Using it again means fetching it
      again.{removeSays ? ` ${removeSays}` : ""}
    </p>
    {#snippet actions()}
      <button onclick={() => (removing = null)}>Cancel</button>
      <button class="danger" onclick={() => remove(gone)}>Remove</button>
    {/snippet}
  </Confirm>
{/if}

<style>
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  /* Rows in a card that is already there: the line above the first one
     parts it from the row before, as between any two rows of a card. */
  ul.bare > li:first-child {
    border-top: var(--line-w) solid var(--line);
  }

  /* Every row lays its cells on the same columns, so the maker, the
     memory and the size of each stand under those of the row above, a
     table without its lines. The name takes what the other columns
     leave. */
  ul.models {
    /* Each column is as wide as what it holds in any list of models, a
       maker, the memory a model needs, a size and the Download button,
       and no wider for what one list holds. Two lists one above the
       other, the speech model and the language model, then line up as one
       table, to the pixel: a column as wide as its widest word was a
       fraction of a pixel wider in one list than in the other. */
    --maker-w: 64px;
    --memory-w: 168px;
    --size-w: 88px;
    --end-w: 98px;
    container: models / inline-size;
  }

  ul.models > li {
    display: grid;
    grid-template-columns:
      minmax(0, 1fr) var(--maker-w) var(--memory-w)
      var(--size-w) var(--end-w);
    column-gap: 24px;
    align-items: center;
  }

  /* Every cell of a row is one line, so every row is as high as the
     next. A word too long for its column is cut short rather than taking
     a second line. */
  .name {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }

  .title,
  .cell {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .size {
    text-align: right;
  }

  /* The helper is a part of the model over it, so no line parts the two
     and they stand closer than two models do. */
  ul.models > li.helper {
    border-top: none;
    min-height: 0;
    padding-top: 0;
  }

  /* Who made it, the memory and the size, each in a column of the list. */
  .facts {
    display: contents;
  }

  /* With no room for five columns the facts stand under the name, so no
     name is ever cut short. */
  @container models (width < 680px) {
    ul.models > li {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 2px 12px;
    }

    .title {
      white-space: normal;
    }

    .facts {
      display: flex;
      flex-wrap: wrap;
      grid-column: 1;
      column-gap: 12px;
      /* Where the name starts, past the column of the mark. */
      padding-left: 36px;
    }

    .cell:empty {
      display: none;
    }

    .end {
      grid-area: 1 / 2 / span 2;
    }
  }

  /* What a model needs, when this machine has little more than that. */
  .warn {
    color: var(--warn);
  }

  /* The last column holds a button or nothing, and is as wide as the
     widest of its buttons, so the sizes before it line up. */
  .end {
    display: flex;
    justify-content: flex-end;
  }

  /* Why a download failed, on a line of its own under the row. */
  .whole {
    grid-column: 1 / -1;
  }

  .act {
    flex: none;
  }
</style>
