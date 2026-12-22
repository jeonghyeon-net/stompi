import { createEffect, createSignal, For, type JSX, on, onCleanup, onMount, Show, untrack } from "solid-js";
import { Chain } from "./chain";
import { Controls } from "./controls";
import { faceOf, Gear, Mini } from "./gear";
import type { Block, Kind, Param } from "./gen/rig_pb";
import { type Action, ask, Icon, Sheet, setTab, setTuning } from "./parts";
import { Picker } from "./picker";
import { load, save } from "./presets";
import { act, kind, library, presetName, rig, rigState, throttle, unknown } from "./state";
import {
  at,
  chain,
  choosing,
  dial,
  type Hold,
  held,
  noteName,
  said,
  setChoosing,
  setTyping,
  show,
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
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const place = () => chain.findIndex((b) => b.id === chosen());

// The next block that comes into the chain is the one that the hand just put there.
let welcome: ((b?: Block) => void) | undefined;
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
  const values = block.values.map((_, i) => value(block, i));
  const twin = await put(kind, { place: place() + 1, file });
  if (!twin) return;
  values.forEach((v, i) => {
    if (v !== value(twin, i)) turn(twin, i, v);
  });
  if (!on) act(() => rig.switch({ id: twin.id, on }));
}

function menu(block: Block, k?: Kind) {
  const i = place();
  const move = (to: number) => act(() => rig.move({ id: block.id, place: to }));
  const actions: Action[] = [
    { label: "Reset the knobs", run: () => k?.params.forEach((p, i) => void turn(block, i, p.defaultValue)) },
    { label: "Duplicate", run: () => copy(block) },
  ];
  if (i > 0) actions.push({ label: "Move left", run: () => move(i - 1) });
  if (i < chain.length - 1) actions.push({ label: "Move right", run: () => move(i + 1) });
  actions.push({ label: "Remove", danger: true, run: () => act(() => rig.remove({ id: block.id })) });
  ask(k?.title ?? block.kind, actions, k?.about);
}

function step(by: number) {
  const names = library()?.presets ?? [];
  const now = rigState()?.preset ?? -1;
  for (let i = 1; i <= names.length; i++) {
    const next = (((now + by * i) % names.length) + names.length) % names.length;
    if (names[next]) return load(next);
  }
}

export function Board() {
  let ids: number[] = [];
  createEffect(
    on(
      () => chain.map((b) => b.id),
      (next) => {
        const fresh = chain.find((b) => !ids.includes(b.id));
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
    <main class="board" classList={{ away: !rigState() }}>
      <Head />
      <div class="light" classList={{ lit: !!held() }}>
        <i style={{ transform: `scaleX(${held() ? at(held() as Hold) : 0})` }} />
      </div>
      <Show when={there()} fallback={<Missing />}>
        <Show when={chain.length} fallback={<Empty />}>
          <Stage>
            {(name) => (
              <div class="title-row">
                <button type="button" class="round" aria-label="Whole board" onClick={() => setOverview(true)}>
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M4 4h6v7H4zM14 4h6v7h-6zM4 15h6v5H4zM14 15h6v5h-6z" />
                  </svg>
                </button>
                <button type="button" class="swap" onClick={() => setPicking({ place: place(), replace: block() })}>
                  {name}
                  <svg viewBox="0 0 10 14" aria-hidden="true">
                    <path d="M2 5l3-3 3 3M2 9l3 3 3-3" />
                  </svg>
                </button>
                <button
                  type="button"
                  class="round"
                  aria-label="More"
                  onClick={() => menu(block(), kind(block()?.kind))}
                >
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
      <Show when={picking()}>
        {(p) => (
          <Picker
            title={p().replace ? "Replace" : "Add to the board"}
            start={kind(p().replace?.kind ?? "")?.group}
            close={() => setPicking()}
            choose={(k, file) => {
              const { place, replace } = p();
              setPicking();
              setOverview(false);
              put(k.name, replace ? { replace: replace.id, file } : { place, file });
            }}
          />
        )}
      </Show>
      <Show when={choosing()}>{(hold) => <Choices hold={hold()} />}</Show>
      <Show when={tempo()}>
        <Tempo />
      </Show>
    </main>
  );
}

function Head() {
  return (
    <header class="board-head">
      <button type="button" class="round" aria-label="Previous preset" onClick={() => step(-1)}>
        <Icon name="back" />
      </button>
      <button type="button" class="preset-name" onClick={() => setTab("presets")}>
        <span>{presetName()}</span>
        <Show when={rigState()?.changed}>
          <i title="Unsaved changes" />
        </Show>
      </button>
      <button type="button" class="round" aria-label="Next preset" onClick={() => step(1)}>
        <Icon name="next" />
      </button>
      <span class="space" />
      <button
        type="button"
        class="round"
        classList={{ lit: rigState()?.changed }}
        aria-label="Save"
        onClick={() => save()}
      >
        <Icon name="save" />
      </button>
      <button type="button" class="round bpm" aria-label="Tempo" onClick={() => setTempo(true)}>
        <i style={{ "animation-duration": `${60 / (rigState()?.tempo || 120)}s` }} />
        {(rigState()?.tempo ?? 120).toFixed(0)}
      </button>
      <button type="button" class="round" aria-label="Tuner" onClick={() => setTuning(true)}>
        <Icon name="tuner" />
      </button>
    </header>
  );
}

/** The chain in a line, the name of the chosen gear, and the gear itself: swipe for the next one. */
function Stage(props: { children: (name: string) => JSX.Element }) {
  const [size, setSize] = createSignal({ w: innerWidth, h: innerHeight - 330 });
  let stage!: HTMLDivElement;
  let strip!: HTMLElement;
  let middle: (place: number) => number = () => 0;
  let swiped = false; // the finger chose the gear
  let aim = -1; // where the stage is going by itself

  const slide = (p: number, behavior: ScrollBehavior) => {
    const i = Math.max(0, Math.floor(p));
    const x = middle(i) + (p - i) * ((middle(i + 1) || middle(i)) - middle(i));
    strip.scrollTo({ left: x - strip.clientWidth / 2, behavior });
  };
  const scroll = () => {
    const p = stage.scrollLeft / size().w;
    if (aim >= 0) {
      if (Math.abs(p - aim) < 0.02) aim = -1;
      return;
    }
    slide(p, "instant");
    const b = chain[Math.round(p)];
    if (b && b.id !== chosen()) {
      swiped = true;
      setChosen(b.id);
    }
  };
  createEffect(
    on([place, size, () => chain.length], ([i, { w }], before) => {
      if (swiped) {
        swiped = false;
        return;
      }
      if (i < 0) return;
      const far = Math.abs(stage.scrollLeft - i * w);
      const smooth = !!before && far < w * 1.2 && before[1].w === w && !calm.matches;
      if (far > 1) {
        aim = i;
        stage.scrollTo({ left: i * w, behavior: smooth ? "smooth" : "instant" });
      }
      slide(i, before && !calm.matches ? "smooth" : "instant");
    }),
  );
  onMount(() => {
    const watch = new ResizeObserver(([e]) => setSize({ w: e.contentRect.width, h: e.contentRect.height }));
    watch.observe(stage);
    onCleanup(() => watch.disconnect());
  });
  const scale = (k: Kind) => {
    const f = faceOf(k);
    return Math.min((size().w - 34) / f.w, (size().h - 24) / f.h, 1.25);
  };
  const tall = () => (innerHeight < 700 ? 58 : 72);
  return (
    <>
      <Chain
        tall={tall()}
        width={size().w}
        chosen={chosen()}
        choose={setChosen}
        add={(place) => setPicking({ place })}
        pull={() => setOverview(true)}
        ref={(el, at) => {
          strip = el;
          middle = at;
        }}
      />
      {props.children(kind(chain[place()]?.kind)?.title ?? "")}
      <div
        class="stage"
        ref={stage}
        onScroll={scroll}
        onPointerDown={() => {
          aim = -1;
        }}
      >
        <For each={chain}>
          {(b, i) => (
            <section class="page" aria-hidden={b.id !== chosen()}>
              <Show when={Math.abs(i() - place()) <= 1 && kind(b.kind)} keyed>
                {(k) => (
                  <>
                    <i class="lead" />
                    <i class="plug" style={{ "--half": `${(faceOf(k).w * scale(k)) / 2}px` }} />
                    <i class="plug right" style={{ "--half": `${(faceOf(k).w * scale(k)) / 2}px` }} />
                    <Gear kind={k} scale={scale(k)} on={b.on}>
                      <Controls block={b} kind={k} />
                    </Gear>
                  </>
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
      <Show when={typing()} fallback={<Show when={held()}>{(h) => <Reading hold={h()} />}</Show>}>
        {(h) => <Typed hold={h()} />}
      </Show>
    </div>
  );
}

const Reading = (props: { hold: Hold }) => (
  <>
    <span>{props.hold.range.title}</span>
    <p>
      <For each={props.hold.also ? [props.hold, props.hold.also] : [props.hold]}>
        {(h) => (
          <b classList={{ word: h.range.choices.length > 0 }}>
            {show(h.range, h.value())[0]}
            <small>{show(h.range, h.value())[1]}</small>
          </b>
        )}
      </For>
    </p>
  </>
);

function Typed(props: { hold: Hold }) {
  const { range, set, value } = props.hold;
  let input!: HTMLInputElement;
  let done = false;
  const finish = (keep: boolean) => {
    if (done) return;
    done = true;
    const to = Number.parseFloat(input.value.replace(",", ".").replace("−", "-"));
    if (keep && Number.isFinite(to)) set(Math.min(range.max, Math.max(range.min, to)));
    setTyping();
  };
  onMount(() => {
    input.focus();
    input.select();
  });
  const limit = (v: number) => said({ range, set, value: () => v });
  return (
    <>
      <span>{range.title}</span>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          finish(true);
        }}
      >
        <Show when={range.min < 0}>
          <button
            type="button"
            aria-label="Change the sign"
            onPointerDown={(e) => {
              e.preventDefault();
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
          onKeyDown={(e) => e.key === "Escape" && finish(false)}
        />
        <small>{range.unit}</small>
      </form>
      <em>
        {limit(range.min)} to {limit(range.max)}
      </em>
    </>
  );
}

function Choices(props: { hold: Hold }) {
  const range = () => props.hold.range;
  const notes = () => range().name.startsWith("sync");
  return (
    <Sheet title={range().title} close={() => setChoosing()}>
      <div class="choices" classList={{ notes: notes() }}>
        <For each={range().choices}>
          {(choice, i) => (
            <button
              type="button"
              aria-pressed={i() === Math.round(props.hold.value() - range().min)}
              onClick={() => {
                props.hold.set(range().min + i());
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
      const tempo = Math.min(beats.max, Math.max(beats.min, Math.round(to)));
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
  return (
    <div class="overview">
      <h2>Your board</h2>
      <p>Hold a pedal to move it</p>
      <Chain
        wrap
        tall={96}
        width={Math.min(innerWidth, 512)}
        chosen={chosen()}
        choose={(id) => {
          setChosen(id);
          close();
        }}
        add={(place) => setPicking({ place })}
      />
      <button
        type="button"
        class="handle"
        aria-label="Close"
        onClick={close}
        onPointerDown={(e) => {
          e.currentTarget.setPointerCapture(e.pointerId);
          from = e.clientY;
        }}
        onPointerMove={(e) => e.buttons && from - e.clientY > 24 && close()}
      />
    </div>
  );
}

const starters: { name: string; kinds: string[] }[] = [
  { name: "Clean", kinds: ["compressor", "clean", "speaker", "room"] },
  { name: "Crunch", kinds: ["overdrive", "crunch", "speaker", "spring"] },
  { name: "Lead", kinds: ["gate", "lead", "speaker", "tape", "plate"] },
  { name: "Ambient", kinds: ["chime", "speaker", "chorus", "dream", "shimmer"] },
];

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
          {(s) => (
            <button type="button" disabled={busy()} onClick={() => start(s.kinds)}>
              <span>
                <For each={s.kinds.map(kind).filter((k) => !!k)}>{(k) => <Mini kind={k} width={36} height={46} />}</For>
              </span>
              <b>{s.name}</b>
            </button>
          )}
        </For>
      </div>
    </div>
  );
}

function Missing() {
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
            <h2>Looking for the pedal</h2>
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
