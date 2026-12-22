import { createEffect, createSignal, For, type JSX, on, onCleanup, Show } from "solid-js";
import type { Page } from "./tone3000";

/** A list that gets its next page before its end comes into sight. */
export function Pages<Item>(properties: {
  key: unknown;
  load: (page: number) => Promise<{ data: Item[] } & Partial<Page<Item>>>;
  children: (item: Item) => JSX.Element;
  class: string;
  bone: JSX.Element;
  empty: string;
}) {
  const [items, setItems] = createSignal<Item[]>([]);
  const [state, setState] = createSignal<"busy" | "more" | "end" | "failed">("busy");
  const [problem, setProblem] = createSignal("");
  let next = 1;
  let turn = 0;
  const load = async () => {
    const mine = turn;
    setState("busy");
    try {
      const page = await properties.load(next);
      if (mine !== turn) return;
      next++;
      setItems([...items(), ...page.data]);
      setState(next <= (page.total_pages ?? 1) ? "more" : "end");
    } catch (thrown) {
      if (mine !== turn) return;
      setProblem((thrown as Error).message);
      setState("failed");
    }
  };
  createEffect(
    on(
      () => properties.key,
      () => {
        turn++;
        next = 1;
        setItems([]);
        load();
      },
    ),
  );
  const seen = new IntersectionObserver(
    (entries) => entries.some((entry) => entry.isIntersecting) && state() === "more" && load(),
    {
      rootMargin: "900px",
    },
  );
  onCleanup(() => seen.disconnect());
  return (
    <>
      <div class={properties.class}>
        <For each={items()}>{properties.children}</For>
        <Show when={state() === "busy"}>
          <For each={Array(items().length ? 2 : 7)}>{() => properties.bone}</For>
        </Show>
      </div>
      <Show when={state() === "end" && !items().length}>
        <p class="missing dim">{properties.empty}</p>
      </Show>
      <Show when={state() === "failed"}>
        <div class="missing">
          <p class="dim">{problem()}</p>
          <button type="button" class="chip" onClick={load}>
            Try again
          </button>
        </div>
      </Show>
      <Show when={state() === "more"}>
        <div ref={(end) => seen.observe(end)} />
      </Show>
    </>
  );
}
