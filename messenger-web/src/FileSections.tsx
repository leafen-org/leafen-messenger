// The reader's own sections of files in the Files tab: made, named and filled
// from a file's menu or a link's ("섹션에 추가 ›"), or a canvas's and a list's ☆,
// beside Starred; kept as one of their preferences (file_sections), so every
// device of theirs has them. A file, or a link (keptLinks.ts), is in one
// section of theirs at most, and in Starred or not.
import { useState, type ReactNode } from "react";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { sayDone } from "./act";
import { EmojiFace } from "./EmojiFace";
import { ReadFailed } from "./FailedLine";
import { MoveLines, StarButton, type MovePlaces } from "./HeaderMenus";
import * as I from "./icons";
import { idOf, linksOf, setStarred, useStarredLinks, type KeptThing, type SectionLink } from "./keptLinks";
import { broadcast, useLive } from "./liveBus";
import { setMyPref, useMyPref } from "./myPrefs";
import { SectionNameDialog } from "./Sections";
import { Menu } from "./Under";
import { useNamedFiles, type StarredFile } from "./useStarredFiles";
import type { Words } from "./words";

export type FileSection = { id: string; name: string; emoji: string; files: string[]; links?: SectionLink[] };

/** The sections as the preference keeps them; what it can't read is none. */
export function fileSectionsOf(kept: string): FileSection[] {
  if (!kept) return [];
  try {
    const all = JSON.parse(kept) as FileSection[];
    return Array.isArray(all) ? all.filter((one) => one && typeof one.id === "string" && Array.isArray(one.files)) : [];
  } catch {
    return [];
  }
}

const keep = (sections: FileSection[]) => void setMyPref("file_sections", sections.length > 0 ? JSON.stringify(sections) : "");

/** A section's links; one made with none keeps none. */
export const linksIn = (section: FileSection) => linksOf(section.links);

export function useFileSections() {
  const sections = fileSectionsOf(useMyPref("file_sections"));
  // Things put in a section, out of those they were in.
  const placed = (things: KeptThing[], into: string | null, all = sections) =>
    all.map((one) => {
      const out = things.map(idOf), here = one.id === into;
      const files = [...one.files.filter((id) => !out.includes(id)), ...(here ? things.filter((thing) => typeof thing === "string") : [])];
      const links = [...linksIn(one).filter(({ link }) => !out.includes(link)), ...(here ? things.filter((thing) => typeof thing !== "string") : [])];
      return { ...one, files, links: links.length > 0 ? links : undefined };
    });
  return {
    sections,
    /** Puts things in a section, out of those they were in; null for none. */
    place: (things: KeptThing[], section: string | null) => keep(placed(things, section)),
    /** Makes a section, the things given in it (out of those they were in). */
    make: (name: string, emoji: string, things: KeptThing[] = []) => {
      const id = randomUUID().replaceAll("-", "").slice(0, 12);
      keep(placed(things, id, [...sections, { id, name, emoji, files: [] }]));
    },
    rename: (section: string, name: string, emoji: string) => keep(sections.map((one) => (one.id === section ? { ...one, name, emoji } : one))),
    drop: (section: string) => keep(sections.filter((one) => one.id !== section)),
  };
}

/** Whether a section has a thing. */
export const holds = (section: FileSection, thing: KeptThing) => (typeof thing === "string" ? section.files.includes(thing) : linksIn(section).some(({ link }) => link === thing.link));

/** What the "다음으로 이동..." of a file or a link lists: Starred, the reader's sections and
 * making one. Put in Starred, it is said with a way to undo it; taken out, nothing is said. */
function useFilePlaces(t: Words, thing: KeptThing, name: string) {
  const files = useMyPref("starred_files").split(","), links = useStarredLinks();
  const starred = typeof thing === "string" ? files.includes(thing) : links.some(({ link }) => link === thing.link);
  const { sections, place } = useFileSections();
  const places: MovePlaces = {
    places: sections.map((one) => ({ id: one.id, name: one.name, emoji: one.emoji, here: holds(one, thing) })),
    onMove: (section) => place([thing], section),
    onNewSection: () => broadcast({ type: "new_file_section", things: [thing] }),
  };
  const onStar = (on: boolean) =>
    void setStarred(thing, on).then((went) => went && on && sayDone(t("fileStarredToast", { name: fileNameInLine(name) }), () => void setStarred(thing, false)));
  return { t, starred, onStar, move: places, starredWord: t("filesStarred"), newWord: t("fileSectionNew") };
}

/** Those lines in the menu of a file (its ID) or a link. */
export function FileSectionLines({ t, file, name, onDone }: { t: Words; file: KeptThing; name: string; onDone: () => void }) {
  return <MoveLines {...useFilePlaces(t, file, name)} onDone={onDone} />;
}

/** A canvas's or a list's ☆ ("파일 이동"), in its head and at the foot of its details. */
export function FileStar({ t, file, name }: { t: Words; file: string; name: string }) {
  return <StarButton {...useFilePlaces(t, file, name)} named={t("fileMove")} />;
}

/** The window a new section is named in, wherever it was asked for; renaming
 * one is the same window. */
export function useFileSectionWindow(t: Words): ReactNode {
  const [open, setOpen] = useState<{ things?: KeptThing[]; section?: FileSection } | null>(null);
  const { make, rename } = useFileSections();
  useLive((event) => {
    // A menu names one thing; the bulk management several.
    if (event.type === "new_file_section") setOpen({ things: (event.things as KeptThing[] | undefined) ?? [] });
    if (event.type === "rename_file_section") setOpen({ section: event.section as FileSection });
  });
  if (!open) return null;
  const { section, things } = open;
  return (
    <SectionNameDialog
      t={t}
      plain
      suggested={section && { name: section.name, emoji: section.emoji }}
      onClose={() => setOpen(null)}
      onDone={(name, emoji) => {
        setOpen(null);
        if (section) rename(section.id, name, emoji);
        else make(name, emoji, things);
      }}
    />
  );
}

/** A section in the Files tab: its name with renaming and deleting it, and
 * its files, then its links, each drawn by the list it stands in. */
export function FileSectionRows(o: { t: Words; section: FileSection; on: boolean; onDrop: () => void; row: (file: StarredFile) => ReactNode; link: (link: SectionLink) => ReactNode }) {
  const { t, section } = o;
  const files = useNamedFiles(o.on, section.files);
  const [open, setOpen] = useState(false);
  return (
    <>
      <h2 className="m-files-section">
        {section.emoji ? <EmojiFace name={section.emoji} /> : <I.Folder size={16} />}
        <span>{section.name}</span>
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("sectionMenuOf", { section: section.name })} title={t("sectionMenuOf", { section: section.name })} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={14} /></button>
          {open && (
            <Menu onClose={() => setOpen(false)}>{() => <>
              <button type="button" role="menuitem" onClick={() => (setOpen(false), broadcast({ type: "rename_file_section", section }))}><span>{t("sectionRenameTitle")}</span></button>
              <button type="button" role="menuitem" className="m-menu-danger" onClick={() => (setOpen(false), o.onDrop())}><span>{t("sectionDelete")}</span></button>
            </>}</Menu>
          )}
        </span>
      </h2>
      {files.files.map(o.row)}
      {linksIn(section).map(o.link)}
      {files.failed && <ReadFailed t={t} why={files.failed.why} words={t("filesNotRead")} onRetry={files.failed.again} />}
    </>
  );
}
