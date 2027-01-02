// Stands in for the Wails runtime so the interface can be looked at in a
// plain browser. Only for taking a picture of the layout and for the
// preview's own tests. It answers the calls the interface makes the way
// the Go side does, with made-up data and no disk.
//
// The page takes a few switches in its address:
//   ?mac        the title bar and its buttons where macOS puts them
//   ?full       the app fullscreen
//   ?linux      the platform says linux
//   ?keys       every key saved
//   ?downloads  a download of each kind running
//   ?pictures=N a report that starts with N pictures attached
//   ?deaf       a microphone that hears nothing
//   ?nosources  no sources added yet
//   ?nostories  no stories yet on Today
//   ?setup      what is still to be set up holds Collect, as in the app
// and those of the updates, see below.
import noticeList from "../../notices/notices.json";
import timed from "./performance.json";
import counted from "./briefs.json";
import type { LightTold, LabHidden, MemorySide, Need, OpenQuestions, SearchesPage, SearchRow, TagField, TagRow } from "../src/lib/api";

const noticeTexts = import.meta.glob("../../notices/texts/*.txt", {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

// A call that throws fails the way a call to Go that returned an error
// does.
export const Call = {
  ByName(name: string, ...args: unknown[]): Promise<unknown> {
    const method = name.split(".").pop() ?? "";
    try {
      return Promise.resolve(Answers.ByName(method, ...args));
    } catch (e) {
      return Promise.reject(e);
    }
  },
};

// The models, the way models.go tells them.
const fits = { state: "ok", says: "ready" };
const speechModels = () => [
  {
    name: "sherpa-onnx-nemo-parakeet-tdt-0.6b-v3-int8",
    title: "Parakeet TDT 0.6B v3",
    about: "NVIDIA's recogniser, quantised. Fast on any machine and accurate on speech.",
    maker: "NVIDIA",
    languages: "25 European languages, English among them",
    download: 487211443,
    unpacked: 671239000,
    url: "https://github.com/k2-fsa/sherpa-onnx/releases",
    recommended: true,
    installed: installed.has("parakeet"),
    inUse: installed.has("parakeet"),
    standing: installed.has("parakeet") ? fits : { state: "warn", says: "fetch" },
  },
];
// The helper of Gemma 4 26B A4B, which ?nohelper leaves still to come, as on
// a Mac that had the model before there was one.
const helperBytes = 461_766_784;
const helperOf = (name: string) => (name === "gemma-4-26b-a4b" ? helperBytes : 0);
const helped = new Set<string>(location.search.includes("nohelper") ? [] : ["gemma-4-26b-a4b"]);
const missingOf = (name: string, download: number) =>
  (installed.has(name) ? 0 : download) + (installed.has(name) && helped.has(name) ? 0 : helperOf(name));
const languageModel = (name: string, title: string, maker: string, download: number, needs: number, fit: string, recommended: boolean) => ({
  name,
  title,
  maker,
  about: `${maker}'s model, quantised to four bits.`,
  download,
  needs,
  missing: missingOf(name, download),
  onDisk: installed.has(name) ? download + helperOf(name) - missingOf(name, download) : 0,
  helperBytes: installed.has(name) && helped.has(name) ? helperOf(name) : 0,
  helperNeeds: installed.has(name) && helped.has(name) && helperOf(name) > 0 ? helperOf(name) + 2 ** 29 : 0,
  url: "https://huggingface.co/",
  installed: installed.has(name),
  fit,
  recommended,
  inUse: languageInUse === name,
  // As standing.go judges it: a model not downloaded is still to fetch,
  // chosen or not.
  standing: !installed.has(name) ? { state: "err", says: "fetch" } : missingOf(name, download) > 0 ? { state: "ok", says: "helper" } : fits,
});
const languageModels = () => [
  languageModel("qwen3.6-35b-a3b", "Qwen3.6 35B A3B", "Alibaba", 21.2e9, 24.1e9, "tight", false),
  languageModel("gemma-4-26b-a4b", "Gemma 4 26B A4B", "Google", 16.8e9, 19.5e9, "fits", true),
  languageModel("qwen3-14b", "Qwen3 14B", "Alibaba", 9.0e9, 11.2e9, "fits", false),
  languageModel("gemma-4-12b", "Gemma 4 12B", "Google", 7.3e9, 9.1e9, "fits", false),
  languageModel("ministral-3-8b", "Ministral 3 8B", "Mistral AI", 5.2e9, 6.8e9, "fits", false),
];
// ?models has a second language model here, for the lists of them.
const installed = new Set<string>(["parakeet", "gemma-4-26b-a4b", ...(location.search.includes("models") ? ["qwen3.6-35b-a3b"] : [])]);
let languageInUse = "gemma-4-26b-a4b";
type StubDownload = { kind: "speech" | "language" | "embedding" | "reading"; name: string; state: string; bytes: number; fraction: number; remaining: number; error?: string };
const downloads: StubDownload[] = [];
const modelsListeners = new Set<(ev: unknown) => void>();
const smallModel = (name: string, title: string, maker: string, about: string, download: number, onDisk: number) => ({
  name,
  title,
  maker,
  about,
  download,
  needs: 0,
  url: "https://huggingface.co/",
  installed: installed.has(name),
  onDisk: installed.has(name) ? onDisk : 0,
  inUse: true,
  standing: installed.has(name) ? { state: "ok", says: "ready" } : { state: "err", says: "fetch" },
});
const modelsNow = () => ({
  speech: speechModels(),
  language: languageModels(),
  // Neither is downloaded until Download is pressed.
  embedding: [
    smallModel("qwen3-embedding", "Qwen3 Embedding 0.6B", "Alibaba", "Says which items tell the same news in other words, and which are not about crypto.", 639150592, 639150592),
  ],
  reading: [
    smallModel("minilm-squad2", "MiniLM SQuAD2", "deepset", "Marks the words of a sentence that answer a question of research. It can't write.", 133466376, 67579200),
  ],
  memory: 32 * 2 ** 30,
  hasServer: true,
  downloads: downloads.map((d) => ({ ...d })),
  modelsDir: "/Users/tim/.ethertimes/models",
  home: "/Users/tim",
});
const modelsSend = () => {
  modelsListeners.forEach((fn) => fn({ data: modelsNow() }));
  setupSend();
};
// What is still to be set up, the way setup.go works it out. Only ?setup has
// it hold the work, since the embedding and the reading model are never here
// at the start.
const setupListeners = new Set<(ev: unknown) => void>();
const setupSend = () => setupListeners.forEach((fn) => fn({ data: setupNow() }));
function setupNow() {
  const text = (key: string) => String(editorSettings.find((s) => s.key === key)?.value ?? "");
  const place = (id: string, ready: boolean, needs: string, typed = needs) => ({ id, ready, needs: ready ? "" : needs, typed: ready ? "" : typed });
  const ghost = text("ghost_address") !== "";
  const places = [
    place("publish_ghost", ghost && keysSaved.has("ghost"), keysSaved.has("ghost") ? "Needs its address" : ghost ? "Needs its token, under Keys" : "Needs its address, and its token under Keys", keysSaved.has("ghost") ? "" : "Needs its token, under Keys"),
    place("publish_substack", text("substack_address") !== "", "Needs its address", ""),
    place("publish_x", keysSaved.has("x-posting"), "Needs connecting, under Keys"),
    place("publish_farcaster", keysSaved.has("neynar") && keysSaved.has("farcaster-signer"), "Needs the Neynar key and its signer, under Keys"),
  ];
  const needs: Need[] = [];
  if (location.search.includes("setup")) {
    const add = (id: string, state: Need["state"], name: string, why: string, fetching = false) => needs.push({ id, state, name, why, find: name, fetching });
    const m = modelsNow();
    const missing = (kind: StubDownload["kind"], name: string, all: { inUse: boolean; name: string; standing: { state: string; says: string } }[]) => {
      const used = all.find((x) => x.inUse) ?? all[0];
      if (used.standing.state === "ok") return;
      const coming = m.downloads.some((d) => d.kind === kind && d.state === "running");
      add(kind, used.standing.state as Need["state"], name, coming ? "Downloading." : "Not downloaded yet.", coming);
    };
    missing("language", "Language model", m.language);
    missing("embedding", "Embedding model", m.embedding);
    missing("reading", "Reading model", m.reading);
    for (const k of keyList) {
      if (keysSaved.has(k.kind)) continue;
      if (k.kind === "exa") add("exa", "err", k.title, "Not saved. Research searches the web with it.");
      if (k.kind === "x" || k.kind === "neynar") add(k.kind, "err", k.title, "Not saved. Save it, or pause the sources read with it.");
      if (k.kind === "github") add("github", "warn", k.title, "Not saved. Most links to GitHub are left unread.");
    }
    needs.sort((a, b) => a.state.localeCompare(b.state));
  }
  return { needs, places };
}
// A download runs over four seconds and installs its model, the way
// models.go tells it, about once a second. Its share is unknown until the
// first bytes come, as models.go starts it.
const downloadTimers = new Map<string, ReturnType<typeof setInterval>>();
const bytesOf = (kind: string, name: string) =>
  kind === "language" ? (languageModels().find((m) => m.name === name)?.missing ?? 0) : kind === "speech" ? speechModels()[0].download : kind === "reading" ? 133466376 : 639150592;
function startDownload(kind: "speech" | "language" | "embedding" | "reading", name: string) {
  if (downloads.some((d) => d.kind === kind && d.state === "running")) throw new Error(`a ${kind} model is already on its way`);
  const d: StubDownload = { kind, name, state: "running", bytes: bytesOf(kind, name), fraction: -1, remaining: -1 };
  downloads.splice(0, downloads.length, ...downloads.filter((o) => o.kind !== kind), d);
  modelsSend();
  downloadTimers.set(
    kind,
    setInterval(() => {
      d.fraction = d.fraction < 0 ? 0.02 : Math.min(1, d.fraction + 1 / 3);
      d.remaining = d.remaining < 0 ? 3 : Math.max(0, d.remaining - 1);
      if (d.fraction >= 1) {
        clearInterval(downloadTimers.get(kind));
        downloads.splice(downloads.indexOf(d), 1);
        installed.add(name);
        helped.add(name);
      }
      modelsSend();
    }, 1000),
  );
}
if (location.search.includes("downloads")) {
  installed.delete("parakeet");
  startDownload("speech", "parakeet");
  startDownload("language", "qwen3-14b");
}

// The keys, see internal/keys. Never the key itself.
const keyList = [
  { kind: "x", title: "X Bearer token", where: "console.x.com, under your app's keys and tokens" },
  { kind: "exa", title: "Exa API key", where: "dashboard.exa.ai, under API keys" },
  { kind: "neynar", title: "Neynar API key", where: "dev.neynar.com, under your app" },
  {
    kind: "github",
    title: "GitHub token",
    where: "github.com, Settings, Developer settings, a fine-grained token with read access to public repositories only",
  },
  { kind: "ghost", title: "Ghost staff access token", where: "your site's Ghost Admin, your own profile, at its foot. Not the key of an integration, which sends no test email" },
  { kind: "farcaster-signer", title: "Farcaster signer", where: "dev.neynar.com, your app, Agents and bots, the signer UUID of the account the brief is cast from" },
  {
    kind: "x-posting",
    title: "X account",
    where: "console.x.com, your app's OAuth 2.0 Client ID under keys and tokens, with Read and write and the callback http://127.0.0.1:47817/x",
    connect: true,
  },
];
const keysSaved = new Set<string>(location.search.includes("keys") ? keyList.map((k) => k.kind) : []);
// With xagain the sign-in to X is one from before the app read bookmarks.
let xAgain = location.search.includes("xagain");
const keysNow = () =>
  keyList.map((k) => ({
    connect: false,
    ...k,
    saved: keysSaved.has(k.kind),
    account: k.kind === "x-posting" && keysSaved.has(k.kind) ? "ethertimes" : undefined,
    again: k.kind === "x-posting" && keysSaved.has(k.kind) && xAgain,
    connecting: k.kind === "x-posting" && connectingX !== null,
  }));
// The sign-in to X under way, which X answers after a few seconds, as a
// person signing in would, unless it is called off first, and whoever
// hears the keys event, told when it starts and ends.
let connectingX: (() => void) | null = null;
const keysListeners = new Set<(ev: { data: unknown }) => void>();
const tellKeys = () => {
  keysListeners.forEach((fn) => fn({ data: keysNow() }));
  setupSend();
};

// The settings of the brief, the editor and the budgets, see internal/store/settings.go.
const editorSettings = [
  { key: "x_monthly_budget_usd", value: 40, description: "Dollars X may cost a month. A Collect spends at most an even share of what is left each day", kind: "number", group: "budgets", min: 0 },
  { key: "exa_monthly_budget_usd", value: 10, description: "Dollars Exa may cost a month. A Collect spends at most an even share of what is left each day", kind: "number", group: "budgets", min: 0 },
  { key: "send_time", value: "13:00", description: "The hour you send the brief at, Berlin time, like 13:00. Nothing goes out by itself", kind: "text", group: "brief" },
  { key: "story_count_min", value: 8, description: "The fewest stories a brief aims for", kind: "number", group: "brief", min: 1 },
  { key: "story_count_max", value: 12, description: "The most stories a brief aims for", kind: "number", group: "brief", min: 1 },
  { key: "reading_seconds", value: 90, description: "The longest the brief may take to read, in seconds", kind: "number", group: "brief", min: 0 },
  { key: "blurb_words", value: 40, description: "How many words a blurb has, from 10 to 80. The language model writes to it and keeps every draft, a little shorter or longer. Your own edits are never held to it", kind: "number", group: "brief", min: 0 },
  { key: "check_spelling", value: true, description: "The Mac puts a line under a misspelled word and a wrong sentence as you type, in drafts, in the email, in notes and wherever else you write. It never changes a word by itself, and a right click on the word offers others", kind: "switch", group: "brief" },
  { key: "publish_ghost", value: !location.search.includes("substack"), description: "Publish puts the brief on your Ghost site and emails every subscriber. A test email goes out the same way to the one subscriber in Send tests to alone, with Test of before its subject, and the preview says whether it was delivered", kind: "switch", group: "publish" },
  { key: "ghost_address", value: "", description: "The address of your Ghost Admin, like theethertimes.ghost.io. Type your own domain and the app finds the ghost.io address behind it", kind: "text", group: "publish" },
  { key: "ghost_test_to", value: "", description: "The address a test email goes to. It has to subscribe to your site, since a test goes out as the brief does. Empty for the one on your own profile in Ghost", kind: "text", group: "publish" },
  { key: "publish_substack", value: location.search.includes("substack"), description: "Substack lets no app post. Copy the subject and the email from the preview, with the pointer on either, paste them into a new post on Substack and send it there. Publish then marks the brief sent", kind: "switch", group: "publish" },
  { key: "publish_x", value: true, description: "Once the brief went out, it is posted on X as a thread, a post for each story from the top of the brief down, with no links. It is posted right after the email, or once marked sent", kind: "switch", group: "publish" },
  { key: "publish_farcaster", value: location.search.includes("farcaster"), description: "Once the brief went out, it is cast on Farcaster as a thread, a cast for each story from the top of the brief down, the first in the channel, with no links. It is cast right after the email, or once marked sent", kind: "switch", group: "publish" },
  { key: "farcaster_channel", value: "ethereum", description: "The channel the first cast of the thread goes into, like ethereum for /ethereum. Empty to cast it on the account's own feed", kind: "text", group: "publish" },
  { key: "substack_address", value: "", description: "The address of your publication on Substack, like theethertimes.substack.com or your own domain. Publish reads its feed to find the post you sent", kind: "text", group: "publish" },
  { key: "footer", value: "Reply to this email with a tip or a correction.", description: "The text at the foot of every brief, under a line. Markdown links work, like [Ethereum](https://ethereum.org)", kind: "text", group: "brief" },
  { key: "links_profile", value: "", says: "Links open where the Mac opens them", description: "The browser profile every link opens in, so you are logged in there. In that profile of Chrome, open chrome://version, copy the path beside Profile Path and paste it here. It works the same in Brave, Edge, Vivaldi and Chromium. Empty to open links where the Mac opens them", kind: "text", group: "links" },
  { key: "draft_variants", value: 4, description: "How many drafts the language model writes for each story", kind: "number", group: "editor", min: 1 },
  {
    key: "editorial_brief",
    value:
      "The Ether Times is a daily email that explains what happened on Ethereum in the past 24 hours, in plain words, for curious people who do not follow it every day. It covers what changed in the protocol, in layer 2s, in DeFi and apps, in security and in governance, and the dates that matter next. It picks the news that changes something for people who hold, use or build on Ethereum, and leaves out prices, trading, hype and insider talk that changes nothing yet. It follows two subjects closely and ranks their real news among the day's stories: the Ethereum Economic Zone (EEZ), where rollups and Ethereum call each other in one transaction, and prop AMMs, where market makers quote their own prices onchain.",
    description: "What the newsletter covers and for whom. The language model reads it when it judges and writes a story",
    kind: "text",
    group: "editor",
  },
  {
    key: "house_style",
    value: "English. Own words. Short sentences. No semicolons. No hype words. Numbers and dates only as the items state them. No quote longer than 15 words. Every claim linked.",
    description: "How a blurb is written: its tone and its rules, not its length, which is Blurb words. The language model reads it with the last blurbs you published",
    kind: "text",
    group: "editor",
  },
  {
    key: "reader_knows",
    value: "ETH, Ethereum, Bitcoin, crypto, blockchains, tokens, stablecoins like USDT and USDC, crypto exchanges, DEXs, AMMs, wallets, layer 2s (L2s), rollups",
    description: "Words the reader knows, which a draft never explains. A draft explains only the one new idea its story turns on. Empty to have every other term explained or left out",
    kind: "text",
    group: "editor",
  },
  {
    key: "house_words",
    value: "onchain\noffchain\nL2: layer 2, layer-2\nL1: layer 1, layer-1",
    description: "How the house writes a word that is written more than one way, one a line. A word alone, like onchain, is written so however a draft split it. A word and a colon names the other ways, like L2: layer 2. Words inside quotes stay as written",
    kind: "text",
    group: "editor",
  },
  {
    key: "research_questions",
    value: "What is actually new about this?\nWhat exactly happened: who did it, with which numbers and on which date?\nCompared to what?",
    description: "The questions research answers on a story, one a line, the first served first.",
    kind: "text",
    group: "editor",
  },
];
const settings = { llmModel: "", asrModel: "" };

// The app's log, see applog.go.
const appLog = { path: "/Users/tim/Library/Application Support/The Ether Times/logs/app.log", files: 1, bytes: 48213, lines: 412, toasts: [] as unknown[] };

// The sources and the collection, see sources.go and collecting.go. The
// rows are the mockup's. A collection reads one source every quarter of
// a second, and a Stop is heard at the next one, the way a source being
// read is dropped.
const at630 = () => {
  const d = new Date();
  d.setHours(6, 30, 0, 0);
  return d.toISOString();
};
const srcRow = (id: number, name: string, kind: string, health: string, says: string, items: number, inBriefs: number, cost: number) => ({
  id,
  name,
  kind,
  address: /^x\.com\//.test(name) ? `https://${name}` : name,
  state: "active",
  health,
  says,
  look: health === "bad" || health === "some",
  why: health === "bad" ? "Failed 3 of the last 10 collections: the source answered with an error, 502 Bad Gateway" : health === "some" ? "1 of 4 places failed. Weekly fees paid by users of Fraxtal: api.growthepie.com answered 403 Forbidden" : health === "new" ? "Not collected yet" : "",
  checked: at630(),
  items,
  in_briefs: inBriefs,
  cost,
  page: kind === "Search" ? "" : kind === "X" ? `https://x.com/${name.slice(1)}` : `https://${name}`,
  life: "",
  costly: false,
  by: "",
  newest: null as { title: string; at: string; url?: string } | null,
  moved: null as string | null,
  places: null as { count: number; seen: number; failed: { name: string; why: string }[]; unread: string[] } | null,
});
// A dashboard the collections walk, with its map: a place that could not
// be read on its last visit, and parts of the site no reader reads.
const srcSite = (r: ReturnType<typeof srcRow>) => ({
  ...r,
  page: "https://www.growthepie.com",
  places: {
    count: 212,
    seen: 38,
    failed: [{ name: "Weekly fees paid by users of Fraxtal", why: "api.growthepie.com answered 403 Forbidden" }],
    unread: ["Onchain Profit", "Throughput", "Data availability: Blob Count", "Apps: Active Addresses"],
  },
});
// A source in another state of its life, see the spec's Finding new
// sources: suggested with why, on probation, a wire, retired or paused.
const srcLife = (r: ReturnType<typeof srcRow>, state: string, life: string) => ({
  ...r,
  state,
  life,
  moved: state === "retired" || state === "wire" ? new Date(Date.now() - 4 * 24 * 3600 * 1000).toISOString() : null,
});
// A source Find found, the way it found it and its newest item,
// days ago.
const srcFound = (r: ReturnType<typeof srcRow>, by: string, newest: string, days: number) => ({
  ...r,
  by,
  newest: { title: newest, at: new Date(Date.now() - days * 24 * 3600 * 1000).toISOString(), url: `${r.page}/latest` },
});
const srcRows = location.search.includes("nosources")
  ? []
  : [
      srcRow(1, "x.com/example_client", "X", "good", "OK", 126, 9, 630_000),
      srcRow(2, "ethresear.ch", "Forum", "good", "OK", 58, 3, -1),
      srcRow(3, "example-news.org/feed.xml", "Feed", "good", "OK", 31, 4, -1),
      srcRow(4, "Exa news scout", "Search", "good", "OK", 140, 3, 2_200_000),
      srcRow(5, "x.com/example_l2", "X", "good", "OK", 204, 4, 1_020_000),
      srcRow(6, "Ethereum Magicians", "Forum", "good", "OK", 92, 2, -1),
      srcRow(7, "EF blog", "Feed", "good", "OK", 4, 2, -1),
      srcRow(8, "forum.example-gov.org", "Forum", "bad", "Failed", 0, 0, -1),
      srcRow(9, "Farcaster ethereum channel", "Farcaster", "good", "OK", 480, 1, -1),
      srcRow(10, "x.com/example_defi", "X", "good", "OK", 345, 0, 1_730_000),
      { ...srcRow(11, "example-client.dev/blog", "Feed", "good", "OK", 0, 0, -1), why: "Nothing new for 14 days" },
      srcSite(srcRow(17, "growthepie", "Data", "some", "1 failed", 9, 1, -1)),
      srcFound(srcLife(srcRow(12, "blog.example-client.dev", "Feed", "new", "New", 0, 0, -1), "suggested", "Linked from 2 stories in briefs"), "Briefs", "Example Client v2.3, the release notes", 2),
      srcFound(srcLife(srcRow(13, "forum.example-labs.org", "Forum", "new", "New", 0, 0, -1), "suggested", "Linked from 2 stories in briefs"), "Briefs", "A relay for every block", 0),
      srcLife(srcRow(14, "example-node.org/blog", "Feed", "good", "OK", 6, 1, -1), "probation", "On probation, 12 briefs left"),
      srcLife(srcRow(15, "forum.example-dao.org", "Forum", "good", "OK", 0, 0, -1), "retired", "Retired. In no brief in its 30 days on probation"),
      srcLife(srcRow(18, "example-wire.news", "Feed", "good", "OK", 212, 0, -1), "wire", "A wire since 15 December, its links followed to where its news started. 15 of its last 20 stories were not Ethereum or scored lowest, so its links are followed instead"),
      srcLife(srcRow(16, "x.com/example_paused", "X", "good", "OK", 12, 0, 40_000), "paused", "Paused"),
    ];
// The account that costs the most and was in no brief is suggested for
// removal.
if (srcRows[9]) Object.assign(srcRows[9], { costly: true, life: "Costs $1.73 this month, in none of the last 20 briefs" });
// The last act on each source's life, for Undo, as Go reads it from the
// log.
const srcActs = new Map<number, { state: string; life: string; costly?: boolean; moved?: string | null }>();
const srcRemoved = new Map<number, { row: (typeof srcRows)[number]; at: number }>();
const sourcesNow = () => ({
  spent: 13_400_000,
  budget: 50_000_000,
  on_course: 46_000_000,
  read: srcRows.filter((r) => r.state === "active" || r.state === "probation").length,
  healthy: srcRows.filter((r) => (r.state === "active" || r.state === "probation") && r.health === "good").length,
  failing: srcRows.filter((r) => r.health === "bad" || r.health === "some").length,
  look: srcRows.filter((r) => r.look).length,
  suggested: srcRows.filter((r) => r.state === "suggested" || r.costly).length,
  sources: srcRows.map((r) => ({ ...r })),
  probation: 20,
});
const colListeners = new Set<(ev: unknown) => void>();
let col: any = { running: false, stopping: false, done: 0, total: 0, found: 0, stage: "", stage_done: 0, stage_total: 0, last: srcRows.length ? { at: at630(), sources: srcRows.length, found: 12, failed: 1, stopped: false, stopped_in: "", error: "", no_model: false, unfit: 0 } : null };
const colSend = () => colListeners.forEach((fn) => fn({ data: { ...col } }));
let colTimer: ReturnType<typeof setInterval> | undefined;
function colStart() {
  if (col.running) return { ...col };
  col = { running: true, stopping: false, done: 0, total: srcRows.length, found: 0, stage: "", stage_done: 0, stage_total: 0, last: col.last };
  colSend();
  // The sources one after another, then the stories judged, as
  // collecting.go tells it.
  colTimer = setInterval(() => {
    const end = () => {
      clearInterval(colTimer);
      col = { running: false, stopping: false, done: 0, total: 0, found: 0, stage: "", stage_done: 0, stage_total: 0, last: { at: new Date().toISOString(), sources: srcRows.length, found: col.found, failed: 0, stopped: col.stopping, error: "", no_model: false, unfit: 0 } };
    };
    if (col.stopping) end();
    else if (col.done < col.total) {
      const r = srcRows[col.done];
      r.checked = new Date().toISOString();
      col = { ...col, done: col.done + 1, found: col.found + (r.health === "good" ? 2 : 0) };
    } else if (col.stage === "") col = { ...col, stage: "judge", stage_done: 0, stage_total: 4 };
    else if (col.stage === "judge" && col.stage_done < col.stage_total) col = { ...col, stage_done: col.stage_done + 1 };
    else end();
    colSend();
  }, 250);
  return { ...col };
}

// Find, the way finding.go tells it: Exa asked where six stories
// started, the sites found asked
// and what was found read, one after another, a quarter of a second
// each, then how it ended, with what Exa cost.
const findListeners = new Set<(ev: unknown) => void>();
let found: any = { running: false, stopping: false, step: "", done: 0, total: 0, last: null };
const findSend = () => findListeners.forEach((fn) => fn({ data: { ...found } }));
let findTimer: ReturnType<typeof setInterval> | undefined;
function findStart() {
  if (found.running) return { ...found };
  found = { running: true, stopping: false, step: "", done: 0, total: 0, last: found.last };
  findSend();
  findTimer = setInterval(() => {
    if (found.stopping || (found.step === "read" && found.done === found.total)) {
      clearInterval(findTimer);
      found = { running: false, stopping: false, step: "", done: 0, total: 0, last: { at: new Date().toISOString(), suggested: found.stopping ? 1 : 2, spent: 42000, stopped: found.stopping, error: "" } };
    } else if (found.step === "") found = { ...found, step: "trail", done: 0, total: 6 };
    else if (found.step === "trail" && found.done === found.total) found = { ...found, step: "exa", done: 0, total: 6 };
    else if (found.step === "exa" && found.done === found.total) found = { ...found, step: "sites", done: 0, total: 4 };
    else if (found.step === "sites" && found.done === found.total) found = { ...found, step: "read", done: 0, total: 5 };
    else found = { ...found, done: found.done + 1 };
    findSend();
  }, 250);
  return { ...found };
}

// What the app works on, see working.go: with ?atwork the language model
// loads, the words of a draft are checked and research runs on two stories
// of the brief while one waits, and a run of Find waits behind them. With
// ?afterfind the run of Find after a Collect goes. window.__working sets
// what runs.
const workListeners = new Set<(ev: unknown) => void>();
const ago = (s: number) => new Date(Date.now() - s * 1000).toISOString();
const atWork = location.search.includes("atwork");
let works: any = {
  now: atWork
    ? [
        { id: "1", name: "research", story: "s2", by: "press", began: ago(150) },
        { id: "2", name: "research", story: "s3", by: "app", began: ago(40) },
        { id: "3", name: "research", story: "s4", by: "taken in", began: ago(30) },
        { id: "4", name: "check the user's words", story: "s1", by: "", began: ago(2) },
        { id: "5", name: "load the language model", story: "", by: "", began: ago(3) },
      ]
    : [],
  before: atWork || location.search.includes("afterfind")
    ? [
        { id: "a", name: "collect", story: "", by: "", began: ago(900), took: 184000, outcome: "done" },
        { id: "b", name: "find sources", story: "", by: "", began: ago(4000), took: 241000, outcome: "stopped" },
        { id: "c", name: "load the language model", story: "", by: "", began: ago(5000), took: 6000, outcome: "done" },
      ]
    : [],
  usual: { research: 230000, "find sources": 87000, collect: 104000, "check the user's words": 1000, "load the language model": 2000 },
};
if (atWork) found = { ...found, waiting: true };
(window as any).__working = (w: any) => {
  works = w;
  workListeners.forEach((fn) => fn({ data: w }));
};
if (location.search.includes("afterfind")) setTimeout(() => (findStart(), (found.after = true)));

// The Laboratory with ?laboratory, the way laboratory.go tells it: a test of
// seven stories, one every quarter of a second, and none without it, so no page.
const labListeners = new Set<(ev: unknown) => void>();
const labCases = (["told", "whole", "told", "told", "gone", "failed", "told"] as const).map((came, i) => ({
  no: i + 1,
  headline: ["A client cuts its archive to a third", "A draft lets validators set their own sweep threshold"][i % 2],
  said: came === "told" ? `${[28, 12, 21, 7][i % 4]} of ${[29, 30, 22, 24][i % 4]} facts` : came === "whole" ? "0 of 24 facts" : undefined,
  came,
  why: came === "failed" ? "the language model gave no drafts" : came === "gone" ? "no brief has this story's research any more" : undefined,
  ms: 121000 + 17000 * i,
}));
const labTests = [{ key: "made", tab: "Made up", name: "Does the model answer about past stories?", does: "Asks the language model once for each of 7 stories. Your stories stay as they are.", costs: "Costs nothing.", says: { told: "Answered", whole: "Nothing to ask" }, means: "Answered is a story the model said something of.", head: "Facts", seconds: 80, cases: labCases }];
// A story told by its light, in words made up, as internal/memory/shine.go hands
// it over: on Light of Memory, and with ?laboratory=light in the test.
function stubLight(headline: string, seed: number): LightTold {
  const names = ["client", "archive", "third", "disk", "release", "nodes", "sync", "prune", "history", "state", "the", "to", "its", "cuts", "after", "before", "says", "of"];
  const beats: LightTold["beats"] = [
    { line: 0, answer: "cuts", light: 100, pages: 7, move: -1 },
    { line: 0, slot: "nsubj", of: "cuts", answer: "client", light: 90, pages: 5, others: ["team"], move: 0, open: [{ slot: "nsubj", of: "cuts", light: 90 }, { slot: "obj", of: "cuts", light: 74 }, { slot: "obl after", of: "cuts", light: 21 }] },
    { line: 0, slot: "obj", of: "cuts", answer: "archive", light: 74, pages: 4, move: 3, open: [{ slot: "obj", of: "cuts", light: 74 }, { slot: "amod", of: "client", light: 31 }, { slot: "obl after", of: "cuts", light: 21 }] },
    { line: 0, slot: "obl to", of: "cuts", answer: "third", light: 42, pages: 2, move: 4, open: [{ slot: "obl to", of: "cuts", light: 42 }, { slot: "obl after", of: "cuts", light: 21 }] },
    { line: 1, answer: "sync", light: 100, pages: 3, move: 2 },
    { line: 1, slot: "nsubj", of: "sync", answer: "nodes", light: 88, pages: 3, move: 0, open: [{ slot: "nsubj", of: "sync", light: 88 }, { slot: "obl in", of: "sync", light: 35 }] },
  ];
  const at = (word: string) => names.indexOf(word);
  const information = {
    words: names.map((word, i) => ({ word, x: Math.cos(i * 2.4 + seed) * Math.sqrt((i + 1) / names.length), y: Math.sin(i * 2.4 + seed) * Math.sqrt((i + 1) / names.length), own: i % 3 === 0 || undefined })),
    ties: names.slice(1).map((_, i) => ({ a: i, b: i + 1, strong: ((i * 7) % 10) / 10 })),
    bubbles: [[0, 1, 2, 3, 4], [1, 2, 3], [5, 6, 7]],
    glow: [0, ...beats.keys()].map((_, k) => names.map((word, i) => (beats.slice(0, k).some((b) => b.answer === word && b.line === beats[k - 1].line) ? 90 : i % 3 ? 10 : 45))),
    ways: [[], ...beats.map((b) => (b.slot ? [{ a: at(b.of ?? ""), b: at(b.answer), light: b.light, held: true }] : []))],
  };
  const moves = { kinds: ["go deeper", "come back", "jump to a new line", "go out", "take a beaten path", "step to the next of its kind"], follows: [[25, 4, 7, 45, 8, 11], [30, 14, 7, 28, 14, 6], [39, 12, 0, 41, 4, 3], [31, 5, 7, 32, 16, 9], [27, 5, 17, 14, 29, 8], [18, 6, 16, 31, 12, 17]] };
  const steps = ["The client cuts its archive to a third.", "Nodes sync in a day after the release."].map((line) => ({ line, says: 6, near: 5, from: ["https://example.org/a", "https://example.net/b"], pages: 7, parts: line.startsWith("The") ? [{ text: "The client cuts", words: 3, from: "https://example.org/a" }, { text: "its archive to a third", words: 5, from: "https://example.net/b" }] : [{ text: line.slice(0, -1), words: 8, from: "https://example.org/a" }] }));
  return { headline, steps, anew: steps.map((s) => ({ ...s, says: 6, near: 4 })), blurb: steps.map((s) => s.line).join(" "), written: "The client now needs a third of the disk, and nodes sync in a day.", anewWritten: "A client cut its archive to a third, and its nodes sync in a day.", sentences: steps[0].line, sent: "A client cuts its archive to a third.", beats, information, moves };
}
if (location.search.includes("laboratory=light")) {
  labTests[0].cases.forEach((c, i) => {
    if (c.came === "told") Object.assign(c, { light: stubLight(c.headline, i) });
  });
  const other = "The client cuts its archive to a third, so a node needs less disk and syncs in a day.";
  Object.assign(labTests[0], { writer: "Gemma 4 12B", others: labCases.map((c) => ({ no: c.no, writer: "Gemma 4 26B A4B", written: other, anewWritten: other })) });
}
// Words hidden in real text, with ?laboratory=hidden in the test. The
// sentences are from English Wikinews, what was expected there is not.
if (location.search.includes("laboratory=hidden")) {
  const guess = (...words: string[]) => words.map((word, i) => ({ word, sure: 0.4 / (i + 1) }));
  const gap = (said: string, at: number, ...after: string[]) => ({ words: said.split(" "), at, before: guess("the", "reported", "ten", "Oklahoma"), after: guess(...after) });
  const hidden: LabHidden = {
    verdict: "Open",
    practised: 3286,
    apart: 358,
    measures: [
      { what: "The hidden word is among the ten expected first", of: 1000, before: 4, neighbour: 189, both: 298, after: 310 },
      { what: "Of the five words nearest to a month or a weekday, months and weekdays", of: 90, before: 1, neighbour: -1, both: -1, after: 48 },
    ],
    gaps: [gap("The panel was founded in 1988 by the United Nations .", 5, "2010", "1988", "May", "London", "March"), gap("She was released in November 2010 .", 4, "March", "May", "November", "London"), gap("An additional 15 people were killed in the neighboring state of Tamil Nadu .", 5, "injured", "killed", "hospitalised", "rescued")],
    near: [{ word: "november", before: guess("the", "storm"), after: guess("march", "may", "july", "august", "monday") }, { word: "killed", before: guess("of", "panel"), after: guess("injured", "rescued", "found") }],
  };
  labTests[0].cases = [{ ...labCases[0], ...{ headline: "Words hidden in texts memory never practised on", hidden } }];
}
let labDone = 0;
let labRun = { running: false, stopping: false, ended: null as string | null };
let labTimer: ReturnType<typeof setInterval> | undefined;
function labNow() {
  if (!location.search.includes("laboratory")) return { tests: [], running: false, stopping: false, waiting: false, done: 0, total: 0, seconds: 0, ended: null, error: "" };
  let before = labDone;
  let seconds = 0;
  const tests = labTests.map((t) => {
    const came = t.cases.slice(0, Math.max(0, before));
    before -= t.cases.length;
    seconds += (labDone === labCases.length ? t.cases.length : t.cases.length - came.length) * t.seconds;
    return { ...t, cases: t.cases.length, came };
  });
  return { tests, ...labRun, waiting: false, done: labDone, total: labCases.length, seconds, error: "" };
}
const labSend = () => labListeners.forEach((fn) => fn({ data: labNow() }));
function labStart() {
  if (labRun.running) return labNow();
  if (labDone === labCases.length) labDone = 0;
  labRun = { running: true, stopping: false, ended: null };
  labSend();
  labTimer = setInterval(() => {
    if (!labRun.stopping) labDone++;
    if (labRun.stopping || labDone === labCases.length) {
      clearInterval(labTimer);
      labRun = { running: false, stopping: false, ended: labRun.stopping ? null : new Date().toISOString() };
    }
    labSend();
  }, 250);
  return labNow();
}

// Today, the way internal/review tells it: stories in the brief, queued
// and left out, and every act undone and done again from a stack of what
// was before it. The headlines are made up.
type StubDraft = { headline: string; blurb: string; asked: string; unstated?: string[]; was?: { headline: string; blurb: string } };
type StubStory = {
  id: string;
  headline: string;
  section: string;
  sources: number;
  // The judge's score, from 1 to 5.
  score: number;
  state: string;
  // Tim's own Done, which stays with the story in every list, as
  // store.Story.Done.
  done?: boolean;
  // Told from a dashboard's numbers, as the validator count is.
  kind?: "data" | "bookmark";
  note: string;
  // The drafts of the round shown, the one picked, and Tim's own wording.
  drafts: StubDraft[];
  picked: number;
  own: StubDraft | null;
  ownOf?: number;
  mine: boolean;
  // The item the headline links to, by its place, see brief.Main.
  main?: number;
  // Links Tim fixed, by the item's place, see review.FixLink.
  fixed?: Record<number, string>;
  // The stories of earlier briefs it goes on from, see review.Connect.
  earlier?: StubTold[];
};
type StubTold = { brief: string; story: string; headline: string; blurb: string; sent: boolean };
const stubTold: StubTold[] = [
  ["2026-12-09", "Aave opens a market for tokenized gold", "The lender takes the gold token of a Swiss bank as a deposit from today."],
  ["2026-12-09", "Tokenized gold passes $5 billion", "Five issuers hold it all on Ethereum, and two of them started this year."],
  ["2026-12-08", "Glamsterdam gets a date", "Client teams agreed on the first testnet fork in January, two weeks later than planned."],
  ["2026-12-08", "A bridge hack drains $3 million", "The thief minted tokens nobody had paid for, and the team paused the contract an hour later."],
].map(([brief, headline, blurb], i) => ({ brief, story: `told${i}`, headline, blurb, sent: true }));
const stubStories: StubStory[] = location.search.includes("nostories")
  ? []
  : [
      // The first six Tim took into the brief, the rest wait in Rejected.
      ["Execution clients ship fork-ready releases", "Protocol", 4, 5],
      ["Lending market pauses after an oracle misprices collateral", "Security", 3, 5],
      ["Research post weighs shorter slots against validator load", "Protocol", 2, 4],
      ["Two rollups cut fees after the blob change", "Layer 2", 3, 4],
      ["DAO votes to hold part of its treasury in stablecoins", "Governance and ecosystem", 2, 4],
      ["Devnet for the next fork goes live", "Protocol", 2, 5],
      ["Client teams propose an earlier date for the next fork devnet", "Protocol", 4, 4],
      ["Rollup turns on permissionless fault proofs on testnet", "Layer 2", 2, 3],
      ["A wallet adds passkeys for new accounts", "DeFi and apps", 1, 3],
      ["Validator count passes a new high", "Protocol", 2, 2],
      ["A bridge publishes its audit", "Security", 1, 2],
    ].map(([headline, section, sources, score], i) => ({
      id: `s${i + 1}`,
      headline: headline as string,
      section: section as string,
      sources: sources as number,
      score: score as number,
      state: i < 6 ? "brief" : "",
      kind: i === 9 || i === 2 ? "data" : i === 1 || i === 7 ? "bookmark" : undefined,
      note: "",
      drafts: i < 6 ? stubDraftsOf(headline as string) : [],
      picked: 0,
      own: null,
      mine: false,
    }));
// Four drafts of a story, as the model words them: a headline of a few
// words and a blurb of 30 words or fewer.
// The keys chosen in Settings, see shortcuts.go.
let stubShortcuts: Record<string, string> = {};

// The tags, see tags.go: two the drafts below tag, one a brief tagged
// three days ago, so it is not free, and two suggested, one who posted
// and one a story names.
const stubDay = 24 * 60 * 60 * 1000;
let stubTagID = 100;
const stubTags: TagRow[] = [
  { id: 1, name: "Geth", x: "go_ethereum", farcaster: "", handle: "go_ethereum", link: "https://x.com/go_ethereum", tagged: null, free: true, again: null, from: "", met: "" },
  { id: 2, name: "Vitalik Buterin", x: "VitalikButerin", farcaster: "vitalik.eth", handle: "VitalikButerin", link: "https://x.com/VitalikButerin", tagged: new Date(Date.now() - 12 * stubDay).toISOString(), free: true, again: null, from: "", met: "" },
  { id: 3, name: "Dan Romero", x: "", farcaster: "dwr", handle: "dwr", link: "https://farcaster.xyz/dwr", tagged: new Date(Date.now() - 3 * stubDay).toISOString(), free: false, again: new Date(Date.now() + 7 * stubDay).toISOString(), from: "", met: "" },
  { id: 4, name: "Aave", x: "aave", farcaster: "aave", handle: "aave", link: "https://x.com/aave", tagged: null, free: true, again: null, from: "", met: "" },
];
const stubNever: TagRow[] = [];
const stubSuggested: TagRow[] = [
  { id: 0, name: "Austin Griffith", x: "austingriffith", farcaster: "", handle: "austingriffith", link: "https://x.com/austingriffith", tagged: null, free: true, again: null, from: "A wallet adds passkeys for new accounts", met: "Posted" },
  { id: 0, name: "Lido", x: "LidoFinance", farcaster: "", handle: "LidoFinance", link: "https://x.com/LidoFinance", tagged: null, free: true, again: null, from: "DAO votes to hold part of its treasury in stablecoins", met: "Named" },
];
// The searches of Find, see searches.go, in the order Go sends
// them: what the next run asks, those asked, the newest first, those
// never asked, then the paused.
const searchRow = (key: string, words: string, way: SearchRow["way"], from: string, r: Partial<SearchRow> = {}): SearchRow => ({
  key, words, way, from, next: false, again: false, asked: null, pages: 0, failed: "", paused: false, found: 0, added: 0, data: false, day: "", answered: false, told: false, ...r,
});
const askedAt = (days: number) => new Date(Date.now() - days * stubDay).toISOString();
const dayBefore = (days: number) => new Date(Date.now() - days * stubDay).toLocaleDateString("sv-SE");
// A question research left open, of the story from, searched days ago.
const question = (key: string, words: string, from: string, days: number, r: Partial<SearchRow> = {}) => searchRow(key, words, "gap", from, { asked: askedAt(days), day: dayBefore(days), pages: 10, ...r });
// Whose the numbers in performance.json are.
const stubTimedNames = ["Ethereum Research", "EIP-8141 on Magicians", "ethereum/EIPs", "go-ethereum releases", "Lighthouse releases", "The Block", "validatorqueue.com", "L2BEAT", "growthepie", "DefiLlama", "ETHBEAT", "flashbots forum", "Vitalik Buterin", "Ethereum Foundation blog", "Blobscan"];
const stubTimedSources: Record<string, string> = Object.fromEntries(Array.from({ length: 48 }, (_, i) => [i + 1, stubTimedNames[i] ?? `Source ${i + 1}`]));
const stubTimedHeadlines = ["Fusaka's second blob fork is live", "Aave pauses rsETH after a price feed fails", "Base moves its sequencer to its own client", "Tokenized treasuries pass $9 billion"];
const stubTimedStories: Record<string, string> = Object.fromEntries(Array.from({ length: 80 }, (_, i) => [`s${i}`, stubTimedHeadlines[i % 4]]));

// The cards of Memory, by the kind of each tab.
const guidedPresses = new Set<string>();
const guidedCards: Record<string, [MemorySide, MemorySide][]> = {
  answers: [
    [side("Who paid the users back?"), side("Acme covered every loss from its own treasury within a day.", { more: "The bridge, a week on", from: "news.example", answer: { from: 29, to: 45 } })],
    [side("How many people use the wallet?"), side("Active addresses reached 40,000 on Monday.", { from: "defillama.com", answer: { from: 25, to: 31 } })],
  ],
  "goes on": [[side("The bridge opens again", { more: "Two weeks after it was drained, users can withdraw." }), side("A bridge was drained", { more: "Somebody took $4 million.", brief: "2026-12-10" })]],
  "same event": [[side("Bridge back online", { more: "Withdrawals work again.", from: "acme" }), side("Acme restarts its bridge", { more: "The bridge is live after two weeks.", from: "news.example" })]],
  "known before": [],
};
function side(words: string, rest: Partial<MemorySide> = {}): MemorySide {
  return { words, more: "", brief: "", from: "", page: rest.from ? `https://${rest.from}/a` : "", ...rest };
}
function guidedDeck() {
  const left = (k: string) =>
    guidedCards[k].map(([one, other], i) => ({ kind: k, about: `${k}${i}`, of: "a", brief: "2026-12-14", story: k === "answers" ? "Acme restarts its bridge" : "", grew: k === "answers" ? "The bridge was stopped for two weeks after a thief took $4 million from it, and opens again on Monday." : "", one, other, open: true, teaches: i === 0, everywhere: false })).filter((c) => !guidedPresses.has(JSON.stringify([c.kind, c.about])));
  const kinds = Object.keys(guidedCards);
  return { cards: Object.fromEntries(kinds.map((k) => [k, left(k)])), waiting: Object.fromEntries(kinds.map((k) => [k, left(k).length])), pressed: Object.fromEntries(kinds.map((k) => [k, guidedCards[k].length - left(k).length])) };
}

const searchRows: SearchRow[] = [
  searchRow("y1", "release notes of Ethereum consensus clients", "yours", "", { next: true }),
  searchRow("s1", "where the first proposal for shorter slots was written", "story", "Research post weighs shorter slots against validator load", { next: true }),
  searchRow("l1", "We measured how fast blobs reach every node, and publish the data", "like", "Test network checks how fast blobs spread", { next: true, asked: askedAt(24), pages: 10, found: 1 }),
  searchRow("b1", "audit reports of Ethereum protocols", "built", "Audits", { again: true, asked: askedAt(0), pages: 10, found: 3, added: 2 }),
  question("g1", "How much did the bridge lose?", "Bridge pauses withdrawals", 1, { answered: true, told: true }),
  question("g2", "How did the fees of this bridge move over the last year?", "Bridge pauses withdrawals after a loss on two chains", 1, { data: true }),
  question("g3", "Who may buy the tokenized funds outside Japan, and from when?", "Asset manager explores tokenized funds", 2, { answered: true }),
  question("g4", "Which limits did the central bank name for linking its settlement system to outside ledgers?", "Central bank links a test ledger to outside networks", 3, { failed: "Exa answered 500, and it was not asked again" }),
  question("g5", "Why did the borrowing double in a week?", "Lending market at a record", 8, { answered: true, told: true }),
  searchRow("h1", "official blog of Gattaca", "home", "Gattaca", { asked: askedAt(3), failed: "Exa answered 500, and it was not asked again" }),
  searchRow("b2", "posts by rollup teams on their own sites", "built", "Rollups", { again: true, asked: askedAt(5), pages: 8 }),
  searchRow("b3", "governance forums of Ethereum protocols", "built", "Forums", { again: true }),
  searchRow("l2", "We found a flaw in a lending market and paid back everyone it reached", "like", "Lending market repays a loss", { asked: askedAt(9), pages: 10, paused: true }),
];
const searchGone = new Set<string>();
// What searching the questions left open brought, eight weeks of it, as
// store.OpenByWeek adds them up, each week with as many rows as it counts,
// as Go counts the cards from the rows. With openfew hardly any were
// answered lately, with openfirst it is the first week, and with opennone
// nothing was searched yet.
const openCounts = (() => {
  const all = location.search.includes("openfew")
    ? [[38, 14, 8], [55, 24, 13], [52, 25, 15], [57, 27, 17], [49, 22, 14], [54, 9, 4], [31, 3, 1], [14, 2, 1]]
    : [[38, 14, 8], [55, 24, 13], [52, 25, 15], [57, 27, 17], [49, 22, 14], [56, 29, 18], [54, 27, 19], [55, 28, 20]];
  if (location.search.includes("openfirst")) {
    all.fill([0, 0, 0], 0, 7);
    all[7] = [4, 2, 1];
  }
  return location.search.includes("opennone") ? all.map(() => [0, 0, 0]) : all;
})();
// The questions above are of the last two weeks, and the rest say only
// which they are.
const openRows = openCounts.flatMap(([searched, answered, drafted], i) => {
  const written = searchRows.filter((r) => r.way === "gap" && r.day >= dayBefore(7 * (7 - i) + 6) && r.day <= dayBefore(7 * (7 - i))).slice(0, searched);
  const has = (is: (r: SearchRow) => boolean) => written.filter(is).length;
  const [told, found] = [drafted - has((r) => r.told), answered - has((r) => r.answered)];
  return [...written, ...Array.from({ length: searched - written.length }, (_, j) => question(`w${i}q${j}`, `What did story ${j + 1} of week ${i + 1} leave open?`, `Story ${j + 1} of week ${i + 1}`, 7 * (7 - i) + 4 + (j % 3), { answered: j < found, told: j < told }))];
});
function stubOpen(): OpenQuestions {
  const weeks = openCounts.map(([searched, answered, drafted], i) => ({ from: dayBefore(7 * (7 - i) + 6), to: dayBefore(7 * (7 - i)), searched, answered, drafted, micros: searched * 7_000 }));
  return { weeks, spent: openRows.length ? 1_160_000 : 0, budget: 3_000_000, few: location.search.includes("openfew") ? 2 : 0 };
}
function stubSearches(): SearchesPage {
  const group = (r: SearchRow) => (r.paused ? 3 : r.next ? 0 : r.asked ? 1 : 2);
  const searches = [...searchRows.filter((r) => r.way !== "gap"), ...openRows].filter((r) => !searchGone.has(r.key)).map((r) => ({ ...r })).sort((a, b) => group(a) - group(b));
  return { searches, open: stubOpen(), excluded: [{ site: "x.com", left: 2 }, { site: "cointelegraph.com", left: 0 }] };
}

// The token of a tag kept, as tags.go reads it, so the drafts and the
// email of the preview tag as the app does.
const stubTagged = (text: string, shown: { n: number; tags?: { story: string; handle: string }[]; story?: string }) =>
  text.replace(/(^|[^\w@./-])@([A-Za-z0-9_]+)/g, (all, before: string, handle: string) => {
    const t = stubTags.find((t) => t.handle.toLowerCase() === handle.toLowerCase());
    if (!t) return all;
    if (shown.n >= 2 || !t.free) return before + t.name;
    shown.n++;
    shown.tags?.push({ story: shown.story ?? "", handle: t.handle });
    return `${before}<a href="${t.link}" style="color:#1d9bf0;text-decoration:none" data-tag="${t.handle}">@${t.handle}</a>`;
  });

// Whom each story of the brief tags, as review.Today says it.
function stubTagging(): Record<string, string> {
  const shown: { n: number; tags: { story: string; handle: string }[]; story?: string } = { n: 0, tags: [] };
  for (const id of stubInOrder()) {
    shown.story = id;
    stubTagged(stubChosen(stubById(id))?.blurb ?? "", shown);
  }
  return Object.fromEntries(shown.tags.map((t) => [t.story, t.handle]));
}

function stubDraftsOf(headline: string, asked = ""): StubDraft[] {
  const words = headline.split(" ");
  const who = headline.startsWith("Execution clients") ? "@go_ethereum and the other client teams ship it. " : headline.startsWith("Research post") ? "@VitalikButerin weighs it. " : headline.startsWith("Lending market") ? "@aave pauses a market. " : "";
  return [
    { headline: words.slice(0, 3).join(" "), blurb: `${who}${headline}. Node operators should read the release notes before the date set for mainnet, since the change needs every client upgraded.`, asked },
    // A number no source states, which the card marks, see lib/unstated.ts.
    { headline: words.slice(-3).join(" "), blurb: `${headline}, and the teams behind it say what changes for those who run nodes. About 4,200 validators have upgraded so far.`, asked, unstated: ["4,200"] },
    { headline: words.slice(1, 4).join(" "), blurb: `What it is: ${headline.toLowerCase()}. How it works is in the post, with the dates for the testnets.`, asked },
    { headline: words.slice(0, 2).join(" "), blurb: `${headline}. Short, and with the one date that matters.`, asked },
  ];
}
const stubWords = (d: StubDraft) => Math.round(((d.headline + " " + d.blurb).split(/\s+/).filter(Boolean).length / 230) * 60);
// stubPolish joins the first two sentences of a blurb, as a polish does.
const stubPolish = (b: string) => b.replace(/\. (\p{Lu})/u, (_, c: string) => `, and ${c.toLowerCase()}`);
const stubChosen = (s: StubStory) => (s.mine && s.own ? s.own : s.drafts[s.picked]);
let stubOrder = stubStories.filter((s) => s.state === "brief").map((s) => s.id);
const stubDone: string[] = [];
const stubUndone: string[] = [];
const stubSnap = () => JSON.stringify({ stories: stubStories.map((s) => ({ ...s, note: undefined, earlier: s.earlier ?? [] })), order: stubOrder });
function stubRestore(snap: string) {
  const v = JSON.parse(snap);
  for (const s of v.stories) Object.assign(stubStories.find((o) => o.id === s.id)!, { ...s, note: stubStories.find((o) => o.id === s.id)!.note });
  // A story of Tim's own the step goes back to before is taken back, as
  // review keeps it, removed, to bring back as it was.
  for (const s of stubStories) if (!v.stories.some((o: StubStory) => o.id === s.id)) s.state = "removed";
  stubOrder = v.order;
}
// The links of a note, as stories.NoteLinks finds them.
const stubNoteLinks = (note: string) => [...new Set((note.match(/https?:\/\/[^\s<>"']+/g) ?? []).map((l) => l.replace(/[.,;:!?)]+$/, "").replace(/^http:/, "https:")))];
const stubFirstLine = (note: string) => note.trim().split("\n")[0].trim().slice(0, 120);
// A story Tim added himself, with no items, marked by its ID as
// store.Story.Own marks it.
const stubOwn = (s: StubStory) => s.id.startsWith("own-");
const stubGroup = (s: StubStory) =>
  s.state === "removed"
    ? ""
    : s.state === "accept" || s.state === "brief"
    ? "brief"
    : s.state === "queued"
      ? "queued"
      : "left out";
// The brief in Tim's order, with no sections, as review.InOrder.
const stubInOrder = () => [...stubOrder];
const stubById = (id: string) => {
  const s = stubStories.find((o) => o.id === id);
  if (!s) throw new Error(`there is no story ${id}`);
  return s;
};
function stubRow(s: StubStory) {
  const number = stubInOrder().indexOf(s.id) + 1;
  const chosen = stubChosen(s);
  return {
    id: s.id,
    headline: chosen?.headline ?? (stubOwn(s) ? stubFirstLine(s.note) : s.headline),
    section: s.section,
    sources: s.sources,
    group: stubGroup(s),
    number,
    accepted: s.state === "accept" || !!s.done,
    rejected: s.state === "reject",
    queued: s.state === "queued",
    seconds: chosen ? stubWords(chosen) : 0,
    drafted: !!chosen,
    own: stubOwn(s),
    kind: s.kind ?? "news",
    find: [chosen?.headline ?? s.headline, s.headline, stubOwn(s) ? stubFirstLine(s.note) : "", ...stubItems(s).flatMap((it) => [it.title, it.source]), chosen?.blurb ?? ""].join(" · "),
  };
}
// A story's items, the main one first, as review.Story lists them.
function stubItems(s: StubStory) {
  if (stubOwn(s))
    return stubNoteLinks(s.note).map((url, i) => {
      const u = new URL(url);
      const site = u.host.replace(/^www\./, "");
      return { id: `note-${i}`, main: i === 0, source: site === "x.com" ? `@${u.pathname.split("/")[1]}` : site, kind: "page", author: "", at: at630(), url, title: url, text: "" };
    });
  const items = Array.from({ length: s.sources }, (_, i) => ({
    id: `${s.id}-i${i}`,
    main: false,
    source: ["ethresear.ch", "x.com/example_client", "EF blog", "example-news.org/feed.xml"][i % 4],
    kind: ["topic", "post", "article", "release"][i % 4],
    author: "example",
    at: at630(),
    url: s.fixed?.[i] ?? `https://example.org/${s.id}/${i}`,
    title: `${s.headline}, as source ${i + 1} put it`,
    text: "",
  }));
  const main = s.main ?? 0;
  const first = items.splice(main, 1)[0];
  return first ? [{ ...first, main: true }, ...items] : items;
}
// As review.Cards: Tim's words stand on the card of the draft they were
// typed into.
function stubCards(s: StubStory) {
  const cards = [];
  const at = s.own && s.ownOf !== undefined && s.ownOf < s.drafts.length ? s.ownOf : -1;
  if (s.own && at < 0) cards.push({ n: -1, at: -1, edited: false, ...s.own, unstated: [], was: s.own.was ?? null, seconds: stubWords(s.own), picked: s.mine });
  s.drafts.forEach((d, n) => {
    if (s.own && n === at && (s.mine || s.picked !== n)) {
      cards.push({ n: -1, at: n, edited: true, ...s.own, asked: d.asked, unstated: d.unstated ?? [], was: s.own.was ?? null, seconds: stubWords(s.own), picked: s.mine });
    } else {
      cards.push({ n, at: n, edited: n === at, ...d, unstated: d.unstated ?? [], was: null, seconds: stubWords(d), picked: !s.mine && s.picked === n });
    }
  });
  return cards;
}
// The brief's subject as Tim typed it, its note, and how far publishing
// got.
const stubBrief = {
  title: "",
  note: "",
  step: location.search.includes("sent") ? "sent" : "",
  link: location.search.includes("sent") ? "https://example.ghost.io/posts/the-ether-times-12" : "",
  tests: 0,
  sentAt: location.search.includes("sent") ? new Date(Date.now() - 3600_000).toISOString() : "",
};
const previewListeners = new Set<(ev: unknown) => void>();
// stubOn says whether a switch of Settings is on.
const stubOn = (key: string) => editorSettings.find((e) => e.key === key)?.value === true;

// The brief's thread on X, once it went out: ?xstopped, a thread X
// stopped at its fourth post, and ?xwaits, one never posted, a brief
// scheduled. Post the rest posts one post every 400 ms.
const stubThread = {
  on: location.search.includes("xstopped") || location.search.includes("xwaits"),
  posted: location.search.includes("xstopped") ? 3 : 0,
  failed: location.search.includes("xstopped") ? "X says: You are not permitted to perform this action. Connect X again in Settings, then press Post the rest." : "",
  posting: false,
  // The words typed for the post it stopped at, see RewordPost.
  words: "",
};
function stubThreads(all: string[]) {
  if (!stubThread.on || (stubBrief.step !== "sent" && stubBrief.step !== "sending")) return [];
  const at = stubThread.failed || stubThread.words ? stubThread.posted : -1;
  if (stubThread.words) all[at] = stubThread.words.split("\n")[0];
  return [
    {
      network: "X",
      posts: all.map((line, i) => ({ line, posted: i < stubThread.posted, words: i === at ? stubThread.words || `${line}\n\nWhat happened, and why it matters to those who run a validator at home.` : "" })),
      failed: stubThread.failed,
      posting: stubThread.posting,
      link: stubThread.posted > 0 ? "https://x.com/i/status/1869912345678901234" : "",
    },
  ];
}
function stubPostAgain() {
  if (stubThread.posting) return;
  stubThread.posting = true;
  stubThread.failed = stubThread.words = "";
  const total = todayNow().in_brief.length + 1;
  const tick = () => {
    stubThread.posted++;
    stubThread.posting = stubThread.posted < total;
    const p = stubPreview();
    previewListeners.forEach((fn) => fn({ data: p }));
    if (stubThread.posting) setTimeout(tick, 400);
  };
  setTimeout(tick, 400);
}
function stubPreview() {
  const t = todayNow();
  const rows = t.in_brief;
  const own = `The Ether Times #12 · 10 December: ${rows[0]?.headline ?? ""}`;
  const title = stubBrief.title || own;
  const esc = (x: string) => x.replace(/&/g, "&amp;").replace(/</g, "&lt;");
  const shown: { n: number; tags: { story: string; handle: string }[]; story?: string } = { n: 0, tags: [] };
  const html =
    `<h1 style="font-family:Georgia,serif;font-size:32px;margin:0 0 8px">The Ether Times</h1>` +
    `<p style="font-family:sans-serif;font-size:15px;opacity:.65">No. 12 · 10 December 2026</p>` +
    rows
      .map((r) => {
        const d = stubChosen(stubById(r.id));
        shown.story = r.id;
        return `<h3 style="font-family:Georgia,serif;font-size:17px;margin:16px 0 4px"><a href="https://example.org" style="color:inherit;text-decoration:none">${esc(d?.headline ?? r.headline)}</a></h3><p style="font-family:sans-serif;font-size:15px;line-height:1.55;margin:0 0 6px">${stubTagged(esc(d?.blurb ?? ""), shown)}</p>`;
      })
      .join("");
  return {
    brief: t.brief,
    title,
    title_typed: stubBrief.title,
    html,
    // Not the app's hash, only something that changes with the words.
    version: `${title.length}.${html.length}.${[...title, ...html].reduce((a, c) => (a * 31 + c.charCodeAt(0)) | 0, 0)}`,
    // The same email dated today, which Publish sends.
    version_now: `now.${title.length}.${html.length}`,
    stories: rows.length,
    seconds: t.seconds,
    cap: t.cap,
    findings: [],
    send_at: new Date(Date.now() + 3 * 3600_000).toISOString(),
    step: stubBrief.step,
    link: stubBrief.link,
    substack: "",
    // The places Publish sends to, as Settings' tiles switch them.
    places: { ghost: stubOn("publish_ghost"), substack: stubOn("publish_substack"), x: stubOn("publish_x") && keysSaved.has("x-posting"), farcaster: stubOn("publish_farcaster") && keysSaved.has("neynar") && keysSaved.has("farcaster-signer") },
    threads: stubThreads(rows.map((r) => stubChosen(stubById(r.id))?.headline ?? r.headline)),
    cashtags_a_post: stubBrief.step ? 0 : 1,
    no_email: false,
    stopped: false,
    tags: stubBrief.step ? [] : shown.tags,
    fields: stubBrief.step ? [] : rows.flatMap((r, at) => (r.drafted ? [{ story: r.id, at, headline: stubChosen(stubById(r.id))?.headline ?? r.headline, draft: stubById(r.id).mine ? (stubById(r.id).ownOf ?? -1) : stubById(r.id).picked }] : [])),
  };
}
const todayListeners = new Set<(ev: unknown) => void>();
// The briefs there are, the oldest first, for the arrows and the
// calendar in the title bar: two that went out before the one of the
// day. ?nobriefs has only the one of the day.
const stubDays = () =>
  location.search.includes("nobriefs")
    ? [{ id: "2026-12-10", date: "2026-12-10", step: stubBrief.step }]
    : [
        { id: "2026-12-08", date: "2026-12-08", step: "sent" },
        { id: "2026-12-09", date: "2026-12-09", step: "sent" },
        { id: "2026-12-10", date: "2026-12-10", step: stubBrief.step },
      ];
// The earlier brief shown, "" for the newest, as ShowBrief sets it.
let stubViewing = "";
let stubView = 0;
function todayNow() {
  if (stubStories.length === 0)
    return { brief: "", date: "", in_brief: [], queued: [], left_out: [], dropped_after: 3, undo: false, redo: false, seconds: 0, cap: 90, drafts: 4, least: 8, most: 12, tagging: {}, tags_a_brief: 2, cashtags_a_post: 1, step: "", link: "", went: "", prev: "", next: "", earlier: false, view: stubView };
  const days = stubDays();
  const at = stubViewing ? days.findIndex((d) => d.id === stubViewing) : days.length - 1;
  const neighbours = { prev: days[at - 1]?.id ?? "", next: days[at + 1]?.id ?? "", earlier: at < days.length - 1, view: stubView };
  if (neighbours.earlier) {
    // An earlier brief, sent, read only: three of the stories, as it went.
    const day = days[at];
    return {
      brief: day.id,
      date: `${Number(day.date.slice(8))} December 2026`,
      in_brief: stubInOrder()
        .slice(0, 3)
        .map((id, n) => ({ ...stubRow(stubById(id)), number: n + 1 })),
      queued: [],
      left_out: [],
      dropped_after: 3,
      seconds: 48,
      cap: 90,
      drafts: 4,
      least: 8,
      most: 12,
      tagging: {},
      tags_a_brief: 2, cashtags_a_post: 1,
      step: "sent",
      link: `https://example.ghost.io/posts/the-ether-times-${day.date.slice(8)}`,
      went: day.id,
      sent_at: `${day.date}T12:00:00Z`,
      undo: false,
      redo: false,
      ...neighbours,
    };
  }
  const rows = stubStories.map(stubRow);
  return {
    brief: "2026-12-10",
    date: "10 December 2026",
    in_brief: stubInOrder().map((id) => stubRow(stubById(id))),
    queued: rows.filter((r) => r.group === "queued").sort((a, b) => stubById(b.id).score - stubById(a.id).score),
    // Rejected by the judge's score, the best on top, as review.Today
    // lists them.
    left_out: rows
      .filter((r) => r.group === "left out")
      .sort((a, b) => stubById(b.id).score - stubById(a.id).score)
      .map((r, i) => (location.search.includes("dropped") && i < 3 && !r.rejected ? { ...r, dropped: true } : r)),
    dropped_after: 3,
    seconds: stubInOrder().reduce((n, id) => n + stubRow(stubById(id)).seconds, 0),
    cap: 90,
    drafts: 4,
    least: 8,
    most: 12,
    tagging: stubBrief.step ? {} : stubTagging(),
    tags_a_brief: 2, cashtags_a_post: 1,
    step: stubBrief.step,
    link: stubBrief.link,
    // Sent, or on its way, the brief stays on Today, read only, as
    // review.Today says it. ?sent opens on a brief that went out.
    went: stubBrief.step === "sending" || stubBrief.step === "scheduled" || stubBrief.step === "sent" ? "2026-12-10" : "",
    sent_at: stubBrief.sentAt,
    last: stubDone.length || undefined,
    undo: stubDone.length > 0 && !stubBrief.step.match(/^(sending|scheduled|sent)$/),
    redo: stubUndone.length > 0 && !stubBrief.step.match(/^(sending|scheduled|sent)$/),
    ...neighbours,
  };
}
// An act is answered with Today, and nothing is told besides but the
// email in Preview, while it is open and only when the act changed it,
// as EtherTimes.acted does.
const stubPreviewing = { on: false, seq: 0, last: "" };
function stubAnswer() {
  const t = todayNow();
  if (stubPreviewing.on) {
    const p = stubPreview();
    const raw = JSON.stringify(p);
    if (raw !== stubPreviewing.last) {
      stubPreviewing.last = raw;
      previewListeners.forEach((fn) => fn({ data: p }));
    }
  }
  return t;
}
function stubAct(change: () => void) {
  const before = stubSnap();
  change();
  stubDone.push(before);
  stubUndone.length = 0;
  return stubAnswer();
}
// Work that ends by itself, Draft and Research, tells Today too, as
// EtherTimes.worked does.
function stubWorked(change: () => void) {
  const t = stubAct(change);
  todayListeners.forEach((fn) => fn({ data: t }));
  return t;
}
function stubStep(from: string[], to: string[]) {
  const snap = from.pop();
  if (snap) {
    to.push(stubSnap());
    stubRestore(snap);
  }
  return stubAnswer();
}
function stubMove(id: string, by: number) {
  const order = stubInOrder();
  const at = order.indexOf(id);
  if (at < 0) return;
  const other = order[at + by];
  if (!other) return;
  const i = stubOrder.indexOf(id);
  const j = stubOrder.indexOf(other);
  [stubOrder[i], stubOrder[j]] = [stubOrder[j], stubOrder[i]];
}

const Answers = {
  ByName(method: string, ...args: unknown[]): unknown {
    switch (method) {
      case "Platform":
        return location.search.includes("linux") ? "linux" : "darwin";
      // Where macOS put the title bar and its buttons. Zeros stand for the
      // systems that draw their own title bar, which is what a probe sees
      // unless it asks for ?mac. ?full makes the app fullscreen.
      case "Chrome":
        if (location.search.includes("full") && args[0] !== "report") return { bar: 28, left: 0, right: 0 };
        return location.search.includes("mac") ? { bar: 28, left: 20, right: 92 } : { bar: 0, left: 0, right: 0 };
      case "Copy":
        (window as any).__copied = String(args[0]);
        return location.search.includes("denied") ? Promise.reject(new Error("the clipboard did not take it")) : null;

      case "GetSettings":
        return { ...settings };
      case "SaveSettings": {
        const changes = args[0] as Record<string, string>;
        for (const k of Object.keys(changes)) {
          if (k !== "llmModel" && k !== "asrModel") throw new Error(`${k} is no setting`);
        }
        Object.assign(settings, changes);
        return { ...settings };
      }
      case "EditorSettings":
        return editorSettings.map((s) => ({ ...s }));
      case "SetEditorSetting": {
        const s = editorSettings.find((e) => e.key === args[0]);
        if (!s) throw new Error(`${args[0]} is no setting`);
        const text = String(args[1]);
        if (typeof s.value === "boolean") {
          if (text !== "true" && text !== "false") throw new Error("this is on or off");
          s.value = (text === "true") as never;
        } else if (typeof s.value === "number") {
          const n = Number(text.trim().replace(",", "."));
          if (text.trim() === "" || !Number.isFinite(n)) throw new Error("this takes a number");
          s.value = n as never;
        } else if (s.key === "links_profile") {
          // Chrome alone, as internal/browser reads a Profile Path.
          const at = /\/Library\/Application Support\/Google\/Chrome\/([^/]+)\/?$/.exec(text.trim());
          if (text.trim() && !at) throw new Error("that is no Profile Path of Chrome, Brave, Edge, Vivaldi or Chromium. Open chrome://version in the profile you want and copy it from there");
          s.value = (at ? `~/Library/Application Support/Google/Chrome/${at[1]}` : "") as never;
          (s as any).says = at ? `Google Chrome · ${at[1]}` : "Links open where the Mac opens them";
        } else {
          s.value = text as never;
        }
        (s as any).updated_at = new Date().toISOString();
        setupSend();
        return { ...s };
      }
      case "Budgets":
        return [
          { api: "x", spent_micros: 12_400_000, budget_micros: 40_000_000 },
          { api: "exa", spent_micros: 1_250_000, budget_micros: 10_000_000 },
        ];
      case "Keys":
        return keysNow();
      case "SaveKey": {
        const [kind, key] = args as [string, string];
        if (!String(key).trim()) throw new Error(`paste the key from ${keyList.find((k) => k.kind === kind)?.where}`);
        keysSaved.add(kind);
        setupSend();
        return keysNow();
      }
      case "RemoveKey":
        keysSaved.delete(String(args[0]));
        tellKeys();
        return keysNow();
      case "ConnectX": {
        if (!xAgain && !/^[A-Za-z0-9._~+/=-]+$/.test(String(args[0]).trim())) {
          throw new Error("that does not look like a Client ID. Copy the OAuth 2.0 Client ID from console.x.com, under your app's keys and tokens");
        }
        if (connectingX) throw new Error("X is being connected already");
        return new Promise<null>((done) => {
          const timer = setTimeout(() => {
            connectingX = null;
            keysSaved.add("x-posting");
            xAgain = false;
            tellKeys();
            done(null);
          }, 3000);
          connectingX = () => {
            clearTimeout(timer);
            connectingX = null;
            tellKeys();
            done(null);
          };
          tellKeys();
        });
      }
      case "CancelConnectX":
        connectingX?.();
        return null;

      case "Setup":
        return setupNow();
      case "Models":
        return modelsNow();
      case "InstallSpeechModel":
        startDownload("speech", "parakeet");
        return null;
      case "InstallLanguageModel":
        startDownload("language", String(args[0]));
        return null;
      case "InstallEmbeddingModel":
        startDownload("embedding", String(args[0]));
        return null;
      case "InstallReadingModel":
        startDownload("reading", String(args[0]));
        return null;
      case "RemoveReadingModel":
      case "RemoveEmbeddingModel":
        installed.delete(String(args[0]));
        modelsSend();
        return null;
      case "CancelDownload": {
        const kind = String(args[0]);
        clearInterval(downloadTimers.get(kind));
        const d = downloads.find((o) => o.kind === kind && o.state === "running");
        if (d) d.state = "stopped";
        modelsSend();
        return null;
      }
      case "UseLanguageModel":
        languageInUse = String(args[0]);
        modelsSend();
        return null;
      case "RemoveHelper":
        helped.delete(String(args[0]));
        modelsSend();
        return null;
      case "RemoveLanguageModel":
        installed.delete(String(args[0]));
        if (languageInUse === args[0]) languageInUse = "";
        modelsSend();
        return null;
      case "RemoveSpeechModel":
        installed.delete("parakeet");
        modelsSend();
        return null;

      case "Updates":
        return { ...updNow() };
      case "FollowChannel":
        updNow().picked = args[0] as string;
        updSend();
        updFetch(args[0] as string);
        return null;
      case "SetUpdateMode":
        updNow().mode = args[0] as string;
        updSend();
        updFetch(updNow().picked || updNow().follows || updNow().channel);
        return null;
      case "CheckForUpdates":
        // The channel followed, as updates.Followed has it: the one picked,
        // or the one the build came from.
        updFetch(updNow().picked || updNow().follows || updNow().channel);
        return null;
      case "RestartToUpdate":
        (window as any).__restarted = true;
        return null;
      case "Collect":
        return colStart();
      case "StopCollecting":
        if (col.running) col = { ...col, stopping: true };
        colSend();
        return { ...col };
      case "Collection":
        return { ...col };
      case "FindSources":
        return findStart();
      case "StopFinding":
        if (found.running) found = { ...found, stopping: true };
        findSend();
        return { ...found };
      case "SourceFinding":
        return { ...found };
      case "Working":
        return works;
      case "Laboratory":
        return labNow();
      case "StartLaboratory":
        return labStart();
      case "StopLaboratory":
        if (labRun.running) labRun = { ...labRun, stopping: true };
        labSend();
        return labNow();
      case "Today":
        return todayNow();
      case "Story": {
        const st = stubById(String(args[0]));
        return {
          ...stubRow(st),
          cards: stubCards(st),
          polishes: st.mine && !!st.own,
          checks:
            location.search.includes("failing") && stubRow(st).group === "brief"
              ? [{ kind: "links", story: st.id, says: "example.org: 404 Not Found" }]
              : [],
          note: st.note,
          items: stubItems(st),
          earlier: st.earlier ?? [],
          unread: location.search.includes("unread") ? ["https://x.com/example/status/1: X gave no text of the post"] : [],
        };
      }
      case "Connectable": {
        const has = stubById(String(args[0])).earlier ?? [];
        return stubTold.filter((t) => !has.some((h) => h.story === t.story));
      }
      case "Connect":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          st.earlier = [...(st.earlier ?? []), stubTold.find((t) => t.story === args[2])!].sort((a, b) => b.brief.localeCompare(a.brief));
        });
      case "Disconnect":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          st.earlier = args[2] === st.id ? [] : st.earlier?.filter((t) => t.story !== args[2]);
        });
      case "PickDraft":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          const n = Number(args[1]);
          if (n === -1) st.mine = true;
          else Object.assign(st, { picked: n, mine: false });
        });
      case "EditEmail":
      case "EditDraft": {
        const st = stubById(String(args[1]));
        if (!(window as any).__editing) {
          stubDone.push(stubSnap());
          if (!st.mine) st.ownOf = st.picked;
        }
        (window as any).__editing = true;
        const typed = method === "EditEmail" ? (args[4] as { headline: string; blurb: string }) : { headline: String(args[3]), blurb: String(args[4]) };
        st.own = { ...typed, asked: "" };
        st.mine = true;
        return null;
      }
      case "EditDone":
        (window as any).__editing = false;
        (window as any).__edited = ((window as any).__edited ?? 0) + 1;
        {
          // The app tells the preview too, logged in today.go.
          const p = stubPreview();
          previewListeners.forEach((fn) => fn({ data: p }));
        }
        return stubAnswer();
      case "Redraft":
        return stubWorked(() => {
          const st = stubById(String(args[0]));
          (window as any).__redrafted = [args[0], args[1]];
          st.drafts = stubDraftsOf(stubOwn(st) ? stubFirstLine(st.note) || "Your story" : st.headline, String(args[1]) || "other words");
          if (!st.mine) st.picked = 0;
          // A story drafted stays in its list, as review.Work leaves it.
        });
      // A polish of the card picked: its words as one piece in their
      // place, as Tim's own, see review.Polished.
      case "Polish":
        return stubWorked(() => {
          const st = stubById(String(args[0]));
          const from = st.mine && st.own ? st.own : st.drafts[st.picked];
          if (!from) return;
          if (!st.mine) st.ownOf = st.picked;
          st.own = { headline: from.headline, blurb: stubPolish(from.blurb), asked: "", was: { headline: from.headline, blurb: from.blurb } };
          st.mine = true;
        });
      case "Research":
        return stubWorked(() => {
          const st = stubById(String(args[0]));
          (window as any).__researched = args[0];
          st.drafts = stubDraftsOf(st.headline, "what research found");
          if (!st.mine) st.picked = 0;
        });
      case "Retitle":
        stubBrief.title = String(args[1]);
        return null;
      case "Preview": {
        const p = stubPreview();
        stubPreviewing.last = JSON.stringify(p);
        return p;
      }
      case "Previewing":
        if (Number(args[1]) > stubPreviewing.seq) {
          stubPreviewing.seq = Number(args[1]);
          stubPreviewing.on = !!args[0];
          if (!stubPreviewing.on) stubPreviewing.last = "";
        }
        return null;
      case "TestEmail":
        stubBrief.tests++;
        (window as any).__tests = stubBrief.tests;
        if (stubBrief.step === "") stubBrief.step = "draft";
        return { ...stubPreview(), test: { to: "editor@example.org", at: new Date().toISOString(), status: "underway" } };
      case "Publish":
        if (stubBrief.step === "sending" || stubBrief.step === "scheduled" || stubBrief.step === "sent") throw new Error("the brief went out already");
        if (args[1] !== (args[0] ? stubPreview().version : stubPreview().version_now)) throw new Error("the brief changed since you pressed Publish, so nothing was sent. Look at it again, then press Publish");
        (window as any).__published = args[0];
        stubBrief.step = args[0] ? "scheduled" : "sent";
        stubBrief.sentAt = args[0] || new Date().toISOString();
        stubBrief.link = "https://example.ghost.io/posts/the-ether-times-12";
        return stubPreview();
      case "CopySubject":
        (window as any).__copied = "subject";
        return stubPreview();
      case "CopyEmail":
        (window as any).__copied = "email";
        // Only a copy for Substack moves the brief.
        if (location.search.includes("substack") && stubBrief.step !== "sent") stubBrief.step = "email copied";
        return stubPreview();
      case "MarkSent":
        if (stubBrief.step !== "email copied") throw new Error("copy the email first, then paste it into a new post and send it there");
        if (!args[0] && !location.search.includes("onfeed")) return { preview: stubPreview(), missing: "its feed shows no post of that title since the email was copied" };
        stubBrief.step = "sent";
        stubBrief.sentAt = new Date().toISOString();
        stubBrief.link = location.search.includes("onfeed") ? "https://theethertimes.substack.com/p/the-ether-times-12" : "";
        return { preview: stubPreview(), missing: "" };
      case "PostAgain":
        if (stubBrief.step !== "sent" && stubBrief.step !== "sending") throw new Error("the brief's thread is posted once its email went out");
        stubPostAgain();
        return stubPreview();
      case "RewordPost":
        stubThread.words = String(args[2]).trim();
        stubThread.failed = "";
        return stubPreview();
      case "Days":
        return stubDays();
      case "ShowBrief": {
        const id = String(args[0]);
        if (id !== "" && !stubDays().some((d) => d.id === id)) throw new Error(`there is no brief of "${id}"`);
        stubViewing = id === stubDays().at(-1)?.id ? "" : id;
        stubView++;
        (window as any).__shown = stubViewing;
        return todayNow();
      }
      case "OpenBriefLink":
        (window as any).__openedBrief = args[1] ? `${args[0]} on Substack` : args[0];
        return null;
      case "OpenThread":
        (window as any).__openedThread = args[1];
        return null;
      case "Accept":
        return stubAct(() => {
          // Done leaves the story in its list, as review.Accept does.
          const st = stubById(String(args[0]));
          st.done = true;
          if (stubGroup(st) === "brief") st.state = "accept";
        });
      case "TakeIn":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          if (st.state === "accept" || st.state === "brief") return;
          st.state = st.done ? "accept" : "brief";
          if (st.drafts.length === 0) st.drafts = stubDraftsOf(st.headline);
          if (!stubOrder.includes(st.id)) stubOrder.push(st.id);
        });
      case "RemoveStory":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          if (!stubOwn(st)) throw new Error("only a story of your own is removed, the others are rejected");
          st.state = "removed";
          stubOrder = stubOrder.filter((o) => o !== st.id);
        });
      case "Reject":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          st.state = "reject";
          stubOrder = stubOrder.filter((o) => o !== st.id);
        });
      case "Queue":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          st.state = "queued";
          stubOrder = stubOrder.filter((o) => o !== st.id);
        });
      case "Reopen":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          // Queue or Reject pressed again leaves the story in Rejected, a
          // story in the brief stays, and a story of Tim's own goes from
          // Queued to the brief and back, as review.Reopen does.
          const own = stubOwn(st);
          const back = st.state === "accept" || st.state === "brief" || (own && st.state === "queued");
          st.state = back ? (st.done ? "accept" : "brief") : own ? "queued" : "";
          if (back && st.drafts.length === 0) st.drafts = stubDraftsOf(st.headline);
          const inBrief = st.state === "brief";
          if (inBrief && !stubOrder.includes(st.id)) stubOrder.push(st.id);
          if (!inBrief) stubOrder = stubOrder.filter((o) => o !== st.id);
        });
      case "Undone":
        return stubAct(() => {
          // Done pressed again takes the mark off where the story stands,
          // as review.Undone does.
          const st = stubById(String(args[0]));
          st.done = false;
          if (st.state === "accept") st.state = "brief";
        });
      case "SetMain":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          const at = Array.from({ length: st.sources }, (_, i) => `${st.id}-i${i}`).indexOf(String(args[1]));
          if (at < 0) throw new Error(`${args[1]} is not an item of this story`);
          st.main = at;
        });
      case "FixLink":
        // As review.FixLink: the link given is the main source's link.
        return stubAct(() => {
          const st = stubById(String(args[0]));
          let link = String(args[1]).trim();
          if (!link.includes("://")) link = `https://${link}`;
          link = link.replace(/^http:\/\//, "https://");
          let url: URL;
          try {
            url = new URL(link);
          } catch {
            throw new Error("not a link");
          }
          if (url.protocol !== "https:" || !url.hostname.includes(".")) throw new Error("not a link");
          if (stubOwn(st)) throw new Error("a story of your own takes its sources from its note");
          st.fixed = { ...st.fixed, [st.main ?? 0]: link };
        });
      case "Split":
        return stubAct(() => {
          const st = stubById(String(args[0]));
          const at = Array.from({ length: st.sources }, (_, i) => `${st.id}-i${i}`).indexOf(String(args[1]));
          if (at < 0) throw new Error(`${args[1]} is not an item of this story`);
          if (st.sources < 2) throw new Error("a story of one source has nothing to split from");
          st.sources -= 1;
          if (st.main === at) st.main = 0;
          const id = `${st.id}-split${stubStories.length}`;
          const state = ({ brief: "brief", queued: "queued", "left out": "reject" } as Record<string, string>)[String(args[2])] ?? "";
          if (state === "brief") stubOrder.unshift(id);
          stubStories.push({ id, headline: `${st.headline}, as another source tells it`, section: st.section, sources: 1, score: 0, state, note: "", drafts: [], picked: 0, own: null, mine: false });
        });
      case "Merge":
        // The story that goes is kept out of every list rather than taken
        // out of the stand-in's stories, so its steps, whole snapshots,
        // give it back.
        return stubAct(() => {
          const keep = stubById(String(args[0]));
          const gone = stubById(String(args[1]));
          if (keep === gone) throw new Error("a story cannot be merged into itself");
          if (stubOwn(keep) || stubOwn(gone)) throw new Error("a story of your own has no sources to merge");
          const rank = (s: StubStory) => ({ brief: 0, queued: 1 } as Record<string, number>)[stubGroup(s)] ?? 2;
          keep.sources += gone.sources;
          if (rank(gone) < rank(keep)) {
            keep.state = gone.state;
            stubOrder = stubOrder.map((o) => (o === gone.id ? keep.id : o));
          }
          gone.state = "removed";
          stubOrder = stubOrder.filter((o) => o !== gone.id);
        });
      case "Move":
        return stubAct(() => stubMove(String(args[0]), Number(args[1])));
      case "Place":
        return stubAct(() => {
          const id = String(args[0]);
          stubOrder = stubOrder.filter((o) => o !== id);
          const at = args[1] ? stubOrder.indexOf(String(args[1])) : stubOrder.length;
          stubOrder.splice(at < 0 ? stubOrder.length : at, 0, id);
        });
      case "Note":
        stubById(String(args[1])).note = String(args[2]);
        return null;
      case "AddStory": {
        const group = String(args[0]);
        if (group !== "brief" && group !== "queued") throw new Error(`a story of your own goes in the brief or in Queued, not in "${group}"`);
        const id = `own-${stubStories.length + 1}`;
        stubAct(() => {
          stubStories.push({ id, headline: "", section: "", sources: 0, score: 0, state: group, note: "", drafts: [], picked: 0, own: null, mine: false });
          if (group === "brief") stubOrder.push(id);
        });
        (window as any).__added = id;
        return id;
      }
      case "LeaveStory": {
        // Left as it came, it goes, as review.Leave takes back its add.
        // The stand-in keeps its steps as whole snapshots, so it takes
        // the story out of the lists and leaves the steps as they are.
        const st = stubById(String(args[1]));
        if (stubOwn(st) && st.state !== "removed" && !st.note.trim() && st.drafts.length === 0) {
          st.state = "removed";
          stubOrder = stubOrder.filter((o) => o !== st.id);
          const t = stubAnswer();
          todayListeners.forEach((fn) => fn({ data: t }));
        }
        return null;
      }
      case "NoteDone": {
        (window as any).__noted = ((window as any).__noted ?? 0) + 1;
        return stubAnswer();
      }
      case "UndoAct":
        return stubStep(stubDone, stubUndone);
      case "RedoAct":
        return stubStep(stubUndone, stubDone);
      case "OpenItem":
        (window as any).__openedItem = [args[0], args[1]];
        return null;
      case "OpenReadPage":
        (window as any).__openedReadPage = [args[0], args[1]];
        return null;
      // A made up week read back by the Go side itself, written by
      // internal/timings/preview_test.go. ?untimed is an app that has timed nothing
      // yet, and with ?lost no Collect could read a source for days.
      case "Performance": {
        if (new URLSearchParams(location.search).has("untimed")) return { runs: [], kinds: [], measures: [], asks: [], work: [], behind: [], starts: [], builds: { build: "", parts: [], changes: [] }, memory_model: { texts: 0, words: 0, bytes: 0, telling: 0, changed: 0, poured: 0, pouring: 0, bubbles: 0, gathering: 0, told: 0, wording: 0, read: 0, reading: 0, draft: 0 }, sources: {}, stories: {}, lost: [] };
        const lost = new URLSearchParams(location.search).has("lost") ? srcRows.filter((r) => r.health === "bad" && r.state === "active").map((r) => ({ id: r.id, name: r.name, read: Date.UTC(2026, 11, 20, 12), times: 13, why: "Get https://forum.example-gov.org/latest.json: context deadline exceeded" })) : [];
        // And with ?failing the last two of Research failed.
        const failing = new URLSearchParams(location.search).has("failing") ? timed.runs.filter((r) => r.kind === "research").slice(0, 2).map((r) => r.key) : [];
        const runs = timed.runs.map((r) => (failing.includes(r.key) ? { ...r, end: "failed", stuck: true, far: false, why: [] } : r));
        return { ...timed, runs, sources: stubTimedSources, stories: stubTimedStories, lost };
      }
      // A few made up cards of each kind but one, and one fewer after each press.
      case "Memory":
        return guidedDeck();
      case "MemoryMarks":
        return [];
      case "MemoryLearnt":
        return [
          { kind: "answers", pressed: 41, judged: [{ brief: "2026-12-12", of: 12, same: 6 }, { brief: "2026-12-13", of: 14, same: 9 }, { brief: "2026-12-14", of: 11, same: 9 }], lessons: 37, needs: 30, tried: 26, right: 23, start: 17, used: true },
          { kind: "goes on", pressed: 9, judged: [{ brief: "2026-12-13", of: 5, same: 3 }, { brief: "2026-12-14", of: 4, same: 3 }], lessons: 9, needs: 30, tried: 0, right: 0, start: 0, used: false },
          { kind: "same event", pressed: 0, judged: [], lessons: 40, needs: 100, tried: 0, right: 0, start: 0, used: false },
          { kind: "known before", pressed: 2, judged: [], lessons: 0, needs: 30, tried: 0, right: 0, start: 0, used: false },
          { kind: "asks", pressed: 6, judged: [{ brief: "2026-12-14", of: 5, same: 4 }], lessons: 12, needs: 30, tried: 0, right: 0, start: 0, used: false },
          { kind: "worth asking", pressed: 4, judged: [{ brief: "2026-12-13", of: 28, same: 12 }, { brief: "2026-12-14", of: 27, same: 14 }], lessons: 55, needs: 90, tried: 0, right: 0, start: 0, used: false },
          { kind: "marks", pressed: 7, judged: [{ brief: "2026-12-13", of: 3, same: 1 }, { brief: "2026-12-14", of: 4, same: 3 }], lessons: 7, needs: 5, tried: 6, right: 4, start: 4, used: false },
        ];
      case "PressMemory":
        guidedPresses.add(JSON.stringify([(args[1] as any).kind, (args[1] as any).about]));
        return null;
      case "UnpressMemory":
        guidedPresses.delete(JSON.stringify([(args[1] as any).kind, (args[1] as any).about]));
        return null;
      case "OpenMemory":
        return null;
      case "LightStories":
        return stubTold.toSorted((a, b) => b.brief.localeCompare(a.brief));
      case "StopLight":
        return null;
      case "StoryLight": {
        const at = stubTold.findIndex((t) => t.story === args[1]);
        return new Promise((done) => setTimeout(() => done(stubLight(stubTold[at].headline, at)), 600));
      }
      // Ten made up briefs counted by the Go side itself, written by
      // internal/quality/preview_test.go, the last seven or all of them.
      // ?unsent is an app that has sent no brief yet.
      case "BriefQuality": {
        const last = new URLSearchParams(location.search).has("unsent") ? counted.briefs.length : args[0] === 7 ? 3 : 0;
        return { briefs: counted.briefs.slice(last), measures: counted.measures.map((m) => ({ ...m, points: m.points.slice(last) })) };
      }
      // Every list of Searches with rows of every kind, one of them
      // failed, and one waiting for a run with room.
      case "Searches":
        return stubSearches();
      case "PauseSearch": {
        const r = searchRows.find((r) => r.key === args[0]);
        if (r) r.paused = Boolean(args[1]);
        return null;
      }
      case "RemoveSearch":
        searchGone.add(String(args[0]));
        return null;
      case "PutBackSearch":
        searchGone.delete(String(args[0]));
        return null;
      case "Tags":
        return { tags: stubTags.map((t) => ({ ...t })), suggested: stubSuggested.filter((r) => !stubTags.concat(stubNever).some((t) => t.link === r.link)).map((t) => ({ ...t })) };
      // A paste of profile links, as AddTags in tags.go adds it.
      case "AddTags": {
        const parts = String(args[0]).split(/[\s,;]+/).filter(Boolean);
        const out = { added: 0, ids: [] as number[], back: [] as number[], there: 0, left: [] as string[], why: [] as string[] };
        for (const p of parts.length > 1 ? parts : [args[0]]) {
          try {
            out.ids.push((Answers.ByName("AddTag", p, "", false) as { id: number }).id);
            out.added++;
          } catch (e) {
            const why = String((e as Error).message);
            if (parts.length < 2) throw e;
            if (why.endsWith("tagged already")) out.there++;
            else (out.left.push(String(p)), out.why.push(`${p}: ${why}.`));
          }
        }
        return { ...out, left: out.left.join(" "), why: out.why.join(" ") };
      }
      case "AddTag": {
        const link = String(args[0]);
        const m = /^(?:https?:\/\/)?(?:www\.)?(x\.com|twitter\.com|farcaster\.xyz|warpcast\.com)\/@?([A-Za-z0-9_.-]+)/i.exec(link);
        if (!m) throw new Error("paste a link to a profile on X or Farcaster, like x.com/name or farcaster.xyz/name");
        const onX = /x\.com|twitter\.com/i.test(m[1]);
        const t: TagRow = { id: ++stubTagID, name: String(args[1] || m[2]), x: onX ? m[2] : "", farcaster: onX ? "" : m[2].toLowerCase(), handle: m[2], link: onX ? `https://x.com/${m[2]}` : `https://farcaster.xyz/${m[2]}`, tagged: null, free: true, again: null, from: "", met: "" };
        if (stubTags.some((o) => o.handle.toLowerCase() === t.handle.toLowerCase())) throw new Error("that account is tagged already");
        (args[2] ? stubNever : stubTags).push(t);
        return t;
      }
      case "TagAccount": {
        const handle = /\/@?([A-Za-z0-9_.-]+)[^/]*\/?$/.exec(String(args[0]))?.[1].toLowerCase();
        return stubTags.find((t) => t.handle.toLowerCase() === handle) ?? Answers.ByName("AddTag", args[0], "", false);
      }
      // One field typed over a suggestion, kept on it, or over a tag, as
      // EditSuggested and EditTag in tags.go do it.
      case "EditSuggested":
      case "EditTag": {
        const kept = method === "EditTag";
        const t = kept ? stubTags.find((t) => t.id === Number(args[0])) : stubSuggested.find((t) => t.link === args[0]);
        if (!t) throw new Error(`there is no tag ${args[0]}`);
        const [field, words] = (kept ? args.slice(1) : args.slice(2)) as [TagField, string];
        const now = { name: t.name, x: t.x, farcaster: t.farcaster, [field]: words.trim().replace(/^@/, "") };
        if (!now.name) throw new Error("a tag needs a name, as the brief names them in words");
        if (!now.x && !now.farcaster) throw new Error("a tag needs an account on X or on Farcaster");
        if (now.x && !/^\w{1,15}$/.test(now.x)) throw new Error(`"${now.x}" is no handle on X: letters, digits and _, at most 15`);
        Object.assign(t, now, { handle: now.x || now.farcaster });
        return kept ? { ...t } : null;
      }
      case "RemoveTag": {
        const id = Number(args[0]);
        const [from, to] = args[1] ? [stubTags, stubNever] : [stubNever, stubTags];
        const i = from.findIndex((t) => t.id === id);
        if (i >= 0) to.push(...from.splice(i, 1));
        return null;
      }
      case "ForgetTag": {
        for (const list of [stubTags, stubNever]) {
          const i = list.findIndex((t) => t.id === Number(args[0]));
          if (i >= 0) list.splice(i, 1);
        }
        return null;
      }
      case "OpenLink":
        (window as any).__openedLink = args[0];
        return null;
      case "OpenProfile":
        (window as any).__openedProfile = `${args[0]}:${args[1]}`;
        return null;
      case "OpenSource":
        (window as any).__openedSource = args[0];
        return null;
      case "OpenNewest":
        (window as any).__openedNewest = args[0];
        return null;
      case "Shortcuts":
        return { ...stubShortcuts };
      case "SetShortcuts": {
        const keys = args[0] as Record<string, string>;
        const used = Object.values(keys).filter((k) => k);
        if (new Set(used).size !== used.length) throw new Error("one key for two acts");
        stubShortcuts = { ...keys };
        return { ...stubShortcuts };
      }
      case "Sources":
        return sourcesNow();
      case "SourceAddress": {
        const m = /^(?:https?:\/\/)?(?:www\.)?(?:x|twitter)\.com\/(\w{1,15})/i.exec(String(args[0]).trim());
        return m ? `https://x.com/${m[1]}` : "";
      }
      case "AddSources": {
        // A list of links adds each, as AddSources in sources.go does: one
        // there already counts as there, and one refused stays with why.
        const parts = String(args[0]).split(/[\s,;]+/).filter(Boolean);
        if (parts.length < 2 || !parts.every((p) => /^(https?:\/\/)?[^\s/:]+\.[^\s/:]+/i.test(p))) {
          const row = Answers.ByName("AddSource", args[0], args[1]) as { id: number };
          return { added: 1, ids: [row.id], there: 0, left: "", why: "" };
        }
        const out = { added: 0, ids: [] as number[], there: 0, left: [] as string[], why: [] as string[] };
        for (const p of parts) {
          try {
            out.ids.push((Answers.ByName("AddSource", p, args[1]) as { id: number }).id);
            out.added++;
          } catch (e) {
            const why = String((e as Error).message);
            if (why.endsWith("there already")) out.there++;
            else (out.left.push(p), out.why.push(`${p}: ${why}.`));
          }
        }
        return { added: out.added, ids: out.ids, there: out.there, left: out.left.join(" "), why: out.why.join(" ") };
      }
      case "AddSource": {
        const text = String(args[0]).trim();
        if (srcRows.some((r) => r.name.toLowerCase() === text.toLowerCase())) throw new Error(`${text}: this source is there already`);
        if (/^https?:\/\/[^/]*example\.com/.test(text)) throw new Error("there is no feed and no forum at this link");
        if (/^(https?:\/\/)?github\.com\//.test(text)) throw new Error("the app reads no source on GitHub. Research opens its pages where a story links to one");
        const kind = /^(https?:\/\/)?(www\.)?(x|twitter)\.com\//.test(text)
          ? "X"
          : /^(https?:\/\/)?(farcaster\.xyz|warpcast\.com)\//.test(text)
            ? "Farcaster"
            : /^(search|tweets):/i.test(text)
              ? "Search"
              : text.includes(".")
                ? "Feed"
                : "";
        if (!kind) throw new Error("this names no source. A search is added as search: and its words");
        const row = { ...srcRow(Math.max(0, ...srcRows.map((r) => r.id)) + 1, text, kind, "new", "New", 0, 0, kind === "X" || kind === "Search" ? 0 : -1), checked: null as unknown as string, ...(args[1] ? { state: "wire" } : {}) };
        srcRows.push(row);
        return { ...row };
      }
      case "RemoveSource": {
        const i = srcRows.findIndex((r) => r.id === args[0]);
        if (i < 0) throw new Error(`there is no source ${args[0]}`);
        srcRemoved.set(srcRows[i].id, { row: srcRows[i], at: i });
        srcRows.splice(i, 1);
        return null;
      }
      case "AcceptSource":
      case "PauseSource":
      case "ResumeSource":
      case "BringBackSource": {
        const r = srcRows.find((o) => o.id === args[0]);
        const to = { AcceptSource: ["suggested", "probation"], PauseSource: ["", "paused"], ResumeSource: ["paused", "active"], BringBackSource: ["retired", "probation"] }[method as string]!;
        if (!r || (to[0] && r.state !== to[0] && !(method === "BringBackSource" && r.state === "wire")) || (!to[0] && r.state !== "active" && r.state !== "probation")) throw new Error(`the source ${args[0]} cannot be moved so`);
        srcActs.set(r.id, { state: r.state, life: r.life });
        r.state = to[1];
        r.life = to[1] === "probation" ? "On probation, 20 briefs left" : to[1] === "paused" ? "Paused" : "";
        return null;
      }
      case "WireSource": {
        const r = srcRows.find((o) => o.id === args[0]);
        if (!r || !["active", "probation", "paused", "retired"].includes(r.state)) throw new Error(`the source ${args[0]} cannot be made a wire`);
        srcActs.set(r.id, { state: r.state, life: r.life, moved: r.moved });
        r.state = "wire";
        r.life = "A wire since today, its links followed to where its news started";
        r.moved = new Date().toISOString();
        return null;
      }
      case "NameSource": {
        const r = srcRows.find((o) => o.id === args[0]);
        if (!r) throw new Error(`there is no source ${args[0]} to name`);
        if (String(args[1]).length > 60) throw new Error("a name is at most 60 characters");
        r.name = String(args[1]) || r.address.replace(/^https:\/\//, "");
        return null;
      }
      case "KeepSource": {
        const r = srcRows.find((o) => o.id === args[0]);
        if (!r || !r.costly) throw new Error(`the source ${args[0]} is not suggested for removal`);
        srcActs.set(r.id, { state: r.state, life: r.life, costly: true });
        r.costly = false;
        r.life = "";
        return null;
      }
      case "UndoSource": {
        const r = srcRows.find((o) => o.id === args[0]);
        const was = srcActs.get(args[0] as number);
        if (!r || !was) throw new Error("there is nothing to undo on this source");
        srcActs.delete(r.id);
        Object.assign(r, was);
        return null;
      }
      case "PutBackSource": {
        const g = srcRemoved.get(args[0] as number);
        if (!g) throw new Error(`there is no source ${args[0]} to put back`);
        srcRemoved.delete(g.row.id);
        srcRows.splice(Math.min(g.at, srcRows.length), 0, g.row);
        return null;
      }
      case "StayOpen":
      case "PublishWaits":
        (window as any).__stayed = ((window as any).__stayed ?? 0) + 1;
        return null;
      case "OpenCommit":
        (window as any).__openedCommit = true;
        return null;
      case "OpenBuildChanges":
        (window as any).__openedBuilds = args;
        return null;

      // A report is made in a moment, and its name is the Go side's.
      case "ReportProblem":
        (window as any).__reported = { what: args[0] };
        return new Promise((done) => setTimeout(() => done("/Users/tim/Desktop/The Ether Times report 2026-12-09 21.40.zip"), 400));
      case "OpenReport":
        (window as any).__openedReport = ((window as any).__openedReport ?? 0) + 1;
        return null;
      case "ReportWindowOpen":
        return false;
      case "ReportDraft":
        return draftStub();
      case "SaveReportText":
        reportDraft.text = String(args[0]);
        return null;
      case "AttachPictures":
        return new Promise((done) => setTimeout(() => done(attachStub(1)), 300));
      case "AttachPasted":
        return attachStub(1);
      case "RemovePicture":
        reportDraft.pictures = reportDraft.pictures.filter((p) => p.id !== args[0]);
        reportGone.add(String(args[0]));
        return draftStub();
      case "ClearReport":
        reportDraft.text = "";
        reportDraft.pictures = [];
        reportGone.clear();
        return draftStub();
      case "PutBackPicture":
        reportGone.delete(String(args[0]));
        reportDraft.pictures.push({ id: String(args[0]), name: `${args[0]}.png`, width: 1728, height: 1117 });
        reportDraft.pictures.sort((a, b) => Number(a.id.slice(1)) - Number(b.id.slice(1)));
        return draftStub();
      // Dictate: a recording that hears two sentences a word at a time,
      // settling each at the pause after it, the way listen.go does.
      case "Listen":
        return dictateStart(String(args[0] ?? ""));
      case "StopListening":
        return dictateStop();
      case "CancelListening":
        dictateDrop();
        return null;
      // The script goes on as it was, but says it took the ask in.
      case "SettleListening":
      case "BreakListening":
        if (dict) dict.asked++;
        return null;

      // The real notices kept in notices/, so the page is looked at with
      // most of what it will really show.
      case "Licences":
        return noticeList;
      case "LicenceText":
        return noticeTexts[`../../notices/texts/${String(args[0])}`] ?? "";

      case "AppLog":
        return { ...appLog };
      case "RemoveAppLog":
        Object.assign(appLog, { files: 0, bytes: 0, lines: 0, toasts: [] });
        return { ...appLog };
      // Said, Acted, Opened, ReportAbout, WatchAppLog and ShowAppLog only
      // write or show the log.
      default:
        return null;
    }
  },
};

// Updates, the way updates.go reports them. The build running is pull
// request 18's, or with ?makebuild one made by make, which follows nothing
// until a channel is picked, whatever a build before it picked, and with
// ?updatesoff one with no update key.
// ?prgone is pull request 1's build after the pull request was merged:
// it is not on the list any more, and nothing downloads until another
// channel is picked.
// ?listfails is pull request 1's build, picked by hand, when the channel
// list could not be read since the app started: no channels at all, and a
// check that failed. The pull request is still open, so it must not read
// as closed.
// Picking a channel checks, downloads over two seconds with the ring filling, and
// says ready, the way the Go side does.
const updListeners = new Set<(ev: unknown) => void>();
const updChannels = [
  { id: "main", name: "main", version: "0.1.0-main.9f8e7d6" },
  { id: "pr-3", name: "#3 Collect the sources", version: "0.1.0-pr3.c0ffee1" },
  { id: "pr-1", name: "#1 The app, the folders and the keys", version: "0.1.0-pr1.db33a28" },
];
let upd: any = null;
// The download in hand, stopped when another channel is picked, the way
// the Go side stops it.
let updTimers: ReturnType<typeof setTimeout>[] = [];
const updNow = () => {
  if (upd) return upd;
  const local = location.search.includes("makebuild");
  const gone = !local && location.search.includes("prgone");
  const fails = location.search.includes("listfails");
  upd = {
    version: local ? "0.1.0-local" : "0.1.0-pr1.db33a28",
    commit: local ? "" : "a1b2c3d4e5f6",
    channel: local ? "" : "pr-1",
    off: location.search.includes("updatesoff")
      ? "This build has no update key yet, so it cannot tell a build of ours from anybody else's."
      : "",
    channels: fails ? [] : gone ? updChannels.filter((c) => c.id !== "pr-1") : updChannels,
    picked: fails ? "pr-1" : "",
    follows: local || gone || fails ? "" : "pr-1",
    gone: gone ? "pr-1" : "",
    // ?unbuilt: a push to the channel whose build has not come yet.
    building: location.search.includes("unbuilt") ? "6ceea6d1f2a3" : "",
    // How long it still takes: ?unbuilt=waiting for a Mac, ?unbuilt=late.
    left: location.search.includes("unbuilt=waiting")
      ? { seconds: 335, share: 0.07, slow: "waiting" }
      : location.search.includes("unbuilt=late")
        ? { seconds: 105, share: 0.71, slow: "late" }
        : location.search.includes("unbuilt")
          ? { seconds: 230, share: 0.36, slow: "" }
          : null,
    // ?buildfailed: the newest commit of the channel has no build.
    failed: location.search.includes("buildfailed") ? "6ceea6d1f2a3" : "",
    // A channel gone is the phase gone, whatever else, the way settle in
    // updates.go keeps it.
    phase: gone ? "gone" : local ? "" : fails ? "failed" : "current",
    // ?canbuild: a Mac with what a build needs, so the icon offers Build
    // on this Mac. ?buildmode: that mode picked already.
    mode: location.search.includes("buildmode") ? "build" : "",
    canBuild: location.search.includes("canbuild") || location.search.includes("buildmode"),
    here: false,
    step: "",
    next: "",
    nextName: "",
    nextCommit: "",
    checked: local ? "0001-01-01T00:00:00Z" : new Date(Date.now() - 7 * 60_000).toISOString(),
    written: 0,
    total: 0,
    problem: fails ? "The channel list answered 404 Not Found." : "",
  };
  return upd;
};
const updSend = () => updListeners.forEach((fn) => fn({ data: { ...upd } }));
const updFetch = (channel: string) => {
  updTimers.forEach((t) => clearTimeout(t));
  updTimers = [];
  // A list that cannot be read fails the check and says nothing about the
  // channel, the way checkOnce in updates.go does.
  if (location.search.includes("listfails")) {
    Object.assign(upd, { phase: "checking" });
    updSend();
    updTimers.push(setTimeout(() => {
      Object.assign(upd, { phase: "failed", problem: "The channel list answered 404 Not Found.", checked: new Date().toISOString() });
      updSend();
    }, 80));
    return;
  }
  // Following nothing, a build made by make before a channel is picked,
  // has nothing to look for, the way check in updates.go does.
  if (!channel) return;
  const ch = upd.channels.find((c: any) => c.id === channel);
  if (!ch) {
    Object.assign(upd, { phase: "gone", gone: channel, follows: "", next: "", written: 0, total: 0 });
    updSend();
    return;
  }
  Object.assign(upd, { follows: ch.id, gone: "", ended: "", next: "", nextName: "", written: 0, total: 0 });
  // A check that finds nothing is over at once, the way the real one is
  // when the list is cached, which is what the page has to hold on to.
  upd.phase = "checking";
  updSend();
  // Built here: the three steps of updates/build, then ready, the way
  // checkBuild in building.go goes.
  // The newest commit is 9f8e7d6, so a build of it running is current.
  if (upd.mode === "build" && !upd.commit.startsWith("9f8e7d6")) {
    updTimers.push(setTimeout(() => {
      Object.assign(upd, { phase: "building", step: "fetch", next: "", nextCommit: "9f8e7d6c5b4a", checked: new Date().toISOString() });
      updSend();
      const steps = ["make", "stage"];
      const step = () => {
        const next = steps.shift();
        if (next) {
          upd.step = next;
          // make is the long step, as it is on a Mac.
          updTimers.push(setTimeout(step, next === "make" ? 1500 : 300));
        } else {
          Object.assign(upd, { phase: "ready", step: "", next: ch.version });
        }
        updSend();
      };
      updTimers.push(setTimeout(step, 300));
    }, 200));
    return;
  }
  if (ch.version === upd.version) {
    updTimers.push(setTimeout(() => {
      Object.assign(upd, { phase: "current", next: "", checked: new Date().toISOString() });
      updSend();
    }, 80));
    return;
  }
  updTimers.push(setTimeout(() => {
    Object.assign(upd, {
      phase: "downloading",
      next: ch.version,
      nextName: ch.name,
      nextCommit: "9f8e7d6c5b4a",
      total: 46e6,
      written: 0,
      checked: new Date().toISOString(),
    });
    updSend();
    const step = () => {
      upd.written = Math.min(upd.total, upd.written + 4.6e6);
      if (upd.written >= upd.total) upd.phase = "ready";
      else updTimers.push(setTimeout(step, 200));
      updSend();
    };
    updTimers.push(setTimeout(step, 200));
  }, 500));
};


// Dictation, see Listen above. Every 250 ms another word is heard, and
// two steps after the last word of a sentence it is settled.
const dictListeners = new Set<(ev: unknown) => void>();
const loudListeners = new Set<(ev: unknown) => void>();
// ?talk=N says the two sentences N times over, a word every 40 ms, for a
// long dictation.
const dictTalk = Number(new URLSearchParams(location.search).get("talk") ?? 1);
const dictScript = Array.from({ length: dictTalk }, (_, i) => [
  `Nothing happened when I pressed Collect${dictTalk > 1 ? ` ${i + 1}` : ""}.`,
  "It came back when I pressed it again.",
]).flat();
let dictCount = 0;
let dict: { id: number; step: number; asked: number; timer: ReturnType<typeof setInterval> } | null = null;
// What has been said after so many steps: the sentences settled and the
// words of the one still being heard.
function dictHeard(step: number): { said: string[]; hearing: string } {
  const said: string[] = [];
  let left = step;
  for (const s of dictScript) {
    const words = s.split(" ");
    if (left >= words.length + 2) {
      said.push(s);
      left -= words.length + 2;
      continue;
    }
    return { said, hearing: words.slice(0, Math.min(left, words.length)).join(" ").replace(/\.$/, "") };
  }
  return { said, hearing: "" };
}
// The field that asked for the recording in hand, as listen.go keeps it:
// another field is refused.
let dictWho = "";
function dictateStart(who: string): number {
  if (dict && dictWho !== who) throw new Error(`dictation is on in ${who.startsWith("report") ? "the report" : "a note"}. Stop it there first`);
  if (dict) return dict.id;
  dictWho = who;
  const id = ++dictCount;
  const now = {
    id,
    step: 0,
    asked: 0,
    timer: setInterval(() => {
      now.step++;
      if (location.search.includes("deaf")) return;
      const heard = dictHeard(now.step);
      // A voice that rises and falls while there are words, and a quiet
      // room after them.
      const level = heard.hearing ? 0.4 + 0.4 * Math.abs(Math.sin(now.step * 1.7)) : 0.05;
      loudListeners.forEach((fn) => fn({ data: { recording: id, level } }));
      // ?ends stops by itself once the sentences are said, the way the Go
      // side does after two minutes without a word.
      if (location.search.includes("ends") && !heard.hearing && now.step > 4) {
        dictateDrop();
        dictListeners.forEach((fn) =>
          fn({ data: { recording: id, said: heard.said, hearing: "", ended: "stopped listening after 2 minutes without a word" } }),
        );
        return;
      }
      dictListeners.forEach((fn) => fn({ data: { recording: id, asked: now.asked, ...heard } }));
    }, dictTalk > 1 ? 40 : 250),
  };
  dict = now;
  return id;
}
function dictateStop(): Promise<unknown> {
  const was = dict;
  dictateDrop();
  if (!was) return Promise.resolve({ recording: 0, said: [] });
  if (location.search.includes("deaf"))
    return new Promise((_, fail) =>
      setTimeout(
        () =>
          fail(
            new Error(
              "the microphone heard nothing. If The Ether Times may not use it, allow it in System Settings, Privacy & Security, Microphone.",
            ),
          ),
        300,
      ),
    );
  const heard = dictHeard(was.step);
  const said = heard.hearing ? [...heard.said, heard.hearing + "."] : heard.said;
  return new Promise((done) => setTimeout(() => done({ recording: was.id, said }), 300));
}
function dictateDrop() {
  if (dict) clearInterval(dict.timer);
  dict = null;
}

// The report's draft, as bugs.go keeps it.
type StubPicture = { id: string; name: string; width: number; height: number };
const reportDraft: { text: string; pictures: StubPicture[]; next: number } = { text: "", pictures: [], next: 0 };
const reportGone = new Set<string>();
function attachStub(n: number) {
  const left: string[] = [];
  for (let i = 0; i < n; i++) {
    if (reportDraft.pictures.length >= 10) {
      left.push(`Screenshot ${reportDraft.next + 1}.png would be more than the 10 pictures and recordings a report takes`);
      continue;
    }
    reportDraft.next++;
    reportDraft.pictures.push({ id: `p${reportDraft.next}`, name: `Screenshot ${reportDraft.next}.png`, width: 1728, height: 1117 });
  }
  return { ...draftStub(), error: left.join(". ") };
}
function draftStub() {
  return { text: reportDraft.text, pictures: reportDraft.pictures.map((p) => ({ ...p })) };
}
{
  const n = Number(new URLSearchParams(location.search).get("pictures") ?? 0);
  if (n > 0) attachStub(n);
}


export const Events = {
  On(name: string, fn: (ev: unknown) => void): () => void {
    // There is no menu bar here, so a probe presses Undo and Redo with
    // window.__menu("undo") and window.__menu("redo").
    if (name === "undo") {
      (window as any).__menu = (what: string) => fn({ data: what });
      return () => delete (window as any).__menu;
    }
    // Cmd+Q heard, with window.__quit("ask") or window.__quit("going").
    if (name === "quit") {
      (window as any).__quit = (what: string) => fn({ data: what });
      return () => delete (window as any).__quit;
    }
    // And Help, Acknowledgements with window.__help().
    if (name === "acknowledgements") {
      (window as any).__help = () => fn({ data: null });
      return () => delete (window as any).__help;
    }
    // What a drop on the report window attached, with
    // window.__dropPictures(n), as bugs.go tells it.
    if (name === "report-draft") {
      (window as any).__dropPictures = (n: number) => fn({ data: attachStub(n) });
      return () => delete (window as any).__dropPictures;
    }
    // What the Go side says of a research, with window.__research({...}),
    // see Researching in api.ts.
    if (name === "research") {
      (window as any).__research = (r: unknown) => fn({ data: r });
      if (atWork) {
        const brief = todayNow().brief;
        [0.6, 0.15].forEach((fraction, i) => fn({ data: { brief, story: `s${i + 2}`, fraction, room: 2 } }));
        fn({ data: { brief, story: "s4", fraction: -1, place: 1, room: 2 } });
      }
      return () => delete (window as any).__research;
    }
    if (name === "dictation") {
      dictListeners.add(fn);
      return () => dictListeners.delete(fn);
    }
    if (name === "loudness") {
      loudListeners.add(fn);
      return () => loudListeners.delete(fn);
    }
    if (name === "setup") {
      setupListeners.add(fn);
      return () => setupListeners.delete(fn);
    }
    if (name === "models") {
      modelsListeners.add(fn);
      return () => modelsListeners.delete(fn);
    }
    if (name === "collecting") {
      colListeners.add(fn);
      return () => colListeners.delete(fn);
    }
    if (name === "finding") {
      findListeners.add(fn);
      return () => findListeners.delete(fn);
    }
    if (name === "working") {
      workListeners.add(fn);
      return () => workListeners.delete(fn);
    }
    if (name === "laboratory") {
      labListeners.add(fn);
      return () => labListeners.delete(fn);
    }
    if (name === "today") {
      todayListeners.add(fn);
      return () => todayListeners.delete(fn);
    }
    if (name === "preview") {
      previewListeners.add(fn);
      return () => previewListeners.delete(fn);
    }
    if (name === "keys") {
      keysListeners.add(fn);
      return () => keysListeners.delete(fn);
    }
    if (name === "updates") {
      updListeners.add(fn);
      return () => updListeners.delete(fn);
    }
    // Check for Updates in the app menu, with window.__checkForUpdates().
    if (name === "show-updates") {
      (window as any).__checkForUpdates = () => {
        updFetch(updNow().picked || updNow().follows || updNow().channel);
        fn({ data: null });
      };
      return () => delete (window as any).__checkForUpdates;
    }
    return () => {};
  },
};
