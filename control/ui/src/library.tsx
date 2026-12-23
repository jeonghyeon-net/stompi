import { createEffect, createSignal, For, Show } from "solid-js";
import { favorites, Star } from "./favorites";
import { chosen } from "./filters";
import type { File } from "./gen/rig_pb";
import { sideways, tab } from "./layers";
import { pictured } from "./look";
import { captured } from "./names";
import { Order } from "./order";
import { amount, Files, list, manage, things, type } from "./pack";
import { type Pack, packs, player } from "./packs";
import { Away, ask, Chip, Chosen, Missing, Photo, Row, Search } from "./parts";
import { change, filter } from "./search";
import { library } from "./state";
import { formatOf, formats, play, waiting } from "./store";

const folders: Record<string, string> = { "": "All", models: "Models", impulses: "Impulse responses" };
const sorts = { "": "By name", newest: "Newest", used: "Most used", largest: "Largest" };
const total = (pack: Pack, of: (file: File) => number) => pack.files.reduce((sum, file) => sum + of(file), 0);
const ranks: Record<string, (pack: Pack) => number> = {
  newest: ({ files }) => Math.max(...files.map((file) => file.source?.time ?? 0)),
  used: ({ files }) => new Set(files.flatMap((file) => file.presets)).size,
  largest: (pack) => total(pack, (file) => file.size),
};

/** Whether a tone is of the gear that is looked for. A file of one's own only has a group. */
const wanted = ({ source, group }: Pack) =>
  !filter().gears.length ||
  filter().gears.some((gear) => (source ? source.gear === gear : captured[group]?.gears.includes(gear)));

/** What the pedal knows of its files. The rest is known only on TONE3000. */
const known = ["gears", "format", "architecture", "sizes"];
/** Whether a file is of the kind that is looked for. */
const fits = (file: File) => {
  const { format, architecture, sizes } = filter();
  return (
    (!format || formatOf(file) === format) &&
    (!architecture || file.source?.architecture === architecture) &&
    (!sizes.length || sizes.includes(file.source?.size ?? ""))
  );
};

/** The tones on the pedal: what is looked for is the same as on TONE3000. */
export function Saved() {
  const [part, setPart] = createSignal("");
  const [sort, setSort] = createSignal("");
  const [starred, setStarred] = createSignal(false);
  /** The format that is looked for tells it too. */
  const folder = () => (filter().format ? (formats[filter().format].folder ?? "") : part());
  const [opened, setOpened] = createSignal<string>();
  const shown = () => {
    const text = filter().query.toLowerCase().trim();
    if (!library()) return [];
    const rank = ranks[sort()] ?? (() => 0);
    const found = packs().filter(
      (pack) =>
        (!starred() || favorites().includes(pack.key)) &&
        (!folder() || pack.folder === folder()) &&
        wanted(pack) &&
        pack.files.some(fits) &&
        (`${pack.title} ${pack.source?.creator}`.toLowerCase().includes(text) ||
          pack.files.some((file) => file.name.toLowerCase().includes(text))),
    );
    return found.sort((one, other) => rank(other) - rank(one));
  };
  /** Its sheet waits for the pedal too, and closes only with the tone. */
  const pack = () => packs().find((pack) => pack.key === opened());
  createEffect(() => opened() && !pack() && setOpened());
  const files = () => shown().flatMap((pack) => pack.files);
  const elsewhere = () => chosen().flatMap(({ by, title }) => (known.includes(by) ? [] : [`“${title}”`]));
  const pick = (file: File) => {
    setOpened();
    play(file);
  };
  const choose = (pack: Pack) => {
    if (waiting() && pack.files.length === 1) pick(pack.files[0]);
    else setOpened(pack.key);
  };
  return (
    <>
      <Search title="Search the pedal" value={filter().query} input={(query) => change({ query })} />
      <div class="chips scrolling" ref={sideways}>
        <For each={Object.entries(folders)}>
          {([name, title]) => (
            <Chip
              on={folder() === name}
              choose={() => {
                setPart(name);
                change({ format: name === folder() ? filter().format : "" });
              }}
            >
              {title}
            </Chip>
          )}
        </For>
        <Chip on={starred()} choose={() => setStarred(!starred())}>
          Favorites
        </Chip>
      </div>
      <Chosen of={chosen().filter(({ by }) => known.includes(by) && !(by === "format" && folder() === "impulses"))} />
      <Show when={elsewhere().length}>
        <p class="dim">
          {list(elsewhere())} {elsewhere().length > 1 ? "narrow" : "narrows"} only what you see under Explore.
        </p>
      </Show>
      <Show when={packs().length > 1}>
        <div class="sorted">
          <Order of={sorts} now={sort()} set={setSort} />
        </div>
      </Show>
      <div class="long rows">
        <For
          each={shown()}
          fallback={
            <Show when={library()} fallback={<Away />}>
              <Show
                when={packs().length}
                fallback={
                  <Missing
                    icon="download"
                    title="Nothing here yet"
                    text="Tones that you save under Explore stay on the pedal, and show up here."
                  />
                }
              >
                <Missing
                  icon="search"
                  title="Nothing here is like that"
                  text="Try other words, or look under Explore."
                />
              </Show>
            </Show>
          }
        >
          {(pack) => (
            <Row
              menu={waiting() ? undefined : (at) => ask(pack.title, manage(pack), undefined, { at })}
              picture={<Photo kind={player(pack.files[0])} {...pictured(pack)} />}
              title={pack.title}
              lines={[
                `${pack.source?.creator || "Your own file"} · ${pack.files.length > 1 ? things(pack) : type(pack.files[0])}`,
              ]}
              open={() => choose(pack)}
            >
              <Star of={pack.key} title={pack.title} />
            </Row>
          )}
        </For>
      </div>
      <Show when={files().length}>
        <p class="dim center credit">
          {files().length === 1 ? "1 file" : `${files().length} files`},{" "}
          {amount(files().reduce((sum, file) => sum + file.size, 0))} on the pedal’s card
          <Show when={library()?.total}>, {amount(Number(library()?.free))} free</Show>
        </p>
      </Show>
      <Show when={tab() === "tones" && pack()}>
        {(pack) => <Files pack={pack()} close={() => setOpened()} choose={waiting() ? pick : undefined} />}
      </Show>
    </>
  );
}
