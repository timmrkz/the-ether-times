// Takes the place of the Wails runtime when the interface runs against the
// real Go side through the bridge, see cmd/ethertimes-app/bridge_test.go.
// A call is a POST to /call, and what the Go side tells the interface
// comes as server-sent events on /events. Nothing here knows what any
// call or event means: that is the Go side's, which is the point of it.

type Listener = (ev: { data: unknown }) => void;
const listeners = new Map<string, Set<Listener>>();

// The calls made, how each ended and whether a frame was drawn since,
// for a walk to read.
const calls: { name: string; args: unknown[]; failed?: string; drawn?: boolean }[] = [];
(window as any).__calls = calls;
// Settled once the interface is listening, so a walk acts only once the
// interface can hear what its acts set off.
let opened = () => {};
(window as any).__listening = new Promise<void>((done) => (opened = done));

let source: EventSource | null = null;
function listen() {
  if (source) return;
  source = new EventSource("/events");
  source.onopen = () => opened();
  source.onmessage = (message) => {
    const { name, data } = JSON.parse(message.data) as { name: string; data: unknown };
    heard[name] = (heard[name] ?? 0) + 1;
    for (const fn of listeners.get(name) ?? []) fn({ data });
  };
}
// How many times the interface has been told something of each name.
const heard: Record<string, number> = {};
(window as any).__heard = heard;

// The calls out, so a walk can wait until every answer is in and drawn.
// An answer often has the page ask again, Z's for the story as it is now,
// so the page is settled only once a frame was drawn with no call out:
// told a frame after the first answer, a walk read what the second was
// still to change, issue 367.
let out = 0;
let idle: (() => void)[] = [];
(window as any).__settled = () =>
  new Promise<void>((done) => {
    idle.push(done);
    if (out === 0) requestAnimationFrame(drawn);
  });
function drawn() {
  if (out > 0) return;
  const now = idle;
  idle = [];
  now.forEach((done) => done());
}

// The calls a walk holds back, by name, so it can read what the page
// draws while an answer is still on its way, in every frame of it, and
// then let them go. A call held is out, so __settled waits for it.
const held = new Map<string, (() => void)[]>();
(window as any).__hold = (name: string) => held.set(name, held.get(name) ?? []);
(window as any).__release = (name: string) => {
  const waiting = held.get(name) ?? [];
  held.delete(name);
  waiting.forEach((go) => go());
};

export const Call = {
  async ByName(name: string, ...args: unknown[]): Promise<unknown> {
    const call: (typeof calls)[number] = { name: name.split(".").pop() ?? name, args };
    calls.push(call);
    out++;
    try {
      const waiting = held.get(call.name);
      if (waiting) await new Promise<void>((go) => waiting.push(go));
      const answer = await fetch("/call", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name, args }),
      });
      const body = await answer.text();
      if (!answer.ok) {
        call.failed = body.trim();
        throw new Error(call.failed);
      }
      return body ? JSON.parse(body) : null;
    } finally {
      out--;
      // Once the answer is drawn, the frame after it.
      requestAnimationFrame(() => (call.drawn = true));
      if (out === 0) requestAnimationFrame(drawn);
    }
  },
};

export const Events = {
  On(name: string, fn: Listener): () => void {
    listen();
    let set = listeners.get(name);
    if (!set) listeners.set(name, (set = new Set()));
    set.add(fn);
    return () => set.delete(fn);
  },
};
