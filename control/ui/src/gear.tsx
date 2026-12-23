import { createMemo, For, type JSX, Show } from "solid-js";
import { createStore } from "solid-js/store";
import sheet from "./gear.json";
import type { Param } from "./gen/rig_pb";
import { kind, position } from "./state";
import { limit } from "./turn";
import "./gear.css";

/** How a control is drawn on a picture: how (see Pointer), where, from how far to how far, and its turn if not 135. */
type Control = number[];
type Front = { width: number; height: number; jack?: number; lamp?: number[]; controls?: Record<string, Control> };
type Drawn = { color: string; jack?: number; lamp?: number[]; knobs?: Record<string, Control> };
const drawn = sheet as Record<string, Drawn | undefined>;
const edge = 24; // pixels around the gear in its picture, for the shadow

/** The color of what nobody painted yet, by its group. */
const paints: Record<string, string> = {
  dynamics: "#3f6a86",
  drive: "#8c4a2f",
  amplifier: "#4a4038",
  cabinet: "#4a4038",
  filter: "#4f7a3c",
  modulation: "#5a4a8c",
  pitch: "#8c3f6a",
  delay: "#8a6a2c",
  reverb: "#3a6f70",
};
const paint = (name: string) => drawn[name]?.color ?? paints[kind(name)?.group ?? ""] ?? "#565d64";
const channels = (color: string) => [1, 3, 5].map((start) => Number.parseInt(color.slice(start, start + 2), 16));

/** The color of a piece of gear, as bright as a light on it. */
export function light(kind: string) {
  const parts = channels(paint(kind));
  const [most, least] = [Math.max(...parts), Math.min(...parts)];
  if (most - least < 24) return "#aeb9c6"; // gray says nothing
  const [low, high] = [134, 236];
  return `rgb(${parts.map((part) => Math.round(low + ((part - least) / (most - least)) * (high - low))).join(" ")})`;
}

type Size = { width: number; height: number };
const [pictures, setPictures] = createStore<Record<string, Size | false | undefined>>({});
const asked = new Map<string, HTMLImageElement>(); // which keeps them in memory

/** How large a picture is, or that it cannot be shown: not known while it loads. So nobody ever sees a broken one. */
export function there(source: string) {
  if (!asked.has(source)) {
    const image = new Image();
    asked.set(source, image);
    image.onload = () => setPictures(source, { width: image.naturalWidth || 1, height: image.naturalHeight || 1 });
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

/** A piece of gear: its kind, the name of its picture if that is another, and its photograph. */
export type Face = { kind: string; look?: string; on?: boolean; photo?: string };

function source(face: Face) {
  if (face.photo && there(face.photo)) return face.photo;
  const own = `gear/${face.look ?? face.kind}.webp`;
  // a cabinet that nobody knows looks like any cabinet
  return there(own) === false ? own.replace(/-\d+\.webp$/, ".webp") : own;
}

/** Whether its picture can be shown at once. Asking has it loaded. */
export const ready = (face: Face) => there(source(face)) !== undefined;

/** The front of a kind that nobody painted yet: as many knobs as it has, up to twelve. */
function plain(name: string): Front {
  const names = (kind(name)?.params ?? []).slice(0, 12).map((parameter) => parameter.name);
  const across = names.length < 4 ? names.length : names.length < 5 ? 2 : names.length < 10 ? 3 : 4;
  const rows = Math.ceil(names.length / across) || 0;
  const wide = 260 / (across || 1);
  const size = Math.min(30, wide * 0.36);
  const high = 2 * size + 18;
  const controls = names.map((name, place): [string, Control] => {
    const row = Math.floor(place / across);
    const count = Math.min(across, names.length - row * across);
    const x = 150 + ((place % across) - (count - 1) / 2) * wide;
    return [name, [0, x, 26 + high * (row + 0.5), size * 0.4, size * 0.9]];
  });
  const height = Math.max(300, rows * high + 190);
  return { width: 300, height, lamp: [150, height - 90, 7], controls: Object.fromEntries(controls) };
}

/** What is to be seen of a piece of gear, in points of its picture. */
export function front(face: Face): Front {
  const from = source(face);
  const size = there(from);
  if (size === false) return plain(face.kind);
  if (from === face.photo) return size ?? { width: 1, height: 1 };
  const { jack, lamp, knobs } = drawn[face.look ?? face.kind] ?? {};
  return {
    width: (size?.width ?? 600) - 2 * edge,
    height: (size?.height ?? 648) - 2 * edge,
    jack,
    lamp,
    controls: knobs,
  };
}

const [bright, dark, lever, slider, , keys] = [0, 1, 2, 3, 4, 5]; // or a window with a word

/** Where a knob, a switch or a slider stands. The pictures leave that to the app, so that they are never wrong. */
function Pointer(properties: { of: Control; range: Param; value: number }) {
  const [how, x, y, from, to, turn = 135] = properties.of;
  const at = () => limit(position(properties.range, properties.value), 0, 1);
  if (how === bright || how === dark)
    return (
      <path
        d={`M${x} ${y - from}V${y - to}`}
        stroke={how === dark ? "#17191b" : "#fff"}
        stroke-width={Math.max(3, to * 0.12)}
        transform={`rotate(${turn * (2 * at() - 1)} ${x} ${y})`}
      />
    );
  if (how === lever)
    return <path d={`M${x} ${y}V${y + to * (1 - 2 * at())}`} stroke="#e4e6e8" stroke-width={to * 0.42} />;
  if (how === slider)
    return <rect x={x - 15} y={y + to - 2 * to * at() - 9} width="30" height="18" rx="4" fill="#f2f3f4" />;
  const choice = () => Math.round(properties.value - properties.range.min);
  const word = () => properties.range.choices[choice()] ?? "";
  const size = (wide: number, high: number) => `${Math.min(high, (1.5 * wide) / word().length)}`;
  if (how !== keys)
    return (
      <text class="word" x={x} y={y} font-size={size(2 * from, to * 0.6)}>
        {word()}
      </text>
    );
  const wide = (2 * from) / properties.range.choices.length;
  const middle = () => x - from + wide * (choice() + 0.5);
  return (
    <>
      <rect class="key" x={middle() - wide / 2 + 3} y={y - to} width={wide - 6} height={2 * to} rx="4" />
      <text class="word pressed" x={middle()} y={y} font-size={size(wide - 6, to)}>
        {word()}
      </text>
    </>
  );
}

function Plain(properties: { kind: string; of: Front }) {
  const title = () => kind(properties.kind)?.title ?? properties.kind.replaceAll("-", " ");
  const height = () => properties.of.height;
  const amplifier = () => kind(properties.kind)?.group === "amplifier";
  // black gear would not be seen on a black page
  const body = () => (Math.max(...channels(paint(properties.kind))) < 70 ? "#434950" : paint(properties.kind));
  return (
    <svg viewBox={`0 0 300 ${height()}`} aria-hidden="true">
      <Show when={amplifier()}>
        <path class="handle" d="M100 4q4-14 18-14h64q14 0 18 14" />
      </Show>
      <rect class="body" width="300" height={height()} rx={amplifier() ? 8 : 18} fill={body()} />
      <Show when={amplifier()}>
        <rect class="grille" x="16" y={height() - 160} width="268" height="144" rx="6" />
      </Show>
      <For each={Object.values(properties.of.controls ?? {})}>
        {([, x, y, , to]) => <circle class="cap" cx={x} cy={y} r={to / 0.9} />}
      </For>
      <text x="150" y={height() - 114} font-size={`${Math.min(34, 480 / title().length)}`}>
        {title()}
      </text>
      <circle class="lit" cx="150" cy={height() - 90} r="7" />
      <circle class="tread" cx="150" cy={height() - 46} r={amplifier() ? 14 : 24} />
    </svg>
  );
}

/**
 * A piece of gear, or the photograph of a tone, whole and as large as the element around it lets it be. Its knobs
 * stand as value tells, or as they do on a new one.
 */
export function Gear(properties: Face & { value?: (name: string) => number | undefined }) {
  const from = createMemo(() => source(properties));
  const size = createMemo(() => front(properties));
  const photo = () => from() === properties.photo;
  const beyond = () => (photo() ? 0 : edge);
  const picture = (): JSX.CSSProperties => {
    const { width, height } = size();
    const [side, top] = [(100 * beyond()) / width, (100 * beyond()) / height];
    return { left: `${-side}%`, top: `${-top}%`, width: `${100 + 2 * side}%`, height: `${100 + 2 * top}%` };
  };
  return (
    <span
      class="gear"
      classList={{ off: properties.on === false, photograph: photo() }}
      style={{ "--ratio": size().width / size().height }}
    >
      <span class="front">
        <Show when={there(from()) !== false} fallback={<Plain kind={properties.kind} of={size()} />}>
          <Show when={there(from())}>
            <img src={from()} alt="" decoding="sync" draggable={false} style={picture()} />
          </Show>
        </Show>
        <Show when={there(from()) !== undefined && !photo()}>
          <svg viewBox={`0 0 ${size().width} ${size().height}`} aria-hidden="true">
            <For each={Object.entries(size().controls ?? {})}>
              {([name, control]) => (
                <Show when={kind(properties.kind)?.params.find((parameter) => parameter.name === name)}>
                  {(range) => (
                    <Pointer of={control} range={range()} value={properties.value?.(name) ?? range().defaultValue} />
                  )}
                </Show>
              )}
            </For>
            <Show when={properties.on === false && size().lamp}>
              {(lamp) => <circle cx={lamp()[0]} cy={lamp()[1]} r={lamp()[2]} fill="#0e1012" />}
            </Show>
          </svg>
        </Show>
      </span>
    </span>
  );
}

/**
 * Hangs gear on a cable that is one straight line: each by its jacks, or by its middle where its picture shows none. It
 * is as high as tall, or as wide as wide, and tells how far below the top each begins and where the cable goes.
 */
export function hang(gear: Face[], wide: number, tall: number) {
  const all = gear.map((face) => {
    const { width, height, jack = height / 2 } = front(face);
    const high = Math.min(tall, (wide * height) / width);
    return { high, over: (high * jack) / height };
  });
  const cable = Math.max(0, ...all.map(({ over }) => over));
  const under = Math.max(0, ...all.map(({ high, over }) => high - over));
  return { cable, high: cable + under, pieces: all.map(({ high, over }) => ({ high, down: cable - over })) };
}

/** The same, as large as a height lets it be. */
export function fitting(gear: Face[], wide: number, tall: number, room: number) {
  let line = hang(gear, wide, tall);
  for (let tries = 0; tries < 12 && line.high > room + 0.5; tries++) {
    tall *= room / line.high;
    line = hang(gear, wide, tall);
  }
  return line;
}

const widest = 1.5; // times its height, in a row
const longest = 10; // blocks: more would be too small to know them

/** The gear of a chain in a row, on the cable: all of it, or how much more there is. It is lit for the one that plays. */
export function Strip(properties: { gear: Face[]; lit?: boolean }) {
  const shown = () => (properties.gear.length > longest ? properties.gear.slice(0, longest - 1) : properties.gear);
  const more = () => properties.gear.length - shown().length;
  const line = createMemo(() => hang(shown(), widest, 1));
  const ratio = (face: Face) => {
    const { width, height } = front(face);
    return width / height;
  };
  const wide = () => shown().reduce((sum, face) => sum + Math.min(widest, ratio(face)), 0);
  return (
    <div
      class="strip"
      aria-hidden="true"
      classList={{ lit: properties.lit, bare: !properties.gear.length }}
      style={{
        "--wide": wide(),
        "--gaps": shown().length - 1,
        "--sign": more() ? "1.9em" : "0px",
        "--gap": shown().length > 7 ? "4px" : undefined,
        "--share": line().high || 1,
        "--cable": line().cable,
      }}
    >
      <For each={shown()} fallback={<small>Nothing on it</small>}>
        {(face, place) => (
          <span class="hung" style={{ "--down": line().pieces[place()].down, "--part": line().pieces[place()].high }}>
            <Gear {...face} />
          </span>
        )}
      </For>
      <Show when={more()}>
        <small class="further">+{more()}</small>
      </Show>
    </div>
  );
}
