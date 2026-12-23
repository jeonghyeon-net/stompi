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

/** Shows what can be done with something, and returns how to end that. The finger that asked may still hold it. */
export type Held = (box: DOMRect, held?: () => boolean) => { close: () => void } | undefined;

/** Lets a finger that holds an item move it among the others, which make room for it. */
export function createSorting(list: {
  items: () => number[];
  at: (place: number) => Spot;
  nearest: (spot: Spot) => number;
  drop: (from: number, to: number) => Promise<unknown>; // until the pedal has it there
  fixed?: () => boolean; // nothing can be moved now
  page?: () => HTMLElement; // that scrolls, but not on the way to where an item goes for good
  /** Where an item goes for good, and what is neither there nor in the list: let go there, it returns to its place. */
  away?: {
    over: (finger: Spot) => boolean;
    outside: (finger: Spot) => boolean;
    drop: (item: number) => unknown;
  };
  menu: (item: number, ...asked: Parameters<Held>) => ReturnType<Held>; // held, or the other button of a mouse
}) {
  const [lifted, setLifted] = createSignal<Lifted>();
  const [moved, setMoved] = createSignal(false); // since it was lifted
  const [out, setOut] = createSignal(false); // over where it goes for good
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
  let down = ""; // what kind of finger holds an item
  let last = "";
  let menu: ReturnType<Held>;
  onCleanup(() => clearTimeout(timer));

  const follow = () => {
    const now = lifted();
    if (!now?.loose || !down) return;
    const x = start.left + finger.x - start.x;
    const y = start.top + finger.y - start.y + scrolled() - start.scrolled;
    const over = !!list.away?.over(finger);
    const to = over || list.away?.outside(finger) ? list.items().indexOf(now.item) : list.nearest({ x, y });
    if (to !== now.to || over !== out()) knock(5);
    setOut(over);
    setLifted({ ...now, x, y, to });
  };
  /** What is held at an end of the page scrolls it. */
  const scroll = () => {
    const page = list.page?.();
    if (!page || !lifted()?.loose) return;
    const box = page.getBoundingClientRect();
    const edge = list.away ? 40 : 70;
    const by = Math.min(0, finger.y - box.top - edge) || Math.max(0, finger.y - box.bottom + edge);
    if (by && !(list.away && (!moved() || by > edge))) {
      page.scrollTop += by / 6;
      follow();
    }
    requestAnimationFrame(scroll);
  };
  const end = async () => {
    clearTimeout(timer);
    down = "";
    const now = lifted();
    if (!now?.loose) return;
    if (out()) {
      await list.away?.drop(now.item);
      return setLifted();
    }
    setLifted({ ...now, loose: false });
    const from = list.items().indexOf(now.item);
    if (from !== now.to) await list.drop(from, now.to);
    setLifted();
  };
  /** Lifts an item that is held, or that a mouse has begun to move. */
  const lift = (
    item: number,
    { currentTarget: element, pointerId }: Pick<Touch, "currentTarget" | "pointerId">,
    moves = false,
  ) => {
    clearTimeout(timer);
    if (lifted()) return;
    const { left: x, top: y } = start;
    still = false;
    element.setPointerCapture(pointerId);
    knock(20);
    setMoved(moves);
    setOut(false);
    setLifted({ item, to: list.items().indexOf(item), x, y, loose: true });
    if (!moves) menu = list.menu(item, element.getBoundingClientRect(), () => !!lifted()?.loose);
    requestAnimationFrame(scroll);
  };
  return {
    lifted,
    moved,
    out,
    /** Where an item is now. */
    place: (item: number) => order().indexOf(item),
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
      onPointerDown: ({ currentTarget, pointerId, pointerType, button, clientX: x, clientY: y }: Touch) => {
        if (lifted()) return;
        last = pointerType;
        still = true;
        if (button > 0) return;
        down = pointerType || "finger";
        const { x: left, y: top } = list.at(list.items().indexOf(item));
        start = { x, y, left, top, scrolled: scrolled() };
        finger = { x, y };
        clearTimeout(timer);
        timer = setTimeout(() => {
          if (!list.fixed?.()) return lift(item, { currentTarget, pointerId });
          still = false;
          down = "";
          knock(20);
          list.menu(item, currentTarget.getBoundingClientRect());
        }, 280);
      },
      onPointerMove: (event: Touch) => {
        finger = { x: event.clientX, y: event.clientY };
        if (!down || Math.hypot(finger.x - start.x, finger.y - start.y) < (moved() && lifted() ? 0 : 9)) return;
        // a mouse has nothing to scroll by that way
        if (!lifted() && down === "mouse" && !list.fixed?.()) lift(item, event, true);
        if (lifted()) {
          if (!moved()) menu?.close();
          setMoved(true);
          return follow();
        }
        still = false;
        down = "";
        clearTimeout(timer);
      },
      onPointerUp: end,
      onPointerCancel: () => {
        clearTimeout(timer);
        down = "";
        still = true;
        if (!moved()) menu?.close();
        setMoved(true);
        if (lifted()?.loose) setLifted();
      },
      onContextMenu: (event: MouseEvent & { currentTarget: HTMLElement }) => {
        event.preventDefault();
        if (lifted() || last === "touch") return;
        clearTimeout(timer);
        down = "";
        const { currentTarget, clientX: x, clientY: y } = event;
        list.menu(item, x || y ? new DOMRect(x, y) : currentTarget.getBoundingClientRect());
      },
    }),
  };
}

/** Shows what can be done with something that a finger holds, or that the other button of a mouse presses. */
export function holding(show: Held) {
  const [down, setDown] = createSignal(false);
  let menu: ReturnType<Held>;
  let timer = 0;
  let held = false; // so the click that follows is none
  let last = "";
  let start = { x: 0, y: 0 };
  const stop = () => {
    clearTimeout(timer);
    setDown(false);
  };
  /** The finger scrolls the page: it holds nothing. */
  const leave = () => {
    clearTimeout(timer);
    if (down()) menu?.close();
    setDown(false);
  };
  return {
    held: () => held,
    onPointerDown: ({ currentTarget, pointerType, button, clientX: x, clientY: y }: Touch) => {
      stop();
      last = pointerType;
      held = false;
      start = { x, y };
      if (button > 0) return;
      timer = setTimeout(() => {
        held = true;
        knock(20);
        setDown(true);
        menu = show(currentTarget.getBoundingClientRect(), down);
      }, 280);
    },
    onPointerMove: ({ clientX, clientY }: Touch) => Math.hypot(clientX - start.x, clientY - start.y) > 9 && leave(),
    onPointerUp: stop,
    onPointerCancel: leave,
    onContextMenu: (event: MouseEvent & { currentTarget: HTMLElement }) => {
      event.preventDefault();
      stop();
      if (!held && last !== "touch") show(event.currentTarget.getBoundingClientRect());
    },
  };
}
