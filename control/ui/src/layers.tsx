import {
  createComputed,
  createEffect,
  createMemo,
  createRoot,
  createSignal,
  type JSX,
  on,
  onCleanup,
  onMount,
  untrack,
} from "solid-js";
import { Icon } from "./icons";
import { hush } from "./state";
import { limit } from "./turn";

export type Tab = "board" | "presets" | "tones" | "pedal";
/** What an entry of the browser's history tells: how much lay over the board, and which page showed. */
type Entry = { depth: number; tab: Tab };
const entry = (): Entry | null => history.state;
export const [tab, setTab] = createSignal<Tab>(entry()?.tab ?? "board"); // after a reload the same page
export const [tuning, setTuning] = createSignal(false);
export const [looping, setLooping] = createSignal(false); // the page of the looper shows
export const [live, setLive] = createSignal(false); // the blocks are foot switches
/** The networks are asked for, and who waits to know whether the pedal is in one. */
export const [joining, setJoining] = createSignal<{ done?: (joined: boolean) => void }>();

const matches = (query: string) => {
  const media = matchMedia(query);
  const [now, set] = createSignal(media.matches);
  media.addEventListener("change", () => set(media.matches));
  return now;
};
/** Room for the board and more beside it, and for the presets beside both: the same numbers as in the styles. */
export const wide = matches("(width >= 700px)");
export const broad = matches("(width >= 1200px)");
/** Whether the switches of a controller stand in its own rows: else there are two in each. */
export const lying = matches("(width >= 700px) and (orientation: landscape)");
/** Whether a mouse is what points. */
export const mouse = matches("(hover: hover) and (pointer: fine)");

type Layer = { close: () => void; element?: () => HTMLElement };
const layers: Layer[] = [];
const covered = new Set<HTMLElement>();

/** Only what lies on top can be reached, also by a keyboard and a screen reader. */
function cover() {
  for (const element of covered) element.inert = element.matches(".leaving");
  covered.clear();
  let part: HTMLElement | null = layers.at(-1)?.element?.() ?? null;
  for (; part && part !== document.body; part = part.parentElement)
    for (const other of part.parentElement?.children ?? [])
      if (other !== part && other instanceof HTMLElement && !other.inert && other.role !== "status") {
        other.inert = true;
        covered.add(other);
      }
}

/** Whether something lies over the pages. */
export const covering = () => layers.length > 0;

let resting = 0;
/** What was under a page gets no taps for a moment: a second tap was still meant for that page. */
function rest() {
  clearTimeout(resting);
  document.body.classList.add("resting");
  resting = setTimeout(() => document.body.classList.remove("resting"), 300);
}

/** Lets every way back close what is on top, which has the focus while it is there. */
export function layer(close: () => void, element?: () => HTMLElement, first = element) {
  const mine = { close, element };
  const before = document.activeElement;
  layers.push(mine);
  soon();
  onMount(() => {
    cover();
    const main = first?.();
    (main?.querySelector<HTMLElement>("[data-first=true]") ?? main)?.focus({ preventScroll: true });
  });
  onCleanup(() => {
    layers.splice(layers.indexOf(mine), 1);
    soon();
    cover();
    if (element) rest();
    if (element && before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true });
  });
}

/** Every page lies over the board, but not the presets where they stand beside it. */
const away = () => tab() !== "board" && !(tab() === "presets" && broad());
/** Closes what is on top, and tells whether there was anything. main.dart calls it, and leaves the app if not. */
function back() {
  const close = layers.at(-1)?.close ?? (away() ? () => setTab("board") : undefined);
  close?.();
  return !!close;
}
Object.assign(window, { back });

/*
 * The browser has an entry for the board and one for each that lies over it, so its own way back closes what is on top.
 * What closes otherwise takes its entry along, and what takes the place of another has that one's. Nothing opens again
 * by going forward.
 */
let at = entry()?.depth ?? 0; // the entry that the browser shows
let going = false; // to another one, which takes a moment
const depth = () => layers.length + +away();
function follow() {
  if (going) return;
  const to = depth();
  going = to < at;
  if (going) return history.go(to - at);
  if (to === at) history.replaceState({ depth: at, tab: tab() }, "");
  while (at < to) history.pushState({ depth: ++at, tab: tab() }, "");
}
let late = false;
/** Once all is open and closed that one press opens and closes. */
function soon() {
  if (!late)
    queueMicrotask(() => {
      late = false;
      follow();
    });
  late = true;
}
createRoot(() => createEffect(on([tab, away], soon)));
addEventListener("popstate", () => {
  at = entry()?.depth ?? 0;
  const asked = going;
  going = false;
  if (!asked) for (let more = depth() - at; more > 0; more--) back();
  soon();
});

addEventListener("keydown", (event) => {
  if (event.key !== "Escape" || back()) return;
  // what was turned or pressed last leaves the keys to the board
  if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
});

/** Keeps the screen on, where the phone lets a page do that. */
export function stayAwake() {
  const lock = navigator.wakeLock?.request("screen").catch(() => undefined);
  onCleanup(() => lock?.then((granted) => granted?.release()));
}

/** Lets something that is gone play its way out, while everything else goes on. */
export function farewell(gone: () => HTMLElement) {
  onCleanup(() => {
    const [element, home] = [gone(), gone().parentElement];
    const lists = [...element.querySelectorAll("*")].flatMap((list) =>
      list.scrollTop || list.scrollLeft ? { list, top: list.scrollTop, left: list.scrollLeft } : [],
    );
    const near = [...element.querySelectorAll<HTMLElement>(".long > .row")].filter((row) => {
      const { top, bottom } = row.getBoundingClientRect();
      return bottom > 0 && top < innerHeight;
    });
    queueMicrotask(() => {
      if (!home?.isConnected || element.isConnected) return;
      element.inert = true;
      element.classList.add("leaving");
      // put back, a row that was in sight would be drawn a moment late
      for (const row of near) row.style.contentVisibility = "visible";
      home.append(element);
      for (const { list, top, left } of lists) list.scrollTo({ top, left, behavior: "instant" });
      setTimeout(() => element.remove(), 180);
    });
  });
}

/** What was pressed last, and where it is: a small panel opens beside it. */
let pressed: { element: Element; box: DOMRect } | undefined;
let finger = false;
export const touched = () => pressed;
/** Whether that was a finger, which a keyboard on the screen would cover more for than it helps. */
export const byFinger = () => finger;
/** Has the next panel open beside something, although a key opens it. */
export const point = (element?: Element | null) => {
  pressed = element ? { element, box: element.getBoundingClientRect() } : undefined;
};
const press = (event: Event) => {
  const { target } = event;
  finger = event instanceof PointerEvent && event.pointerType === "touch";
  point(target instanceof Element ? target.closest("button, a, label, [role=slider]") : undefined);
};
addEventListener("pointerdown", press, true);
addEventListener("keydown", press, true);

const margin = 12;
const said = 52; // the line under a small window for what is said
type Place = Pick<DOMRect, "left" | "top" | "right" | "bottom">;
const meet = (one: Place, other: Place) =>
  one.left < other.right && one.right > other.left && one.top < other.bottom && one.bottom > other.top;
/**
 * Keeps a panel beside a place on the screen: under it, next to it, or over it. It never covers the way around, nor the
 * list that it was opened from if there is another place.
 */
export function stand(panel: HTMLElement, at: () => DOMRect | undefined, list?: () => DOMRect | undefined) {
  const put = () => {
    const [box, width, height] = [at(), panel.offsetWidth, panel.offsetHeight];
    const foot = panel.closest(".menu") ? margin : margin + said;
    const [right, bottom] = [innerWidth - width - margin, innerHeight - height - foot];
    const first = margin + ((wide() && document.querySelector(".tabs")?.getBoundingClientRect().right) || 0);
    const place = (x: number, y: number): Place => {
      const [left, top] = [limit(x, first, Math.max(first, right)), limit(y, margin, Math.max(margin, bottom))];
      return { left, top, right: left + width, bottom: top + height };
    };
    const go = () => {
      if (!box) return place((first + right) / 2, bottom / 2);
      if (!box.width) return place(box.left, box.top); // a mouse
      const kept = list?.();
      const middle = box.left + (box.width - width) / 2;
      const all = [
        place(middle, box.bottom + 8),
        place(box.right + 8, box.top),
        place(box.left - 8 - width, box.top),
        place(middle, box.top - 8 - height),
        ...(kept ? [place(kept.right + 8, box.top)] : []),
      ].filter((one) => !meet(one, box));
      return all.find((one) => !kept || !meet(one, kept)) ?? all[0] ?? place(middle, box.bottom + 8);
    };
    const { left, top } = go();
    panel.style.left = `${left}px`;
    panel.style.top = `${top}px`;
  };
  put();
  const watch = new ResizeObserver(put);
  watch.observe(panel);
  watch.observe(document.body);
  onCleanup(() => watch.disconnect());
}

/**
 * Lets a mouse move a row that is longer than its place, with its wheel or by dragging. Its ends fade where there is
 * more of it.
 */
export function sideways(row: HTMLElement) {
  let from: { x: number; left: number } | undefined;
  let dragged = false;
  const show = () => {
    row.classList.toggle("before", row.scrollLeft > 2);
    row.classList.toggle("after", row.scrollWidth - row.clientWidth - row.scrollLeft > 2);
  };
  const roll = (event: WheelEvent) => {
    if (event.ctrlKey || Math.abs(event.deltaX) > Math.abs(event.deltaY)) return;
    const before = row.scrollLeft;
    row.scrollLeft += event.deltaY * (event.deltaMode ? 30 : 1);
    if (row.scrollLeft !== before) event.preventDefault();
  };
  const down = ({ pointerType, button, clientX: x }: PointerEvent) => {
    dragged = false;
    from = pointerType === "mouse" && !button ? { x, left: row.scrollLeft } : undefined;
  };
  const drag = ({ clientX, pointerId }: PointerEvent) => {
    if (!from || (!dragged && Math.abs(clientX - from.x) < 10)) return;
    if (!dragged) row.setPointerCapture(pointerId);
    dragged = true;
    row.scrollLeft = from.left + from.x - clientX;
  };
  const end = () => {
    from = undefined;
  };
  /** The one that was dragged is not chosen. */
  const press = (event: Event) => {
    if (dragged) event.stopPropagation();
    dragged = false;
  };
  row.classList.add("sideways");
  row.addEventListener("wheel", roll, { passive: false });
  row.addEventListener("pointerdown", down);
  row.addEventListener("pointermove", drag);
  row.addEventListener("pointerup", end);
  row.addEventListener("pointercancel", end);
  row.addEventListener("click", press, true);
  row.addEventListener("scroll", show, { passive: true });
  onMount(() => {
    const watch = new ResizeObserver(show);
    watch.observe(row);
    for (const one of row.children) watch.observe(one);
    onCleanup(() => watch.disconnect());
  });
}

/** A name begins no line with a dash nor with the number of a model, and a number at its end is never alone on one. */
export const bound = <Text,>(text: Text) =>
  typeof text === "string"
    ? text
        .replaceAll(" - ", "\u00a0- ")
        .replace(/\b-(?=\d)/g, "\u2060-\u2060")
        .replace(/ (?=\d+$)/, "\u00a0")
    : text;

/**
 * A page over the others, or beside them where there is room: the way back, its name once the large one is under the
 * bar, and what else can be done. The large one has the class headline.
 */
export function PageOver(properties: {
  title: string;
  class: string;
  style?: JSX.CSSProperties;
  back: () => void;
  to?: string; // where back leads
  last?: boolean; // the only one, which back closes
  end?: JSX.Element; // of the bar
  page?: (page: HTMLElement) => void;
  foot?: JSX.Element;
  children: JSX.Element;
}) {
  const [under, setUnder] = createSignal(false); // the large name reaches the bar
  const [past, setPast] = createSignal(false); // and is wholly behind it
  let whole!: HTMLElement;
  let bar!: HTMLElement;
  const beside = untrack(wide);
  layer(() => properties.back(), beside ? undefined : () => whole);
  if (!beside) farewell(() => whole);
  const closes = () => wide() && properties.last;
  return (
    <section
      class={`page over opened ${properties.class}`}
      ref={whole}
      style={properties.style}
      role="dialog"
      aria-label={properties.title}
      tabindex="-1"
    >
      <header ref={bar} classList={{ under: under(), past: past() }}>
        <button
          type="button"
          class="tool"
          aria-label={closes() ? "Close" : properties.to ? `Back to ${properties.to}` : "Back"}
          onClick={() => properties.back()}
        >
          <Icon name={closes() ? "close" : "back"} />
        </button>
        <span class="title short">{bound(properties.title)}</span>
        {properties.end}
      </header>
      <main
        ref={(page) => properties.page?.(page)}
        onScroll={({ currentTarget: page }) => {
          const name = page.querySelector(".headline")?.getBoundingClientRect();
          const { bottom } = bar.getBoundingClientRect();
          setUnder(!!name && name.top < bottom);
          setPast(!!name && name.bottom < bottom);
        }}
      >
        {properties.children}
      </main>
      {properties.foot}
    </section>
  );
}

/**
 * A panel from below: pull it down to close it. Where there is room, a long one stands at the right edge, and a short
 * one beside what opened it. With a place of its own it is a menu on every screen.
 */
export function Sheet(properties: {
  title: string;
  close: () => void;
  children: JSX.Element;
  full?: boolean;
  side?: boolean; // at an edge, though it may be short
  clear?: string; // what has to stay in sight beside it
  end?: JSX.Element; // beside its title
  at?: DOMRect;
  held?: () => boolean; // by the finger that opened it: nothing can be pressed yet
}) {
  const [pulled, setPulled] = createSignal(0);
  let whole!: HTMLDivElement;
  let panel!: HTMLDivElement;
  let start: number | undefined;
  const from = pressed;
  const place = () => {
    if (properties.at || !from?.element.isConnected) return properties.at ?? from?.box;
    return from.element.getBoundingClientRect();
  };
  const small = () => !!properties.at || (wide() && !properties.full && !properties.side);
  const leave = () => properties.close();
  const about = properties.clear && document.querySelector(properties.clear)?.getBoundingClientRect();
  const left = !!about && about.left + about.width / 2 > innerWidth / 2;
  let opened = performance.now();
  /** Not with what is left of the press that opened it, nor with the second of two clicks. */
  const once = (event: MouseEvent) => event.detail < 2 && event.timeStamp - opened > 40 && leave();
  hush(); // it would lie on the title
  const end = () => {
    start = undefined;
    if (pulled() > 90) leave();
    else setPulled(0);
  };
  const held = createMemo(() => !!properties.held?.());
  createComputed(() => {
    if (held()) return;
    opened = performance.now();
    layer(
      leave,
      () => whole,
      () => panel,
    );
  });
  farewell(() => whole);
  if (properties.at) {
    // what it stands beside is somewhere else then
    addEventListener("resize", leave);
    onCleanup(() => removeEventListener("resize", leave));
  }
  createEffect(() => {
    if (small())
      stand(
        panel,
        place,
        properties.at ? undefined : () => from?.element.closest(".listing, .faders")?.getBoundingClientRect(),
      );
    else panel.style.left = panel.style.top = "";
  });
  return (
    <div
      class="scrim"
      classList={{ menu: !!properties.at, held: held(), small: small(), side: wide() && !small(), left }}
      ref={whole}
    >
      <button
        type="button"
        class="back"
        tabindex="-1"
        aria-label="Close"
        onClick={once}
        onContextMenu={(event) => {
          event.preventDefault();
          leave();
        }}
      />
      <div
        ref={panel}
        class="sheet"
        classList={{ full: properties.full, pulled: !!pulled() }}
        style={{ transform: pulled() ? `translateY(${pulled()}px)` : undefined }}
        role="dialog"
        aria-modal="true"
        aria-label={properties.title}
        tabindex="-1"
      >
        <div
          class="top"
          onPointerDown={(event) => {
            if (wide() || properties.at) return;
            start = event.clientY;
            if (!(event.target as Element).closest("button")) event.currentTarget.setPointerCapture(event.pointerId);
          }}
          onPointerMove={(event) => start !== undefined && setPulled(Math.max(0, event.clientY - start))}
          onPointerUp={end}
          onPointerCancel={end}
        >
          <h2>{bound(properties.title)}</h2>
          {properties.end}
          <button type="button" class="tool" aria-label="Close" onClick={leave}>
            <Icon name="close" />
          </button>
        </div>
        {properties.children}
      </div>
    </div>
  );
}
