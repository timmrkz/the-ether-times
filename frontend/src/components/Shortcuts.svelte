<script lang="ts">
  // The shortcuts in Settings, as Tim chose on the tiles board of the
  // mockup on 11 December 2026: every shortcut a tile of its own, three to
  // a row, under the area of the app it works in, and the keys every Mac
  // uses the same way beside them, which never change. A click on a key
  // waits for the new one, and what became of it is said under the area,
  // until the next change. A key another act had leaves that act with
  // none, its tile in the colour of a warning, so nothing is taken
  // without being seen. The arrow beside a key gives back the one it came
  // with.
  import { api, errorText } from "../lib/api";
  import { keymap } from "../lib/keymap.svelte";
  import {
    AREAS,
    FIXED,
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
  import Confirm from "./Confirm.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";

  // The tile waiting for its new key, and the key Escape keeps.
  let waiting = $state<Act | null>(null);
  // What the last change did, under the area it was in: the act that
  // lost its key, the act a key was refused for, and the words.
  let said = $state<{ area: Area; tone: "warn" | "err" | "muted"; text: string; act?: Act }[]>([]);
  // The key a tile was just given, whose way up is not to press anything.
  let ate = "";
  let restoring = $state(false);

  const changed = $derived(Object.keys(keymap.chosen).length > 0);
  const lost = $derived(said.find((s) => s.tone === "warn")?.act ?? null);
  const wrong = $derived(said.find((s) => s.tone === "err")?.act ?? null);

  function wait(act: Act) {
    if (waiting === act) return stop();
    waiting = act;
    said = [...said.filter((s) => s.tone !== "muted"), { area: shortcutOf(act).area, tone: "muted", text: waitSays(act, keymap.now[act]), act }];
  }

  function stop() {
    waiting = null;
    said = said.filter((s) => s.tone !== "muted");
  }

  async function keep(act: Act, next: Record<string, string>, took: Act | null, key: string) {
    said = took ? [{ area: shortcutOf(took).area, tone: "warn", text: tookSays(act, key, took), act: took }] : [];
    try {
      await keymap.set(next);
    } catch (err) {
      said = [{ area: shortcutOf(act).area, tone: "err", text: errorText(err), act }];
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
      said = [...said.filter((s) => s.tone === "warn"), { area: shortcutOf(act).area, tone: "err", text: r.says, act }];
      return;
    }
    void keep(act, r.chosen, r.took, r.key);
  }

  // The space bar presses a button on its way up, so the space bar given
  // to a tile would press the key the keyboard is on again.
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

  async function restore() {
    restoring = false;
    waiting = null;
    said = [];
    try {
      await keymap.set({});
    } catch (err) {
      said = [{ area: AREAS[0], tone: "err", text: errorText(err) }];
    }
  }
</script>

<svelte:window onkeydowncapture={press} onkeyupcapture={letGo} onpointerdown={away} onblur={stop} />

<div class="group">
  <div class="headrow">
    <h2>Shortcuts</h2>
    {#if changed}
      <button title="Every shortcut back to the one it came with. Asks first" aria-haspopup="dialog" onclick={() => (restoring = true)}
        >Restore defaults</button
      >
    {/if}
    <span class="ask">
      <Info label="About the shortcuts" side="left">
        Click a key, then press the new one. Esc keeps the key it had. A key another shortcut had
        leaves that one with none. What each one does shows when the pointer rests on it.
      </Info>
    </span>
  </div>

  {#each AREAS as area (area)}
    <div class="area">
      <h3>{area}</h3>
      <div class="tiles">
        {#each SHORTCUTS.filter((s) => s.area === area) as s (s.act)}
          {@const key = keymap.now[s.act]}
          <div class="tile" class:warn={lost === s.act} class:err={wrong === s.act} title={s.does}>
            {#if lost === s.act}<span class="mark" aria-hidden="true"><Icon name="warn" /></span>{/if}
            <span class="name">{s.name}</span>
            {#if key !== s.key}
              <button
                class="quiet undo-mark"
                title="Back to {label(s.key)}, the one it came with"
                aria-label="{s.name} back to {label(s.key)}"
                onclick={() => back(s.act)}><Icon name="back" /></button
              >
            {/if}
            <span class="caps">
              <button
                class="cap"
                class:waiting={waiting === s.act}
                class:none={!key && waiting !== s.act}
                title={waiting === s.act ? "Press the new key. Esc keeps this one" : "Click, then press the new key"}
                aria-label="{s.name}: {waiting === s.act ? 'press the new key' : label(key)}"
                aria-pressed={waiting === s.act}
                onclick={() => wait(s.act)}>{waiting === s.act ? "Press the new key" : label(key)}</button
              >
              {#each s.also ?? [] as k (k)}
                <span class="cap fixed" title="The same on every Mac, and it does not change">{k}</span>
              {/each}
            </span>
          </div>
        {/each}
      </div>
      {#each said.filter((x) => x.area === area) as x, i (i)}
        <p class="says {x.tone}" role={x.tone === "muted" ? undefined : "status"}>{x.text}</p>
      {/each}
    </div>
  {/each}

  <div class="area">
    <h3>As on every Mac</h3>
    <div class="tiles">
      {#each FIXED as f (f.name)}
        <div class="tile fixed" title={f.does}>
          <span class="name">{f.name}</span>
          <span class="caps">
            {#each f.keys as k (k)}<span class="cap fixed">{k}</span>{/each}
          </span>
        </div>
      {/each}
    </div>
  </div>
</div>

{#if restoring}
  <Confirm title="Every shortcut back to the one it came with?" oncancel={() => (restoring = false)}>
    <p>The keys you chose are forgotten, and each shortcut has its own key again.</p>
    {#snippet actions()}
      <button onclick={() => (restoring = false)}>Cancel</button>
      <button class="danger" onclick={restore}>Restore defaults</button>
    {/snippet}
  </Confirm>
{/if}

<style>
  .group {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  /* The head of the group, as Settings draws every other, with Restore
     defaults before the mark that explains the group. */
  .headrow {
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .headrow h2 {
    flex: 1;
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  .headrow .ask {
    align-self: flex-start;
    margin: 1px 1px 0 0;
  }

  .area {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  /* The name of an area, nearer its tiles than the gap, so it reads as
     theirs. */
  h3 {
    font-size: var(--size-s);
    line-height: 16px;
    font-weight: 600;
    color: var(--muted);
    margin: 0 0 calc(-1 * var(--gap) / 2) 2px;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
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
    font-size: var(--size-s);
    line-height: 16px;
    padding: 0 2px;
  }

  .says.warn {
    color: var(--warn);
  }
  .says.err {
    color: var(--err);
  }
  .says.muted {
    color: var(--muted);
  }
</style>
