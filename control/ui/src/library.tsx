import { createSignal, For, Show } from "solid-js";
import { gears } from "./filters";
import type { File } from "./gen/rig_pb";
import { type Action, Away, ask, Icon, Missing, name, Picture, Search } from "./parts";
import { act, library, presetName, rig, rigState } from "./state";
import { again, bare, formats, open, sort, use, waiting } from "./store";

const folders: Record<string, string> = { "": "All", models: "Models", impulses: "Impulse responses" };
const size = (bytes: number) =>
  bytes < 1e6
    ? `${Math.ceil(bytes / 1e3)} kB`
    : bytes < 1e9
      ? `${(bytes / 1e6).toFixed(1)} MB`
      : `${(bytes / 1e9).toFixed(1)} GB`;

function menu(file: File) {
  const actions: Action[] = [
    { label: "Play", icon: "play", run: () => use(file) },
    {
      label: "Rename",
      icon: "edit",
      run: () =>
        name("Rename", bare(file.name), "Rename", (text) =>
          act(() => rig.renameFile({ file: file, name: text + file.name.slice(bare(file.name).length) })),
        ),
    },
  ];
  const source = file.source;
  if (source)
    actions.push(
      { label: "Show on TONE3000", icon: "tones", run: () => open(source.tone) },
      { label: "Get it again", icon: "update", run: () => again(file) },
    );
  const users = [
    ...file.presets.map((place) => `“${presetName(place)}”`),
    ...(rigState()?.chain.some((block) => block.file === file.name) ? ["the board"] : []),
  ];
  actions.push({
    label: "Delete",
    icon: "trash",
    danger: true,
    run: () =>
      ask(
        `Delete “${bare(file.name)}”?`,
        [{ label: "Delete", danger: true, run: () => act(() => rig.deleteFile(file)) }],
        users.length ? `${users.join(", ")} will play without it.` : "Nothing plays it now.",
      ),
  });
  ask(bare(file.name), actions);
}

/** The files on the pedal. */
export function Saved() {
  const [words, setWords] = createSignal("");
  const [folder, setFolder] = createSignal("");
  const all = () => library()?.files ?? [];
  const files = () => {
    const wanted = waiting()?.folder ?? folder();
    const text = words().toLowerCase().trim();
    return all().filter(
      (file) =>
        (!wanted || file.folder === wanted) &&
        `${file.name} ${file.source?.title} ${file.source?.creator}`.toLowerCase().includes(text),
    );
  };
  return (
    <>
      <Search title="Search the pedal" input={setWords} />
      <Show when={!waiting()}>
        <div class="chips row">
          <For each={Object.entries(folders)}>
            {([name, title]) => (
              <button type="button" class="chip" aria-pressed={folder() === name} onClick={() => setFolder(name)}>
                {title}
              </button>
            )}
          </For>
        </div>
      </Show>
      <div class="rows">
        <For
          each={files()}
          fallback={
            <Show when={library()} fallback={<Away />}>
              <Missing
                icon="download"
                title={all().length ? "Nothing found" : "Nothing here yet"}
                text="Tones that you save under Explore stay on the pedal, and show up here."
              />
            </Show>
          }
        >
          {(file) => (
            <div class="row">
              <button type="button" class="open" onClick={() => use(file)}>
                <Picture
                  class="photo"
                  of={file.source?.image}
                  icon={file.folder === "impulses" ? "cabinet" : "amplifier"}
                />
                <span class="text">
                  <b>{bare(file.name)}</b>
                  <small>
                    {[file.source?.creator, gears[file.source?.gear ?? ""]].filter(Boolean).join(" · ") ||
                      "Your own file"}
                  </small>
                  <small>
                    {[
                      file.folder === "impulses" ? formats.ir.title : sort(file.source?.architecture ?? ""),
                      size(file.size),
                      file.presets.length && `in ${file.presets.length} preset${file.presets.length > 1 ? "s" : ""}`,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </small>
                </span>
              </button>
              <button type="button" class="tool" aria-label={`More for ${bare(file.name)}`} onClick={() => menu(file)}>
                <Icon name="more" />
              </button>
            </div>
          )}
        </For>
      </div>
      <Show when={files().length}>
        <p class="dim center credit">
          {files().length} files, {size(files().reduce((sum, file) => sum + file.size, 0))} on the pedal's card
          <Show when={library()?.total}>, {size(Number(library()?.free))} free</Show>
        </p>
      </Show>
    </>
  );
}
