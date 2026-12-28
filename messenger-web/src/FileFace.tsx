// A file's face where one is picked or asked about: a picture itself, a canvas's or a
// list's mark, any other's by its kind.
import { GIVEN_KINDS, kindOf, markOf } from "./fileKinds";
import { SmallPicture } from "./FilePicture";
import { GivenFace } from "./GivenFace";
import type { ShownFile } from "./MessageFiles";

export function FileFace({ file, size }: { file: Pick<ShownFile, "name" | "mimetype" | "url">; size?: number }) {
  const given = GIVEN_KINDS[file.mimetype];
  if (given) return <GivenFace kind={given} size={size} />;
  if (file.mimetype.startsWith("image/") && file.url) return <SmallPicture className="m-file-mark" file={file} />;
  return <span className="m-file-mark" data-kind={kindOf(file)}>{markOf(file.name, file.mimetype)}</span>;
}
