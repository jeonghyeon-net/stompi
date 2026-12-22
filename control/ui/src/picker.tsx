import { createMemo, createSignal, For, Show } from "solid-js";
import { Capacity } from "./capacity";
import { Gear } from "./gear";
import { Files, things } from "./pack";
import { own, type Pack, packs, player } from "./packs";
import { Icon, Picture, Search, Sheet } from "./parts";
import { catalog, group, groups, kind } from "./state";
import "./picker.css";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");
const initials = (title: string) => title.replace(/\B\w|\W/g, "").toLowerCase();
const tones = "my tones";
const captured = ["amplifier", "cabinet", "reverb", tones]; // where TONE3000 has more

/** Chooses gear or a tone on the pedal: groups at the left, what they have beside them. */
export function Picker(properties: {
  title: string;
  start?: string;
  close: () => void;
  choose: (kind: string, file?: string) => void;
  explore: () => void;
}) {
  const [words, setWords] = createSignal("");
  const [chosen, setChosen] = createSignal(properties.start ?? last());
  const [opened, setOpened] = createSignal<Pack>();
  // what plays a file is not there without one: the tones are
  const all = () => catalog()?.kinds.filter((kind) => !kind.files) ?? [];
  const text = () => words().toLowerCase().trim();
  const kinds = createMemo(() => {
    if (text()) {
      const short = all().filter((kind) => initials(kind.title).startsWith(text()));
      const long = all().filter((kind) => `${kind.title} ${kind.group} ${kind.about}`.toLowerCase().includes(text()));
      return [...new Set([...short, ...long])];
    }
    if (chosen() === "recent") return recent().flatMap((name) => all().find((kind) => kind.name === name) ?? []);
    return all().filter((kind) => group(kind.group) === chosen());
  });
  const matching = createMemo(() =>
    packs().filter((pack) =>
      text()
        ? `${pack.title} ${pack.source?.creator}`.toLowerCase().includes(text()) ||
          pack.files.some((file) => file.name.toLowerCase().includes(text()))
        : chosen() === tones || pack.group === chosen(),
    ),
  );
  const pick = (name: string) => {
    setLast(group(kind(name)?.group ?? ""));
    setRecent([name, ...recent().filter((other) => other !== name)].slice(0, 12));
    localStorage.setItem(recentKinds, JSON.stringify(recent()));
    properties.choose(name);
  };
  const tabs = () => [
    ...(recent().some(kind) ? ["recent"] : []),
    tones,
    ...groups.filter((name) => all().some((kind) => group(kind.group) === name)),
  ];
  let list!: HTMLDivElement;
  return (
    <Sheet title={properties.title} close={properties.close} full>
      <div class="picker">
        <Search
          title={`Search ${all().length + packs().length} pedals, amps and tones`}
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
                  aria-pressed={!text() && name === chosen()}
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
            <For each={matching()}>
              {(pack) => (
                <button
                  type="button"
                  onClick={() => {
                    const [file, more] = pack.files;
                    if (more) return setOpened(pack);
                    setLast(pack.group);
                    properties.choose(player(file), file.name);
                  }}
                >
                  <Picture
                    class="photo"
                    of={pack.source?.image}
                    icon={pack.folder === "impulses" ? "cabinet" : "amplifier"}
                  />
                  <span>
                    <b>{pack.title}</b>
                    <small>{pack.files.length > 1 ? things(pack) : own(pack.files[0])}</small>
                  </span>
                </button>
              )}
            </For>
            <For each={kinds()}>
              {(kind) => (
                <button type="button" onClick={() => pick(kind.name)}>
                  <Gear kind={kind.name} />
                  <span>
                    <b>{kind.title}</b>
                    <small>{kind.about}</small>
                  </span>
                </button>
              )}
            </For>
            <Show when={text() && !kinds().length && !matching().length}>
              <p class="dim center">Nothing here has that name.</p>
            </Show>
            <Show when={text() || captured.includes(chosen())}>
              <button type="button" class="explore" onClick={() => properties.explore()}>
                <Icon name="search" />
                <span>
                  <b>Find more on TONE3000</b>
                  <small>Captures of real amps, pedals, cabinets and rooms</small>
                </span>
              </button>
            </Show>
          </div>
        </div>
      </div>
      <Show when={opened()}>
        {(pack) => (
          <Files
            pack={pack()}
            close={() => setOpened()}
            choose={(file) => {
              setLast(pack().group);
              properties.choose(player(file), file.name);
            }}
          />
        )}
      </Show>
    </Sheet>
  );
}
