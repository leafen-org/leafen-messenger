// "탭 이름 바꾸기" of a canvas's, a list's, a file's or a link's tab: a name of
// its own at that conversation's top, or none for the file's — a link's page's
// own, or, of a thing of this server's, what each reader may know it by.
import { useState } from "react";

import { act } from "./act";
import { ClearableInput } from "./ClearableInput";
import { FolderWindow } from "./FolderWindows";
import { cutName, nameToKeep } from "./linkNamed";
import type { Words } from "./words";

/** link: the address the tab of one leads to, whose title is what it is called to the reader. */
export function TabNameWindow(o: { t: Words; channel: string; tab: { id: string; label: string; title: string; link?: string }; onClose: () => void }) {
  const { t, tab } = o;
  const [label, setLabel] = useState(tab.label || tab.title);
  const save = async () => {
    const own = label.trim() === tab.title ? "" : label.trim();
    return act("conversations.tabs.rename", { channel: o.channel, tab_id: tab.id, label: own || (tab.link ? cutName(await nameToKeep(tab.link)) : "") });
  };
  return (
    <FolderWindow t={t} title={t("renameTab")} yes={t("save")} ready onClose={o.onClose} onSave={save}>
      <label className="m-field-label" htmlFor="m-tab-name">{t("tabName")}</label>
      <ClearableInput t={t} id="m-tab-name" value={label} placeholder={tab.title || tab.link || t("untitled")} onChange={setLabel} />
      <p className="m-field-help">{t(tab.link ? "tabNameHelpLink" : "tabNameHelp")}</p>
    </FolderWindow>
  );
}
