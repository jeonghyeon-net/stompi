import { createComputed, createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Portal } from "solid-js/web";
import { type Face, front, Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, live, wide } from "./layers";
import { appearance, called, face, Look, silent, titled } from "./look";
import { type Action, ask, Menu } from "./parts";
import { createSorting, news } from "./sorting";
import { rigState } from "./state";
import { chosen, coming, going, move, remove, setChosen, setKnown } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const largest = 380; // points that the gear is high
const legible = 30; // points of gear that make room for its name
const [over, most] = [0.44, 0.875]; // of the room for the gear: what is over the cable, and how high the gear is
const margin = 8; // around the chain

type Room = { width: number; height: number; line: number };
type Level = {
  rows: number;
  across: number;
  wide: number; // of the place of a block
  tall: number; // the gear at most
  room: number; // for the gear, over the names
  named: boolean;
  big: boolean;
  lines: number; // of a name
  lane: number; // between two rows, for the cable
  high: number; // from one row to the next
};
const side = (width: number) => (width < 360 ? 6 : 16); // left and right of the places, for the cable
const places = ({ rows, across }: Level) => rows * across;

/**
 * The sizes that the gear has in this window, from the largest, each for as many blocks as have a place in it. They
 * depend on nothing else, so nothing grows or shrinks when a block comes or goes, until all the places are taken.
 */
function levels({ width, height, line }: Room, lamp: number, framed: boolean) {
  const inner = width - 2 * side(width);
  const tries = (named: boolean, count: number, before: number) => {
    const all: Level[] = [];
    for (let rows = 1; rows <= 12; rows++)
      for (let across = 2; across <= inner / touch; across++) {
        if (rows * across < count) continue;
        const wide = inner / across;
        const big = wide > 150;
        const lines = wide > 118 ? 1 : wide > 84 ? 2 : 3;
        const label = (named ? lines * line * (big ? 1.25 : 1) + 8 : 0) + lamp;
        const lane = framed ? 22 : 14;
        const free = (height - lane * (rows - 1)) / rows - label;
        const tall = Math.min(most * free, usual * (wide - 8), before);
        if (named ? tall < legible || wide < 4.6 * line : tall < 12) continue;
        const room = tall / most;
        const loose = lane + limit(((free - room) * rows) / (rows + 1), 0, 24);
        all.push({ rows, across, wide, tall, room, named, big, lines, lane: loose, high: room + label + loose });
      }
    const best = Math.max(...all.map(({ tall }) => tall));
    // of nearly the same size, the one with the most room for the next block
    return all.filter(({ tall }) => tall > 0.96 * best).sort((one, other) => places(other) - places(one))[0];
  };
  const found: Level[] = [];
  for (const count of [8, 12, 16, 24, 32, 48, 64, 96, 128]) {
    if (found.some((level) => places(level) >= count)) continue;
    const before = found.at(-1)?.tall ?? largest; // more blocks are never larger
    const [named, bare] = [tries(true, count, before), tries(false, count, before)];
    // names give way where they would cost too much of the gear
    const level = named && named.tall * 1.4 > bare.tall ? named : bare;
    if (level) found.push(level);
  }
  return found;
}

/** Where a piece of gear hangs on the cable by its jacks, whatever hangs beside it. */
function hung(face: Face, { wide, tall, room }: Level, frame: number) {
  const { width, height, jack = height / 2 } = front(face);
  const [cable, at] = [over * room, jack / height];
  const high = Math.min(tall, ((wide - frame) * height) / width, cable / at, (room - cable) / (1 - at));
  return { high, wide: (high * width) / height, down: cable - high * at };
}

/**
 * The whole chain at once, in rows as people read: from left to right, and on in the next row once one is full. Tap a
 * block, or hold it: to move it, to drop it where it goes away, or for what else can be done with it.
 */
export function Grid(properties: { choose: (block: Block) => void; menu: (block: Block) => Action[] }) {
  /** Whether the page has the controls of a block below the chain. */
  const shared = () => wide() && !live();
  const [room, setRoom] = createSignal<Room>({ width: 0, height: 0, line: 13 }); // more with large text
  let area!: HTMLDivElement;
  let sample!: HTMLSpanElement;
  onMount(() => {
    const measure = () =>
      setRoom((last) => {
        const line = Number.parseFloat(getComputedStyle(area).paddingBottom); // for what is said under the chain
        const next = {
          width: area.clientWidth,
          height: area.clientHeight - line - (shared() ? 2 * margin : 0),
          line: sample.offsetHeight,
        };
        return next.width === last.width && next.height === last.height && next.line === last.line ? last : next;
      });
    measure();
    createEffect(on(shared, measure, { defer: true }));
    const watch = new ResizeObserver(measure);
    watch.observe(area);
    watch.observe(sample);
    onCleanup(() => watch.disconnect());
  });
  const ghost = -1; // stands for the block that comes
  /** The blocks, and a place for the one that the pedal puts among them. */
  const items = createMemo(() => {
    const all = chain.map((block) => block.id);
    const place = coming()?.place;
    if (place !== undefined) all.splice(place, 0, ghost);
    return all;
  });
  const sizes = createMemo(() => levels(room(), live() ? 8 : 0, shared()));
  const layout = createMemo<Level>(() => {
    const all = sizes();
    return (
      all.find((level) => places(level) >= items().length) ??
      all.at(-1) ?? {
        ...{ rows: 1, across: 8, wide: touch, tall: touch, room: touch },
        ...{ named: false, big: false, lines: 1, lane: 14, high: 60 },
      }
    );
  });
  // with another size everything is at its new place at once, instead of sliding over each other
  const [settled, setSettled] = createSignal(true);
  createComputed(
    on(
      layout,
      () => {
        setSettled(false);
        requestAnimationFrame(() => requestAnimationFrame(() => setSettled(true)));
      },
      { defer: true },
    ),
  );
  const rows = () => Math.max(1, Math.ceil(items().length / layout().across));
  /** A single row stands in the middle. Of several each begins at the left, and all but the last are full. */
  const start = () => (rows() > 1 ? side(room().width) : (room().width - items().length * layout().wide) / 2);
  const at = (place: number) => {
    const { across, wide, high } = layout();
    return { x: start() + (place % across) * wide, y: Math.floor(place / across) * high };
  };
  const pen = document.createElement("canvas").getContext("2d");
  const label = () => layout().wide - (shared() ? 9 : 2);
  /** A name whose longest word has no room is a little smaller, or all of it on the only line. */
  const fit = (name: string) => {
    if (!pen || !room().width) return 1;
    pen.font = getComputedStyle(sample).font;
    const size = (text: string) => label() / (pen.measureText(text).width * (layout().big ? 1.25 : 1) + 2);
    const whole = layout().lines === 1 ? size(name) : 0;
    return Math.min(1, whole > 0.8 ? whole : Math.max(0.7, Math.min(...name.split(" ").map(size))));
  };
  const find = (id: number) => chain.find((block) => block.id === id);
  const sorting = createSorting({
    items,
    at,
    away: {
      over: ({ y }) => y > area.getBoundingClientRect().bottom,
      drop: (id) => {
        const block = find(id);
        return block && remove(block);
      },
    },
    held: (id, at) => {
      const block = find(id);
      if (!block) return;
      if (shared()) setChosen(id);
      setMenu({ block, at });
    },
    menu: (id, at) => {
      const block = find(id);
      if (!block) return;
      if (shared()) setChosen(id);
      offer(block, at);
    },
    nearest: ({ x, y }) => {
      const { across, wide, high } = layout();
      const row = limit(Math.round(y / high), 0, rows() - 1);
      const column = limit(Math.round((x - start()) / wide), 0, across - 1);
      return limit(row * across + column, 0, items().length - 1);
    },
    drop: async (from, to) => {
      if (!(await move(items()[from], to))) return;
      setKnown();
      if (chain[to]) await news(rigState);
    },
  });
  /** What can be done with the block that a finger holds. It can be chosen from once the finger is up. */
  const [menu, setMenu] = createSignal<{ block: Block; at: DOMRect }>();
  const offer = (block: Block, at: DOMRect) => ask(called(block), properties.menu(block), undefined, { at });
  createEffect(() => sorting.moved() && setMenu());
  createEffect(
    on(sorting.lifted, (now, before) => {
      const open = menu();
      if (now?.loose || !before || !open) return;
      setMenu();
      offer(open.block, open.at);
    }),
  );
  /** From the guitar at the left to the end at the right. It turns only at the end of a row, to get to the next. */
  const cable = () => {
    const { high, lane, room: above } = layout();
    const { width } = room();
    const line = over * above;
    let path = `M0 ${line}`;
    for (let row = 1; row < rows(); row++) {
      const between = row * high - lane / 2;
      path += `H${width - 14}q6 0 6 6V${between - 6}q0 6 -6 6H14q-6 0 -6 6V${row * high + line - 6}q0 6 6 6`;
    }
    return `${path}H${width}`;
  };
  const arriving = () => {
    const { kind = "", file = "", box } = coming() ?? {};
    return appearance({ kind, file, box });
  };
  /** How far the gear is from its neighbors, with room for the frame of the chosen one. */
  const apart = () => (shared() ? 14 : 8);
  const place = (item: number, look: Face) => {
    const { wide, high, lane } = layout();
    const { high: tall, wide: across, down } = hung(look, layout(), apart());
    return {
      width: `${wide}px`,
      height: `${high - lane}px`,
      transform: `translate(${sorting.spot(item).x}px, ${sorting.spot(item).y}px)`,
      "--down": `${down}px`,
      "--tall": `${tall}px`,
      "--wide": `${across}px`,
      "--rest": `${layout().room - down - tall}px`,
    };
  };
  const Name = (properties: { text: string }) => (
    <Show when={layout().named}>
      <span
        class="short"
        classList={{ big: layout().big }}
        style={{
          "--lines": layout().lines,
          "max-width": `${label() / fit(properties.text)}px`,
          zoom: fit(properties.text),
        }}
      >
        {bound(properties.text)}
      </span>
    </Show>
  );
  let touched = false;
  const tile = (block: Block) => {
    if (!live()) return { ...sorting.hand(block.id), onClick: () => sorting.tapped() && properties.choose(block) };
    return {
      // like a foot switch, at once
      onPointerDown: () => {
        touched = true;
        properties.choose(block);
      },
      // from a keyboard or a screen reader
      onClick: () => {
        if (!touched) properties.choose(block);
        touched = false;
      },
    };
  };
  return (
    <>
      <div class="blocks" classList={{ moving: !!sorting.lifted(), settled: settled() }} ref={area}>
        <span class="sample" ref={sample} aria-hidden="true">
          A
        </span>
        <div class="run" style={{ height: `${rows() * layout().high - layout().lane}px` }}>
          <svg aria-hidden="true">
            <path d={cable()} />
          </svg>
          <For each={room().width ? chain : []}>
            {(block) => (
              <button
                type="button"
                class="tile"
                classList={{
                  off: !block.on || silent(block),
                  loose: sorting.lifted()?.item === block.id && sorting.lifted()?.loose,
                  coming: coming()?.replace === block.id || going().includes(block.id),
                }}
                style={place(block.id, face(block))}
                aria-label={called(block)}
                aria-pressed={live() ? block.on : undefined}
                aria-current={shared() && chosen() === block.id}
                on:touchmove={{ passive: false, handleEvent: sorting.guard }}
                {...tile(block)}
              >
                <span class="hold">
                  <Look block={block} />
                  <i class="rest" />
                  <Show when={live()}>
                    <i class="lamp" />
                  </Show>
                  <Name text={called(block)} />
                  <Show when={layout().named && silent(block)}>
                    <small>No tone</small>
                  </Show>
                </span>
              </button>
            )}
          </For>
          <Show when={items().includes(ghost)}>
            <div class="tile coming" style={place(ghost, arriving())} role="status" aria-label="Adding">
              <span class="hold">
                <Gear {...arriving()} />
                <i class="rest" />
                <Name text={titled(coming() ?? { kind: "", file: "" })} />
              </span>
            </div>
          </Show>
        </div>
      </div>
      <Show when={sorting.lifted()?.loose}>
        <div class="bin" classList={{ aimed: sorting.out() }}>
          <Icon name="trash" />
          {sorting.out() ? "Let go to remove" : "Drop here to remove"}
        </div>
      </Show>
      <Show when={menu()}>
        {(menu) => (
          <Portal>
            <Menu title={called(menu().block)} actions={properties.menu(menu().block)} at={menu().at} />
          </Portal>
        )}
      </Show>
    </>
  );
}
