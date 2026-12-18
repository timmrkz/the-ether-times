import type { KeyState } from "./api";

// What the row of a key in Settings says under its name: whether a key
// is saved, and for the sign-in to X, which the app makes by connecting,
// the account it posts as. The key itself is never read back.
export function keyLine(k: KeyState): string {
  if (!k.connect) return k.saved ? "Saved" : "Not saved";
  if (!k.saved) return "Not connected";
  return k.account ? `Connected as @${k.account}` : "Connected";
}
