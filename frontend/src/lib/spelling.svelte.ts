// Whether the words typed in the app are checked for spelling and grammar,
// as Settings has it, for every field somebody writes words in. A field
// follows it with its own spellcheck, so turning it over needs no restart.
// Each window reads it as it opens, and Settings says what it just read.

import { api, type EditorSetting } from "./api";

class Spelling {
  on = $state(true);

  // read keeps what the settings say, where they were read at all.
  read(all: EditorSetting[]) {
    const s = all.find((s) => s.key === "check_spelling");
    if (s) this.on = s.value === true;
  }

  // Settings that cannot be read are said on Settings, and the check stays
  // as it was.
  load(): Promise<void> {
    return api
      .editorSettings()
      .then((all) => this.read(all))
      .catch(() => {});
  }
}

export const spelling = new Spelling();
