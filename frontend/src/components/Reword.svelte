<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { preview } from "../lib/preview.svelte";
  import Note from "./Note.svelte";

  // The words of the post the thread of brief on network stopped at, in
  // the panel of the preview's head: the only post that can still
  // change, so one X refused goes out in Tim's own words, as he asked on
  // 21 December 2026. Kept as they are typed or dictated, and Post the
  // rest waits for them, see preview.postAgain. Emptied, the words before
  // are back.
  let {
    brief,
    network,
    words,
    talking = $bindable(),
  }: {
    brief: string;
    network: string;
    words: string;
    // talking says the field is dictated into, or its last words are being
    // written down, so the panel stays until they are in it.
    talking?: boolean;
  } = $props();

  // Made again for each brief, and read once: the last words said may come
  // after the field went, when the props already name another brief.
  const on = untrack(() => ({ brief, network }));
  let note = $state<Note>();
  $effect(() => {
    talking = note?.talking() ?? false;
  });
  onMount(() => {
    const gone = preview.waitsFor(() => note?.settled() ?? Promise.resolve(true));
    return () => {
      gone();
      talking = false;
    };
  });
</script>

<Note
  bind:this={note}
  value={words}
  waits={preview.coming(on.brief, on.network)}
  broke={() => preview.cut(on.brief)}
  label={`The words of the post on ${network}`}
  placeholder="The words before come back"
  save={(text) => preview.reword(on.brief, on.network, text)}
  done={() => Promise.resolve()}
  track={(kept) => preview.waitFor(kept)}
/>
