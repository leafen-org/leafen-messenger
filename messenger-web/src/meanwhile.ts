// A list read whole, whose things are told of one by one too — as the reader changes them here, as the live line tells
// of them: an answer on its way was written before those, and what was told since goes over it, or a thing just made
// would go from the screen, and one just taken away come back.

/** What is told of a list's things, by their keys, while it is read. later: whether what was told of one is later than what the reading says of it, where they say when. */
export function meanwhile<T>(later: (told: T, read: T) => boolean = () => true) {
  const readings = new Set<Map<string, T | null>>();
  return {
    /** One of its things as it is now, null for one that went. */
    told(key: string, one: T | null) {
      for (const since of readings) since.set(key, one);
    },
    /** A reading begins: gives what ends it, putting over its answer what was told since; with none, it failed. */
    begin(): (read?: Record<string, T>) => Record<string, T> {
      const since = new Map<string, T | null>();
      readings.add(since);
      return (read) => {
        readings.delete(since);
        const all = { ...read };
        for (const [key, one] of read ? since : [])
          if (!one) delete all[key];
          else if (!all[key] || later(one, all[key])) all[key] = one;
        return all;
      };
    },
  };
}

/** What is done to a list, each a function of all of it, done again to an answer asked for before: a name changed, a
 * thing drawn or taken away while the list, or one thing of it, was on its way is so in the answer too. */
export function redone<T>() {
  let asked = 0;
  const readings = new Map<number, ((now: T) => T)[]>();
  return {
    /** Something was done to it — told by a reading (its turn), to those asked for before that one alone. */
    did(how: (now: T) => T, turn = Infinity) {
      for (const [at, since] of readings) if (at < turn) since.push(how);
    },
    /** A reading begins: its turn; so, what was read with what was done since over it; over, once it answered,
     * however it went; and end, both at once. What was read may stand among what was there already, done to twice then:
     * each function leaves alone what is so already. */
    begin() {
      const turn = ++asked;
      const since: ((now: T) => T)[] = [];
      readings.set(turn, since);
      const so = (read: T) => since.reduce((now, how) => how(now), read);
      return { turn, so, over: () => void readings.delete(turn), end: (read: T) => (readings.delete(turn), so(read)) };
    },
  };
}
