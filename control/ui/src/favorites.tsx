import { createSignal } from "solid-js";
import { Icon } from "./icons";

const kept = "favorites";
/** The gear and the tones with a star, which this phone keeps. */
export const [favorites, setFavorites] = createSignal<string[]>(JSON.parse(localStorage.getItem(kept) ?? "[]"));
export const prefer = (one: string, on = true) => {
  const others = favorites().filter((other) => other !== one);
  setFavorites(on ? [...others, one] : others);
  localStorage.setItem(kept, JSON.stringify(favorites()));
};

export const Star = (properties: { of: string; title: string }) => (
  <button
    type="button"
    class="tool star"
    classList={{ lit: favorites().includes(properties.of) }}
    aria-label={`Favorite: ${properties.title}`}
    aria-pressed={favorites().includes(properties.of)}
    onClick={() => prefer(properties.of, !favorites().includes(properties.of))}
  >
    <Icon name="star" />
  </button>
);
