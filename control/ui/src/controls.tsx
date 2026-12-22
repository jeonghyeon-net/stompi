import { createSignal, For, type JSX, Match, Show, Switch } from "solid-js";
import { type Control, type Face, Foot, faceOf, lettering } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { hasPart, Picture } from "./hardware";
import { Curve, Loop, Microphone, Screen, Treadle } from "./machines";
import { parameters, parametricEqualizer } from "./names";
import { act, rig } from "./state";
import { describe, dial, type Hold, knock, portion, setChoosing, setTyping, spoken, turn, value } from "./turn";

type Shown = { control: Control; hold: Hold };

const place = ({ x, y, size }: Control) => ({ left: `${x}px`, top: `${y}px`, "--size": `${size}px` });
const text = (hold: Hold) => describe(hold.range, hold.value())[0];
const chosen = (hold: Hold) => Math.round(hold.value() - hold.range.min);

/** What a control is called: tap it to type a value. */
const Label = (props: Shown & { width: number }) => (
  <button
    type="button"
    class="label"
    style={{
      left: `${props.control.x}px`,
      top: `${props.control.y - props.control.size / 2 - 5}px`,
      width: `${props.width}px`,
    }}
    aria-label={`Set ${props.hold.range.title}`}
    onClick={() => (props.hold.range.choices.length ? setChoosing : setTyping)(props.hold)}
  >
    <span>{props.hold.range.title.replace(/ (\d)/g, "\u00a0$1")}</span>
  </button>
);

const Choice = (props: Shown) => (
  <span
    class="choice-name"
    style={{ left: `${props.control.x}px`, top: `${props.control.y + props.control.size / 2 + 2}px` }}
  >
    {text(props.hold)}
  </span>
);

const Knob = (props: Shown & { look: string; led: string; idle: boolean }) => (
  <span
    class="knob spot"
    classList={{ idle: props.idle }}
    style={place(props.control)}
    {...dial({ hold: props.hold })}
    {...spoken(props.hold)}
  >
    <Picture
      of={hasPart(props.look) ? props.look : "fluted"}
      scale={props.control.size / 62}
      angle={-135 + 270 * portion(props.hold)}
      tint={props.led}
    />
  </span>
);

function Select(props: Shown) {
  const choices = props.hold.range.choices;
  const last = choices.length - 1;
  const angle = (index: number) => (index / last - 0.5) * Math.min(270, last * 42);
  return (
    <>
      <span
        class="knob spot"
        style={place(props.control)}
        {...dial({ hold: props.hold, tap: () => setChoosing(props.hold) })}
        {...spoken(props.hold)}
      >
        <For each={choices}>
          {(_, index) => (
            <i
              class="stop"
              classList={{ now: index() === chosen(props.hold) }}
              style={{ transform: `rotate(${angle(index())}deg) translateY(${-props.control.size / 2 - 2}px)` }}
            />
          )}
        </For>
        <Picture of="select" scale={props.control.size / 62} angle={angle(chosen(props.hold))} />
      </span>
      <Choice {...props} />
    </>
  );
}

function Toggle(props: Shown) {
  const { choices, min, title } = props.hold.range;
  // the pictures are up, middle and down; the first choice is down
  const frame = () => (choices.length === 2 ? 2 - 2 * chosen(props.hold) : 2 - chosen(props.hold));
  return (
    <>
      <button
        type="button"
        class="knob spot"
        style={place(props.control)}
        aria-label={`${title}: ${text(props.hold)}`}
        onClick={() => {
          knock(8);
          props.hold.set(min + ((chosen(props.hold) + 1) % choices.length));
        }}
      >
        <Picture of="toggle" scale={(props.control.size / 62) * 0.86} frame={frame()} />
      </button>
      <Choice {...props} />
    </>
  );
}

function Sync(props: Shown) {
  const words = () => text(props.hold).split(" ");
  return (
    <span
      class="knob spot sync"
      classList={{ on: chosen(props.hold) > 0 }}
      style={place(props.control)}
      {...dial({ hold: props.hold, tap: () => setChoosing(props.hold) })}
      {...spoken(props.hold)}
    >
      <Picture of="sync" scale={props.control.size / 62} />
      <b>
        {words()[0]}
        <Show when={words()[1]}>
          <small>{words()[1]}</small>
        </Show>
      </b>
    </span>
  );
}

function Fader(props: Shown) {
  const travel = props.control.size - 34;
  return (
    <span
      class="fader spot"
      style={{ ...place(props.control), height: `${props.control.size}px` }}
      {...dial({ hold: props.hold, travel, direct: true })}
      {...spoken(props.hold)}
    >
      <i class="slot" />
      <span class="cap" style={{ transform: `translateY(${(0.5 - portion(props.hold)) * travel}px)` }}>
        <Picture of="fader_v" scale={0.6} />
      </span>
      <small style={{ top: `${props.control.size + 4}px` }}>{text(props.hold)}</small>
    </span>
  );
}

function Stomp(props: { face: Face; on: boolean; press: () => void }) {
  const [down, setDown] = createSignal(false);
  const pad = () => props.face.shape === "pad";
  return (
    <>
      <Foot face={props.face} on={props.on} down={down()} />
      <button
        type="button"
        class="stomp"
        classList={{ pad: pad() }}
        style={{
          left: `${props.face.switch[0]}px`,
          top: `${props.face.switch[1]}px`,
          width: pad() ? `${props.face.width - 36}px` : undefined,
        }}
        aria-label="On"
        aria-pressed={props.on}
        onPointerDown={() => setDown(true)}
        onPointerUp={() => setDown(false)}
        onPointerCancel={() => setDown(false)}
        onClick={() => props.press()}
      />
    </>
  );
}

/** Everything on a piece of gear that a hand can reach. */
export function Controls(props: { block: Block; kind: Kind }) {
  const { kind } = props;
  const face = faceOf(kind);
  const index = (name: string) => kind.params.findIndex((parameter) => parameter.name === name);
  const hold = (name: string): Hold => ({
    range: kind.params[index(name)],
    value: () => value(props.block, index(name)),
    set: (to) => turn(props.block, index(name), to),
  });
  /** A time or a rate rests while the tempo sets it. */
  const idle = (name: string) => {
    const next = index(name) + 1;
    return !!kind.params[next]?.name.startsWith(parameters.sync) && value(props.block, next) > 0.5;
  };
  const width = (control: Control) => {
    const [first, second] = face.controls.filter((other) => other.y === control.y);
    return second ? second.x - first.x - 4 : 130;
  };
  const press = () => {
    knock(12);
    act(() => rig.switch({ id: props.block.id, on: !props.block.on }));
  };
  const Machine = (): JSX.Element => {
    if (face.screen && kind.files) return <Screen block={props.block} folder={kind.files} box={face.screen} />;
    if (face.screen && kind.name === parametricEqualizer) return <Curve box={face.screen} hold={hold} />;
    if (face.grille) return <Microphone box={face.grille} hold={hold} />;
    if (face.treadle) return <Treadle place={face.treadle} hold={hold(face.treadle.param)} />;
    if (face.loop)
      return (
        <Loop
          place={face.loop}
          hold={hold(face.loop.param)}
          block={props.block.id}
          slow={value(props.block, index(parameters.speed)) > 0.5}
        />
      );
  };
  return (
    <div class="hands" style={{ color: lettering(face, props.block.on) }}>
      <Machine />
      <For each={face.controls.filter((control) => index(control.param) >= 0)}>
        {(control) => {
          const shown = { control, hold: hold(control.param) };
          return (
            <>
              <Switch fallback={<Knob {...shown} look={face.knob} led={face.led} idle={idle(control.param)} />}>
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
              <Label {...shown} width={width(control)} />
            </>
          );
        }}
      </For>
      <Stomp face={face} on={props.block.on} press={press} />
    </div>
  );
}
