// Beside the name of someone picked or to be picked, where another of the
// workspace goes by it too: what tells the two apart. Nothing for one alone.
import { toldApart } from "./peopleNames";

export function Namesake({ id }: { id: string }) {
  const words = toldApart(id);
  return words ? <small className="m-namesake" dir="auto">{words}</small> : null;
}
