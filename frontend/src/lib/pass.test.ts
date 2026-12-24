import { expect, test, vi } from "vitest";
import { showing } from "./pass";

const app = "wails://localhost";

/** What reached the network, as the pass it showed. */
function shown(input: RequestInfo | URL, init?: RequestInit) {
  const plain = vi.fn<typeof fetch>(async () => new Response());
  void showing("the-pass", plain, app)(input, init);
  const [to, sent] = plain.mock.calls[0];
  return { to, pass: new Headers(sent?.headers).get("X-Ethertimes-Pass"), init: sent };
}

test("a call to the Go side shows the pass, and keeps what Wails put on it", () => {
  const got = shown(new URL(`${app}/wails/runtime`), { method: "POST", headers: { "x-wails-client-id": "a" }, body: "{}" });
  expect(got.pass).toBe("the-pass");
  expect(got.init?.method).toBe("POST");
  expect(got.init?.body).toBe("{}");
  expect(new Headers(got.init?.headers).get("x-wails-client-id")).toBe("a");
});

test("nothing else is shown the pass", () => {
  for (const to of [`${app}/wails/custom.js`, "https://example.com/wails/runtime", `${app}.example.com/wails/runtime`])
    expect(shown(to).pass, to).toBeNull();
});
