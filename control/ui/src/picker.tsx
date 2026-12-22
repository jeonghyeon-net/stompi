import { createMemo, createSignal, For, type JSX, Show } from "solid-js";
import { boxes } from "./boxes";
import { Capacity } from "./capacity";
import { Gear } from "./gear";
import type { Kind } from "./gen/rig_pb";
import { speakerCabinet } from "./names";
import { about, Files } from "./pack";
import { type Pack, packs, player } from "./packs";
import { Icon, Missing, Picture, Search, Sheet } from "./parts";
import { toggle } from "./search";
import { catalog, group, groups } from "./state";
import "./picker.css";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");
const initials = (title: string) => title.replace(/\B\w|\W/g, "").toLowerCase();
/** What TONE3000 has more of, by group: how to call it, and its gear there. */
const captured: Record<string, { title: string; gears: string[] }> = {
  drive: { title: "pedals", gears: ["pedal"] },
  amplifier: { title: "amps", gears: ["amp", "amp-cab"] },
  cabinet: { title: "cabinets", gears: ["cab"] },
  reverb: { title: "rooms", gears: ["space"] },
  dynamics: { title: "studio gear", gears: ["outboard"] },
};

type Thing = { key: string; kind: Kind; title: string; about: string; box?: number };

const likedKey = "favorites";
const [liked, setLiked] = createSignal<string[]>(JSON.parse(localStorage.getItem(likedKey) ?? "[]"));

/** A line of the list, with a star that keeps it among the favorites. */
function Line(properties: { of: string; title: string; about: string; choose: () => void; children: JSX.Element }) {
  const on = () => liked().includes(properties.of);
  return (
    <div class="line">
      <button type="button" class="open" onClick={() => properties.choose()}>
        {properties.children}
        <span>
          <b>{properties.title}</b>
          <small>{properties.about}</small>
        </span>
      </button>
      <button
        type="button"
        class="tool"
        classList={{ lit: on() }}
        aria-label={`Favorite: ${properties.title}`}
        aria-pressed={on()}
        onClick={() => {
          setLiked(toggle(liked(), properties.of));
          localStorage.setItem(likedKey, JSON.stringify(liked()));
        }}
      >
        <Icon name="star" />
      </button>
    </div>
  );
}

/** Chooses gear or a tone on the pedal: groups at the left, what they have beside them. */
export function Picker(properties: {
  title: string;
  start?: string;
  close: () => void;
  choose: (kind: string, file?: string, box?: number) => void;
  explore: (gears: string[], query: string) => void;
}) {
  const [words, setWords] = createSignal("");
  const [chosen, setChosen] = createSignal(properties.start ?? last());
  const [opened, setOpened] = createSignal<Pack>();
  // what plays a file is not there without one: the tones are
  const all = createMemo(() =>
    (catalog()?.kinds ?? [])
      .filter((kind) => !kind.files)
      .flatMap((kind): Thing[] =>
        kind.name === speakerCabinet
          ? boxes().map((title, box) => ({
              key: `${kind.name}-${box}`,
              kind,
              title,
              about: "Cabinet and microphone",
              box,
            }))
          : [{ key: kind.name, kind, title: kind.title, about: kind.about }],
      ),
  );
  const text = () => words().toLowerCase().trim();
  const kinds = createMemo(() => {
    if (text()) {
      const short = all().filter((thing) => initials(thing.title).startsWith(text()));
      const long = all().filter((thing) =>
        `${thing.title} ${thing.kind.group} ${thing.about}`.toLowerCase().includes(text()),
      );
      return [...new Set([...short, ...long])];
    }
    if (chosen() === "favorites") return all().filter((thing) => liked().includes(thing.key));
    if (chosen() === "recent") return recent().flatMap((key) => all().find((thing) => thing.key === key) ?? []);
    return all().filter((thing) => group(thing.kind.group) === chosen());
  });
  const matching = createMemo(() =>
    packs().filter((pack) =>
      text()
        ? `${pack.title} ${pack.source?.creator}`.toLowerCase().includes(text()) ||
          pack.files.some((file) => file.name.toLowerCase().includes(text()))
        : pack.group === chosen() || (chosen() === "favorites" && liked().includes(pack.key)),
    ),
  );
  const pick = ({ key, kind, box }: Thing) => {
    setLast(group(kind.group));
    setRecent([key, ...recent().filter((other) => other !== key)].slice(0, 12));
    localStorage.setItem(recentKinds, JSON.stringify(recent()));
    properties.choose(kind.name, undefined, box);
  };
  const tabs = () => [
    "favorites",
    ...(recent().some((key) => all().some((thing) => thing.key === key)) ? ["recent"] : []),
    ...groups.filter((name) => all().some((thing) => group(thing.kind.group) === name)),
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
                <Line
                  of={pack.key}
                  title={pack.title}
                  about={about(pack)}
                  choose={() => {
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
                </Line>
              )}
            </For>
            <For each={kinds()}>
              {(thing) => (
                <Line of={thing.key} title={thing.title} about={thing.about} choose={() => pick(thing)}>
                  <Gear kind={thing.key} />
                </Line>
              )}
            </For>
            <Show when={!kinds().length && !matching().length}>
              <Show
                when={text()}
                fallback={
                  <Missing
                    icon="star"
                    title="No favorites yet"
                    text="Tap the star of a pedal, an amp or a tone, and it waits here."
                  />
                }
              >
                <Missing icon="search" title="Nothing here has that name" />
              </Show>
            </Show>
            <Show when={text() || captured[chosen()]}>
              <button
                type="button"
                class="explore"
                onClick={() => properties.explore(text() ? [] : captured[chosen()].gears, words().trim())}
              >
                <span class="photo">
                  <Icon name="tones" />
                </span>
                <span>
                  <b>{text() ? `“${words().trim()}” on TONE3000` : `More ${captured[chosen()].title}`}</b>
                  <small>{text() ? "Search captures of real gear" : "Captures of real ones on TONE3000"}</small>
                </span>
                <Icon name="next" />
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
