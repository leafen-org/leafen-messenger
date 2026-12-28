// Why a run stopped, to its reader: the server's own words of it, else what
// its error says. What an app's step names a file may be a canvas, and is not
// one the reader could attach again. Kept from posting, it is for who manages
// the channel to let it in, or to publish it again; kept from what a step does, for someone who may do it
// to publish it, as a step does what who published it may.
import { whyWords } from "../FailedLine";
import type { Words } from "../words";
import type { Run } from "./model";

const KEPT = /^restricted_action_(read_only|thread_only|non_threadable)_channel$/;
const NOT_THEIRS = new Set(["restricted_action", "user_is_restricted", "user_not_visible"]);

export const whyStopped = (t: Words, run: Run): string =>
  run.said || (run.error === "file_not_found" ? t("wfFileGone") : KEPT.test(run.error ?? "") ? t("wfKeptFromPosting") : NOT_THEIRS.has(run.error ?? "") ? t("wfKeptFromDoing") : whyWords(t, run.error ?? ""));
