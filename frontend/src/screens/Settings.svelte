<script lang="ts">
  // The settings, in the manner of the Updates page: a few groups of
  // cards, each card one subject, each row what it is in a few words and
  // the one thing to do about it, see the spec's Settings. The keys and
  // the budgets first, since nothing is collected without them, then the
  // brief, the editor and the simulations, the models, the look and the
  // log.
  //
  // Everything saves as it is changed, the way System Settings does on the
  // Mac. There is no Save button, so there is nothing to forget to press.
  // A key is the exception: it is pasted whole and saved with Save, since
  // half a key is no key.
  import { onMount } from "svelte";
  import {
    api,
    errorText,
    languageRow,
    memorySize,
    size,
    speechRow,
    onAppLog,
    type Budget,
    type EditorSetting,
    type KeyState,
    type LogStatus,
  } from "../lib/api";
  import { models } from "../lib/downloads.svelte";
  import { shownFolder, shownPath } from "../lib/paths";
  import { reporting, reportTitle } from "../lib/reporting.svelte";
  import { afterRest } from "../lib/rest";
  import { readTheme, setTheme, type Theme } from "../lib/theme";
  import Confirm from "../components/Confirm.svelte";
  import Icon from "../components/Icon.svelte";
  import Info from "../components/Info.svelte";
  import ModelList from "../components/ModelList.svelte";
  import Pick from "../components/Pick.svelte";

  let problem = $state("");

  // The five keys, never read back: the Go side only says whether each is
  // there. What is typed for each, until Save.
  let keys = $state<KeyState[]>([]);
  let typed = $state<Record<string, string>>({});
  let refused = $state<Record<string, string>>({});
  let removingKey = $state<KeyState | null>(null);

  async function readKeys() {
    try {
      keys = await api.keys();
    } catch (err) {
      problem = errorText(err);
    }
  }

  async function saveKey(k: KeyState) {
    refused[k.kind] = "";
    try {
      await api.saveKey(k.kind, typed[k.kind] ?? "");
      typed[k.kind] = "";
    } catch (err) {
      refused[k.kind] = errorText(err);
    }
    await readKeys();
  }

  async function removeKey(k: KeyState) {
    removingKey = null;
    try {
      await api.removeKey(k.kind);
    } catch (err) {
      refused[k.kind] = errorText(err);
    }
    await readKeys();
  }

  // The settings of the brief, the editor, the simulations and the
  // budgets, each saved a moment after the hand rests, see save.
  let editor = $state<EditorSetting[]>([]);
  let budgets = $state<Budget[]>([]);
  let fieldError = $state<Record<string, string>>({});
  const timers: Record<string, number> = {};
  const SAVE_AFTER = 400;

  async function readEditor() {
    try {
      [editor, budgets] = await Promise.all([api.editorSettings(), api.budgets()]);
    } catch (err) {
      problem = errorText(err);
    }
  }

  const group = (name: EditorSetting["group"]) => editor.filter((s) => s.group === name);
  const settingOf = (key: string) => editor.find((s) => s.key === key);

  // A change goes once the hand rests, and a refusal is said at the field
  // that was typed wrong.
  function change(s: EditorSetting, raw: string) {
    clearTimeout(timers[s.key]);
    timers[s.key] = afterRest(() => save(s, raw), SAVE_AFTER);
  }

  async function save(s: EditorSetting, raw: string) {
    try {
      await api.setEditorSetting(s.key, raw);
      fieldError[s.key] = "";
      await readEditor();
    } catch (err) {
      fieldError[s.key] = errorText(err);
    }
  }

  // What the window says of each setting, by its key, in the words of
  // Settings rather than of the file.
  const names: Record<string, string> = {
    x_monthly_budget_usd: "X",
    exa_monthly_budget_usd: "Exa",
    send_time: "Send at",
    story_count_min: "Stories, at least",
    story_count_max: "Stories, at most",
    editorial_brief: "Editorial brief",
    house_style: "House style",
    simulations: "Simulations",
    draft_variants: "Drafts of each story",
  };
  const nameOf = (s: EditorSetting) => names[s.key] ?? s.key;
  const long = (s: EditorSetting) => s.key === "editorial_brief" || s.key === "house_style";
  const dollars = (micros: number) => `$${(micros / 1_000_000).toFixed(2)}`;
  const budgetSetting = (b: Budget) => settingOf(`${b.api}_monthly_budget_usd`);

  // The models, as the Go side last said them, see lib/downloads.svelte.ts.
  const known = $derived(models.state);
  const home = $derived(known?.home ?? "");
  const modelsFolder = $derived(shownFolder(known?.modelsDir ?? "", home));
  const languageRows = $derived((known?.language ?? []).map((m) => languageRow(m, true)));
  const speechRows = $derived((known?.speech ?? []).map(speechRow));

  async function modelsChanged() {
    try {
      await models.read();
    } catch (err) {
      problem = errorText(err);
    }
  }

  async function use(name: string) {
    await api.useLanguageModel(name);
  }

  // The theme, a choice of the view, see lib/theme.ts.
  let theme = $state<Theme>(readTheme());
  const themes = [
    { value: "system", label: "As the system" },
    { value: "light", label: "Light" },
    { value: "dark", label: "Dark" },
  ];

  // The app's log, kept up to date while Settings is open, so it says
  // what the log holds now and the last toasts with it.
  let appLog = $state<LogStatus>({ path: "", files: 0, bytes: 0, lines: 0, toasts: [] });
  let removingLog = $state(false);
  const logFolder = $derived(appLog.path.replace(/[\\/][^\\/]*$/, ""));
  const plural = (n: number, one: string, many: string) => `${n.toLocaleString("en")} ${n === 1 ? one : many}`;
  const when = (at: number) =>
    new Date(at).toLocaleString("en", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", hour12: false });

  async function readLog() {
    try {
      appLog = await api.appLog();
    } catch (err) {
      problem = errorText(err);
    }
  }

  async function removeLog() {
    removingLog = false;
    try {
      appLog = await api.removeAppLog();
    } catch (err) {
      problem = errorText(err);
    }
  }

  async function showLog() {
    try {
      await api.showAppLog();
    } catch (err) {
      problem = errorText(err);
    }
  }

  onMount(() => {
    readKeys();
    readEditor();
    modelsChanged();
    const noLog = onAppLog((st) => (appLog = st));
    readLog();
    api.watchAppLog(true).catch(() => {});
    return () => {
      noLog();
      api.watchAppLog(false).catch(() => {});
    };
  });
</script>

<section class="scroll">
  <div class="page">
    {#if problem}<p class="error selectable">{problem}</p>{/if}

    <div class="group asks">
      <div class="headrow">
        <h2>Keys</h2>
        <span class="ask">
          <Info label="About the keys" side="left">
            Each key is kept in a file of its own beside the app's settings, which only you can
            read, and is never shown again once saved. A key in the environment counts as well,
            until one is saved here.
          </Info>
        </span>
      </div>
      <div class="card">
        {#each keys as k (k.kind)}
          <div class="item">
            <span class="mark" class:ok={k.saved} aria-hidden="true">
              {#if k.saved}<Icon name="check" />{:else}<span class="dot off"></span>{/if}
            </span>
            <div class="words">
              <span class="head">{k.title}</span>
              {#if refused[k.kind]}
                <span class="small error selectable">{refused[k.kind]}</span>
              {:else}
                <span class="small muted line" title={k.saved ? undefined : `From ${k.where}`}>{k.saved ? "Saved" : "Not saved"}</span>
              {/if}
            </div>
            {#if k.saved}
              <button
                class="quiet danger bin"
                title="Remove the key from this Mac"
                aria-label="Remove the {k.title}"
                aria-haspopup="dialog"
                onclick={() => (removingKey = k)}
              >
                <Icon name="trash" />
              </button>
            {:else}
              <input
                type="password"
                class="key"
                placeholder="Paste the key"
                aria-label={k.title}
                bind:value={typed[k.kind]}
                onkeydown={(e) => e.key === "Enter" && saveKey(k)}
              />
              <button class="act" disabled={!typed[k.kind]?.trim()} onclick={() => saveKey(k)}>Save</button>
            {/if}
          </div>
        {/each}
      </div>
    </div>

    <div class="group asks">
      <div class="headrow">
        <h2>Budgets</h2>
        <span class="ask">
          <Info label="About the budgets" side="left">
            What each paid API may spend in a month, in US dollars. Once it is spent, collecting
            stops asking that API until the month turns, in Berlin.
          </Info>
        </span>
      </div>
      <div class="card">
        {#each budgets as b (b.api)}
          {@const s = budgetSetting(b)}
          <div class="item">
            <div class="words">
              <span class="head">{b.api === "x" ? "X" : "Exa"}</span>
              <span class="small muted num">{dollars(b.spent_micros)} spent this month</span>
              {#if s && fieldError[s.key]}<span class="small error">{fieldError[s.key]}</span>{/if}
            </div>
            {#if s}
              <label class="field num">
                <span class="muted">$</span>
                <input
                  type="number"
                  min={s.min ?? 0}
                  value={s.value as number}
                  aria-label="Monthly budget for {b.api === 'x' ? 'X' : 'Exa'}, in dollars"
                  oninput={(e) => change(s, e.currentTarget.value)}
                />
              </label>
            {/if}
          </div>
        {/each}
      </div>
    </div>

    {#each [{ name: "brief", head: "The brief" }, { name: "editor", head: "The editor" }, { name: "simulations", head: "Simulations" }] as g (g.name)}
      {@const rows = group(g.name as EditorSetting["group"])}
      {#if rows.length}
        <div class="group">
          <h2>{g.head}</h2>
          <div class="card">
            {#each rows as s (s.key)}
              <div class="item" class:tall={long(s)}>
                <div class="words">
                  <span class="head" title={s.description}>{nameOf(s)}</span>
                  {#if fieldError[s.key]}
                    <span class="small error">{fieldError[s.key]}</span>
                  {/if}
                  {#if long(s)}
                    <textarea
                      rows="5"
                      value={s.value as string}
                      aria-label={nameOf(s)}
                      oninput={(e) => change(s, e.currentTarget.value)}
                    ></textarea>
                  {/if}
                </div>
                {#if !long(s)}
                  <input
                    class="num"
                    type={s.kind === "number" ? "number" : "text"}
                    min={s.min}
                    value={s.value as string | number}
                    aria-label={nameOf(s)}
                    oninput={(e) => change(s, e.currentTarget.value)}
                  />
                {/if}
              </div>
            {/each}
          </div>
        </div>
      {/if}
    {/each}

    <div class="group asks">
      <div class="headrow">
        <h2>Language model</h2>
        <span class="ask">
          <Info label="About the language model" side="left">
            A language model on this Mac judges every story, runs the simulations and drafts the
            brief. Nothing is sent to a paid model. It runs from memory, and this Mac has
            {(known?.memory ?? 0) > 0 ? memorySize(known?.memory ?? 0) : "not said how much"}. A model
            is downloaded once from its source into <b>{modelsFolder}</b>.
          </Info>
        </span>
      </div>
      {#if known && !known.hasServer}
        <p class="small error">llama-server, which runs the model, is missing. Installing the app again brings it back.</p>
      {/if}
      <ModelList
        models={languageRows}
        kind="language"
        oninstall={api.installLanguageModel}
        oncancel={() => api.cancelDownload("language")}
        onchange={modelsChanged}
        onremove={api.removeLanguageModel}
        onuse={use}
      />
    </div>

    <div class="group asks">
      <div class="headrow">
        <h2>Speech model</h2>
        <span class="ask">
          <Info label="About the speech model" side="left">
            Dictate hears with it, on this Mac, and nothing you say is sent anywhere. It is
            downloaded once from its source into <b>{modelsFolder}</b>.
          </Info>
        </span>
      </div>
      <ModelList
        models={speechRows}
        kind="speech"
        oninstall={api.installSpeechModel}
        oncancel={() => api.cancelDownload("speech")}
        onchange={modelsChanged}
        onremove={api.removeSpeechModel}
        removeSays="Dictate needs one, and is off until it is back."
      />
    </div>

    <div class="group">
      <h2>Appearance</h2>
      <div class="card">
        <div class="item">
          <div class="words">
            <span class="head">Theme</span>
          </div>
          <Pick
            value={theme}
            options={themes}
            label="Theme"
            title="Light, dark, or as the system is"
            align="right"
            fit
            onpick={(v) => {
              theme = v as Theme;
              setTheme(theme);
            }}
          />
        </div>
      </div>
    </div>

    <!-- The app's log, which a report of a problem carries. It lists the
         last toasts the app showed, so one that ran out unread can still
         be read and reported. -->
    <div class="group">
      <h2>Logs</h2>
      <div class="card">
        <div class="item">
          <div class="words">
            {#if appLog.path}
              <span class="head num">
                {plural(appLog.files, "file", "files")}, {size(appLog.bytes) || "empty"}, {plural(appLog.lines, "line", "lines")}
              </span>
              <span class="small muted selectable path">{shownPath(appLog.path, home)}</span>
            {:else}
              <span class="head">Nothing written yet</span>
            {/if}
          </div>
          <button
            class="quiet bin"
            disabled={!appLog.path}
            title="Show in folder"
            aria-label="Show the app's log in folder"
            onclick={showLog}
          >
            <Icon name="folder" />
          </button>
          <button
            class="quiet danger bin"
            disabled={!appLog.path}
            title="Remove the log, the older files too"
            aria-label="Remove the app's log"
            aria-haspopup="dialog"
            onclick={() => (removingLog = true)}
          >
            <Icon name="trash" />
          </button>
        </div>
        {#each appLog.toasts ?? [] as t, i (i)}
          <div class="item logged">
            <span class="mark err" aria-hidden="true"><Icon name="warn" /></span>
            <div class="words">
              <span class="selectable">{t.text}</span>
              <span class="small muted num">{when(t.at)}</span>
            </div>
            <button
              class="act report"
              disabled={reporting.open}
              title={reportTitle()}
              onclick={() => api.reportAbout(t.text).catch((err) => (problem = errorText(err)))}>Report</button
            >
          </div>
        {/each}
      </div>
    </div>
  </div>

  {#if removingKey}
    {@const k = removingKey}
    <Confirm title="Remove the {k.title}?" oncancel={() => (removingKey = null)}>
      <p>
        Its file leaves this Mac, and the key is not kept anywhere else by the app. Using it again
        means pasting it again from {k.where}.
      </p>
      {#snippet actions()}
        <button onclick={() => (removingKey = null)}>Cancel</button>
        <button class="danger" onclick={() => removeKey(k)}>Remove</button>
      {/snippet}
    </Confirm>
  {/if}

  {#if removingLog}
    <Confirm title="Remove the app's log?" oncancel={() => (removingLog = false)}>
      <p>
        Every file of the log in <b>{logFolder}</b> goes, the older ones too, and nothing else in that
        folder. The app starts a new log with its next line. This cannot be taken back.
      </p>
      {#snippet actions()}
        <button onclick={() => (removingLog = false)}>Cancel</button>
        <button class="danger" onclick={removeLog}>Remove them</button>
      {/snippet}
    </Confirm>
  {/if}
</section>

<style>
  /* The page scrolls as a whole, so its scroll bar is at the edge of the
     app. What is on it keeps to a width that reads, in the middle, the
     same width as the Updates page. */
  section {
    flex: 1;
    min-height: 0;
    width: 100%;
  }

  .page {
    display: flex;
    flex-direction: column;
    /* Between two subjects, which is further than between two cards of
       one subject, so the groups read as groups. */
    gap: var(--edge);
    max-width: 880px;
    margin: 0 auto;
    padding: var(--gap) var(--edge) var(--edge);
  }

  .group {
    display: flex;
    flex-direction: column;
    gap: var(--gap);
  }

  /* The head of a group, with the mark that explains the group at its
     right end, which is the group's top right corner. */
  .headrow {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .headrow .ask {
    align-self: flex-start;
    margin: 1px 1px 0 0;
  }

  h2 {
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  .act {
    flex: none;
  }

  /* A list at the end of a row is as wide as what it says, see fit in
     Pick, and hangs from the card's right edge, the way the models' lists
     do in ModelCard.svelte. As wide as the row, the theme's list ran
     across the whole card under the word Theme. */
  .card :global(button.pick) {
    width: max-content;
    flex: none;
  }

  .path {
    overflow-wrap: anywhere;
  }

  /* A line under a name is one line, cut short with the whole of it in
     its title, so a card does not move as a button arrives beside it. */
  .line {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* The field a key is pasted into, as wide as a key reads. */
  .key {
    flex: 0 1 240px;
    min-width: 0;
  }

  /* A budget in dollars, the sign before the number. */
  .field {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }

  .item input[type="number"] {
    width: 96px;
    flex: none;
  }

  .item input[type="text"] {
    width: 96px;
    flex: none;
  }

  /* The editorial brief and the house style are read whole, under their
     names, as wide as the card. */
  .item.tall .words {
    flex: 1;
  }

  textarea {
    width: 100%;
    margin-top: 6px;
    padding: 8px var(--control-pad);
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-s);
    background: var(--ink-0);
    color: var(--text);
    font: inherit;
    resize: vertical;
  }

  /* A toast in the log offers Report while the pointer is on its row or
     the keyboard is on the button, and stands invisible in its place
     otherwise, so the row does not move as it comes. */
  .logged .report {
    opacity: 0;
  }
  .logged:hover .report,
  .logged .report:focus-visible {
    opacity: 1;
  }
  .logged:hover .report:disabled {
    opacity: var(--dimmed);
  }
</style>
