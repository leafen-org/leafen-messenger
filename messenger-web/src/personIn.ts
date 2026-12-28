// Someone's profile as it is shown in the workspace before the reader. The people
// the screens hold are as every workspace the two share shows them, a direct
// message being of none; one whose workspace shows more — an address, a phone
// number — is read there. What isn't shown the server doesn't tell
// (messenger/profiles_shown.go), so what came is what shows.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";
import type { Profile, User } from "./usePeople";

// The parts of a profile a workspace may not show.
const parts = ({ email, phone, pronouns, name_pronunciation, name_recording, start_date }: Profile = {}): Profile =>
  ({ email, phone, pronouns, name_pronunciation, name_recording, start_date });

/** user as the workspace (place, "" for none) shows them, read again as they or what it shows change. */
export function usePersonIn(user: User, place = ""): User {
  const [read, setRead] = useState<{ of: string; shown: Profile } | null>(null);
  const [turn, setTurn] = useState(0);
  const of = `${user.id} ${place}`;
  useEffect(() => {
    let current = true;
    // quiet: they stay as the screens have them, which tells no more than is shown.
    const at: Record<string, string> = place ? { team_id: place } : {};
    void callMethod("users.info", { user: user.id, ...at }).then((answer) => {
      if (current && answer.ok) setRead({ of, shown: parts(answer.user.profile) });
    });
    return () => {
      current = false;
    };
  }, [user.id, user.profile, place, turn]);
  useLive((event) => {
    if (event.type === "team_pref_change") setTurn((now) => now + 1);
  });
  return read?.of === of ? { ...user, profile: { ...user.profile, ...read.shown } } : user;
}
