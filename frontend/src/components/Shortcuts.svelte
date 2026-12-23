<script lang="ts">
  // The shortcuts in Settings, as Tim chose on the tiles board of the
  // mockup on 11 December 2026: every shortcut a tile of its own, three to
  // a row, under the area of the app it works in, and the keys every Mac
  // uses the same way beside them, which never change. A click on a key
  // waits for the new one, and what became of it is said under the area,
  // until the next change. A key another act had leaves that act with
  // none, its tile in the colour of a warning, so nothing is taken
  // without being seen. The arrow beside a key gives back the one it came
  // with, which is how every change is undone, as Tim asked: no Restore
  // defaults. Pick a draft, the number keys, is a tile that never
  // changes, under the Details page. The head of the group is Settings', as every group's is.
  import { errorText } from "../lib/api";
  import { keymap } from "../lib/keymap.svelte";
  import {
    AREAS,
    FIXED,
    MAC_DEFAULTS,
    NUMBERED,
    NUMBERED_ID,
    fixedId,
    SHORTCUTS,
    given,
    label,
    recorded,
    shortcutOf,
    tookSays,
    waitSays,
    type Act,
    type Area,
  } from "../lib/shortcuts";
  import Icon from "./Icon.svelte";
  import Marked from "./Marked.svelte";

  // A search in Settings shows only the tiles it found, by the id
  // shortcutRows in lib/settingsearch.ts gives each, and marks what it
  // found, see Marked.svelte. An area with no tile found goes.
  let { shows = () => true }: { shows?: (id: string) => boolean } = $props();
  const fixed = $derived(FIXED.filter((f) => shows(fixedId(f.name))));

  // The tile waiting for its new key, and the key Escape keeps.
  let waiting = $state<Act | null>(null);
  // What the last change did, under the area it was in, and the keys
  // chosen it was said about. Keys changed anywhere else, Restore
  // defaults in Settings above all, leave it unsaid.
  let said = $state<{ area: Area; tone: "warn" | "err" | "muted"; text: string; act?: Act }[]>([]);
  let saidOf = $state.raw<Record<string, string> | null>(null);
  const shown = $derived(saidOf === keymap.chosen ? said : []);
  // The key a tile was just given, whose way up is not to press anything.
  let ate = "";

  // The tile a key was just refused for, in red while that is said.
  const wrong = $derived(shown.find((s) => s.tone === "err")?.act ?? null);

  function say(lines: typeof said) {
    said = lines;
    saidOf = keymap.chosen;
  }

  function wait(act: Act) {
    if (waiting === act) return stop();
    waiting = act;
    say([...shown.filter((s) => s.tone !== "muted"), { area: shortcutOf(act).area, tone: "muted", text: waitSays(act, keymap.now[act]), act }]);
  }

  function stop() {
    waiting = null;
    say(shown.filter((s) => s.tone !== "muted"));
  }

  async function keep(act: Act, next: Record<string, string>, took: Act | null, key: string) {
    try {
      await keymap.set(next);
      say(took ? [{ area: shortcutOf(took).area, tone: keymap.now[took] ? "muted" : "warn", text: tookSays(act, key, took, keymap.now[took]), act: took }] : []);
    } catch (err) {
      say([{ area: shortcutOf(act).area, tone: "err", text: errorText(err), act }]);
    }
  }

  // The key pressed while a tile waits. It is heard before anything else
  // on the page, so J does not open a story and Return does not press the
  // button the keyboard is on.
  function press(e: KeyboardEvent) {
    if (!waiting) return;
    const act = waiting;
    const r = recorded(e, act, keymap.chosen);
    if (r.kind === "wait") return e.preventDefault();
    if (r.kind === "cancel") {
      if (e.key === "Escape") (e.preventDefault(), e.stopImmediatePropagation());
      return stop();
    }
    e.preventDefault();
    e.stopImmediatePropagation();
    ate = e.key;
    waiting = null;
    if (r.kind === "refused") {
      // A key given away a moment ago stays said, since it still has none.
      say([...shown.filter((s) => s.tone === "warn"), { area: shortcutOf(act).area, tone: "err", text: r.says, act }]);
      return;
    }
    void keep(act, r.chosen, r.took, r.key);
  }

  // The space bar presses a button on its way up, so the space bar pressed
  // for a tile, which refuses it, would press the key the keyboard is on.
  function letGo(e: KeyboardEvent) {
    if (!ate || e.key !== ate) return;
    ate = "";
    e.preventDefault();
    e.stopImmediatePropagation();
  }

  // A click anywhere but the key waiting keeps the key it had.
  function away(e: PointerEvent) {
    if (waiting && !(e.target as Element | null)?.closest?.(".cap.waiting")) stop();
  }

  function back(act: Act) {
    waiting = null;
    const r = given(keymap.chosen, act, shortcutOf(act).key);
    void keep(act, r.chosen, r.took, shortcutOf(act).key);
  }
</script>

<svelte:window onkeydowncapture={press} onkeyupcapture={letGo} onpointerdown={away} onblur={() => waiting && stop()} />

<!-- Each area's messages stand beside its name, on the line it has
     anyway, so a message that comes or goes moves nothing. -->
<div class="areas">
  {#each AREAS as area (area)}
    {@const says = shown.filter((x) => x.area === area)}
    {@const tiles = SHORTCUTS.filter((s) => s.area === area && shows(s.act))}
    {@const numbered = area === NUMBERED.area && shows(NUMBERED_ID)}
    {#if tiles.length > 0 || numbered}
    <section class="area">
      <div class="head">
        <h3><Marked text={area} /></h3>
        {#if says.length > 0}
          <p class="says">
            {#each says as x, i (i)}<span class={x.tone} role={x.tone === "muted" ? undefined : "status"}>{x.text}</span>{/each}
          </p>
        {/if}
      </div>
      <div class="tiles">
        {#each tiles as s (s.act)}
          {@const key = keymap.now[s.act]}
          <!-- A shortcut left with no key, which another took, stays in the
               colour of a warning until it has one again, after a restart too. -->
          <div class="tile" class:warn={!key} class:err={wrong === s.act}>
            {#if !key}<span class="mark" aria-hidden="true"><Icon name="warn" /></span>{/if}
            <span class="name"><Marked text={s.name} /></span>
            {#if key !== s.key}
              <button
                class="quiet undo-mark"
                aria-label="{s.name} back to {label(s.key)}"
                onclick={() => back(s.act)}><Icon name="back" /></button
              >
            {/if}
            <span class="caps">
              <button
                class="cap"
                class:waiting={waiting === s.act}
                class:none={!key && waiting !== s.act}
                aria-label="{s.name}: {waiting === s.act ? 'press the new key' : label(key)}"
                aria-pressed={waiting === s.act}
                onclick={() => wait(s.act)}>{waiting === s.act ? "Press the new key" : label(key)}</button
              >
              {#each s.also ?? [] as k (k)}
                <span class="cap fixed">{k}</span>
              {/each}
            </span>
          </div>
        {/each}
        <!-- The number keys pick a draft, one tile for the nine of them,
             drawn as a key that never changes, since no other act may
             take a digit. -->
        {#if numbered}
          <div class="tile">
            <span class="name"><Marked text={NUMBERED.name} /></span>
            <span class="caps">
              {#each NUMBERED.keys as k (k)}<span class="cap fixed">{k}</span>{/each}
            </span>
          </div>
        {/if}
      </div>
    </section>
    {/if}
  {/each}

  {#if fixed.length > 0}
  <section class="area">
    <div class="head"><h3><Marked text={MAC_DEFAULTS} /></h3></div>
    <div class="tiles">
      {#each fixed as f (f.name)}
        <div class="tile fixed">
          <span class="name"><Marked text={f.name} /></span>
          <span class="caps">
            {#each f.keys as k (k)}<span class="cap fixed">{k}</span>{/each}
          </span>
        </div>
      {/each}
    </div>
  </section>
  {/if}
</div>

<style>
  /* Between two areas the room between two groups of Settings, so each
     reads as a group of its own and not as more rows of the one above. */
  .areas {
    display: flex;
    flex-direction: column;
    gap: var(--edge);
  }

  .area {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  /* The name of an area and what its last change did, on one line of a
     height of its own, the words cut short. */
  .head {
    display: flex;
    align-items: baseline;
    gap: var(--gap);
    height: 18px;
    min-width: 0;
    padding: 0 2px;
  }

  h3 {
    flex: none;
    font-size: var(--size-m);
    line-height: 18px;
    font-weight: 600;
    color: var(--muted);
  }

  /* Three tiles to a row in the page at its widest, and fewer as the
     window narrows, so a key never runs over the next tile. 20em is the
     widest floor that still keeps three to a row at the page's 880px, so
     a long name may still lose its last letters near where a row drops a
     tile, as a tile always allowed. */
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 20em), 1fr));
    gap: var(--gap);
  }

  /* A tile is a card of its own: the name, cut short if it must, and its
     keys at the right. */
  .tile {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    min-height: 44px;
    padding: 8px 8px 8px 12px;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-1);
    line-height: 19px;
  }

  .tile.fixed {
    background: transparent;
  }

  .tile.warn {
    border-color: var(--warn);
    color: var(--warn);
  }

  .tile.err {
    border-color: var(--err);
    color: var(--err);
  }

  .mark {
    display: flex;
    flex: none;
  }

  .name {
    flex: 1;
    min-width: 0;
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .caps {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: none;
  }

  .undo-mark {
    flex: none;
    color: var(--muted);
  }

  /* A key is a button as wide as its words, and never narrower than it
     is tall, so a letter reads as a key. */
  .cap {
    min-width: var(--control-h);
    justify-content: center;
    font-variant-numeric: tabular-nums;
    font-weight: 500;
    color: var(--text);
  }

  .cap.waiting {
    border-color: var(--muted);
    box-shadow: 0 0 0 3px var(--accent-wash);
    color: var(--muted);
    font-weight: 400;
  }

  .cap.none {
    border-style: dashed;
    color: var(--faint);
    font-weight: 400;
  }

  /* A key that never changes is drawn as a key, with no face to press. */
  span.cap {
    display: inline-flex;
    align-items: center;
    height: var(--control-h);
    padding: 0 var(--control-pad);
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-s);
    color: var(--muted);
  }

  .says {
    flex: 1;
    min-width: 0;
    font-size: var(--size-s);
    line-height: 18px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .says span + span {
    margin-left: var(--gap);
  }

  .says .warn {
    color: var(--warn);
  }
  .says .err {
    color: var(--err);
  }
  .says .muted {
    color: var(--muted);
  }
</style>
