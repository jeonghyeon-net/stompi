import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { boxes } from "./boxes";
import { there } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { lastStep } from "./history";
import { Icon } from "./icons";
import { sideways } from "./layers";
import { cased } from "./look";
import { ofSecond, parameters, speakerCabinet, titles } from "./names";
import { kind, position, told, valueAt } from "./state";
import { draw, type Finger, type Hold, keys, knob, knock, limit, portion, said, setAsked, spoken } from "./turn";
import "./cabinet.css";

const scene = (box: number) => `parts/scene-${box}.webp`;
const picture = (model: number) => `parts/microphone-${model}.webp`;
const sprites = (model: number) => `parts/standing-${model}.webp`;
/** Has everything that a cabinet shows there before it opens. */
export function prepare(box = 0) {
  const models = kind(speakerCabinet)?.params.find(({ name }) => name === parameters.microphone)?.choices ?? [];
  there(scene(box));
  for (const model of models.keys()) [picture(model), sprites(model)].forEach(there);
  for (const { box } of boxes()) there(`gear/${cased(speakerCabinet, box)}.webp`);
}

/** Whether what is set now belongs to the second microphone. */
export const [second, setSecond] = createSignal(false);

/** The knobs of a cabinet, by the names that the pedal has for them. A pedal of before has no second microphone. */
export function handsOf(block: Block, kind: Kind) {
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const hold = (name: string): Hold => {
    const range = kind.params[index(name)];
    return knob(block.id, index(name), { ...range, title: titles[name] ?? range.title });
  };
  return { hold, pair: index(parameters.second) >= 0 };
}

/* The view of the pictures: gear_scene.py of the renderer has the same numbers. A unit is a point of the picture, the
   origin is the middle of the speaker, y goes up and z comes towards the viewer. */
const [lean, far] = [(38 * Math.PI) / 180, 640];
const aim = { y: -34, z: 40 };
/* over: what a high page shows more at the top. low: where the microphones end, which a low one shows too */
const view = { width: 520, height: 480, middle: 193, over: 40, low: 272 };
const [rise, depth] = [Math.sin(lean), Math.cos(lean)];
/** How large a speaker is on its picture, by its inches, and how large that is in centimeters. */
const cones: Record<number, { radius: number; centimeters: number }> = {
  8: { radius: 92, centimeters: 10 },
  10: { radius: 103, centimeters: 12.7 },
  12: { radius: 113, centimeters: 15.2 },
  15: { radius: 124, centimeters: 19 },
  18: { radius: 134, centimeters: 22.9 },
};
const edge = 0.86; // of the radius: where the cone ends
const nearest = 14; // points before the speaker, for the shortest distance

const zoom = (y: number, z: number) => far / (far - (y - aim.y) * rise - (z - aim.z) * depth);
/** Where a place is on the picture, from its upper left corner. */
function seen(x: number, y: number, z: number) {
  const size = zoom(y, z);
  return {
    x: view.width / 2 + x * size,
    y: view.middle - ((y - aim.y) * depth - (z - aim.z) * rise) * size,
    size,
  };
}
/** What a finger points to, at the height of the microphones. */
function placed(x: number, y: number) {
  const down = y - view.middle;
  const up = -aim.y;
  const z = aim.z + (down * (far - up * rise) + far * up * depth) / (far * rise + down * depth);
  return { x: (x - view.width / 2) / zoom(0, z), z };
}

const heights = ["Cap", "Cap edge", "Cone", "Cone edge"];
const borders = [0.17, 0.51, 0.84]; // between them
const centimeters = [1, 3, 10, 30, 100];
const heard = (part: number) => heights[borders.filter((border) => part >= border).length];

/** The pictures of the microphones: their turns side by side, where the head is on each, and how large they were taken. */
const sprite = { width: 270, height: 230, x: 66, y: 52, turns: 9, step: 7.5, centimeter: 113 / 15.2, z: 70 };
const [condenser, ribbon] = [1, 2]; // which hear at their side, and stand
const standing = (model: number) => model === condenser || model === ribbon;
/** To the four sides of a head */
const arrows = "M-4.5-22 0-26.5 4.5-22M22-4.5 26.5 0 22 4.5M4.5 22 0 26.5-4.5 22M-22 4.5-26.5 0-22-4.5";
const radians = (degrees: number) => (degrees * Math.PI) / 180;
/** How far a tail is turned on the picture, in degrees. */
const swung = (angle: number) =>
  (Math.atan2(Math.sin(radians(angle)), Math.cos(radians(angle)) * rise) * 180) / Math.PI;

/**
 * The speaker of the cabinet with its microphones before it. A finger moves a microphone across the cone and away from
 * it. Everything else that is set shows here too: where it points, how loud it is beside the other, the room, the drive.
 */
export function Scene(properties: { block: Block; kind: Kind }) {
  const { hold, pair } = handsOf(properties.block, properties.kind);
  const [size, setSize] = createSignal({ width: 390, height: 300, above: 0 });
  const [held, setHeld] = createSignal(false);
  const [sides, setSides] = createSignal([1, -1]); // the first is right of the middle, the second left of it
  let stage!: HTMLDivElement;
  setSecond(false);
  onMount(() => {
    const measure = () => {
      const above = Number.parseFloat(getComputedStyle(stage).paddingTop);
      setSize({ width: stage.clientWidth, height: stage.clientHeight, above });
    };
    const watch = new ResizeObserver(() => requestAnimationFrame(measure));
    watch.observe(stage);
    onCleanup(() => watch.disconnect());
  });
  const speakers = hold(parameters.speakers);
  /** The cabinet whose picture is there: the one before stays until the next has come. */
  const box = createMemo<number>((before) => {
    const next = Math.round(speakers.value());
    return there(scene(next)) === undefined && before >= 0 ? before : next;
  }, -1);
  const cone = createMemo(() => {
    const inches = Number(speakers.range.choices[box()]?.match(/x(\d+)/)?.[1]);
    return cones[inches] ?? cones[12];
  });
  const reach = () => edge * cone().radius; // from the middle to where the cone ends
  /** The picture covers the stage: how large a point of it is, and where it begins. */
  const cover = createMemo(() => {
    const { width, height, above } = size();
    const by = Math.max(width / view.width, height / view.height);
    const top = Math.max(Math.min(0, above - view.over * by, height - view.low * by), height - view.height * by);
    return { by, left: (width - by * view.width) / 2, top };
  });
  /**
   * Points before the speaker for the longest distance: as near to the viewer as the stage shows it above what is
   * written there, and between its sides.
   */
  const farthest = createMemo(() => {
    const { by, top } = cover();
    const low = placed(0, (size().height - 78 - top) / by).z;
    const large = (size().width / by / 2 - 34) / reach();
    return limit(Math.min(low, aim.z + (far + aim.y * rise - far / large) / depth), 90, 300);
  });
  const deep = (portion: number) => nearest + portion * (farthest() - nearest);
  const part = (name: string) => portion(hold(name));

  /** One of the microphones: what is set, and where that is. */
  const stand = (which: number) => {
    const called = (name: string) => (which ? ofSecond(name) : name);
    const place = { ...hold(called(parameters.position)), ends: ["cap", "cone edge"] as [string, string] };
    const distance = hold(called(parameters.distance));
    const angle = hold(called(parameters.angle));
    const model = hold(which ? parameters.second : parameters.microphone);
    // the pedal counts those of the second from one: zero is none
    const kind = () => Math.max(0, Math.round(model.value()) - which);
    const side = () => sides()[which];
    const at = () => ({
      x: side() * portion(place) * reach(),
      z: deep(portion(distance)),
    });
    const head = () => seen(at().x + beside(which), 0, at().z);
    const scale = () => (cone().radius / cone().centimeters / sprite.centimeter) * (head().size / zoom(0, sprite.z));
    /** Along its body, away from the head, in centimeters. */
    const along = (length: number) => {
      const points = (length * cone().radius) / cone().centimeters;
      const x = at().x + beside(which);
      if (standing(kind())) return seen(x, -points, at().z);
      const turned = radians(angle.value());
      return seen(x + side() * points * Math.sin(turned), 0, at().z + points * Math.cos(turned));
    };
    const loud = () => {
      if (!pair || !on()) return 1;
      const balance = part(parameters.balance);
      return limit(2 * (which ? balance : 1 - balance), 0, 1);
    };
    const on = () => !which || model.value() > 0.5;
    return { which, place, distance, angle, model, kind, side, at, head, scale, along, loud, on };
  };
  type Stand = ReturnType<typeof stand>;
  const stands = pair ? [stand(0), stand(1)] : [stand(0)];
  const both = () => stands.filter((one) => one.on());
  const mine = () => stands[pair && second() && stands[1].on() ? 1 : 0];
  /** Two that hear the same place stand side by side, as they would have to. */
  const beside = (which: number): number => {
    if (both().length < 2) return 0;
    const [one, other] = stands.map((stand) => stand.at());
    const apart = other.x - one.x;
    const close = 48 - Math.hypot(apart, other.z - one.z);
    const right = Math.abs(apart) > 1 ? Math.sign(apart) : sides()[1];
    return close > 0 ? ((which ? right : -right) * close) / 2 : 0;
  };
  const color = (one: Stand) => (one.which ? "var(--second)" : "var(--accent)");

  let from = { x: 0, y: 0 }; // the finger to the head of what it took
  let last = { y: 0, time: 0 };
  let tapped: { x: number; y: number; time: number } | undefined;
  /** Whether a place lies before the cone, and not on the floor or on the box. */
  const before = ({ x, y }: { x: number; y: number }) => {
    const { x: across, y: down, size } = seen(0, 0, 0);
    return y > seen(0, 0, nearest).y - 12 && Math.hypot(x - across, (y - down) / depth) < cone().radius * size;
  };
  const go = (at: Finger, first: boolean) => {
    const { by, left, top } = cover();
    const finger = { x: (at.x - left) / by, y: (at.y - top) / by, time: at.time };
    if (first) {
      const away = (one: Stand) =>
        Math.min(
          ...[0, 4, 8, 12].map((length) => one.along(length)).map((at) => Math.hypot(at.x - finger.x, at.y - finger.y)),
        );
      const [taken] = both().toSorted((one, other) => away(one) - away(other));
      const near = away(taken) * by < 44;
      if (near) setSecond(taken.which === 1);
      const { x, y } = seen(mine().at().x, 0, mine().at().z);
      from = { x: x - finger.x, y };
      last = finger;
      tapped = !near && before(finger) ? finger : undefined;
      return;
    }
    tapped = undefined;
    setHeld(true);
    // a slow finger sets the distance finely, as it does with a knob
    const down = finger.y - last.y;
    const speed = Math.abs(down * by) / Math.max(1, finger.time - last.time);
    from.y = limit(from.y + down * limit(0.4 + 4 * speed, 0, 1), seen(0, 0, nearest).y, seen(0, 0, farthest()).y);
    last = finger;
    move(finger.x + from.x, from.y);
  };
  const move = (x: number, y: number) => {
    const { place, distance, which } = mine();
    const to = placed(x, y);
    const was = heard(portion(place));
    if (Math.abs(to.x) > 1) setSides((sides) => sides.map((side, one) => (one === which ? Math.sign(to.x) : side)));
    place.set(valueAt(place.range, limit(Math.abs(to.x) / reach(), 0, 1)));
    distance.set(valueAt(distance.range, limit((to.z - nearest) / (farthest() - nearest), 0, 1)));
    if (heard(portion(place)) !== was) knock(8);
  };
  const settle = () => {
    setHeld(false);
    // a finger that rested there meant nothing
    if (tapped && performance.now() - tapped.time < 350) move(tapped.x, tapped.y);
    tapped = undefined;
  };

  /** Where the second would stand: across from the first, or at the cap where the first is at the edge. */
  const free = () => {
    const [first] = stands;
    const place = portion(first.place) > 0.6 ? 0 : 1;
    const z = limit(first.at().z, 40, 100); // clear of what stands below
    return { place, away: (z - nearest) / (farthest() - nearest), ...seen(-first.side() * place * reach(), 0, z) };
  };
  /** Adds one that sounds unlike the first. */
  const add = () => {
    const [first, other] = stands;
    setSides([first.side(), -first.side()]);
    other.place.set(valueAt(other.place.range, free().place));
    other.distance.set(valueAt(other.distance.range, free().away));
    other.model.set((first.kind() === condenser ? 0 : condenser) + 1);
    setSecond(true);
    knock(12);
  };

  const line = (points: { x: number; y: number }[]) =>
    `M${points.map(({ x, y }) => `${x.toFixed(1)} ${y.toFixed(1)}`).join("L")}`;
  const away = (centimeter: number) => deep(position(stands[0].distance.range, centimeter));
  /** Where its number stands: on its body, or beside its head where the other hides that. */
  const numbered = (one: Stand) => {
    const [other] = both().filter((other) => other !== one && other.at().z > one.at().z);
    const free = (at: { x: number; y: number }) => {
      if (!other) return true;
      const [head, foot] = [other.head(), other.along(16)];
      const share = limit((at.y - head.y) / Math.max(1, foot.y - head.y), 0, 1);
      const middle = head.x + share * (foot.x - head.x);
      return Math.hypot(at.x - middle, Math.min(0, at.y - head.y)) > 36 * head.size + 14 / cover().by;
    };
    const on = [standing(one.kind()) ? 8.5 : 7.5, 4].map((length) => one.along(length)).find(free);
    const { x, y, size } = one.head();
    return on ?? { x: x + (other && other.head().x > x ? -1 : 1) * 46 * size, y };
  };
  /** From the head to what it points at. */
  const beam = (one: Stand) => {
    const z = one.at().z;
    const x = one.at().x + beside(one.which);
    const across = one.side() * z * Math.tan(radians(one.angle.value()));
    const share = Math.min(1, (Math.abs(x) + cone().radius) / Math.max(1, Math.abs(across)));
    const end = { x: x - across * share, z: z * (1 - share) };
    const wide = 5 + 0.09 * z;
    return `${line([seen(end.x - wide, 0, end.z), one.head(), seen(end.x + wide, 0, end.z)])}Z`;
  };
  const Microphone = ({ one }: { one: Stand }) => {
    const source = () => sprites(one.kind());
    const frame = () => Math.round(one.angle.value() / sprite.step);
    const rest = () => (standing(one.kind()) ? 0 : swung(one.angle.value()) - swung(frame() * sprite.step));
    const shade = () => seen(one.at().x + beside(one.which) + 0.3 * one.at().z, -0.5 * one.at().z, 0);
    return (
      <>
        <i
          class="shade"
          style={{
            transform: `translate(${shade().x}px, ${shade().y}px) scale(${one.scale()})`,
            opacity: (1 - 0.75 * portion(one.distance)) * (0.3 + 0.7 * one.loud()),
          }}
        />
        <div
          class="microphone"
          style={{
            transform: `translate(${one.head().x}px, ${one.head().y}px) scale(${one.side() * one.scale()}, ${one.scale()}) rotate(${-rest()}deg)`,
            "z-index": Math.round(one.at().z),
            opacity: 0.6 + 0.4 * one.loud(),
            filter: one.loud() < 1 ? `brightness(${0.45 + 0.55 * one.loud()})` : undefined,
          }}
        >
          <Show when={there(source()) !== false} fallback={<Icon name="microphone" />}>
            <i
              style={{
                "background-image": `url(${source()})`,
                "background-position": `${(100 * frame()) / (sprite.turns - 1)}% 0`,
              }}
            />
          </Show>
        </div>
      </>
    );
  };
  return (
    <div
      class="scene"
      classList={{ held: held() }}
      ref={stage}
      {...draw(() => both().flatMap(({ distance, place }) => [distance, place]), go, settle)}
    >
      <div
        class="view"
        classList={{ unseen: there(scene(box())) === undefined }}
        style={{ transform: `translate(${cover().left}px, ${cover().top}px) scale(${cover().by})` }}
      >
        <Show when={there(scene(box()))}>
          <img src={scene(box())} alt="" decoding="sync" draggable={false} />
        </Show>
        <i class="dark" style={{ opacity: 0.97 * (1 - part(parameters.room)) }} />
        <svg viewBox={`0 0 ${view.width} ${view.height}`} aria-hidden="true">
          <g class="ground">
            <For each={centimeters}>
              {(centimeter) => (
                <path d={line([seen(-reach(), 0, away(centimeter)), seen(reach(), 0, away(centimeter))])} />
              )}
            </For>
            <For each={[-1, -0.675, -0.35, 0, 0.35, 0.675, 1]}>
              {(place) => <path d={line([seen(place * reach(), 0, nearest), seen(place * reach(), 0, farthest())])} />}
            </For>
          </g>
          <For each={both()}>
            {(one) => (
              <path class="beam" classList={{ faint: one !== mine() }} style={{ color: color(one) }} d={beam(one)} />
            )}
          </For>
        </svg>
        <For each={both()}>{(one) => <Microphone one={one} />}</For>
        <svg class="marks" viewBox={`0 0 ${view.width} ${view.height}`} aria-hidden="true">
          <g
            class="grab"
            style={{ color: color(mine()), transform: `translate(${mine().head().x}px, ${mine().head().y}px)` }}
          >
            <circle r="17" />
            <path class="rim" d={arrows} />
            <path d={arrows} />
          </g>
        </svg>
      </div>
      <For each={both()}>
        {(one) => {
          const head = () => one.head();
          const body = () => one.along(standing(one.kind()) ? 11 : 10);
          const number = () => numbered(one);
          const by = () => cover().by;
          const label = () => `Microphone${both().length > 1 ? ` ${one.which + 1}` : ""}`;
          const left = () => Math.min(head().x, body().x) * by() + cover().left - 28;
          const top = () => Math.min(head().y, body().y) * by() + cover().top - 28;
          return (
            <div
              class="grip"
              style={{
                left: `${left()}px`,
                top: `${top()}px`,
                width: `${Math.abs(head().x - body().x) * by() + 56}px`,
                height: `${Math.abs(head().y - body().y) * by() + 56}px`,
                "z-index": one === mine() ? 3 : 2,
              }}
              {...spoken(one.place)}
              role="slider"
              aria-valuenow={one.place.value()}
              tabindex="0"
              aria-label={label()}
              aria-valuetext={`${heard(portion(one.place))}, ${said(one.distance.range, one.distance.value())} away`}
              onFocus={() => setSecond(one.which === 1)}
              onKeyDown={(event) => keys(one.distance, one.place)(event)}
            >
              <Show when={both().length > 1}>
                <b
                  class="number"
                  classList={{ taken: one === mine() }}
                  style={{
                    color: color(one),
                    left: `${limit(number().x * by() + cover().left, 18, size().width - 18) - left()}px`,
                    top: `${Math.min(number().y * by() + cover().top, size().height - 62) - top()}px`,
                  }}
                >
                  <span>{one.which + 1}</span>
                </b>
              </Show>
            </div>
          );
        }}
      </For>
      <Show when={pair && both().length < 2}>
        <button
          type="button"
          class="another"
          aria-label="Second microphone"
          style={{
            left: `${free().x * cover().by + cover().left}px`,
            top: `${free().y * cover().by + cover().top}px`,
          }}
          onPointerDown={(event) => event.stopPropagation()}
          onClick={add}
        >
          <i>
            <Icon name="plus" />
          </i>
          <span>Second microphone</span>
        </button>
      </Show>
      <Show when={held()}>
        <output
          class="told"
          style={{
            left: `${limit(mine().head().x * cover().by + cover().left, 126, size().width - 126)}px`,
            top: `${Math.max(34, mine().head().y * cover().by + cover().top - 14 - 26 * cover().by)}px`,
          }}
        >
          {heard(portion(mine().place))}, {said(mine().distance.range, mine().distance.value())}
        </output>
      </Show>
      <button
        type="button"
        class="reading"
        onPointerDown={(event) => event.stopPropagation()}
        onClick={() => setAsked(mine().place)}
      >
        <small>Position</small>
        <b>{heard(portion(mine().place))}</b>
      </button>
      <button
        type="button"
        class="reading end"
        onPointerDown={(event) => event.stopPropagation()}
        onClick={() => setAsked(mine().distance)}
      >
        <small>Distance</small>
        <b>{said(mine().distance.range, mine().distance.value())}</b>
      </button>
    </div>
  );
}

/** What sounds, by picture: the cabinet, and the microphone that is chosen in the scene. */
export function Shelf(properties: { block: Block; kind: Kind }) {
  const { hold, pair } = handsOf(properties.block, properties.kind);
  const speakers = hold(parameters.speakers);
  const now = () => Math.round(speakers.value());
  const other = () => pair && second() && hold(parameters.second).value() > 0.5;
  const chosen = () => hold(other() ? parameters.second : parameters.microphone);
  const names = hold(parameters.microphone).range.choices;
  let stands!: HTMLDivElement;
  /** Large text needs two rows. */
  const wrap = () => {
    stands.classList.remove("wrapped");
    stands.classList.toggle("wrapped", stands.scrollWidth > stands.clientWidth);
  };
  onMount(() => {
    const watch = new ResizeObserver(() => requestAnimationFrame(wrap));
    watch.observe(stands);
    let wide = 0;
    const strip = new ResizeObserver(() => {
      if (wide !== row.clientWidth) center("instant");
      wide = row.clientWidth;
    });
    strip.observe(row);
    onCleanup(() => {
      watch.disconnect();
      strip.disconnect();
    });
    sideways(row);
  });
  /** Those of the second begin with none. */
  const offered = () => [
    ...(other() ? [{ name: "None", model: -1 }] : []),
    ...names.map((name, model) => ({ name, model })),
  ];
  createEffect(on(other, () => requestAnimationFrame(wrap), { defer: true }));
  let row!: HTMLDivElement;
  const center = (behavior: ScrollBehavior) => {
    const mine = row.querySelector<HTMLElement>("[aria-checked=true]");
    if (mine) row.scrollTo({ left: mine.offsetLeft + (mine.offsetWidth - row.clientWidth) / 2, behavior });
  };
  createEffect(on(now, (_, before) => center(before === undefined ? "instant" : "smooth")));
  return (
    <>
      <div class="cabinets" role="radiogroup" aria-label="Cabinet" ref={row}>
        <For each={boxes()}>
          {({ box, title, bass }, place) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              role="radio"
              class="outlined"
              classList={{ apart: bass && !boxes()[place() - 1]?.bass }}
              aria-checked={box === now()}
              onClick={() => {
                knock(8);
                speakers.set(box);
              }}
            >
              <img
                src={`gear/${cased(speakerCabinet, box)}.webp`}
                alt=""
                decoding="sync"
                draggable={false}
                onError={({ currentTarget }) => {
                  currentTarget.style.visibility = "hidden";
                }}
              />
              {title}
            </button>
          )}
        </For>
      </div>
      <div
        class="microphones"
        classList={{ second: other() }}
        role="radiogroup"
        aria-label={chosen().range.title}
        ref={stands}
      >
        <For each={offered()}>
          {({ name, model }) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              role="radio"
              class="outlined"
              aria-checked={model + (other() ? 1 : 0) === Math.round(chosen().value())}
              onClick={() => {
                knock(8);
                chosen().set(model + (other() ? 1 : 0));
                if (model >= 0) return;
                setSecond(false);
                told("The second microphone is gone.", lastStep());
              }}
            >
              <Show
                when={model >= 0 && there(picture(model)) !== false}
                fallback={<Icon name={model < 0 ? "close" : "microphone"} />}
              >
                <img src={picture(model)} alt="" decoding="sync" draggable={false} />
              </Show>
              {name.replace(" drum", "")}
            </button>
          )}
        </For>
      </div>
    </>
  );
}
