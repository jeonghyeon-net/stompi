import { batch, createSignal } from "solid-js";
import { setTab } from "./parts";
import { setStore, setTrail, setWaiting, type Where } from "./store";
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
  favorited: "Favorites",
  downloaded: "Downloaded",
  created: "Mine",
};

export const [feed, setFeed] = createSignal("search");
export const [filter, setFilter] = createSignal(nothing);
export const [creator, setCreator] = createSignal<Creator>();

export const change = (next: Partial<Search>) => setFilter({ ...filter(), ...next });

export const show = (name: string) =>
  batch(() => {
    if (creator()) setFilter(nothing);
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
export const showCreator = (who: Creator) => start({ creators: [who.username], sort: "downloads-all-time" }, who);
export const showNamed = (what: "makes" | "tags", name: string) => start({ [what]: [name] });

/** Looks for a tone for a place on the board. */
export const find = (where: Where, gears: string[], query: string) =>
  batch(() => {
    start({ gears, query });
    setWaiting(where);
    setTab("tones");
  });

export const toggle = (list: string[], item: string) =>
  list.includes(item) ? list.filter((one) => one !== item) : [...list, item];
