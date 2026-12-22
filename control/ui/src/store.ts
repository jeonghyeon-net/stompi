import { createSignal } from "solid-js";
import type { File } from "./gen/rig_pb";
import { bare, player } from "./packs";
import { ask, setTab } from "./parts";
import { act, library, rig, rigState, say, wifiState } from "./state";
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

/** Where on the board a tone is wanted, while the user looks for one: in place of a block, or between two. */
export type Where = { place?: number; replace?: number };
export const [waiting, setWaiting] = createSignal<Where>();
/** The tones on top of each other: the last one shows, and back leads to the one before. */
export const [trail, setTrail] = createSignal<number[]>([]);
export const [store, setStore] = createSignal(true); // or what the pedal has
export const [arriving, setArriving] = createSignal<number[]>([]);

export function find(where?: Where) {
  setWaiting(where);
  setStore(true);
  setTrail([]);
  setTab("tones");
}

/** Puts something on the board. A block that only plays another file keeps its settings. */
export function put(kind: string, where: Where, file = "") {
  const before = rigState()?.chain.find((block) => block.id === where.replace);
  return before?.kind === kind && file ? rig.choose({ id: before.id, file }) : rig.add({ kind, file, ...where });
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
  const whole = clean(model.name);
  const part = whole.slice(0, 60);
  const name = part.toLowerCase().startsWith(title.toLowerCase()) ? part : `${title} - ${part}`;
  const end = formats[tone.format].end ?? new URL(model.model_url).pathname.match(/\.\w+$/)?.[0] ?? "";
  // of a tone with hundreds of models, many start with the same words
  const taken =
    whole !== part || library()?.files.some((file) => file.name.toLowerCase() === (name + end).toLowerCase());
  return bare(name) + (taken ? ` ${model.id}` : "") + end;
}

/** Has the pedal get a model from TONE3000, and plays it if a block waits for it. */
export async function download(tone: Tone, model: Model, now = true) {
  const folder = formats[tone.format]?.folder;
  if (!folder) return say(unplayable(tone));
  if (!wifiState()?.name)
    return ask(
      "The pedal needs Wi-Fi",
      [{ label: "Choose a network", run: () => setTab("pedal") }],
      "It gets tones from the internet by itself.",
    );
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
  if (!done || !now) return done;
  const where = waiting();
  if (where) await play(saved(model.id) ?? { ...file, size: 0 }, where);
  return done;
}

/** Gets a file that the pedal has once more, such as after its creator changed it. */
export const again = (file: File) =>
  act(async () => {
    if (!file.source) return;
    const model = await getModel(file.source.model);
    await rig.fetch({ file, url: model.model_url, token: await token() });
    say(`“${file.name}” is up to date.`);
  });

async function play(file: Playable, where: Where) {
  setWaiting();
  if (await act(() => put(player(file), where, file.name))) setTab("board");
}

type Playable = Parameters<typeof player>[0] & { name: string };

/** Asks where to play a file, unless a place waits for one. */
export function use(file: Playable) {
  const where = waiting();
  if (where) return play(file, where);
  const chain = rigState()?.chain ?? [];
  ask(`Play “${bare(file.name)}”`, [
    { label: "Add it to the board", icon: "plus", run: () => play(file, { place: chain.length }) },
    ...chain
      .filter((block) => block.file)
      .map((block) => ({
        label: `Instead of “${bare(block.file)}”`,
        icon: "swap",
        run: () => play(file, { replace: block.id }),
      })),
  ]);
}
