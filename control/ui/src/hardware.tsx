import { For, type JSX, Show } from "solid-js";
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
type Part = { w: number; h: number; d?: number; ref?: number; layers: Record<string, Layer> };

const parts = list.parts as unknown as Record<string, Part | undefined>;
export const hasPart = (name: string) => !!parts[name];

const caps = list.about.capColour as Record<string, string>;
const lights = parts.led as unknown as { colours: string[] };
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
    (properties.scale ?? 1) * (properties.size ? properties.size / (part().ref ?? properties.size) : 1);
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
    <span class="rendering" style={{ width: size(part().w), height: size(part().h) }}>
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
  const frame = () => Math.max(0, lights.colours.indexOf(properties.color));
  const kind = () => (properties.jewel ? "jewel" : "led");
  return (
    <span
      class="lamp"
      classList={{ lit: properties.on }}
      style={{ "--glow": glow[properties.color] ?? glow.red, "--across": `${parts[kind()]?.d ?? 18}px` }}
    >
      <Picture of={kind()} layers={["off"]} frame={frame()} />
      <Picture of={kind()} layers={["on"]} frame={frame()} />
    </span>
  );
}

/** A level meter. The pedal does not tell a block's level, so the needle rests. */
export const Meter = (properties: { width: number }) => (
  <span class="level-meter">
    <Picture of="meter" scale={properties.width / (parts.meter?.w ?? 236)} />
  </span>
);
