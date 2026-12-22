import { createSignal, For, Show } from "solid-js";
import type { Kind } from "./gen/rig_pb";
import { color, Icon, Picture, Sheet } from "./parts";
import { catalog, group, groups, library } from "./state";

const [last, setLast] = createSignal("drive");

/** Chooses a kind of block, or a file on the pedal that a kind plays. */
export function Picker(props: {
  title: string;
  start?: string;
  close: () => void;
  choose: (k: Kind, file: string) => void;
}) {
  const [words, setWords] = createSignal("");
  const [chosen, setChosen] = createSignal(props.start ?? last());
  const all = () => catalog()?.kinds ?? [];
  const kinds = () => {
    const text = words().toLowerCase().trim();
    return text
      ? all().filter((k) => `${k.title} ${k.group} ${k.about}`.toLowerCase().includes(text))
      : all().filter((k) => group(k.group) === chosen());
  };
  const files = (k: Kind) =>
    (k.files && (library()?.files ?? []).filter((f) => f.folder === k.files && !words())) || [];
  const pick = (k: Kind, file = "") => {
    setLast(group(k.group));
    props.choose(k, file);
  };
  return (
    <Sheet title={props.title} close={props.close} full>
      <div class="search">
        <Icon name="search" />
        <input
          type="search"
          placeholder={`Search ${all().length} blocks`}
          onInput={(e) => setWords(e.currentTarget.value)}
        />
      </div>
      <div class="picker">
        <div class="rail">
          <For each={groups.filter((name) => all().some((k) => group(k.group) === name))}>
            {(name) => (
              <button
                type="button"
                style={color(name)}
                classList={{ chosen: !words() && name === chosen() }}
                onClick={() => {
                  setWords("");
                  setChosen(name);
                }}
              >
                <Icon name={name} />
                {name}
              </button>
            )}
          </For>
        </div>
        <div class="kinds">
          <For each={kinds()} fallback={<p class="dim center">No block has that name.</p>}>
            {(k) => (
              <>
                <button type="button" class="kind" style={color(k.group)} onClick={() => pick(k)}>
                  <b>{k.title}</b>
                  <small>{k.about}</small>
                </button>
                <For each={files(k)}>
                  {(f) => (
                    <button type="button" class="kind saved" style={color(k.group)} onClick={() => pick(k, f.name)}>
                      <Picture class="cover" of={f.source?.image} icon={k.group} />
                      <span>{f.name.replace(/\.(nam|wav)$/i, "")}</span>
                    </button>
                  )}
                </For>
              </>
            )}
          </For>
          <Show when={words() && kinds().length}>
            <p class="dim center small">{kinds().length} found</p>
          </Show>
        </div>
      </div>
    </Sheet>
  );
}
