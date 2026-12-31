<script lang="ts">
  import { onMount } from "svelte";
  import Bar from "../components/Bar.svelte";
  import Landing from "../components/Landing.svelte";
  import Page from "../components/Page.svelte";
  import Report from "./Report.svelte";
  import Toasts from "../components/Toasts.svelte";
  import { titleBar } from "../lib/chrome.svelte";
  import { spelling } from "../lib/spelling.svelte";
  import { followTheme } from "../lib/theme";

  // The report window, which Bugs in the sidebar opens, one at a time:
  // Report a Problem alone, under the same bar as the app's window. A
  // picture dropped anywhere on it is attached, see bugs.go.
  onMount(() => {
    document.documentElement.toggleAttribute("data-file-drop-target", true);
    // Undo and Redo in the Edit menu are the page's, see Report.svelte,
    // since they also bring back what Clear took.
    const noChrome = titleBar.follow("report");
    const noTheme = followTheme();
    void spelling.load();
    return () => {
      noChrome();
      noTheme();
    };
  });
</script>

<div class="shell" style={titleBar.style}>
  <Bar title="Report a Problem" />
  <Page name="Report a Problem" report={false}>
    <Report />
  </Page>
  <!-- What went wrong, over the window, see Toasts.svelte. -->
  <Toasts />
  <!-- Where a picture dragged over the window would land: all of it. -->
  <Landing />
</div>

<style>
  .shell {
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
  }
</style>
