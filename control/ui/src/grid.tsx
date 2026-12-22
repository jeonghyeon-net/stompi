import { createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import type { Block } from "./gen/rig_pb";
import { live } from "./layers";
import { called, Look } from "./look";
import { createSorting, news } from "./sorting";
import { act, rig, rigState } from "./state";
import { fresh } from "./store";
import { chain, limit } from "./turn";
import "./grid.css";

const jacks = 0.368; // of the height of the gear, where the cable goes in
const touch = 44;

/** As many in a row as makes the gear largest while all of it is in sight. Names need room, or are left out. */
function arrange(count: number, width: number, height: number, line: number) {
  const tries = (side: number, narrow: number, label: number, gap: number) => {
    const inner = width - 2 * side;
    const most = Math.max(1, Math.floor(inner / narrow));
    return Array.from({ length: most }, (_, index) => index + 1)
      .filter((across) => across >= Math.min(3, count, most))
      .map((across) => {
        const [wide, rows] = [inner / across, Math.ceil(count / across)];
        const tall = Math.min(wide * 1.05, height / rows - label - gap, Math.max(124, width / 4.5));
        return { side, across, rows, wide, label, gap, tall };
      })
      .reduce((best, next) => (next.tall > best.tall + 1 ? next : best));
  };
  const named = tries(16, 5.1 * line, 2 * line, 14);
  const best = named.tall < 44 ? tries(width < 360 ? 6 : 16, touch, live() ? 12 : 0, 10) : named;
  const tall = Math.max(touch - best.label - best.gap, best.tall);
  return { ...best, tall, high: tall + best.label + best.gap };
}

/** The whole chain at once, in rows as people read. Tap a block, or hold it to move it. */
export function Grid(properties: { choose: (block: Block) => void; moved: () => void }) {
  const [size, setSize] = createSignal({ width: 0, height: 0 });
  const [line, setLine] = createSignal(13); // more when the phone is set to large text
  let area!: HTMLDivElement;
  let sample!: HTMLSpanElement;
  onMount(() => {
    const measure = () => {
      setLine(sample.offsetHeight);
      setSize({ width: area.clientWidth, height: area.clientHeight });
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(area);
    watch.observe(sample);
    onCleanup(() => watch.disconnect());
  });
  const layout = createMemo(() => arrange(chain.length, size().width, size().height, line()));
  const sorting = createSorting({
    items: () => chain.map((block) => block.id),
    at: (place) => ({
      x: layout().side + (place % layout().across) * layout().wide,
      y: Math.floor(place / layout().across) * layout().high,
    }),
    nearest: ({ x, y }) => {
      const { side, across, wide, high, rows } = layout();
      const row = limit(Math.round(y / high), 0, rows - 1);
      return Math.min(chain.length - 1, row * across + limit(Math.round((x - side) / wide), 0, across - 1));
    },
    drop: async (from, to) => {
      if (!(await act(() => rig.move({ id: chain[from].id, place: to })))) return;
      properties.moved();
      if (chain[to]) await news(rigState);
    },
  });
  /** It comes from the guitar at the left, and leaves at the right. */
  const cable = () => {
    const { rows, high, tall, gap, side } = layout();
    const [left, right] = [side / 2, size().width - side / 2];
    let path = `M0 ${tall * jacks}`;
    for (let row = 1; row < rows; row++) {
      const [between, next] = [row * high - gap / 2, row * high + tall * jacks];
      path += `H${right - 6}q6 0 6 6V${between - 6}q0 6 -6 6H${left + 6}q-6 0 -6 6V${next - 6}q0 6 6 6`;
    }
    return `${path}H${size().width}`;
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
    <div class="blocks" classList={{ moving: !!sorting.lifted() }} ref={area}>
      <span class="sample" ref={sample} aria-hidden="true">
        A
      </span>
      <div class="run" style={{ height: `${layout().rows * layout().high - layout().gap}px` }}>
        <svg aria-hidden="true">
          <path d={cable()} />
        </svg>
        <For each={size().width ? chain : []}>
          {(block) => (
            <button
              type="button"
              class="tile"
              classList={{
                off: !block.on,
                loose: sorting.lifted()?.item === block.id && sorting.lifted()?.loose,
                fresh: fresh() === block.id,
              }}
              style={{
                width: `${layout().wide}px`,
                height: `${layout().high}px`,
                transform: `translate(${sorting.spot(block.id).x}px, ${sorting.spot(block.id).y}px)`,
                "--tall": `${layout().tall}px`,
              }}
              aria-label={called(block)}
              aria-pressed={live() ? block.on : undefined}
              on:touchmove={{ passive: false, handleEvent: sorting.guard }}
              {...tile(block)}
            >
              <Look block={block} />
              <Show when={layout().label}>
                <span class="short">
                  <Show when={live()}>
                    <i class="lamp" classList={{ alone: layout().label <= 12 }} />
                  </Show>
                  {layout().label > 12 && called(block)}
                </span>
              </Show>
            </button>
          )}
        </For>
      </div>
    </div>
  );
}
