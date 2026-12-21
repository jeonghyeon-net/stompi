import { createSignal, For, Show } from "solid-js";
import { ask, Bar, Icon } from "./parts";
import { act, catalog, library, progress, rig, say, send } from "./state";

const extensions: Record<string, string> = { models: ".nam", impulses: ".wav" };
const titles: Record<string, string> = { models: "Amp models", impulses: "Cabinets" };

export function Upload(props: { folder: string }) {
  const extension = () => extensions[props.folder] ?? "";
  const pick = (file: File | undefined) => {
    if (!file) return;
    if (!file.name.toLowerCase().endsWith(extension())) return say(`Choose a ${extension()} file.`);
    send(file, file.name, (offset, data, last) =>
      rig.upload({ file: { folder: props.folder, name: file.name }, offset, data, last }),
    );
  };
  return (
    <Show
      when={progress()}
      fallback={
        <label class="pill upload">
          <Icon name="upload" /> Upload a {extension() || "file"}
          <input
            type="file"
            accept={extension()}
            hidden
            onChange={(e) => {
              pick(e.currentTarget.files?.[0]);
              e.currentTarget.value = "";
            }}
          />
        </label>
      }
    >
      {(p) => (
        <div class="progress">
          <span>
            {p().name} <span class="dim">{Math.round(p().done * 100)} %</span>
          </span>
          <Bar done={p().done} />
        </div>
      )}
    </Show>
  );
}

export function Library() {
  const folders = () => [
    ...new Set(
      catalog()
        ?.kinds.map((k) => k.files)
        .filter((f) => f),
    ),
  ];
  const [chosen, setChosen] = createSignal("");
  const folder = () => (folders().includes(chosen()) ? chosen() : (folders()[0] ?? ""));
  const files = () => library()?.files.filter((f) => f.folder === folder()) ?? [];
  return (
    <>
      <header>
        <div class="name">Library</div>
      </header>
      <main>
        <div class="segments">
          <For each={folders()}>
            {(name) => (
              <button type="button" classList={{ chosen: name === folder() }} onClick={() => setChosen(name)}>
                {titles[name] ?? name}
              </button>
            )}
          </For>
        </div>
        <Show when={folder()}>
          <Upload folder={folder()} />
        </Show>
        <div class="list">
          <For each={files()} fallback={<p class="dim center">No files yet. Upload one from the phone.</p>}>
            {(file) => (
              <div class="preset">
                <span class="middle">{file.name}</span>
                <button
                  type="button"
                  class="tool"
                  aria-label="More"
                  onClick={() =>
                    ask(file.name, [
                      {
                        label: "Delete",
                        danger: true,
                        run: () => act(() => rig.deleteFile({ folder: file.folder, name: file.name })),
                      },
                    ])
                  }
                >
                  <Icon name="more" />
                </button>
              </div>
            )}
          </For>
        </div>
      </main>
    </>
  );
}
