// Where the app's updates stand, read in two places: the Updates page,
// which says it in words, and Updates at the foot of the sidebar, which
// wears a dot for it. Both read the one state kept here and the one mark
// worked out from it, so the sidebar never says less than the page, or
// something else. Tim followed a pull request that closed, and the page
// wore the warning while the sidebar showed nothing. See
// docs/UPDATES.md.

import { api, errorText, onUpdates, size, type UpdateState } from "./api";
import { said } from "./said";

// A check that finds nothing is over in a tenth of a second, which is
// a flash nobody can read: the button lit and went out and the line
// under the build changed and changed back. So looking is shown for at
// least this long, the answer after it, on the page and in the sidebar.
const LOOK_AT_LEAST = 1400;

// What the line under the build starts with. look is work running, the
// dot that pulses, and new a build waiting to be picked up, a dot. Something that
// needs a look is the triangle, warn or err. ok is the check, and idle and
// off show nothing.
export type Mark = "" | "off" | "look" | "new" | "err" | "warn" | "ok" | "idle";

// A channel is what it is and nothing more: a branch or a pull request
// by its number. The pull request's title says what it is about, which
// is not what is being picked here. Customers will see releases the same
// way, by their version.
export const channelName = (id: string) => (id.startsWith("pr-") ? `PR #${id.slice(3)}` : `Branch ${id}`);

// The build running, as Updates at the foot of the sidebar names it: the
// channel it came from, PR #174 or Branch main, and the version only
// for a build with none, one made by make. The whole version,
// 0.3.0-pr174.6648c23, took the row's room and cut Updates short, as
// Tim showed on 17 December 2026. It stays at the head of the Updates
// page, with the commit.
export const buildName = (u: UpdateState | null) => (!u ? "" : u.channel ? channelName(u.channel) : u.version);

// The channel followed, as updates.Followed has it: the one picked, or
// the one a build from a channel came from. Empty for a build made on
// the Mac until a channel is chosen.
export const following = (u: UpdateState | null) => (u ? u.picked || u.follows || u.gone || u.channel || "" : "");

// What became of the pull request followed that has gone, in a word: merged
// in the colour of a warning, closed without a merge in the colour of an
// error. The user followed a pull request that was merged and the page
// called it closed. One the channel list says neither of is not open.
export function ended(u: UpdateState | null): { word: string; tone: "warn" | "err" } {
  if (u?.ended === "merged") return { word: "merged", tone: "warn" };
  if (u?.ended === "closed") return { word: "closed", tone: "err" };
  return { word: "not open", tone: "warn" };
}

// The pull request followed no longer merges into main. Its builds
// still come, but CI does not run on them, so it wears the colour of a
// warning, the way one that was merged does.
export const conflicted = (u: UpdateState | null) => {
  const f = following(u);
  return !!u?.channels?.some((c) => c.id === f && c.conflict);
};

// The channel followed has no build published yet, from GitHub. Its
// first build is still to come, so the page never calls it up to date.
export const unbuilt = (u: UpdateState | null) => {
  const f = following(u);
  return !!u?.channels?.some((c) => c.id === f && c.noBuild);
};

function when(checked: string | undefined, now: number): string {
  if (!checked) return "";
  const at = Date.parse(checked);
  // Go's zero time is the year 1.
  if (!isFinite(at) || at < Date.UTC(2000, 0, 1)) return "";
  if (now - at < 60_000) return "Checked just now.";
  const t = new Date(at);
  return `Checked at ${String(t.getHours()).padStart(2, "0")}:${String(t.getMinutes()).padStart(2, "0")}.`;
}

const short = (commit: string) => commit.slice(0, 7);

// How long GitHub's build still takes, as Tim asked on 27 December 2026.
// In whole minutes, since half are off by 30 seconds and more. A build
// that runs over its usual time says only what comes after the part it is
// in, since when that part ends nobody knows.
function timeLeft(u: UpdateState): string {
  if (!u.left) return "";
  const { seconds, slow } = u.left;
  const minutes = Math.round(seconds / 60);
  const about = minutes < 1 ? "less than a minute" : minutes === 1 ? "about a minute" : `about ${minutes} minutes`;
  if (slow === "waiting") return `Waiting for a Mac at GitHub, then ${about}.`;
  if (slow === "llama") return `llama-server is built first, then ${about}.`;
  if (slow === "late") return minutes < 1 ? "Longer than usual." : `Longer than usual, at least ${minutes} more minute${minutes === 1 ? "" : "s"}.`;
  return `${about[0].toUpperCase()}${about.slice(1)} left.`;
}

// How much of the newer commit's build GitHub has done, for the rule along
// the foot of Check, which stays a button to press, or -1 where the page
// says nothing of that build. A look asked for meanwhile leaves the rule
// as it stands, since what is done is still done.
export function buildShare(u: UpdateState | null): number {
  if (!u?.building || !u.left || u.mode === "build") return -1;
  return u.phase === "current" || u.phase === "checking" ? u.left.share : -1;
}

// The step a build on this Mac is at, in what it does.
const stepWords: Record<string, string> = {
  fetch: "Fetching it from GitHub.",
  make: "Running make.",
  stage: "Putting it beside the app.",
};

// Where things stand, in the words of the line under the build: its mark,
// what it is in a few words, then what that means. working is the work
// Relaunch waits for, in its own words, empty when there is none.
//
// When GitHub did not answer which pull requests are open, the line says
// so wherever the list is what there is to look at next, so a list of
// main alone never passes for all there is. Up to date turns into the
// warning itself, its mark the triangle and its head in the colour of a
// warning, as Tim picked from the drawings on 20 December 2026, after a
// sentence at the end of the line read too long to him. Any other state,
// a build failed, one being built or a pull request merged, keeps its
// own head, which matters more, and says it in a short note under it in
// the same colour. On 20 December 2026 GitHub answered 503 for a minute,
// and Tim saw main alone with nothing saying why. The next look asks
// again.
//
// A build that did not go in as the app quit is said in the same note, in
// any state: the build is found again a moment later and is ready as if
// nothing had happened, and the app opens as the old build.
export function standing(
  u: UpdateState | null,
  how: { working?: string; now?: number } = {},
): { mark: Mark; head: string; more: string; note: string; warned: boolean } {
  const notIn = u?.notIn ? `The last update did not go in: ${u.notIn}.` : "";
  const s = { ...where(u, how), note: notIn, warned: false };
  if (!u?.unlisted || u.off || (u.phase !== "current" && u.phase !== "gone")) return s;
  const pulls = (u.channels ?? []).some((c) => c.id.startsWith("pr-"));
  const list = pulls ? "Showing the last list." : "No pull requests yet.";
  if (s.mark === "ok")
    return { ...s, mark: "warn", warned: true, head: "GitHub not answering", more: `${channelName(following(u))} is up to date. ${list}` };
  return { ...s, note: `GitHub not answering. ${list} ${notIn}`.trim() };
}

function where(
  u: UpdateState | null,
  how: { working?: string; now?: number } = {},
): { mark: Mark; head: string; more: string } {
  if (!u) return { mark: "", head: "", more: "" };
  if (u.off) return { mark: "off", head: "This build does not update itself", more: u.off };
  const now = how.now ?? Date.now();
  const working = how.working ?? "";
  const followingName = following(u) ? channelName(following(u)) : "";
  const next = u.next ?? "";
  // A commit pushed to the channel whose build has not come yet. The build
  // there is is still offered, it is the newest there is, but never as
  // the newest commit: a build of the commit before was once tested as
  // the fix it did not have yet.
  // Builds made on this Mac, the mode Tim picks on the icon beside
  // Check, as he asked on 17 December 2026. GitHub's builds then say
  // nothing here: a commit being built there, or failed there, is not
  // what this Mac waits for.
  const here = u.mode === "build";
  const building = u.building && !here ? short(u.building) : "";
  const left = building ? timeLeft(u) : "";
  const stillBuilding = building ? ` ${building} is being built. ${left}`.trimEnd() : "";
  // GitHub's build of the very commit made on this Mac, which takes its
  // place for the Developer ID, is not newer, so it is not called so.
  const signed = !here && u.here && next !== "" && next === u.version;
  // A build of another channel than the one running is that channel's,
  // which may be older: main's last build was, for Tim on a pull request
  // he had just merged on 22 December 2026.
  const other = followingName !== "" && following(u) !== u.channel;
  const coming = signed ? "GitHub's build of this commit" : other ? `The build of ${followingName}` : "A newer build";
  switch (u.phase) {
    case "checking":
      return {
        mark: "look",
        head: here ? "Looking for a newer commit" : "Looking for a newer build",
        more: followingName ? `Of ${followingName}.` : "",
      };
    // Work running, the same as looking: the commit, and the step make is
    // at in the words of what it does.
    case "building":
      return {
        mark: "look",
        head: "Building the newest commit here",
        more: `${short(u.nextCommit)}. ${stepWords[u.step] ?? ""}`.trim(),
      };
    case "downloading": {
      const part = u.total > 0 ? `${Math.floor((u.written / u.total) * 100)} % of ${size(u.total)}.` : "";
      // Work running, the same as looking.
      return { mark: "look", head: `${coming} is downloading`, more: `${next}. ${part}${stillBuilding}`.trim() };
    }
    case "ready":
      return {
        mark: "new",
        head: `${coming} is ready`,
        // A newer commit that did not build while this one waits says so
        // after it, where the build would have been.
        more: here
          ? `${next}, built on this Mac. Relaunch to finish updating, or it goes in when you quit. ${u.problem}`.trim()
          : working
          ? `${next}. Relaunch once ${working} is done, or it goes in when you quit.${stillBuilding}`
          : `${next}. Relaunch to finish updating, or it goes in when you quit.${stillBuilding}`,
      };
    case "failed":
      return {
        mark: "err",
        head: here ? "Nothing was built" : "The check did not get through",
        more: `${u.problem} ${when(u.checked, now)}`.trim(),
      };
    // The channel's newest build went in and did not start, so the build
    // before it was put back. The app does not take it again by itself.
    // Check takes it all the same, and the next build of the channel goes
    // in as usual.
    case "unstarted":
      return {
        mark: "err",
        head: "The newest build did not start",
        more: `${next}. The build before it is still the one running. Click Check to try it again, or the next build goes in as usual. ${when(u.checked, now)}`.trim(),
      };
    // The newest build is here, and a newer commit is on its way. Work
    // running somewhere else.
    case "current":
      if (unbuilt(u) && building)
        return {
          mark: "look",
          head: "Its first build is being built",
          more: `${building}.${left && ` ${left}`} ${followingName} has no build yet. ${when(u.checked, now)}`.trim(),
        };
      if (unbuilt(u) && u.failed)
        return {
          mark: "err",
          head: `The build of ${short(u.failed)} failed`,
          more: `${followingName} has no build yet. ${when(u.checked, now)}`.trim(),
        };
      if (unbuilt(u))
        return {
          mark: "idle",
          head: "No build yet",
          more: `${followingName} has no build published yet. Its first build comes in once GitHub has made it. ${when(u.checked, now)}`.trim(),
        };
      if (building)
        return {
          mark: "look",
          head: "A newer commit is being built",
          more: `${building}.${left && ` ${left}`} This is the build before it, the newest of ${followingName} so far. ${when(u.checked, now)}`.trim(),
        };
      // The newest commit's build failed, was cancelled or was not
      // published, so the build there is is not the channel as it is.
      // Up to date was said here while a failed build was run again.
      if (u.failed && !here)
        return {
          mark: "err",
          head: `The build of ${short(u.failed)} failed`,
          more: `This is the build before it, the newest of ${followingName} that was built. ${when(u.checked, now)}`.trim(),
        };
      if (conflicted(u))
        return {
          mark: "warn",
          head: "Up to date",
          more: `This is the newest build of ${followingName}. It conflicts with main, so CI has not tested it. ${when(u.checked, now)}`.trim(),
        };
      return {
        mark: "ok",
        head: "Up to date",
        more: `This is the newest ${here ? "commit" : "build"} of ${followingName}. ${when(u.checked, now)}`.trim(),
      };
    // The pull request followed was merged or closed. Nothing downloads
    // by itself: which channel to follow next is the person's to say.
    case "gone": {
      const { word, tone } = ended(u);
      return {
        mark: tone,
        head: `${channelName(u.gone)} is ${word}`,
        more: "Nothing downloads until you choose what to follow next.",
      };
    }
  }
  // A build made on the Mac follows nothing until a channel is chosen,
  // whatever an earlier build picked. Choosing one follows it fully, so
  // looking is the next thing this line says.
  if (!followingName) {
    return {
      mark: "idle",
      head: "Built on this Mac",
      more: "It stays as it is until you choose a channel to follow.",
    };
  }
  // A build from a channel, in the moment before its first look has
  // answered.
  return { mark: "idle", head: "Not checked yet", more: "It looks when the app starts and every minute." };
}

// The dot Updates in the sidebar wears for where things stand, as the
// classes of app.css's .dot, empty for none, and the dot before the line
// under the build on the page, so the two never differ. Work running is
// the pulse, busy, so it is seen from any page and on the page itself:
// Tim saw a newer commit being built pulse in the sidebar while the page
// showed a grey dot standing still, on 17 Dec 2026. Otherwise it is the page's mark in
// the colour the page wears it in, standing still: the accent for a build
// ready, or, on a pull request in conflict, the colour of a warning, and
// a triangle on the page is a dot in the triangle's colour. All is well, the check, is no dot: the sidebar only
// speaks when there is something to look at.
export function updatesDot(u: UpdateState | null): string {
  const { mark } = standing(u);
  const warn = conflicted(u) ? " warn" : "";
  switch (mark) {
    case "look":
      return `busy${warn}`;
    case "new":
      return `ready${warn}`;
    case "warn":
      return "warn";
    case "err":
      return "err";
  }
  return "";
}

export class Updates {
  // What is on screen, which trails what the Go side last said while a
  // check is held.
  shown = $state<UpdateState | null>(null);
  // Why nothing could be read yet, which the page says in its place. Once
  // something is shown it stays, and no failed read takes it away.
  problem = $state("");
  #latest: UpdateState | null = null;
  #lookingSince = 0;
  #held: ReturnType<typeof setTimeout> | undefined;
  // Events heard so far, so an answer to an asking that an event came
  // after is known to be the older of the two.
  #told = 0;
  #dot = "";

  // Takes what the Go side said, or what a click shows at once.
  heard(u: UpdateState) {
    this.#latest = u;
    if (u.phase === "checking") {
      if (this.shown?.phase !== "checking") this.#lookingSince = Date.now();
      clearTimeout(this.#held);
      this.#show(u);
      return;
    }
    // Only the looking is held. Everything else the answer brings, the
    // channel list above all, is shown at once: a list held back with
    // the looking offered the channels from before the check, which the
    // app now listens to from its start, so the page opened in the middle
    // of a check that began before it.
    const left = LOOK_AT_LEAST - (Date.now() - this.#lookingSince);
    if (this.shown?.phase === "checking" && left > 0) {
      clearTimeout(this.#held);
      this.#show({ ...u, phase: "checking" });
      this.#held = setTimeout(() => this.#latest && this.#show(this.#latest), left);
      return;
    }
    this.#show(u);
  }

  #show(u: UpdateState) {
    this.shown = u;
    this.problem = "";
    const dot = updatesDot(u);
    if (dot === this.#dot) return;
    this.#dot = dot;
    const s = standing(u);
    said(`updates: the sidebar's dot is ${dot || "none"}, ${s.head}`, { level: "debug" });
  }

  // Asks the Go side where things stand. Asking also reads the channel
  // list, and what that read found is sent as an event, which can arrive
  // before the answer to the asking does. The answer is then the older of
  // the two, and it emptied the list again, so it only counts while no
  // event has come since it was asked.
  ask(): Promise<void> {
    const at = this.#told;
    return api
      .updates()
      .then((u) => {
        if (this.#told === at) this.heard(u);
      })
      .catch((e) => {
        if (!this.shown) this.problem = errorText(e);
      });
  }

  // Listens from the start of the app until it closes.
  listen(): () => void {
    const off = onUpdates((u) => {
      this.#told++;
      this.heard(u);
    });
    void this.ask();
    return () => {
      off();
      clearTimeout(this.#held);
    };
  }
}

export const updates = new Updates();
