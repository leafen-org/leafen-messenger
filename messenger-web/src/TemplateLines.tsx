// The + of a channel's tabs while it has no canvas: three of the bundles that
// set a channel up, by name, each opening the window of them at itself, and
// the window at its start (channelTemplates).
import { useEffect, useState } from "react";

import * as I from "./icons";
import { messengerLanguage, type Words } from "./words";

const OFFERED = 3;

export function TemplateLines({ t, onPick }: { t: Words; onPick: (bundle: string) => void }) {
  const [bundles, setBundles] = useState<{ key: string; name: string }[]>([]);
  useEffect(() => {
    let live = true;
    // Its words come with the window's own, which few open.
    void Promise.all([import("./channelTemplates/bundles"), import("./channelTemplates/words").then((read) => read.templateWords(messengerLanguage()))])
      .then(([{ BUNDLES }, words]) => live && setBundles(BUNDLES.slice(0, OFFERED).map(({ key }) => ({ key, name: words.bundles[key]?.name ?? "" }))));
    return () => void (live = false);
  }, []);
  return (
    <>
      <div className="m-menu-group">{t("ctTry")}</div>
      {bundles.map((one) => (
        <button key={one.key} type="button" role="menuitem" onClick={() => onPick(one.key)}><I.Copy size={16} /><span>{one.name}</span></button>
      ))}
      <button type="button" role="menuitem" onClick={() => onPick("")}><span>{t("ctMore")}</span></button>
    </>
  );
}
