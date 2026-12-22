import { createEffect, createSignal, For, on, Show } from "solid-js";
import { Icon, Sheet, Switch } from "./parts";
import {
  asked,
  describe,
  type Hold,
  knock,
  limit,
  noteName,
  nudge,
  portion,
  said,
  setAsked,
  slide,
  spoken,
} from "./turn";
import "./controls.css";

const chosen = (hold: Hold) => Math.round(hold.value() - hold.range.min);
const choose = (hold: Hold, index: number) => {
  const count = hold.range.choices.length;
  knock(8);
  hold.set(hold.range.min + ((index + count) % count));
};

const Value = (properties: { hold: Hold }) => (
  <b>
    {describe(properties.hold.range, properties.hold.value())[0]}
    <small>{describe(properties.hold.range, properties.hold.value())[1]}</small>
  </b>
);

/** Something to slide, as wide as the page, with its value always in sight. */
export function Bar(properties: { hold: Hold; tall?: boolean }) {
  const { hold } = properties;
  const { range } = hold;
  const middle = range.min < 0 && range.max > 0 ? -range.min / (range.max - range.min) : 0;
  const low = () => Math.min(middle, portion(hold));
  const high = () => Math.max(middle, portion(hold));
  return (
    <div class="control bar" classList={{ tall: properties.tall }} {...slide(hold)} {...spoken(hold)}>
      <span>{range.title}</span>
      <Value hold={hold} />
      <i class="track">
        <i style={{ left: `${low() * 100}%`, right: `${100 - high() * 100}%` }} />
        <i class="thumb" style={{ left: `${portion(hold) * 100}%` }} />
      </i>
    </div>
  );
}

/** A switch, a few words side by side, or one of many with the ones beside it a tap away. */
export function Choice(properties: { hold: Hold }) {
  const { hold } = properties;
  const { title, choices } = hold.range;
  if (choices.join() === "off,on")
    return (
      <div class="control">
        <span>{title}</span>
        <Switch title={title} on={chosen(hold) === 1} set={(on) => choose(hold, +on)} />
      </div>
    );
  if (choices.length <= 6)
    return (
      <div
        class="control words"
        classList={{ full: choices.join().length > 24, four: choices.length === 4 }}
        role="radiogroup"
        aria-label={title}
      >
        <span>{title}</span>
        <div>
          <For each={choices}>
            {(choice, index) => (
              // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
              <button
                type="button"
                role="radio"
                aria-checked={index() === chosen(hold)}
                onClick={() => choose(hold, index())}
              >
                {choice}
              </button>
            )}
          </For>
        </div>
      </div>
    );
  return (
    <div class="control many">
      <button type="button" class="open" onClick={() => setAsked(hold)}>
        <span>{title}</span>
        <Value hold={hold} />
      </button>
      <button
        type="button"
        class="tool"
        aria-label={`${title}: previous`}
        onClick={() => choose(hold, chosen(hold) - 1)}
      >
        <Icon name="back" />
      </button>
      <button type="button" class="tool" aria-label={`${title}: next`} onClick={() => choose(hold, chosen(hold) + 1)}>
        <Icon name="next" />
      </button>
    </div>
  );
}

/** The sheet for a precise value, or for a long list. */
export const Asked = () => (
  <Show when={asked()} keyed>
    {(hold) => (
      <Sheet title={hold.range.title} close={() => setAsked()}>
        <Show when={hold.range.choices.length} fallback={<Exact hold={hold} />}>
          <div class="choices">
            <For each={hold.range.choices}>
              {(choice, index) => (
                <button
                  type="button"
                  aria-pressed={index() === chosen(hold)}
                  onClick={() => {
                    choose(hold, index());
                    setAsked();
                  }}
                >
                  {noteName(choice)}
                </button>
              )}
            </For>
          </div>
        </Show>
      </Sheet>
    )}
  </Show>
);

function Exact(properties: { hold: Hold }) {
  const { hold } = properties;
  const { range } = hold;
  const [text, setText] = createSignal("");
  createEffect(on(hold.value, (value) => setText(String(+value.toFixed(2)))));
  const keep = () => {
    const to = Number.parseFloat(text().replace(",", "."));
    if (Number.isFinite(to)) hold.set(limit(to, range.min, range.max));
    setText(String(+hold.value().toFixed(2)));
  };
  return (
    <>
      <form
        class="exact"
        onSubmit={(event) => {
          event.preventDefault();
          keep();
          setAsked();
        }}
      >
        <button type="button" aria-label="Less" onClick={() => nudge(hold, -1)}>
          <Icon name="minus" />
        </button>
        <label>
          <input
            inputmode={range.min < 0 ? "text" : "decimal"}
            enterkeyhint="done"
            autocomplete="off"
            aria-label={range.title}
            value={text()}
            onFocus={(event) => event.currentTarget.select()}
            onInput={(event) => setText(event.currentTarget.value)}
            onBlur={keep}
          />
          <small>{range.unit || " "}</small>
        </label>
        <button type="button" aria-label="More" onClick={() => nudge(hold, 1)}>
          <Icon name="plus" />
        </button>
      </form>
      <p class="dim center">
        {said(range, range.min)} to {said(range, range.max)}
      </p>
      <button type="button" class="wide" onClick={() => hold.set(range.defaultValue)}>
        Back to {said(range, range.defaultValue)}
      </button>
    </>
  );
}
