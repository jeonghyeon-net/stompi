import { createEffect, createSignal, on, onCleanup, onMount, Show } from "solid-js";
import { bound } from "./layers";

type Part = { best: number; set: (size: number) => void };
/** Names of equal rank, which have one size: only one that is much longer than the others is smaller. */
export function createRank() {
  const parts = new Set<Part>();
  let late = false;
  const level = () => {
    late = false;
    const all = [...parts].filter(({ best }) => best).sort((one, other) => one.best - other.best);
    const usual = all[all.length >> 1]?.best ?? 0;
    const common = all.find(({ best }) => best >= usual * 0.55)?.best ?? 0;
    for (const { best, set } of all) set(Math.min(best, common));
  };
  const soon = () => {
    if (!late) queueMicrotask(level);
    late = true;
  };
  return {
    join: (part: Part) => {
      parts.add(part);
      onCleanup(() => {
        parts.delete(part);
        soon();
      });
    },
    soon,
  };
}

/** A text as large as its place allows, with whole letters. Only among a few sizes, so that few stand beside each other. */
export function Fitted(properties: {
  text: string;
  before?: string; // a number, on the same line
  sizes: number[];
  rank?: ReturnType<typeof createRank>;
}) {
  let place!: HTMLSpanElement;
  let whole!: HTMLSpanElement;
  let text!: HTMLSpanElement;
  const [cut, setCut] = createSignal(false);
  const set = (size: number) => {
    whole.style.fontSize = `${size}px`;
    const { lineHeight } = getComputedStyle(text);
    text.style.setProperty("--lines", `${Math.max(1, Math.floor(place.clientHeight / Number.parseFloat(lineHeight)))}`);
  };
  const part: Part = { best: 0, set };
  properties.rank?.join(part);
  const fit = () => {
    const [width, height] = [place.clientWidth, place.clientHeight];
    if (!width || !height) return;
    setCut(false);
    // a short name is not much larger than the others
    const sizes = properties.text ? properties.sizes.filter((size) => size < width * 0.3) : [];
    part.best =
      sizes.find((size) => {
        whole.style.fontSize = `${size}px`;
        return whole.scrollWidth <= width && whole.offsetHeight <= height;
      }) ?? 0;
    if (sizes.length && !part.best) {
      part.best = sizes[sizes.length - 1];
      setCut(true);
    }
    if (properties.rank) properties.rank.soon();
    else if (part.best) set(part.best);
  };
  onMount(() => {
    createEffect(on(() => [properties.text, properties.before, properties.sizes], fit));
    const watch = new ResizeObserver(fit);
    watch.observe(place);
    onCleanup(() => watch.disconnect());
    document.fonts.ready.then(fit);
  });
  return (
    <span class="fitted" ref={place}>
      <span ref={whole}>
        <Show when={properties.before}>
          <b>{properties.before}</b>
        </Show>
        <span classList={{ cut: cut() }} ref={text}>
          {bound(properties.text)}
        </span>
      </span>
    </span>
  );
}
