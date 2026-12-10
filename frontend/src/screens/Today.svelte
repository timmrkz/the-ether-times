<script lang="ts">
  // Today, where the daily work happens: the stories of the day in the
  // brief, undecided and left out, and the one selected beside them, see
  // the spec's Today. Collect stands in its bar from the start, the way
  // the mockup has the bar's controls on the right. The stories come with
  // judging, so under it Today still says what will be here.
  import Collect from "../components/Collect.svelte";
  import Empty from "../components/Empty.svelte";
</script>

<div class="page">
  <div class="bar">
    <span class="grow"></span>
    <Collect />
  </div>
  <Empty head="No stories yet" line="The stories of the day will be here, collected from the sources, judged and ready to accept or leave out." />
</div>

<style>
  .page {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  /* The bar over the list, as the mockup draws it: 44 px, a line at its
     foot, its controls on the right. Its controls keep --edge from the
     app's edge on both sides, so they line up with what is under them,
     which the mockup's 16 px on the right did not. */
  .bar {
    flex: none;
    height: 44px;
    display: flex;
    align-items: center;
    gap: var(--gap);
    padding: 0 var(--edge);
    box-shadow: inset 0 -1px var(--line);
  }

  .grow {
    flex: 1;
  }
</style>
