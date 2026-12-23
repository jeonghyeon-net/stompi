import { createMemo, createRoot } from "solid-js";
import type { File, Source } from "./gen/rig_pb";
import { neuralAmpModeler, response, responseReverb } from "./names";
import { library, parting } from "./state";

export const bare = (file: string) => file.replace(/\.(nam|wav|json|\w*snapshot)$/i, "");

/** What a file is called where it is about to go. */
export const parted = ({ folder, name }: { folder: string; name: string }) => `${folder}/${name}`;

/** The files on the pedal that belong to one tone: a tone may have hundreds, and is still one thing to look at. */
export type Pack = { key: string; folder: string; title: string; group: string; source?: Source; files: File[] };

const long = 400_000; // bytes, about two seconds: more of a room than of a cabinet
type About = { folder: string; size: number; source?: { gear: string } };
const isRoom = ({ source, size }: About) => source?.gear === "space" || (source?.gear !== "cab" && size > long);

/** The kind of block that plays a file. */
export const player = (file: About) =>
  file.folder === "models" ? neuralAmpModeler : isRoom(file) ? responseReverb : response;

const shelves: Record<string, string> = { pedal: "drive", outboard: "dynamics" };
/** The group where people look for a file: of what was captured, whatever plays it. */
export const shelf = (file: About) =>
  file.folder === "models" ? (shelves[file.source?.gear ?? ""] ?? "amplifier") : isRoom(file) ? "reverb" : "cabinet";

const order = new Intl.Collator("en", { numeric: true });

export const packs = createRoot(() =>
  createMemo((last: Pack[]) => {
    if (!library()) return last; // the best guess while the pedal is away
    const all = new Map<string, Pack>();
    for (const file of library()?.files ?? []) {
      if (parting().includes(parted(file))) continue;
      const { source, folder } = file;
      const key = `${folder}/${source?.tone || file.name}`;
      const pack = all.get(key);
      if (pack) pack.files.push(file);
      else
        all.set(key, {
          key,
          folder,
          title: source?.title || bare(file.name),
          group: shelf(file),
          source,
          files: [file],
        });
    }
    for (const pack of all.values()) pack.files.sort((one, other) => order.compare(own(one), own(other)));
    return [...all.values()].sort((one, other) => order.compare(one.title, other.title));
  }, []),
);

const byName = createRoot(() =>
  createMemo(
    () => new Map(packs().flatMap((pack) => pack.files.map((file) => [`${file.folder}/${file.name}`, { file, pack }]))),
  ),
);
export const lookUp = (folder: string, name: string) => byName().get(`${folder}/${name}`);

/** A name without the one of its tone, which stands above it. */
export function without(title: string, name: string) {
  const rest = name.toLowerCase().startsWith(title.toLowerCase())
    ? name.slice(title.length).replace(/^[\s–—:|_-]+/, "")
    : "";
  return rest || name;
}
export const own = (file: File) => without(file.source?.title ?? "", file.source?.name || bare(file.name));

/** The words of a name, a number with the word before it: "Gain 5" says more than "5". */
export function words(name: string) {
  const found: string[] = [];
  for (const word of name.match(/[\p{L}\p{N}]+(?:[.'][\p{L}\p{N}]+)*/gu) ?? []) {
    const before = found.at(-1);
    if (/^[\d.]+$/.test(word) && before && /^\p{L}+$/u.test(before)) found.push(`${before} ${word}`);
    else found.push(word);
  }
  return found;
}
