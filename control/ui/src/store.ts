import { createSignal } from "solid-js";
import type { File } from "./gen/rig_pb";
import { ask, setTab } from "./parts";
import { act, catalog, kind, library, rig, rigState, say, wifiState } from "./state";
import { type Model, model, type Tone, token } from "./tone3000";

export const formats: Record<string, string> = { models: "nam", impulses: "ir" };
const folders: Record<string, string> = { nam: "models", ir: "impulses" };

/** The block that waits for a tone, while the user looks for one. */
export const [waiting, setWaiting] = createSignal<{ id: number; folder: string }>();
export const [opened, setOpened] = createSignal<number>();
export const [store, setStore] = createSignal(true); // or what the pedal has
export const [arriving, setArriving] = createSignal<number[]>([]);

export function find(id: number, folder: string) {
  setWaiting({ id, folder });
  setStore(true);
  setOpened();
  setTab("tones");
}

export function open(tone: number) {
  setStore(true);
  setOpened(tone);
  setTab("tones");
}

export const saved = (id: number) => library()?.files.find((f) => f.source?.model === id);

const clean = (text: string) =>
  text
    .replace(/[\\/:*?"<>|\p{Cc}]/gu, " ")
    .replace(/\s+/g, " ")
    .replace(/^[. ]+|[. ]+$/g, "");

function fileName(t: Tone, m: Model) {
  const title = clean(t.title).slice(0, 60);
  const part = clean(m.name).slice(0, 60);
  const name = part.toLowerCase().startsWith(title.toLowerCase()) ? part : `${title} - ${part}`;
  const end = t.format === "ir" ? ".wav" : ".nam";
  const taken = library()?.files.some((f) => f.name.toLowerCase() === (name + end).toLowerCase());
  return name.replace(/\.(nam|wav)$/i, "") + (taken ? ` ${m.id}` : "") + end;
}

/** Has the pedal get a model from TONE3000, and plays it if a block waits for it. */
export async function download(t: Tone, m: Model, play = true) {
  const folder = folders[t.format];
  if (!folder) return say(`StomPi cannot play ${t.format} files.`);
  if (!wifiState()?.name) {
    ask(
      "The pedal needs Wi-Fi",
      [{ label: "Choose a network", run: () => setTab("pedal") }],
      "It gets tones from the internet by itself.",
    );
    return;
  }
  if (arriving().includes(m.id)) return;
  setArriving([...arriving(), m.id]);
  const file = {
    folder,
    name: fileName(t, m),
    source: {
      tone: t.id,
      model: m.id,
      title: t.title,
      name: m.name,
      creator: t.user.display_name || t.user.username,
      gear: t.gear,
      size: m.size ?? "",
      architecture: m.architecture_version ?? "",
      license: t.license,
      image: t.images?.[0] ?? "",
      url: t.url,
    },
  };
  const done = await act(async () => rig.fetch({ file, url: m.model_url, token: await token() }));
  setArriving(arriving().filter((id) => id !== m.id));
  if (!done || !play) return;
  const block = waiting();
  if (block?.folder === folder) await choose(block.id, file.name);
}

/** Gets a file that the pedal has once more, such as after its creator changed it. */
export const again = (f: File) =>
  act(async () => {
    if (!f.source) return;
    const m = await model(f.source.model);
    await rig.fetch({ file: f, url: m.model_url, token: await token() });
    say(`“${f.name}” is up to date.`);
  });

export async function choose(id: number, file: string) {
  setWaiting();
  if (await act(() => rig.choose({ id, file }))) setTab("rig");
}

/** Asks where to play a file, unless a block waits for one. */
export function use(f: { folder: string; name: string }) {
  const block = waiting();
  if (block?.folder === f.folder) return choose(block.id, f.name);
  const chain = rigState()?.chain ?? [];
  const add = (k: string) =>
    act(() => rig.add({ kind: k, file: f.name, place: chain.length })).then((done) => done && setTab("rig"));
  ask(`Play “${f.name}”`, [
    ...chain
      .map((b, i) => ({ b, place: i + 1, k: kind(b.kind) }))
      .filter(({ k }) => k?.files === f.folder)
      .map(({ b, place, k }) => ({
        label: `In block ${place}, ${k?.title}${b.file ? ` instead of ${b.file}` : ""}`,
        run: () => choose(b.id, f.name),
      })),
    ...(catalog()?.kinds ?? [])
      .filter((k) => k.files === f.folder)
      .map((k) => ({ label: `In a new ${k.title} block`, run: () => add(k.name) })),
  ]);
}
