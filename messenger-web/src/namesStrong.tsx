// Names in a sentence, each standing out from the words that join them.
import { Fragment, type ReactNode } from "react";

import { inLine, messengerLanguage } from "./words";

export const namesStrong = (names: readonly string[]): ReactNode =>
  new Intl.ListFormat(messengerLanguage(), { type: "conjunction" })
    .formatToParts(names)
    .map((part, at) => (part.type === "element" ? <strong key={at}>{inLine(part.value)}</strong> : <Fragment key={at}>{part.value}</Fragment>));
