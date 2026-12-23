import { createSignal, type JSX, onCleanup, onMount } from "solid-js";
import { Icon } from "./icons";
import { hush } from "./state";

export type Tab = "board" | "presets" | "tones" | "pedal";
export const [tab, setTab] = createSignal<Tab>("board");
export const [tuning, setTuning] = createSignal(false);
export const [live, setLive] = createSignal(false); // the blocks are foot switches
/** The networks are asked for, and who waits to know whether the pedal is in one. */
export const [joining, setJoining] = createSignal<{ done?: (joined: boolean) => void }>();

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

let resting = 0;
/** What was under a page gets no taps for a moment: a second tap was still meant for that page. */
function rest() {
  clearTimeout(resting);
  document.body.classList.add("resting");
  resting = setTimeout(() => document.body.classList.remove("resting"), 300);
}

/** Lets the back button of the phone close what is on top, which has the focus while it is there. */
export function layer(close: () => void, element?: () => HTMLElement, first = element) {
  const mine = { close, element };
  const before = document.activeElement;
  layers.push(mine);
  onMount(() => {
    cover();
    first?.().focus({ preventScroll: true });
  });
  onCleanup(() => {
    layers.splice(layers.indexOf(mine), 1);
    cover();
    if (element) rest();
    if (element && before instanceof HTMLElement && before.isConnected) before.focus({ preventScroll: true });
  });
}

// main.dart calls it, and leaves the app if there was nothing to close
const back = () => {
  const close = layers.at(-1)?.close ?? (tab() === "board" ? undefined : () => setTab("board"));
  close?.();
  return !!close;
};
Object.assign(window, { back });
addEventListener("keydown", (event) => event.key === "Escape" && back());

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
      list.scrollTop ? { list, at: list.scrollTop } : [],
    );
    queueMicrotask(() => {
      if (!home?.isConnected || element.isConnected) return;
      element.inert = true;
      element.classList.add("leaving");
      home.append(element);
      for (const { list, at } of lists) list.scrollTop = at;
      setTimeout(() => element.remove(), 180);
    });
  });
}

/** A name begins no line with a dash, and none begins with the number of a model. */
export const bound = <Text,>(text: Text) =>
  typeof text === "string" ? text.replaceAll(" - ", "\u00a0- ").replace(/\b-(?=\d)/g, "\u2060-\u2060") : text;

/**
 * A page over the others: the way back, its name once the large one is under the bar, and what else can be done. The
 * large one has the class headline.
 */
export function PageOver(properties: {
  title: string;
  class: string;
  style?: JSX.CSSProperties;
  back: () => void;
  to?: string; // where back leads
  end?: JSX.Element; // of the bar
  page?: (page: HTMLElement) => void;
  foot?: JSX.Element;
  children: JSX.Element;
}) {
  const [under, setUnder] = createSignal(false); // the large name reaches the bar
  const [past, setPast] = createSignal(false); // and is wholly behind it
  let whole!: HTMLElement;
  let bar!: HTMLElement;
  layer(
    () => properties.back(),
    () => whole,
  );
  farewell(() => whole);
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
          aria-label={properties.to ? `Back to ${properties.to}` : "Back"}
          onClick={() => properties.back()}
        >
          <Icon name="back" />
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

/** A panel from below: pull it down to close it. */
export function Sheet(properties: { title: string; close: () => void; children: JSX.Element; full?: boolean }) {
  const [pulled, setPulled] = createSignal(0);
  let whole!: HTMLDivElement;
  let panel!: HTMLDivElement;
  let start: number | undefined;
  const leave = () => properties.close();
  hush(); // it would lie on the title
  const end = () => {
    start = undefined;
    if (pulled() > 90) leave();
    else setPulled(0);
  };
  layer(
    leave,
    () => whole,
    () => panel,
  );
  farewell(() => whole);
  return (
    <div class="scrim" ref={whole}>
      <button type="button" class="back" tabindex="-1" aria-label="Close" onClick={leave} />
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
            start = event.clientY;
            if (!(event.target as Element).closest("button")) event.currentTarget.setPointerCapture(event.pointerId);
          }}
          onPointerMove={(event) => start !== undefined && setPulled(Math.max(0, event.clientY - start))}
          onPointerUp={end}
          onPointerCancel={end}
        >
          <h2>{bound(properties.title)}</h2>
          <button type="button" class="tool" aria-label="Close" onClick={leave}>
            <Icon name="close" />
          </button>
        </div>
        {properties.children}
      </div>
    </div>
  );
}
