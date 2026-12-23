import { For, Show } from "solid-js";
import {
  afoot,
  blockOf,
  deed,
  doing,
  footed,
  inShort,
  type Slot,
  setBinding,
  setPutting,
  severalScenes,
  share,
  slotName,
  thing,
  under,
} from "./feet";
import { Icon } from "./icons";
import { Row } from "./parts";
import { differs, type Hold, setAsked } from "./turn";

/** Leads to what the scenes and the feet do with a knob: a finger only taps it, a mouse has this. */
export const More = (properties: { hold: Hold; always?: boolean }) => (
  <Show when={footed(properties.hold)}>
    <button
      type="button"
      class="beyond"
      classList={{ always: properties.always }}
      tabindex={properties.always ? 0 : -1}
      aria-label={`More for ${properties.hold.range.title}`}
      onPointerDown={(event) => event.stopPropagation()}
      onPointerUp={(event) => event.stopPropagation()}
      onDblClick={(event) => event.stopPropagation()}
      onClick={() => setAsked(properties.hold.exact ?? properties.hold)}
    >
      <Icon name="more" />
    </button>
  </Show>
);

/** Whether all scenes share a knob, and which pedal moves it. */
export function Shared(properties: { hold: Hold }) {
  const { hold } = properties;
  const mine = () => thing(hold);
  const on = () => {
    const one = mine();
    return one ? under(one) : [];
  };
  /** What else a switch or a pedal does. */
  const others = (slot: Slot) => {
    const rest = doing(slot).what?.targets.filter(
      (one) => one.knob !== hold.parameter || blockOf(one)?.id !== hold.block,
    );
    return !!rest?.length && `Together with ${inShort(slot, deed(rest))}`;
  };
  return (
    <Show when={footed(hold)}>
      <Show when={severalScenes()}>
        <div class="control words" role="radiogroup" aria-label="Scenes" style={{ "--across": 2 }}>
          <span>Scenes</span>
          <div>
            <For each={[true, false]}>
              {(all) => (
                // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
                <button
                  type="button"
                  class="option"
                  role="radio"
                  aria-checked={differs(hold) !== all}
                  onClick={() => differs(hold) === all && share(hold, all)}
                >
                  {all ? "The same in all scenes" : "Only in this scene"}
                </button>
              )}
            </For>
          </div>
        </div>
      </Show>
      <Show when={afoot()}>
        <div class="box">
          <For each={on()}>
            {(slot) => (
              <Row
                picture={<Icon name={slot.pedal ? "treadle" : "switch"} />}
                title={`On ${slotName(slot).toLowerCase()}`}
                lines={[others(slot)]}
                end={<Icon name="next" />}
                open={() => {
                  setAsked();
                  setBinding(slot);
                }}
              />
            )}
          </For>
          <Show when={!on().length}>
            <Row
              picture={<Icon name="treadle" />}
              title="Move it by foot"
              end={<Icon name="next" />}
              open={() => {
                const one = mine();
                setAsked();
                setPutting(one);
              }}
            />
          </Show>
        </div>
      </Show>
    </Show>
  );
}
