// The light of a story as something that is played: on, back, a step at a time,
// or wherever the hand drags it, as the user asked on 1 January 2027: "step
// through it and reverse it". One number says where the light is, and it runs to
// where a press sends it, either way, so back is the same picture the other way
// round. components/LightPlay.svelte shows it and lends it the time.

import { at, stepped, travels, when } from "./light";

export class LightPlay {
  steps = $state(0);
  seconds = $state(0);
  // What runs by itself: on to the end, back to the start, or to one step.
  runs = $state<"" | "on" | "back" | "step">("");
  #to = 0;
  // Reduce Motion: nothing glides, every press lands at once.
  still = false;

  end = $derived(when(this.steps));
  now = $derived(at(this.seconds, this.steps));
  // The beat shown is the one the light is on its way to.
  telling = $derived(this.now.gone > 0 ? this.now.step + 1 : this.now.step);

  // open is another story, played from its start.
  open(steps: number) {
    this.steps = steps;
    this.seconds = 0;
    this.play();
  }

  play() {
    if (this.seconds >= this.end) this.seconds = 0;
    this.#run("on", this.end);
  }

  back() {
    if (this.seconds <= 0) this.seconds = this.end;
    this.#run("back", 0);
  }

  pause() {
    this.runs = "";
  }

  step(by: 1 | -1) {
    const { from, to } = stepped(this.seconds, this.steps, by);
    this.seconds = from;
    this.#run("step", to);
  }

  // go is a click on a line, which shows the light falling on its act.
  go(step: number) {
    this.seconds = Math.max(0, when(step) - travels);
    this.#run("step", when(step));
  }

  drag(seconds: number) {
    this.runs = "";
    this.seconds = Math.max(0, Math.min(this.end, seconds));
  }

  // tick is some time gone by, in seconds.
  tick(gone: number) {
    if (!this.runs) return;
    const left = this.#to - this.seconds;
    if (Math.abs(left) <= gone) {
      this.seconds = this.#to;
      this.runs = "";
    } else this.seconds += Math.sign(left) * gone;
  }

  #run(how: "on" | "back" | "step", to: number) {
    this.#to = to;
    this.runs = how;
    if (this.still) this.tick(Infinity);
  }
}
