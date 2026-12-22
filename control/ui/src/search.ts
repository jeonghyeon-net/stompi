import { batch, createSignal } from "solid-js";
import { setStore, setTrail, waiting } from "./store";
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
  trending: "Trending",
  latest: "New",
  search: "All",
  creators: "Creators",
  favorited: "Favorites",
  downloaded: "Downloaded",
  created: "Mine",
};

export const [feed, setFeed] = createSignal("trending");
export const [filter, setFilter] = createSignal(nothing);
export const [creator, setCreator] = createSignal<Creator>();

/** Narrows the search, in a feed that can be searched. */
export const change = (next: Partial<Search>) =>
  batch(() => {
    setFilter({ ...filter(), ...next });
    if (["trending", "latest", "creators"].includes(feed())) setFeed("search");
  });

export const show = (name: string) =>
  batch(() => {
    if (creator()) setFilter(nothing);
    setCreator();
    setFeed(name);
  });

/** What is looked for, narrowed to what the waiting block can play. */
export const wanted = () => {
  const [now, folder] = [filter(), waiting()?.folder];
  if (!folder) return now;
  return { ...now, format: folder === "impulses" ? "ir" : now.format === "ir" ? "" : now.format };
};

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

export const toggle = (list: string[], item: string) =>
  list.includes(item) ? list.filter((one) => one !== item) : [...list, item];
