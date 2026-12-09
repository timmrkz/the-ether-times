// The models on their way, and the models themselves, as the Go side last
// said them on the models event, see models.go. Heard from the start, so
// Settings opened during a download picks it up rather than starting a
// second.
import { api, onModels, type Download, type ModelKind, type ModelsState } from "./api";

class Models {
  state = $state.raw<ModelsState | null>(null);

  // The download of a kind, running or ended without its model.
  of(kind: ModelKind): Download | undefined {
    return this.state?.downloads.find((d) => d.kind === kind);
  }

  async read() {
    this.state = await api.models();
  }

  listen(): () => void {
    this.read().catch(() => {});
    return onModels((m) => (this.state = m));
  }
}

export const models = new Models();
