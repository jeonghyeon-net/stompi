import { For, Show } from "solid-js";
import { favorites, prefer } from "./favorites";
import { gears } from "./filters";
import type { File } from "./gen/rig_pb";
import { doing, forgetSteps } from "./history";
import { Icon } from "./icons";
import { Narrow } from "./narrow";
import { bare, own, type Pack, parted } from "./packs";
import { type Action, ask, name, PedalSheet, Row } from "./parts";
import { act, library, partWith, presetName, rig, rigState, until } from "./state";
import { again, clean, formats, lead, open, place, sort } from "./store";

export const list = (words: string[]) => [words.slice(0, -1).join(", "), words.at(-1)].filter(Boolean).join(" and ");
export const amount = (bytes: number) =>
  bytes < 1e6
    ? `${Math.ceil(bytes / 1e3)} kB`
    : bytes < 1e9
      ? `${(bytes / 1e6).toFixed(1)} MB`
      : `${(bytes / 1e9).toFixed(1)} GB`;

export const type = (file: File) =>
  file.folder === "impulses" ? formats.ir.title : sort(file.source?.architecture ?? "");
export const things = ({ folder, files }: Pack) =>
  `${files.length} ${folder === "impulses" ? "impulse responses" : "models"}`;

/** What a tone is in a few words: never its name again. */
export const about = (pack: Pack) => {
  const [file, more] = pack.files;
  return more ? things(pack) : own(file) === pack.title ? type(file) : own(file);
};

/** Deletes files, and asks first when something plays them. */
function remove(title: string, files: File[]) {
  const places = [...new Set(files.flatMap((file) => file.presets))];
  const playing = rigState()?.chain.some((block) =>
    files.some(({ name }) => name === block.file || name === block.second),
  );
  const users = [
    ...places.slice(0, 5).map((place) => `“${presetName(place)}”`),
    ...(places.length > 5 ? [`${places.length - 5} more presets`] : []),
    ...(playing ? ["the board"] : []),
  ];
  const names = files.map(parted);
  const there = () => library()?.files.some((file) => names.includes(parted(file)));
  const go = () =>
    partWith(names, `“${title}” is deleted.`, async () => {
      for (const file of files) if (!(await act(() => rig.deleteFile(file)))) return;
      await until(library, () => !there());
    });
  if (!users.length) return go();
  const label = files.length > 1 ? `Delete all ${files.length}` : "Delete";
  ask(`Delete “${title}”?`, [{ label, danger: true, run: go }], `${list(users)} will play without it.`);
}

/** What can be done with a file. One of TONE3000 keeps the name that it has there. */
function actions(file: File): Action[] {
  const title = bare(file.name);
  const rename = async (text: string) => {
    const next = clean(text) + file.name.slice(title.length);
    const [old, now] = [parted(file), parted({ ...file, name: next })];
    const done = await doing(() => act(() => rig.renameFile({ file, name: next })));
    if (done) forgetSteps(); // which know the board by the old name
    if (done && favorites().includes(old)) {
      prefer(old, false);
      prefer(now);
    }
    return !!done;
  };
  const wrong = (text: string) => {
    const next = (clean(text) + file.name.slice(title.length)).toLowerCase();
    const taken = library()?.files.some(
      (other) => other.folder === file.folder && other.name !== file.name && other.name.toLowerCase() === next,
    );
    return taken
      ? "Another file has that name."
      : text && !clean(text)
        ? "A name needs letters or numbers."
        : undefined;
  };
  return [
    file.source
      ? { label: "Get it again", icon: "download", run: () => again(file) }
      : { label: "Rename", icon: "edit", run: () => name("Rename", title, "Rename", rename, { wrong }) },
    { label: "Delete", icon: "trash", danger: true, run: () => remove(title, [file]) },
  ];
}

export function used(presets: number[]) {
  const count = new Set(presets).size;
  return count > 0 && `in\u00a0${count}\u00a0preset${count > 1 ? "s" : ""}`;
}

const addition = (run: () => void): Action => ({ label: "Add it to the board", icon: "plus", run });
/** What can be done with a tone. What leads elsewhere goes there with away. */
export function manage({ key, title, source, files }: Pack, away = (go: () => void) => go()): Action[] {
  const tone = source?.tone;
  const show = { label: "Show on TONE3000", icon: "tones", run: () => tone && away(() => open(tone)) };
  const all = { label: `Delete all ${files.length}`, icon: "trash", danger: true, run: () => remove(title, files) };
  return [
    addition(() => away(() => lead(key))),
    ...(tone ? [show] : []),
    ...(files.length > 1 ? [all] : actions(files[0])),
  ];
}

/** Every file of a tone that is on the pedal, to choose from, or to manage them. */
export function Files(properties: {
  pack: Pack;
  playing?: string;
  close: () => void;
  leave?: () => void; // closes what it was opened from, when it leads elsewhere
  choose?: (file: File) => void;
  clear?: string; // what has to stay in sight beside it
}) {
  const files = () => properties.pack.files;
  const source = () => properties.pack.source;
  const alone = () => !properties.choose && files().length === 1;
  const facts = (file: File) => [type(file), amount(file.size), used(file.presets)].filter(Boolean).join(" · ");
  const away = (go: () => void) => {
    properties.close();
    properties.leave?.();
    go();
  };
  return (
    <PedalSheet title={properties.pack.title} close={properties.close} clear={properties.clear} full={!alone()}>
      <p class="dim">
        {[source()?.creator, gears[source()?.gear ?? ""], alone() && facts(files()[0])].filter(Boolean).join(" · ")}
      </p>
      <Show when={!properties.choose}>
        <div class="box">
          <For each={manage(properties.pack, away)}>
            {(action) => (
              <Row
                picture={<Icon name={action.icon ?? ""} />}
                title={action.label}
                danger={action.danger}
                open={() => action.run("")}
              />
            )}
          </For>
        </div>
      </Show>
      <Show when={!alone()}>
        <Narrow
          start={files().find((file) => file.name === properties.playing)}
          of={files()}
          name={own}
          title={properties.pack.folder === "impulses" ? "responses" : "models"}
        >
          {(file) => (
            <Row
              title={own(file)}
              lines={[facts(file)]}
              current={file.name === properties.playing}
              end={
                <Show when={!properties.choose || file.name === properties.playing}>
                  <Icon name={properties.choose ? "sound" : "more"} />
                </Show>
              }
              open={() =>
                properties.choose
                  ? properties.choose(file)
                  : ask(own(file), [addition(() => away(() => place(file))), ...actions(file)])
              }
            />
          )}
        </Narrow>
      </Show>
    </PedalSheet>
  );
}
