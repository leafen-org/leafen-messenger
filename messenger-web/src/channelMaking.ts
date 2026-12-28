// What happens as a channel is made: it opens at once at Home, whichever tab
// it was made from, whom to add to it asked over it (ChannelDialog.tsx), and
// as that window goes, however it does, its box is written in next and the
// sidebar is read again.
import { focusBox } from "./focusPlaces";
import type { Conversation } from "./Frame";
import { broadcast } from "./liveBus";
import type { RawChannel } from "./raw";
import { sayAlone } from "./remind";
import type { Words } from "./words";

export const channelMaking = (o: {
  t: Words;
  workspace: string;
  draw: (channel: RawChannel) => void;
  open: (conversation: Conversation) => void;
  load: () => unknown;
  /** Whether the window making one stands. */
  making: (on: boolean) => void;
}) => ({
  made: (made: { id: string; name: string; isPrivate: boolean }) => {
    o.draw({ id: made.id, name: made.name, is_channel: true, is_private: made.isPrivate, is_member: true, num_members: 1 } as RawChannel);
    broadcast({ type: "open_rail", tab: "home", going: true });
    o.open({ kind: "channel", id: made.id, name: made.name, members: 1 });
    void o.load();
  },
  /** The window closed: a channel made, its box takes the focus, not what opened the window. */
  closed: (made: boolean) => {
    if (made) focusBox();
    o.making(false);
  },
  /** People were added to it; that everyone new comes into the channel (its ID, "" for none), where that was chosen, is said in
   * it to its maker alone. */
  filled: (madeDefault: string) => {
    focusBox();
    o.making(false);
    void o.load();
    if (madeDefault) sayAlone(madeDefault, o.t("madeDefault", { workspace: o.workspace }));
  },
});
