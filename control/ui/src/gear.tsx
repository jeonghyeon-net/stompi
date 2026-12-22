import { For, type JSX, Show } from "solid-js";
import faces from "./faces.json";
import type { Kind, Param } from "./gen/rig_pb";
import { hasPart, Lamp, Meter, Picture, Rendered } from "./hardware";
import { bands, parameters, parametricEqualizer } from "./names";
import { group } from "./state";
import "./gear.css";

export type Control = { parameter: string; type: string; x: number; y: number; size: number };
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
  treadle?: { parameter: string; x: number; y: number; width: number; height: number };
  loop?: { parameter: string; x: number; y: number; radius: number };
};
/** How a piece of gear looks and where everything is, in points from its top left corner. */
export type Face = Look & {
  kind: string;
  width: number;
  height: number; // with the drawer
  shell: number;
  drawer?: number[]; // for the knobs that the picture does not know
  plain?: boolean;
};
type Drawing = Look & { width: number; height: number; microphone?: Record<string, string> };

const drawings = faces as unknown as Record<string, Drawing | undefined>;

const colors: Record<string, string> = {
  dynamics: "#3d6b63",
  drive: "#b0552b",
  amplifier: "#2a2b2f",
  cabinet: "#33302c",
  equalizer: "#5d6670",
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

/** Controls in rows, each row in the middle. */
function rows(list: Param[], width: number, across: number, size: number, top: number, step: number): Control[] {
  return list.map((parameter, index) => {
    const row = Math.floor(index / across);
    const inRow = Math.min(across, list.length - row * across);
    return {
      parameter: parameter.name,
      type: typeOf(parameter),
      x: width / 2 + ((index % across) - (inRow - 1) / 2) * ((width - 24) / across),
      y: top + size / 2 + row * step,
      size,
    };
  });
}

/** A box with its controls in rows, for a kind that the app does not know, or no longer. */
function plain(kind: Kind, drawing?: Drawing): Face {
  const count = kind.params.length;
  const across = count <= 2 && !kind.files ? count || 1 : count === 4 ? 2 : count <= 9 ? 3 : 4;
  const width = [210, 230, 306, 352][Math.max(across - 1, kind.files ? 2 : 0)];
  const size = across === 4 ? 48 : 62;
  const step = size + 34;
  const top = kind.files ? 138 : 22;
  const end = top + Math.ceil(count / across) * step;
  const middle = width / 2;
  return {
    kind: kind.name,
    plain: true,
    title: kind.title,
    shape: "box",
    finish: drawing?.finish ?? "powder",
    body: drawing?.body ?? colors[group(kind.group)],
    panel: null,
    ink: drawing?.ink ?? "#f4f4f2",
    knob: drawing?.knob ?? "fluted",
    led: drawing?.led ?? "red",
    controls: rows(kind.params, width, across, size, top + 16, step),
    width,
    height: end + 134,
    shell: end + 134,
    area: [top, end],
    name: [middle, end + 22],
    lamp: [middle, end + 50],
    switch: [middle, end + 92],
    screen: kind.files ? [16, 16, width - 32, 114] : undefined,
  };
}

/** What a kind needs, besides knobs, for its picture to work. */
const needs = (kind: Kind, look: Look) => [
  ...(look.treadle ? [look.treadle.parameter] : []),
  ...(look.loop ? [look.loop.parameter] : []),
  ...(look.grille
    ? [parameters.speakers, parameters.microphone, parameters.position, parameters.distance, parameters.angle]
    : []),
  ...(kind.name === parametricEqualizer ? bands.flatMap((band) => [band.frequency, band.gain, band.width]) : []),
];

/**
 * The pedal may be newer or older than the app: knobs that the picture does not know go into a drawer
 * under it, and the place of one that the pedal does not have stays empty.
 */
function read(kind: Kind): Face {
  const drawing = drawings[kind.name];
  if (!drawing) return plain(kind);
  const { width, height: shell, ...look } = drawing;
  const parameter = (name: string) => kind.params.find((one) => one.name === name);
  const needed = needs(kind, look).filter((name) => name !== undefined);
  if (!needed.every(parameter) || (kind.files && !look.screen)) return plain(kind, drawing);
  const controls = look.controls.flatMap((control) => {
    const known = parameter(control.parameter);
    if (!known) return [];
    const turns = control.type === "knob" || control.type === "fader";
    const fits = control.type === "toggle" ? typeOf(known) === "toggle" : turns || known.choices.length;
    return { ...control, type: fits ? control.type : typeOf(known) };
  });
  const placed = [...needed, ...controls.map((control) => control.parameter)];
  const more = kind.params.filter((one) => !placed.includes(one.name));
  const across = Math.floor((width - 24) / 64);
  const height = shell + (more.length && 12 + Math.ceil(more.length / across) * 84);
  return {
    ...look,
    kind: kind.name,
    width,
    shell,
    height,
    controls: [...controls, ...rows(more, width, across, 46, shell + 34, 84)],
    drawer: more.length ? [10, shell - 20, width - 20, height - shell + 20] : undefined,
  };
}

const known = new Map<Kind, Face>();
export function faceOf(kind: Kind): Face {
  const face = known.get(kind) ?? read(kind);
  known.set(kind, face);
  return face;
}

/** How bright a color is, dimmed to a part of itself. */
function light(color: string, part = 1) {
  const [red, green, blue] = [1, 3, 5].map((start) => {
    const level = (Number.parseInt(color.slice(start, start + 2), 16) / 255) * part;
    return level <= 0.04045 ? level / 12.92 : ((level + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

/** The color of letters on a ground: the ink, or white or black where the ink is hard to read. */
export function legible(ink: string, ground: string, on = true) {
  const under = light(ground, on ? 1 : 0.6);
  const contrast = (color: string) => {
    const over = light(color);
    return (Math.max(under, over) + 0.05) / (Math.min(under, over) + 0.05);
  };
  if (contrast(ink) >= 4.5) return ink;
  return contrast("#ffffff") > contrast("#0b0c0e") ? "#ffffff" : "#0b0c0e";
}

/** How far down the jacks are: the cable goes in there. */
export const jack = 0.36;
export const jackOf = (face: Face) => (jack * face.shell) / face.height;

export const at = (x: number, y: number): JSX.CSSProperties => ({ left: `${x}px`, top: `${y}px` });
export const box = ([x, y, width, height]: number[]): JSX.CSSProperties => ({
  ...at(x, y),
  width: `${width}px`,
  height: `${height}px`,
});

const cloth = "#3f3c35";

const Still = (properties: { face: Face; of: Control[] }) => {
  const picture = (type: string) => {
    if (type !== "knob") return type === "fader" ? "fader-vertical" : type;
    return hasPart(properties.face.knob) ? properties.face.knob : "fluted";
  };
  return (
    <For each={properties.of}>
      {(control) => (
        <span class="anchor" style={at(control.x, control.y)}>
          <Picture
            tint={properties.face.led}
            of={picture(control.type)}
            size={control.type === "fader" ? undefined : control.size}
            scale={control.type === "fader" ? 0.6 : 1}
          />
        </span>
      )}
    </For>
  );
};

function Drawn(properties: { face: Face; still: boolean }) {
  const face = () => properties.face;
  const inside = () => face().width - 20;
  return (
    <div
      aria-hidden="true"
      class={`drawn is-${face().finish} is-${face().shape}`}
      style={{ "--body": face().body, "--panel": face().panel ?? "transparent" }}
    >
      <Show when={face().panel}>
        <i class="panel" style={box([10, face().area[0] - 10, inside(), face().area[1] - face().area[0] + 6])} />
      </Show>
      <Show when={face().shape === "head"}>
        <i class="cloth" style={box([12, face().area[1] + 8, inside(), face().shell - face().area[1] - 56])} />
      </Show>
      <Show when={face().grille}>{(grille) => <i class="cloth" style={box(grille())} />}</Show>
      <Show when={face().window}>{(window) => <i class="window" style={box(window())} />}</Show>
      <Show when={face().shape === "pad"}>
        <i class="rubber" style={box([18, face().switch[1] - 48, face().width - 36, 96])} />
      </Show>
      <b
        style={{
          ...at(face().name[0], face().name[1]),
          color: legible(face().ink, face().shape === "head" ? cloth : face().body),
        }}
      >
        {face().title}
      </b>
      <Show when={properties.still}>
        <Still face={face()} of={face().controls.filter((control) => control.y < face().shell)} />
        <Foot face={face()} on />
      </Show>
    </div>
  );
}

const smallSwitch = ["rack", "head", "cabinet", "treadle", "looper"];
const jewels = ["head", "cabinet", "rotor"];

/** The lamp and the switch. */
export const Foot = (properties: { face: Face; on: boolean; down?: boolean }) => (
  <>
    <span class="anchor" style={at(properties.face.lamp[0], properties.face.lamp[1])}>
      <Lamp color={properties.face.led} on={properties.on} jewel={jewels.includes(properties.face.shape)} />
    </span>
    <Show when={properties.face.shape !== "pad"}>
      <span class="anchor" style={at(properties.face.switch[0], properties.face.switch[1])}>
        <Picture
          of={smallSwitch.includes(properties.face.shape) ? "button" : "foot-switch"}
          frame={properties.down ? 1 : 0}
        />
      </span>
    </Show>
  </>
);

/** A piece of gear at any scale. Without children it is a still. */
export function Gear(properties: { kind: Kind; scale: number; on?: boolean; children?: JSX.Element }) {
  const face = () => faceOf(properties.kind);
  const still = () => !properties.children;
  const drawn = () => <Drawn face={face()} still={still()} />;
  return (
    <div
      class="gear"
      classList={{ off: properties.on === false }}
      style={{ width: `${face().width * properties.scale}px`, height: `${face().height * properties.scale}px` }}
    >
      <div
        style={{
          width: `${face().width}px`,
          height: `${face().height}px`,
          transform: `scale(${properties.scale})`,
          "--touch": `${44 / properties.scale}px`,
        }}
      >
        <Show when={face().drawer}>
          {(drawer) => <i class="drawer" style={{ ...box(drawer()), "--body": face().panel ?? face().body }} />}
        </Show>
        <div class="shell" style={{ height: `${face().shell}px` }}>
          <Show when={!face().plain} fallback={drawn()}>
            <Rendered file={`gear/${face().kind}${still() ? "-small" : ""}`} class="body" fallback={drawn()} />
          </Show>
        </div>
        <Show when={still()}>
          <Still face={face()} of={face().controls.filter((control) => control.y > face().shell)} />
        </Show>
        <Show when={face().meter}>
          {(meter) => (
            <span class="anchor" style={at(meter()[0] + meter()[2] / 2, meter()[1] + meter()[3] / 2)}>
              <Meter width={meter()[2]} />
            </span>
          )}
        </Show>
        {properties.children}
      </div>
    </div>
  );
}

/** A still that fits into a box, its jacks level with those of others in such a box. */
export function Mini(properties: { kind: Kind; width: number; height: number; on?: boolean }) {
  const face = () => faceOf(properties.kind);
  const scale = () => Math.min(properties.width / face().width, properties.height / face().height);
  return (
    <span
      class="still"
      style={{ "padding-top": `${properties.height * jack - face().height * scale() * jackOf(face())}px` }}
    >
      <Gear kind={properties.kind} on={properties.on} scale={scale()} />
    </span>
  );
}
