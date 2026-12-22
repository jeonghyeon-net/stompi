import { createMemo, createSignal, For, Index, Show, untrack } from "solid-js";
import { faceOf, Mini } from "./gear";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./parts";
import { act, kind, rig, say } from "./state";
import { chain } from "./turn";

type Place = { x: number; y: number; w: number; row: number };
type Size = { tall: number; gap: number; edge: number; width?: number };

/** Where the blocks are on the cable, in a line or, with a width, in rows; and the middles of the gaps. */
function arrange(widths: number[], { tall, gap, edge, width }: Size) {
  const places: Place[] = [];
  const pitch = tall + 64;
  let [x, row] = [edge, 0];
  for (const w of widths) {
    if (width && x + w > width - edge && x > edge) [x, row] = [edge, row + 1];
    places.push({ x, y: row * pitch, w, row });
    x += w + gap;
  }
  const middle = (r: number) => r * pitch + tall / 2;
  const gaps = [...places, undefined].map((p, i) => {
    const before = places[i - 1];
    if (!p) return { x: before ? before.x + before.w + gap / 2 : edge - gap / 2, y: middle(before?.row ?? 0) };
    if (before && before.row !== p.row) return { x: (width ?? 0) / 2, y: middle(p.row) - pitch / 2 + 9 };
    return { x: p.x - gap / 2, y: middle(p.row) };
  });
  const end = { x: x - gap, y: middle(row) };
  return { places, gaps, end, middle, pitch, rows: row + 1, length: x - gap + edge };
}

/** The cable through all rows. */
function cable(a: ReturnType<typeof arrange>, width: number) {
  const [left, right, r] = [12, width - 12, 12];
  let d = `M0 ${a.middle(0)}`;
  for (let row = 1; row < a.rows; row++) {
    const y1 = a.middle(row);
    const turn = y1 - a.pitch / 2 + 9;
    d += `H${right - r}q${r} 0 ${r} ${r}V${turn - r}q0 ${r} ${-r} ${r}H${left + r}q${-r} 0 ${-r} ${r}V${y1 - r}q0 ${r} ${r} ${r}`;
  }
  return `${d}H${a.end.x + 40}`;
}

/** The chain with its small gear: tap to choose, hold to move, + to add between. */
export function Chain(props: {
  tall: number;
  width: number;
  wrap?: boolean;
  chosen?: number;
  choose: (id: number) => void;
  add: (place: number) => void;
  pull?: () => void;
  ref?: (scroller: HTMLElement, middle: (place: number) => number) => void;
}) {
  const [lifted, setLifted] = createSignal<{
    id: number;
    to: number;
    x: number;
    y: number;
    loose: boolean;
    out: boolean;
  }>();
  let scroller!: HTMLDivElement;
  const size = (): Size =>
    props.wrap ? { tall: props.tall, gap: 34, edge: 38, width: props.width } : { tall: props.tall, gap: 34, edge: 58 };
  const wide = (b: Block) => {
    const k = kind(b.kind);
    const f = k && faceOf(k);
    return f ? Math.min(props.tall * 1.05, (f.w / f.h) * props.tall) : props.tall * 0.7;
  };
  const slot = createMemo(() => {
    const l = lifted();
    return l && `${l.id} ${l.to} ${l.out}`;
  });
  const order = createMemo(() => {
    const l = slot() && untrack(lifted);
    if (!l) return [...chain];
    const rest = chain.filter((b) => b.id !== l.id);
    const block = chain.find((b) => b.id === l.id);
    if (block && !l.out) rest.splice(l.to, 0, block);
    return rest;
  });
  const now = createMemo(() => arrange(order().map(wide), size()));
  const placeOf = (b: Block) => now().places[order().indexOf(b)];

  const middle = (i: number) => {
    const p = now().places[i];
    return p ? p.x + p.w / 2 : 0;
  };

  let held = 0;
  let from = { x: 0, y: 0, scroll: 0, at: { x: 0, y: 0 } };
  let point = { x: 0, y: 0 };
  let moved = false;

  const lift = (b: Block, e: PointerEvent, el: HTMLElement) => {
    const p = placeOf(b);
    if (!p) return;
    el.setPointerCapture(e.pointerId);
    navigator.vibrate?.(20);
    from.at = { x: p.x, y: p.y };
    setLifted({ id: b.id, to: chain.indexOf(b), x: p.x, y: p.y, loose: true, out: false });
    requestAnimationFrame(follow);
  };
  /** Keeps the lifted gear under the finger, and scrolls near the edges. */
  const follow = () => {
    const l = lifted();
    const block = chain.find((b) => b.id === l?.id);
    if (!l?.loose || !block) return;
    const r = scroller.getBoundingClientRect();
    const [along, low, high] = props.wrap ? [point.y, r.top, r.bottom] : [point.x, r.left, r.right];
    const push = along < low + 40 ? -6 : along > high - 40 ? 6 : 0;
    if (push) scroller.scrollBy(props.wrap ? { top: push } : { left: push });
    const scrolled = (props.wrap ? scroller.scrollTop : scroller.scrollLeft) - from.scroll;
    const x = from.at.x + point.x - from.x + (props.wrap ? 0 : scrolled);
    const y = from.at.y + point.y - from.y + (props.wrap ? scrolled : 0);
    const w = wide(block);
    const rest = chain.filter((b) => b.id !== l.id).map(wide);
    let [to, best] = [0, Infinity];
    for (let i = 0; i <= rest.length; i++) {
      const p = arrange([...rest.slice(0, i), w, ...rest.slice(i)], size()).places[i];
      const far = Math.hypot(p.x - x, (p.y - y) * 1.5);
      if (far < best) [to, best] = [i, far];
    }
    const out = !!props.wrap && point.y > r.bottom - 30;
    if (to !== l.to || out !== l.out) navigator.vibrate?.(5);
    if (x !== l.x || y !== l.y || to !== l.to || out !== l.out) setLifted({ ...l, x, y, to, out });
    requestAnimationFrame(follow);
  };
  const drop = async () => {
    const l = lifted();
    if (!l?.loose) return;
    const place = chain.findIndex((b) => b.id === l.id);
    if (l.out) {
      setLifted({ ...l, loose: false });
      if (await act(() => rig.remove({ id: l.id }))) say("Removed from the board.");
    } else if (l.to !== place) {
      setLifted({ ...l, loose: false }); // stays there until the pedal says so
      await act(() => rig.move({ id: l.id, place: l.to }));
      await new Promise((r) => setTimeout(r, 150));
    }
    setLifted();
  };
  const hand = (b: Block) => ({
    onPointerDown: (e: PointerEvent & { currentTarget: HTMLElement }) => {
      const el = e.currentTarget;
      from = { ...from, x: e.clientX, y: e.clientY, scroll: props.wrap ? scroller.scrollTop : scroller.scrollLeft };
      point = { x: e.clientX, y: e.clientY };
      moved = false;
      held = setTimeout(() => lift(b, e, el), 280);
    },
    onPointerMove: (e: PointerEvent) => {
      point = { x: e.clientX, y: e.clientY };
      if (!lifted() && Math.hypot(e.clientX - from.x, e.clientY - from.y) > 9) {
        moved = true;
        clearTimeout(held);
      }
    },
    onPointerUp: () => {
      clearTimeout(held);
      if (lifted()) drop();
      else if (!moved) props.choose(b.id);
    },
    onPointerCancel: () => {
      clearTimeout(held);
      moved = true;
      if (lifted()?.loose) setLifted();
    },
    onContextMenu: (e: Event) => e.preventDefault(),
  });
  let pulled = 0;
  return (
    <>
      <div
        class={props.wrap ? "chain rows" : "chain line"}
        ref={(el) => {
          scroller = el;
          el.addEventListener("touchmove", (e) => lifted()?.loose && e.preventDefault(), { passive: false });
          props.ref?.(el, middle);
        }}
        onPointerDown={(e) => {
          pulled = e.clientY;
        }}
        onPointerMove={(e) => {
          if (!props.pull || lifted() || !pulled || e.clientY - pulled < 26) return;
          pulled = 0;
          props.pull();
        }}
      >
        <div
          class="cable-run"
          style={{
            width: `${props.wrap ? props.width : Math.max(props.width, now().length)}px`,
            height: `${props.wrap ? now().rows * now().pitch : props.tall}px`,
          }}
        >
          <svg aria-hidden="true">
            <path d={cable(now(), props.width)} />
            <path d={cable(now(), props.width)} />
          </svg>
          <span class="jack" style={{ transform: `translate(0, ${now().middle(0)}px)` }}>
            IN
          </span>
          <span class="jack out" style={{ transform: `translate(${now().end.x + 32}px, ${now().end.y}px)` }}>
            OUT
          </span>
          <Index each={now().gaps}>
            {(g, i) => (
              <button
                type="button"
                class="between"
                classList={{ hidden: !!lifted() }}
                style={{ transform: `translate(${g().x}px, ${g().y}px)` }}
                aria-label={i ? `Add after ${kind(chain[i - 1]?.kind)?.title ?? "this"}` : "Add at the start"}
                onClick={() => props.add(i)}
              >
                <i />
              </button>
            )}
          </Index>
          <For each={chain}>
            {(b) => {
              const mine = () => (lifted()?.id === b.id ? lifted() : undefined);
              const at = () => (mine()?.loose ? mine() : placeOf(b)) ?? { x: 0, y: 0 };
              return (
                <button
                  type="button"
                  class="mini"
                  classList={{ chosen: b.id === props.chosen, loose: mine()?.loose, gone: mine()?.out }}
                  style={{
                    width: `${wide(b)}px`,
                    height: `${props.tall}px`,
                    transform: `translate(${at().x}px, ${at().y}px)`,
                  }}
                  aria-label={`${kind(b.kind)?.title ?? b.kind}${b.on ? "" : ", off"}`}
                  aria-current={b.id === props.chosen}
                  onKeyDown={(e) => e.key === "Enter" && props.choose(b.id)}
                  {...hand(b)}
                >
                  <Show when={kind(b.kind)} keyed fallback={<i class="nothing" />}>
                    {(k) => <Mini kind={k} width={props.tall * 1.05} height={props.tall} on={b.on} />}
                  </Show>
                  <Show when={props.wrap}>
                    <small>{kind(b.kind)?.title ?? b.kind}</small>
                  </Show>
                </button>
              );
            }}
          </For>
        </div>
      </div>
      <Show when={props.wrap}>
        <div class="bin" classList={{ shown: !!lifted(), over: lifted()?.out }}>
          <Icon name="close" /> Drop here to remove
        </div>
      </Show>
    </>
  );
}
