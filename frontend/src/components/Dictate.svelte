<script lang="ts">
  import { onDestroy } from "svelte";
  import type { Dictate } from "../lib/dictate.svelte";
  import { onePress } from "../lib/press";
  import { Spring } from "../lib/spring";
  import Icon from "./Icon.svelte";
  import Rule from "./Rule.svelte";

  // Dictate's microphone, the one of Report a Problem and of the note on a
  // story, see lib/dictate.svelte.ts. Square, the microphone alone, the
  // way a toolbar shows it. The second click of a double click does not
  // stop the dictation the first started, see lib/press.ts. Its name says what a press does now,
  // Dictate, Stop or Writing, for the keyboard and a screen reader. It
  // shows no hover text, see No hover text in CLAUDE.md.
  let {
    d,
    disabled = false,
    writing = false,
    class: kind = "",
    onmousedown,
  }: {
    d: Dictate;
    disabled?: boolean;
    // writing says the words of a dictation before are still being written
    // down, begun in a field that went.
    writing?: boolean;
    class?: string;
    onmousedown?: (e: MouseEvent) => void;
  } = $props();

  // How far the microphone has grown, from 0 at rest to 1 for a raised
  // voice. It hangs on a spring that each reading, ten a second, pulls to
  // the loudness, see lib/spring.ts, in 0.25 s and with no bounce, since
  // the spec's Look and motion allows none anywhere. It is worked out
  // every frame, so it moves between readings rather than jumping to
  // them, and it is written straight to the icon as a scale: no layout,
  // no transition, nothing else moves.
  let mic = $state<HTMLSpanElement>();
  const grown = new Spring(0.25, 0);
  let frame = 0;
  let then = 0;
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  function grow(now: number) {
    const target = d.listening && !still.matches ? d.loud : 0;
    const rests = grown.step(target, then ? Math.min(now - then, 100) : 16);
    if (mic) mic.style.transform = `scale(${(16 + 8 * grown.at) / 28})`;
    then = now;
    frame = rests ? 0 : requestAnimationFrame(grow);
    if (!frame) then = 0;
  }
  $effect(() => {
    void [d.loud, d.listening, mic];
    if (!frame) frame = requestAnimationFrame(grow);
  });
  onDestroy(() => cancelAnimationFrame(frame));
</script>

<button
  type="button"
  class={[`dictate ${kind}`, { listening: d.listening }]}
  {onmousedown}
  onclick={onePress(() => void d.press())}
  disabled={d.hearing || writing || disabled}
  data-loud={d.loud}
  aria-label={d.listening ? "Stop" : d.hearing || writing ? "Writing" : "Dictate"}
>
  <!-- Listening, the microphone moves with the voice, and the speech
       model writes down what is said as it comes, work of unknown length,
       so the rule runs along the foot of this button from the press until
       the last words are written, as all work in a button does. -->
  <span class="grows" bind:this={mic}><Icon name="mic" size={28} line={1.5 * (28 / 16)} /></span>
  <Rule on={d.listening || d.hearing || writing} />
</button>

<style>
  /* Square, as tall as every control in the row and as wide. */
  .dictate {
    flex: none;
    width: var(--control-h);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  /* The microphone moves with the voice it hears, so the person sees they
     are heard. It grows from 16 px to 24 px about its middle in a box of
     28 px that never changes, so nothing in the row moves and the icon
     does not shift by a pixel as it grows. It once went up to 28 px, the
     whole button, and Tim wondered whether that was too large. It is
     drawn at 28 px and scaled down to rest, with a line as much thicker,
     so at rest it is the icon every other button has, and grown it is
     drawn from a picture at least as large as it is shown, never one
     blown up: WebKit draws a scale of a small picture blurred, and a size
     that changed instead snapped to whole pixels as it grew and shook. */
  .grows {
    display: block;
    flex: none;
    width: 28px;
    height: 28px;
    transform: scale(calc(16 / 28));
    transform-origin: 50% 50%;
  }
</style>
