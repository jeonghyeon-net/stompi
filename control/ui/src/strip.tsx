import { createSignal, For, Show } from "solid-js";
import faces from "./faces.json";

type Face = {
  width: number;
  height: number;
  body: string;
  ink: string;
  controls: { x: number; y: number; size: number }[];
};
const plain: Face = { width: 306, height: 360, body: "#3a3f45", ink: "#f2f3f4", controls: [] };
const face = (kind: string) => (faces as unknown as Record<string, Face>)[kind] ?? plain;
const edge = 24; // of shadow, around the gear in its picture

/** The small picture of a kind, or its colors without one. */
function Gear(properties: { kind: string }) {
  const [broken, setBroken] = createSignal(false);
  const look = () => face(properties.kind);
  return (
    <span style={{ "aspect-ratio": `${look().width + 2 * edge} / ${look().height + 2 * edge}` }}>
      <Show
        when={!broken()}
        fallback={
          <svg viewBox={`${-edge} ${-edge} ${look().width + 2 * edge} ${look().height + 2 * edge}`} aria-hidden="true">
            <rect width={look().width} height={look().height} rx="26" fill={look().body} />
            <For each={look().controls}>
              {(control) => (
                <circle cx={control.x} cy={control.y} r={control.size / 2.4} fill={look().ink} opacity="0.75" />
              )}
            </For>
          </svg>
        }
      >
        <img
          src={`/gear/${properties.kind}-small.webp`}
          alt=""
          loading="lazy"
          decoding="async"
          draggable={false}
          onError={() => setBroken(true)}
        />
      </Show>
    </span>
  );
}

/** The gear of a chain on its cable, which glows with the signal of the one that plays. */
export const Strip = (properties: { kinds: string[]; lit?: boolean; size?: number }) => (
  <div
    class="strip"
    classList={{ lit: properties.lit }}
    style={{ "--size": `${Math.max(42, Math.min(properties.size ?? 68, 420 / properties.kinds.length))}px` }}
  >
    <For each={properties.kinds}>{(kind) => <Gear kind={kind} />}</For>
  </div>
);
