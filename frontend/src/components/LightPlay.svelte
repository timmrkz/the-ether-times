<script lang="ts">
  // The light of one story, played: the three layers of the memory side by side, the
  // words it goes through, the questions they open, and the kind of step it takes, as
  // the user chose on 1 January 2027. Under them what plays it, and the lines it told. Space plays and pauses, the arrows or
  // H and L go a question, and the track is dragged to any moment, which every layer
  // follows as it moves. Played backwards it is the same light the other way
  // round, see lib/lightplay.svelte.ts. Nothing here is made up for the
  // picture: what it draws is what internal/memory/shine.go hands over.
  // Another story is another one of these, by a key where it is used, so news of
  // running work, which replaces the object, never starts it over.
  import { onMount } from "svelte";
  import type { LightTold } from "../lib/api";
  import { onFrame } from "../lib/frames";
  import { asleep, keysElsewhere, pressedAlone } from "../lib/keys";
  import { when } from "../lib/light";
  import { LightPlay } from "../lib/lightplay.svelte";
  import Asking from "./Asking.svelte";
  import Icon from "./Icon.svelte";
  import Info from "./Info.svelte";
  import Light from "./Light.svelte";
  import Moves from "./Moves.svelte";

  let { light }: { light: LightTold } = $props();

  const play = new LightPlay();
  play.still = typeof matchMedia !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;
  let here = $state<HTMLElement>();
  const now = $derived(play.now);

  onMount(() => {
    play.open(light.beats.length);
    let last = 0;
    return onFrame((t) => {
      // A frame that came late moves it no further than one in time would.
      play.tick(last ? Math.min(0.06, t - last) : 0);
      last = t;
    });
  });

  // The line being told, from 1, and the beat each begins with.
  const line = $derived(play.telling ? light.beats[play.telling - 1].line + 1 : 0);
  const begins = $derived(light.steps.map((_, i) => light.beats.findIndex((b) => b.line === i) + 1));

  const onward = $derived(play.runs === "on");
  const backward = $derived(play.runs === "back");
  const toggle = () => (play.runs ? play.pause() : play.play());

  function does(e: KeyboardEvent): (() => void) | undefined {
    if (e.key === " ") return toggle;
    if (e.key === "ArrowLeft" || e.key === "h") return () => play.step(-1);
    if (e.key === "ArrowRight" || e.key === "l") return () => play.step(1);
  }
  function key(e: KeyboardEvent) {
    const act = does(e);
    if (e.defaultPrevented || !act || !pressedAlone(e) || asleep(here)) return;
    // The track has the keys every other place has. Of a button the keyboard went
    // to, the space bar presses that button.
    if (e.target !== track && (keysElsewhere() || (e.key === " " && document.activeElement?.closest("button")))) return;
    e.preventDefault();
    act();
  }
  let track = $state<HTMLInputElement>();

  const site = (from: string) => {
    try {
      return new URL(from).host.replace(/^www\./, "");
    } catch {
      return "";
    }
  };
  // How much of a line one sentence has, so nobody takes one a person wrote, cut or
  // turned round, for one the light joined.
  const put = ({ parts, says, near }: LightTold["steps"][number]) =>
    says ? (near === says ? "All its words stand in one sentence" : `${near} of its ${says} words stand in one sentence`) : parts.length === 1 ? `Stands like this in one text${site(parts[0].from) && `, ${site(parts[0].from)}`}` : `Joined from ${parts.length} pieces, the longest has ${Math.max(...parts.map((p) => p.words))} of ${parts.reduce((n, p) => n + p.words, 0)} words`;
  // Where a line's connections came from: the site that gave the most, and how many pages more.
  const pages = (s: { from: string[]; pages: number }) => [site(s.from[0] ?? ""), s.pages > 1 ? `and ${s.pages - 1} more` : ""].filter(Boolean).join(" ");
</script>

<svelte:window onkeydown={key} />

<div class="play" bind:this={here}>
  <div class="spaces">
    <figure data-private><Light picture={light.information} step={now.step} gone={now.gone} since={line ? begins[line - 1] : 0} /><figcaption>Information</figcaption></figure>
    <figure class="asks" data-private><figcaption>Causation</figcaption><Asking beats={light.beats} step={now.step} gone={now.gone} /></figure>
    <figure><Moves moves={light.moves} beats={light.beats} step={now.step} gone={now.gone} /><figcaption>Behavior</figcaption></figure>
  </div>
  <div class="player">
    <button aria-label="One step back" disabled={play.seconds <= 0} onclick={() => play.step(-1)}><Icon name="step-back" size={14} /></button>
    <button class="other-way" aria-label={backward ? "Pause" : "Play backwards"} data-log="Play backwards" onclick={() => (backward ? play.pause() : play.back())}><Icon name={backward ? "pause" : "play"} size={14} /></button>
    <button aria-label={onward ? "Pause" : "Play"} data-log="Play" onclick={() => (onward ? play.pause() : play.play())}><Icon name={onward ? "pause" : "play"} size={14} /></button>
    <button aria-label="One step on" disabled={play.seconds >= play.end} onclick={() => play.step(1)}><Icon name="step-on" size={14} /></button>
    <!-- The places where a line was told are marked on the track, over the full length of it. -->
    <span class="track" style:--at={play.end ? play.seconds / play.end : 0}>
      {#each begins as b, i (i)}<i class={{ past: play.seconds >= when(b) }} style:--on={b / light.beats.length}></i>{/each}
      <input type="range" aria-label="Where the light is" min="0" max={play.end} step="any" value={play.seconds} bind:this={track} oninput={(e) => play.drag(e.currentTarget.valueAsNumber)} onpointerup={(e) => e.currentTarget.blur()} />
    </span>
    <span class="num muted">{line} of {light.steps.length}</span>
    <Info label="What this shows" side="left"
      >A dot is a word, and a gold one is of the story itself. Light falls on what happened, and that word opens questions. The brightest is asked, the pages answer, and the answer opens its own. Where a question is too faint, the light ends on the way, and the line is over. Behavior says what kind of step each was, and doesn't choose any yet. Many lines are still broken or wrong, so look at how they are made rather than at what they say. The space bar plays and pauses, and the arrow keys or H and L go one question.</Info
    >
  </div>
  <ol>
    {#each light.steps as s, i (i)}
      <li>
        <button class={{ item: true, line: true, on: line === i + 1, yet: line < i + 1 }} data-log={`line ${i + 1}`} onclick={() => play.go(begins[i])}>
          <span class="said" data-private>
            <span>{s.line}</span>
            {#if s.parts.length}<span class="muted">{put(s)}</span>{/if}
            {#if s.parts.length > 1}
              <span class="parts">
                {#each s.parts as p, j (j)}<span class="part"><span>{p.text}</span><span class="muted">{site(p.from) || "a post"}</span></span>{/each}
              </span>
            {/if}
          </span>
          <span class="muted">{pages(s)}</span>
        </button>
      </li>
    {:else}
      <li class="muted none">The light told nothing of this story</li>
    {/each}
  </ol>
</div>

<style>
  /* The spaces take the room there is, and the lines the height they need, until
     they would leave the spaces too little to see. */
  .play {
    display: grid;
    grid-template-rows: minmax(240px, 1fr) auto fit-content(38%);
    gap: var(--gap);
    min-width: 0;
    min-height: 0;
  }

  .spaces {
    display: grid;
    grid-template-columns: minmax(0, 1.35fr) minmax(0, 1fr) minmax(0, 0.85fr);
    gap: var(--gap);
    min-height: 0;
  }

  /* Always dark, in the light theme too, since light shows on nothing else. */
  figure {
    position: relative;
    min-width: 0;
    min-height: 0;
    margin: 0;
    overflow: hidden;
    border-radius: 10px;
    background: #0b0c0e;
  }

  figcaption {
    position: absolute;
    top: 10px;
    left: 14px;
    color: #b4b6bd;
    font-size: var(--size-s);
    font-weight: 600;
  }

  .asks {
    padding: 38px 14px 10px;
  }

  .player {
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .player button {
    flex: none;
    display: grid;
    place-items: center;
    width: calc(var(--control-h) + 8px);
    padding: 0;
  }

  .other-way :global(svg) {
    scale: -1 1;
  }

  .track {
    --knob: 14px;
    position: relative;
    flex: 1;
    min-width: 80px;
    height: var(--control-h);
  }

  /* The line of the track, full as far as the light came. */
  .track::before,
  .track::after {
    content: "";
    position: absolute;
    top: calc(50% - 1px);
    left: calc(var(--knob) / 2);
    width: calc(100% - var(--knob));
    height: 2px;
    border-radius: 1px;
    background: var(--line);
  }

  .track::after {
    background: var(--text);
    transform: scaleX(var(--at));
    transform-origin: left;
  }

  .track i {
    position: absolute;
    z-index: 1;
    top: calc(50% - 4px);
    left: calc(var(--knob) / 2 + (100% - var(--knob)) * var(--on) - 1px);
    width: 2px;
    height: 8px;
    border-radius: 1px;
    background: var(--muted);
  }

  .track i.past {
    background: var(--text);
  }

  .track input {
    position: absolute;
    z-index: 2;
    inset: 0;
    width: 100%;
    height: 100%;
    margin: 0;
    border: 0;
    background: none;
    appearance: none;
    cursor: pointer;
  }

  .track input::-webkit-slider-thumb {
    width: var(--knob);
    height: var(--knob);
    border: 0;
    border-radius: 50%;
    background: var(--text);
    appearance: none;
  }

  ol {
    margin: 0;
    padding: 4px 0;
    min-height: 0;
    overflow: hidden auto;
    border-radius: 10px;
    background: var(--ink-2);
    list-style: none;
  }

  .line {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--gap);
    align-items: baseline;
    width: 100%;
    height: auto;
    padding: 7px 14px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    white-space: normal;
    transition: opacity 0.3s;
  }

  .line:hover {
    background: var(--ink-3);
  }

  .line.on .said > :first-child {
    font-weight: 600;
  }

  .said {
    display: grid;
    gap: 4px;
  }

  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .part {
    display: grid;
    padding: 4px 8px;
    border-radius: var(--radius-m);
    background: var(--ink-3);
    font-size: var(--size-s);
  }

  .line.yet {
    opacity: var(--dimmed);
  }

  .line .muted {
    font-size: var(--size-s);
  }

  .none {
    padding: 7px 14px;
  }
</style>
