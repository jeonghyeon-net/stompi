import { createMemo, createSignal, For, Show } from "solid-js";
import { Mini } from "./gear";
import type { File, Kind } from "./gen/rig_pb";
import { Icon, Picture, Sheet } from "./parts";
import { catalog, group, groups, kind, library } from "./state";

const [recent, setRecent] = createSignal<string[]>(JSON.parse(localStorage.getItem("recent kinds") ?? "[]"));
const [last, setLast] = createSignal("drive");

// the gear that stands for each group
const faces: Record<string, string> = {
  dynamics: "compressor",
  drive: "overdrive",
  amp: "tweed",
  cabinet: "speaker",
  eq: "eq",
  filter: "autowah",
  modulation: "chorus",
  pitch: "octaver",
  delay: "analog",
  reverb: "spring",
  utility: "looper",
};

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
  const cards = createMemo(() => {
    const text = words().toLowerCase().trim();
    const place = (k: Kind) => (recent().includes(k.name) ? recent().indexOf(k.name) : 99);
    const kinds = text
      ? all().filter((k) => `${k.title} ${k.group} ${k.about}`.toLowerCase().includes(text))
      : all()
          .filter((k) => (chosen() === "recent" ? recent().includes(k.name) : group(k.group) === chosen()))
          .sort((a, b) => place(a) - place(b));
    return kinds.flatMap((k): { k: Kind; f?: File }[] => [
      { k },
      ...(k.files ? (library()?.files ?? []) : [])
        .filter((f) => f.folder === k.files && (!text || f.name.toLowerCase().includes(text)))
        .map((f) => ({ k, f })),
    ]);
  });
  const pick = (k: Kind, file = "") => {
    setLast(group(k.group));
    setRecent([k.name, ...recent().filter((n) => n !== k.name)].slice(0, 8));
    localStorage.setItem("recent kinds", JSON.stringify(recent()));
    props.choose(k, file);
  };
  const tabs = () => [
    ...(recent().some(kind) ? ["recent"] : []),
    ...groups.filter((name) => all().some((k) => group(k.group) === name)),
  ];
  let list!: HTMLDivElement;
  return (
    <Sheet title={props.title} close={props.close} full>
      <div class="gear-picker">
        <label class="find">
          <Icon name="search" />
          <input
            type="search"
            placeholder={`Search ${all().length} pedals and amps`}
            onInput={(e) => {
              setWords(e.currentTarget.value);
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
                ref={(el) => name === chosen() && setTimeout(() => el.scrollIntoView({ inline: "center" }))}
                onClick={(e) => {
                  setWords("");
                  setChosen(name);
                  list.scrollTop = 0;
                  e.currentTarget.scrollIntoView({ inline: "center", block: "nearest", behavior: "smooth" });
                }}
              >
                <Show when={kind(name === "recent" ? recent()[0] : faces[name])} keyed>
                  {(k) => <Mini kind={k} width={46} height={40} />}
                </Show>
                {name}
              </button>
            )}
          </For>
        </div>
        <div class="cards" ref={list}>
          <For each={cards()} fallback={<p class="none">Nothing has that name.</p>}>
            {({ k, f }) => (
              <button type="button" class="card" onClick={() => pick(k, f?.name)}>
                <Show when={f} fallback={<Mini kind={k} width={150} height={118} />}>
                  <Picture class="photo" of={f?.source?.image} icon={k.group} />
                </Show>
                <b>{f ? f.source?.title || f.name.replace(/\.(nam|wav)$/i, "") : k.title}</b>
                <small>{f ? f.source?.creator || "On the pedal" : k.about}</small>
              </button>
            )}
          </For>
        </div>
      </div>
    </Sheet>
  );
}
