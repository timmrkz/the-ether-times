<script lang="ts">
  import RunDown from "./RunDown.svelte";
  import Icon from "./Icon.svelte";

  // Something removed, in the place it had, saying so and offering itself
  // back for drain seconds, with the rule along its foot running down
  // to nothing, see RunDown. Then onend, and the place closes. A clip's
  // row in the clip list and a picture's tile in a report wear it, so the
  // two look the same. spent is how many seconds of the time had run when
  // it was drawn, and onresume says how many are left when it starts
  // again, and onhold each time it stands still and runs on, see RunDown.
  // Given together, every Removed of that name tells one time, see
  // RunDown: a search's row and its cards are removed as one.
  //
  // It takes the place of what was removed in one frame and stands still:
  // the fill running down is its one movement. It slid in from the side
  // once, which across a tile read as a swipe to Tim, and in the clip list
  // slid in again every time its video was opened while it ran down,
  // because an animation starts over whenever its element is shown again.
  let {
    drain,
    spent = 0,
    tile = false,
    together = "",
    onputback,
    onend,
    onresume,
    onhold,
  }: {
    // How many seconds it shows in all: Go's time for removed work,
    // JobAway.whole, or the window's for a clip or a picture, newsShows.
    drain: number;
    spent?: number;
    tile?: boolean;
    together?: string;
    onputback?: () => void;
    onend?: () => void;
    onresume?: (left: number) => void;
    onhold?: (held: boolean) => void;
  } = $props();
</script>

<div class="gone" class:filling={tile}>
  <Icon name="trash" />
  <span class="what">Removed</span>
  {#if !tile}<span class="grow"></span>{/if}
  <button class="quiet back" title="Put it back where it was" onclick={() => onputback?.()}>Undo</button>
  <RunDown {drain} {spent} {together} {onend} {onresume} {onhold} />
</div>

<style>
  .gone {
    display: flex;
    align-items: center;
    gap: 8px;
    height: var(--card-h);
    padding: 0 8px;
    background: color-mix(in srgb, var(--err) 14%, transparent);
    color: var(--err);
  }

  /* In a tile it fills the tile, the words over each other in its
     middle. */
  .gone.filling {
    position: absolute;
    inset: 0;
    height: auto;
    flex-direction: column;
    justify-content: center;
    gap: 6px;
    border-radius: var(--radius-s);
    overflow: hidden;
  }

  .gone .what {
    font-weight: 600;
  }

  .gone .grow {
    flex: 1;
  }

  .back {
    color: var(--text);
  }

</style>
