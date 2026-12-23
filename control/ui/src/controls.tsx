import { createEffect, createSignal, For, on, Show } from "solid-js";
import { More, Shared } from "./footing";
import { Icon } from "./icons";
import { byFinger } from "./layers";
import { PedalSheet, Switch } from "./parts";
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
  signs,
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

/** What something is now. Where others stand beside or below, it takes the room of its largest value from the start. */
function Value(properties: { hold: Hold; steady?: boolean }) {
  const { hold } = properties;
  const { range } = hold;
  const One = (one: { value: number; unseen?: boolean }) => {
    const unit = () => describe(range, one.value)[1];
    return (
      <span classList={{ unseen: one.unseen, tight: /^[%°]$/.test(unit()) }} aria-hidden={one.unseen}>
        {describe(range, one.value)[0]}
        <Show when={unit()}>
          {" "}
          <small>{unit()}</small>
        </Show>
      </span>
    );
  };
  const extremes = range.choices.length ? range.choices.map((_, index) => range.min + index) : [range.min, range.max];
  return (
    <b classList={{ said: !!range.choices.length, worded: range.unit.length > 5 }}>
      <For each={properties.steady ? extremes : []}>{(value) => <One value={value} unseen />}</For>
      <One value={hold.value()} />
    </b>
  );
}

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
        <i>
          <i
            class="fill"
            style={{
              left: middle ? `${low() * 100}%` : "-3px",
              right: `${100 - high() * 100}%`,
            }}
          />
          <i class="thumb" style={{ left: `${portion(hold) * 100}%` }} />
        </i>
      </i>
    </div>
  );
}

const [from, sweep] = [135, 270]; // degrees, where a knob begins and how far it turns
const spot = (part: number, radius: number) => {
  const angle = ((from + sweep * part) * Math.PI) / 180;
  return `${32 + radius * Math.cos(angle)} ${32 + radius * Math.sin(angle)}`;
};
const arc = (start: number, end: number) =>
  `M${spot(start, 28)}A28 28 0 ${(end - start) * sweep > 180 ? 1 : 0} 1 ${spot(end, 28)}`;

/** A knob, with its value above it where no finger covers it. With an arrow, a tap opens the list of what it has. */
export function Knob(properties: { hold: Hold; title?: string; list?: boolean }) {
  const { hold } = properties;
  const { range } = hold;
  const middle = range.min < 0 && range.max > 0 ? -range.min / (range.max - range.min) : 0;
  const now = () => portion(hold);
  return (
    <div class="control cell knob" {...slide(hold, true)} {...spoken(hold)}>
      <span>{properties.title ?? range.title}</span>
      <Value hold={hold} steady />
      <More hold={hold} />
      <svg viewBox="0 0 64 64" aria-hidden="true">
        <path d={arc(0, 1)} />
        <Show when={properties.list}>
          <path class="arrow" d="M27 54l5 5 5-5" />
        </Show>
        <Show when={!properties.list && Math.abs(now() - middle) > 0.002}>
          <path class="lit" d={arc(Math.min(now(), middle), Math.max(now(), middle))} />
        </Show>
        <circle cx="32" cy="32" r="20" />
        <path class="hand" d={`M${spot(now(), 9)}L${spot(now(), 18)}`} />
      </svg>
    </div>
  );
}

/** Whether a control takes a whole row: a few words side by side. */
export const isRow = ({ choices }: Hold["range"]) =>
  choices.length > 1 && choices.length < 7 && choices.length !== 5 && choices.join() !== "off,on";

/** A switch, a few words side by side, or one of many from a list. */
export function Choice(properties: { hold: Hold }) {
  const { hold } = properties;
  const { title, choices } = hold.range;
  if (choices.join() === "off,on")
    return (
      <div class="control cell" {...signs(hold)}>
        <span>{title}</span>
        <Value hold={hold} steady />
        <More hold={hold} always />
        <Switch title={title} on={chosen(hold) === 1} set={(on) => choose(hold, +on)} />
      </div>
    );
  if (isRow(hold.range))
    return (
      <div
        class="control words"
        classList={{ beside: `${title}${choices.join("")}`.length < 28 && choices.length < 4 }}
        style={{
          "--across":
            choices.length === 4 && (choices.join().length > 28 || choices.some((choice) => choice.length > 8))
              ? 2
              : Math.min(choices.length, choices.length > 4 ? 3 : 4),
        }}
        role="radiogroup"
        aria-label={title}
        {...signs(hold)}
      >
        <span>{title}</span>
        <More hold={hold} always />
        <div>
          <For each={choices}>
            {(choice, index) => (
              // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
              <button
                type="button"
                class="option"
                role="radio"
                aria-checked={index() === chosen(hold)}
                onClick={() => choose(hold, index())}
              >
                {noteName(choice)}
              </button>
            )}
          </For>
        </div>
      </div>
    );
  const place = (to: number) => {
    const next = limit(Math.round(to), hold.range.min, hold.range.max);
    if (next === Math.round(hold.value())) return;
    knock(8);
    hold.set(next);
  };
  return <Knob hold={{ ...hold, set: place, next: (by) => place(hold.value() + Math.sign(by)), exact: hold }} list />;
}

/** Two beside each other instead of three */
const pairs = (choices: string[]) => choices.length === 4 || choices.some((choice) => noteName(choice).length > 13);

/** The sheet for a precise value, or for a long list. */
export const Asked = () => (
  <Show when={asked()} keyed>
    {(hold) => (
      <PedalSheet title={hold.range.title} close={() => setAsked()} here={hold.here}>
        <Show when={hold.range.choices.length} fallback={<Exact hold={hold} />}>
          <div class="choices" classList={{ pairs: pairs(hold.range.choices) }}>
            <For each={hold.range.choices}>
              {(choice, index) => (
                <button
                  type="button"
                  class="option"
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
        <Shared hold={hold} />
      </PedalSheet>
    )}
  </Show>
);

function Exact(properties: { hold: Hold }) {
  const { hold } = properties;
  const { range, ends } = hold;
  const [least, most] = [said(range, range.min), said(range, range.max)];
  return (
    <>
      <Stepper hold={hold} done={() => setAsked()} />
      <p class="dim center">{ends ? `${least} ${ends[0]}, ${most} ${ends[1]}` : `${least} to ${most}`}</p>
      <button type="button" class="wide" onClick={() => hold.set(range.defaultValue)}>
        Back to {said(range, range.defaultValue)}
      </button>
    </>
  );
}

/** A number to type, or to step up and down. */
export function Stepper(properties: { hold: Hold; done?: () => void }) {
  const { hold } = properties;
  const { range } = hold;
  const [text, setText] = createSignal("");
  // as it is shown, but always in its own unit
  const plain = (value: number) => {
    const digits = describe(range, value)[1] === range.unit ? describe(range, value)[0].split(".")[1]?.length : 0;
    return value.toFixed(digits ?? 0).replace("-", "−");
  };
  createEffect(on(hold.value, (value) => setText(plain(value))));
  const keep = () => {
    const to = Number.parseFloat(text().replace(",", ".").replace("−", "-"));
    if (Number.isFinite(to) && text() !== plain(hold.value())) hold.set(limit(to, range.min, range.max));
    setText(plain(hold.value()));
  };
  const Step = (properties: { by: 1 | -1 }) => (
    <button
      type="button"
      class="round"
      aria-label={properties.by < 0 ? "Less" : "More"}
      onClick={() => nudge(hold, properties.by)}
    >
      <Icon name={properties.by < 0 ? "minus" : "plus"} />
    </button>
  );
  return (
    <form
      class="exact"
      onSubmit={(event) => {
        event.preventDefault();
        keep();
        if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
        properties.done?.();
      }}
    >
      <Step by={-1} />
      <label>
        <input
          inputmode={range.min < 0 ? "text" : "decimal"}
          enterkeyhint="done"
          autocomplete="off"
          aria-label={range.title}
          value={text()}
          ref={(input) => properties.done && !byFinger() && setTimeout(() => input.select())}
          onFocus={(event) => event.currentTarget.select()}
          onInput={(event) => setText(event.currentTarget.value)}
          onKeyDown={(event) => event.key === "Escape" && setText(plain(hold.value()))}
          onBlur={keep}
        />
        <Show when={!/^[%°]?$/.test(range.unit)}>
          <small>{range.unit}</small>
        </Show>
      </label>
      <Step by={1} />
    </form>
  );
}
