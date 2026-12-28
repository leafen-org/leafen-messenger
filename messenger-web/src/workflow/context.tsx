// What a workflow's builder knows of the workspace: its people and channels,
// the lists and canvases one may open — found as their names are typed, and
// the ones its steps name by their own —, and the columns of the lists its
// steps name, read once each.
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { channelChoice } from "../channelMark";
import { callMethod } from "../api";
import type { FileInfoAnswer } from "../filesWire.generated";
import { fieldsOf, type Column } from "../list/model";
import type { ListMetadata } from "../listsWire.generated";
import type { Choice } from "../PeoplePicker";
import { readRecent } from "../QuickSearch";
import { readFiles, type Filed } from "../readFiles";
import { enabledGroups } from "../usergroups";
import type { Words } from "../words";
import type { Definition, Step } from "./model";

/** A list's column; hidden, one its screen doesn't show. */
export type ListColumn = Column & { hidden?: boolean };
export type Known = {
  t: Words;
  language: string;
  names: Record<string, string>;
  people: Choice[];
  channels: Choice[];
  groups: Choice[];
  // The lists or canvases whose names hold words (a page of them; null when they can't be read), and the
  // name of one already known — asked of the server once, if not.
  findFiles: (kind: "list" | "canvas", words: string) => Promise<Filed[] | null>;
  fileTitles: Record<string, string>;
  wantFile: (id: string) => void;
  columns: Record<string, ListColumn[]>;
  // Reads a list's columns, once.
  wantList: (id: string) => void;
};

const Context = createContext<Known | null>(null);
export const useKnown = () => useContext(Context)!;

const listsOf = (definition: Definition): string[] => {
  const found = new Set<string>(definition.trigger.list ? [definition.trigger.list] : []);
  const walk = (steps: Step[]) => {
    for (const step of steps) {
      const list = step.inputs?.list;
      if (typeof list === "string" && /^F[A-Z0-9]+$/.test(list)) found.add(list);
      for (const branch of step.branches ?? []) walk(branch.steps ?? []);
      walk(step.steps ?? []);
    }
  };
  walk(definition.steps);
  return [...found];
};

// Channels, those the reader opened lately first.
function lately<Each extends { id: string }>(channels: Each[]): Each[] {
  const at = new Map(readRecent().flatMap((one, place) => ("id" in one ? [[one.id, place] as const] : [])));
  const of = (one: Each) => at.get(one.id) ?? at.size;
  return [...channels].sort((a, b) => of(a) - of(b));
}

export function KnownHere(props: {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  // A channel's workspace said after it when another goes by its name.
  channels: { id: string; name: string; placeName?: string }[];
  definition: Definition;
  children: ReactNode;
}) {
  const { t, names } = props;
  const [fileTitles, setFileTitles] = useState<Record<string, string>>({});
  const askedFiles = useRef(new Set<string>());
  const findFiles = useCallback(async (kind: "list" | "canvas", words: string) => {
    const got = await readFiles({ types: kind, ...(words.trim() ? { query: words.trim() } : {}) }, "");
    if ("why" in got) return null;
    setFileTitles((now) => ({ ...now, ...Object.fromEntries(got.items.map((one) => [one.id, one.title])) }));
    return got.items;
  }, []);
  const wantFile = useCallback((id: string) => {
    if (!/^F[A-Z0-9]+$/.test(id) || askedFiles.current.has(id)) return;
    askedFiles.current.add(id);
    void callMethod("files.info", { file: id }).then((answer) => {
      const file = (answer as Partial<FileInfoAnswer>).file;
      if (answer.ok && file) setFileTitles((now) => ({ ...now, [id]: file.title || file.name || "" }));
      else askedFiles.current.delete(id);
    });
  }, []);
  const [lists, setLists] = useState<Record<string, ListMetadata>>({});
  // Named as the list's own screen does, in the reader's language.
  const columns = useMemo(() => Object.fromEntries(Object.entries(lists).map(([id, list]) => [id, fieldsOf(t, list)])), [lists, t]);
  const asked = useRef(new Set<string>());
  const wantList = useCallback((id: string) => {
    if (!id || asked.current.has(id)) return;
    asked.current.add(id);
    void callMethod("slackLists.info", { list_id: id }).then((answer) => {
      if (!answer.ok) return void asked.current.delete(id);
      const { list_metadata: list } = answer.list;
      setLists((now) => ({ ...now, [id]: list }));
    });
  }, []);
  const named = listsOf(props.definition).join(",");
  useEffect(() => named.split(",").forEach(wantList), [named]);
  const known = useMemo<Known>(() => ({
    t,
    language: props.language,
    names,
    people: [...props.people].sort((a, b) => a.name.localeCompare(b.name)),
    channels: lately(props.channels).map(({ placeName, ...one }) => ({ ...channelChoice(one), place: placeName })),
    groups: enabledGroups().map(({ id, handle }) => ({ id, name: `@${handle}` })),
    findFiles,
    fileTitles,
    wantFile,
    columns,
    wantList,
  }), [t, props.language, names, props.people, props.channels, findFiles, fileTitles, wantFile, columns]);
  return <Context.Provider value={known}>{props.children}</Context.Provider>;
}
