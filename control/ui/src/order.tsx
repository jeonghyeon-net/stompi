import { Icon } from "./icons";
import { setAsked } from "./turn";

export const sorts = {
  "": "Best match",
  trending: "Trending",
  "downloads-all-time": "Most downloads",
  newest: "Newest",
  oldest: "Oldest",
};

/** In which order a list is, and the way to another. */
export function Order(properties: { of: Record<string, string>; now: string; set: (name: string) => void }) {
  const keys = Object.keys(properties.of);
  const range = {
    title: "Sort by",
    unit: "",
    min: 0,
    max: keys.length - 1,
    defaultValue: 0,
    log: false,
    choices: Object.values(properties.of),
  };
  return (
    <button
      type="button"
      class="order"
      onClick={() =>
        setAsked({
          range,
          here: true,
          value: () => keys.indexOf(properties.now),
          set: (index) => properties.set(keys[index]),
        })
      }
    >
      {properties.of[properties.now]} <Icon name="list" />
    </button>
  );
}
