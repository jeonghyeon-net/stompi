import { createMemo, createSignal, For, Show } from "solid-js";
import { Capacity } from "./capacity";
import { Gear } from "./gear";
import type { File, Kind } from "./gen/rig_pb";
import { Picture, Search, Sheet } from "./parts";
import { catalog, group, groups, kind, library } from "./state";
import { bare } from "./store";
import "./picker.css";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");
const initials = (title: string) => title.replace(/\B\w|\W/g, "").toLowerCase();

/** Chooses a kind of block, or a file on the pedal that a kind plays: groups at the left, what they have beside them. */
export function Picker(properties: {
  title: string;
  start?: string;
  close: () => void;
  choose: (kind: Kind, file: string) => void;
}) {
  const [words, setWords] = createSignal("");
  const [chosen, setChosen] = createSignal(properties.start ?? last());
  const all = () => catalog()?.kinds ?? [];
  const matching = () => {
    const text = words().toLowerCase().trim();
    if (text) {
      const short = all().filter((kind) => initials(kind.title).startsWith(text));
      const long = all().filter((kind) => `${kind.title} ${kind.group} ${kind.about}`.toLowerCase().includes(text));
      return [...new Set([...short, ...long])];
    }
    if (chosen() === "recent") return recent().flatMap((name) => kind(name) ?? []);
    return all().filter((kind) => group(kind.group) === chosen());
  };
  const rows = createMemo(() =>
    matching().flatMap((kind): { kind: Kind; file?: File }[] => [
      { kind },
      ...(library()?.files ?? [])
        .filter((file) => kind.files && file.folder === kind.files)
        .map((file) => ({ kind, file })),
    ]),
  );
  const pick = (kind: Kind, file = "") => {
    setLast(group(kind.group));
    setRecent([kind.name, ...recent().filter((name) => name !== kind.name)].slice(0, 12));
    localStorage.setItem(recentKinds, JSON.stringify(recent()));
    properties.choose(kind, file);
  };
  const tabs = () => [
    ...(recent().some(kind) ? ["recent"] : []),
    ...groups.filter((name) => all().some((kind) => group(kind.group) === name)),
  ];
  let list!: HTMLDivElement;
  return (
    <Sheet title={properties.title} close={properties.close} full>
      <div class="picker">
        <Search
          title={`Search ${all().length} pedals and amps`}
          value={words()}
          input={(text) => {
            setWords(text);
            list.scrollTop = 0;
          }}
        />
        <Capacity />
        <div class="shelves">
          <div class="groups">
            <For each={tabs()}>
              {(name) => (
                <button
                  type="button"
                  aria-pressed={!words() && name === chosen()}
                  onClick={() => {
                    setWords("");
                    setChosen(name);
                    list.scrollTop = 0;
                  }}
                >
                  {name}
                </button>
              )}
            </For>
          </div>
          <div class="kinds" ref={list}>
            <For each={rows()} fallback={<p class="dim center">Nothing has that name.</p>}>
              {({ kind, file }) => (
                <button type="button" onClick={() => pick(kind, file?.name)}>
                  <Show when={file} fallback={<Gear kind={kind.name} />}>
                    <Picture class="photo" of={file?.source?.image} icon="wave" />
                  </Show>
                  <span>
                    <b>{file ? file.source?.title || bare(file.name) : kind.title}</b>
                    <small>{file ? file.source?.name || "On the pedal" : kind.about}</small>
                  </span>
                </button>
              )}
            </For>
          </div>
        </div>
      </div>
    </Sheet>
  );
}
