import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Portal } from "solid-js/web";
import { type Face, fitting, Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, live, wide } from "./layers";
import { appearance, called, face, Look } from "./look";
import { type Action, ask, Menu } from "./parts";
import { createSorting, news } from "./sorting";
import { act, rig, rigState } from "./state";
import { chosen, coming, going, remove } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const touch = 44;
const usual = 1.2; // times as high as wide is most of the gear
const smallest = 13; // points of a line of the smallest text
const chrome = 290; // points that the bars above and below the gear take, more or less
const largest = 380; // points that the gear is high
const margin = 12; // around the chain

type Room = { width: number; height: number; line: number };
/** How wide the names need to be: for the longest word, and for all of them on two lines, and on one. */
type Words = { word: number; half: number; whole: number };

/**
 * The rows that make the gear largest while all of it is in sight: as full as each other. In a row the cable is one
 * straight line on which the gear hangs, and under that all the names stand on one line. They have up to three lines,
 * from one block to as many as leave the gear large enough, and the same while the feet play. The lamps for them take a
 * little room under the gear.
 */
function arrange(gear: Face[], { width, height: room, line }: Room, { word, half, whole }: Words) {
  const tries = (count: number, height: number, name: number, lamp: number) => {
    const side = width < 360 ? 6 : 16;
    const narrow = name ? limit(word, 4 * line, 7.5 * line) * name + 6 : touch;
    const inner = width - 2 * side;
    const most = limit(Math.floor(inner / narrow), 1, count || 1);
    return Array.from({ length: most }, (_, index) => index + 1)
      .filter((across) => across > 1 || most < 2)
      .map((across) => {
        const rows = Math.ceil(count / across);
        const wide = Math.min(inner / across, largest);
        const big = wide > 150;
        const size = name * (big ? 1.25 : 1);
        const lines = [whole, half].findIndex((long) => long * size < wide - 5) + 1 || 3;
        const label = (name ? lines * line * size + 8 : 0) + lamp;
        const gap = Math.min(name ? 16 : 10, height / rows / 10);
        const tall = Math.min(height / rows - label - gap, largest);
        const high = Math.min(tall + lamp, (wide - 8) * usual); // the same rows with lamps and without
        return { rows, wide, big, name, lines, label, gap, tall, high };
      })
      .reduce((best, next) => (next.high > best.high + 1 ? next : best));
  };
  // large text is a little smaller before it goes
  const sizes = [1, limit(smallest / line, 0.75, 1)];
  const legible = (count: number) => {
    const high = (name: number) => tries(count, wide() ? room : innerHeight - chrome, name, 0).high;
    return sizes.find((size) => high(size) >= Math.max(32, 0.6 * high(0)));
  };
  const all = gear.map((_, index) => legible(index + 1));
  const name = all.every(Boolean) ? (all.at(-1) ?? 1) : 0;
  const best = tries(gear.length, room, name, live() ? 8 : 0);
  const hung = fitting(gear, best.wide - 8, Math.min(1.45 * (best.wide - 8), 1.3 * best.tall), best.tall);
  return { ...best, hung, high: hung.high + best.label + best.gap };
}

/**
 * The whole chain at once, in rows as people read. Tap a block, or hold it: to move it, to drop it where it goes away,
 * or for what else can be done with it.
 */
export function Grid(properties: {
  choose: (block: Block) => void;
  moved: () => void;
  menu: (block: Block) => Action[];
}) {
  /** Whether the page has more below the chain, which then takes no more than it needs. */
  const shared = () => wide() && !live();
  const share = () => (chain.length > 20 ? 0.56 : innerHeight < 760 ? 0.4 : chain.length > 8 ? 0.5 : 0.46);
  const [room, setRoom] = createSignal<Room>({ width: 0, height: 0, line: 13 }); // more with large text
  let area!: HTMLDivElement;
  let sample!: HTMLSpanElement;
  onMount(() => {
    const page = area.parentElement as HTMLElement;
    const measure = () =>
      setRoom({
        width: area.clientWidth,
        height: shared() ? page.clientHeight * share() - 2 * margin : area.clientHeight,
        line: sample.offsetHeight,
      });
    measure();
    createEffect(on([shared, share], measure, { defer: true }));
    const watch = new ResizeObserver(() => requestAnimationFrame(measure));
    watch.observe(area);
    watch.observe(page);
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
  const looks = createMemo(() =>
    items().map((id) => {
      const block = chain.find((block) => block.id === id);
      return block ? face(block) : arriving();
    }),
  );
  const layout = createMemo(() => arrange(looks(), room(), long()));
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
    away: {
      over: ({ y }) => y > area.getBoundingClientRect().bottom,
      drop: (id) => {
        const block = chain.find((block) => block.id === id);
        properties.moved();
        return block && remove(block);
      },
    },
    held: (id, at) => {
      const block = chain.find((block) => block.id === id);
      if (block) setMenu({ block, at });
    },
    menu: (id, at) => {
      const block = chain.find((block) => block.id === id);
      if (block) offer(block, at);
    },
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
  /** What can be done with the block that a finger holds. It can be chosen from once the finger is up. */
  const [menu, setMenu] = createSignal<{ block: Block; at: DOMRect }>();
  const offer = (block: Block, at: DOMRect) => {
    properties.moved();
    ask(called(block), properties.menu(block), undefined, { at });
  };
  createEffect(() => sorting.moved() && setMenu());
  createEffect(
    on(sorting.lifted, (now, before) => {
      const open = menu();
      if (now?.loose || !before || !open) return;
      setMenu();
      offer(open.block, open.at);
    }),
  );
  /** From the guitar at the left to the end at the right. It turns only to get to the next row. */
  const cable = () => {
    const { rows, high, hung, gap } = layout();
    const { width } = room();
    let path = `M0 ${hung.cable}`;
    for (let row = 1; row < rows; row++) {
      const between = row * high - gap / 2;
      path += `H${width - 14}q6 0 6 6V${between - 6}q0 6 -6 6H14q-6 0 -6 6V${row * high + hung.cable - 6}q0 6 6 6`;
    }
    return `${path}H${width}`;
  };
  const arriving = () => {
    const { kind = "", file = "", box } = coming() ?? {};
    return appearance({ kind, file, box });
  };
  /** How far down the gear of each row reaches: the names stand right under that. */
  const feet = createMemo(() => {
    const { pieces } = layout().hung;
    let from = 0;
    return spots().flatMap((row) => {
      const mine = pieces.slice(from, from + row.length);
      from += row.length;
      const foot = Math.max(0, ...mine.map(({ down, high }) => down + high));
      return row.map(() => foot);
    });
  });
  const place = (item: number) => {
    const { hung, wide, high } = layout();
    const at = items().indexOf(item);
    const piece = hung.pieces[at] ?? { high: 0, down: 0 };
    return {
      width: `${wide}px`,
      height: `${high}px`,
      transform: `translate(${sorting.spot(item).x}px, ${sorting.spot(item).y}px)`,
      "--down": `${piece.down}px`,
      "--tall": `${piece.high}px`,
      "--rest": `${(feet()[at] ?? hung.high) - piece.down - piece.high}px`,
    };
  };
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
      <div
        class="blocks"
        classList={{ moving: !!sorting.lifted() }}
        style={{ height: shared() ? `${layout().rows * layout().high + 2 * margin}px` : undefined }}
        ref={area}
      >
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
                  coming: coming()?.replace === block.id || going().includes(block.id),
                }}
                style={place(block.id)}
                aria-label={called(block)}
                aria-pressed={live() ? block.on : undefined}
                aria-current={wide() && !live() && chosen() === block.id}
                on:touchmove={{ passive: false, handleEvent: sorting.guard }}
                {...tile(block)}
              >
                <Look block={block} />
                <i class="rest" />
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
      <Show when={sorting.lifted()?.loose}>
        <div class="bin" classList={{ over: sorting.out() }}>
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
