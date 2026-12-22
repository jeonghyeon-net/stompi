import { createSignal, For, type JSX, Show } from "solid-js";
import faces from "./faces.json";
import type { Kind, Param } from "./gen/rig_pb";
import { Lamp, Picture, part } from "./part";
import { group } from "./state";

export type Control = { param: string; type: string; x: number; y: number; size: number };
export type Box = [number, number, number, number];
/** Where everything of a piece of gear is, in points from its top left corner. */
export type Face = {
  kind: string;
  drawn?: boolean; // there is no picture of it
  title: string;
  shape: string;
  finish: string;
  body: string;
  panel: string | null;
  ink: string;
  knob: string;
  led: string;
  controls: Control[];
  w: number;
  h: number;
  area: number[];
  name: number[];
  lamp: number[];
  switch: number[];
  screen?: number[];
  meter?: number[];
  grille?: number[];
  treadle?: { param: string; x: number; y: number; w: number; h: number };
  loop?: { param: string; x: number; y: number; r: number };
};

const looks: Record<string, string> = {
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

const type = (p: Param) =>
  p.name.startsWith("sync") ? "sync" : !p.choices.length ? "knob" : p.choices.length <= 3 ? "toggle" : "select";

/** A plain box with its controls in rows, for a kind, or a knob, that the app does not know yet. */
function plain(kind: Kind, known?: Face): Face {
  const n = kind.params.length;
  const across = n <= 2 ? n || 1 : n === 4 ? 2 : n <= 9 ? 3 : 4;
  const w = [210, 230, 306, 352][across - 1];
  const size = across === 4 ? 48 : 62;
  const [cell, step] = [(w - 24) / across, size + 34];
  const rows = Math.ceil(n / across);
  const end = 22 + rows * step;
  return {
    finish: "powder",
    body: looks[group(kind.group)],
    ink: "#f4f4f2",
    knob: "fluted",
    led: "red",
    ...known,
    kind: kind.name,
    drawn: true,
    title: kind.title,
    shape: "box",
    panel: null,
    controls: kind.params.map((p, i) => {
      const row = Math.floor(i / across);
      const inRow = Math.min(across, n - row * across);
      return {
        param: p.name,
        type: type(p),
        x: w / 2 + ((i % across) - (inRow - 1) / 2) * cell,
        y: 38 + size / 2 + row * step,
        size,
      };
    }),
    w,
    h: end + 134,
    area: [22, end],
    name: [w / 2, end + 22],
    lamp: [w / 2, end + 50],
    switch: [w / 2, end + 92],
    screen: undefined,
    meter: undefined,
    grille: undefined,
    treadle: undefined,
    loop: undefined,
  };
}

const known = new Map<Kind, Face>();
export function faceOf(kind: Kind): Face {
  let face = known.get(kind);
  if (!face) {
    const f = (faces as unknown as Record<string, Face & { microphone?: Record<string, string> }>)[kind.name];
    const places = f && [
      ...f.controls.map((c) => c.param),
      f.treadle?.param,
      f.loop?.param,
      ...Object.values(f.microphone ?? {}),
    ];
    const fits = kind.params.every((p) => places?.includes(p.name));
    face = fits && f ? { ...f, kind: kind.name } : plain(kind, f);
    known.set(kind, face);
  }
  return face;
}

const place = (x: number, y: number): JSX.CSSProperties => ({ left: `${x}px`, top: `${y}px` });
export const box = ([x, y, w, h]: number[]): JSX.CSSProperties => ({
  ...place(x, y),
  width: `${w}px`,
  height: `${h}px`,
});

const [absent, setAbsent] = createSignal<ReadonlySet<string>>(new Set());

/** The body without its controls, or a small picture of all of it. */
function Body(props: { face: Face; small?: boolean }) {
  const file = () => `gear/${props.face.kind}${props.small ? "-s" : ""}.webp`;
  return (
    <Show when={!props.face.drawn && !absent().has(file())} fallback={<Drawn {...props} />}>
      <img
        class="body"
        src={file()}
        alt=""
        draggable={false}
        decoding="async"
        onError={() => setAbsent(new Set([...absent(), file()]))}
      />
    </Show>
  );
}

function Drawn(props: { face: Face; small?: boolean }) {
  const f = () => props.face;
  return (
    <div
      class={`drawn ${f().finish} ${f().shape}`}
      style={{ "--body": f().body, "--panel": f().panel ?? "transparent", color: f().ink }}
    >
      <Show when={f().panel}>
        <i class="panel" style={box([10, f().area[0] - 10, f().w - 20, f().area[1] - f().area[0] + 6])} />
      </Show>
      <Show when={f().grille}>{(g) => <i class="cloth" style={box(g())} />}</Show>
      <Show when={f().shape === "head"}>
        <i class="cloth" style={box([12, f().area[1] + 8, f().w - 24, f().h - f().area[1] - 56])} />
      </Show>
      <Show when={f().shape === "pad"}>
        <i class="rubber" style={box([18, f().switch[1] - 48, f().w - 36, 96])} />
      </Show>
      <b style={place(f().name[0], f().name[1])}>{f().title}</b>
      <Show when={props.small}>
        <For each={f().controls}>
          {(c) => (
            <span class="at" style={place(c.x, c.y)}>
              <Picture
                of={
                  c.type === "knob" ? (part(f().knob) ? f().knob : "fluted") : c.type === "fader" ? "fader_v" : c.type
                }
                scale={c.type === "fader" ? 0.7 : c.size / 62}
              />
            </span>
          )}
        </For>
        <Foot face={f()} on />
      </Show>
    </div>
  );
}

const small = ["rack", "head", "cab", "treadle", "looper"];

/** The lamp and the switch. */
export function Foot(props: { face: Face; on: boolean; down?: boolean }) {
  const f = () => props.face;
  return (
    <>
      <span class="at" style={place(f().lamp[0], f().lamp[1])}>
        <Lamp colour={f().led} on={props.on} jewel={["head", "cab", "rotor"].includes(f().shape)} />
      </span>
      <Show when={f().shape !== "pad"}>
        <span class="at" style={place(f().switch[0], f().switch[1])}>
          <Picture of={small.includes(f().shape) ? "button" : "footswitch"} frame={props.down ? 1 : 0} />
        </span>
      </Show>
    </>
  );
}

/** A piece of gear at any scale. Without children it is a still. */
export function Gear(props: { kind: Kind; scale: number; on?: boolean; children?: JSX.Element }) {
  const face = () => faceOf(props.kind);
  return (
    <div
      class="gear"
      classList={{ off: props.on === false }}
      style={{ width: `${face().w * props.scale}px`, height: `${face().h * props.scale}px` }}
    >
      <div style={{ width: `${face().w}px`, height: `${face().h}px`, transform: `scale(${props.scale})` }}>
        <Body face={face()} small={!props.children} />
        {props.children}
      </div>
    </div>
  );
}

/** A still that fits into a box. */
export const Mini = (props: { kind: Kind; width: number; height: number; on?: boolean }) => (
  <Gear
    kind={props.kind}
    on={props.on}
    scale={Math.min(props.width / faceOf(props.kind).w, props.height / faceOf(props.kind).h)}
  />
);
