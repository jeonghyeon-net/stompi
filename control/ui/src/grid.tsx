import { createEffect, createMemo, createSignal, For, on, onCleanup, onMount, Show } from "solid-js";
import { Portal } from "solid-js/web";
import { type Face, front, Gear, ready } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { bound, live, wide } from "./layers";
import { appearance, called, face, Look, silent, titled } from "./look";
import { brief } from "./names";
import { type Action, ask, Menu } from "./parts";
import { clear, type Level, lamp, levels, over, side } from "./sizes";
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
  let whole!: HTMLElement; // as large as the chain can become
  let sample!: HTMLSpanElement;
  onMount(() => {
    const measure = () =>
      setRoom((last) => {
        const line = Number.parseFloat(getComputedStyle(area).paddingBottom); // for what is said under the chain
        const next = {
          width: whole.clientWidth,
          height: whole.clientHeight - line - (shared() ? 2 * margin : 0),
          line: sample.offsetHeight,
        };
        return next.width === last.width && next.height === last.height && next.line === last.line ? last : next;
      });
    measure();
    // before anything shows, once all around it has its new size
    createEffect(on([shared, live], () => queueMicrotask(measure), { defer: true }));
    const watch = new ResizeObserver(measure);
    watch.observe(whole);
    watch.observe(sample);
    onCleanup(() => watch.disconnect());
  });
  const [late, setLate] = createSignal(false); // the pictures
  const complete = createMemo(() => !chain.map((block) => ready(face(block))).includes(false));
  createEffect(() => {
    setLate(false);
    if (complete()) return;
    const timer = setTimeout(() => setLate(true), 1000);
    onCleanup(() => clearTimeout(timer));
  });
  /** The blocks that show: those from before stay until all pictures of the next ones are there. */
  const shown = createMemo<Block[]>((last) => (complete() || late() ? [...chain] : last), []);
  const ghost = -1; // stands for the block that comes
  /** The blocks, and a place for the one that the pedal puts among them. */
  const items = createMemo(() => {
    const all = shown().map((block) => block.id);
    const place = coming()?.place;
    if (place !== undefined) all.splice(place, 0, ghost);
    return all;
  });
  const sizes = createMemo(() => levels({ ...room(), feet: live(), framed: shared() }));
  const layout = createMemo<Level>(
    () =>
      sizes()(items().length) ?? {
        ...{ rows: 1, across: 8, wide: 44, tall: 44, broad: 44, room: 44 },
        ...{ lines: 0, letters: 1, lane: 14, high: 60 },
      },
  );
  const rows = () => Math.max(1, Math.ceil(items().length / layout().across));
  const tall = () => rows() * layout().high - layout().lane;
  /** A single row stands in the middle. Of several each begins at the left, and all but the last are full. */
  const start = () => (rows() > 1 ? side(room().width) : (room().width - items().length * layout().wide) / 2);
  const at = (place: number) => {
    const { across, wide, high } = layout();
    return { x: start() + (place % across) * wide, y: Math.floor(place / across) * high };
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
      if (!sorting.moved()) setMenu({ block, at });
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
  /** The name under the gear. Where there is no room for it, it shows for the chosen block, and under a mouse. */
  const Name = (properties: { text: string }) => (
    <span
      class="short"
      classList={{ peek: !layout().lines }}
      style={
        layout().lines
          ? {
              "--lines": layout().lines,
              "max-width": `${(layout().wide - clear(shared())) / layout().letters}px`,
              zoom: layout().letters,
            }
          : undefined
      }
    >
      {bound(brief[properties.text] ?? properties.text)}
    </span>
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
      <div
        class="blocks"
        classList={{ moving: !!sorting.lifted(), gliding: gliding() }}
        style={{ "--chain": `${tall()}px`, "--lamp": `${lamp * layout().letters}px` }}
        ref={area}
      >
        <i class="extent" ref={whole} />
        <span class="sample" ref={sample} aria-hidden="true">
          A
        </span>
        <div class="run">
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
                  <Name text={called(block)} />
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
