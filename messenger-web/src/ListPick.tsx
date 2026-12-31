// The browser's own list to pick one from, with the messenger's caret at its end, as a choice in a window has (SelectField.tsx).
import type { ComponentProps } from "react";
import { ListPick as Shared } from "@leafen/shared-web/listPick";

import * as I from "./icons";

export const ListPick = (list: ComponentProps<"select">) => <Shared {...list} mark={<I.Caret size={16} />} />;
