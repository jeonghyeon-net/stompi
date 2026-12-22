import { For, Show } from "solid-js";
import { createStore } from "solid-js/store";
import colors from "./colors.json";
import "./gear.css";

const body = (kind: string) => (colors as Record<string, string | undefined>)[kind] ?? "#5d6670";

/** The color of a piece of gear, as bright as a light on it. */
export function light(kind: string) {
  const parts = [1, 3, 5].map((start) => Number.parseInt(body(kind).slice(start, start + 2), 16));
  const [most, least] = [Math.max(...parts), Math.min(...parts)];
  if (most - least < 24) return "#aeb9c6"; // gray says nothing
  const [low, high] = [134, 236];
  return `rgb(${parts.map((part) => Math.round(low + ((part - least) / (most - least)) * (high - low))).join(" ")})`;
}

const [pictures, setPictures] = createStore<Record<string, boolean | undefined>>({});
const asked = new Map<string, HTMLImageElement>(); // which keeps them in memory

/** Whether a picture can be shown: not known while it loads. So nobody ever sees the box of a broken one. */
export function there(source: string) {
  if (!asked.has(source)) {
    const image = new Image();
    asked.set(source, image);
    image.onload = () => setPictures(source, true);
    image.onerror = () => setPictures(source, false);
    image.src = source;
  }
  return pictures[source];
}
addEventListener("online", () => {
  for (const source of asked.keys())
    if (pictures[source] === false) {
      asked.delete(source);
      setPictures(source, undefined);
    }
});

/** The picture of a kind, or a box in its color without one. It fits into the element around it. */
export function Gear(properties: { kind: string; on?: boolean; photo?: string }) {
  const source = () => {
    if (properties.photo && there(properties.photo)) return properties.photo;
    const own = `gear/${properties.kind}.webp`;
    // a cabinet that nobody knows looks like any cabinet
    return there(own) === false ? own.replace(/-\d+\.webp$/, ".webp") : own;
  };
  return (
    <span class="gear" classList={{ off: properties.on === false, shot: source() === properties.photo }}>
      <Show when={there(source()) !== false} fallback={<i style={{ background: body(properties.kind) }} />}>
        <Show when={there(source())}>
          <img src={source()} alt="" draggable={false} />
        </Show>
      </Show>
    </span>
  );
}

/** The gear of a chain in a row, on a cable that glows for the one that plays. */
export const Strip = (properties: { gear: { kind: string; on?: boolean; photo?: string }[]; lit?: boolean }) => (
  <div class="strip" classList={{ lit: properties.lit, many: properties.gear.length > 12 }}>
    <For each={properties.gear}>{(face) => <Gear {...face} />}</For>
  </div>
);
