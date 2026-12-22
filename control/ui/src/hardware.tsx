import { createSignal, For, type JSX, Show } from "solid-js";
import moving from "./moving-parts.json";
import list from "./parts.json";

type Layer = {
  file: string;
  turn: string;
  frames?: number;
  columns?: number;
  step?: number;
  start?: number;
  tint?: number;
};
type Part = { width: number; height: number; diameter?: number; reference?: number; layers: Record<string, Layer> };

const parts = list.parts as unknown as Record<string, Part | undefined>;
export const hasPart = (name: string) => !!parts[name];

const caps = list.about.capColor as Record<string, string>;
const lights = parts.led as unknown as { colors: string[] };
const glow: Record<string, string> = {
  red: "#ff3b30",
  amber: "#ffb020",
  green: "#46f06a",
  blue: "#3a9dff",
  white: "#fff4e0",
  purple: "#c04dff",
};

/** A rendered part, its middle at the middle of the element around it. */
export function Picture(properties: {
  of: string;
  /** That of the control; without it the part has its own. */
  size?: number;
  scale?: number;
  angle?: number;
  frame?: number;
  layers?: string[];
  tint?: string;
}) {
  const part = () => parts[properties.of] as Part;
  const scale = () =>
    (properties.scale ?? 1) * (properties.size ? properties.size / (part().reference ?? properties.size) : 1);
  const size = (points: number) => `${points * scale()}px`;
  const picture = (layer: Layer): JSX.CSSProperties => {
    const { frames = 1, columns = 1, start = 0, step = 0, turn } = layer;
    const angle = properties.angle ?? 0;
    const steps = step ? Math.round((angle - start) / step) : 0;
    const frame = step ? ((steps % frames) + frames) % frames : Math.min(frames - 1, properties.frame ?? 0);
    const rest = turn === "free" ? angle : turn === "frames" ? angle - start - steps * step : 0;
    const share = (index: number, count: number) => (count > 1 ? `${(100 * index) / (count - 1)}%` : "0");
    const rows = Math.ceil(frames / columns);
    return {
      "background-image": `url(parts/${layer.file})`,
      "background-size": `${columns * 100}% ${rows * 100}%`,
      "background-position": `${share(frame % columns, columns)} ${share(Math.floor(frame / columns), rows)}`,
      transform: rest ? `rotate(${rest.toFixed(2)}deg)` : undefined,
    };
  };
  return (
    <span class="rendering" style={{ width: size(part().width), height: size(part().height) }}>
      <For each={properties.layers ?? Object.keys(part().layers)}>
        {(name) => (
          <>
            <Show when={part().layers[name].tint}>
              {(tint) => (
                <i
                  class="tint"
                  style={{ width: size(tint()), height: size(tint()), background: caps[properties.tint ?? "red"] }}
                />
              )}
            </Show>
            <i style={picture(part().layers[name])} />
          </>
        )}
      </For>
    </span>
  );
}

/** A lamp and its glow. */
export function Lamp(properties: { color: string; on: boolean; jewel: boolean }) {
  const frame = () => Math.max(0, lights.colors.indexOf(properties.color));
  const kind = () => (properties.jewel ? "jewel" : "led");
  return (
    <span
      class="lamp"
      classList={{ lit: properties.on }}
      style={{ "--glow": glow[properties.color] ?? glow.red, "--across": `${parts[kind()]?.diameter ?? 18}px` }}
    >
      <Picture of={kind()} layers={["off"]} frame={frame()} />
      <Picture of={kind()} layers={["on"]} frame={frame()} />
    </span>
  );
}

/** A level meter. The pedal does not tell a block's level, so the needle rests. */
export const Meter = (properties: { width: number }) => (
  <span class="level-meter">
    <Picture of="meter" scale={properties.width / (parts.meter?.width ?? 236)} />
  </span>
);

const [absent, setAbsent] = createSignal<ReadonlySet<string>>(new Set());
export const isAbsent = (file: string) => absent().has(file);

/** A picture that was rendered, or something else until it is there. */
export const Rendered = (properties: {
  file: string;
  class?: string;
  style?: JSX.CSSProperties;
  fallback?: JSX.Element;
}) => (
  <Show when={!isAbsent(properties.file)} fallback={properties.fallback}>
    <img
      class={properties.class}
      style={properties.style}
      src={`${properties.file}.webp`}
      alt=""
      draggable={false}
      decoding="async"
      onError={() => setAbsent(new Set([...absent(), properties.file]))}
    />
  </Show>
);

type Moving = { width: number; height: number; frames?: number; columns?: number; pivot?: number[] };
const movingParts = moving.parts as Record<string, Moving | undefined>;
export const reels = moving.about.reels as unknown as Record<string, { sprite: string; at: number[][] } | undefined>;

/** A part that moves, its pivot at the corner of the element around it. Only the place of its frames changes. */
export function Sprite(properties: { of: string; frame?: number; class?: string; fallback?: JSX.Element }) {
  const file = () => `parts/${properties.of}`;
  return (
    <Show when={!isAbsent(file()) && movingParts[properties.of]} fallback={properties.fallback}>
      {(part) => {
        const [x, y] = part().pivot ?? [part().width / 2, part().height / 2];
        const { frames = 1, columns = 1 } = part();
        const rows = Math.ceil(frames / columns);
        const across = () => ((properties.frame ?? 0) % columns) / columns;
        const down = () => Math.floor((properties.frame ?? 0) / columns) / rows;
        return (
          <span
            class={`sprite ${properties.class ?? ""}`}
            style={{ left: `${-x}px`, top: `${-y}px`, width: `${part().width}px`, height: `${part().height}px` }}
          >
            <Rendered
              file={file()}
              style={{
                width: `${columns * 100}%`,
                transform: `translate(${-100 * across()}%, ${-100 * down()}%)`,
              }}
            />
          </span>
        );
      }}
    </Show>
  );
}
