<!-- Where files dragged over a window of the app would land: all of it.
     The runtime puts file-drop-target-active on the page while a file is
     held over it, so this is lit for exactly as long as a drop would take
     something, and nothing here has to follow the drag. Report a Problem
     takes pictures and recordings this way. -->
<div class="landing" aria-hidden="true"></div>

<style>
  /* A frame round the whole window with a gap to its edge, and a wash
     inside it. The gap keeps the frame's corners clear of the
     window's own rounded corners. Over the workspace and under the
     question about quitting, and never in the way of the pointer. */
  .landing {
    position: fixed;
    inset: var(--gap);
    z-index: 999;
    pointer-events: none;
    box-sizing: border-box;
    border: 2px solid var(--accent);
    border-radius: 3px;
    background: var(--accent-wash);
    opacity: 0;
    transition: opacity 120ms;
  }

  :global(:root.file-drop-target-active) .landing {
    opacity: 1;
  }
</style>
