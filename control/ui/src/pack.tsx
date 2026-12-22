import { Show } from "solid-js";
import { gears } from "./filters";
import type { File } from "./gen/rig_pb";
import { Narrow } from "./narrow";
import { bare, own, type Pack } from "./packs";
import { type Action, ask, Icon, name, Sheet } from "./parts";
import { act, presetName, rig, rigState } from "./state";
import { again, formats, open, sort, use } from "./store";
import "./pack.css";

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

function remove(title: string, files: File[]) {
  const places = [...new Set(files.flatMap((file) => file.presets))];
  const playing = rigState()?.chain.some((block) => files.some((file) => file.name === block.file));
  const users = [
    ...places.slice(0, 5).map((place) => `“${presetName(place)}”`),
    ...(places.length > 5 ? [`${places.length - 5} more presets`] : []),
    ...(playing ? ["the board"] : []),
  ];
  ask(
    `Delete “${title}”?`,
    [
      {
        label: files.length > 1 ? `Delete all ${files.length}` : "Delete",
        danger: true,
        run: async () => {
          for (const file of files) if (!(await act(() => rig.deleteFile(file)))) return;
        },
      },
    ],
    users.length ? `${users.join(", ")} will play without it.` : "Nothing plays it now.",
  );
}

export function menu(file: File) {
  const title = bare(file.name);
  const actions: Action[] = [
    { label: "Play", icon: "play", run: () => use(file) },
    {
      label: "Rename",
      icon: "edit",
      run: () =>
        name("Rename", title, "Rename", (text) =>
          act(() => rig.renameFile({ file, name: text + file.name.slice(title.length) })),
        ),
    },
  ];
  const { source } = file;
  if (source)
    actions.push(
      { label: "Show on TONE3000", icon: "tones", run: () => open(source.tone) },
      { label: "Get it again", icon: "update", run: () => again(file) },
    );
  actions.push({ label: "Delete", icon: "trash", danger: true, run: () => remove(title, [file]) });
  ask(title, actions);
}

export function packMenu(pack: Pack) {
  const { source, title, files } = pack;
  ask(title, [
    ...(source ? [{ label: "Show on TONE3000", icon: "tones", run: () => open(source.tone) }] : []),
    { label: `Delete all ${files.length}`, icon: "trash", danger: true, run: () => remove(title, files) },
  ]);
}

/** Every file of a tone that is on the pedal. */
export function Files(properties: {
  pack: Pack;
  playing?: string;
  close: () => void;
  choose: (file: File) => void;
  manage?: boolean;
}) {
  return (
    <Sheet title={properties.pack.title} close={properties.close} full>
      <div class="between">
        <p class="dim">
          {[properties.pack.source?.creator, gears[properties.pack.source?.gear ?? ""]].filter(Boolean).join(" · ")}
        </p>
        <Show when={properties.pack.source}>
          {(source) => (
            <button type="button" class="chip" onClick={() => open(source().tone)}>
              On TONE3000
            </button>
          )}
        </Show>
      </div>
      <Narrow
        start={properties.pack.files.find((file) => file.name === properties.playing)}
        of={properties.pack.files}
        name={own}
        title={properties.pack.folder === "impulses" ? "responses" : "models"}
        class="box names"
      >
        {(file) => (
          <div class="named" classList={{ now: file.name === properties.playing }}>
            <button
              type="button"
              aria-current={file.name === properties.playing}
              onClick={() => properties.choose(file)}
            >
              <b>{own(file)}</b>
              <small>
                {[type(file), amount(file.size), file.presets.length && `in ${file.presets.length} presets`]
                  .filter(Boolean)
                  .join(" · ")}
              </small>
            </button>
            <Show
              when={properties.manage}
              fallback={
                <Show when={file.name === properties.playing}>
                  <Icon name="sound" />
                </Show>
              }
            >
              <button type="button" class="tool" aria-label={`More for ${own(file)}`} onClick={() => menu(file)}>
                <Icon name="more" />
              </button>
            </Show>
          </div>
        )}
      </Narrow>
    </Sheet>
  );
}
