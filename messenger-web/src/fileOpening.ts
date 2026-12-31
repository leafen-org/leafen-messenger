// What pressing a file opens, wherever it stands: a picture or a video its
// view; a Word, Excel, PowerPoint or Hangul file or a PDF its pages, large
// (FileViewer.tsx); any other file its details beside the conversation, a text
// file's words among them (useFileOpening.tsx). Every place a file is pressed
// asks here — a message's card, a conversation's "파일 및 링크", the Files tab,
// search and a canvas's card —, and the one host opens it.
import { officeReadingOf } from "@leafen/shared-web/officeReading";
import { answeringServices, serviceAnswersNow } from "@leafen/shared-web/serverServices";

import type { HeldFrom } from "./corner";
import { broadcast } from "./liveBus";
import { GIVEN_KINDS } from "./fileKinds";
import type { ShownFile } from "./MessageFiles";
import type { Filed } from "./readFiles";

export type Opening = "picture" | "video" | "document" | "details";

// Which services the server has on, read once the messages load, before a file is pressed.
void answeringServices();

/** The pictures a browser shows by themselves, as the messages draw them. */
export const PICTURES = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

export const isPdf = (file: Pick<ShownFile, "name" | "mimetype">) => file.mimetype === "application/pdf" || /\.pdf$/iu.test(file.name);

/** What a browser plays by itself: a clip recorded here, or a file of the kind, but for one that stays (fileStays.ts). */
export const isVideo = (file: Pick<ShownFile, "clip" | "mimetype" | "stays">) => file.stays !== "all" && (file.clip?.kind === "video" || /^video\/(mp4|webm|quicktime|ogg)$/.test(file.mimetype));
export const isSound = (file: Pick<ShownFile, "clip" | "mimetype" | "stays">) => file.stays !== "all" && (file.clip?.kind === "audio" || /^audio\//.test(file.mimetype));

/** A file of words, shown line by line and edited as they are. */
export const isWords = (file: ShownFile) => file.stays !== "all" && (/^text\/|^application\/(json|xml|x-sh|javascript|x-yaml)$/.test(file.mimetype) || /\.(txt|md|log|csv|json|ya?ml|sh|js|ts|py|go|css|sql)$/iu.test(file.name));

/** How a file opens: by its bytes where it has an address and may be opened here, else by its details. */
export function openingOf(file: ShownFile): Opening {
  if (!file.url || file.away || file.hidden || file.stays === "all") return "details";
  if (PICTURES.has(file.mimetype)) return "picture";
  if (isVideo(file)) return "video";
  if (file.clip) return "details";
  // An office file is read by the office's reading module and, with the office off on the server, by the pages' own
  // preview (framedOf), which draws no Hangul file: that one's details then, to download.
  const reading = officeReadingOf(file.name, file.mimetype);
  return (reading && (reading.pack === "office" || serviceAnswersNow("office"))) || isPdf(file) ? "document" : "details";
}

/** Whether a file shows nothing of itself anywhere here — no page, no words, nothing to play —, so its card gives it to be
 * kept: pressed, it is downloaded, its details its ⓘ's. */
export const onlyKept = (file: ShownFile): boolean =>
  Boolean(file.download) && !file.away && !file.hidden && !file.clip && !isSound(file) && !isWords(file) && openingOf(file) === "details";

/** Downloads a file by its own name. */
export const downloadFile = (file: Pick<ShownFile, "name" | "download">): void => Object.assign(document.createElement("a"), { href: file.download, download: file.name }).click();

/** Whether a document that opens is drawn by the pages' own preview (FramedStage.tsx), the office being off on the server. */
export const framedOf = (file: Pick<ShownFile, "name" | "mimetype">): boolean => !isPdf(file) && !serviceAnswersNow("office");

/** Where a file was pressed: the files its view goes between, the channel it
 * was sent in (its name, and its ID), what has its message's thread read,
 * and, pressed in a thread, what goes back to it (threadBack.ts); its message,
 * where what plays may be held at the corner from there. */
export type PressedIn = { files?: ShownFile[]; where?: string; channel?: string; onThread?: () => void; back?: () => void; from?: HeldFrom };

/** Opens a file as its kind opens; sender and at are who sent it and when, which its view says. */
export function openFile(file: ShownFile, sender: string, at?: Date, pressed: PressedIn = {}): void {
  broadcast({ type: "open_file", file, sender, at: at?.getTime(), ...pressed });
}

/** Opens a file picked from a list of them: a canvas or a list in its own place, any other as its kind opens. */
export function openFiled(file: Filed, names: Record<string, string>, pressed: PressedIn = {}): void {
  const given = GIVEN_KINDS[file.mimetype];
  if (given) broadcast({ type: `open_${given}`, file: file.id });
  else openFile(file, names[file.user] ?? file.user, new Date(file.created * 1000), pressed);
}

/** Opens a file's details beside the conversation, whatever its kind opens; back goes to the thread it was pressed in. */
export function openFileDetails(file: ShownFile, sender: string, at?: Date, back?: () => void): void {
  broadcast({ type: "open_file", file, sender, at: at?.getTime(), details: true, back });
}
