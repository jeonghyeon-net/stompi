import {
  type ComponentProps,
  children,
  createEffect,
  createMemo,
  createSignal,
  For,
  Index,
  type JSX,
  on,
  Show,
} from "solid-js";
import { Dynamic } from "solid-js/web";
import { Gear } from "./gear";
import { undoable } from "./history";
import { Icon } from "./icons";
import { bound, Sheet } from "./layers";
import { choose, createPedals, type Pedal, type Pedals } from "./pedals";
import { type Held, holding } from "./sorting";
import { act, rigState, takeBack, unknown } from "./state";

/** A line of a list. What is in it opens something, and what stands after that does more. */
export const Row = (properties: {
  picture?: JSX.Element;
  title: JSX.Element;
  lines?: (JSX.Element | false)[];
  end?: JSX.Element;
  open?: () => void;
  menu?: Held; // for one who holds it, or the other button of a mouse
  label?: boolean; // of a field inside
  current?: boolean;
  sought?: boolean;
  danger?: boolean;
  children?: JSX.Element;
}) => {
  const { held, ...hand } = holding((at, still) => properties.menu?.(at, still));
  return (
    <div class="row" classList={{ now: properties.current, sought: properties.sought }}>
      <Dynamic
        component={properties.label ? "label" : properties.open ? "button" : "div"}
        type={properties.open && "button"}
        class="open"
        classList={{ danger: properties.danger }}
        aria-current={properties.current || undefined}
        {...(properties.menu ? hand : {})}
        onClick={() => held() || properties.open?.()}
      >
        {properties.picture}
        <span class="text">
          <b class="short">{bound(properties.title)}</b>
          <For each={properties.lines?.filter(Boolean)}>{(line) => <small class="short">{line}</small>}</For>
        </span>
        {properties.end}
      </Dynamic>
      {properties.children}
    </div>
  );
};

export type Action = {
  label: string;
  run: (name: string) => unknown;
  danger?: boolean;
  icon?: string;
};
type Question = { title: string; text?: string; actions: Action[]; name?: string; of?: () => unknown } & Asking &
  Typing;
/** What is wrong with a name, while it is typed, and what something is called without one, if that can be. */
type Typing = { wrong?: (name: string) => string | undefined; without?: string };
/**
 * Whether it is about nothing in the pedal, where the menu of something stands, if it is one, and whether a finger
 * still holds that: it can be chosen from once the finger is up.
 */
type Asking = { here?: boolean; at?: DOMRect; held?: () => boolean };
const [question, setQuestion] = createSignal<Question>();
export const forget = () => void setQuestion();

/** Asks what to do, and returns whether that is still asked and how to end it. */
export const ask = (title: string, actions: Action[], text?: string, asking: Asking & Pick<Question, "of"> = {}) => {
  const mine = setQuestion({ title, text, actions, ...asking });
  const open = () => question() === mine;
  return { open, close: () => open() && forget() };
};

/** Asks the same, until what it is about changes. */
export const askOf = (of: () => unknown, title: string, actions: Action[], text?: string, asking: Asking = {}) =>
  ask(title, actions, text, { of, ...asking });

/** Asks for a name, in a sheet that stays until the pedal has it. */
export const name = (
  title: string,
  value: string,
  label: string,
  run: (name: string) => Promise<boolean>,
  typing: Typing = {},
) => void setQuestion({ title, name: value, actions: [{ label, run }], ...typing });

const steps: Record<string, number> = { ArrowDown: 1, ArrowUp: -1 };
/** What can be done, one below the other. The arrows of a keyboard go from one to the next. */
const Actions = (properties: { of: Action[]; choose: (action: Action) => void }) => {
  /** One that has no picture among others that do keeps the place for it. */
  const pictured = () => properties.of.some(({ icon }) => icon);
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the buttons in it are what is pressed
    <div
      class="box"
      onKeyDown={(event) => {
        const by = steps[event.key];
        if (!by) return;
        event.preventDefault();
        const all = [...event.currentTarget.querySelectorAll("button")];
        const now = all.indexOf(document.activeElement as HTMLButtonElement);
        all.at((now + by) % all.length)?.focus();
      }}
    >
      <For each={properties.of}>
        {(action) => (
          <Row
            picture={action.icon ? <Icon name={action.icon} /> : pictured() && <i class="icon" />}
            title={action.label}
            danger={action.danger}
            open={() => properties.choose(action)}
          />
        )}
      </For>
    </div>
  );
};

export function Questions() {
  const [text, setText] = createSignal("");
  const [busy, setBusy] = createSignal(false);
  const choose = async (asked: Question, action: Action) => {
    if (asked.name === undefined) {
      forget();
      return action.run("");
    }
    setBusy(true);
    if (await action.run(text().trim())) setQuestion((now) => (now === asked ? undefined : now));
    setBusy(false);
  };
  return (
    <Show when={question()} keyed>
      {(asked) => {
        setText(asked.name ?? "");
        createEffect(
          on(
            createMemo((last) => (rigState() ? asked.of?.() : last)),
            forget,
            { defer: true },
          ),
        );
        const typed = asked.name !== undefined;
        const wrong = () => asked.wrong?.(text().trim());
        return (
          <PedalSheet title={asked.title} close={forget} here={asked.here} at={asked.at} held={asked.held}>
            <Show when={asked.text}>
              <p class="dim">{asked.text}</p>
            </Show>
            <Show
              when={typed || asked.actions.length === 1}
              fallback={<Actions of={asked.actions} choose={(action) => choose(asked, action)} />}
            >
              <form
                class="ask"
                onSubmit={(event) => {
                  event.preventDefault();
                  choose(asked, asked.actions[0]);
                }}
              >
                <Show when={typed}>
                  <input
                    value={text()}
                    maxLength={60}
                    placeholder={asked.without}
                    aria-label="Name"
                    enterkeyhint="done"
                    ref={(input) => setTimeout(() => input.select())}
                    onInput={(event) => setText(event.currentTarget.value)}
                  />
                  <Show when={asked.wrong}>
                    <p class="wrong" role="status">
                      {wrong()}
                    </p>
                  </Show>
                </Show>
                <button
                  type="submit"
                  class="wide strong"
                  classList={{ danger: asked.actions[0].danger }}
                  disabled={busy() || (typed && !text().trim() && !asked.without) || !!wrong()}
                >
                  {asked.actions[0].label}
                </button>
              </form>
            </Show>
          </PedalSheet>
        );
      }}
    </Show>
  );
}

/** Takes back what was done last to the board. */
export const Undo = () => (
  <button type="button" class="tool undo" aria-label="Undo" disabled={!undoable()} onClick={takeBack}>
    <Icon name="undo" />
  </button>
);

export const Switch = (properties: { on: boolean; title: string; set: (on: boolean) => void }) => (
  <button
    type="button"
    class="switch"
    role="switch"
    aria-label={properties.title}
    aria-checked={properties.on}
    onClick={() => properties.set(!properties.on)}
  />
);

export const Chip = (properties: { on?: boolean; choose: () => void; label?: string; children: JSX.Element }) => (
  <button
    type="button"
    class="chip option"
    aria-label={properties.label}
    aria-pressed={properties.on}
    onClick={() => properties.choose()}
  >
    {properties.children}
  </button>
);

/** What narrows a list: a tap takes one away. */
export const Chosen = (properties: { of: { title: string; drop: () => void }[] }) => (
  <div class="chips chosen">
    <For each={properties.of}>
      {({ title, drop }) => (
        <Chip label={`Without ${title}`} choose={drop}>
          {title} <Icon name="close" />
        </Chip>
      )}
    </For>
  </div>
);

export function Search(properties: {
  title: string;
  value?: string;
  input: (words: string) => void;
  first?: boolean; // has the focus when what it is in opens
  enter?: () => void;
  children?: JSX.Element;
}) {
  const more = children(() => properties.children);
  return (
    <div class="search" classList={{ more: !!more() }}>
      <Icon name="search" />
      <input
        type="search"
        enterkeyhint="search"
        autocomplete="off"
        placeholder={properties.title}
        aria-label={properties.title}
        value={properties.value ?? ""}
        onInput={(event) => properties.input(event.currentTarget.value)}
        data-first={properties.first}
        onKeyDown={(event) => {
          const { key, currentTarget: field } = event;
          if (key === "Enter") return properties.enter ? properties.enter() : field.blur();
          if (key !== "Escape" || !field.value) return;
          // the first press empties it, the next one is for what it is in
          event.preventDefault();
          event.stopPropagation();
          field.value = "";
          properties.input("");
        }}
      />
      <Show when={properties.value}>
        <button type="button" class="tool clear" aria-label="Clear the search" onClick={() => properties.input("")}>
          <Icon name="close" />
        </button>
      </Show>
      {more()}
    </div>
  );
}

export const Missing = (properties: { icon?: string; title?: string; text?: string; children?: JSX.Element }) => (
  <div class="missing">
    <Show when={properties.icon}>{(name) => <Icon name={name()} />}</Show>
    <Show when={properties.title}>
      <h2>{properties.title}</h2>
    </Show>
    <Show when={properties.text}>
      <p class="dim">{properties.text}</p>
    </Show>
    {properties.children}
  </div>
);

/** Numbers side by side, with what they count. */
export const Numbers = (properties: { of: [title: string, value: JSX.Element][] }) => (
  <dl class="numbers">
    <For each={properties.of}>
      {([title, value]) => (
        <div>
          <dd>{value}</dd>
          <dt>{title}</dt>
        </div>
      )}
    </For>
  </dl>
);

/** What did not arrive, and the way to ask for it once more. */
export const Failed = (properties: { text: string; again: () => void }) => (
  <Missing icon="tones" text={properties.text}>
    <button type="button" class="wide" onClick={() => properties.again()}>
      Try again
    </button>
  </Missing>
);

/** What to do when there is no pedal. */
export const away = (name?: string) =>
  unknown()
    ? {
        title: `This device is new to ${name ? `“${name}”` : "the pedal"}`,
        text: "Hold the pedal’s button until its light blinks.",
      }
    : { title: "Looking for the pedal…", text: "Turn StomPi on, and keep this device near it." };
/** The same, with the pedals to choose from: on every page. */
export function Away(properties: { plain?: boolean }) {
  const pedals = createPedals();
  const said = () => {
    const now = pedals();
    const answers = now?.pedals.filter(({ id }) => id === (now.connected ?? now.wanted)) ?? [];
    const one = answers[0] ?? (now?.pedals.length === 1 ? now.pedals[0] : undefined);
    if (unknown() && one?.taken)
      return {
        title: away(one.name).title,
        text: "Close StomPi on the other device, then hold the pedal’s button until its light blinks.",
      };
    if (unknown() || !now) return away(one?.name);
    if (!now.bluetooth) return { title: "Bluetooth is off", text: "Turn it on, and let the app use it." };
    if (!now.choose) return away();
    if (now.pedals.some((pedal) => pedal.here && !pedal.taken))
      return { title: "Which pedal?", text: "Tap the one to play with." };
    const [used, more] = now.pedals.filter((pedal) => pedal.taken);
    return {
      title: used && !more ? `“${used.name}” is in use` : "The pedal is in use",
      text: now.pedals.some((pedal) => pedal.taken && pedal.known)
        ? "It gets free by itself soon after the other device closes StomPi."
        : "Close StomPi on the other device. Then hold the pedal’s button until its light blinks: this device is new to it.",
    };
  };
  return (
    <Missing icon={properties.plain ? undefined : "pedal"} {...said()}>
      <Around pedals={pedals()} />
    </Missing>
  );
}

/** The pedals to choose from, if there is more than one or it is in use. */
export function Around(properties: { pedals?: Pedals; all?: boolean; forget?: (pedal: Pedal) => void }) {
  const list = () => {
    const now = properties.pedals;
    const several = now && (properties.all || now.choose || now.pedals.filter((pedal) => pedal.here).length > 1);
    return several ? now.pedals.filter((pedal) => pedal.here || pedal.known) : [];
  };
  const free = (pedal: Pedal) => pedal.here && !pedal.taken;
  /** One that cannot be chosen now, and was: it says what would help. */
  const [refused, setRefused] = createSignal("");
  const state = (pedal: Pedal) => {
    if (pedal.id === refused() && !free(pedal))
      return (
        <span class="helps" role="status">
          {pedal.taken ? "Close StomPi on the other device first." : "Turn it on, near this device."}
        </span>
      );
    if (!pedal.here) return "Off, or far away";
    if (pedal.taken) return "In use by another device";
    if (pedal.id === properties.pedals?.connected)
      return pedal.known ? properties.all && "Plays now" : "New to this device";
    if (pedal.id === properties.pedals?.wanted) return "Connecting…";
    return pedal.known ? "Ready" : "New to this device";
  };
  return (
    <Show when={list().length}>
      <div class="box around">
        <Index each={list()}>
          {(pedal) => (
            <Row
              title={<span classList={{ dim: !free(pedal()) }}>{pedal().name || "StomPi"}</span>}
              lines={[state(pedal())]}
              current={pedal().id === properties.pedals?.connected}
              open={() => {
                setRefused(free(pedal()) ? "" : pedal().id);
                if (free(pedal())) act(() => choose(pedal()));
              }}
            >
              <Show when={properties.forget && pedal().known && pedal().id !== properties.pedals?.connected}>
                <button
                  type="button"
                  class="tool"
                  aria-label={`Forget ${pedal().name}`}
                  onClick={() => properties.forget?.(pedal())}
                >
                  <Icon name="trash" />
                </button>
              </Show>
            </Row>
          )}
        </Index>
      </div>
    </Show>
  );
}

/** A sheet about the pedal. While that is away it waits, and what is in it stays as it is. */
export function PedalSheet(properties: ComponentProps<typeof Sheet> & { here?: boolean }) {
  const there = () => properties.here || !!rigState();
  const met = createMemo((before) => before || there(), false);
  return (
    <Sheet
      title={properties.title}
      close={properties.close}
      full={properties.full && there()}
      side={properties.side}
      clear={properties.clear}
      end={properties.end}
      at={properties.at}
      held={properties.held}
    >
      <Show when={met()}>
        <div class="inside" hidden={!there()}>
          {properties.children}
        </div>
      </Show>
      <Show when={!there()}>
        <Away />
      </Show>
    </Sheet>
  );
}

/** The pictures that did not come. They are asked for again once the internet is back. */
const [lost, setLost] = createSignal<string[]>([]);
addEventListener("online", () => setLost([]));

/** A picture from the internet, or what stands for it without one. */
export function Picture(properties: { of?: string | null; class: string; children: JSX.Element }) {
  const [shown, setShown] = createSignal(false);
  return (
    <span class={properties.class}>
      <Show when={properties.of && !lost().includes(properties.of)} fallback={properties.children}>
        <img
          src={properties.of ?? ""}
          alt=""
          loading="lazy"
          decoding="async"
          classList={{ shown: shown() }}
          onLoad={() => setShown(true)}
          onError={() => setLost([...lost(), properties.of ?? ""])}
        />
      </Show>
    </span>
  );
}

/** The picture of a tone, or the gear that plays it. */
export const Photo = (properties: { kind: string; look?: string; photo?: string | null }) => (
  <Picture class="photo" of={properties.photo}>
    <Gear kind={properties.kind} look={properties.look} />
  </Picture>
);

export const Face = (properties: { of?: string | null }) => (
  <Picture class="avatar" of={properties.of}>
    <Icon name="person" />
  </Picture>
);

/** A page for the phone's browser. */
export const Link = (properties: { to: string; children?: JSX.Element }) => (
  <Show when={/^https?:/.test(properties.to)}>
    <a class="link" href={properties.to} target="_blank" rel="noreferrer">
      {properties.children ?? properties.to.replace(/^https?:\/\/(www\.)?/, "").replace(/\/?(\?.*)?$/, "")}
    </a>
  </Show>
);
