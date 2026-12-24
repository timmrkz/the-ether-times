// The pass of the app's own page. The Go side answers a call only when it
// shows the pass, which it writes into this page's head at every start, so
// a web page that came into the window can call nothing. Wails' runtime
// has no place for a header of ours, so its fetch is given one here, on
// its calls to the Go side and on nothing else. See ourcalls.go.
const CALLS = "/wails/runtime";
const HEADER = "X-Ethertimes-Pass";
const NAME = "ethertimes-pass";

/** A fetch that shows the pass on every call to the Go side. */
export function showing(pass: string, plain: typeof fetch, origin: string): typeof fetch {
  const calls = origin + CALLS;
  return (input, init) => {
    const to = input instanceof Request ? input.url : String(input);
    if (to !== calls && to !== CALLS) return plain(input, init);
    const headers = new Headers(init?.headers ?? (input instanceof Request ? input.headers : undefined));
    headers.set(HEADER, pass);
    return plain(input, { ...init, headers });
  };
}

// Tests have no page, and the preview's page has no pass.
const pass = typeof document === "undefined" ? undefined : document.querySelector<HTMLMetaElement>(`meta[name="${NAME}"]`)?.content;
if (pass) window.fetch = showing(pass, window.fetch.bind(window), location.origin);
