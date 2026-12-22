import type { KeyState } from "./api";

// What the row of a key in Settings says under its name: whether a key
// is saved, and for the sign-in to X, which the app makes by connecting,
// the account it posts as, and that a sign-in from before the app read
// bookmarks is to be connected again. The key itself is never read back.
export function keyLine(k: KeyState): string {
  if (!k.connect) return k.saved ? "Saved" : "Not saved";
  if (!k.saved) return "Not connected";
  if (k.again) return `Posts as @${k.account}. Connect again to read its bookmarks`;
  return k.account ? `Connected as @${k.account}` : "Connected";
}
