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
// still. Only work in hand is marked: a download that failed is said on
// the Settings page, which clears it when another model is chosen, and a
// dot kept here would outlive it. Asked for by Tim, so work on Settings is
// seen from any page.
export function settingsDot(state: ModelsState | null): "" | "off" {
  const downloads = state?.downloads ?? [];
  return downloads.some((d) => d.state === "running") ? "off" : "";
}
