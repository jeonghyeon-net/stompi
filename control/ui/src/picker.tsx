import { createMemo, createSignal, For, type JSX, onCleanup, onMount, Show } from "solid-js";
import { box, boxes } from "./boxes";
import { favorites, Star } from "./favorites";
import { Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { byFinger, wide } from "./layers";
import { cased, pictured, plays } from "./look";
import { captured, speakerCabinet } from "./names";
import { about, Files } from "./pack";
import { type Pack, packs, player } from "./packs";
import { Missing, PedalSheet, Photo, Row, Search, Undo } from "./parts";
import { Power } from "./power";
import { place } from "./shelves";
import { catalog, group, groups, kind } from "./state";
import { limit } from "./turn";
import "./picker.css";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");
/** Keeps what was chosen for the next time. The list that is open stays as it is, also while it leaves. */
let used: string[] = [];
function remember() {
  const now = used;
  used = [];
  if (now.length) setTimeout(() => setRecent([...new Set([...now, ...recent()])].slice(0, 12)), 250);
}
const worst = 5;
/** How well a name fits what was typed: the less, the better. */
function rank(title: string, text: string) {
  const [name, words] = [title.toLowerCase(), title.toLowerCase().split(/[\s-]+/)];
  if (name === text || words.includes(text)) return 0;
  if (name.startsWith(text)) return 1;
  if (words.some((word) => word.startsWith(text)) || ` ${words.join(" ")}`.includes(` ${text}`)) return 2;
  if (initials(title).startsWith(text)) return 3;
  return name.includes(text) ? 4 : worst; // or only what is said about it
}
const initials = (title: string) => title.replace(/\B\w|\W/g, "").toLowerCase();

const yours = "Your tones";
/** What can be chosen: gear of the pedal, one of its cabinets, or a tone. */
type Thing = { key: string; title: string; about: string; group: string; part: string; names: string } & (
  | { kind: string; box?: number; pack?: undefined }
  | { pack: Pack }
);

/** Chooses gear or a tone on the pedal: groups at the left, what they have beside them. */
export function Picker(properties: {
  replace?: Block;
  show?: string; // the key of a tone, to begin with it in sight
  close: () => void;
  choose: (kind: string, file?: string, box?: number) => void;
  group?: string; // and what was typed, when it opens again
  words?: string;
  explore: (gears: string[], words: string, group: string) => void;
}) {
  const [words, setWords] = createSignal(properties.words ?? "");
  const { show } = properties;
  const keyboard = !byFinger(); // one on the screen would cover the list
  const start = plays(properties.replace)?.pack;
  const sought = packs().find(({ key }) => key === show);
  /** What is there now: another one after each that was tried. */
  const present = createMemo(() => {
    const { replace } = properties;
    return plays(replace)?.pack.key ?? (replace && cased(replace.kind, box(replace)));
  });
  const [chosen, setChosen] = createSignal(
    properties.group ?? (sought ?? start)?.group ?? kind(properties.replace?.kind ?? "")?.group ?? last(),
  );
  const [opened, setOpened] = createSignal<Pack>();
  // what plays a file is not there without one: the tones are
  const all = createMemo((): Thing[] => [
    ...packs().map((pack) => ({
      key: pack.key,
      title: pack.title,
      about: about(pack),
      group: pack.group,
      part: yours,
      names: [pack.group, pack.source?.creator, ...pack.files.map((file) => file.name)].join(" "),
      pack,
    })),
    ...(catalog()?.kinds ?? [])
      .filter((kind) => !kind.files)
      .sort((one, other) => place(one.name).rank - place(other.name).rank)
      .flatMap(({ name, title, about, group: of }): Thing[] => {
        const thing = (key: string, box?: number) => {
          const part = place(name, box).title;
          return { kind: name, group: group(of), part, names: `${of} ${part}`, key, box };
        };
        if (name !== speakerCabinet) return [{ ...thing(name), title, about }];
        return boxes().map(({ box, title, about }) => ({ ...thing(cased(name, box), box), title, about }));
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
    if (!text()) return own;
    const has = (thing: Thing) => {
      const said = `${thing.title} ${thing.about} ${thing.names}`.toLowerCase();
      return text()
        .split(/\s+/)
        .every((word) => said.includes(word));
    };
    // the best name first, whatever group it is in, and of those as good the shorter one
    return all()
      .map((thing) => ({ thing, rank: rank(thing.title, text()), mine: own.includes(thing) }))
      .filter(({ thing, rank }) => rank < worst || has(thing))
      .sort(
        (one, other) =>
          one.rank - other.rank ||
          (one.rank < worst ? one.thing.title.length - other.thing.title.length : +other.mine - +one.mine),
      )
      .map(({ thing }) => thing);
  });
  /** The parts of the group, if it has more than one. The first has what was captured of it. */
  const parts = createMemo(() => {
    const more = captured[chosen()] ? [yours] : [];
    const titles = [...new Set([...more, ...shown().map((thing) => thing.part)])];
    const listed = !text() && groups.includes(chosen());
    return listed && titles.length > 1
      ? titles.map((title) => ({ title, of: shown().filter((thing) => thing.part === title) }))
      : [];
  });
  const pick = (thing: Thing) => {
    // its models are in the editor, one tap away
    if (thing.key === present()) return properties.close();
    if (thing.pack) {
      const [file, more] = thing.pack.files;
      if (more) return setOpened(thing.pack);
      setLast(thing.group);
      return properties.choose(player(file), file.name);
    }
    setLast(thing.group);
    used = [thing.key, ...used];
    localStorage.setItem(recentKinds, JSON.stringify([...new Set([...used, ...recent()])].slice(0, 12)));
    properties.choose(thing.kind, undefined, thing.box);
  };
  const enter = () => {
    const [first] = shown();
    if (text() && first) pick(first);
  };
  /** The arrows go from the search to the list, and through it. */
  const walk = (event: KeyboardEvent & { currentTarget: HTMLElement }) => {
    const by = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (!by) return;
    event.preventDefault();
    const field = event.currentTarget.querySelector("input");
    const all = [field, ...list.querySelectorAll<HTMLElement>(".open")];
    const now = all.indexOf((event.target as Element).closest<HTMLElement>("input, .open"));
    all[limit(now + by, 0, all.length - 1)]?.focus();
  };
  const tabs = () => [
    "favorites",
    ...(recent().some((key) => all().some((thing) => thing.key === key)) ? ["recent"] : []),
    ...groups.filter((name) => all().some((thing) => thing.group === name)),
  ];
  let list!: HTMLDivElement;
  const far = new Map<Element, () => void>();
  let sight: IntersectionObserver | undefined;
  /** A picture that is not asked for before it comes near. */
  const Later = (properties: { children: JSX.Element }) => {
    const [near, setNear] = createSignal(false);
    let mark!: HTMLSpanElement;
    onMount(() => {
      sight ??= new IntersectionObserver(
        (entries) => {
          for (const { target, isIntersecting } of entries) if (isIntersecting) far.get(target)?.();
        },
        { root: list, rootMargin: "600px" },
      );
      far.set(mark, () => setNear(true));
      sight.observe(mark);
      onCleanup(() => {
        far.delete(mark);
        sight?.unobserve(mark);
      });
    });
    return (
      <Show when={near()} fallback={<span class="gear" ref={mark} />}>
        {properties.children}
      </Show>
    );
  };
  onCleanup(() => sight?.disconnect());
  onCleanup(remember);
  /** The one that plays or is looked for comes near the middle, and a whole row under the heading. */
  const settle = () => {
    const rows = [...list.querySelectorAll(".row")];
    const top = (row: Element) => row.getBoundingClientRect().top;
    const now = rows.findIndex((row) => row.matches(".now, .sought"));
    if (now < 0) return;
    const first = rows.findIndex((row) => top(rows[now]) - top(row) < list.clientHeight / 2 - 90);
    const heading = list.querySelector("h3")?.offsetHeight ?? 0;
    list.scrollTop += top(rows[first]) - list.getBoundingClientRect().top - heading;
  };
  onMount(() => {
    settle();
    // rows out of sight have their real height only once they are near
    requestAnimationFrame(() => requestAnimationFrame(settle));
  });
  const Things = (properties: { of: Thing[] }) => (
    <For each={properties.of}>
      {(thing) => (
        <Row
          picture={
            <Later>
              {thing.pack ? (
                <Photo kind={player(thing.pack.files[0])} {...pictured(thing.pack)} />
              ) : (
                <Gear kind={thing.kind} look={thing.key} />
              )}
            </Later>
          }
          title={thing.title}
          lines={[thing.about]}
          current={thing.key === present()}
          sought={thing.key === show}
          end={thing.key === present() && <Icon name="sound" />}
          open={() => pick(thing)}
        >
          <Star of={thing.key} title={thing.title} />
        </Row>
      )}
    </For>
  );
  /** The way to what TONE3000 has of the group, or of the words, which are looked for in every group. */
  const More = () => (
    <Row
      picture={
        <span class="gear more">
          <Icon name="tones" />
        </span>
      }
      title={text() ? `“${words().trim()}” on TONE3000` : `More ${captured[chosen()]?.title ?? ""}`}
      lines={[text() ? "All kinds of gear" : "On TONE3000"]}
      end={<Icon name="next" />}
      open={() => properties.explore(text() ? [] : (captured[chosen()]?.gears ?? []), words().trim(), chosen())}
    />
  );
  return (
    <PedalSheet
      title={properties.replace ? "Replace" : "Add"}
      close={properties.close}
      clear={properties.replace && ".tile[aria-current=true]"}
      end={properties.replace && wide() && <Undo />}
      full
    >
      {/* biome-ignore lint/a11y/noStaticElementInteractions: the field and the buttons in it are what is pressed */}
      <div class="picker" onKeyDown={walk}>
        <Search
          first={keyboard}
          enter={keyboard ? enter : undefined}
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
                  aria-pressed={!text() && name === chosen()}
                  onClick={() => {
                    setWords(""); // which looks in all of them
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
              <For each={parts()} fallback={<Things of={shown()} />}>
                {({ title, of }) => (
                  <section>
                    <h3>{title}</h3>
                    <Show when={title === yours}>
                      <More />
                    </Show>
                    <Things of={of} />
                  </section>
                )}
              </For>
              <Show when={!shown().length}>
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
              <Show when={text()}>
                <More />
              </Show>
            </div>
          </div>
        </div>
      </div>
      <Show when={opened()} keyed>
        {(pack) => (
          <Files
            pack={pack}
            playing={properties.replace?.file}
            clear={properties.replace && ".tile[aria-current=true]"}
            close={() => setOpened()}
            choose={(file) => {
              setLast(pack.group);
              properties.choose(player(file), file.name);
            }}
          />
        )}
      </Show>
    </PedalSheet>
  );
}
