import { createSignal, For, Show } from "solid-js";
import { Star } from "./favorites";
import { gears } from "./filters";
import { Icon } from "./icons";
import { pictured } from "./look";
import { captured } from "./names";
import { amount, Files, things, type, used } from "./pack";
import { type Pack, packs, player } from "./packs";
import { Away, Chip, Missing, Photo, Row, Search } from "./parts";
import { change, filter } from "./search";
import { library } from "./state";
import { play, waiting } from "./store";

const folders: Record<string, string> = { "": "All", models: "Models", impulses: "Impulse responses" };

/** Whether a tone is of the gear that is looked for. A file of one's own only has a group. */
const wanted = ({ source, group }: Pack) =>
  !filter().gears.length ||
  filter().gears.some((gear) => (source ? source.gear === gear : captured[group]?.gears.includes(gear)));

/** The tones on the pedal: what is looked for is the same as on TONE3000. */
export function Saved() {
  const [folder, setFolder] = createSignal("");
  const [opened, setOpened] = createSignal<string>();
  const shown = () => {
    const text = filter().query.toLowerCase().trim();
    return packs().filter(
      (pack) =>
        (!folder() || pack.folder === folder()) &&
        wanted(pack) &&
        (`${pack.title} ${pack.source?.creator}`.toLowerCase().includes(text) ||
          pack.files.some((file) => file.name.toLowerCase().includes(text))),
    );
  };
  const files = () => shown().flatMap((pack) => pack.files);
  const size = (of: { size: number }[]) => amount(of.reduce((sum, file) => sum + file.size, 0));
  const choose = (pack: Pack) => {
    if (waiting() && pack.files.length === 1) play(pack.files[0]);
    else setOpened(pack.key);
  };
  return (
    <>
      <Search title="Search the pedal" value={filter().query} input={(query) => change({ query })} />
      <div class="chips scrolling">
        <For each={Object.entries(folders)}>
          {([name, title]) => (
            <Chip on={folder() === name} choose={() => setFolder(name)}>
              {title}
            </Chip>
          )}
        </For>
      </div>
      <div class="chips chosen">
        <For each={filter().gears}>
          {(gear) => (
            <Chip
              label={`Without ${gears[gear]}`}
              choose={() => change({ gears: filter().gears.filter((other) => other !== gear) })}
            >
              {gears[gear]} <Icon name="close" />
            </Chip>
          )}
        </For>
      </div>
      <div class="long">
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
              picture={<Photo kind={player(pack.files[0])} {...pictured(pack)} />}
              title={pack.title}
              lines={[
                [pack.source?.creator, gears[pack.source?.gear ?? ""]].filter(Boolean).join(" · ") || "Your own file",
                [
                  pack.files.length > 1 ? things(pack) : type(pack.files[0]),
                  size(pack.files),
                  used(pack.files.flatMap((file) => file.presets)),
                ]
                  .filter(Boolean)
                  .join(" · "),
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
          {files().length === 1 ? "1 file" : `${files().length} files`}, {size(files())} on the pedal’s card
          <Show when={library()?.total}>, {amount(Number(library()?.free))} free</Show>
        </p>
      </Show>
      <Show when={packs().find((pack) => pack.key === opened())} keyed>
        {(pack) => <Files pack={pack} close={() => setOpened()} choose={waiting() ? play : undefined} />}
      </Show>
    </>
  );
}
