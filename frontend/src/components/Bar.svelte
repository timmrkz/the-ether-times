<script lang="ts">
  // The bar across the top of a window of the app, see the comment on the
  // markup. The app's window and the report window both wear it, inside a
  // .shell that carries titleBar.style, see lib/chrome.svelte.ts.
  //
  // The app's window says the date the brief on Today goes out, centred
  // with the arrows to the brief before and after either side of it,
  // and the calendar right beside them, DayStep.svelte. Tim asked for
  // the arrows and the calendar in place of the Briefs page, 11 December
  // 2026, and for the date and its arrows centred, the calendar beside
  // them and the reading time in the preview, 12 December. The report
  // window says what it is, the same way.
  import type { Snippet } from "svelte";
  // rail centres the title over the room right of the sidebar's rail,
  // where the work is, not over the whole window: Tim saw the date and
  // the reading time stand left of the middle of the screen under them,
  // 11 December 2026.
  // before stands left of the title, and children right of it: the
  // arrows to the brief before and after stand either side of the date.
  // aside stands right of them all and is not counted in the centring,
  // so the date and its arrows are what is centred: the calendar.
  let {
    title,
    before,
    children,
    aside,
    rail = false,
  }: { title: string; before?: Snippet; children?: Snippet; aside?: Snippet; rail?: boolean } = $props();
</script>

<!-- The bar across the top: the close, minimise and zoom buttons, and
     the title in the middle, the way a Mac window says its name. It is
     the whole width of the app, so the sidebar opens under it and never
     covers the title. -->
<!-- The bar is the title bar. macOS lays that out and puts its three
     buttons on its middle, and the app takes the height it was given
     rather than asking for one.
     This used to say that nothing the app can set moves those buttons,
     which is false and cost a great deal: Electron apps move them and
     VS Code does, and chrome_darwin.go already holds the handle, since
     it asks the app's window for standardWindowButton: and reads the
     frame.
     What was really wrong was asking for a toolbar, which makes the bar
     taller and makes macOS inset the buttons to centre them in it. See
     the WebviewWindowOptions in main.go.
     Then macOS centres the buttons in the bar, and the name is centred
     between the edge of the window macOS draws over its top and the
     line at its foot, see .name below. Where the system draws its own title
     bar there is nothing to agree with and the stylesheet keeps its
     own numbers. -->
<header class="bar">
  <span class="name" class:rail
    ><span class="centred"
      >{@render before?.()}<span class="what num">{title}</span>{@render children?.()}{#if aside}<span class="aside">{@render aside()}</span>{/if}</span
    ></span
  >
</header>

<style>
  /* The bar belongs to the app as a whole: it is what you drag the app
     by, it holds the close, minimise and zoom buttons on macOS, and it
     says what is on screen. */
  /* Exactly as tall as the title bar macOS laid out, which the shell sets
     from what macOS answers, or the token where the system draws its own
     bar. The line at the foot is drawn inside that height rather than
     under it, so the bar is the title bar and nothing else.
     The line was taken out once and put back. Read off VS Code and
     Terminal: both draw one under their title bar, and VS Code's is
     brighter against its own bar than ours is against ours. It was never
     what made the app look unlike theirs. */
  .bar {
    position: relative;
    flex: none;
    height: var(--bar-h);
    box-shadow: inset 0 -1px var(--line);
    background: var(--ink-1);
    --wails-draggable: drag;
  }

  /* The title stands in a box as tall as the bar, so it is centred on
     the bar's middle, and in the middle of the window, kept clear of the
     buttons on both sides by the same room, so it is centred on the
     window and never runs under them. Nothing is moved by a transform,
     so nothing is put on a compositing surface of its own and the whole
     pixel rule holds. */
  .bar .name {
    position: absolute;
    top: 0;
    left: calc(var(--lights-r, 0px) + var(--gap));
    right: calc(var(--lights-r, 0px) + var(--gap));
    height: var(--bar-h);
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--gap);
    overflow: hidden;
  }

  /* What is centred: the date with its arrows. What stands aside hangs
     off its right edge, one gap away, and moves nothing. */
  .bar .centred {
    position: relative;
    min-width: 0;
    height: 100%;
    display: flex;
    align-items: center;
    gap: var(--gap);
  }

  .bar .aside {
    position: absolute;
    top: 0;
    bottom: 0;
    left: calc(100% + var(--gap));
    display: flex;
    align-items: center;
  }

  .bar .name.rail {
    padding-left: var(--rail);
  }

  /* The name itself. Two things have to be true of it at once and they
     pull against each other.

     A line box keeps room below the baseline for the letters that go
     there and room above the capitals that no capital uses, and there is
     more of the first than of the second, so a name centred by its line
     box reads high. Trimming the box to the capitals and the baseline is
     what puts the letters themselves on the middle.

     But the box that is trimmed is also the box that is clipped, and the
     name is clipped so a long one ends in an ellipsis rather than running
     under the sidebar. Trimmed and clipped together is what cut the tail
     off a y.

     So the box is trimmed to the capitals and then padded back out. The
     padding is even, so the middle of the box is still the middle of the
     capitals, and it is deeper than any letter goes, so nothing is cut.
     Clipping happens at the padding, which is the whole of the name
     again. */
  .bar .what {
    min-width: 0;
    font-size: var(--size-m);
    font-weight: 600;
    color: var(--muted);
    line-height: 1;
    text-box: trim-both cap alphabetic;
    padding: 6px 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* Where the browser cannot trim a text box there is nothing to pad back
     out, and a plain line box centred on the buttons is a small fraction
     high rather than wrong. */
  @supports not (text-box: trim-both cap alphabetic) {
    .bar .what {
      line-height: normal;
      padding: 0;
    }
  }

  /* Where macOS puts its buttons in the bar, it draws the edge of the
     window over the top 2 points of the page, and the line at the foot
     takes the last point. What a person sees as the bar is what lies
     between the two, and the name and its label are centred in that.
     Read off Tim's pictures, at 2 pixels a point: a bar 32 high, the
     edge over its first 2, the line on its last 1. Centred under the
     edge alone, the label stood 5 points under the edge and 4 over the
     line, half a point low. Between the two it stands 4.5 from
     each. The circles are macOS's own, centred 17 down, half a point
     under the middle of what is seen. AppKit's frame for the close
     button says 16, so it is no measure of where they are drawn. */
  :global(.shell[style*="--lights-r"]) .bar .name {
    top: 2px;
    height: calc(var(--bar-h) - 3px);
  }

  /* Where the system draws its own title bar there is nothing at the
     sides to make room for. */
  :global(.shell:not([style*="--lights-r"])) .bar .name {
    left: var(--gap);
    right: var(--gap);
  }

</style>
