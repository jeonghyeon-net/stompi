import { createMemo, createSignal, For, Index, Show, untrack } from "solid-js";
import { faceOf, jack, Mini } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./parts";
import { act, kind, rig, say } from "./state";
import { chain, knock } from "./turn";
import "./chain.css";

type Place = { x: number; y: number; width: number; row: number };
type Size = { tall: number; gap: number; edge: number; width?: number };
type Touch = PointerEvent & { currentTarget: HTMLElement };

/** Where the blocks are on the cable, in a line or, with a width, in rows; and the middles of the gaps. */
function arrange(widths: number[], { tall, gap, edge, width = Infinity }: Size) {
  const places: Place[] = [];
  const pitch = tall + 70;
  const middle = (row: number) => row * pitch + tall * jack;
  let [x, row] = [58, 0];
  const makeRoom = (wide: number) => {
    if (x + wide > width - edge && x > edge) [x, row] = [edge, row + 1];
  };
  for (const wide of widths) {
    makeRoom(wide);
    places.push({ x, y: row * pitch, width: wide, row });
    x += wide + gap;
  }
  makeRoom(20); // for the way out
  const end = { x: x - gap, y: middle(row), row };
  const gaps = [...places, end].map((place, index) => {
    const before = places[index - 1]?.row ?? 0;
    if (before !== place.row) return { x: width / 2, y: place.row * pitch - 28 };
    return { x: index === places.length ? place.x + gap / 2 : place.x - gap / 2, y: middle(place.row) };
  });
  return { places, gaps, end, middle, pitch, rows: row + 1, length: x - gap + 58 };
}

/** The cable through all rows. */
function cable({ middle, rows, pitch, end }: ReturnType<typeof arrange>, width: number) {
  let path = `M0 ${middle(0)}`;
  for (let row = 1; row < rows; row++) {
    const between = row * pitch - 28;
    path += `H${width - 24}q12 0 12 12V${between - 12}q0 12 -12 12H24q-12 0 -12 12V${middle(row) - 12}q0 12 12 12`;
  }
  return `${path}H${end.x + 40}`;
}

const title = (block?: Block) => kind(block?.kind ?? "")?.title ?? block?.kind ?? "";

/** The chain with its small gear: tap to choose, hold to move, + to add between. */
export function Chain(properties: {
  tall: number;
  width: number;
  wrap?: boolean;
  chosen?: number;
  choose: (id: number) => void;
  add: (place: number) => void;
  levels: () => void;
  pull?: () => void;
  ref?: (scroller: HTMLElement, middle: (place: number) => number) => void;
}) {
  type Lifted = { id: number; to: number; x: number; y: number; loose: boolean; out: boolean };
  const [lifted, setLifted] = createSignal<Lifted>();
  let scroller!: HTMLDivElement;
  const size = (): Size =>
    properties.wrap
      ? { tall: properties.tall, gap: 34, edge: 38, width: properties.width }
      : { tall: properties.tall, gap: 34, edge: 0 };
  const widthOf = (block: Block) => {
    const known = kind(block.kind);
    if (!known) return properties.tall * 0.7;
    const face = faceOf(known);
    return Math.min(properties.tall * 1.05, (face.width / face.height) * properties.tall);
  };
  const slot = createMemo(() => {
    const now = lifted();
    return now && `${now.id} ${now.to} ${now.out}`;
  });
  const order = createMemo(() => {
    const now = slot() && untrack(lifted);
    if (!now) return [...chain];
    const rest = chain.filter((block) => block.id !== now.id);
    const block = chain.find((block) => block.id === now.id);
    if (block && !now.out) rest.splice(now.to, 0, block);
    return rest;
  });
  const layout = createMemo(() => arrange(order().map(widthOf), size()));
  const placeOf = (block: Block): Place | undefined => layout().places[order().indexOf(block)];

  const middle = (index: number) => {
    const place = layout().places[index];
    return place ? place.x + place.width / 2 : 0;
  };

  let holding = 0;
  let start = { x: 0, y: 0, scroll: 0, place: { x: 0, y: 0 } };
  let finger = { x: 0, y: 0 };
  let moved = false;
  const scrolled = () => (properties.wrap ? scroller.scrollTop : scroller.scrollLeft);

  const lift = (block: Block, pointer: number, element: HTMLElement) => {
    const place = placeOf(block);
    if (!place) return;
    element.setPointerCapture(pointer);
    knock(20);
    start.place = place;
    setLifted({ id: block.id, to: chain.indexOf(block), x: place.x, y: place.y, loose: true, out: false });
    requestAnimationFrame(pushOn);
  };
  /** Scrolls while the finger is near an edge. */
  const pushOn = () => {
    if (!lifted()?.loose) return;
    const area = scroller.getBoundingClientRect();
    const [along, low, high] = properties.wrap
      ? [finger.y, area.top, area.bottom - 60]
      : [finger.x, area.left, area.right];
    const push = along < low + 40 ? -6 : along > high - 40 ? 6 : 0;
    if (push) {
      scroller.scrollBy(properties.wrap ? { top: push } : { left: push });
      follow();
    }
    requestAnimationFrame(pushOn);
  };
  /** Keeps the lifted gear under the finger. */
  const follow = () => {
    const now = lifted();
    const block = chain.find((block) => block.id === now?.id);
    if (!now?.loose || !block) return;
    const past = scrolled() - start.scroll;
    const x = start.place.x + finger.x - start.x + (properties.wrap ? 0 : past);
    const y = start.place.y + finger.y - start.y + (properties.wrap ? past : 0);
    const rest = chain.filter((block) => block.id !== now.id).map(widthOf);
    let [to, best] = [0, Infinity];
    for (let index = 0; index <= rest.length; index++) {
      const place = arrange([...rest.slice(0, index), widthOf(block), ...rest.slice(index)], size()).places[index];
      const far = Math.hypot(place.x - x, (place.y - y) * 1.5);
      if (far < best) [to, best] = [index, far];
    }
    const out = !!properties.wrap && finger.y > scroller.getBoundingClientRect().bottom - 40;
    if (to !== now.to || out !== now.out) knock(5);
    setLifted({ ...now, x, y, to, out });
  };
  const drop = async () => {
    const now = lifted();
    if (!now?.loose) return;
    const { id, to } = now;
    setLifted({ ...now, loose: false }); // it stays there until the pedal says so
    if (now.out) {
      if (await act(() => rig.remove({ id }))) say("Removed from the board.");
    } else if (chain[to]?.id !== id) {
      await act(() => rig.move({ id, place: to }));
      await new Promise((done) => setTimeout(done, 150));
    }
    setLifted();
  };
  const hand = (block: Block) => ({
    onPointerDown: (event: Touch) => {
      const { currentTarget, pointerId, clientX: x, clientY: y } = event;
      if (lifted()) return;
      start = { ...start, x, y, scroll: scrolled() };
      finger = { x, y };
      moved = false;
      clearTimeout(holding);
      holding = setTimeout(() => lift(block, pointerId, currentTarget), 280);
    },
    onPointerMove: (event: PointerEvent) => {
      finger = { x: event.clientX, y: event.clientY };
      if (lifted()) follow();
      else if (Math.hypot(finger.x - start.x, finger.y - start.y) > 9) {
        moved = true;
        clearTimeout(holding);
      }
    },
    onPointerUp: () => {
      clearTimeout(holding);
      if (lifted()) drop();
      else if (!moved) properties.choose(block.id);
    },
    onPointerCancel: () => {
      clearTimeout(holding);
      moved = true;
      if (lifted()?.loose) setLifted();
    },
    onContextMenu: (event: Event) => event.preventDefault(),
  });
  let pulled = 0;
  return (
    <>
      <div
        class={properties.wrap ? "chain wrapped" : "chain straight"}
        ref={(element) => {
          scroller = element;
          element.addEventListener("touchmove", (event) => lifted()?.loose && event.preventDefault(), {
            passive: false,
          });
          properties.ref?.(element, middle);
        }}
        onPointerDown={(event) => {
          pulled = event.clientY;
        }}
        onPointerMove={(event) => {
          if (!properties.pull || lifted() || !pulled || event.clientY - pulled < 26) return;
          pulled = 0;
          clearTimeout(holding);
          properties.pull();
        }}
      >
        <div
          class="cable-run"
          style={{
            width: `${properties.wrap ? properties.width : Math.max(properties.width, layout().length)}px`,
            height: `${properties.wrap ? layout().rows * layout().pitch : properties.tall}px`,
          }}
        >
          <svg aria-hidden="true">
            <path d={cable(layout(), properties.width)} />
            <path d={cable(layout(), properties.width)} />
          </svg>
          <button
            type="button"
            class="jack"
            style={{ transform: `translate(0, ${layout().middle(0)}px)` }}
            aria-label="Input level"
            onClick={properties.levels}
          >
            IN
          </button>
          <button
            type="button"
            class="jack out"
            style={{ transform: `translate(${layout().end.x + 32}px, ${layout().end.y}px)` }}
            aria-label="Output level"
            onClick={properties.levels}
          >
            OUT
          </button>
          <Index each={layout().gaps}>
            {(gap, index) => (
              <button
                type="button"
                class="insert"
                classList={{ hidden: !!lifted() }}
                style={{ transform: `translate(${gap().x}px, ${gap().y}px)` }}
                aria-label={index ? `Add after ${title(chain[index - 1])}` : "Add at the start"}
                onClick={() => properties.add(index)}
              >
                <i />
              </button>
            )}
          </Index>
          <For each={chain}>
            {(block) => {
              const mine = () => (lifted()?.id === block.id ? lifted() : undefined);
              const at = () => (mine()?.loose ? mine() : placeOf(block)) ?? { x: 0, y: 0 };
              return (
                <button
                  type="button"
                  class="mini"
                  classList={{ chosen: block.id === properties.chosen, loose: mine()?.loose, gone: mine()?.out }}
                  style={{
                    width: `${widthOf(block)}px`,
                    height: `${properties.tall}px`,
                    transform: `translate(${at().x}px, ${at().y}px)`,
                  }}
                  aria-label={`${title(block)}${block.on ? "" : ", off"}`}
                  aria-current={block.id === properties.chosen}
                  onKeyDown={(event) => event.key === "Enter" && properties.choose(block.id)}
                  {...hand(block)}
                >
                  <Show when={kind(block.kind)} keyed fallback={<i class="nothing" />}>
                    {(kind) => (
                      <Mini kind={kind} width={properties.tall * 1.05} height={properties.tall} on={block.on} />
                    )}
                  </Show>
                  <small classList={{ long: title(block).length > 22 }}>{title(block)}</small>
                </button>
              );
            }}
          </For>
        </div>
      </div>
      <Show when={properties.wrap}>
        <div class="bin" classList={{ shown: !!lifted(), over: lifted()?.out }}>
          <Icon name="close" /> Drop here to remove
        </div>
      </Show>
    </>
  );
}
