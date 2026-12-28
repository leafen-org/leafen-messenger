import { Avatar } from "./ui";

/** A group's mark at its head: one of its people's photo, how many they are on its corner. */
export function GroupFace({ people, size }: { people: { id: string; name: string }[]; size: number }) {
  const [first] = people;
  return (
    <span className="m-face m-group-face">
      {first && <Avatar name={first.name} size={size} id={first.id} />}
      <span className="m-group-avatar">{people.length}</span>
    </span>
  );
}
