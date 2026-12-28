// In a conversation's place, where an address or a link led to one the reader
// can't see: that they can't. Whether there is one is not told — one that is
// private, one they were taken off, one deleted and one never made read the
// same —, nor its name.
import * as I from "./icons";
import type { Words } from "./words";

export function Unseen({ t, message }: { t: Words; message: boolean }) {
  return (
    <div className="m-threads" data-unseen="">
      <div className="m-header"><h1># {t("unknownChannel")}</h1></div>
      <div className="m-threads-list">
        <div className="m-threads-none" role="status">
          <I.Lock size={40} />
          <h2>{t(message ? "messageNotShown" : "channelNotShown")}</h2>
        </div>
      </div>
    </div>
  );
}
