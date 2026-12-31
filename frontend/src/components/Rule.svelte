<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import { prefersReducedMotion } from "svelte/motion";
  import { onFrame } from "../lib/frames";
  import { follow, leaving, reach } from "../lib/rule";
  import { advance, place, strokes } from "../lib/strokes";

  // Work in hand along the foot of the button it was started from: the
  // spec's 2 px rule, as the Controls and motion artboard draws it,
  // docs/mockups/motion.py. Its line is .rule-line in app.css, in the
  // .rule-frame that clips it to the corners of what holds it, the one
  // RunDown draws time on too.
  //
  //   waiting  fraction -1: five strokes of ink travel round a loop the
  //            rule is a window onto, see lib/strokes.ts
  //   working  fraction from 0 to 1: what is done starts at the rule's
  //            head, so begun work shows at once, see reach in
  //            lib/rule.ts, and grows only when work
  //            lands, so in uneven steps, with a hard edge, and a second
  //            set of strokes swings inside what is done, never ahead of
  //            it
  //   ending   on turned false: what is done reaches where the work came
  //            to, quicker, the end when it is handed 1, then the strokes still on
  //            their way run off to the right, quickly, then the line
  //            fades, and then it says onended, see end below
  //
  // What is full stays full until on turns false, since a full share is not
  // yet the end of the work. A button that says something else once its work
  // is over waits for onended, see lib/buttonwork.svelte.ts.
  //
  // The strokes move on one frame loop for every rule on screen, and only
  // while they have something to do, see lib/frames.ts. Under Reduce
  // Motion there are no strokes and nothing glides: what is done
  // stands where it is, and the words beside the rule carry the numbers.
  //
  // The rule comes and goes eased, found by Tim. A button that keeps its
  // place after the work, like Dictate, holds its rule with on, so the rule
  // can run out in it. A button that gives way to another, Starting to
  // Cancel, takes its rule with it at once. So the rule never holds what
  // holds it: a Svelte transition that went out with the button kept the
  // button on screen beside the one that replaced it, found by Tim.
  let {
    fraction = -1,
    on = true,
    onended,
    onpage,
  }: {
    fraction?: number;
    on?: boolean;
    onended?: () => void;
    // Told as the rule comes onto the page and as it leaves it, since one
    // that is gone says no onended.
    onpage?: (there: boolean) => void;
  } = $props();

  // Followed while the rule is up, so no stroke is drawn that cannot move.
  const still = $derived(prefersReducedMotion.current);
  const see = follow();
  const shown = $derived(see(fraction, on));

  // How a lap comes in, found by Tim: the strokes that waited run off to
  // the right, then what is done slides in from nothing to where the work
  // stands, never past it, and only then follows the work. Changing
  // straight from one to the other looked like a stutter.
  //
  // The lap whose waiting strokes have left, the lap whose done part has
  // been drawn once at nothing, so it has a start to slide in from, and the
  // lap whose slide in has ended.
  let leftLap = $state(-1);
  let armedLap = $state(-1);
  let settledLap = $state(-1);
  const going = $derived(leaving(shown, leftLap, still));
  const width = $derived(armedLap === shown.lap ? reach(shown.share) : "0%");
  const entering = $derived(settledLap !== shown.lap);

  // The done part is drawn once at nothing before it is told where the
  // work stands, by reading its style, so it slides in from the left. A
  // part drawn at its place in the frame it came would start no
  // transition.
  function arm(node: HTMLElement) {
    void getComputedStyle(node).width;
    untrack(() => (armedLap = shown.lap));
  }

  // What the handlers below need to know, kept apart from the rule's
  // state. A move can end while the rule runs out with what held it, and
  // after it is gone, when its state is no longer to be read, see
  // INTERFACE.md.
  const seen = { lap: 0, going: false, entering: true };
  $effect.pre(() => {
    Object.assign(seen, { lap: shown.lap, going, entering });
  });

  function left(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target === e.currentTarget && seen.going) leftLap = seen.lap;
  }

  function moved(e: TransitionEvent & { currentTarget: HTMLElement }) {
    if (e.target === e.currentTarget && e.propertyName === "width" && seen.entering) settledLap = seen.lap;
  }

  // Where the end stands: not begun, its strokes running off, its line
  // fading, or off the page, as a rule that starts off is.
  let stage = $state<"on" | "off" | "fading" | "gone">(untrack(() => (on ? "on" : "gone")));
  let frame = $state<HTMLElement>();
  // One count for each time the work ends or starts again, so an end
  // overtaken by new work does nothing more.
  let turn = 0;

  // The end of the work, one step after the other, each once what moved in
  // the one before stands. It asks the browser what is moving rather than
  // waiting for an event, so a step in which nothing moves, under Reduce
  // Motion, out of sight or cut short, is over at once and the end always
  // comes.
  async function end() {
    const mine = ++turn;
    const stands = async (property: string) => {
      await tick();
      const moves = frame?.getAnimations({ subtree: true }).filter((a) => (a as CSSTransition).transitionProperty === property) ?? [];
      await Promise.allSettled(moves.map((a) => a.finished));
      return mine === turn;
    };
    if (going) {
      // Strokes that waited are on their way out already.
      if (!(await stands("transform"))) return;
      leftLap = shown.lap;
    }
    if (!(await stands("width"))) return;
    stage = "off";
    if (!(await stands("transform"))) return;
    stage = "fading";
    if (!(await stands("opacity"))) return;
    stage = "gone";
    onended?.();
  }
  $effect.pre(() => {
    if (on) {
      turn++;
      stage = "on";
    } else if (untrack(() => stage) === "on") untrack(() => void end());
  });
  // Taken off the page with what held it, it has no end left to draw.
  onMount(() => {
    const tell = onpage;
    tell?.(true);
    return () => {
      turn++;
      tell?.(false);
    };
  });
  const runsOff = $derived(stage === "off" || stage === "fading");

  // The strokes on show, moved on the one frame loop for as long as they
  // have something to do. This runs again only when that changes, never
  // with every report of the work, see CLAUDE.md.
  const ahead = strokes(0);
  const inside = strokes(17);
  const aheadEls: HTMLElement[] = [];
  const insideEls: HTMLElement[] = [];
  let start = -1;
  let last = -1;
  // Which strokes move, kept apart from the rule's state, because the
  // frame loop goes on while the rule runs out with what held it, and its
  // state is then no longer to be read.
  let waitingNow = true;
  $effect.pre(() => {
    waitingNow = shown.phase === "waiting" || going;
  });
  $effect(() => {
    if (still || stage === "gone") return;
    last = -1;
    return onFrame((now) => {
      if (start < 0) start = now;
      if (last < 0) last = now;
      const [set, els] = waitingNow ? [ahead, aheadEls] : [inside, insideEls];
      advance(set, now - last, now - start, Math.random);
      last = now;
      for (const [i, k] of set.strokes.entries()) {
        const el = els[i];
        if (!el) continue;
        const { left, width } = place(k);
        el.style.left = `${left.toFixed(2)}%`;
        el.style.width = `${width.toFixed(2)}%`;
      }
    });
  });
</script>

{#if stage !== "gone"}
  <span class={["rule-frame", { fading: stage === "fading" }]} aria-hidden="true" bind:this={frame}
    ><span class="rule-line">
    {#if shown.phase === "waiting" || going}
      {#if !still}
        <span class={["ahead", { going: going || runsOff }]} ontransitionend={left} ontransitioncancel={left}>
          {#each { length: 5 }, i (i)}<span class="stroke" bind:this={aheadEls[i]}></span>{/each}
        </span>
      {/if}
    {:else}
      {#key shown.lap}
        <span
          class={["done", { entering, last: !on }]}
          style="width: {width}"
          {@attach arm}
          ontransitionend={moved}
          ontransitioncancel={moved}
        >
          {#if !still}
            <span class={["inside", { going: runsOff }]}>
              {#each { length: 5 }, i (i)}<span class="stroke" bind:this={insideEls[i]}></span>{/each}
            </span>
          {/if}
        </span>
      {/key}
    {/if}
  </span></span>
{/if}

<style>
  .stroke {
    position: absolute;
    top: 0;
    height: 2px;
    border-radius: 1px;
    background: var(--text);
  }

  .done {
    position: absolute;
    left: 0;
    top: 0;
    height: 2px;
    overflow: hidden;
    background: var(--done);
    transition: width 560ms cubic-bezier(0.2, 0, 0, 1);
  }

  /* The line fades in as the rule comes, and when the work is over it
     stays while the strokes run out, and fades once they are gone. */
  .rule-frame {
    transition: opacity 240ms cubic-bezier(0.2, 0, 0, 1);
  }

  @starting-style {
    .rule-frame {
      opacity: 0;
    }
  }

  .rule-frame.fading {
    opacity: 0;
    transition: opacity 160ms ease;
  }

  /* The strokes that wait come in from the left, quick and then slowing,
     and run out to the right, slow and then quicker, as work comes out of
     waiting or as it ends, those inside what is done too. Only those on
     show run out: the ones still to come are clipped, so none comes in
     from the left as the rest leave. */
  .ahead,
  .inside {
    position: absolute;
    inset: 0;
    overflow: hidden;
    transition: transform 360ms cubic-bezier(0.2, 0, 0, 1);
  }

  @starting-style {
    .ahead {
      transform: translateX(-100%);
    }
  }

  .ahead.going,
  .inside.going {
    transform: translateX(100%);
    transition: transform 320ms cubic-bezier(0.5, 0, 0.9, 0.5);
  }

  /* Work whose share comes in the frame it began sends its strokes off at
     once. They cross from the left all the same: with no way to go no
     transition ends, and the rule waits for them for good, see leaving in
     lib/rule.ts. It has to come after the rule above, which would win. */
  @starting-style {
    .ahead.going {
      transform: translateX(-100%);
    }
  }

  /* What is done slides in from nothing, quick and then slowing, and
     stops where the work stands. It never goes past it and comes back:
     a bounce past it read as work going backwards, found by Tim. Then it
     follows the work as above. */
  .done.entering {
    transition-duration: 480ms;
  }

  /* The last piece, once the work is over, is quick, since the button waits
     for it. */
  .done.last {
    transition-duration: 280ms;
  }
</style>
