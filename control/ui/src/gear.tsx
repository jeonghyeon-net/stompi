import { createSignal, For, Show } from "solid-js";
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

const absent = new Set<string>();

/** The picture of a kind, or a box in its color without one. It fits into the element around it. */
export function Gear(properties: { kind: string; on?: boolean }) {
  const [broken, setBroken] = createSignal(absent.has(properties.kind));
  return (
    <span class="gear" classList={{ off: properties.on === false }}>
      <Show when={!broken()} fallback={<i style={{ background: body(properties.kind) }} />}>
        <img
          src={`gear/${properties.kind}.webp`}
          alt=""
          decoding="async"
          draggable={false}
          onError={() => {
            absent.add(properties.kind);
            setBroken(true);
          }}
        />
      </Show>
    </span>
  );
}

/** The gear of a chain in a row, which glows with the signal of the one that plays. */
export const Strip = (properties: { kinds: string[]; lit?: boolean }) => (
  <div class="strip" classList={{ lit: properties.lit }} style={{ "--count": properties.kinds.length }}>
    <For each={properties.kinds}>{(kind) => <Gear kind={kind} />}</For>
  </div>
);
