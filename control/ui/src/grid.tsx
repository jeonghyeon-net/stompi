import { createMemo, createSignal, For, onCleanup, onMount, Show, untrack } from "solid-js";
import { box, boxes } from "./boxes";
import { Gear } from "./gear";
import type { Block } from "./gen/rig_pb";
import { bare, lookUp } from "./packs";
import { Icon } from "./parts";
import { act, kind, rig, say } from "./state";
import { chain, knock, limit } from "./turn";
import "./grid.css";

type Touch = PointerEvent & { currentTarget: HTMLElement };

/** The file that a block plays, and its tone. */
export const plays = (block?: Block) => lookUp(kind(block?.kind ?? "")?.files ?? "", block?.file ?? "");

/** What people call a block: its tone, or its kind. */
export function called(block?: Block) {
  return (
    boxes()[box(block) ?? -1] ||
    plays(block)?.pack.title ||
    (block?.file && bare(block.file)) ||
    kind(block?.kind ?? "")?.title ||
    block?.kind ||
    ""
  );
}

const [broken, setBroken] = createSignal<string[]>([]); // pictures that do not come
const shown = (image = "") => (broken().includes(image) ? "" : image);

const looks = (block: Block) => (box(block) === undefined ? block.kind : `${block.kind}-${box(block)}`);

/** What a block looks like: its tone, or its gear. */
export const Look = (properties: { block: Block }) => (
  <Show
    when={shown(plays(properties.block)?.pack.source?.image)}
    fallback={<Gear kind={looks(properties.block)} on={properties.block.on} />}
  >
    {(image) => (
      <span class="gear shot" classList={{ off: !properties.block.on }}>
        <img src={image()} alt="" draggable={false} onError={() => setBroken([...broken(), image()])} />
      </span>
    )}
  </Show>
);

export const remove = (id: number) =>
  act(async () => {
    await rig.remove({ id });
    say("Removed from the board.");
  });

/** As many in a row as makes the gear largest while all of it is in sight. */
function arrange(count: number, width: number, height: number) {
  const tries = (most: number, label: number, gap: number) =>
    Array.from({ length: most }, (_, index) => index + 1)
      .filter((across) => across >= Math.min(3, count))
      .map((across) => {
        const rows = Math.ceil(count / across);
        const tall = Math.min((width / across) * 1.05, height / rows - label - gap, 124);
        return { across, rows, label, gap, tall };
      })
      .reduce((best, next) => (next.tall > best.tall + 1 ? next : best));
  const roomy = tries(6, 26, 14);
  const best = roomy.tall < 34 ? tries(8, 13, 10) : roomy; // a small phone and a long chain
  const tall = Math.max(20, best.tall);
  return { ...best, tall, wide: width / best.across, high: tall + best.label + best.gap };
}

/** The whole chain at once, in rows as people read. Tap a block, or hold it to move it. */
export function Grid(properties: { choose: (block: Block) => void; feet: boolean; fresh?: number }) {
  const [size, setSize] = createSignal({ width: 0, height: 0 });
  const [lifted, setLifted] = createSignal<{ id: number; to: number; x: number; y: number; loose: boolean }>();
  let area!: HTMLDivElement;
  onMount(() => {
    setSize({ width: area.clientWidth, height: area.clientHeight });
    const watch = new ResizeObserver(
      ([
        {
          contentRect: { width, height },
        },
      ]) => setSize({ width, height }),
    );
    watch.observe(area);
    onCleanup(() => watch.disconnect());
  });
  const layout = createMemo(() => arrange(chain.length, size().width, size().height));
  const at = (index: number) => ({
    x: (index % layout().across) * layout().wide,
    y: Math.floor(index / layout().across) * layout().high,
  });
  const cable = () => {
    const { rows, high, tall, gap } = layout();
    const right = size().width;
    let path = `M0 ${tall / 2}`;
    for (let row = 1; row < rows; row++) {
      const [between, next] = [row * high - gap / 2, row * high + tall / 2];
      path += `H${right - 9}q6 0 6 6V${between - 6}q0 6 -6 6H9q-6 0 -6 6V${next - 6}q0 6 6 6`;
    }
    return `${path}H${right}`;
  };
  const target = createMemo(() => lifted()?.to);
  const order = createMemo(() => {
    const to = target();
    const now = untrack(lifted);
    if (!now || to === undefined) return chain.map((block) => block.id);
    const rest = chain.map((block) => block.id).filter((id) => id !== now.id);
    rest.splice(to, 0, now.id);
    return rest;
  });

  let holding = 0;
  let start = { x: 0, y: 0, left: 0, top: 0 };
  let moved = false;
  const [out, setOut] = createSignal(false);
  const follow = (event: PointerEvent) => {
    const now = lifted();
    if (!now?.loose) return;
    const [x, y] = [start.left + event.clientX - start.x, start.top + event.clientY - start.y];
    const { across, wide, high } = layout();
    const row = limit(Math.round(y / high), 0, layout().rows - 1);
    const to = Math.min(chain.length - 1, row * across + limit(Math.round(x / wide), 0, across - 1));
    const over = event.clientY > area.getBoundingClientRect().bottom;
    if (to !== now.to || over !== out()) knock(5);
    setOut(over);
    setLifted({ ...now, x, y, to });
  };
  const drop = async () => {
    const now = lifted();
    if (!now) return;
    const { id, to } = now;
    setLifted({ ...now, loose: false }); // it stays there until the pedal says so
    if (out()) {
      await remove(id);
    } else if (chain[to]?.id !== id) {
      await act(() => rig.move({ id, place: to }));
      await new Promise((done) => setTimeout(done, 150));
    }
    setOut(false);
    setLifted();
  };
  const hand = (block: Block) => ({
    onPointerDown: (event: Touch) => {
      if (lifted()) return;
      const { currentTarget, pointerId, clientX: x, clientY: y } = event;
      const { x: left, y: top } = at(chain.indexOf(block));
      start = { x, y, left, top };
      moved = false;
      clearTimeout(holding);
      if (properties.feet) return properties.choose(block); // like a foot switch, at once
      holding = setTimeout(() => {
        currentTarget.setPointerCapture(pointerId);
        knock(20);
        setLifted({ id: block.id, to: chain.indexOf(block), x: left, y: top, loose: true });
      }, 280);
    },
    onPointerMove: (event: Touch) => {
      if (lifted()) follow(event);
      else if (Math.hypot(event.clientX - start.x, event.clientY - start.y) > 9) {
        moved = true;
        clearTimeout(holding);
      }
    },
    onPointerUp: () => {
      clearTimeout(holding);
      if (lifted()) drop();
      else if (!moved && !properties.feet) properties.choose(block);
    },
    onPointerCancel: () => {
      clearTimeout(holding);
      moved = true;
      if (lifted()?.loose) setLifted();
      setOut(false);
    },
    onContextMenu: (event: Event) => event.preventDefault(),
    onKeyDown: (event: KeyboardEvent) => event.key === "Enter" && properties.choose(block),
  });
  return (
    <>
      <div
        class="blocks"
        classList={{ feet: properties.feet, moving: !!lifted() }}
        ref={(element) => {
          area = element;
          element.addEventListener("touchmove", (event) => lifted()?.loose && event.preventDefault(), {
            passive: false,
          });
        }}
      >
        <div class="run" style={{ height: `${layout().rows * layout().high - layout().gap}px` }}>
          <svg aria-hidden="true">
            <path d={cable()} />
          </svg>
          <For each={size().width ? chain : []}>
            {(block) => {
              const mine = () => (lifted()?.id === block.id ? lifted() : undefined);
              const place = () => (mine()?.loose && mine()) || at(order().indexOf(block.id));
              return (
                <button
                  type="button"
                  class="tile"
                  classList={{
                    off: !block.on,
                    loose: mine()?.loose,
                    gone: !!mine() && out(),
                    fresh: properties.fresh === block.id,
                  }}
                  style={{
                    width: `${layout().wide}px`,
                    transform: `translate(${place().x}px, ${place().y}px)`,
                    "--tall": `${layout().tall}px`,
                    "--label": `${layout().label}px`,
                  }}
                  aria-label={called(block)}
                  aria-pressed={properties.feet ? block.on : undefined}
                  {...hand(block)}
                >
                  <Look block={block} />
                  <span classList={{ small: layout().across > 4, line: layout().label < 26 }}>{called(block)}</span>
                </button>
              );
            }}
          </For>
        </div>
      </div>
      <Show when={lifted()}>
        <div class="bin" classList={{ over: out() }}>
          <Icon name="trash" /> Drop here to remove
        </div>
      </Show>
    </>
  );
}
