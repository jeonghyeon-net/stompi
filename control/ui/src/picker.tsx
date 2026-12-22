import { createMemo, createSignal, For, Show } from "solid-js";
import { Mini } from "./gear";
import type { File, Kind } from "./gen/rig_pb";
import { emblems, groupTitles } from "./names";
import { Icon, Picture, Sheet } from "./parts";
import { catalog, group, groups, kind, library } from "./state";

const recentKinds = "recent kinds";
const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem(recentKinds) ?? "[]"));
const [last, setLast] = createSignal("drive");

/** Chooses a kind of block, or a file on the pedal that a kind plays. */
export function Picker(props: {
  title: string;
  start?: string;
  close: () => void;
  choose: (kind: Kind, file: string) => void;
}) {
  const [words, setWords] = createSignal("");
  const [chosen, setChosen] = createSignal(props.start ?? last());
  const all = () => catalog()?.kinds ?? [];
  const matching = () => {
    const text = words().toLowerCase().trim();
    if (text) return all().filter((kind) => `${kind.title} ${kind.group} ${kind.about}`.toLowerCase().includes(text));
    if (chosen() === "recent") return recent().flatMap((name) => kind(name) ?? []);
    return all().filter((kind) => group(kind.group) === chosen());
  };
  const cards = createMemo(() =>
    matching().flatMap((kind): { kind: Kind; file?: File }[] => [
      { kind },
      ...(library()?.files ?? [])
        .filter((file) => kind.files && file.folder === kind.files)
        .map((file) => ({ kind, file })),
    ]),
  );
  const pick = (kind: Kind, file = "") => {
    setLast(group(kind.group));
    setRecent([kind.name, ...recent().filter((name) => name !== kind.name)].slice(0, 8));
    localStorage.setItem(recentKinds, JSON.stringify(recent()));
    props.choose(kind, file);
  };
  const tabs = () => [
    ...(recent().some(kind) ? ["recent"] : []),
    ...groups.filter((name) => all().some((kind) => group(kind.group) === name)),
  ];
  let list!: HTMLDivElement;
  const center = (tab: HTMLElement, behavior: ScrollBehavior) => {
    const row = tab.parentElement as HTMLElement;
    row.scrollTo({ left: tab.offsetLeft - row.offsetLeft + (tab.offsetWidth - row.clientWidth) / 2, behavior });
  };
  return (
    <Sheet title={props.title} close={props.close} full>
      <div class="gear-picker">
        <label class="find">
          <Icon name="search" />
          <input
            type="search"
            placeholder={`Search ${all().length} pedals and amps`}
            value={words()}
            onInput={(event) => {
              setWords(event.currentTarget.value);
              list.scrollTop = 0;
            }}
          />
        </label>
        <div class="groups">
          <For each={tabs()}>
            {(name) => (
              <button
                type="button"
                aria-pressed={!words() && name === chosen()}
                ref={(element) => name === chosen() && setTimeout(() => center(element, "instant"))}
                onClick={(event) => {
                  setWords("");
                  setChosen(name);
                  list.scrollTop = 0;
                  center(event.currentTarget, "smooth");
                }}
              >
                <Show when={kind(name === "recent" ? recent()[0] : emblems[name])} keyed>
                  {(kind) => <Mini kind={kind} width={46} height={40} />}
                </Show>
                {groupTitles[name] ?? name}
              </button>
            )}
          </For>
        </div>
        <div class="cards" ref={list}>
          <For each={cards()} fallback={<p class="none">Nothing has that name.</p>}>
            {({ kind, file }) => (
              <button type="button" class="card" onClick={() => pick(kind, file?.name)}>
                <Show when={file} fallback={<Mini kind={kind} width={150} height={118} />}>
                  <Picture class="photo" of={file?.source?.image} icon={kind.group} />
                </Show>
                <b>{file ? file.source?.title || file.name.replace(/\.(nam|wav)$/i, "") : kind.title}</b>
                <small>{file ? file.source?.creator || "On the pedal" : kind.about}</small>
              </button>
            )}
          </For>
        </div>
      </div>
    </Sheet>
  );
}
