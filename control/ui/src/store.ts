import { createSignal } from "solid-js";
import type { File } from "./gen/rig_pb";
import { ask, setTab } from "./parts";
import { act, catalog, kind as kindOf, library, rig, rigState, say, wifiState } from "./state";
import { getModel, type Model, type Tone, token } from "./tone3000";

/** What TONE3000 has: how people call it, where the pedal keeps it, and how its files end. */
export const formats: Record<string, { title: string; folder?: string; end?: string }> = {
  nam: { title: "Neural Amp Modeler", folder: "models", end: ".nam" },
  ir: { title: "Impulse response", folder: "impulses", end: ".wav" },
  "aida-x": { title: "AIDA-X", folder: "models", end: ".json" },
  proteus: { title: "Proteus", folder: "models", end: ".json" },
  "aa-snapshot": { title: "AA Snapshot" }, // a closed format of one company, which nothing else plays
};
/** What a file is in short, by the architecture of a Neural Amp Modeler model or its format. */
export const sort = (of: string) =>
  ({ "1": "A1", "2": "A2", custom: "Custom" })[of] ?? formats[of]?.title ?? formats.nam.title;
export const bare = (file: string) => file.replace(/\.(nam|wav|json|\w*snapshot)$/i, "");

/** The block that waits for a tone, while the user looks for one. */
export const [waiting, setWaiting] = createSignal<{ id: number; folder: string }>();
/** The tones on top of each other: the last one shows, and back leads to the one before. */
export const [trail, setTrail] = createSignal<number[]>([]);
export const [store, setStore] = createSignal(true); // or what the pedal has
export const [arriving, setArriving] = createSignal<number[]>([]);

export function find(id: number, folder: string) {
  setWaiting({ id, folder });
  setStore(true);
  setTrail([]);
  setTab("tones");
}

export function open(tone: number) {
  if (trail().at(-1) !== tone) setTrail([...trail(), tone]);
  setTab("tones");
}

export const saved = (id: number) => library()?.files.find((file) => file.source?.model === id);

export const unplayable = (tone: Tone) =>
  `StomPi cannot play ${formats[tone.format]?.title ?? tone.format} files: their format is not open.`;

const clean = (text: string) =>
  text
    .replace(/[\\/:*?"<>|\p{Cc}]/gu, " ")
    .replace(/\s+/g, " ")
    .replace(/^[. ]+|[. ]+$/g, "");

function fileName(tone: Tone, model: Model) {
  const title = clean(tone.title).slice(0, 60);
  const part = clean(model.name).slice(0, 60);
  const name = part.toLowerCase().startsWith(title.toLowerCase()) ? part : `${title} - ${part}`;
  const end = formats[tone.format].end ?? new URL(model.model_url).pathname.match(/\.\w+$/)?.[0] ?? "";
  const taken = library()?.files.some((file) => file.name.toLowerCase() === (name + end).toLowerCase());
  return bare(name) + (taken ? ` ${model.id}` : "") + end;
}

/** Has the pedal get a model from TONE3000, and plays it if a block waits for it. */
export async function download(tone: Tone, model: Model, play = true) {
  const folder = formats[tone.format]?.folder;
  if (!folder) return say(unplayable(tone));
  if (!wifiState()?.name) {
    ask(
      "The pedal needs Wi-Fi",
      [{ label: "Choose a network", run: () => setTab("pedal") }],
      "It gets tones from the internet by itself.",
    );
    return;
  }
  if (arriving().includes(model.id)) return;
  setArriving([...arriving(), model.id]);
  const file = {
    folder,
    name: fileName(tone, model),
    source: {
      tone: tone.id,
      model: model.id,
      title: tone.title,
      name: model.name,
      creator: tone.user.display_name || tone.user.username,
      gear: tone.gear,
      size: model.size ?? "",
      architecture: model.architecture_version ?? (tone.format in { nam: 0, ir: 0 } ? "" : tone.format),
      license: tone.license,
      image: tone.images?.[0] ?? "",
      url: tone.url,
    },
  };
  const done = await act(async () => rig.fetch({ file, url: model.model_url, token: await token() }));
  setArriving(arriving().filter((id) => id !== model.id));
  if (!done || !play) return;
  const block = waiting();
  if (block?.folder === folder) await choose(block.id, file.name);
}

/** Gets a file that the pedal has once more, such as after its creator changed it. */
export const again = (file: File) =>
  act(async () => {
    if (!file.source) return;
    const model = await getModel(file.source.model);
    await rig.fetch({ file, url: model.model_url, token: await token() });
    say(`“${file.name}” is up to date.`);
  });

export async function choose(id: number, file: string) {
  setWaiting();
  if (await act(() => rig.choose({ id, file }))) setTab("board");
}

const long = 400_000; // bytes, about two seconds: more of a room than of a cabinet

/** Asks where to play a file, unless a block waits for one. */
export function use(wanted: { folder: string; name: string }) {
  const block = waiting();
  if (block?.folder === wanted.folder) return choose(block.id, wanted.name);
  const chain = rigState()?.chain ?? [];
  const add = (kind: string) =>
    act(() => rig.add({ kind, file: wanted.name, place: chain.length })).then((done) => done && setTab("board"));
  const file = library()?.files.find((other) => other.folder === wanted.folder && other.name === wanted.name);
  const room = file?.source?.gear === "space" || (file?.size ?? 0) > long;
  const kinds = (catalog()?.kinds ?? []).filter((kind) => kind.files === wanted.folder);
  kinds.sort((one, other) => (one.group === other.group ? 0 : (one.group === "reverb") === room ? -1 : 1));
  ask(`Play “${bare(wanted.name)}”`, [
    ...chain
      .map((block, index) => ({ block, place: index + 1, kind: kindOf(block.kind) }))
      .filter(({ kind }) => kind?.files === wanted.folder)
      .map(({ block, place, kind }) => ({
        label: `${kind?.title} ${place}${block.file ? `, instead of “${bare(block.file)}”` : ""}`,
        icon: "swap",
        run: () => choose(block.id, wanted.name),
      })),
    ...kinds.map((kind) => ({ label: `Add ${kind.title}`, icon: "plus", run: () => add(kind.name) })),
  ]);
}
