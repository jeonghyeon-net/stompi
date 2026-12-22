import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import { box, boxes } from "./boxes";
import { favorites, Star } from "./favorites";
import { Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { Sheet } from "./layers";
import { cased, pictured, plays } from "./look";
import { captured, speakerCabinet } from "./names";
import { about, Files } from "./pack";
import { type Pack, packs, player } from "./packs";
import { Missing, Photo, Row, Search } from "./parts";
import { Power } from "./power";
import { catalog, group, groups, kind } from "./state";
import "./picker.css";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");
const initials = (title: string) => title.replace(/\B\w|\W/g, "").toLowerCase();

/** The parts of a long group. Something belongs to the last of them that it has a word of. */
const parts: Record<string, [string, RegExp][]> = {
  drive: [
    ["Overdrive", /./],
    ["Distortion", /distortion|metal|crusher|folder/i],
    ["Fuzz", /fuzz/i],
    ["Bass", /bass/i],
  ],
  amplifier: [
    ["Clean", /./],
    ["Crunch", /^(?!.*clean)/i],
    ["High gain", /gain|heavy|wall|lead/i],
    ["Bass", /bass/i],
  ],
  cabinet: [
    ["Guitar", /./],
    ["Bass", /bass/i],
  ],
};
const part = (thing: Thing) =>
  thing.pack
    ? "Your tones"
    : parts[thing.group]?.findLast(([, words]) => words.test(`${thing.title} ${thing.about}`))?.[0];

/** What can be chosen: gear of the pedal, one of its cabinets, or a tone. */
type Thing = { key: string; title: string; about: string; group: string; names: string } & (
  | { kind: string; box?: number; pack?: undefined }
  | { pack: Pack }
);

/** Chooses gear or a tone on the pedal: groups at the left, what they have beside them. */
export function Picker(properties: {
  replace?: Block;
  close: () => void;
  choose: (kind: string, file?: string, box?: number) => void;
  explore: (gears: string[], query: string) => void;
}) {
  const [words, setWords] = createSignal("");
  const { replace } = properties;
  const now = plays(replace)?.pack;
  const present = now?.key ?? (replace && cased(replace.kind, box(replace)));
  const [chosen, setChosen] = createSignal(now?.group ?? kind(replace?.kind ?? "")?.group ?? last());
  const [opened, setOpened] = createSignal<Pack>();
  // what plays a file is not there without one: the tones are
  const all = createMemo((): Thing[] => [
    ...packs().map((pack) => ({
      key: pack.key,
      title: pack.title,
      about: about(pack),
      group: pack.group,
      names: [pack.group, pack.source?.creator, ...pack.files.map((file) => file.name)].join(" "),
      pack,
    })),
    ...(catalog()?.kinds ?? [])
      .filter((kind) => !kind.files)
      .flatMap(({ name, title, about, group: of }): Thing[] => {
        const thing = { kind: name, group: group(of), names: of };
        if (name !== speakerCabinet) return [{ ...thing, key: name, title, about }];
        return boxes().map(({ box, title, about }) => ({ ...thing, key: cased(name, box), title, about, box }));
      }),
  ]);
  const text = () => words().toLowerCase().trim();
  const inside = (thing: Thing) =>
    chosen() === "favorites" ? favorites().includes(thing.key) : thing.group === chosen();
  const shown = createMemo(() => {
    const own =
      chosen() === "recent"
        ? recent().flatMap((key) => all().find((thing) => thing.key === key) ?? [])
        : all().filter(inside);
    if (!text()) return { own, others: [] };
    const short = (thing: Thing) => initials(thing.title).startsWith(text());
    const has = (thing: Thing) => {
      const said = `${thing.title} ${thing.about} ${thing.names}`.toLowerCase();
      return text()
        .split(/\s+/)
        .every((word) => said.includes(word));
    };
    const found = all()
      .filter((thing) => short(thing) || has(thing))
      .sort((one, other) => +short(other) - +short(one));
    return {
      own: found.filter((thing) => own.includes(thing)),
      others: found.filter((thing) => !own.includes(thing)),
    };
  });
  const pick = (thing: Thing) => {
    if (thing.pack) {
      const [file, more] = thing.pack.files;
      if (more) return setOpened(thing.pack);
      setLast(thing.group);
      return properties.choose(player(file), file.name);
    }
    setLast(thing.group);
    setRecent([thing.key, ...recent().filter((other) => other !== thing.key)].slice(0, 12));
    localStorage.setItem(recentKinds, JSON.stringify(recent()));
    properties.choose(thing.kind, undefined, thing.box);
  };
  const tabs = () => [
    "favorites",
    ...(recent().some((key) => all().some((thing) => thing.key === key)) ? ["recent"] : []),
    ...groups.filter((name) => all().some((thing) => thing.group === name)),
  ];
  let list!: HTMLDivElement;
  onMount(() => {
    const mine = list.querySelector(".now")?.getBoundingClientRect();
    if (mine) list.scrollTop = mine.top - list.getBoundingClientRect().top - (list.clientHeight - mine.height) / 2;
  });
  const Things = (properties: { of: Thing[] }) => (
    <For each={properties.of}>
      {(thing) => (
        <Row
          picture={
            thing.pack ? (
              <Photo kind={player(thing.pack.files[0])} {...pictured(thing.pack)} />
            ) : (
              <Gear kind={thing.kind} look={thing.key} />
            )
          }
          title={thing.title}
          lines={[thing.about]}
          current={thing.key === present}
          end={thing.key === present && <Icon name="sound" />}
          open={() => pick(thing)}
        >
          <Star of={thing.key} title={thing.title} />
        </Row>
      )}
    </For>
  );
  return (
    <Sheet title={replace ? "Replace" : "Add"} close={properties.close} full>
      <div class="picker">
        <Search
          title={`Search ${all().length} sounds`}
          value={words()}
          input={(text) => {
            setWords(text);
            list.scrollTop = 0;
          }}
        />
        <Power />
        <div class="shelves">
          <div class="groups">
            <For each={tabs()}>
              {(name) => (
                <button
                  type="button"
                  aria-pressed={name === chosen()}
                  onClick={() => {
                    setChosen(name);
                    list.scrollTop = 0;
                  }}
                >
                  {name}
                </button>
              )}
            </For>
          </div>
          <div class="kinds">
            <div class="long" ref={list}>
              <Show when={!text() && parts[chosen()]} fallback={<Things of={shown().own} />}>
                {(all) => (
                  <For each={["Your tones", ...all().map(([title]) => title)]}>
                    {(title) => (
                      <Show when={shown().own.filter((thing) => part(thing) === title).length}>
                        <h3>{title}</h3>
                        <Things of={shown().own.filter((thing) => part(thing) === title)} />
                      </Show>
                    )}
                  </For>
                )}
              </Show>
              <Show when={shown().others.length}>
                <h3>{shown().own.length ? "In other groups" : `Not in ${chosen()}, but in others`}</h3>
                <Things of={shown().others} />
              </Show>
              <Show when={!shown().own.length && !shown().others.length}>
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
            </div>
            <Show when={text() || captured[chosen()]}>
              <Row
                picture={
                  <span class="photo">
                    <Icon name="tones" />
                  </span>
                }
                title={`${text() ? `“${words().trim()}”` : "More"} ${captured[chosen()]?.title ?? ""}`}
                lines={["On TONE3000"]}
                end={<Icon name="next" />}
                open={() => properties.explore(captured[chosen()]?.gears ?? [], words().trim())}
              />
            </Show>
          </div>
        </div>
      </div>
      <Show when={opened()} keyed>
        {(pack) => (
          <Files
            pack={pack}
            playing={replace?.file}
            close={() => setOpened()}
            choose={(file) => {
              setLast(pack.group);
              properties.choose(player(file), file.name);
            }}
          />
        )}
      </Show>
    </Sheet>
  );
}
