<script lang="ts">
  // The settings, in the manner of the Updates page: a few groups of
  // cards, each card one subject, each row what it is in a few words and
  // the one thing to do about it, see the spec's Settings. The keys and
  // the budgets first, since nothing is collected without them, then the
  // brief and the editor, the models, the look, the
  // shortcuts and the log.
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
    embeddingRow,
    speechRow,
    onAppLog,
    onKeys,
    type Budget,
    type EditorSetting,
    type KeyState,
    type LogStatus,
    type LinksChoices,
    type LinksWhere,
  } from "../lib/api";
  import { Install } from "../lib/install.svelte";
  import { embeddingOptions, embeddingStanding, languageOptions, languageStanding, speechOptions, speechStanding } from "../lib/standing";
  import { models } from "../lib/downloads.svelte";
  import { shownFolder, shownPath } from "../lib/paths";
  import { reporting } from "../lib/reporting.svelte";
  import { afterRest } from "../lib/rest";
  import { keyLine } from "../lib/apikeys";
  import { onePress } from "../lib/press";
  import { sentence } from "../lib/steps";
  import { readTheme, setTheme, type Theme } from "../lib/theme";
  import { ALLOW, linksChosen, linksFoot, linksOptions, linksSay, whereOf } from "../lib/links";
  import Confirm from "../components/Confirm.svelte";
  import Icon from "../components/Icon.svelte";
  import Rule from "../components/Rule.svelte";
  import Info from "../components/Info.svelte";
  import ModelCard from "../components/ModelCard.svelte";
  import Pick from "../components/Pick.svelte";
  import Shortcuts from "../components/Shortcuts.svelte";
  import Switch from "../components/Switch.svelte";
  import Choices from "../components/Choices.svelte";
  import Marked from "../components/Marked.svelte";
  import SearchField from "../components/SearchField.svelte";
  import { marksOf, search, shortcutRows, type SearchArea } from "../lib/settingsearch";
  import { giveSought } from "../lib/sought";
  import { asleep, findKey, keysElsewhere } from "../lib/keys";
  import { keymap } from "../lib/keymap.svelte";

  let problem = $state("");

  // The keys, never read back: the Go side only says whether each is
  // there. What is typed for each, until Save or Connect.
  let keys = $state<KeyState[]>([]);
  let typed = $state<Record<string, string>>({});
  let refused = $state<Record<string, string>>({});
  let removingKey = $state<KeyState | null>(null);

  async function readKeys() {
    try {
      keys = await api.keys();
    } catch (err) {
      problem = sentence(errorText(err));
    }
  }

  // The key being saved, whose Save says Saving with the rule along its
  // foot until it is.
  let savingKey = $state("");
  async function saveKey(k: KeyState) {
    refused[k.kind] = "";
    savingKey = k.kind;
    try {
      await api.saveKey(k.kind, typed[k.kind] ?? "");
      typed[k.kind] = "";
    } catch (err) {
      refused[k.kind] = sentence(errorText(err));
    }
    await readKeys();
    savingKey = "";
  }

  // The sign-in to X under way: Connect says Connecting with the rule
  // along its foot until X sends Tim back, and pressed again calls it
  // off. The Go side says whether one waits, so Settings opened again
  // meanwhile shows it too, and pressed covers the frames before it says
  // so, since a click shows at once. The second click of a double click
  // is no press again, see lib/press.ts.
  let pressed = $state(false);
  const connecting = (k: KeyState) => pressed || !!k.connecting;
  async function connectX(k: KeyState) {
    if (connecting(k)) {
      void api.cancelConnectX();
      return;
    }
    refused[k.kind] = "";
    pressed = true;
    try {
      await api.connectX(typed[k.kind] ?? "");
      typed[k.kind] = "";
    } catch (err) {
      refused[k.kind] = sentence(errorText(err));
    }
    await readKeys();
    pressed = false;
  }

  async function removeKey(k: KeyState) {
    removingKey = null;
    try {
      await api.removeKey(k.kind);
    } catch (err) {
      refused[k.kind] = sentence(errorText(err));
    }
    await readKeys();
  }

  // The settings of the brief, the editor and the budgets, each saved a moment after the hand rests, see save.
  let editor = $state<EditorSetting[]>([]);
  let budgets = $state<Budget[]>([]);
  let fieldError = $state<Record<string, string>>({});
  const timers: Record<string, number> = {};
  const SAVE_AFTER = 400;

  async function readEditor() {
    try {
      [editor, budgets] = await Promise.all([api.editorSettings(), api.budgets()]);
    } catch (err) {
      problem = sentence(errorText(err));
    }
  }

  const settingOf = (key: string) => editor.find((s) => s.key === key);
  const group = (name: EditorSetting["group"]) => editor.filter((s) => s.group === name);

  // The places Publish sends the brief to, a tile for each, as Tim chose
  // on 18 December 2026: its switch, what it sends, whether it is ready,
  // and the one setting it needs, right on the tile. Publish goes to
  // every place switched on.
  const xKey = $derived(keys.find((k) => k.kind === "x-posting"));
  const places = $derived([
    {
      name: "Kit",
      on: settingOf("publish_kit"),
      what: "Emails every subscriber",
      ready: keys.some((k) => k.kind === "kit" && k.saved),
      readyText: "Key saved",
      needs: "Needs its API key, under Keys",
      field: settingOf("kit_test_tag"),
    },
    {
      name: "Substack",
      on: settingOf("publish_substack"),
      what: "Emails your Substack readers, by copy and paste",
      ready: ((settingOf("substack_address")?.value as string) ?? "").trim() !== "",
      readyText: "Ready",
      needs: "Needs its address",
      field: settingOf("substack_address"),
    },
    {
      name: "X",
      on: settingOf("publish_x"),
      what: "Posts the brief as a thread, a post for each story",
      ready: !!xKey?.saved,
      readyText: xKey ? keyLine(xKey) : "",
      needs: "Needs connecting, under Keys",
      field: undefined,
    },
    {
      // Off until Tim has the account, as he asked on 19 December 2026.
      name: "Farcaster",
      on: settingOf("publish_farcaster"),
      what: "Casts the brief as a thread, a cast for each story",
      ready: keys.some((k) => k.kind === "neynar" && k.saved) && keys.some((k) => k.kind === "farcaster-signer" && k.saved),
      readyText: "Ready",
      needs: "Needs the Neynar key and its signer, under Keys",
      field: settingOf("farcaster_channel"),
    },
  ]);

  // A change goes once the hand rests, and a refusal is said at the field
  // that was typed wrong.
  function change(s: EditorSetting, raw: string) {
    typedNow[s.key] = raw;
    clearTimeout(timers[s.key]);
    timers[s.key] = afterRest(() => save(s, raw), SAVE_AFTER);
  }

  // What is typed into the field of each setting and not saved yet, or
  // refused.
  let typedNow = $state<Record<string, string | undefined>>({});

  // One save goes after the other, so neither what is kept nor what is
  // read back is ever older than what was saved last.
  let saving: Promise<void> = Promise.resolve();
  function save(s: EditorSetting, raw: string) {
    saving = saving.then(async () => {
      try {
        await api.setEditorSetting(s.key, raw);
        fieldError[s.key] = "";
        await readEditor();
        if (typedNow[s.key] === raw) typedNow[s.key] = undefined;
      } catch (err) {
        fieldError[s.key] = sentence(errorText(err));
      }
    });
    return saving;
  }

  // holds puts a setting in its field, but never over a hand: a field with
  // the keyboard in it, or with words typed that are not saved yet, keeps
  // them, and shows what Go made of them once it is left, issue 500. A
  // field a search took away comes back with them too.
  type Field = HTMLInputElement | HTMLTextAreaElement;
  function holds(el: Field, given: EditorSetting) {
    let s = $state.raw(given);
    el.value = typedNow[given.key] ?? String(given.value ?? "");
    const put = () => {
      const [kept, unsaved] = [String(s.value ?? ""), typedNow[s.key] !== undefined];
      if (!unsaved && document.activeElement !== el && el.value !== kept) el.value = kept;
    };
    $effect(put);
    $effect(() => {
      el.addEventListener("blur", put);
      return () => el.removeEventListener("blur", put);
    });
    return { update: (next: EditorSetting) => void (s = next) };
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
    house_style: "Writing style",
    reader_knows: "Reader knows",
    house_words: "House words",
    research_questions: "Research questions",
    draft_variants: "Drafts of each story",
    reading_seconds: "Reading time, at most",
    blurb_words: "Blurb words",
    substack_address: "Substack address",
    kit_test_tag: "Test tag in Kit",
    farcaster_channel: "Channel on Farcaster",
    subject: "Subject",
    masthead: "Heading at the top",
    dateline: "Line under the heading",
    footer: "Footer",
  };
  const nameOf = (s: EditorSetting) => names[s.key] ?? s.key;
  const long = (s: EditorSetting) => s.key === "editorial_brief" || s.key === "house_style" || s.key === "reader_knows" || s.key === "house_words" || s.key === "research_questions" || s.key === "footer";
  // The parts of the newsletter that are one line, read whole under their
  // names like the long ones, as the mockup's The email draws them.
  const line = (s: EditorSetting) => s.key === "subject" || s.key === "masthead" || s.key === "dateline";
  const dollars = (micros: number) => `$${(micros / 1_000_000).toFixed(2)}`;
  const budgetSetting = (b: Budget) => settingOf(`${b.api}_monthly_budget_usd`);

  // The models, as the Go side last said them, see lib/downloads.svelte.ts.
  // Each kind is one card, ModelCard.svelte, the way the video app this
  // one began as shows them: the choice in one list, Download beside it
  // while the one chosen is not here, and the models on this Mac folded
  // under it.
  const known = $derived(models.state);
  const home = $derived(known?.home ?? "");
  const modelsFolder = $derived(shownFolder(known?.modelsDir ?? "", home));
  const language = $derived(known?.language ?? []);
  const speech = $derived(known?.speech ?? []);

  async function modelsChanged() {
    try {
      await models.read();
    } catch (err) {
      problem = sentence(errorText(err));
    }
  }

  // Choosing a model chooses it, whether it is on this Mac or not. One
  // that is not here yet is the choice all the same, and it cannot judge
  // until it is downloaded, which is a step of its own: a download of
  // gigabytes starts when Download is pressed, never as a side effect of
  // looking through a list. What was just chosen is the one in use from
  // the click on, until the Go side's answer is read, so the list, the
  // mark, the line and Download all change in the frame of the click.
  let choosing = $state("");
  const inUse = $derived(language.find((m) => (choosing ? m.name === choosing : m.inUse)));
  const languageInstall = new Install("language");
  // Whatever is being downloaded, even one started before this page
  // opened, is this page's to show.
  const fetchingModel = $derived(
    languageInstall.running
      ? language.find((m) => m.name === languageInstall.running?.name)
      : languageInstall.starting
        ? inUse
        : undefined,
  );
  const languageLine = $derived(
    languageStanding({
      rest: inUse?.standing,
      inUse,
      fetching: fetchingModel,
      progress: languageInstall.running,
      failed: languageInstall.failed,
    }),
  );

  async function pickLanguage(name: string) {
    languageInstall.failed = "";
    choosing = name;
    try {
      await api.useLanguageModel(name);
    } catch (err) {
      problem = sentence(errorText(err));
    }
    await modelsChanged();
    choosing = "";
  }

  function downloadLanguage() {
    const m = inUse;
    if (m && !m.installed) languageInstall.start(() => api.installLanguageModel(m.name));
  }

  // The models on this Mac, folded under the choice. Here, what it needs
  // is said by the one it is, and which one it is matters more.
  const languageRows = $derived(
    language
      .filter((m) => m.installed)
      .map((m) => ({
        ...languageRow(m),
        memory: m.inUse ? "Judges and writes now" : languageRow(m).memory,
        note: "",
        warn: false,
      })),
  );
  const languageRoom = $derived(size(language.filter((m) => m.installed).reduce((sum, m) => sum + m.download, 0)));

  // The speech model, in the shape of the language model: one list of the
  // speech models, each with its size, Download beside it when the one in
  // use is not here, and the models on this Mac folded under it. There is
  // one speech model today, so the list holds one.
  const speechInUse = $derived(speech.find((m) => m.inUse));
  const speechInstall = new Install("speech");
  function downloadSpeech() {
    const m = speechInUse;
    if (m && !m.installed) speechInstall.start(() => api.installSpeechModel(m.name));
  }
  // Choosing the speech model in the list is choosing the one the app
  // installs, so a folder named by hand before gives way to it.
  async function pickSpeech() {
    speechInstall.failed = "";
    try {
      const set = await api.getSettings();
      if (set.asrModel) await api.saveSettings({ asrModel: "" });
    } catch (err) {
      problem = sentence(errorText(err));
    }
    await modelsChanged();
  }
  const speechLine = $derived(
    speechStanding(
      speechInUse,
      { progress: speechInstall.running, running: !!speechInstall.running, starting: speechInstall.starting, failed: speechInstall.failed },
      (path) => shownPath(path, home),
    ),
  );
  const speechRows = $derived(speech.filter((m) => m.installed).map(speechRow));
  const speechRoom = $derived(size(speech.filter((m) => m.installed).reduce((sum, m) => sum + m.unpacked, 0)));

  // The embedding model, in the shape of the speech model: one model,
  // Download beside it while it is not here, folded under it once it is.
  const embedding = $derived(known?.embedding ?? []);
  const embeddingModel = $derived(embedding[0]);
  const embeddingInstall = new Install("embedding");
  function downloadEmbedding() {
    const m = embeddingModel;
    if (m && !m.installed) embeddingInstall.start(() => api.installEmbeddingModel(m.name));
  }
  const embeddingLine = $derived(
    embeddingStanding(embeddingModel, {
      progress: embeddingInstall.running,
      running: !!embeddingInstall.running,
      starting: embeddingInstall.starting,
      failed: embeddingInstall.failed,
    }),
  );
  const embeddingRows = $derived(embedding.filter((m) => m.installed).map(embeddingRow));
  const embeddingRoom = $derived(size(embedding.filter((m) => m.installed).reduce((sum, m) => sum + m.download, 0)));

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
      problem = sentence(errorText(err));
    }
  }

  async function removeLog() {
    removingLog = false;
    try {
      appLog = await api.removeAppLog();
    } catch (err) {
      problem = sentence(errorText(err));
    }
  }

  async function showLog() {
    try {
      await api.showAppLog();
    } catch (err) {
      problem = sentence(errorText(err));
    }
  }

  // The browser profile every link opens in, a source, an item, a link
  // in the email, ported from Speaker Trail's LinkedinRow. The browsers
  // are read only as the list opens, since their files are not the app's,
  // so a profile made since shows up. A pick saves at once.
  let links = $state<LinksWhere | null>(null);
  let linksError = $state("");
  let linksRead = $state<LinksChoices | null>(null);
  const profiles = $derived(linksOptions(links, linksRead));
  const profile = $derived(linksChosen(links, linksRead));

  async function readLinks() {
    try {
      links = await api.linksOpen();
    } catch (err) {
      linksError = sentence(errorText(err));
    }
  }

  async function readProfiles() {
    linksError = "";
    // A profile picked while the browsers are read is newer than what the
    // read says of the one before it.
    const before = links;
    try {
      const read = await api.linksChoices();
      if (links === before) links = read.where;
      else read.gone = false;
      linksRead = read;
    } catch (err) {
      linksError = sentence(errorText(err));
    }
  }

  async function chooseLinks(v: string) {
    linksError = "";
    try {
      if (v === ALLOW) return await api.allowBrowsers();
      const at = whereOf(v);
      if (!at) return;
      const [app, folder] = at;
      links = await api.setLinksOpen(app, folder);
      if (linksRead) linksRead.gone = false;
    } catch (err) {
      linksError = sentence(errorText(err));
    }
  }

  // The search over the page, as Chrome searches its settings, which Tim
  // asked for on 18 December 2026: only the areas and rows that answer
  // what was typed show, with its letters marked, see
  // lib/settingsearch.ts. What the info marks explain is searched too, so
  // each is written here once, as words, and drawn from these.
  let sought = $state("");
  let field = $state<HTMLInputElement>();
  let here = $state<HTMLElement>();

  type Part = { text: string; bold?: boolean };
  // What is searched of a note: its words, not the names in bold, a
  // folder like ~/.ethertimes/models above all, whose letters would find
  // time in every model's note.
  const plain = (parts: Part[]) =>
    parts
      .filter((p) => !p.bold)
      .map((p) => p.text)
      .join("");
  const keysNote = $derived<Part[]>([
    {
      text: "Each key is kept in a file of its own beside the app's settings, which only you can read, and is never shown again once saved. A key in the environment counts as well, until one is saved here.",
    },
    ...keys.flatMap((k) => [{ text: "\n" }, { text: k.title, bold: true }, { text: `: made at ${k.where}.` }]),
  ]);
  const budgetsNote: Part[] = [
    {
      text: "What each paid API may spend in a month, in US dollars. Once it is spent, collecting stops asking that API until the month turns, in Berlin.",
    },
  ];
  const languageNote = $derived<Part[]>([
    {
      text: `A language model on this Mac judges every story and writes the brief. Nothing is sent to a paid model. It runs from memory, and this Mac has ${(known?.memory ?? 0) > 0 ? memorySize(known?.memory ?? 0) : "not said how much"}. A model is downloaded once from its source into `,
    },
    { text: modelsFolder, bold: true },
    { text: "." },
  ]);
  const embeddingNote = $derived<Part[]>([
    {
      text: "A small model on this Mac that says which items tell the same news in other words, so Collect groups them into one story, and which are not about crypto at all, so they wait at the foot of Rejected unjudged. Without it, stories are grouped by their links, names and words alone, and nothing is set aside. It is downloaded once from its source into ",
    },
    { text: modelsFolder, bold: true },
    { text: "." },
  ]);
  const speechNote = $derived<Part[]>([
    { text: "Dictate hears with it, on this Mac, and nothing you say is sent anywhere. It is downloaded once from its source into " },
    { text: modelsFolder, bold: true },
    { text: "." },
  ]);
  const shortcutsNote: Part[] = [
    {
      text: "Click a key, then press the new one. Esc keeps the key it had. A key another shortcut had leaves that one with none. The arrow beside a key gives back the one it came with. A key in grey is the same on every Mac and does not change.",
    },
  ];
  // Only once macOS kept the app from a browser's profiles as the list
  // opened, which it does without asking.
  const linksNote = $derived<Part[] | undefined>(
    linksRead?.refused.length
      ? [
          {
            text: `macOS does not let the app read the names of your browser's profiles. ${links?.folder ? "Links still open in the profile chosen before. To choose another" : "To choose one"}, pick Open System Settings in the list, turn on your browser under The Ether Times in Files & Folders, and open the list again. Files & Folders is under Privacy & Security.`,
          },
        ]
      : undefined,
  );
  // The lines under names that more than one place reads: the row that
  // draws them, and the search.
  const spentLine = (b: (typeof budgets)[number]) => `${dollars(b.spent_micros)} spent this month`;
  const placeLine = (p: (typeof places)[number]) => (p.ready ? p.readyText : p.needs);
  const logName = $derived(
    `${plural(appLog.files, "file", "files")}, ${size(appLog.bytes) || "empty"}, ${plural(appLog.lines, "line", "lines")}`,
  );
  const labelOf = (options: { value: string; label: string }[], value: string) => options.find((o) => o.value === value)?.label;

  // The groups of the settings the store keeps, drawn from its list, so
  // a new setting is drawn and found by itself.
  const editorGroups: { name: EditorSetting["group"]; head: string }[] = [
    { name: "brief", head: "The brief" },
    { name: "editor", head: "The editor" },
  ];

  // Every area of the page and every row in it, as the search reads
  // them, in the order they are drawn. A setting of the store, a key and
  // a shortcut are found by themselves. An area or a row drawn by hand
  // below needs its entry here, under the id its markup asks found about.
  const areas = $derived<SearchArea[]>([
    { id: "keys", head: "Keys", note: plain(keysNote), rows: keys.map((k) => ({ id: k.kind, name: k.title, line: keyLine(k) })) },
    {
      id: "budgets",
      head: "Budgets",
      note: plain(budgetsNote),
      rows: budgets.map((b) => ({ id: b.api, name: b.api === "x" ? "X" : "Exa", line: spentLine(b) })),
    },
    // The places Publish sends to: a tile answers by its name, by what
    // it sends, by the words behind its mark, and by the name of its
    // field, Test tag in Kit, Substack address or Channel on Farcaster,
    // which the tile holds.
    {
      id: "publish",
      head: "Publish to",
      rows: places.flatMap((p) => [
        { id: p.name, name: p.name, note: p.on?.description, choices: [p.what], line: placeLine(p) },
        ...(p.field ? [{ id: p.field.key, name: nameOf(p.field), group: p.name }] : []),
      ]),
    },
    ...editorGroups.map((g) => ({
      id: g.name,
      head: g.head,
      rows: group(g.name).map((s) => ({ id: s.key, name: nameOf(s), note: s.description })),
    })),
    {
      id: "language",
      head: "Language model",
      note: plain(languageNote),
      rows: [
        {
          id: "model",
          name: "Judge and write with",
          choices: languageOptions(language).map((o) => o.label),
          chosen: inUse?.title,
          line: languageLine.text,
        },
      ],
    },
    {
      id: "embedding",
      head: "Embedding model",
      note: plain(embeddingNote),
      rows: [{ id: "model", name: "Group with", choices: embeddingOptions(embedding).map((o) => o.label), chosen: embeddingModel?.title, line: embeddingLine.text }],
    },
    {
      id: "speech",
      head: "Speech model",
      note: plain(speechNote),
      rows: [{ id: "model", name: "Dictate with", choices: speechOptions(speech).map((o) => o.label), chosen: speechInUse?.title, line: speechLine.text }],
    },
    {
      id: "appearance",
      head: "Appearance",
      rows: [{ id: "theme", name: "Theme", choices: themes.map((t) => t.label), chosen: labelOf(themes, theme) }],
    },
    { id: "shortcuts", head: "Shortcuts", note: plain(shortcutsNote), rows: shortcutRows() },
    {
      id: "links",
      head: "Links",
      note: linksNote && plain(linksNote),
      rows: [
        {
          id: "open",
          name: "Links open in",
          choices: profiles.filter((o) => o.value !== ALLOW).map((o) => o.label),
          chosen: labelOf(profiles, profile),
          line: linksSay(links, linksRead),
        },
      ],
    },
    { id: "logs", head: "Logs", rows: appLog.path ? [{ id: "log", name: logName, line: shownPath(appLog.path, home) }] : [] },
  ]);
  const found = $derived(search(areas, sought));
  giveSought(() => ({ typed: sought, mode: found.mode }));
  // Whether the words behind an info mark found what was typed, which
  // marks the mark, see Info.svelte.
  const lit = (note: string | undefined) => !!note && marksOf(note, sought, found.mode, "note") !== null;
  const areaNote = (id: string) => areas.find((a) => a.id === id)?.note;

  // The slash puts the keyboard in the search, as on Today and Sources,
  // or the key Settings gave Search. In the field Escape empties it, as
  // it does everywhere.
  function key(e: KeyboardEvent) {
    if (e.defaultPrevented || keysElsewhere() || asleep(here)) return;
    if (!findKey(e, keymap.chosen)) return;
    e.preventDefault();
    field?.focus();
    field?.select();
  }

  onMount(() => {
    readLinks();
    readKeys();
    const noKeys = onKeys((k) => (keys = k));
    readEditor();
    modelsChanged();
    const noLog = onAppLog((st) => (appLog = st));
    readLog();
    api.watchAppLog(true).catch(() => {});
    return () => {
      noKeys();
      noLog();
      api.watchAppLog(false).catch(() => {});
    };
  });
</script>

{#snippet note(parts: Part[])}{#each parts as p, i (i)}{#if p.text === "\n"}<br />{:else if p.bold}<b>{p.text}</b>{:else}<Marked text={p.text} kind="note" />{/if}{/each}{/snippet}

{#snippet head(id: string, text: string, label: string, parts: Part[])}
  <div class="headrow">
    <h2><Marked text={text} /></h2>
    <span class="ask" class:found={lit(areaNote(id))}>
      <Info {label} side="left" found={lit(areaNote(id))}>{@render note(parts)}</Info>
    </span>
  </div>
{/snippet}

{#snippet connect(k: KeyState, missing: boolean)}
  <button class="act" disabled={!connecting(k) && missing} onclick={onePress(() => connectX(k))}
    >{connecting(k) ? "Connecting" : "Connect"}<Rule on={connecting(k)} /></button
  >
{/snippet}

<svelte:window onkeydown={key} />

<section class="settings" aria-label="Settings" bind:this={here}>
  <!-- The search over the page, in a head that stays while the page
       scrolls, as wide as the column it searches. -->
  <div class="bar">
    <SearchField framed bind:value={sought} bind:field aria-label="Search settings" placeholder="Search settings">
      {#if found.searching}<span class="muted num count">{found.count === 1 ? "1 setting" : `${found.count} settings`}</span>{/if}
    </SearchField>
  </div>
  <div class="scroll">
  <div class="page">
    {#if problem}<p class="error selectable">{problem}</p>{/if}
    {#if found.searching && found.count === 0}
      <p class="muted nothing">No setting matches “{sought.trim()}”</p>
    {/if}

    <div class="group asks" class:gone={!found.area("keys")}>
      {@render head("keys", "Keys", "About the keys", keysNote)}
      <div class="card">
        {#each keys.filter((k) => found.row("keys", k.kind)) as k (k.kind)}
          <div class="item">
            <span class="mark" class:ok={k.saved} aria-hidden="true">
              {#if k.saved}<Icon name="check" />{:else}<span
                  class="dot off"
                ></span>{/if}
            </span>
            <div class="words">
              <span class="head"><Marked text={k.title} /></span>
              {#if refused[k.kind] || k.failed}
                <span class="small error selectable">{refused[k.kind] || k.failed}</span>
              {:else}
                <span class="small muted line"><Marked text={keyLine(k)} kind="line" /></span>
              {/if}
            </div>
            {#if k.saved}
              {#if k.again}{@render connect(k, false)}{/if}
              <button
                class="quiet danger bin"
                aria-label="Remove the {k.title}"
                aria-haspopup="dialog"
                onclick={() => (removingKey = k)}
              >
                <Icon name="trash" />
              </button>
            {:else if k.connect}
              <input
                type="text"
                class="key"
                placeholder="Paste the Client ID"
                aria-label="{k.title}, the Client ID"
                spellcheck="false"
                autocomplete="off"
                bind:value={typed[k.kind]}
                onkeydown={(e) => e.key === "Enter" && !connecting(k) && connectX(k)}
              />
              {@render connect(k, !typed[k.kind]?.trim())}
            {:else}
              <input
                type="password"
                class="key"
                placeholder="Paste the key"
                aria-label={k.title}
                bind:value={typed[k.kind]}
                onkeydown={(e) => e.key === "Enter" && saveKey(k)}
              />
              <button class="act" disabled={!typed[k.kind]?.trim() || savingKey === k.kind} onclick={() => saveKey(k)}
                >{savingKey === k.kind ? "Saving" : "Save"}<Rule on={savingKey === k.kind} /></button
              >
            {/if}
          </div>
        {/each}
      </div>
    </div>

    <div class="group asks" class:gone={!found.area("budgets")}>
      {@render head("budgets", "Budgets", "About the budgets", budgetsNote)}
      <div class="card">
        {#each budgets.filter((b) => found.row("budgets", b.api)) as b (b.api)}
          {@const s = budgetSetting(b)}
          <div class="item">
            <div class="words">
              <span class="head"><Marked text={b.api === "x" ? "X" : "Exa"} /></span>
              <span class="small muted num"><Marked text={spentLine(b)} kind="line" /></span>
              {#if s && fieldError[s.key]}<span class="small error">{fieldError[s.key]}</span>{/if}
            </div>
            {#if s}
              <label class="field num">
                <span class="muted">$</span>
                <input
                  type="number"
                  min={s.min ?? 0}
                  use:holds={s}
                  aria-label="Monthly budget for {b.api === 'x' ? 'X' : 'Exa'}, in dollars"
                  oninput={(e) => change(s, e.currentTarget.value)}
                />
              </label>
            {/if}
          </div>
        {/each}
      </div>
    </div>

    {#if places.every((p) => p.on)}
      <div class="group" class:gone={!found.area("publish")}>
        <h2><Marked text="Publish to" /></h2>
        <div class="places">
          {#each places.filter((p) => found.row("publish", p.name) || (p.field && found.row("publish", p.field.key))) as p (p.name)}
            {@const on = p.on?.value === true}
            <!-- What the place does is behind the info mark after its
                 name, which shows while the pointer is on its tile. -->
            <div class="place asks" class:off={!on}>
              <div class="top">
                <span class="head"
                  ><Marked text={p.name} /><span class="ask after" class:found={lit(p.on?.description)}
                    ><Info label="About publishing to {p.name}" side="left" found={lit(p.on?.description)}
                      ><Marked text={p.on?.description ?? ""} kind="note" />.</Info
                    ></span
                  ></span
                >
                <Switch {on} label="Publish to {p.name}" onturn={(v) => p.on && save(p.on, String(v))} />
              </div>
              <span class="small muted"><Marked text={p.what} /></span>
              <span class="small" class:ok={p.ready} class:warn={!p.ready}><Marked text={placeLine(p)} kind="line" /></span>
              {#if p.on && fieldError[p.on.key]}<span class="small error">{fieldError[p.on.key]}</span>{/if}
              {#if p.field}
                {@const f = p.field}
                <input
                  class="line"
                  type="text"
                  use:holds={f}
                  aria-label={nameOf(f)}
                  placeholder={nameOf(f)}
                  oninput={(e) => change(f, e.currentTarget.value)}
                />
                {#if fieldError[f.key]}<span class="small error">{fieldError[f.key]}</span>{/if}
              {/if}
            </div>
          {/each}
        </div>
      </div>
    {/if}

    {#each editorGroups as g (g.name)}
      {@const rows = group(g.name).filter((s) => found.row(g.name, s.key))}
      {#if rows.length && found.area(g.name)}
        <div class="group">
          <h2><Marked text={g.head} /></h2>
          <div class="card">
            {#each rows as s (s.key)}
              <!-- What the setting does is behind the info mark after its
                   name, which shows while the pointer is on its row, never
                   on hover, see No hover text in CLAUDE.md. -->
              <div class="item asks" class:tall={long(s) || line(s)}>
                <div class="words">
                  <span class="head"
                    ><Marked text={nameOf(s)} /><span class="ask after" class:found={lit(s.description)}
                      ><Info label="About {nameOf(s)}" side="left" found={lit(s.description)}
                        ><Marked text={s.description} kind="note" />.</Info
                      ></span
                    ></span
                  >
                  {#if fieldError[s.key]}
                    <span class="small error">{fieldError[s.key]}</span>
                  {/if}
                  {#if line(s)}
                    <input
                      class="line"
                      type="text"
                      use:holds={s}
                      aria-label={nameOf(s)}
                      oninput={(e) => change(s, e.currentTarget.value)}
                    />
                  {:else if long(s)}
                    <textarea
                      rows="5"
                      use:holds={s}
                      aria-label={nameOf(s)}
                      oninput={(e) => change(s, e.currentTarget.value)}
                    ></textarea>
                  {/if}
                </div>
                {#if !long(s) && !line(s)}
                  <input
                    class="num"
                    type={s.kind === "number" ? "number" : "text"}
                    min={s.min}
                    use:holds={s}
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

    <div class="group asks" class:gone={!found.area("language")}>
      {@render head("language", "Language model", "About the language model", languageNote)}
      <ModelCard
       
        head="Judge and write with"
        line={languageLine}
        install={languageInstall}
        download={inUse && !inUse.installed
          ? { onclick: downloadLanguage }
          : undefined}
        oncancel={() => languageInstall.cancel((why) => (problem = why))}
        pick={{
          value: choosing || (inUse?.name ?? ""),
          options: languageOptions(language),
          onpick: pickLanguage,
          label: "Judge and write with",
          placeholder: "Choose a model",
        }}
        rows={languageRows}
        room={languageRoom}
        list={{
          kind: "language",
          oninstall: api.installLanguageModel,
          oncancel: () => api.cancelDownload("language"),
          onchange: modelsChanged,
          onremove: api.removeLanguageModel,
        }}
      >
        {#if known && !known.hasServer}
          <!-- A model is the answer and llama-server is what runs it, so
               one without the other judges nothing. -->
          <div class="item">
            <span class="mark err" aria-hidden="true"><Icon name="warn" /></span>
            <div class="words">
              <span class="head">llama-server</span>
              <span class="small error line">Missing. Installing the app again brings it back.</span>
            </div>
          </div>
        {/if}
      </ModelCard>
    </div>

    <div class="group asks" class:gone={!found.area("embedding")}>
      {@render head("embedding", "Embedding model", "About the embedding model", embeddingNote)}
      <ModelCard
       
        head="Group with"
        line={embeddingLine}
        install={embeddingInstall}
        download={embeddingModel && !embeddingModel.installed ? { onclick: downloadEmbedding } : undefined}
        oncancel={() => embeddingInstall.cancel((why) => (problem = why))}
        pick={{
          value: embeddingModel?.name ?? "",
          options: embeddingOptions(embedding),
          label: "Group with",
          placeholder: "Choose a model",
        }}
        rows={embeddingRows}
        room={embeddingRoom}
        list={{
          kind: "embedding",
          oninstall: api.installEmbeddingModel,
          oncancel: () => api.cancelDownload("embedding"),
          onchange: modelsChanged,
          onremove: api.removeEmbeddingModel,
          removeSays: "Stories are then grouped by their links, names and words alone.",
        }}
      />
    </div>

    <div class="group asks" class:gone={!found.area("speech")}>
      {@render head("speech", "Speech model", "About the speech model", speechNote)}
      <ModelCard
       
        head="Dictate with"
        line={speechLine}
        install={speechInstall}
        download={speechInUse && !speechInUse.installed
          ? { onclick: downloadSpeech }
          : undefined}
        oncancel={() => speechInstall.cancel((why) => (problem = why))}
        pick={{
          value: speechInUse?.name ?? "",
          options: speechOptions(speech),
          onpick: pickSpeech,
          label: "Dictate with",
          placeholder: "Choose a model",
        }}
        rows={speechRows}
        room={speechRoom}
        list={{
          kind: "speech",
          oninstall: api.installSpeechModel,
          oncancel: () => api.cancelDownload("speech"),
          onchange: modelsChanged,
          onremove: api.removeSpeechModel,
          removeSays: "Dictate needs one, and is off until it is back.",
        }}
      />
    </div>

    <div class="group" class:gone={!found.area("appearance")}>
      <h2><Marked text="Appearance" /></h2>
      <div class="card">
        <div class="item">
          <div class="words">
            <span class="head"><Marked text="Theme" /></span>
            <Choices choices={themes.map((t) => t.label)} chosen={labelOf(themes, theme)} />
          </div>
          <Pick
           
            value={theme}
            options={themes}
            label="Theme"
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

    <div class="group asks" class:gone={!found.area("shortcuts")}>
      {@render head("shortcuts", "Shortcuts", "About the shortcuts", shortcutsNote)}
      <Shortcuts shows={(id) => found.row("shortcuts", id)} />
    </div>

    <div class="group" class:asks={!!linksNote} class:gone={!found.area("links")}>
      {#if linksNote}
        {@render head("links", "Links", "Why the profiles cannot be shown", linksNote)}
      {:else}
        <h2><Marked text="Links" /></h2>
      {/if}
      <div class="card">
        <div class="item">
          <div class="words">
            <span class="head"><Marked text="Links open in" /></span>
            <Choices choices={profiles.filter((o) => o.value !== ALLOW).map((o) => o.label)} chosen={labelOf(profiles, profile)} />
            {#if linksError}
              <span class="small error">{linksError}</span>
            {:else if links}
              <span class="small muted"><Marked text={linksSay(links, linksRead)} kind="line" /></span>
            {/if}
          </div>
          <Pick
            id="links-open"
            value={profile}
            options={profiles}
            label="Links open in"
            placeholder="Choose a profile"
            disabled={!links}
            foot={linksError ? undefined : linksFoot(linksRead)}
            tone={linksRead?.gone ? "warn" : undefined}
            align="right"
            fit
            onopenchange={(open) => open && readProfiles()}
            onpick={(v) => chooseLinks(v)}
          />
        </div>
      </div>
    </div>

    <!-- The app's log, which a report of a problem carries. It lists the
         last toasts the app showed, so one that ran out unread can still
         be read and reported. -->
    <div class="group" class:gone={!found.area("logs")}>
      <h2><Marked text="Logs" /></h2>
      <div class="card">
        <div class="item">
          <div class="words">
            {#if appLog.path}
              <span class="head num"><Marked text={logName} /></span>
              <span class="small muted selectable path"><Marked text={shownPath(appLog.path, home)} kind="line" /></span>
            {:else}
              <span class="head">Nothing written yet</span>
            {/if}
          </div>
          <button
            class="quiet bin"
            disabled={!appLog.path}
            aria-label="Show the app's log in folder"
            onclick={showLog}
          >
            <Icon name="folder" />
          </button>
          <button
            class="quiet danger bin"
            disabled={!appLog.path}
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
              onclick={() => api.reportAbout(t.text).catch((err) => (problem = sentence(errorText(err))))}>Report</button
            >
          </div>
        {/each}
      </div>
    </div>
  </div>
  </div>

  {#if removingKey}
    {@const k = removingKey}
    <Confirm title={k.connect ? "Remove the sign-in to X?" : `Remove the ${k.title}?`} oncancel={() => (removingKey = null)}>
      {#if k.connect}
        <p>
          Its file leaves this Mac, and the app posts nothing on X until you connect again. X keeps
          the app among those your account allowed, until you take it away in X's settings.
        </p>
      {:else}
        <p>
          Its file leaves this Mac, and the key is not kept anywhere else by the app. Using it again
          means pasting it again from {k.where}.
        </p>
      {/if}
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
        <button class="danger" onclick={removeLog}>Remove</button>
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
    display: flex;
    flex-direction: column;
  }

  /* The head with the search, which stays while the page scrolls under
     it. --head-h, as the heads of Today and Sources, and the field as
     wide as the column under it. */
  .bar {
    flex: none;
    display: flex;
    align-items: center;
    width: 100%;
    max-width: 880px;
    height: var(--head-h);
    margin: 0 auto;
    padding: 0 var(--edge);
    box-sizing: border-box;
  }

  .scroll {
    flex: 1;
    min-height: 0;
  }

  .count {
    flex: none;
    font-size: var(--size-s);
    white-space: nowrap;
  }

  /* An area the search does not show stays on the page, out of sight,
     so what it says, a download that failed or a key a shortcut took,
     is still there when the search is emptied. */
  .group.gone {
    display: none;
  }

  .nothing {
    margin: var(--edge) 0 0;
    text-align: center;
  }

  .page {
    display: flex;
    flex-direction: column;
    /* Between two subjects, which is further than between two cards of
       one subject, so the groups read as groups. */
    gap: var(--edge);
    max-width: 880px;
    margin: 0 auto;
    padding: var(--under-head) var(--edge) var(--edge);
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

  /* An info mark after a setting's name. It stands where the name ends
     but out of the flow, since a mark of 20 pixels in a line of 19 made
     the name, and its row, a fraction of a pixel taller. */
  .ask.after {
    position: absolute;
    display: inline-flex;
    margin-left: 4px;
  }

  .headrow .ask {
    align-self: flex-start;
    margin: 1px 1px 0 0;
  }

  /* The places Publish sends to, a tile each, two to a row where two
     fit whole and one to a row where they do not, however many places
     there are. A column is never under half the row, so never three, and
     never under 22em, room for a name beside its switch and a line in a
     few words, so a narrow window stacks the tiles rather than squeezing
     a word to a line. A tile left alone on
     its row takes the whole row, so no strip of nothing sits beside it.
     A place switched off is drawn in outline. */
  .places {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(max(min(100%, 22em), calc((100% - var(--gap)) / 2)), 1fr));
    gap: var(--gap);
  }

  .place:last-child:nth-child(odd) {
    grid-column: 1 / -1;
  }

  .place {
    display: flex;
    flex-direction: column;
    gap: 6px;
    min-width: 0;
    padding: 12px;
    border: var(--line-w) solid var(--line);
    border-radius: var(--radius-m);
    background: var(--ink-1);
  }

  .place.off {
    background: transparent;
    border-style: dashed;
  }

  .place .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .place .head {
    position: relative;
    font-weight: 600;
  }

  .place .small {
    font-size: var(--size-s);
  }

  .place input.line {
    width: 100%;
    margin-top: 4px;
  }

  .ok {
    color: var(--ok);
  }

  .warn {
    color: var(--warn);
  }

  h2 {
    font-size: var(--size-l);
    line-height: 23px;
    font-weight: 600;
  }

  .act {
    flex: none;
  }

  .path {
    overflow-wrap: anywhere;
  }

  /* A line under a name is one line, cut short, so a card does not move
     as a button arrives beside it. */
  .line {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* The field a key is pasted into, as wide as a key reads, and on a
     row of its own under the name, as wide as the row beside its
     button. */
  .key {
    flex: 1 1 8em;
    min-width: 0;
    max-width: 240px;
  }

  /* A budget in dollars, the sign before the number. */
  .field {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }

  /* A row of a card in Settings, a model's among them, keeps room for
     its name on one line, and where its controls would leave the words
     less, the controls go to a row of their own under the words, still
     hanging from the card's right edge and as wide as their words. A
     narrow window moves them and never squeezes the name. */
  .page :global(.card .item) {
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .page :global(.card .item > .words) {
    flex: 1 1 14em;
  }

  .item input[type="number"] {
    width: 96px;
    flex: none;
  }

  .item input[type="text"] {
    width: 96px;
    flex: none;
  }

  /* The Client ID of X is typed like a key, so its field is as wide as a
     key's, not as a short setting's. */
  .item input[type="text"].key {
    width: auto;
    flex: 1 1 8em;
  }

  /* The editorial brief and the house style are read whole, under their
     names, as wide as the card. */
  .item.tall .words {
    flex: 1;
  }

  .item input.line {
    width: 100%;
    margin-top: 6px;
  }

  textarea {
    width: 100%;
    margin-top: 6px;
    padding: 8px var(--control-pad);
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
</style>
