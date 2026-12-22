import { For, type JSX } from "solid-js";
import parts from "./parts.json";

type Layer = {
  file: string;
  turn: string;
  frames?: number;
  columns?: number;
  step?: number;
  start?: number;
  tint?: number;
};
export type Part = { w: number; h: number; d?: number; ref?: number; layers: Record<string, Layer> };

export const part = (name: string) => (parts as unknown as Record<string, Part | undefined>)[name];

const caps: Record<string, string> = {
  red: "#a81d1a",
  amber: "#d98a1c",
  green: "#2f7d46",
  blue: "#2a5fa8",
  white: "#d9d4c6",
  purple: "#6a3f9c",
};
const lights = ["red", "amber", "green", "blue", "white", "purple"];
export const glow: Record<string, string> = {
  red: "#ff3b30",
  amber: "#ffb020",
  green: "#46f06a",
  blue: "#3a9dff",
  white: "#fff4e0",
  purple: "#c04dff",
};

/** A rendered part, its middle at the middle of the element around it. */
export function Picture(props: {
  of: string;
  scale?: number;
  angle?: number;
  frame?: number;
  layers?: string[];
  tint?: string;
}) {
  const p = () => part(props.of) as Part;
  const layers = () => props.layers ?? Object.keys(p().layers);
  const picture = (l: Layer): JSX.CSSProperties => {
    const frames = l.frames ?? 1;
    const columns = l.columns ?? 1;
    const angle = props.angle ?? 0;
    const steps = l.turn === "frames" && l.step ? Math.round((angle - (l.start ?? 0)) / l.step) : 0;
    const frame = l.turn === "frames" ? ((steps % frames) + frames) % frames : (props.frame ?? 0) % frames;
    const rest = l.turn === "free" ? angle : l.turn === "frames" ? angle - (l.start ?? 0) - steps * (l.step ?? 0) : 0;
    const rows = Math.ceil(frames / columns);
    const share = (i: number, n: number) => (n > 1 ? `${(100 * i) / (n - 1)}%` : "0");
    return {
      "background-image": `url(parts/${l.file})`,
      "background-size": `${columns * 100}% ${rows * 100}%`,
      "background-position": `${share(frame % columns, columns)} ${share(Math.floor(frame / columns), rows)}`,
      transform: rest ? `rotate(${rest.toFixed(2)}deg)` : undefined,
    };
  };
  const size = (n: number) => `${n * (props.scale ?? 1)}px`;
  return (
    <span class="part" style={{ width: size(p().w), height: size(p().h) }}>
      <For each={layers()}>
        {(name) => {
          const layer = () => p().layers[name];
          return (
            <>
              {layer().tint && (
                <i
                  class="tint"
                  style={{
                    width: size(layer().tint ?? 0),
                    height: size(layer().tint ?? 0),
                    background: caps[props.tint ?? "red"],
                  }}
                />
              )}
              <i class="layer" style={picture(layer())} />
            </>
          );
        }}
      </For>
    </span>
  );
}

/** A lamp and its glow. */
export function Lamp(props: { colour: string; on: boolean; jewel: boolean }) {
  const frame = () => Math.max(0, lights.indexOf(props.colour));
  return (
    <span class="lamp" classList={{ lit: props.on }} style={{ "--glow": glow[props.colour] ?? glow.red }}>
      <Picture of={props.jewel ? "jewel" : "led"} layers={["off"]} frame={frame()} />
      <Picture of={props.jewel ? "jewel" : "led"} layers={["on"]} frame={frame()} />
    </span>
  );
}
