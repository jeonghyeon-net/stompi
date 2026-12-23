import { createResource, createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { Sheet } from "./layers";
import { Chip, Row, Search, Switch } from "./parts";
import { change, feed, filter, nothing, setFilter, toggle } from "./search";
import { formats } from "./store";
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
const one: Record<"format" | "architecture", [string, string][]> = {
  format: [["", "All"], ...Object.entries(formats).map(([name, now]): [string, string] => [name, now.title])],
  architecture: [
    ["", "All"],
    ["2", "A2, the newest"],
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

/** Only the search tells which models are calibrated. */
const searching = () => signedIn() && feed() === "search";

/** What narrows the search now, and how to take each away. */
export const chosen = () => {
  const now = filter();
  const all: { by: keyof Query; title: string; drop: Partial<Query> }[] = [
    ...(Object.keys(one) as One[])
      .filter((key) => now[key])
      .map((key) => ({ by: key, title: one[key].find(([name]) => name === now[key])?.[1] ?? "", drop: { [key]: "" } })),
    ...(["gears", "sizes", "makes", "tags"] as Many[]).flatMap((key) =>
      now[key].map((item) => ({
        by: key,
        title: titles[key]?.[item] ?? item,
        drop: { [key]: toggle(now[key], item) },
      })),
    ),
    ...(now.calibrated && searching()
      ? [{ by: "calibrated" as const, title: "Calibrated", drop: { calibrated: false } }]
      : []),
    ...(now.verified ? [{ by: "verified" as const, title: "Verified", drop: { verified: false } }] : []),
  ];
  return all.map((one) => ({ ...one, drop: () => change(one.drop) }));
};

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
        <Chip on={filter()[properties.key] === name} choose={() => change({ [properties.key]: name })}>
          {title}
        </Chip>
      )}
    </For>
  </Part>
);
const Many = (properties: { title: string; key: Many; of: [string, string][] }) => (
  <Part title={properties.title}>
    <For each={properties.of}>
      {([name, title]) => (
        <Chip
          on={filter()[properties.key].includes(name)}
          choose={() => change({ [properties.key]: toggle(filter()[properties.key], name) })}
        >
          {title}
        </Chip>
      )}
    </For>
  </Part>
);

export function Filters(properties: { close: () => void }) {
  const [typed, setTyped] = createSignal("");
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
    <Sheet title="Filters" close={properties.close} side>
      <Many title="Gear" key="gears" of={Object.entries(gears)} />
      <One title="Kind of file" key="format" />
      <One title="Generation of models" key="architecture" />
      <Many title="Size of A1 models" key="sizes" of={Object.entries(sizes)} />
      <div class="box">
        <Show when={searching()}>
          <Row title="Calibrated models only">
            <Switch on={filter().calibrated} title="Calibrated only" set={(calibrated) => change({ calibrated })} />
          </Row>
        </Show>
        <Row title="Verified creators only">
          <Switch on={filter().verified} title="Verified only" set={(verified) => change({ verified })} />
        </Row>
      </div>
      <Show when={signedIn()}>
        <Search
          title="Find makes and tags"
          value={typed()}
          input={(text) => {
            setTyped(text);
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
          onClick={() => setFilter({ ...nothing, query: filter().query, sort: filter().sort })}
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
