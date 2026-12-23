import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Portal } from "solid-js/web";
import { type Face, front, Gear, ready } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, live, wide } from "./layers";
import { appearance, called, face, Look, plays, silent, titled } from "./look";
import { type Action, ask, Menu } from "./parts";
import { clear, type Level, levels, over, side } from "./sizes";
import { createSorting, news } from "./sorting";
import { rigState } from "./state";
import { chosen, coming, going, move, remove, setChosen, setKnown } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const margin = 8; // around the chain

/** Where a piece of gear hangs on the cable by its jacks, whatever hangs beside it. */
function hung(face: Face, { broad, tall, room }: Level) {
  const { width, height, jack = height / 2 } = front(face);
  const [cable, at] = [over * room, jack / height];
  const high = Math.min(tall, (broad * height) / width, cable / at, (room - cable) / (1 - at));
  return { high, wide: (high * width) / height, down: cable - high * at };
}

/**
 * The whole chain at once, in rows as people read: from left to right, and on in the next row once one is full. Tap a
 * block, or hold it: to move it, to drop it where it goes away, or for what else can be done with it.
 */
export function Grid(properties: { choose: (block: Block) => void; menu: (block: Block) => Action[] }) {
  /** Whether the page has the controls of a block below the chain. */
  const shared = () => wide() && !live();
  const [room, setRoom] = createSignal({ width: 0, height: 0, line: 13 }); // more with large text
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
    // before anything shows, once all around it has its new size
    createEffect(on([shared, live], () => queueMicrotask(measure), { defer: true }));
    const watch = new ResizeObserver(measure);
    watch.observe(area);
    watch.observe(sample);
    onCleanup(() => watch.disconnect());
  });
  const [late, setLate] = createSignal(false); // the pictures
  const whole = createMemo(() => !chain.map((block) => ready(face(block))).includes(false));
  createEffect(() => {
    setLate(false);
    if (whole()) return;
    const timer = setTimeout(() => setLate(true), 1000);
    onCleanup(() => clearTimeout(timer));
  });
  /** The blocks that show: those from before stay until all pictures of the next ones are there. */
  const shown = createMemo<Block[]>((last) => (whole() || late() ? [...chain] : last), []);
  const ghost = -1; // stands for the block that comes
  /** The blocks, and a place for the one that the pedal puts among them. */
  const items = createMemo(() => {
    const all = shown().map((block) => block.id);
    const place = coming()?.place;
    if (place !== undefined) all.splice(place, 0, ghost);
    return all;
  });
  const sizes = createMemo(() => levels({ ...room(), lamp: live() ? 11 : 0, framed: shared() }));
  const layout = createMemo<Level>(
    () =>
      sizes()(items().length) ?? {
        ...{ rows: 1, across: 8, wide: 44, tall: 44, broad: 44, room: 44 },
        ...{ lines: 0, letters: 1, lane: 14, high: 60 },
      },
  );
  const rows = () => Math.max(1, Math.ceil(items().length / layout().across));
  /**
   * The first row keeps its place at the top, and more of them come below it. Only while the feet play, a single one
   * stands in the middle of a low and wide room.
   */
  const top = () => {
    const { width, height } = room();
    const { high, lane } = layout();
    const low = live() && rows() === 1 && width > 2 * height;
    return (low ? Math.max(0, (height - high + lane) / 2) : 0) + (shared() ? margin : 0);
  };
  /** A single row stands in the middle. Of several each begins at the left, and all but the last are full. */
  const start = () => (rows() > 1 ? side(room().width) : (room().width - items().length * layout().wide) / 2);
  const at = (place: number) => {
    const { across, wide, high } = layout();
    return { x: start() + (place % across) * wide, y: Math.floor(place / across) * high };
  };
  const pen = document.createElement("canvas").getContext("2d");
  const label = () => layout().wide - clear(shared());
  /** A browser draws none smaller than 9 points. */
  const smallest = () => 9 / Number.parseFloat(getComputedStyle(sample).fontSize);
  /** How large the letters of a name are, if all of it has room: smaller ones, down to what can still be read. */
  const letters = (name: string) => {
    const { letters: usual, lines } = layout();
    if (!pen || !room().width) return usual;
    pen.font = getComputedStyle(sample).font;
    const fits = (size: number) => {
      const wide = label() / size - 2;
      const words = bound(name)
        .split(" ")
        .map((word) => pen.measureText(word).width);
      const space = pen.measureText(" ").width;
      let [used, line] = [1, -space];
      for (const word of words) {
        if (word > wide) return false;
        line += space + word;
        if (line > wide) [used, line] = [used + 1, word];
      }
      return used <= lines;
    };
    return [1, 0.95, 0.9, 0.85, 0.8, 0.75, 0.7].map((part) => Math.max(smallest(), part * usual)).find(fits);
  };
  /** The name, or the words that tell what it is where there is no room for all: "Compressor", but not "Amp". */
  const brief = (name: string): string => {
    const words = name.split(" ");
    if (letters(name) || words.length < 2) return name;
    return brief((words.at(-1) === "Amp" ? words.slice(0, -1) : words.slice(1)).join(" "));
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
  // others make room for what is moved. Whatever else changes is at its place at once
  const [gliding, setGliding] = createSignal(false);
  createEffect(() => {
    if (sorting.lifted()) return setGliding(true);
    const timer = setTimeout(() => setGliding(false), 200);
    onCleanup(() => clearTimeout(timer));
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
  /** The names of a row stand under the lowest gear in it. */
  const lowest = createMemo(() => {
    const rows: number[] = [];
    const add = (item: number, look: Face) => {
      const row = Math.floor(sorting.place(item) / layout().across);
      const { high, down } = hung(look, layout());
      rows[row] = Math.max(rows[row] ?? 0, high + down);
    };
    for (const block of shown()) add(block.id, face(block));
    if (items().includes(ghost)) add(ghost, arriving());
    return rows;
  });
  const place = (item: number, look: Face) => {
    const { wide, high, lane, across: most } = layout();
    const { high: tall, wide: across, down } = hung(look, layout());
    return {
      width: `${wide}px`,
      height: `${high - lane}px`,
      transform: `translate(${sorting.spot(item).x}px, ${sorting.spot(item).y}px)`,
      "--down": `${down}px`,
      "--tall": `${tall}px`,
      "--wide": `${across}px`,
      "--rest": `${lowest()[Math.floor(sorting.place(item) / most)] - down - tall}px`,
    };
  };
  /** The name under the gear. Where there is no room for it, it shows while a mouse is over the gear. */
  const Name = (properties: { text: string; whole?: boolean }) => {
    const text = () => (layout().lines && !properties.whole ? brief(properties.text) : properties.text);
    const zoom = () => letters(text()) ?? smallest();
    return (
      <span
        class="short"
        classList={{ peek: !layout().lines }}
        style={
          layout().lines ? { "--lines": layout().lines, "max-width": `${label() / zoom()}px`, zoom: zoom() } : undefined
        }
      >
        {bound(text())}
      </span>
    );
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
      <div class="blocks" classList={{ moving: !!sorting.lifted(), gliding: gliding() }} ref={area}>
        <span class="sample" ref={sample} aria-hidden="true">
          A
        </span>
        <div
          class="run"
          style={{
            height: `${rows() * layout().high - layout().lane}px`,
            "margin-top": `${top()}px`,
          }}
        >
          <svg aria-hidden="true">
            <path d={cable()} />
          </svg>
          <For each={room().width ? shown() : []}>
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
                  <Name text={called(block)} whole={!!plays(block)} />
                  <Show when={silent(block)}>
                    <small>{layout().wide > 66 ? "No tone" : "!"}</small>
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
        <div class="bin" classList={{ aimed: sorting.out() }} />
        {/* Over what is dragged */}
        <p class="bin-words" classList={{ aimed: sorting.out() }}>
          <Icon name="trash" />
          {sorting.out() ? "Let go to remove" : "Drop here to remove"}
        </p>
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
