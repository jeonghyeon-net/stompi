import { createSignal } from "solid-js";
import { Icon } from "./icons";
import { toggle } from "./search";

const kept = "favorites";
/** The gear and the tones with a star, which this phone keeps. */
export const [favorites, setFavorites] = createSignal<string[]>(JSON.parse(localStorage.getItem(kept) ?? "[]"));

export const Star = (properties: { of: string; title: string }) => (
  <button
    type="button"
    class="tool star"
    classList={{ lit: favorites().includes(properties.of) }}
    aria-label={`Favorite: ${properties.title}`}
    aria-pressed={favorites().includes(properties.of)}
    onClick={() => {
      setFavorites(toggle(favorites(), properties.of));
      localStorage.setItem(kept, JSON.stringify(favorites()));
    }}
  >
    <Icon name="star" />
  </button>
);
