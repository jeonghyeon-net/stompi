import { createSignal, For, type JSX, Show } from "solid-js";
import faces from "./faces.json";
import type { Kind, Param } from "./gen/rig_pb";
import { hasPart, Lamp, Meter, Picture } from "./hardware";
import { parameters } from "./names";
import { group } from "./state";

export type Control = { param: string; type: string; x: number; y: number; size: number };
type Look = {
  title: string;
  shape: string;
  finish: string;
  body: string;
  panel: string | null;
  ink: string;
  knob: string;
  led: string;
  controls: Control[];
  area: number[];
  name: number[];
  lamp: number[];
  switch: number[];
  screen?: number[];
  meter?: number[];
  window?: number[];
  grille?: number[];
  treadle?: { param: string; x: number; y: number; w: number; h: number };
  loop?: { param: string; x: number; y: number; r: number };
};
/** How a piece of gear looks and where everything is, in points from its top left corner. */
export type Face = Look & { kind: string; width: number; height: number; plain?: boolean };
type Drawing = Look & { w: number; h: number; microphone?: Record<string, string> };

const drawings = faces as unknown as Record<string, Drawing | undefined>;

const colours: Record<string, string> = {
  dynamics: "#3d6b63",
  drive: "#b0552b",
  amp: "#2a2b2f",
  cabinet: "#33302c",
  eq: "#5d6670",
  filter: "#7a8b3a",
  modulation: "#5a4a92",
  pitch: "#9a4470",
  delay: "#2c6b7d",
  reverb: "#3d5a96",
  utility: "#54585e",
};

const typeOf = ({ name, choices }: Param) => {
  if (name.startsWith(parameters.sync)) return "sync";
  if (!choices.length) return "knob";
  return choices.length <= 3 ? "toggle" : "select";
};

/** A box with its controls in rows, for a kind, or a knob, that the app does not know yet. */
function plain(kind: Kind, drawing?: Drawing): Face {
  const count = kind.params.length;
  const across = count <= 2 ? count || 1 : count === 4 ? 2 : count <= 9 ? 3 : 4;
  const width = [210, 230, 306, 352][across - 1];
  const size = across === 4 ? 48 : 62;
  const cell = (width - 24) / across;
  const step = size + 34;
  const end = 22 + Math.ceil(count / across) * step;
  const middle = width / 2;
  return {
    kind: kind.name,
    plain: true,
    title: kind.title,
    shape: "box",
    finish: drawing?.finish ?? "powder",
    body: drawing?.body ?? colours[group(kind.group)],
    panel: null,
    ink: drawing?.ink ?? "#f4f4f2",
    knob: drawing?.knob ?? "fluted",
    led: drawing?.led ?? "red",
    controls: kind.params.map((parameter, index) => {
      const row = Math.floor(index / across);
      const inRow = Math.min(across, count - row * across);
      return {
        param: parameter.name,
        type: typeOf(parameter),
        x: middle + ((index % across) - (inRow - 1) / 2) * cell,
        y: 38 + size / 2 + row * step,
        size,
      };
    }),
    width,
    height: end + 134,
    area: [22, end],
    name: [middle, end + 22],
    lamp: [middle, end + 50],
    switch: [middle, end + 92],
  };
}

function read(kind: Kind): Face {
  const drawing = drawings[kind.name];
  if (!drawing) return plain(kind);
  const { w: width, h: height, microphone = {}, ...look } = drawing;
  const places = [
    ...look.controls.map((control) => control.param),
    look.treadle?.param,
    look.loop?.param,
    ...Object.values(microphone),
  ];
  if (!kind.params.every((parameter) => places.includes(parameter.name))) return plain(kind, drawing);
  return { ...look, kind: kind.name, width, height };
}

const known = new Map<Kind, Face>();
export function faceOf(kind: Kind): Face {
  const face = known.get(kind) ?? read(kind);
  known.set(kind, face);
  return face;
}

/** How bright a colour is, dimmed to a part of itself. */
function light(colour: string, part = 1) {
  const [red, green, blue] = [1, 3, 5].map((start) => {
    const level = (Number.parseInt(colour.slice(start, start + 2), 16) / 255) * part;
    return level <= 0.04045 ? level / 12.92 : ((level + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

/** The colour of letters on a ground: the ink, or white or black where the ink is hard to read. */
export function legible(ink: string, ground: string, on = true) {
  const under = light(ground, on ? 1 : 0.6);
  const contrast = (colour: string) => {
    const over = light(colour);
    return (Math.max(under, over) + 0.05) / (Math.min(under, over) + 0.05);
  };
  if (contrast(ink) >= 4.5) return ink;
  return contrast("#ffffff") > contrast("#0b0c0e") ? "#ffffff" : "#0b0c0e";
}

/** How far down the jacks are: the cable goes in there. */
export const jack = 0.36;

const at = (x: number, y: number): JSX.CSSProperties => ({ left: `${x}px`, top: `${y}px` });
export const box = ([x, y, width, height]: number[]): JSX.CSSProperties => ({
  ...at(x, y),
  width: `${width}px`,
  height: `${height}px`,
});

const [absent, setAbsent] = createSignal<ReadonlySet<string>>(new Set());

/** A picture from the folder of gear, or something else until it is there. */
export const Rendered = (props: { file: string; class: string; fallback: JSX.Element }) => (
  <Show when={!absent().has(props.file)} fallback={props.fallback}>
    <img
      class={props.class}
      src={`gear/${props.file}.webp`}
      alt=""
      draggable={false}
      decoding="async"
      onError={() => setAbsent(new Set([...absent(), props.file]))}
    />
  </Show>
);

function Drawn(props: { face: Face; still: boolean }) {
  const face = () => props.face;
  const picture = (type: string) => {
    if (type !== "knob") return type === "fader" ? "fader_v" : type;
    return hasPart(face().knob) ? face().knob : "fluted";
  };
  const inside = () => face().width - 20;
  return (
    <div
      class={`drawn is-${face().finish} is-${face().shape}`}
      style={{ "--body": face().body, "--panel": face().panel ?? "transparent" }}
    >
      <Show when={face().panel}>
        <i class="panel" style={box([10, face().area[0] - 10, inside(), face().area[1] - face().area[0] + 6])} />
      </Show>
      <Show when={face().shape === "head"}>
        <i class="cloth" style={box([12, face().area[1] + 8, inside(), face().height - face().area[1] - 56])} />
      </Show>
      <Show when={face().grille}>{(grille) => <i class="cloth" style={box(grille())} />}</Show>
      <Show when={face().window}>{(window) => <i class="window" style={box(window())} />}</Show>
      <Show when={face().shape === "pad"}>
        <i class="rubber" style={box([18, face().switch[1] - 48, face().width - 36, 96])} />
      </Show>
      <b style={{ ...at(face().name[0], face().name[1]), color: legible(face().ink, face().body) }}>{face().title}</b>
      <Show when={props.still}>
        <For each={face().controls}>
          {(control) => (
            <span class="spot" style={at(control.x, control.y)}>
              <Picture
                of={picture(control.type)}
                size={control.type === "fader" ? undefined : control.size}
                scale={control.type === "fader" ? 0.6 : 1}
              />
            </span>
          )}
        </For>
        <Foot face={face()} on />
      </Show>
    </div>
  );
}

const smallSwitch = ["rack", "head", "cab", "treadle", "looper"];
const jewels = ["head", "cab", "rotor"];

/** The lamp and the switch. */
export const Foot = (props: { face: Face; on: boolean; down?: boolean }) => (
  <>
    <span class="spot" style={at(props.face.lamp[0], props.face.lamp[1])}>
      <Lamp colour={props.face.led} on={props.on} jewel={jewels.includes(props.face.shape)} />
    </span>
    <Show when={props.face.shape !== "pad"}>
      <span class="spot" style={at(props.face.switch[0], props.face.switch[1])}>
        <Picture of={smallSwitch.includes(props.face.shape) ? "button" : "footswitch"} frame={props.down ? 1 : 0} />
      </span>
    </Show>
  </>
);

/** A piece of gear at any scale. Without children it is a still. */
export function Gear(props: { kind: Kind; scale: number; on?: boolean; children?: JSX.Element }) {
  const face = () => faceOf(props.kind);
  const still = () => !props.children;
  const drawn = () => <Drawn face={face()} still={still()} />;
  return (
    <div
      class="gear"
      classList={{ off: props.on === false }}
      style={{ width: `${face().width * props.scale}px`, height: `${face().height * props.scale}px` }}
    >
      <div style={{ width: `${face().width}px`, height: `${face().height}px`, transform: `scale(${props.scale})` }}>
        <Show when={!face().plain} fallback={drawn()}>
          <Rendered file={`${face().kind}${still() ? "-s" : ""}`} class="body" fallback={drawn()} />
        </Show>
        <Show when={face().meter}>
          {(meter) => (
            <span class="spot" style={at(meter()[0] + meter()[2] / 2, meter()[1] + meter()[3] / 2)}>
              <Meter width={meter()[2]} />
            </span>
          )}
        </Show>
        {props.children}
      </div>
    </div>
  );
}

/** A still that fits into a box, its jacks level with those of others in such a box. */
export function Mini(props: { kind: Kind; width: number; height: number; on?: boolean }) {
  const face = () => faceOf(props.kind);
  const scale = () => Math.min(props.width / face().width, props.height / face().height);
  return (
    <span class="still" style={{ "padding-top": `${(props.height - face().height * scale()) * jack}px` }}>
      <Gear kind={props.kind} on={props.on} scale={scale()} />
    </span>
  );
}
