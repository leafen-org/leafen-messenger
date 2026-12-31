// This page, and whether another is there still, in another tab: what a page keeps on this device as its own — a file it
// puts up, the words in its boxes — is its own to go on with for as long as it is there, and once it is gone another's.
import { randomUUID } from "@leafen/shared-web/browserCrypto";

const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
// A page that holds a lock by its name for as long as it is there says so in its name: it is known at once then. Without
// locks (an address that isn't https), it is asked.
const HOLDS = "held:";
/** This page, by a name no other has. */
export const PAGE = `${locks ? HOLDS : ""}${randomUUID()}`;
const byLock = (page: string) => (locks && page.startsWith(HOLDS) ? locks : undefined);
// How long another tab has to say that it is there.
const ANSWER_MS = 1_000;

const tabs = typeof BroadcastChannel === "function" ? new BroadcastChannel("leafen-messenger-begun-uploads") : null;
type Said = { asks?: string; here?: string; gone?: string };
const hears = (heard: (said: Said) => void): (() => void) => {
  const hear = (event: MessageEvent<Said>) => void (event.data && heard(event.data));
  tabs?.addEventListener("message", hear);
  return () => tabs?.removeEventListener("message", hear);
};
hears(({ asks }) => void (asks === PAGE && tabs?.postMessage({ here: PAGE })));

// Left, a page is gone though the browser keeps it to come back to; come back to, it is there again.
const isHere = () => void locks?.request(PAGE, () => new Promise<void>((done) => window.addEventListener("pagehide", () => done(), { once: true }))).catch(() => undefined);
if (typeof window !== "undefined") {
  isHere();
  window.addEventListener("pageshow", (event) => event.persisted && isHere());
  window.addEventListener("pagehide", () => tabs?.postMessage({ gone: PAGE }));
}

/** Whether a page is there still, in this tab or another. */
export async function isThere(page: string): Promise<boolean> {
  const held = await byLock(page)?.query().then(({ held = [] }) => held.some(({ name }) => name === page), () => false);
  if (held !== undefined) return held;
  if (!tabs) return false;
  return new Promise((done) => {
    const end = (there: boolean) => {
      window.clearTimeout(timer);
      off();
      done(there);
    };
    const timer = window.setTimeout(() => end(false), ANSWER_MS);
    const off = hears(({ here }) => void (here === page && end(true)));
    tabs.postMessage({ asks: page });
  });
}

/** Answers once a page that is there is gone. */
export async function whenGone(page: string): Promise<void> {
  const free = byLock(page)?.request(page, { mode: "shared" }, () => undefined);
  if (free) return void (await free);
  return new Promise((done) => {
    const off = hears(({ gone }) => void (gone === page && (off(), done())));
  });
}
