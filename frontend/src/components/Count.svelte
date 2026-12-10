<script lang="ts">
  import { pieces } from "../lib/digits";

  // A line with numbers in it, whose digits roll to the next number
  // instead of jumping, the last digit first, as the spec's Count and the
  // Controls and motion artboard draw it. The words around the numbers
  // carry the detail and stand still. Under Reduce Motion the digits jump,
  // and the numbers are all that is left.
  let { text }: { text: string } = $props();

  const parts = $derived(pieces(text));
</script>

<span class="count" title={text}
  ><span class="said">{text}</span><span class="drawn" aria-hidden="true"
    >{#each parts as p (p.key)}{#if p.digit >= 0}<span class="window"
          ><span class="column" style="transform: translateY({-p.digit * 1.25}em); transition-delay: {p.wait}ms"
            ><span>0</span><span>1</span><span>2</span><span>3</span><span>4</span><span>5</span><span>6</span
            ><span>7</span><span>8</span><span>9</span></span
          ></span
        >{:else}{p.char}{/if}{/each}</span
  ></span
>

<style>
  .count {
    font-variant-numeric: tabular-nums;
  }

  /* What is copied is the words in .said, never the columns of digits. */
  .drawn {
    user-select: none;
    -webkit-user-select: none;
  }

  /* The words as they are, for a screen reader and for a copy, and
     nothing to see. */
  .said {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
    white-space: nowrap;
  }

  /* One digit's window, a line of 1.25em, and the column of 0 to 9 that
     rolls behind it. */
  .window {
    display: inline-flex;
    height: 1.25em;
    overflow: hidden;
    line-height: 1.25em;
  }

  .column {
    display: inline-flex;
    flex-direction: column;
    transition: transform 420ms cubic-bezier(0.2, 0, 0, 1);
  }
</style>
