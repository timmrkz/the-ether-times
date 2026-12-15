// Which tab of Sources shows, kept outside the page, so Collect on Today
// can open Sources at the sources that failed.

import type { Tab } from "./sources";

export const sourcesShow = $state<{ tab: Tab }>({ tab: "sources" });
