<script lang="ts">
  // The preview of the email, in the pane in place of a story, as the
  // mockup's Today with the preview draws it, see the spec's Today:
  // Preview shows the email in the same place. What it shows is the very
  // HTML Kit sends, made from the brief's Markdown, see internal/brief,
  // so the preview equals what goes out. It is drawn as a mail app draws
  // an email, on its own white page, in a frame that runs nothing.
  //
  // Over it the title and the opening line, typed into where they stand,
  // the brief's own while the field is empty, and the checks that fail.
  // Its head holds Send a test, which sends it to the test tag in Kit
  // only, see Settings.
  //
  // Everything here is what the brief says, so the pane is data-private.
  import { onMount } from "svelte";
  import { api, errorText } from "../lib/api";
  import { failing, kindWords, stepWords } from "../lib/brief";
  import { preview } from "../lib/preview.svelte";
  import { afterRest } from "../lib/rest";
  import { today } from "../lib/today.svelte";
  import { toasts } from "../lib/toast.svelte";
  import Icon from "./Icon.svelte";
  import Rule from "./Rule.svelte";

  onMount(() => {
    void preview.load();
  });

  const p = $derived(preview.now);
  const checks = $derived(failing(p));

  // The title and the opening line as Tim types them, kept a moment
  // after the last key and logged once the field is left, the way a
  // note is.
  let title = $state<HTMLInputElement>();
  let opening = $state<HTMLTextAreaElement>();
  let typing = false;
  let saving: number | null = null;
  let saved: Promise<unknown> = Promise.resolve();
  $effect(() => {
    if (!p || typing) return;
    if (title && title.value !== p.title_typed) title.value = p.title_typed;
    if (opening && opening.value !== p.opening_typed) opening.value = p.opening_typed;
  });
  function changed() {
    typing = true;
    if (saving) clearTimeout(saving);
    saving = afterRest(save, 300);
  }
  function save() {
    if (saving) clearTimeout(saving);
    saving = null;
    const t = title?.value.trim() ?? "";
    const o = opening?.value.trim() ?? "";
    saved = saved
      .then(() => api.retitle(t, o))
      .then(() => preview.load())
      .catch((e) => toasts.say("today", errorText(e), { report: true }));
    today.notes = saved;
  }
  function left(e: FocusEvent) {
    const to = e.relatedTarget as Node | null;
    if (to === title || to === opening || !typing) return;
    save();
    saved = saved
      .then(() => api.editDone(""))
      .catch(() => {})
      .finally(() => (typing = false));
    today.notes = saved;
  }
  function key(e: KeyboardEvent) {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      (e.currentTarget as HTMLElement).blur();
    } else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      (e.currentTarget as HTMLElement).blur();
    }
  }

  // The email on a page of its own, with the room round it a mail app
  // gives it. The frame is sandboxed with nothing allowed: no script, no
  // form, no link that leaves it.
  const page = (html: string) =>
    `<!doctype html><html><head><meta charset="utf-8"></head><body style="margin:0;padding:22px 28px;background:#ffffff">${html}</body></html>`;

  const tested = $derived(
    preview.tested ? `Test sent at ${preview.tested.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}` : "",
  );
</script>

<div class="head">
  <span class="status">Preview of the email{p?.step ? ` · ${stepWords(p.step)}` : ""}{tested ? ` · ${tested}` : ""}</span>
  <button
    disabled={preview.testing || !p}
    title="Send the brief as it is now to the test tag in Kit only, not to the subscribers. The tag is in Settings"
    onclick={() => preview.test()}>{preview.testing ? "Sending a test" : "Send a test"}<Rule on={preview.testing} /></button
  >
  <button class="quiet close" aria-label="Close" title="Close the preview. P or Escape does the same" onclick={() => today.preview(false)}>
    <Icon name="close" />
  </button>
</div>
<div class="body">
  <div class="fields">
    <input
      bind:this={title}
      class="title"
      aria-label="Title"
      placeholder={p?.title ?? "Title"}
      title="The title of the email. Empty, it is the number, the date and the top story"
      spellcheck="true"
      oninput={changed}
      onblur={left}
      onkeydown={key}
    />
    <textarea
      bind:this={opening}
      rows="2"
      aria-label="Opening line"
      placeholder={p?.opening || "The opening line, drafted once the stories are"}
      title="The line that opens the brief. Empty, it is the language model's"
      spellcheck="true"
      oninput={changed}
      onblur={left}
      onkeydown={key}
    ></textarea>
  </div>
  {#if checks.failed.length > 0 || checks.waiting.length > 0}
    <ul class="checks" aria-label="Checks">
      {#each checks.failed as f, i (i)}
        <li class="failed"><span class="kind">{kindWords(f.kind)}</span>{f.headline ? ` · ${f.headline}` : ""}: {f.says}</li>
      {/each}
      {#each checks.waiting as f, i (i)}
        <li class="waiting"><span class="kind">{kindWords(f.kind)}</span>{f.headline ? ` · ${f.headline}` : ""}: checking</li>
      {/each}
    </ul>
  {:else if p}
    <p class="passed">Every check passes</p>
  {/if}
  {#if p}
    <iframe class="email" title="The email" sandbox="" srcdoc={page(p.html)}></iframe>
  {/if}
</div>

<style>
  /* Level with the bar over the list, as the story's head is. */
  .head {
    flex: none;
    height: 44px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 12px 0 var(--edge);
    box-shadow: inset 0 -1px var(--line);
  }

  .status {
    flex: 1;
    min-width: 0;
    font-size: var(--size-s);
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .close {
    width: var(--control-h);
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--muted);
  }

  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 20px var(--edge);
  }

  .fields {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .title,
  textarea {
    box-sizing: border-box;
    width: 100%;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-2);
    color: var(--text);
    font: inherit;
  }

  .title {
    height: var(--control-h);
    padding: 0 12px;
    font-family: var(--serif);
    font-weight: 700;
  }

  textarea {
    resize: none;
    padding: 8px 12px;
    line-height: 19px;
  }

  .title::placeholder,
  textarea::placeholder {
    color: var(--muted);
  }

  .checks {
    flex: none;
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--size-s);
    line-height: 17px;
  }

  .kind {
    font-weight: 600;
  }

  .failed {
    color: var(--err);
  }

  .waiting,
  .passed {
    color: var(--muted);
  }

  .passed {
    flex: none;
    margin: 0;
    font-size: var(--size-s);
  }

  /* The email on its own white page, as a mail app shows it, whatever
     the app's theme: its colours are the email's own. It takes the rest
     of the pane and scrolls by itself. */
  .email {
    flex: 1;
    min-height: 0;
    width: 100%;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: #ffffff;
  }
</style>
