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

// The dot Settings wears in the sidebar, in the colour its page wears the
// same thing in, the way Updates wears one, see railDot in
// updates.svelte.ts: a download running is work, a grey dot standing
// still, and a download that failed is red until the next download of its
// kind. A download stopped by hand was meant, so it wears none. Asked for
// by Tim, so work on Settings is seen from any page.
export function settingsDot(state: ModelsState | null): "" | "off" | "err" {
  const downloads = state?.downloads ?? [];
  if (downloads.some((d) => d.state === "running")) return "off";
  if (downloads.some((d) => d.state === "failed")) return "err";
  return "";
}
