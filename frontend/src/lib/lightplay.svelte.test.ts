import { describe, expect, it } from "vitest";
import { stands, travels, when } from "./light";
import { LightPlay } from "./lightplay.svelte";

function opened(steps: number): LightPlay {
  const play = new LightPlay();
  play.open(steps);
  return play;
}
// Frame after frame until it stands, and where it was at each.
function run(play: LightPlay): number[] {
  const was: number[] = [];
  for (let i = 0; play.runs && i < 10000; i++) {
    play.tick(1 / 60);
    was.push(play.seconds);
  }
  return was;
}

describe("playing the light of a story", () => {
  it("plays once from the start to the last line, and again from the start", () => {
    const play = opened(3);
    run(play);
    expect(play.now).toEqual({ step: 3, gone: 0 });
    play.play();
    expect(play.seconds).toBe(0);
  });

  it("goes backwards to the start, never forward on the way", () => {
    const play = opened(2);
    run(play);
    play.back();
    const was = run(play);
    expect(was).toEqual(was.toSorted((a, b) => b - a));
    expect(play.seconds).toBe(0);
  });

  it("steps on and back and ends on a line each time", () => {
    const play = opened(3);
    play.pause();
    for (const [by, step] of [[1, 1], [1, 2], [-1, 1], [-1, 0], [-1, 0]] as const) {
      play.step(by);
      run(play);
      expect(play.now).toEqual({ step, gone: 0 });
    }
  });

  it("goes to a line by the light that tells it, and the line being told is the one it goes to", () => {
    const play = opened(3);
    play.go(2);
    expect(play.seconds).toBeCloseTo(when(1) + stands);
    play.tick(travels / 2);
    expect(play.telling).toBe(2);
    run(play);
    expect(play.now).toEqual({ step: 2, gone: 0 });
  });

  it("stands where the hand let go of it, never past an end", () => {
    const play = opened(2);
    play.drag(3);
    play.tick(1);
    expect(play.seconds).toBe(3);
    play.drag(1000);
    expect(play.seconds).toBe(when(2));
  });

  it("lands at once under Reduce Motion, and a story with no line stands still", () => {
    const play = new LightPlay();
    play.still = true;
    play.open(2);
    expect(play.now).toEqual({ step: 2, gone: 0 });
    play.step(-1);
    expect(play.now).toEqual({ step: 1, gone: 0 });
    const none = opened(0);
    run(none);
    expect(none.seconds).toBe(0);
  });
});
