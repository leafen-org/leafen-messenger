// "폴더에 추가 ›" of a conversation's tab: what the tab shows put in one of the
// conversation's folders as well, or in a new one named first. A canvas or a
// list some of its people can't see yet is shared with them by standing there:
// asked first, as one put there from the folder is (FolderFilePick.tsx).
import { useState, type ReactNode } from "react";

import { mayShare } from "./askShare";
import { FolderLines, intoFolder, useNewFolder } from "./FileFolders";
import { unseenIn } from "./givenAtTop";
import { GivenTopAsk } from "./GivenTopAsk";
import { useSignedInID } from "./kept";
import type { ShareLevel } from "./ShareWithAsk";
import type { Folder } from "./useFolders";
import type { Tab } from "./useTabs";
import type { Words } from "./words";

type Into = Pick<Folder, "id" | "title">;

/** ruled: a channel, which where names; else a direct message, by its people. */
export function useTabFolder({ t, channel, ruled, where }: { t: Words; channel: string; ruled: boolean; where: string }): { lines: (tab: Tab, onDone: () => void) => ReactNode; windows: ReactNode } {
  const me = useSignedInID();
  const [sharing, setSharing] = useState<{ tab: Tab; folder: Into } | null>(null);
  const newFolder = useNewFolder(t);
  const put = async (tab: Tab, folder: Into, level?: ShareLevel) => {
    if (tab.type !== "file") {
      if (!level && (await unseenIn({ kind: tab.type, id: tab.file }, channel, ruled ? "" : me))) return setSharing({ tab, folder });
      if (!(await mayShare("canvas", { channels: [channel] }))) return;
    }
    await intoFolder(t, { id: tab.file, title: tab.label || tab.title || t("untitled") }, channel, folder, level);
  };
  return {
    lines: (tab, onDone) => (
      <FolderLines t={t} channel={channel} onPut={(folder) => void put(tab, folder)} onDone={onDone} onNew={() => newFolder.ask(channel, (folder) => void put(tab, folder))} />
    ),
    windows: (
      <>
        {newFolder.window}
        {sharing && (
          <GivenTopAsk t={t} put={{ kind: sharing.tab.type, id: sharing.tab.file }} where={where} onClose={() => setSharing(null)}
            onShare={(level) => (setSharing(null), void put(sharing.tab, sharing.folder, level))} />
        )}
      </>
    ),
  };
}
