<script lang="ts">
  // Briefs, the archive: every brief that went out, or waits in Kit as a
  // draft, the newest first, with its date, its link on the web, the
  // stories in it, how the default selection agreed with what went out,
  // the note on the brief as a whole with Dictate in its corner, and the
  // acts done in it, see the spec's Briefs and Looking back. A brief on
  // its way is read from Kit as the page opens, so it says Sent once Kit
  // has sent it, see briefing.go.
  //
  // What a brief says is data-private, so the log names the controls
  // here by their labels alone, see docs/LOGGING.md.
  import Empty from "../components/Empty.svelte";
  import Note from "../components/Note.svelte";
  import { onMount } from "svelte";
  import { api, errorText, onBriefs, type PastBrief } from "../lib/api";
  import { agreeWords, stepWords } from "../lib/brief";
  import { actWords, day } from "../lib/today";
  import { toasts } from "../lib/toast.svelte";

  // The list at once, and again when a brief on its way was read from
  // Kit, see Briefs in cmd/ethertimes-app/briefing.go.
  let briefs = $state<PastBrief[] | null>(null);
  let told = false;
  onMount(() =>
    onBriefs((b) => {
      told = true;
      briefs = b;
    }),
  );
  api
    .briefs()
    .then((b) => {
      if (!told) briefs = b;
    })
    .catch((e) => {
      briefs = [];
      toasts.say("briefs", errorText(e), { report: true });
    });

  // The acts of a brief are folded until asked for, the ones with a note
  // first in what the fold says.
  let open = $state<string[]>([]);
  const toggle = (id: string) => (open = open.includes(id) ? open.filter((o) => o !== id) : [...open, id]);

  function link(id: string) {
    api.openBriefLink(id).catch((e) => toasts.say("briefs", errorText(e), { report: true }));
  }

  const long = (at: string) => {
    const d = new Date(at);
    return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric" });
  };
</script>

{#if briefs && briefs.length === 0}
  <Empty head="No briefs yet" line="Every brief that goes out will be kept here, with its stories and its link." />
{:else if briefs}
  <div class="page" data-private>
    <div class="list">
      {#each briefs as b (b.id)}
        <article class="brief" aria-label={b.title}>
          <div class="top">
            <span class="when">{long(b.day)} · {stepWords(b.step)}</span>
            {#if b.link}
              <button class="link" title="Open the brief on Kit's page of past briefs, in the browser" onclick={() => link(b.id)}>On the web</button>
            {/if}
          </div>
          <h2 class="title">{b.title}</h2>
          {#if b.headlines.length > 0}
            <ol class="stories">
              {#each b.headlines as h, i (i)}<li>{h}</li>{/each}
            </ol>
          {/if}
          {#if agreeWords(b)}<p class="agree">{agreeWords(b)}</p>{/if}
          <Note
            value={b.note}
            label="Note on the brief"
            placeholder="Note on the brief as a whole. Say or type what to keep or change"
            save={(text) => api.briefNote(b.id, text)}
            done={() => api.briefNoteDone(b.id)}
          />
          {#if b.acts.length > 0}
            <button class="item fold" aria-expanded={open.includes(b.id)} onclick={() => toggle(b.id)}>
              <span>{b.acts.length === 1 ? "1 act" : `${b.acts.length} acts`}</span>
              <span class="chev" aria-hidden="true">›</span>
            </button>
            {#if open.includes(b.id)}
              <ul class="acts">
                {#each b.acts as a, i (i)}
                  <li>
                    <span class="num muted">{day(a.at)}</span>
                    {actWords(a.act)}{a.headline ? `, ${a.headline}` : ""}{a.note ? `: ${a.note}` : ""}
                  </li>
                {/each}
              </ul>
            {/if}
          {/if}
        </article>
      {/each}
    </div>
  </div>
{/if}

<style>
  .page {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: var(--edge);
  }

  /* The briefs side by side as the window grows, each a card as wide as
     its share, see Room that is there is used. */
  .list {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
    gap: var(--gap);
    align-items: start;
  }

  .brief {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 18px;
    border: var(--line-w) solid var(--line);
    border-radius: 10px;
    background: var(--ink-2);
    min-width: 0;
  }

  .top {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    font-size: var(--size-s);
    color: var(--muted);
  }

  .title {
    margin: 0;
    font-family: var(--serif);
    font-size: var(--size-l);
    line-height: 21px;
    font-weight: 700;
    overflow-wrap: anywhere;
  }

  .stories {
    margin: 0;
    padding-left: 20px;
    display: flex;
    flex-direction: column;
    gap: 2px;
    line-height: 19px;
  }

  .agree {
    margin: 0;
    font-size: var(--size-s);
    color: var(--muted);
  }

  /* The acts, folded to one row as Today folds Left out. */
  .fold {
    display: flex;
    justify-content: space-between;
    width: 100%;
    height: auto;
    padding: 8px 0 0;
    border: 0;
    border-radius: 0;
    box-shadow: inset 0 var(--line-w) var(--line);
    background: transparent;
    font-size: 11px;
    line-height: 16px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }

  .chev {
    display: inline-block;
    transition: transform 120ms ease-out;
  }

  .fold[aria-expanded="true"] .chev {
    transform: rotate(90deg);
  }

  .acts {
    margin: 0;
    padding: 0;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--size-s);
    line-height: 17px;
  }
</style>
