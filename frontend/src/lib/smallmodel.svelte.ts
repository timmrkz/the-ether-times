// A small model in Settings: the embedding model or the reading model. There is one of
// each kind, with Download beside it while it is not here, and folded under it once it is.

import { size, smallRow, type SmallModel } from "./api";
import { Install } from "./install.svelte";
import { smallOptions, smallStanding } from "./standing";

// What Settings says of one kind.
export type SmallSaid = {
  kind: "embedding" | "reading";
  // What it does while it is here, and what goes on without it while it is not.
  does: string;
  without: string;
};

export class Small {
  readonly install: Install;
  readonly model = $derived.by(() => this.models()[0]);
  readonly line = $derived.by(() =>
    smallStanding(this.model, this.said, {
      progress: this.install.running,
      running: !!this.install.running,
      starting: this.install.starting,
      failed: this.install.failed,
    }),
  );
  readonly options = $derived.by(() => smallOptions(this.models()));
  readonly rows = $derived.by(() => this.here().map(smallRow));
  readonly room = $derived.by(() => size(this.here().reduce((sum, m) => sum + m.onDisk, 0)));

  // Made while a component is set up, as Install is.
  constructor(
    readonly said: SmallSaid,
    private readonly models: () => SmallModel[],
    readonly fetch: (name: string) => Promise<void>,
    readonly remove: (name: string) => Promise<void>,
  ) {
    this.install = new Install(said.kind);
  }

  private here() {
    return this.models().filter((m) => m.installed);
  }

  download = () => {
    const m = this.model;
    if (m && !m.installed) void this.install.start(() => this.fetch(m.name));
  };
}
