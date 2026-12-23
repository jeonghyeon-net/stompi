import { createEffect, createMemo, createRoot, createSignal, on, onCleanup, untrack } from "solid-js";
import { knock } from "./turn";

type Spot = { x: number; y: number };
type Touch = PointerEvent & { currentTarget: HTMLElement };
type Lifted = Spot & { item: number; to: number; loose: boolean };

/** Waits for the next news of the pedal, or a second. */
export const news = (state: () => unknown) =>
  createRoot((forget) =>
    new Promise<void>((done) => {
      createEffect(on(state, () => done(), { defer: true }));
      setTimeout(done, 1000);
    }).finally(forget),
  );

/** Waits for the news that something is so, for some seconds at most. */
export async function until(state: () => unknown, so: () => unknown) {
  const end = performance.now() + 5000;
  while (!so() && performance.now() < end) await news(state);
}

/** Lets a finger that holds an item move it among the others, which make room for it. */
export function createSorting(list: {
  items: () => number[];
  at: (place: number) => Spot;
  nearest: (spot: Spot) => number;
  drop: (from: number, to: number) => Promise<unknown>; // until the pedal has it there
  page?: () => HTMLElement; // that scrolls
}) {
  const [lifted, setLifted] = createSignal<Lifted>();
  const target = createMemo(() => lifted()?.to);
  const order = createMemo(() => {
    const to = target();
    const now = untrack(lifted);
    if (!now || to === undefined) return list.items();
    const rest = list.items().filter((item) => item !== now.item);
    rest.splice(to, 0, now.item);
    return rest;
  });
  const scrolled = () => list.page?.().scrollTop ?? 0;
  let timer = 0;
  let start = { x: 0, y: 0, left: 0, top: 0, scrolled: 0 };
  let finger = { x: 0, y: 0 };
  let still = true; // the last touch neither moved nor held
  onCleanup(() => clearTimeout(timer));

  const follow = () => {
    const now = lifted();
    if (!now?.loose) return;
    const x = start.left + finger.x - start.x;
    const y = start.top + finger.y - start.y + scrolled() - start.scrolled;
    const to = list.nearest({ x, y });
    if (to !== now.to) knock(5);
    setLifted({ ...now, x, y, to });
  };
  /** What is held at an end of the page scrolls it. */
  const scroll = () => {
    const page = list.page?.();
    if (!page || !lifted()?.loose) return;
    const box = page.getBoundingClientRect();
    const by = Math.min(0, finger.y - box.top - 70) || Math.max(0, finger.y - box.bottom + 70);
    if (by) {
      page.scrollTop += by / 6;
      follow();
    }
    requestAnimationFrame(scroll);
  };
  const end = async () => {
    clearTimeout(timer);
    const now = lifted();
    if (!now?.loose) return;
    setLifted({ ...now, loose: false });
    const from = list.items().indexOf(now.item);
    if (from !== now.to) await list.drop(from, now.to);
    setLifted();
  };
  return {
    lifted,
    /** Where an item is now. */
    spot: (item: number): Spot => {
      const now = lifted();
      return now?.loose && now.item === item ? now : list.at(order().indexOf(item));
    },
    /** Whether a click is one: of a tap, a keyboard or a screen reader. */
    tapped: () => {
      const was = still;
      still = true;
      return was;
    },
    guard: (event: Event) => lifted()?.loose && event.preventDefault(), // the page would scroll
    hand: (item: number) => ({
      onPointerDown: ({ currentTarget, pointerId, clientX: x, clientY: y }: Touch) => {
        if (lifted()) return;
        still = true;
        const { x: left, y: top } = list.at(list.items().indexOf(item));
        start = { x, y, left, top, scrolled: scrolled() };
        finger = { x, y };
        clearTimeout(timer);
        timer = setTimeout(() => {
          still = false;
          currentTarget.setPointerCapture(pointerId);
          knock(20);
          setLifted({ item, to: list.items().indexOf(item), x: left, y: top, loose: true });
          requestAnimationFrame(scroll);
        }, 280);
      },
      onPointerMove: ({ clientX: x, clientY: y }: Touch) => {
        finger = { x, y };
        if (lifted()) return follow();
        if (Math.hypot(x - start.x, y - start.y) < 9) return;
        still = false;
        clearTimeout(timer);
      },
      onPointerUp: end,
      onPointerCancel: () => {
        clearTimeout(timer);
        still = true;
        if (lifted()?.loose) setLifted();
      },
      onContextMenu: (event: Event) => event.preventDefault(),
    }),
  };
}
