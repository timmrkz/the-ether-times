// Which tab of Searches shows, kept outside the page, so it is there on
// coming back, as on Sources and Tags.

import type { SearchesTab } from "./searches";

export const searchesShow = $state<{ tab: SearchesTab }>({ tab: "next" });
