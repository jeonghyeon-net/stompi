import { createSignal, For, Show } from "solid-js";
import type { File } from "./gen/rig_pb";
import { type Action, ask, Icon, name, Picture } from "./parts";
import { act, library, presetName, rig, rigState } from "./state";
import { again, open, use, waiting } from "./store";
import { gears } from "./tone";

const titles: Record<string, string> = { "": "All", models: "NAM models", impulses: "Impulse responses" };
const size = (bytes: number) => (bytes < 1e6 ? `${Math.ceil(bytes / 1e3)} kB` : `${(bytes / 1e6).toFixed(1)} MB`);

function menu(f: File) {
  const end = f.name.slice(f.name.lastIndexOf("."));
  const actions: Action[] = [
    { label: "Play", run: () => use(f) },
    {
      label: "Rename…",
      run: () =>
        name("Rename", f.name.slice(0, -end.length), "Rename", (text) =>
          act(() => rig.renameFile({ file: f, name: text + end })),
        ),
    },
  ];
  const source = f.source;
  if (source)
    actions.push(
      { label: "Show on TONE3000", run: () => open(source.tone) },
      { label: "Download again", run: () => again(f) },
    );
  const users = [
    ...f.presets.map((place) => `“${presetName(place)}”`),
    ...(rigState()?.chain.some((b) => b.file === f.name) ? ["the rig"] : []),
  ];
  actions.push({
    label: "Delete",
    danger: true,
    run: () =>
      ask(
        `Delete “${f.name}”?`,
        [{ label: "Delete", danger: true, run: () => act(() => rig.deleteFile(f)) }],
        users.length ? `${users.join(", ")} will play without it.` : undefined,
      ),
  });
  ask(f.name, actions);
}

/** The files on the pedal. */
export function Saved() {
  const [words, setWords] = createSignal("");
  const [folder, setFolder] = createSignal("");
  const files = () => {
    const wanted = waiting()?.folder ?? folder();
    const text = words().toLowerCase();
    return (library()?.files ?? []).filter(
      (f) =>
        (!wanted || f.folder === wanted) &&
        `${f.name} ${f.source?.title} ${f.source?.creator}`.toLowerCase().includes(text),
    );
  };
  return (
    <>
      <div class="search">
        <Icon name="search" />
        <input type="search" placeholder="Search the pedal" onInput={(e) => setWords(e.currentTarget.value)} />
      </div>
      <Show when={!waiting()}>
        <div class="scroller">
          <For each={Object.entries(titles)}>
            {([name, title]) => (
              <button type="button" class="pill" aria-pressed={folder() === name} onClick={() => setFolder(name)}>
                {title}
              </button>
            )}
          </For>
        </div>
      </Show>
      <div class="list">
        <For
          each={files()}
          fallback={<p class="dim center">Nothing here yet. Tones that you save from TONE3000 show up here.</p>}
        >
          {(f) => (
            <div class="tone">
              <button type="button" class="open" onClick={() => use(f)}>
                <Picture class="cover" of={f.source?.image} icon={f.folder === "impulses" ? "cabinet" : "amp"} />
                <span class="text">
                  <b>{f.name.replace(/\.(nam|wav)$/i, "")}</b>
                  <small>{[f.source?.creator, gears[f.source?.gear ?? ""]].filter(Boolean).join(" · ")}</small>
                  <small>
                    <i class="badge">
                      {f.folder === "impulses" ? "IR" : f.source?.architecture ? `A${f.source.architecture}` : "NAM"}
                    </i>
                    {size(f.size)}
                    {f.presets.length ? ` · in ${f.presets.length} preset${f.presets.length > 1 ? "s" : ""}` : ""}
                  </small>
                </span>
              </button>
              <button type="button" class="tool" aria-label="More" onClick={() => menu(f)}>
                <Icon name="more" />
              </button>
            </div>
          )}
        </For>
      </div>
      <p class="dim center small">{size(files().reduce((sum, f) => sum + f.size, 0))} on the pedal's card</p>
    </>
  );
}
