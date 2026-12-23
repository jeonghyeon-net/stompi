import { createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { front, Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { bound, live } from "./layers";
import { appearance, called, face, Look } from "./look";
import { createSorting, news } from "./sorting";
import { act, rig, rigState } from "./state";
import { coming, fresh, going } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const smallest = 13; // points of a line of the smallest text
const chrome = 290; // points that the bars above and below the gear take, more or less

type Room = { width: number; height: number; line: number };
/** How wide the names need to be: for the longest word, and for all of them on two lines, and on one. */
type Words = { word: number; half: number; whole: number };

/**
 * The rows that make the gear largest while all of it is in sight: as full as each other. Names stand below on up to
 * three lines, from one block to as many as leave the gear large enough, and the same while the feet play. The lamps
 * for them take a little room under the gear.
 */
function arrange(blocks: number, { width, height: room, line }: Room, { word, half, whole }: Words) {
  const tries = (count: number, height: number, name: number, lamp: number) => {
    const side = width < 360 ? 6 : 16;
    const narrow = name ? limit(word, 4 * line, 7.5 * line) * name + 6 : touch;
    const inner = width - 2 * side;
    const most = limit(Math.floor(inner / narrow), 1, count || 1);
    return Array.from({ length: most }, (_, index) => index + 1)
      .filter((across) => across > 1 || most < 2)
      .map((across) => {
        const rows = Math.ceil(count / across);
        const wide = inner / across;
        const big = wide > 150;
        const size = name * (big ? 1.25 : 1);
        const lines = [whole, half].findIndex((long) => long * size < wide - 5) + 1 || 3;
        const label = (name ? lines * line * size + 8 : 0) + lamp;
        const gap = Math.min(name ? 16 : 10, height / rows / 10);
        const tall = Math.min(height / rows - label - gap, inner * 0.8, height * 0.6);
        const high = Math.min(tall + lamp, (wide - 8) * usual); // the same rows with lamps and without
        return { side, rows, wide, big, name, lines, label, gap, tall: Math.min(tall, (wide - 8) * 1.45), high };
      })
      .reduce((best, next) => (next.high > best.high + 1 ? next : best));
  };
  // large text is a little smaller before it goes
  const sizes = [1, limit(smallest / line, 0.75, 1)];
  const legible = (count: number) => {
    const high = (name: number) => tries(count, innerHeight - chrome, name, 0).high;
    return sizes.find((size) => high(size) >= Math.max(32, 0.6 * high(0)));
  };
  const all = Array.from({ length: blocks }, (_, index) => legible(index + 1));
  const name = all.every(Boolean) ? (all.at(-1) ?? 1) : 0;
  const best = tries(blocks, room, name, live() ? 8 : 0);
  return { ...best, high: best.tall + best.label + best.gap };
}

/** The whole chain at once, in rows as people read. Tap a block, or hold it to move it. */
export function Grid(properties: { choose: (block: Block) => void; moved: () => void }) {
  const [room, setRoom] = createSignal<Room>({ width: 0, height: 0, line: 13 }); // more with large text
  let area!: HTMLDivElement;
  let sample!: HTMLSpanElement;
  onMount(() => {
    const measure = () => setRoom({ width: area.clientWidth, height: area.clientHeight, line: sample.offsetHeight });
    measure();
    const watch = new ResizeObserver(() => requestAnimationFrame(measure));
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
  const pen = document.createElement("canvas").getContext("2d");
  const long = createMemo((): Words => {
    if (!pen || !room().width) return { word: 0, half: 0, whole: 0 };
    pen.font = getComputedStyle(sample).font;
    const wide = (text: string) => pen.measureText(text).width;
    const names = chain.map((block) => {
      const words = called(block).split(" ");
      const halves = words.map((_, end) =>
        Math.max(wide(words.slice(0, end + 1).join(" ")), wide(words.slice(end + 1).join(" "))),
      );
      return {
        word: Math.max(...words.map(wide)),
        half: Math.min(...halves),
        whole: wide(called(block)),
      };
    });
    const most = (of: keyof Words) => Math.max(0, ...names.map((name) => name[of]));
    return { word: most("word"), half: most("half"), whole: most("whole") };
  });
  const layout = createMemo(() => arrange(items().length, room(), long()));
  /** The first rows have one more, when they cannot all be as full. */
  const spots = createMemo(() => {
    const { rows, wide, high } = layout();
    const [least, more] = [Math.floor(items().length / rows), items().length % rows];
    return Array.from({ length: rows }, (_, row) =>
      Array.from({ length: least + +(row < more) }, (_, column) => ({
        x: room().width / 2 + (column - (least + +(row < more)) / 2) * wide,
        y: row * high,
      })),
    );
  });
  const sorting = createSorting({
    items,
    at: (place) => spots().flat()[place] ?? { x: 0, y: 0 },
    nearest: ({ x, y }) => {
      const row = limit(Math.round(y / layout().high), 0, layout().rows - 1);
      const before = spots().slice(0, row).flat().length;
      const inside = spots()[row];
      return before + limit(Math.round((x - inside[0].x) / layout().wide), 0, inside.length - 1);
    },
    drop: async (from, to) => {
      if (!(await act(() => rig.move({ id: items()[from], place: to })))) return;
      properties.moved();
      if (chain[to]) await news(rigState);
    },
  });
  /** It comes from the guitar at the left, goes through the jacks of the gear, and leaves at the right. */
  const cable = () => {
    const { rows, high, wide, tall, gap } = layout();
    const { width } = room();
    const plugs = items().map((id) => {
      const block = chain.find((block) => block.id === id);
      const seen = front(block ? face(block) : arriving());
      const drawn = Math.min(tall, ((wide - 8) * seen.height) / seen.width);
      return {
        half: Math.min(wide - 8, (tall * seen.width) / seen.height) / 2 - 4,
        top: tall - drawn,
        jack: seen.jack === undefined ? undefined : tall - drawn * (1 - seen.jack / seen.height),
      };
    });
    let path = "";
    let place = 0;
    for (const [row, line] of spots().entries()) {
      const first = plugs.slice(place, place + line.length).find(({ jack }) => jack)?.jack ?? tall * 0.6;
      let last = { x: 0, y: row * high + first };
      path += row ? `V${last.y - 6}q0 6 6 6` : `M0 ${last.y}`;
      for (const spot of line) {
        const { half, top, jack } = plugs[place++];
        // what has no jack hides the cable, wherever it goes
        const y = row * high + (jack ?? Math.max(last.y - row * high, top + 12));
        const middle = spot.x + wide / 2;
        const from = Math.max(last.x, 14);
        const bend = (from + middle - half) / 2;
        path += y === last.y ? `H${middle}` : `H${from}C${bend} ${last.y} ${bend} ${y} ${middle - half} ${y}H${middle}`;
        last = { x: middle + half, y };
      }
      if (row === rows - 1) break;
      const between = (row + 1) * high - gap / 2;
      path += `H${width - 14}q6 0 6 6V${between - 6}q0 6 -6 6H14q-6 0 -6 6`;
    }
    return `${path}H${width}`;
  };
  const arriving = () => {
    const { kind = "", file = "", box } = coming() ?? {};
    return appearance({ kind, file, box });
  };
  const place = (item: number) => ({
    width: `${layout().wide}px`,
    height: `${layout().high}px`,
    transform: `translate(${sorting.spot(item).x}px, ${sorting.spot(item).y}px)`,
    "--tall": `${layout().tall}px`,
  });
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
    <div class="blocks" classList={{ moving: !!sorting.lifted() }} ref={area}>
      <span class="sample" ref={sample} aria-hidden="true">
        A
      </span>
      <div class="run" style={{ height: `${layout().rows * layout().high}px` }}>
        <svg aria-hidden="true">
          <path d={cable()} />
        </svg>
        <For each={room().width ? chain : []}>
          {(block) => (
            <button
              type="button"
              class="tile"
              classList={{
                off: !block.on,
                loose: sorting.lifted()?.item === block.id && sorting.lifted()?.loose,
                fresh: fresh() === block.id,
                coming: coming()?.replace === block.id || going().includes(block.id),
              }}
              style={place(block.id)}
              aria-label={called(block)}
              aria-pressed={live() ? block.on : undefined}
              on:touchmove={{ passive: false, handleEvent: sorting.guard }}
              {...tile(block)}
            >
              <Look block={block} />
              <Show when={live()}>
                <i class="lamp" />
              </Show>
              <Show when={layout().name}>
                <span
                  class="short"
                  classList={{ big: layout().big }}
                  style={{ "--lines": layout().lines, zoom: layout().name }}
                >
                  {bound(called(block))}
                </span>
              </Show>
            </button>
          )}
        </For>
        <Show when={items().includes(ghost)}>
          <div class="tile coming" style={place(ghost)} role="status" aria-label="Adding">
            <Gear {...arriving()} />
          </div>
        </Show>
      </div>
    </div>
  );
}
