// A model being downloaded from the settings, the speech model's and the
// language model's alike: the download of its kind as the Go side last
// said it, Download pressed and not answered yet, why the last one
// stopped, and Cancel pressed and not done yet. One of these for each
// card, so the two cards work alike because they are one thing used
// twice, see ModelCard.svelte. Ported from the video app, where a
// download was a job, and here it is a download of models.go.
import { api, errorText, type Download, type ModelKind } from "./api";
import { models } from "./downloads.svelte";

export class Install {
  // Download pressed and the download not reported yet, so a click shows
  // at once.
  starting = $state(false);
  // Why the last download did not start or stopped, said in its line.
  failed = $state("");
  // Cancel pressed. It takes a moment to reach the download.
  cancelling = $state(false);
  // The download of this kind, and that download while it runs.
  readonly download = $derived.by((): Download | undefined => models.of(this.kind));
  readonly running = $derived(this.download?.state === "running" ? this.download : undefined);

  private readonly kind: ModelKind;
  // What the Go side had said when Download was answered. The download
  // is reported before the answer, but the event can reach the window
  // after it, so Starting holds until the next news.
  #answered = $state.raw<unknown>(undefined);

  // Made while a component is set up, which is where its effects belong.
  constructor(kind: ModelKind) {
    this.kind = kind;
    let seen = "";
    $effect(() => {
      const d = this.download;
      const now = d ? `${d.name}:${d.state}` : "";
      if (now === seen) return;
      seen = now;
      if (d?.state === "failed") this.failed = d.error ?? "The download stopped.";
    });
    $effect(() => {
      if (this.running || (this.#answered !== undefined && models.state !== this.#answered)) {
        this.starting = false;
        this.#answered = undefined;
      }
    });
    $effect(() => {
      if (!this.running) this.cancelling = false;
    });
  }

  // Starts the download start asks for.
  async start(start: () => Promise<void>) {
    this.failed = "";
    this.starting = true;
    try {
      await start();
      if (this.starting) this.#answered = models.state;
    } catch (err) {
      this.failed = errorText(err);
      this.starting = false;
    }
  }

  // Stops the one running. What has arrived stays, and Download carries
  // on from it.
  async cancel(onerror: (why: string) => void) {
    if (!this.running) return;
    this.cancelling = true;
    try {
      await api.cancelDownload(this.kind);
    } catch (err) {
      onerror(errorText(err));
    }
  }

  // How far the running one has come, or -1 where it cannot say.
  get fraction(): number {
    const f = this.running?.fraction ?? -1;
    return f >= 0 ? f : -1;
  }
}
