import { batch, createEffect, createRoot, createSignal, on } from "solid-js";
import { setTab } from "./layers";
import { setStore, setTrail, setWaiting, store, trail, type Where, waiting } from "./store";
import type { Creator, Search } from "./tone3000";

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
  creators: "Creators",
  favorited: "Liked",
  downloaded: "Downloaded",
  created: "Mine",
};

export const [feed, setFeed] = createSignal("search");
export const [filter, setFilter] = createSignal(nothing);
export const [creator, setCreator] = createSignal<Creator>();

/** The gear to choose from while a place on the board waits. */
const wanted = () => (waiting() ? filter().gears : []);

export const change = (next: Partial<Search>) => setFilter({ ...filter(), ...next });

export const show = (name: string) =>
  batch(() => {
    if (creator()) setFilter({ ...nothing, gears: wanted() });
    setCreator();
    setFeed(name);
  });

const start = (next: Partial<Search>, who?: Creator) =>
  batch(() => {
    setTrail([]);
    setStore(true);
    setCreator(who);
    setFilter({ ...nothing, ...next });
    setFeed("search");
  });
export const showCreator = (who: Creator) =>
  start({ creators: [who.username], gears: wanted(), sort: "downloads-all-time" }, who);
export const showNamed = (what: "makes" | "tags", name: string) => start({ [what]: [name] });

let restore: (() => void) | undefined;
/** Looks for a tone for a place on the board. What was looked for before comes back when that is over. */
export const find = (where: Where, gears: string[], query: string) => {
  const [words, list, who, explored, tones] = [filter(), feed(), creator(), store(), trail()];
  restore ??= () => {
    setFilter(words);
    setFeed(list);
    setCreator(who);
    setStore(explored);
    setTrail(tones);
  };
  batch(() => {
    start({ gears, query });
    setWaiting(where);
    setTab("tones");
  });
};
createRoot(() =>
  createEffect(
    on(waiting, (now) => {
      if (now) return;
      batch(() => restore?.());
      restore = undefined;
    }),
  ),
);

export const toggle = (list: string[], item: string) =>
  list.includes(item) ? list.filter((one) => one !== item) : [...list, item];
