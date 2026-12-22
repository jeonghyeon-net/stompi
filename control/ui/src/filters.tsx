import { createResource, createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { Search, Sheet, Switch } from "./parts";
import { change, filter, nothing, setFilter, toggle } from "./search";
import { formats, waiting } from "./store";
import { names, type Search as Query, signedIn } from "./tone3000";

export const gears: Record<string, string> = {
  amp: "Amp head",
  "amp-cab": "Amp + cabinet",
  pedal: "Pedal",
  outboard: "Outboard",
  cab: "Cabinet",
  space: "Space",
  experimental: "Experimental",
};
const one: Record<"sort" | "format" | "architecture", [string, string][]> = {
  sort: [
    ["", "Best match"],
    ["trending", "Trending"],
    ["downloads-all-time", "Most downloads"],
    ["newest", "Newest"],
    ["oldest", "Oldest"],
  ],
  format: [["", "All"], ...Object.entries(formats).map(([name, now]): [string, string] => [name, now.title])],
  architecture: [
    ["", "All"],
    ["2", "A2"],
    ["1", "A1"],
    ["custom", "Custom"],
  ],
};
const sizes: Record<string, string> = {
  standard: "Standard",
  lite: "Lite",
  feather: "Feather",
  nano: "Nano",
  custom: "Custom",
};

type One = keyof typeof one;
type Many = "gears" | "sizes" | "makes" | "tags";
const titles: Record<string, Record<string, string>> = { gears, sizes };

/** What narrows the search now, and how to take each away. */
export const chosen = (): { title: string; drop: Partial<Query> }[] => {
  const now = filter();
  return [
    ...(Object.keys(one) as One[])
      .filter((key) => now[key] && !(key === "format" && waiting()?.folder === "impulses"))
      .map((key) => ({ title: one[key].find(([name]) => name === now[key])?.[1] ?? "", drop: { [key]: "" } })),
    ...(["gears", "sizes", "makes", "tags"] as Many[]).flatMap((key) =>
      now[key].map((item) => ({ title: titles[key]?.[item] ?? item, drop: { [key]: toggle(now[key], item) } })),
    ),
    ...(now.calibrated ? [{ title: "Calibrated", drop: { calibrated: false } }] : []),
    ...(now.verified ? [{ title: "Verified", drop: { verified: false } }] : []),
  ];
};

const Choice = (properties: { title: string; pressed: boolean; choose: () => void }) => (
  <button type="button" class="chip" aria-pressed={properties.pressed} onClick={properties.choose}>
    {properties.title}
  </button>
);
const Part = (properties: { title: string; children: JSX.Element }) => (
  <section class="part">
    <h3>{properties.title}</h3>
    <div class="chips">{properties.children}</div>
  </section>
);
const One = (properties: { title: string; key: One }) => (
  <Part title={properties.title}>
    <For each={one[properties.key]}>
      {([name, title]) => (
        <Choice
          title={title}
          pressed={filter()[properties.key] === name}
          choose={() => change({ [properties.key]: name })}
        />
      )}
    </For>
  </Part>
);
const Many = (properties: { title: string; key: Many; of: [string, string][] }) => (
  <Part title={properties.title}>
    <For each={properties.of}>
      {([name, title]) => (
        <Choice
          title={title}
          pressed={filter()[properties.key].includes(name)}
          choose={() => change({ [properties.key]: toggle(filter()[properties.key], name) })}
        />
      )}
    </For>
  </Part>
);

export function Filters(properties: { close: () => void }) {
  const [words, setWords] = createSignal("");
  let timer = 0;
  onCleanup(() => clearTimeout(timer));
  const Named = (part: { title: string; key: "makes" | "tags" }) => {
    const [found] = createResource(
      () => signedIn() && ([part.key, words()] as const),
      ([what, query]) =>
        names(what, query)
          .then((page) => page.data.slice(0, 14).map((found) => found.name))
          .catch(() => []),
    );
    const all = () => [...new Set([...filter()[part.key], ...(found.latest ?? [])])];
    return (
      <Show when={all().length}>
        <Many title={part.title} key={part.key} of={all().map((name) => [name, name])} />
      </Show>
    );
  };
  return (
    <Sheet title="Filters" close={properties.close} full>
      <One title="Sort by" key="sort" />
      <Show when={waiting()?.folder !== "impulses"}>
        <One title="Kind of file" key="format" />
      </Show>
      <Many title="Gear" key="gears" of={Object.entries(gears)} />
      <One title="Neural Amp Modeler architecture" key="architecture" />
      <Many title="Size of A1 models" key="sizes" of={Object.entries(sizes)} />
      <div class="box">
        <div class="item">
          <span>Calibrated models only</span>
          <Switch on={filter().calibrated} title="Calibrated only" set={(calibrated) => change({ calibrated })} />
        </div>
        <div class="item">
          <span>Verified creators only</span>
          <Switch on={filter().verified} title="Verified only" set={(verified) => change({ verified })} />
        </div>
      </div>
      <Show when={signedIn()}>
        <Search
          title="Find makes and tags"
          input={(text) => {
            clearTimeout(timer);
            timer = setTimeout(() => setWords(text), 400);
          }}
        />
        <Named title="Makes" key="makes" />
        <Named title="Tags" key="tags" />
      </Show>
      <div class="foot">
        <button
          type="button"
          class="wide"
          disabled={!chosen().length}
          onClick={() => setFilter({ ...nothing, query: filter().query, creators: filter().creators })}
        >
          Clear
        </button>
        <button type="button" class="wide strong" onClick={properties.close}>
          Show tones
        </button>
      </div>
    </Sheet>
  );
}
