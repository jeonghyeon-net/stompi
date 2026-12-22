import { createSignal, For, Match, Show, Switch } from "solid-js";
import { type Control, type Face, Foot, faceOf } from "./gear";
import type { Block, Kind } from "./gen/rig_pb";
import { Picture, part } from "./part";
import { act, rig } from "./state";
import { at, dial, type Hold, setChoosing, setTyping, show, spoken, turn, value } from "./turn";
import { Curve, Loop, Microphone, Screen, Treadle } from "./units";

const middle = (c: Control) => ({ left: `${c.x}px`, top: `${c.y}px` });
const short = (hold: Hold) => show(hold.range, hold.value())[0];

/** What a control is called: tap it to type a value. */
const Label = (props: { control: Control; hold: Hold; width: number }) => (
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
    <span>{props.hold.range.title}</span>
  </button>
);

function Knob(props: { control: Control; hold: Hold; look: string; led: string; idle: boolean }) {
  return (
    <span
      class="knob at"
      classList={{ idle: props.idle }}
      style={{ ...middle(props.control), "--size": `${props.control.size}px` }}
      {...dial({ hold: props.hold })}
      {...spoken(props.hold)}
    >
      <Picture
        of={part(props.look) ? props.look : "fluted"}
        scale={props.control.size / 62}
        angle={-135 + 270 * at(props.hold)}
        tint={props.led}
      />
    </span>
  );
}

function Select(props: { control: Control; hold: Hold }) {
  const choices = () => props.hold.range.choices;
  const chosen = () => Math.round(props.hold.value() - props.hold.range.min);
  const angle = (i: number) => {
    const span = Math.min(270, (choices().length - 1) * 42);
    return (i / (choices().length - 1) - 0.5) * span;
  };
  return (
    <>
      <span
        class="knob at"
        style={{ ...middle(props.control), "--size": `${props.control.size}px` }}
        {...dial({ hold: props.hold, tap: () => setChoosing(props.hold) })}
        {...spoken(props.hold)}
      >
        <For each={choices()}>
          {(_, i) => (
            <i
              class="stop"
              classList={{ now: i() === chosen() }}
              style={{ transform: `rotate(${angle(i())}deg) translateY(${-props.control.size / 2 - 2}px)` }}
            />
          )}
        </For>
        <Picture of="select" scale={props.control.size / 62} angle={angle(chosen())} />
      </span>
      <Choice control={props.control} text={short(props.hold)} />
    </>
  );
}

const Choice = (props: { control: Control; text: string }) => (
  <span
    class="choice-name"
    style={{ left: `${props.control.x}px`, top: `${props.control.y + props.control.size / 2 + 2}px` }}
  >
    {props.text}
  </span>
);

function Toggle(props: { control: Control; hold: Hold }) {
  const choices = () => props.hold.range.choices;
  const chosen = () => Math.round(props.hold.value() - props.hold.range.min);
  const frame = () => (choices().length === 2 ? (chosen() ? 0 : 2) : 2 - chosen());
  return (
    <>
      <button
        type="button"
        class="knob at"
        style={{ ...middle(props.control), "--size": `${props.control.size}px` }}
        aria-label={`${props.hold.range.title}: ${short(props.hold)}`}
        onClick={() => {
          navigator.vibrate?.(8);
          props.hold.set(props.hold.range.min + ((chosen() + 1) % choices().length));
        }}
      >
        <Picture of="toggle" scale={(props.control.size / 62) * 0.86} frame={frame()} />
      </button>
      <Choice control={props.control} text={short(props.hold)} />
    </>
  );
}

function Sync(props: { control: Control; hold: Hold }) {
  const on = () => props.hold.value() > 0.5;
  const parts = () => short(props.hold).split(" ");
  return (
    <span
      class="knob at sync"
      classList={{ on: on() }}
      style={{ ...middle(props.control), "--size": `${props.control.size}px` }}
      {...dial({ hold: props.hold, tap: () => setChoosing(props.hold) })}
      {...spoken(props.hold)}
    >
      <Picture of="sync" scale={props.control.size / 62} />
      <b>
        {parts()[0]}
        <Show when={parts()[1]}>
          <small>{parts()[1]}</small>
        </Show>
      </b>
    </span>
  );
}

function Fader(props: { control: Control; hold: Hold }) {
  const room = () => props.control.size - 34;
  return (
    <span
      class="fader at"
      style={{ ...middle(props.control), height: `${props.control.size}px` }}
      {...dial({ hold: props.hold, travel: room(), still: true })}
      {...spoken(props.hold)}
    >
      <i class="slot" />
      <span class="cap" style={{ transform: `translateY(${(0.5 - at(props.hold)) * room()}px)` }}>
        <Picture of="fader_v" scale={0.6} />
      </span>
      <small style={{ top: `${props.control.size + 4}px` }}>{short(props.hold)}</small>
    </span>
  );
}

/** Everything on a piece of gear that a hand can reach. */
export function Controls(props: { block: Block; kind: Kind }) {
  const face = (): Face => faceOf(props.kind);
  const index = (name?: string) => props.kind.params.findIndex((p) => p.name === name);
  const hold = (name: string): Hold => {
    const i = index(name);
    return {
      range: props.kind.params[i],
      value: () => value(props.block, i),
      set: (to) => turn(props.block, i, to),
    };
  };
  /** A time or a rate rests while the tempo sets it. */
  const idle = (name: string) => {
    const next = index(name) + 1;
    return !!props.kind.params[next]?.name.startsWith("sync") && value(props.block, next) > 0.5;
  };
  const width = (c: Control) => {
    const row = face().controls.filter((o) => o.y === c.y);
    return row.length > 1 ? row[1].x - row[0].x - 4 : 130;
  };
  const press = () => {
    navigator.vibrate?.(12);
    act(() => rig.switch({ id: props.block.id, on: !props.block.on }));
  };
  return (
    <div class="hands" style={{ color: face().ink }}>
      <Show when={face().screen && props.kind.files}>
        <Screen block={props.block} folder={props.kind.files} box={face().screen ?? []} />
      </Show>
      <Show when={props.kind.name === "parametric" && face().screen} keyed>
        {(screen) => <Curve box={screen} hold={hold} />}
      </Show>
      <Show when={face().grille} keyed>
        {(grille) => <Microphone box={grille} hold={hold} speakers={value(props.block, index("type"))} />}
      </Show>
      <Show when={face().treadle} keyed>
        {(t) => <Treadle of={t} hold={hold(t.param)} />}
      </Show>
      <Show when={face().loop} keyed>
        {(l) => (
          <Loop of={l} hold={hold(l.param)} id={props.block.id} half={value(props.block, index("speed")) > 0.5} />
        )}
      </Show>
      <For each={face().controls.filter((c) => index(c.param) >= 0)}>
        {(c) => {
          const h = hold(c.param);
          return (
            <>
              <Switch fallback={<Knob control={c} hold={h} look={face().knob} led={face().led} idle={idle(c.param)} />}>
                <Match when={c.type === "toggle"}>
                  <Toggle control={c} hold={h} />
                </Match>
                <Match when={c.type === "select"}>
                  <Select control={c} hold={h} />
                </Match>
                <Match when={c.type === "sync"}>
                  <Sync control={c} hold={h} />
                </Match>
                <Match when={c.type === "fader"}>
                  <Fader control={c} hold={h} />
                </Match>
              </Switch>
              <Label control={c} hold={h} width={width(c)} />
            </>
          );
        }}
      </For>
      <Stomp face={face()} on={props.block.on} press={press} />
    </div>
  );
}

function Stomp(props: { face: Face; on: boolean; press: () => void }) {
  const pad = () => props.face.shape === "pad";
  const [down, setDown] = createSignal(false);
  return (
    <>
      <Foot face={props.face} on={props.on} down={down()} />
      <button
        type="button"
        class="stomp at"
        classList={{ pad: pad() }}
        style={{
          left: `${props.face.switch[0]}px`,
          top: `${props.face.switch[1]}px`,
          width: pad() ? `${props.face.w - 36}px` : undefined,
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
