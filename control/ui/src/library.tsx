import { createSignal, For, Show } from "solid-js";
import { gears } from "./filters";
import { amount, Files, menu, packMenu, things, type } from "./pack";
import { bare, packs } from "./packs";
import { Away, Icon, Missing, Picture, Search } from "./parts";
import { library } from "./state";
import { use } from "./store";

const folders: Record<string, string> = { "": "All", models: "Models", impulses: "Impulse responses" };

/** The tones on the pedal. */
export function Saved() {
  const [words, setWords] = createSignal("");
  const [folder, setFolder] = createSignal("");
  const [opened, setOpened] = createSignal<string>();
  const shown = () => {
    const text = words().toLowerCase().trim();
    return packs().filter(
      (pack) =>
        (!folder() || pack.folder === folder()) &&
        (`${pack.title} ${pack.source?.creator}`.toLowerCase().includes(text) ||
          pack.files.some((file) => file.name.toLowerCase().includes(text))),
    );
  };
  const files = () => shown().flatMap((pack) => pack.files);
  return (
    <>
      <Search title="Search the pedal" value={words()} input={setWords} />
      <div class="chips row">
        <For each={Object.entries(folders)}>
          {([name, title]) => (
            <button type="button" class="chip" aria-pressed={folder() === name} onClick={() => setFolder(name)}>
              {title}
            </button>
          )}
        </For>
      </div>
      <div class="rows">
        <For
          each={shown()}
          fallback={
            <Show when={library()} fallback={<Away />}>
              <Missing
                icon="download"
                title={packs().length ? "Nothing found" : "Nothing here yet"}
                text="Tones that you save under Explore stay on the pedal, and show up here."
              />
            </Show>
          }
        >
          {(pack) => {
            const only = pack.files.length === 1 ? pack.files[0] : undefined;
            const presets = new Set(pack.files.flatMap((file) => file.presets)).size;
            return (
              <div class="row">
                <button type="button" class="open" onClick={() => (only ? use(only) : setOpened(pack.key))}>
                  <Picture
                    class="photo"
                    of={pack.source?.image}
                    icon={pack.folder === "impulses" ? "cabinet" : "amplifier"}
                  />
                  <span class="text">
                    <b>{only ? bare(only.name) : pack.title}</b>
                    <small>
                      {[pack.source?.creator, gears[pack.source?.gear ?? ""]].filter(Boolean).join(" · ") ||
                        "Your own file"}
                    </small>
                    <small>
                      {[
                        only ? type(only) : things(pack),
                        amount(pack.files.reduce((sum, file) => sum + file.size, 0)),
                        presets && `in ${presets} preset${presets > 1 ? "s" : ""}`,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </small>
                  </span>
                </button>
                <button
                  type="button"
                  class="tool"
                  aria-label={`More for ${pack.title}`}
                  onClick={() => (only ? menu(only, true) : packMenu(pack))}
                >
                  <Icon name="more" />
                </button>
              </div>
            );
          }}
        </For>
      </div>
      <Show when={files().length}>
        <p class="dim center credit">
          {files().length === 1 ? "1 file" : `${files().length} files`},{" "}
          {amount(files().reduce((sum, file) => sum + file.size, 0))} on the pedal’s card
          <Show when={library()?.total}>, {amount(Number(library()?.free))} free</Show>
        </p>
      </Show>
      <Show when={packs().find((pack) => pack.key === opened())}>
        {(pack) => <Files pack={pack()} close={() => setOpened()} choose={use} manage />}
      </Show>
    </>
  );
}
