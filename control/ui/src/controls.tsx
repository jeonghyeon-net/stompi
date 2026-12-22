import { createSignal, For, type JSX, Match, Show, Switch } from "solid-js";
import { at, type Control, type Face, Foot, faceOf, legible } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { hasPart, Picture } from "./hardware";
import { Curve, Loop, Microphone, Screen, Treadle, Window } from "./machines";
import { parameters, parametricEqualizer } from "./names";
import { act, rig } from "./state";
import { describe, dial, type Hold, knock, portion, setChoosing, setTyping, spoken, turn, value } from "./turn";
import "./controls.css";

type Shown = {
  control: Control;
  hold: Hold;
  room: number; // to the next control beside it
  idle: boolean; // turning it changes nothing now
};

const place = ({ x, y, size }: Control, room: number) => ({
  ...at(x, y),
  "--size": `${size}px`,
  "--room": `${room}px`,
});
const text = (hold: Hold) => describe(hold.range, hold.value())[0];
const chosen = (hold: Hold) => Math.round(hold.value() - hold.range.min);

/** What a control is called: tap it to type a value. */
const Label = (properties: Shown) => {
  const open = () => (properties.hold.range.choices.length ? setChoosing : setTyping)(properties.hold);
  const { onPointerDown, onPointerMove, onPointerUp, onPointerCancel } = dial({ hold: properties.hold, tap: open });
  return (
    <button
      type="button"
      class="label"
      classList={{ long: properties.hold.range.title.length > 12, idle: properties.idle }}
      style={{
        left: `${properties.control.x}px`,
        top: `${properties.control.y - properties.control.size / 2 - 5}px`,
        width: `${properties.room - 4}px`,
      }}
      aria-label={`Set ${properties.hold.range.title}`}
      {...{ onPointerDown, onPointerMove, onPointerUp, onPointerCancel }}
      onClick={(event) => event.detail === 0 && open()} // from a keyboard or a screen reader
    >
      <span>{properties.hold.range.title.replace(/ (\d)/g, "\u00a0$1")}</span>
    </button>
  );
};

const Choice = (properties: Shown) => (
  <span
    class="choice-name"
    style={{ left: `${properties.control.x}px`, top: `${properties.control.y + properties.control.size / 2 + 2}px` }}
  >
    {text(properties.hold)}
  </span>
);

const Knob = (properties: Shown & { look: string; led: string }) => (
  <span
    class="control-knob anchor"
    classList={{ idle: properties.idle }}
    style={place(properties.control, properties.room)}
    {...dial({ hold: properties.hold })}
    {...spoken(properties.hold)}
  >
    <Picture
      of={hasPart(properties.look) ? properties.look : "fluted"}
      size={properties.control.size}
      angle={-135 + 270 * portion(properties.hold)}
      tint={properties.led}
    />
  </span>
);

function Select(properties: Shown) {
  const choices = properties.hold.range.choices;
  const last = choices.length - 1;
  const angle = (index: number) => (index / last - 0.5) * Math.min(270, last * 42);
  return (
    <>
      <span
        class="control-knob anchor"
        classList={{ idle: properties.idle }}
        style={place(properties.control, properties.room)}
        {...dial({ hold: properties.hold, tap: () => setChoosing(properties.hold) })}
        {...spoken(properties.hold)}
      >
        <For each={choices}>
          {(_, index) => (
            <i
              class="stop"
              classList={{ now: index() === chosen(properties.hold) }}
              style={{ transform: `rotate(${angle(index())}deg) translateY(${-properties.control.size / 2 - 2}px)` }}
            />
          )}
        </For>
        <Picture of="select" size={properties.control.size} angle={angle(chosen(properties.hold))} />
      </span>
      <Choice {...properties} />
    </>
  );
}

function Toggle(properties: Shown) {
  const { choices, min, title } = properties.hold.range;
  // the pictures are up, middle and down; the first choice is down
  const frame = () => (choices.length === 2 ? 2 - 2 * chosen(properties.hold) : 2 - chosen(properties.hold));
  return (
    <>
      <button
        type="button"
        class="control-knob anchor"
        classList={{ idle: properties.idle }}
        style={place(properties.control, properties.room)}
        aria-label={`${title}: ${text(properties.hold)}`}
        onClick={() => {
          knock(8);
          properties.hold.set(min + ((chosen(properties.hold) + 1) % choices.length));
        }}
      >
        <Picture of="toggle" size={properties.control.size * 0.86} frame={frame()} />
      </button>
      <Choice {...properties} />
    </>
  );
}

function Sync(properties: Shown) {
  const words = () => text(properties.hold).split(" ");
  return (
    <span
      class="control-knob anchor sync"
      classList={{ on: chosen(properties.hold) > 0 }}
      style={place(properties.control, properties.room)}
      {...dial({ hold: properties.hold, tap: () => setChoosing(properties.hold) })}
      {...spoken(properties.hold)}
    >
      <Picture of="sync" size={properties.control.size} />
      <b>
        {words()[0]}
        <Show when={words()[1]}>
          <small>{words()[1]}</small>
        </Show>
      </b>
    </span>
  );
}

function Fader(properties: Shown) {
  const travel = properties.control.size - 34;
  return (
    <span
      class="fader anchor"
      style={{ ...place(properties.control, properties.room), height: `${properties.control.size}px` }}
      {...dial({ hold: properties.hold, travel, direct: true })}
      {...spoken(properties.hold)}
    >
      <i class="slot" />
      <span class="fader-cap" style={{ transform: `translateY(${(0.5 - portion(properties.hold)) * travel}px)` }}>
        <Picture of="fader-vertical" scale={0.6} />
      </span>
      <small style={{ top: `${properties.control.size + 4}px` }}>{text(properties.hold)}</small>
    </span>
  );
}

function Stomp(properties: { face: Face; on: boolean; press: () => void }) {
  const [down, setDown] = createSignal(false);
  const pad = () => properties.face.shape === "pad";
  return (
    <>
      <Foot face={properties.face} on={properties.on} down={down()} />
      <button
        type="button"
        class="stomp"
        classList={{ pad: pad() }}
        style={{
          left: `${properties.face.switch[0]}px`,
          top: `${properties.face.switch[1]}px`,
          width: pad() ? `${properties.face.width - 36}px` : undefined,
        }}
        aria-label="On"
        aria-pressed={properties.on}
        onPointerDown={() => setDown(true)}
        onPointerUp={() => setDown(false)}
        onPointerCancel={() => setDown(false)}
        onClick={() => properties.press()}
      />
    </>
  );
}

/** Everything on a piece of gear that a hand can reach. */
export function Controls(properties: { block: Block; kind: Kind }) {
  const { kind } = properties;
  const face = faceOf(kind);
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const hold = (name: string): Hold => ({
    range: kind.params[index(name)],
    value: () => value(properties.block, index(name)),
    set: (to) => turn(properties.block, index(name), to),
  });
  /** A time or a rate rests while the tempo sets it, and what a model lacks always does. */
  const idle = (name: string) => {
    const next = index(name) + 1;
    if (properties.block.idle.includes(next - 1)) return true;
    return !!kind.params[next]?.name.startsWith(parameters.sync) && value(properties.block, next) > 0.5;
  };
  const room = ({ x, y, size }: Control) =>
    Math.min(
      130,
      ...face.controls
        .filter((other) => other.x !== x && Math.abs(other.y - y) < size)
        .map((other) => Math.abs(other.x - x)),
    );
  const press = () => {
    knock(12);
    act(() => rig.switch({ id: properties.block.id, on: !properties.block.on }));
  };
  const Machine = (): JSX.Element => {
    if (face.screen && kind.files) return <Screen block={properties.block} folder={kind.files} box={face.screen} />;
    if (face.screen && kind.name === parametricEqualizer) return <Curve box={face.screen} hold={hold} />;
    if (face.grille) return <Microphone box={face.grille} hold={hold} />;
    if (face.window) return <Window face={face} box={face.window} on={properties.block.on} />;
    if (face.treadle) return <Treadle place={face.treadle} hold={hold(face.treadle.parameter)} />;
    if (face.loop)
      return (
        <Loop
          place={face.loop}
          hold={hold(face.loop.parameter)}
          block={properties.block.id}
          slow={value(properties.block, index(parameters.speed)) > 0.5}
        />
      );
  };
  return (
    <div class="hands" style={{ color: legible(face.ink, face.panel ?? face.body, properties.block.on) }}>
      <Machine />
      <Stomp face={face} on={properties.block.on} press={press} />
      <For each={face.controls.filter((control) => index(control.parameter) >= 0)}>
        {(control) => {
          const shown = {
            control,
            hold: hold(control.parameter),
            room: room(control),
            get idle() {
              return idle(control.parameter);
            },
          };
          return (
            <>
              <Switch fallback={<Knob {...shown} look={face.knob} led={face.led} />}>
                <Match when={control.type === "toggle"}>
                  <Toggle {...shown} />
                </Match>
                <Match when={control.type === "select"}>
                  <Select {...shown} />
                </Match>
                <Match when={control.type === "sync"}>
                  <Sync {...shown} />
                </Match>
                <Match when={control.type === "fader"}>
                  <Fader {...shown} />
                </Match>
              </Switch>
              <Label {...shown} />
            </>
          );
        }}
      </For>
    </div>
  );
}
