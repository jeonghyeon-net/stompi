import { createEffect, createSignal, For, type JSX, on, onCleanup, onMount, Show, untrack } from "solid-js";
import { Capacity } from "./capacity";
import { Chain } from "./chain";
import { Controls } from "./controls";
import { faceOf, Gear, jackOf, Mini } from "./gear";
import type { Block, Kind, Param } from "./gen/rig_pb";
import { parameters, starters } from "./names";
import { type Action, ask, Icon, layer, Sheet, setTab, setTuning } from "./parts";
import { Levels } from "./pedal";
import { Picker } from "./picker";
import { save, step } from "./presets";
import { act, kind, presetName, rig, rigState, throttle, unknown } from "./state";
import {
  chain,
  choosing,
  describe,
  dial,
  type Hold,
  held,
  limit,
  noteName,
  portion,
  said,
  setChoosing,
  setTyping,
  spoken,
  turn,
  typing,
  value,
} from "./turn";
import "./board.css";

const [chosen, setChosen] = createSignal<number>();
const [picking, setPicking] = createSignal<{ place: number; replace?: Block }>();
const [overview, setOverview] = createSignal(false);
const [tempo, setTempo] = createSignal(false);
const [levels, setLevels] = createSignal(false);
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const place = () => chain.findIndex((block) => block.id === chosen());

// The next block that comes into the chain is the one that the hand just put there.
let welcome: ((block?: Block) => void) | undefined;
async function put(kind: string, where: { place?: number; replace?: number; file?: string }) {
  const coming = new Promise<Block | undefined>((done) => {
    welcome = done;
    setTimeout(done, 3000);
  });
  const block = (await act(() => rig.add({ kind, ...where }))) ? await coming : undefined;
  welcome = undefined;
  return block;
}

async function copy(block: Block) {
  const { kind, file, on } = block;
  const values = block.values.map((_, index) => value(block, index));
  const twin = await put(kind, { place: place() + 1, file });
  if (!twin) return;
  values.forEach((to, index) => {
    if (to !== value(twin, index)) turn(twin, index, to);
  });
  if (!on) act(() => rig.switch({ id: twin.id, on }));
}

function menu(block: Block) {
  const { title = block.kind, params = [], about } = kind(block.kind) ?? {};
  const now = place();
  const move = (to: number) => act(() => rig.move({ id: block.id, place: to }));
  const actions: Action[] = [
    {
      label: "Reset the knobs",
      run: () => params.forEach((parameter, index) => void turn(block, index, parameter.defaultValue)),
    },
    { label: "Duplicate", run: () => copy(block) },
  ];
  if (now > 0) actions.push({ label: "Move left", run: () => move(now - 1) });
  if (now < chain.length - 1) actions.push({ label: "Move right", run: () => move(now + 1) });
  actions.push({ label: "Remove", danger: true, run: () => act(() => rig.remove({ id: block.id })) });
  ask(title, actions, about);
}

export function Board() {
  let ids: number[] = [];
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next) => {
        const fresh = chain.find((block) => !ids.includes(block.id));
        if (fresh && welcome) {
          setChosen(fresh.id);
          welcome(fresh);
        } else if (place() < 0) {
          const was = Math.max(0, ids.indexOf(chosen() ?? -1));
          setChosen(next[Math.min(was, next.length - 1)]);
        }
        ids = next;
      },
    ),
  );

  // A short break in the connection leaves the board where it is.
  const [there, setThere] = createSignal(!!rigState());
  createEffect(() => {
    if (rigState()) return setThere(true);
    const gone = setTimeout(() => setThere(false), 4000);
    onCleanup(() => clearTimeout(gone));
  });

  const block = () => chain[place()];
  return (
    <>
      <section class="page board" classList={{ unlinked: !rigState() }}>
        <Show when={there()} fallback={<header />}>
          <Head />
        </Show>
        <div class="light-bar" classList={{ lit: !!held() }}>
          <i style={{ transform: `scaleX(${held() ? portion(held() as Hold) : 0})` }} />
        </div>
        <Show when={there()} fallback={<NoPedal />}>
          <Show when={chain.length} fallback={<Empty />}>
            <Stage>
              {(name) => (
                <div class="title-row">
                  <button type="button" class="tool" aria-label="Whole board" onClick={() => setOverview(true)}>
                    <svg class="icon" viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M4 4h6v7H4zM14 4h6v7h-6zM4 15h6v5H4zM14 15h6v5h-6z" />
                    </svg>
                  </button>
                  <button type="button" class="swap" onClick={() => setPicking({ place: place(), replace: block() })}>
                    {name}
                    <svg viewBox="0 0 10 14" aria-hidden="true">
                      <path d="M2 5l3-3 3 3M2 9l3 3 3-3" />
                    </svg>
                  </button>
                  <button type="button" class="tool" aria-label="More" onClick={() => menu(block())}>
                    <Icon name="more" />
                  </button>
                </div>
              )}
            </Stage>
          </Show>
        </Show>
        <ReadOut />
        <Show when={overview() && chain.length}>
          <Overview />
        </Show>
      </section>
      <Show when={picking()}>
        {(where) => (
          <Picker
            title={where().replace ? "Replace" : "Add to the board"}
            start={kind(where().replace?.kind ?? "")?.group}
            close={() => setPicking()}
            choose={({ name }, file) => {
              const { place, replace } = where();
              setPicking();
              setOverview(false);
              put(name, replace ? { replace: replace.id, file } : { place, file });
            }}
          />
        )}
      </Show>
      <Show when={choosing()}>{(hold) => <Choices hold={hold()} />}</Show>
      <Show when={tempo()}>
        <Tempo />
      </Show>
      <Show when={levels()}>
        <Sheet title="Levels" close={() => setLevels(false)}>
          <Levels />
        </Sheet>
      </Show>
    </>
  );
}

function Head() {
  return (
    <header>
      <button type="button" class="tool narrow" aria-label="Previous preset" onClick={() => step(-1)}>
        <Icon name="back" />
      </button>
      <button type="button" class="preset-name" onClick={() => setTab("presets")}>
        <h1>{presetName()}</h1>
        <Show when={rigState()?.changed}>
          <i title="Unsaved changes" />
        </Show>
      </button>
      <button type="button" class="tool narrow" aria-label="Next preset" onClick={() => step(1)}>
        <Icon name="next" />
      </button>
      <span class="space" />
      <button
        type="button"
        class="tool"
        classList={{ lit: rigState()?.changed }}
        aria-label="Save"
        onClick={() => save()}
      >
        <Icon name="save" />
      </button>
      <button type="button" class="tool tempo" aria-label="Tempo" onClick={() => setTempo(true)}>
        <i style={{ "animation-duration": `${60 / (rigState()?.tempo || 120)}s` }} />
        {(rigState()?.tempo ?? 120).toFixed(0)}
      </button>
      <button type="button" class="tool" aria-label="Tuner" onClick={() => setTuning(true)}>
        <Icon name="tuner" />
      </button>
    </header>
  );
}

/** The chain in a line, the name of the chosen gear, and the gear itself: swipe for the next one. */
function Stage(properties: { children: (name: string) => JSX.Element }) {
  const [size, setSize] = createSignal({ width: innerWidth, height: innerHeight - 330 });
  let stage!: HTMLDivElement;
  let strip!: HTMLElement;
  let middle: (place: number) => number = () => 0;
  let swiped = false; // the finger chose the gear
  let aim = -1; // where the stage is going by itself

  const slide = (to: number, behavior: ScrollBehavior) => {
    const before = Math.max(0, Math.floor(to));
    const x = middle(before) + (to - before) * ((middle(before + 1) || middle(before)) - middle(before));
    strip.scrollTo({ left: x - strip.clientWidth / 2, behavior });
  };
  const scroll = () => {
    const now = stage.scrollLeft / size().width;
    if (aim >= 0) {
      if (Math.abs(now - aim) < 0.02) aim = -1;
      return;
    }
    slide(now, "instant");
    const block = chain[Math.round(now)];
    if (block && block.id !== chosen()) {
      swiped = true;
      setChosen(block.id);
    }
  };
  createEffect(
    on([place, size, () => chain.length], ([to, { width }], before) => {
      if (swiped) {
        swiped = false;
        return;
      }
      if (to < 0) return;
      const far = Math.abs(stage.scrollLeft - to * width);
      const smooth = !!before && far < width * 1.2 && before[1].width === width && !calm.matches;
      if (far > 1) {
        aim = to;
        stage.scrollTo({ left: to * width, behavior: smooth ? "smooth" : "instant" });
      }
      slide(to, before && !calm.matches ? "smooth" : "instant");
    }),
  );
  onMount(() => {
    const watch = new ResizeObserver(([{ contentRect }]) =>
      setSize({ width: contentRect.width, height: contentRect.height }),
    );
    watch.observe(stage);
    onCleanup(() => watch.disconnect());
  });
  const scale = (kind: Kind) =>
    Math.min((size().width - 34) / faceOf(kind).width, (size().height - 20) / faceOf(kind).height, 1.5);
  return (
    <>
      <Chain
        tall={innerHeight < 700 ? 56 : 72}
        width={size().width}
        chosen={chosen()}
        choose={setChosen}
        add={(place) => setPicking({ place })}
        levels={() => setLevels(true)}
        pull={() => setOverview(true)}
        ref={(element, middles) => {
          strip = element;
          middle = middles;
        }}
      />
      {properties.children(kind(chain[place()]?.kind)?.title ?? "")}
      <div
        class="gear-stage"
        ref={stage}
        onScroll={scroll}
        onPointerDown={() => {
          aim = -1;
        }}
      >
        <For each={chain}>
          {(block, index) => (
            <section class="stand" aria-hidden={block.id !== chosen()}>
              <Show when={Math.abs(index() - place()) <= 1 && kind(block.kind)} keyed>
                {(kind) => (
                  <div class="standing">
                    <div
                      class="wires"
                      style={{
                        top: `${jackOf(faceOf(kind)) * 100}%`,
                        "--half": `${(faceOf(kind).width * scale(kind)) / 2}px`,
                      }}
                    >
                      <i class="lead" />
                      <i class="plug" />
                      <i class="plug right" />
                    </div>
                    <Gear kind={kind} scale={scale(kind)} on={block.on}>
                      <Controls block={block} kind={kind} />
                    </Gear>
                  </div>
                )}
              </Show>
            </section>
          )}
        </For>
      </div>
    </>
  );
}

/** What the hand turns, large, and where a value is typed. */
function ReadOut() {
  const now = () => typing() ?? held();
  return (
    <div class="read-out" classList={{ shown: !!now() }} aria-hidden={!typing()}>
      <Show when={typing()} fallback={<Show when={held()}>{(hold) => <Reading hold={hold()} />}</Show>}>
        {(hold) => <Typed hold={hold()} />}
      </Show>
    </div>
  );
}

const Reading = (properties: { hold: Hold }) => (
  <>
    <span>{properties.hold.range.title}</span>
    <p>
      <For each={properties.hold.also ? [properties.hold, properties.hold.also] : [properties.hold]}>
        {({ range, value }) => (
          <b classList={{ word: range.choices.length > 0 }}>
            {describe(range, value())[0]}
            <small>{describe(range, value())[1]}</small>
          </b>
        )}
      </For>
    </p>
  </>
);

function Typed(properties: { hold: Hold }) {
  const { range, set, value } = properties.hold;
  let input!: HTMLInputElement;
  let done = false;
  const finish = (keep: boolean) => {
    if (done) return;
    done = true;
    const to = Number.parseFloat(input.value.replace(",", ".").replace("−", "-"));
    if (keep && Number.isFinite(to)) set(limit(to, range.min, range.max));
    setTyping();
  };
  layer(() => finish(false));
  onMount(() => {
    input.focus();
    input.select();
  });
  return (
    <>
      <span>{range.title}</span>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          finish(true);
        }}
      >
        <Show when={range.min < 0}>
          <button
            type="button"
            aria-label="Change the sign"
            onPointerDown={(event) => {
              event.preventDefault();
              input.value = input.value.startsWith("-") ? input.value.slice(1) : `-${input.value}`;
            }}
          >
            ±
          </button>
        </Show>
        <input
          ref={input}
          inputmode="decimal"
          enterkeyhint="done"
          autocomplete="off"
          aria-label={range.title}
          value={+untrack(value).toFixed(2)}
          onBlur={() => finish(true)}
          onKeyDown={(event) => event.key === "Escape" && finish(false)}
        />
        <small>{range.unit}</small>
      </form>
      <em>
        {said(range, range.min)} to {said(range, range.max)}
      </em>
    </>
  );
}

function Choices(properties: { hold: Hold }) {
  const range = () => properties.hold.range;
  const notes = () => range().name.startsWith(parameters.sync);
  return (
    <Sheet title={range().title} close={() => setChoosing()}>
      <div class="choices" classList={{ notes: notes() }}>
        <For each={range().choices}>
          {(choice, index) => (
            <button
              type="button"
              aria-pressed={index() === Math.round(properties.hold.value() - range().min)}
              onClick={() => {
                properties.hold.set(range().min + index());
                setChoosing();
              }}
            >
              {noteName(choice)}
            </button>
          )}
        </For>
      </div>
    </Sheet>
  );
}

const beats = {
  title: "Tempo",
  unit: "BPM",
  min: 40,
  max: 300,
  defaultValue: 120,
  log: false,
  choices: [],
  name: "tempo",
};

function Tempo() {
  const [mine, setMine] = createSignal<number>();
  createEffect(on(rigState, () => setMine(), { defer: true }));
  const send = throttle((tempo) => rig.setTempo({ tempo }));
  const hold: Hold = {
    range: beats as unknown as Param,
    value: () => mine() ?? rigState()?.tempo ?? 120,
    set: (to) => {
      const tempo = limit(Math.round(to), beats.min, beats.max);
      setMine(tempo);
      send(tempo);
    },
  };
  return (
    <Sheet title="Tempo" close={() => setTempo(false)}>
      <div class="tempo-sheet">
        <button type="button" aria-label="Slower" onClick={() => hold.set(hold.value() - 1)}>
          −
        </button>
        <span class="beats" {...dial({ hold, travel: 420 })} {...spoken(hold)}>
          {hold.value().toFixed(0)}
          <small>BPM</small>
        </span>
        <button type="button" aria-label="Faster" onClick={() => hold.set(hold.value() + 1)}>
          +
        </button>
        <button type="button" class="beat-pad" onPointerDown={() => act(() => rig.tap({}))}>
          <i style={{ "animation-duration": `${60 / hold.value()}s` }} />
          Tap
        </button>
      </div>
    </Sheet>
  );
}

/** The whole chain on one board. */
function Overview() {
  let from = 0;
  const close = () => setOverview(false);
  layer(close);
  return (
    <div class="overview">
      <h2>Your board</h2>
      <p>Hold a pedal to move it</p>
      <Capacity />
      <Chain
        wrap
        tall={chain.length > 8 ? 76 : 96}
        width={Math.min(innerWidth, 512)}
        chosen={chosen()}
        choose={(id) => {
          setChosen(id);
          close();
        }}
        add={(place) => setPicking({ place })}
        levels={() => setLevels(true)}
      />
      <button
        type="button"
        class="handle"
        aria-label="Close"
        onClick={close}
        onPointerDown={(event) => {
          event.currentTarget.setPointerCapture(event.pointerId);
          from = event.clientY;
        }}
        onPointerMove={(event) => event.buttons && from - event.clientY > 24 && close()}
      />
    </div>
  );
}

function Empty() {
  const [busy, setBusy] = createSignal(false);
  const start = async (kinds: string[]) => {
    setBusy(true);
    for (const [place, kind] of kinds.entries()) if (!(await act(() => rig.add({ kind, place })))) break;
    setBusy(false);
  };
  return (
    <div class="empty">
      <div class="first">
        <i class="lead" />
        <button type="button" aria-label="Add" onClick={() => setPicking({ place: 0 })}>
          <Icon name="plus" />
        </button>
      </div>
      <h2>Nothing on the board</h2>
      <p>The guitar goes straight through. Add a pedal or an amp, or start with one of these.</p>
      <div class="starters">
        <For each={starters}>
          {({ title, kinds }) => (
            <button type="button" disabled={busy()} onClick={() => start(kinds)}>
              <span>
                <For each={kinds.flatMap((name) => kind(name) ?? [])}>
                  {(kind) => <Mini kind={kind} width={36} height={46} />}
                </For>
              </span>
              <b>{title}</b>
            </button>
          )}
        </For>
      </div>
    </div>
  );
}

function NoPedal() {
  return (
    <div class="no-pedal">
      <div class="unplugged">
        <i class="lead" />
        <i class="plug" />
        <i class="beam" />
      </div>
      <Show
        when={unknown()}
        fallback={
          <>
            <h2>Looking for the pedal…</h2>
            <p>Turn StomPi on and keep the phone near it.</p>
          </>
        }
      >
        <h2>This phone is new to the pedal</h2>
        <p>Hold the pedal's button until its light blinks.</p>
      </Show>
    </div>
  );
}
