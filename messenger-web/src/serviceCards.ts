// What a link's card says of another service's thing, wherever it is shown: the
// service's name and the kind of thing in the reader's words, where it opens,
// and its address as it is handed on.
import { copyText } from "@leafen/shared-web/copyText";
import { officeReadingOf, type OfficeReading } from "@leafen/shared-web/officeReading";
import { linkOrigin, serverOrigin, serverPath } from "@leafen/shared-web/serverOrigin";

import { sayDone } from "./act";
import type { ServiceCard } from "./serviceLinks";
import type { Word, Words } from "./words";

export type { ServiceCard };

// A service's name in the reader's words.
const serviceNames: Record<string, Word> = { pages: "servicePages", drive: "serviceDrive", office: "serviceOffice" };

/** A service's name, in the reader's words; one the messenger has no word for goes by what the server calls it. */
export function serviceName(t: Words, service: string, called = service): string {
  const word = serviceNames[service];
  return word ? t(word) : called;
}

// What a card says the thing is, under its title.
const kindWords: Record<string, Word> = {
  page: "serviceKindPage",
  database: "serviceKindDatabase",
  file: "serviceKindFile",
  folder: "serviceKindFolder",
  shared_drive: "serviceKindFolder",
};

// What a drive's file the office reads is said to be: the office's, not a file.
const officeWords: Record<OfficeReading["kind"], Word> = { docx: "serviceKindDocument", hwp: "serviceKindDocument", xlsx: "serviceKindSpreadsheet", pptx: "serviceKindPresentation" };
const officeKind = (card: ServiceCard): Word | undefined => {
  const read = card.kind === "file" ? officeReadingOf(card.title ?? "", card.mimetype ?? "") : null;
  return read ? officeWords[read.kind] : undefined;
};

/** What a thing is, under its title. */
export function serviceKind(t: Words, card: ServiceCard): string {
  const kind = officeKind(card) ?? kindWords[card.kind ?? ""];
  return kind ? t(kind) : serviceName(t, card.service);
}

const pathOf = (link: string) => {
  const { pathname, search, hash } = new URL(link, window.location.origin);
  return pathname + search + hash;
};

/** The service a card is of: the office's where it opens the thing, by its type or, not to be opened, its link. */
export const cardService = (t: Words, card: ServiceCard) => (officeKind(card) || /^\/office\//.test(pathOf(card.url)) ? t("serviceOffice") : serviceName(t, card.service));

/** Where a card's thing opens: the server the reader has open, by the link's path — it was put in at an address of
 * the server's, which may be another than theirs and lead them nowhere. */
export const opensAt = (link: string): string => serverPath(pathOf(link));

/** A card's address as it is handed on: at the address the server is reached at from anywhere. */
export const linkOfCard = (card: ServiceCard): string => linkOrigin() + pathOf(card.url);

export function copyCardLink(t: Words, card: ServiceCard) {
  void copyText(linkOfCard(card)).then((copied) => copied && sayDone(t("linkCopied")));
}

/** The page of its service a card's thing is seen on without leaving the conversation: a drive's file's preview, a
 * page or a database itself; "" for one with none (a folder, one in the trash), or where its service's pages are
 * another site's than this one, which no browser draws within it. */
export function previewOf(card: ServiceCard): string {
  if (!card.can_open || card.gone || new URL(serverOrigin()).origin !== window.location.origin) return "";
  if (card.kind === "file") return serverPath(`/drive/file/d/${encodeURIComponent(card.id ?? "")}/view`);
  return card.kind === "page" || card.kind === "database" ? opensAt(card.url) : "";
}
