import { batch, createEffect, createMemo, createRoot, createSignal, on } from "solid-js";
import { setTab, tab } from "./layers";
import { rigState } from "./state";
import { setStore, setTrail, setWaiting, store, trail, type Where, waiting } from "./store";
import type { Creator, Page, Search, Tone } from "./tone3000";
import { chain } from "./turn";

export const nothing: Search = {
  query: "",
  sort: "",
  format: "",
  architecture: "",
  gears: [],
  sizes: [],
  makes: [],
  tags: [],
  creators: [],
  calibrated: false,
  verified: false,
};
export const feeds: Record<string, string> = {
  search: "All",
  latest: "New",
  creators: "Creators",
  favorited: "Liked",
  downloaded: "Downloaded",
  created: "Mine",
};

export const [feed, setFeed] = createSignal("search");
export const [filter, setFilter] = createSignal(nothing);

export const change = (next: Partial<Search>) => setFilter({ ...filter(), ...next });

const start = (next: Partial<Search>) =>
  batch(() => {
    setTrail([]);
    setStore(true);
    setFilter({ ...nothing, ...next });
    setFeed("search");
  });
/** Shows somebody, over what led there, or in place of that when the list beside it did. */
export const showCreator = (who: Creator, first = false) => setTrail(first ? [who] : [...trail(), who]);
export const showNamed = (what: "makes" | "tags", name: string) => start({ [what]: [name] });

/**
 * The pages of a list, each tone once: one with A1 and A2 models is found twice. What comes after a tone that is
 * not known yet waits for it.
 */
export function unseen(ask: (page: number) => Promise<Page<Tone>>) {
  let seen = new Set<number>();
  let early: Tone[] = [];
  return async (page: number) => {
    const found = await ask(page);
    if (page === 1) [seen, early] = [new Set(), []];
    const fresh = found.data.filter(({ id }) => !seen.has(id) && seen.add(id));
    const { order } = found;
    if (!order) return { ...found, data: fresh };
    const all = [...early, ...fresh].sort((one, other) => order.of(one) - order.of(other));
    early = all.filter((tone) => order.of(tone) > order.until);
    return { ...found, data: all.filter((tone) => order.of(tone) <= order.until) };
  };
}

let restore: (() => void) | undefined;
/** Looks for a tone for a place on the board. What was looked for before comes back when that is over. */
export const find = (where: Where, gears: string[], query: string) => {
  const [words, list, explored, tones] = [filter(), feed(), store(), trail()];
  restore ??= () => {
    setFilter(words);
    setFeed(list);
    setStore(explored);
    setTrail(tones);
  };
  batch(() => {
    start({ gears, query });
    setWaiting(where);
    setTab("tones");
  });
};
createRoot(() => {
  createEffect(
    on(waiting, (now) => {
      if (now) return;
      batch(() => restore?.());
      restore = undefined;
    }),
  );
  /** Whoever goes elsewhere does not look for it any more, and another board has no place for it. */
  const over = () => {
    const replaced = waiting()?.replace;
    return tab() !== "tones" || (replaced !== undefined && !chain.some(({ id }) => id === replaced));
  };
  createEffect(() => waiting() && over() && setWaiting());
  createEffect(
    on(
      createMemo<number | undefined>((last) => rigState()?.preset ?? last),
      () => setWaiting(),
      { defer: true },
    ),
  );
});

export const toggle = (list: string[], item: string) =>
  list.includes(item) ? list.filter((one) => one !== item) : [...list, item];
