<script lang="ts" module>
  // Where the pointer was last seen in this window, by any move or press.
  // A control that appears under a pointer standing still is not :hover
  // until the pointer moves again, see runDown.
  let seen: { x: number; y: number } | null = null;
  if (typeof document !== "undefined") {
    const see = (e: PointerEvent) => (seen = { x: e.clientX, y: e.clientY });
    document.addEventListener("pointermove", see, { capture: true, passive: true });
    document.addEventListener("pointerdown", see, { capture: true, passive: true });
    // A pointer that stands still while what is under it changes is told
    // where it is by an over the browser makes up, see runDown.
    document.addEventListener("pointerover", see, true);
    document.addEventListener("pointerout", (e) => !e.relatedTarget && (seen = null), true);
  }

  // Whether the pointer stands on node, at x and y, or where it was last
  // seen.
  function under(node: Element | null | undefined, x = seen?.x, y = seen?.y): boolean {
    if (!node || x === undefined || y === undefined) return false;
    return node.contains(document.elementFromPoint(x, y));
  }
</script>

<script lang="ts">
  import { untrack } from "svelte";
  import { together as joined, type Member } from "../lib/together";

  // Time running out on something that goes by itself unless a hand stops
  // it: a toast, and a row that was removed and can be put back. It is
  // drawn as the 2 px rule of work in hand at the foot of what holds it,
  // see Rule.svelte, full when the time starts and running down to nothing
  // from the right, since the spec draws no other mark for time.
  //
  // Given drain, a number of seconds, it starts full and runs down to
  // nothing over that time, and says so with onend. It stands still while
  // the pointer or the keyboard is on what holds it, so nobody is rushed,
  // and runs on the moment the pointer is seen anywhere else, and
  // onresume tells the time left each time it runs on. onhold says each
  // time it stands still and runs on again, and that it runs on when it
  // goes while it stands still, for time kept elsewhere, the Go side's for
  // removed work. Given spent, it starts that many seconds in, for time
  // that ran on while it was not on screen. Given holds false, no hand
  // stops it: the time to take Publish back, whose button is under the very
  // pointer that pressed it, see Publish.svelte.
  //
  // Given together, a name, every run-down of that name is one time told
  // in several places: the hand on any of them holds them all, so none
  // runs out while another stands still. A search that stopped is removed
  // in its row and in each of its cards on the way at once, and its time
  // ran on in the cards while the hand rested on Undo in the row,
  // so the search went from under the hand.
  let {
    drain,
    spent = 0,
    holds = true,
    together = "",
    onend,
    onresume,
    onhold,
  }: {
    drain: number;
    spent?: number;
    holds?: boolean;
    together?: string;
    onend?: () => void;
    onresume?: (left: number) => void;
    onhold?: (held: boolean) => void;
  } = $props();

  // The time running out, kept here and nowhere else. The clock is the
  // time: it decides when the time is over and how much is left, and the
  // fill is drawn from it. Held, the fill stands where the clock says, as
  // a plain transform with no animation at all. Let go, it is a new
  // animation from there to nothing over the time left, carried by the
  // compositor.
  //
  // An animation is never paused and played again. WebKit, which draws the
  // app on a Mac, plays a paused animation on from its timeline's last
  // frame rather than from now, so the fill jumped ahead as the pointer
  // left the row and back again as it came in: a fill that grew back
  // under the hand. Pausing it with a play state in the stylesheet did
  // the same and gave the time back as well. Seen in WebKitGTK 2.52 under
  // a pointer moved by XTest, and gone with this.
  function runDown(node: HTMLElement) {
    return untrack(() => {
      const host = node.closest(".rundown")?.parentElement;
      const whole = drain * 1000;
      let left = Math.max(0, whole - spent * 1000);
      let since = performance.now();
      let timer = 0;
      let held = false;
      let fill: Animation | null = null;
      // Where the fill stands with this much time left.
      const at = () => `translateX(${((whole > 0 ? left / whole : 0) - 1) * 100}%)`;
      const stand = () => {
        fill?.cancel();
        fill = null;
        node.style.transform = at();
      };
      const run = () => {
        stand();
        fill = node.animate([{ transform: at() }, { transform: "translateX(-100%)" }], {
          duration: left,
          easing: "linear",
          fill: "forwards",
        });
      };
      const over = () => onend?.();
      const hold = () => {
        if (held) return;
        held = true;
        left = Math.max(0, left - (performance.now() - since));
        clearTimeout(timer);
        stand();
        onhold?.(true);
      };
      const go = () => {
        if (!held) return;
        held = false;
        since = performance.now();
        run();
        timer = window.setTimeout(over, left);
        onresume?.(left / 1000);
        onhold?.(false);
      };
      // Held while the pointer or the keyboard is anywhere on the control.
      //
      // Where the pointer is, is where the page last saw it, not what an
      // enter and a leave on the control said. WebKit sends the control no
      // leave when it moves out from under a pointer that stands still, as
      // a removed row does when the row above it closes, and no
      // leave comes after that either, wherever the hand goes. The time
      // stood still for good, under a hand long gone elsewhere,
      // until the hand came back over the row and off it again. Found by
      // Tim. So every move of the pointer and everything it comes onto,
      // anywhere in the app, says whether it is on the control.
      // A row that appears under the pointer, as a removed picture's tile
      // does under the bin just pressed, is not :hover until the pointer
      // moves. The time ran for the moment until it did, and stood still
      // a little short of full on Tim's Mac. So where the pointer was last
      // seen says it.
      let pointer = holds && (!!host?.matches(":hover") || under(host));
      let focused = holds && !!host?.contains(document.activeElement);
      // The run-downs this one is held and let go with, itself among them.
      // When the hand comes onto this one or leaves it, every one of them
      // looks again.
      const self: Member = { holding: () => pointer || focused, settle: () => {} };
      const group = joined(together, self);
      const { holding, settleAll } = group;
      self.settle = () => (holding() ? hold() : go());
      // A pointer that stands still while what is under it changes, as
      // the bin just pressed goes and the removed picture takes its place,
      // is told of it by events the browser makes up. They can name the
      // tile round the control, or say the pointer went off the app, for
      // the frame before it is seen on the control again. The time ran for
      // that frame and stood a hair short of full on CI's Chromium. So the pointer is let go of only where the page finds
      // nothing of the control under it, and off the app only once no
      // over has said otherwise for two frames. An over on the tile with
      // the control under the pointer says otherwise too: WebKit, which
      // counts nothing that comes up under a still pointer as under it,
      // may send no over on the control at all.
      let outside = 0;
      const moved = (e: PointerEvent) => {
        const on = e.target instanceof Node && !!host?.contains(e.target);
        const here = on || ((outside !== 0 || pointer) && under(host, e.clientX, e.clientY));
        if (here) {
          cancelAnimationFrame(outside);
          outside = 0;
        }
        if (on === pointer || (!on && here)) return;
        pointer = on;
        settleAll();
      };
      // Off the app altogether, which is the one place nothing is then
      // under the pointer to say so.
      const gone = (e: PointerEvent) => {
        if (e.relatedTarget || !pointer) return;
        cancelAnimationFrame(outside);
        outside = requestAnimationFrame(() => {
          outside = requestAnimationFrame(() => {
            outside = 0;
            pointer = false;
            settleAll();
          });
        });
      };
      const tookFocus = () => {
        focused = true;
        settleAll();
      };
      const leftFocus = (e: FocusEvent) => {
        focused = host?.contains(e.relatedTarget as Node | null) ?? false;
        settleAll();
      };
      // A row that appears under the pointer, as a removed row
      // does under the trash can just pressed, starts held, full, and its
      // time starts once the pointer leaves it. Held before the clock
      // starts, not stopped just after: finding the pointer lays the page
      // out, and on a busy machine that took long enough to come off the
      // time, so the fill stood a hair short of full under the hand.
      if (pointer || focused || holding()) {
        held = true;
        stand();
        onhold?.(true);
      } else {
        since = performance.now();
        run();
        timer = window.setTimeout(over, left);
      }
      // Come up under the hand, it holds the others too.
      if (pointer || focused) settleAll();
      if (holds) {
        document.addEventListener("pointerover", moved, true);
        document.addEventListener("pointermove", moved, { capture: true, passive: true });
        document.addEventListener("pointerout", gone, true);
        host?.addEventListener("focusin", tookFocus);
        host?.addEventListener("focusout", leftFocus);
      }
      return () => {
        clearTimeout(timer);
        cancelAnimationFrame(outside);
        fill?.cancel();
        if (held) onhold?.(false);
        document.removeEventListener("pointerover", moved, true);
        document.removeEventListener("pointermove", moved, true);
        document.removeEventListener("pointerout", gone, true);
        host?.removeEventListener("focusin", tookFocus);
        host?.removeEventListener("focusout", leftFocus);
        group.leave();
      };
    });
  }
</script>

<span class="rule-frame rundown" aria-hidden="true"><span class="rule-line"><i {@attach runDown}></i></span></span>

<style>
  /* The time left, as wide as the rule and moved, never laid out again. */
  .rundown i {
    display: block;
    width: 100%;
    height: 100%;
    background: var(--rule-time, var(--faint));
    will-change: transform;
  }

  /* Reduce Motion: no rule running down. The time still runs and stands
     still under the hand, and the thing goes when it is over. */
  @media (prefers-reduced-motion: reduce) {
    .rundown {
      display: none;
    }
  }
</style>
