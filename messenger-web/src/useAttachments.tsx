// Files put in the box before sending: from "+" (AttachMenu.tsx), pasted or
// dropped, each uploading at once (the Web API's files.getUploadURLExternal,
// then its bytes to the address it gives, told as they go), tried again by itself for a while
// where the network is lost, and shown in the box as a card (AttachedCards.tsx);
// a message sent meanwhile goes once they are all up, out of the box with them
// from the press on.
import { useEffect, useId, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { REFUSAL_HEADERS, refusalWait, waitUnlessAborted } from "@leafen/shared-web/serverBusy";
import { signInsServerHere } from "@leafen/shared-web/serverHere";

import { act } from "./act";
import { callMethod } from "./api";
import { AttachedCards } from "./AttachedCards";
import { VideoClip } from "./ClipPlayer";
import { Over } from "./Confirm";
import { heardThere, putInAgain, together, tookOut } from "./draftFiles";
import { FileDetails } from "./FileDetails";
import { ForwardsInBox } from "./ForwardsInBox";
import { isSound, isVideo } from "./fileOpening";
import * as I from "./icons";
import { useLive } from "./liveBus";
import { prefNow, readMyPrefs } from "./myPrefs";
import type { ShownFile } from "./MessageFiles";
import { ByPlace, onePlace } from "./renumbered";
import type { Word, Words } from "./words";
import { rulesOf, type Where } from "./workspaceRules";
import { onLeaving } from "./leaving";
import { messageKept, uploadBegun, uploadEnded, uploadsLeft } from "./uploadsBegun";
import { goesNoMore, goesUp, isUpTo } from "./uploadsGoing";
import { goingFiles, MOST_FILES, type Forwarding, type WaitingFile } from "./waitingFiles";

export type { WaitingFile };

/** What a recorded clip says of itself, with its still picture. */
export type ClipFacts = { kind: "audio" | "video"; duration: number; samples: number[]; still?: Blob | null };
export type Staged = {
  key: string;
  name: string;
  size: number;
  picture?: string;
  id?: string;
  state: "uploading" | "done" | "failed";
  // Why it isn't up, putting it up again, and going no further with it.
  why?: string;
  again?: () => void;
  stop?: () => void;
  // Its name kept on this device until it is up (uploadsBegun.ts); one left unfinished by a page that closed is chosen
  // anew, where it can be.
  begun?: string;
  anew?: boolean;
  clip?: Omit<ClipFacts, "still"> & { url?: string; thumb?: string };
  // A video or a sound that is no clip: its kind, and where it plays from.
  plays?: { mimetype: string; url: string };
  // Its file details as the reader edited them: its name, and what a
  // picture shows in words (FileDetails).
  title?: string;
  alt?: string;
  // One there was already, put in from the reader's files: it stays as it is.
  picked?: boolean;
  // A canvas or a list put in: its card stands with those of the links in the words (GivenInBox.tsx).
  given?: "canvas" | "list";
  // A message to forward, in place of a file (ForwardsInBox.tsx).
  forward?: Forwarding;
};

/** The largest file a message takes. */
const LARGEST = 2 ** 30;
// How long one the network was lost for is tried again by itself, and how often.
const TRIED_MS = 30_000;
const AGAIN_MS = 3_000;

// What each place's box holds, by the place (its conversation and thread):
// it goes on uploading while the reader is elsewhere, and is there as they
// come back.
const boxes = new ByPlace<Staged[]>();
// The files of each place's draft as its box last took them in: what the box holds goes on from them.
const bases = new ByPlace<WaitingFile[]>();
// The files a message took from a box: a draft kept a moment before, heard of after, doesn't bring them back.
const taken = new Set<string>();
const listeners = new Set<() => void>();
let count = 0;

function put(place: string, how: (now: Staged[]) => Staged[]) {
  const next = how(boxes.get(place) ?? NONE);
  if (next.length > 0) boxes.set(place, next);
  else boxes.delete(place);
  for (const heard of listeners) heard();
}
const NONE: Staged[] = [];
// One changes wherever it is by now: in its box, or with the message that took it.
function change(key: string, how: Partial<Staged>) {
  for (const [place, box] of boxes) if (box.some((one) => one.key === key)) put(place, () => box.map((one) => (one.key === key ? { ...one, ...how } : one)));
}
// Out of its box, what still goes up of it goes no further.
const letGoOf = (one: Staged) => (one.stop?.(), uploadEnded(one.begun));
// A file going up, or one that didn't, is only here yet.
onLeaving(() => ![...boxes.values()].some((box) => box.some((one) => one.state !== "done")));

const isUp = (one: Staged) => one.state === "done" && Boolean(one.id);

/** The draft of a place as it stands now, none where it is gone: what another device put in there comes into the box, and
 * what it took out goes; what was put in or taken out here since stays so. Those not up yet, which are here alone, keep
 * their places among the rest. */
function draftIs(place: string, files: WaitingFile[]) {
  const box = boxes.get(place) ?? NONE, theirs = files.filter((one) => !taken.has(one.id));
  const all = together(place, bases.get(place) ?? [], upOf(box).map(waitingOf), theirs);
  bases.set(place, theirs);
  const next = all.map((file): Staged => {
    const own = box.find((one) => isUp(one) && one.id === file.id);
    return own ? { ...own, title: file.title, alt: file.alt_txt } : stagedOf(file);
  });
  const at = (one: Staged | undefined) => next.findIndex((other) => other.key === one?.key);
  box.forEach((one, place) => {
    if (isUp(one)) return;
    const before = at(box[place - 1]), after = at(box.slice(place + 1).find((other) => at(other) >= 0));
    next.splice(before >= 0 ? before + 1 : after >= 0 ? after : next.length, 0, one);
  });
  if (next.length !== box.length || next.some((one, at) => one.key !== box[at]!.key || one.title !== box[at]!.title || one.alt !== box[at]!.alt)) put(place, () => next);
}

/** What a draft had (had) is heard of after what it is since (files): the answer of what was put in here comes later than
 * the word that it was taken out there. */
export function draftSince(place: string, files: WaitingFile[], had: WaitingFile[]) {
  heardThere(place, had, true);
  if (boxes.has(place)) draftIs(place, files);
}

// Files given to a place's box again are its own from then on, whatever its draft had of them.
const ownAgain = (files: { id?: string }[], place?: string) => {
  putInAgain(files, place);
  for (const [at, base] of bases) if (place === undefined || at === onePlace(place)) bases.set(at, base.filter((one) => !files.some(({ id }) => id === one.id)));
};

/** Files put in a place's draft from elsewhere (a scheduled message put back, another device), in its box too where that
 * holds some already: kept again, it would leave them out. */
export function joinBox(place: string, files: WaitingFile[]) {
  const now = boxes.get(place), come = files.filter((file) => !now?.some((one) => one.id === file.id));
  if (now && come.length > 0) put(place, () => [...now, ...come.map(stagedOf)]);
  ownAgain(files, place);
}

/** Empties a place's box, its files now a draft's elsewhere. */
export function clearBox(place: string) {
  (boxes.get(place) ?? NONE).forEach(letGoOf);
  bases.delete(place);
  put(place, () => []);
}
// The places whose boxes were asked for what an earlier page left unfinished there (onePlace).
const asked = new Set<string>();
const subscribe = (heard: () => void) => {
  listeners.add(heard);
  return () => void listeners.delete(heard);
};

/** What may be heard of an upload as it goes, and what stops it. */
export type Heard = { told?: (sent: number) => void; stop?: AbortSignal };

/** A file put on the server: its ID, or why it didn't go. */
export async function upload(file: Blob, name: string, heard: Heard = {}): Promise<{ id: string } | { why: string }> {
  if (file.size > LARGEST) return { why: "file_too_large" };
  const answer = await callMethod("files.getUploadURLExternal", { filename: name, length: String(file.size) });
  // The Web API's name for one larger than a file may be says what the box says
  // of it.
  if (!answer.ok) return { why: answer.error === "file_upload_size_restricted" ? "file_too_large" : answer.error };
  const why = await post(String(answer.upload_url), file, heard);
  return why ? { why } : { id: String(answer.file_id) };
}

// Its bytes go again where the server was too busy for them and kept nothing of them (shared-web serverBusy.ts).
async function post(address: string, file: Blob, heard: Heard): Promise<string> {
  const started = Date.now();
  for (let attempt = 0; ; attempt += 1) {
    const { why, refused } = await postOnce(address, file, heard);
    const wait = refused ? await refusalWait(refused, attempt, started) : null;
    if (wait === null) return why;
    if (await waitUnlessAborted(wait, heard.stop).then(() => false, () => true)) return "network";
  }
}

// The browser tells how much of a request went only of an XMLHttpRequest.
function postOnce(address: string, file: Blob, { told, stop }: Heard): Promise<{ why: string; refused?: Response }> {
  return new Promise((done) => {
    if (stop?.aborted) return done({ why: "network" });
    const request = new XMLHttpRequest();
    const halt = () => request.abort();
    const end = (why: string, refused?: Response) => (stop?.removeEventListener("abort", halt), done({ why, refused }));
    request.open("POST", address);
    if (told) request.upload.onprogress = (event) => told(event.loaded);
    // Taken, the upload address says so ("OK - <size>"): a page something in the
    // way answered in its place is no upload.
    request.onload = () => {
      const { status } = request;
      if (status >= 200 && status < 300) return end(request.responseText.startsWith("OK") ? "" : "network");
      const said = REFUSAL_HEADERS.flatMap((name): [string, string][] => (request.getResponseHeader(name) ? [[name, request.getResponseHeader(name)!]] : []));
      // Refused by another server, at the address for now, it goes up again once its own is back (shared-web serverHere.ts).
      void signInsServerHere(loadSession()?.token ?? "").then((its) => (!its ? end("network")
        : end(status === 413 ? "file_too_large" : status === 507 ? "no_space" : `http_${status}`, new Response(null, { status, headers: said }))));
    };
    request.onerror = request.onabort = request.ontimeout = () => end("network");
    stop?.addEventListener("abort", halt, { once: true });
    request.send(file);
  });
}

/** Goes on in a while, or as the network is back. */
function soon(run: () => void) {
  const go = () => {
    window.clearTimeout(timer);
    window.removeEventListener("online", go);
    run();
  };
  const timer = window.setTimeout(go, AGAIN_MS);
  window.addEventListener("online", go);
}

const waitingOf = (one: Staged): WaitingFile => ({
  id: one.id!,
  name: one.name,
  size: one.size,
  ...(one.title && one.title !== one.name ? { title: one.title } : {}),
  ...(one.alt ? { alt_txt: one.alt } : {}),
  ...(one.given && { given: one.given }),
  ...(one.picked && { picked: true }),
  ...(one.forward && { forward: one.forward }),
  ...(one.clip && {
    media: { subtype: `slack_${one.clip.kind}`, duration_ms: one.clip.duration, audio_wave_samples: one.clip.samples },
    ...(one.clip.thumb ? { thumb: one.clip.thumb } : {}),
  }),
});

/** How a file that is a video or a sound plays in the box, by its kind; nothing for any other. */
const playsAs = (mimetype: string | undefined, url: string | undefined): Staged["plays"] =>
  mimetype && url && (isVideo({ mimetype }) || isSound({ mimetype })) ? { mimetype, url } : undefined;

// One that waited in a draft or a scheduled message, back in a box.
const stagedOf = (file: WaitingFile): Staged => ({
  key: `f${++count}`, name: shownFileName(file.name), title: file.title, alt: file.alt_txt, size: file.size, id: file.id, state: "done", given: file.given, forward: file.forward,
  picked: file.picked, ...(file.url && file.mimetype?.startsWith("image/") && { picture: file.url }),
  plays: file.media ? undefined : playsAs(file.mimetype, file.url),
  clip: file.media && { kind: file.media.subtype === "slack_audio" ? "audio" : "video", duration: file.media.duration_ms, samples: file.media.audio_wave_samples, thumb: file.thumb, url: file.url },
});

/** Files a message took that wait at a place again: a scheduled one's, its words a draft's. */
export const waitsAgain = (files: WaitingFile[]) => {
  files.forEach((one) => taken.delete(one.id));
  ownAgain(files);
};

/** The picture of a file this page put up, "" for none here. */
export const pictureHere = (id: string): string => [...boxes.values()].flat().find((one) => one.id === id && one.picture && !one.clip)?.picture ?? "";

// How a video looked at from the box begins: it plays.
const AT_ONCE = { at: 0, speed: 1, quiet: false, on: true };

// A file in the box as a message shows it, from this page's own copy.
const shownOf = (one: Staged, user: string): ShownFile => ({
  id: one.id ?? "", name: one.name, title: one.title || one.name, mimetype: one.plays?.mimetype ?? (one.picture && !one.clip ? "image/png" : ""), size: one.size,
  url: one.clip?.url ?? one.plays?.url ?? one.picture ?? "", download: "", user, link: "", alt: one.alt ?? "",
  ...(one.clip && { clip: { kind: one.clip.kind, duration: one.clip.duration, samples: one.clip.samples, still: one.picture } }),
});

const upOf = (box: Staged[]) => box.filter(isUp);

/** What a message took with it, its box empty of it since: its files, some on their way up still. */
export type TakenFiles = ReturnType<typeof takenFiles>;
function takenFiles(place: string, at: string) {
  const now = () => boxes.get(at) ?? NONE, goes = () => now().some((one) => one.state === "uploading");
  // Its words, with the files up by then, kept on this device while it waits: a page closed meanwhile has them in the box
  // as it opens again.
  let kept: string | undefined, had = -1, went: Staged[] | null = null;
  return {
    isUp: () => !goes(),
    /** Once none of them goes up any more: whether all are up. */
    up: (said?: { text: string; blocks: string }) => new Promise<boolean>((done) => {
      const look = () => {
        const files = upOf(now());
        if (goes() && said && place.includes("|") && files.length !== had) {
          had = files.length;
          kept = messageKept(kept, place, { ...said, files: files.map(waitingOf) });
        }
        if (goes()) return;
        listeners.delete(look);
        done(now().every((one) => one.state === "done"));
      };
      listeners.add(look);
      look();
    }),
    waiting: () => upOf(now()).map(waitingOf),
    files: () => goingFiles(upOf(now()).map(waitingOf)),
    shown: (me: string) => shownIn(now(), me),
    pictures: () => picturesIn(now()),
    /** Its message is sent now, and kept on this device as any on its way is (outgoing.ts): here no more a moment after, or
     * a page closed before the server answers would have it both sent and in the box. */
    handed: () => void window.setTimeout(() => uploadEnded(kept)),
    /** Whether it is canvases and lists alone, which go as links among the words. */
    isLinks: () => now().every((one) => one.given),
    /** It went. */
    gone: () => {
      uploadEnded(kept);
      went = now();
      for (const one of went) if (one.id) taken.add(one.id);
      put(at, () => []);
    },
    /** It didn't, or came back after all: all of it is in its box again. */
    back: () => {
      uploadEnded(kept);
      const all = went ?? now();
      for (const one of all) if (one.id) taken.delete(one.id);
      ownAgain(all, place);
      put(at, () => []);
      put(place, (since) => [...all, ...since]);
    },
  };
}

/** Files as their message shows them. */
const shownIn = (box: Staged[], me: string): ShownFile[] => box.filter((one) => one.id && !one.given && !one.forward).map((one) => shownOf(one, me));
// A picture put up here, whose words are its writer's to give.
const isPicture = (one: Staged) => Boolean(one.picture) && !one.clip && !one.picked;
/** The pictures among them, to ask for their words once sent. */
const picturesIn = (box: Staged[]) => upOf(box).filter(isPicture)
  .map((one) => ({ id: one.id!, name: one.title || one.name, picture: one.picture!, alt: one.alt ?? "" }));

// The boxes that take files now, by their places (onePlace).
const taking = new Set<string>();
export const takesFiles = (place: string) => taking.has(onePlace(place));

/**
 * The files put in a box. place is where it writes (none: a box that keeps
 * nothing once it is gone); draft are the files its draft was left with, and
 * onKept hears what there is to keep with the draft now; onMost, that there
 * were more than a message takes; onLeft, the words of a message that waited for
 * its files as an earlier page closed; onAtOnce, files let go to be shared as
 * they are.
 */
export function useAttachments(o: {
  t: Words; enabled: boolean; place?: string; draft?: WaitingFile[]; draftsKnown?: boolean;
  // The workspaces of the conversation it goes to; none said, the one before the reader.
  where?: Where;
  onKept?: () => void; onMost?: () => void; onLeft?: (blocks: string) => void; onAtOnce?: (files: File[]) => void;
}) {
  const { t } = o;
  const own = useId();
  const place = o.place ?? own;
  const staged = useSyncExternalStore(subscribe, () => boxes.get(place) ?? NONE);
  // A picture looked at, its details edited; pictures a message took asked
  // for their words in turn.
  const [viewing, setViewing] = useState("");
  const [editing, setEditing] = useState("");
  const [asking, setAsking] = useState<{ id: string; name: string; picture: string }[]>([]);
  // Those about to go that say nothing of what they show, asked for their words before they do: where they are held,
  // and what hears whether they go.
  const [first, setFirst] = useState<{ at: string; keys: string[]; goes: Word; answer: (goes: boolean) => void } | null>(null);
  const bare = first ? (boxes.get(first.at) ?? NONE).filter((one) => first.keys.includes(one.key)) : NONE;
  // Taken out elsewhere meanwhile, there is none to ask for.
  useEffect(() => {
    if (!first || bare.length > 0) return;
    setFirst(null);
    first.answer(true);
  }, [first, bare.length]);
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => () => void (o.place ? undefined : boxes.delete(own)), []);
  // Files let go on the conversation itself come to its box (DropBand.tsx).
  useEffect(() => {
    if (!o.enabled || !o.place) return;
    taking.add(onePlace(place));
    return () => void taking.delete(onePlace(place));
  }, [o.enabled, place]);
  useLive((event) => {
    if (event.type !== "files_dropped" || onePlace(String(event.place)) !== onePlace(place)) return;
    if (event.atOnce === true) latest.current.onAtOnce?.(event.files as File[]);
    else add(event.files as File[]);
  });
  // The files the draft here was left with before the page was loaded again, and as another device changes them: known by
  // their IDs and what they say of themselves, as an address changes each time they are read. In the box as soon as the
  // draft is known: what is written the moment after is kept with them.
  const left = JSON.stringify((o.draft ?? []).map((file) => [file.id, file.title, file.alt_txt]));
  useLayoutEffect(() => {
    const files = latest.current.draft ?? [];
    if (o.place) return draftIs(place, files);
    // A box of no place holds a scheduled message's, whatever took them there.
    if (files.length > 0 && !boxes.has(place)) put(place, () => files.map(stagedOf));
  }, [left, place]);
  // Left empty, a box takes in what its draft has as it opens again.
  useEffect(() => () => void (boxes.has(place) || bases.delete(place)), [place]);
  // A message to forward is edited, or gone, where it stands: its card says so as the draft is heard of again.
  const told = (o.draft ?? []).flatMap((one) => (one.forward ? [`${one.id} ${one.forward.card?.text ?? ""}`] : [])).join("\n");
  useEffect(() => {
    const now = new Map((latest.current.draft ?? []).flatMap((one) => (one.forward ? [[one.id, one.forward] as const] : [])));
    if (boxes.get(place)?.some((one) => one.forward && now.has(one.id!))) put(place, (all) => all.map((one) => (one.forward ? { ...one, forward: now.get(one.id!) ?? one.forward } : one)));
  }, [told, place]);
  // The files an earlier page began there and never had up: named, the message waiting until each is chosen anew or
  // taken out. Its words come as the drafts are read: what was written since is one of them, and stands under these.
  const isRead = o.draftsKnown !== false;
  useEffect(() => {
    if (!o.enabled || !o.place || !isRead || asked.has(onePlace(place))) return;
    asked.add(onePlace(place));
    // The box gone before they are found, they are left as they were, for when it opens again.
    let there = true, found = false;
    void uploadsLeft(place, () => there).then(({ names, said }) => {
      found = there;
      if (!there) return said.forEach((one) => void messageKept(undefined, place, one));
      const cards = names.map(({ id, name, anew }) => ({ key: `f${++count}`, name: shownFileName(name), size: 0, state: "failed" as const, why: "left", begun: id, anew }));
      const files = said.flatMap((one) => one.files).map(stagedOf);
      if (files.length + cards.length > 0) put(place, (now) => [...files, ...now, ...cards]);
      for (const one of said) if (one.text.trim()) latest.current.onLeft?.(one.blocks);
      if (files.length > 0) kept();
    });
    return () => {
      there = false;
      if (!found) asked.delete(onePlace(place));
    };
  }, [o.enabled, place, isRead]);

  const kept = () => latest.current.onKept?.();
  // Into the box, or beside it with what goes at once (at).
  const start = (one: Omit<Staged, "state" | "key">, go: (heard: Heard) => Promise<Partial<Staged>>, at = place) => {
    if ((boxes.get(at)?.length ?? 0) >= MOST_FILES) return latest.current.onMost?.();
    const key = `f${++count}`, begun = latest.current.place ? uploadBegun(place, one.name, !one.clip) : undefined;
    const stopped = new AbortController();
    const stop = () => {
      stopped.abort();
      goesNoMore(place, key, false);
    };
    const run = () => {
      let lost = 0;
      const goes = () => {
        if (stopped.signal.aborted) return;
        goesUp(place, { key, name: one.name, size: one.size });
        void go({ told: (sent) => isUpTo(place, key, sent), stop: stopped.signal }).then((went) => {
          if (stopped.signal.aborted) return;
          if (went.why === "network" && Date.now() - (lost ||= Date.now()) < TRIED_MS) return soon(goes);
          goesNoMore(place, key, went.state === "done");
          change(key, { again: run, ...went });
          if (went.state !== "done") return;
          if (boxes.get(place)?.some((other) => other.key === key)) kept();
          uploadEnded(begun);
        });
      };
      change(key, { state: "uploading", why: undefined });
      goes();
    };
    put(at, (now) => [...now, { ...one, key, begun, stop, state: "uploading" }]);
    run();
  };
  const add = (files: File[], at?: string) => {
    if (!o.enabled) return;
    for (const file of files) {
      const picture = file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined;
      const plays = playsAs(file.type, "here") && { mimetype: file.type, url: URL.createObjectURL(file) };
      start({ name: shownFileName(file.name), size: file.size, picture, plays }, async (heard) => {
        const went = await upload(file, file.name, heard);
        return "id" in went ? { state: "done", id: went.id } : { state: "failed", why: went.why };
      }, at);
    }
  };
  /** A recorded clip: its file, and its still beside it. */
  const addClip = (file: File, facts: ClipFacts) => {
    const { still, ...rest } = facts;
    const clip = { ...rest, url: URL.createObjectURL(file) };
    start({ name: shownFileName(file.name), size: file.size, picture: still ? URL.createObjectURL(still) : undefined, clip }, async (heard) => {
      const [went, thumb] = await Promise.all([upload(file, file.name, heard), still ? upload(still, "still.jpg") : null]);
      if (!("id" in went)) return { state: "failed", why: went.why };
      return { state: "done", id: went.id, clip: { ...clip, thumb: thumb && "id" in thumb ? thumb.id : undefined } };
    });
  };
  /** A file there is already, put in as it is. */
  const pick = (file: ShownFile, given?: "canvas" | "list") => {
    const now = boxes.get(place) ?? NONE;
    if (!o.enabled || now.some((one) => one.id === file.id)) return;
    if (now.length >= MOST_FILES) return latest.current.onMost?.();
    taken.delete(file.id);
    ownAgain([file], place);
    const { clip, url } = file;
    put(place, () => [...now, {
      key: `f${++count}`, name: shownFileName(file.name), title: file.title, alt: file.alt, size: file.size, id: file.id, state: "done", picked: true, given,
      picture: clip?.still ?? (file.mimetype.startsWith("image/") ? url : undefined),
      plays: clip ? undefined : playsAs(file.mimetype, url),
      clip: clip && { kind: clip.kind, duration: clip.duration, samples: clip.samples, url },
    }]);
    kept();
  };
  const remove = (key: string) => {
    for (const one of staged.filter((one) => one.key === key)) (letGoOf(one), one.id && tookOut(place, one.id));
    put(place, (now) => now.filter((one) => one.key !== key));
    kept();
  };
  // One left unfinished, picked again from this computer.
  const chooseAnew = (key: string) => {
    const input = Object.assign(document.createElement("input"), { type: "file" });
    input.onchange = () => {
      if (!input.files?.length) return;
      remove(key);
      add([...input.files]);
    };
    input.click();
  };
  const busy = staged.some((one) => one.state === "uploading");
  const waiting = () => upOf(boxes.get(place) ?? NONE).map(waitingOf);

  const files = staged.filter((one) => !one.given && !one.forward), forwards = staged.filter((one) => one.forward);
  const looked = staged.find((one) => one.key === viewing && (one.picture || one.plays));
  const edited = staged.find((one) => one.key === editing && one.picture);
  const windows = (
    <>
      {looked && (
        <Over onClose={() => setViewing("")}>
          <div className="m-picture-look" role="dialog" aria-label={looked.title || looked.name} onClick={(event) => event.stopPropagation()}>
            <div className="m-picture-look-head">
              <div>
                <strong>{looked.title || looked.name}</strong>
                {looked.picture && <button type="button" className="m-link-button" onClick={() => (setViewing(""), setEditing(looked.key))}>{t("fileDetails")}</button>}
              </div>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setViewing("")}><I.Close size={18} /></button>
            </div>
            {looked.clip?.url || looked.plays ? <VideoClip t={t} file={shownOf(looked, "")} begin={AT_ONCE} /> : <img src={looked.picture} alt={looked.alt || looked.title || looked.name} />}
          </div>
        </Over>
      )}
      {edited && (
        <FileDetails t={t} picture={edited.picture!} name={edited.title || edited.name} alt={edited.alt ?? ""} where={o.where} onClose={() => setEditing("")}
          onDone={(details) => {
            put(place, (now) => now.map((one) => (one.key === edited.key ? { ...one, title: details.name, alt: details.alt } : one)));
            setEditing("");
            kept();
          }} />
      )}
      {first && bare[0]?.picture && (
        <FileDetails key={bare[0].key} t={t} picture={bare[0].picture} name={bare[0].title || bare[0].name} alt="" goes={bare.length > 1 ? "next" : first.goes} where={o.where}
          onClose={() => (setFirst(null), first.answer(false))}
          onDone={({ alt }) => {
            const { key } = bare[0]!, last = bare.length === 1;
            if (alt) put(first.at, (now) => now.map((one) => (one.key === key ? { ...one, alt } : one)));
            if (alt && first.at === place) kept();
            setFirst(last ? null : { ...first, keys: first.keys.filter((one) => one !== key) });
            if (last) first.answer(true);
          }} />
      )}
      {asking[0] && (
        <FileDetails key={asking[0].id} t={t} picture={asking[0].picture} name={asking[0].name} alt="" named={false} more={asking.length > 1} where={o.where}
          onClose={() => setAsking([])}
          onDone={(details) => {
            if (details.alt) void act("files.edit", { file: asking[0]!.id, alt_txt: details.alt });
            setAsking((now) => now.slice(1));
          }} />
      )}
    </>
  );

  return {
    cards: (
      <>
        {files.length > 0 && <AttachedCards t={t} files={files} onLook={setViewing} onRemove={remove} onAnew={chooseAnew} onBroken={(key) => change(key, { plays: undefined })} />}
        {forwards.length > 0 && <ForwardsInBox t={t} forwards={forwards.map((one) => ({ key: one.key, card: one.forward?.card }))} onRemove={remove} />}
        {windows}
      </>
    ),
    enabled: o.enabled,
    add,
    addClip,
    pick,
    has: staged.length > 0,
    busy,
    failed: staged.some((one) => one.state === "failed"),
    /** The files up, as the box's draft keeps them. */
    waiting,
    /** The files up, for the message to take, as completeUploadExternal names them. */
    files: () => goingFiles(waiting()),
    /** Whether files are shared as it goes, those on their way up too. */
    shares: () => (boxes.get(place) ?? NONE).some((one) => (one.forward ? one.forward.files : !one.given)),
    /** The canvases and lists put in, and taking one out. */
    given: staged.flatMap((one) => (one.given && one.id ? [{ kind: one.given, id: one.id, title: one.title || one.name, remove: () => remove(one.key) }] : [])),
    /** Where the workspace always asks, pictures that say nothing of what they show are asked for their words in turn
     * before they go: whether they go then — with none too, but not once the window is closed. */
    describe: (goes: Word, at: string = place): Promise<boolean> => {
      const keys = rulesOf(o.where).altReminder === "always" ? (boxes.get(at) ?? NONE).filter((one) => isPicture(one) && !one.alt).map((one) => one.key) : [];
      return keys.length === 0 ? Promise.resolve(true) : new Promise((answer) => setFirst({ at, keys, goes, answer }));
    },
    /** After a message took such pictures, asks for their words in turn where the reader wants it: what a workspace always
     * asks was asked before they went. */
    remind: async (sent: { id: string; name: string; picture: string; alt: string }[]) => {
      const bare = sent.filter((one) => !one.alt);
      if (bare.length === 0 || rulesOf(o.where).altReminder === "always") return;
      if ((await readMyPrefs(true)) && prefNow("alt_text_reminder") === "true") setAsking(bare);
    },
    clear: () => clearBox(place),
    /** The files as their message shows them. */
    shown: (me: string): ShownFile[] => shownIn(boxes.get(place) ?? NONE, me),
    /** Takes them out of the box as they go. */
    take: (): TakenFiles => {
      const all = boxes.get(place) ?? NONE, at = `${place}\n${++count}`;
      for (const one of all) if (one.id) taken.add(one.id);
      put(place, () => []);
      put(at, () => all);
      return takenFiles(place, at);
    },
    /** Files that go at once, never in the box, and where they are held meanwhile. */
    beside: (files: File[]): TakenFiles & { at: string } => {
      const at = `${place}\n${++count}`;
      add(files, at);
      return { ...takenFiles(place, at), at };
    },
    /** Where what it puts up is told of. */
    place,
  };
}
