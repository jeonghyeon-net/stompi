import { create } from "@bufbuild/protobuf";
import {
  createEffect,
  createMemo,
  createSignal,
  For,
  Match,
  on,
  onCleanup,
  onMount,
  Show,
  Switch,
  untrack,
} from "solid-js";
import { Dynamic } from "solid-js/web";
import { box, firstBox } from "./boxes";
import { prepare } from "./cabinet";
import { Stepper } from "./controls";
import { Editor, Panel } from "./editor";
import { afoot, severalScenes } from "./feet";
import { ready, Strip } from "./gear";
import { type Block, BlockSchema } from "./gen/rig_pb";
import { Grid } from "./grid";
import { repeatable, stepAgain } from "./history";
import { Icon } from "./icons";
import { broad, covering, layer, live, mouse, setLive, setTab, setTuning, stayAwake, tab, wide } from "./layers";
import { cased, faces } from "./look";
import { blockMenu } from "./menu";
import { speakerCabinet, starters } from "./names";
import { Away, PedalSheet, Undo } from "./parts";
import { Bypassed, Levels, levels } from "./pedal";
import { Picker } from "./picker";
import { power, tooMuch } from "./power";
import { loading, near, next, playing, save, saveNow, step } from "./presets";
import { Scenes } from "./scenes";
import { find } from "./search";
import { act, library, presetName, rig, rigState, soundState, takeBack, throttle } from "./state";
import {
  add,
  chosen,
  coming,
  copied,
  copy,
  duplicate,
  editing,
  going,
  known,
  move,
  paste,
  picking,
  remove,
  setChosen,
  setEditing,
  setPicking,
} from "./store";
import { chain, describe, flip, type Hold, limit } from "./turn";
import { quiet, Silence, softly } from "./volume";
import "./board.css";

const [open, setOpen] = createSignal<"tempo" | "levels">();
const place = () => chain.findIndex((block) => block.id === chosen());

/** The board as it is without anything over it. */
export function clearBoard() {
  setEditing(false);
  setPicking();
  setOpen();
  setLive(false);
}

const arrows: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -1, ArrowDown: 1 };
/** The board from a keyboard: what the hand does with the chosen block, without the hand. */
function keyboard(open: (block: Block) => void) {
  const press = (event: KeyboardEvent) => {
    const target = event.target as Element;
    const key = event.key.length === 1 ? event.key.toLowerCase() : event.key;
    // whoever tries one after the other in a list beside the board can take each back there
    const trying = !!picking()?.replace && wide() && ["y", "z"].includes(key) && (event.metaKey || event.ctrlKey);
    const typing = target.closest("select") || (target instanceof HTMLInputElement && (target.value || !trying));
    if (event.defaultPrevented || (covering() && !trying) || !rigState() || typing || next() !== undefined) return;
    const block = chain[place()];
    const mine = block && !going().includes(block.id) ? block : undefined;
    const go = () => {
      if (event.metaKey || event.ctrlKey)
        return {
          z: event.shiftKey ? stepAgain : takeBack,
          y: stepAgain,
          s: saveNow,
          d: mine && (() => duplicate(mine)),
          c: mine && !getSelection()?.toString() ? () => copy(mine) : undefined,
          v: copied() && (() => paste(place() + 1)),
        }[key];
      // another button takes these for itself
      if (!block || target.closest("button:not(.tile), a")) return;
      const by = arrows[key];
      if (by && event.altKey) {
        if (!mine) return;
        const to = limit(place() + by, 0, chain.length - 1);
        return () => move(mine.id, to);
      }
      if (by)
        return () => {
          const next = chain[limit(place() + by, 0, chain.length - 1)];
          setChosen(next.id);
          if (target.closest(".tile")) document.querySelector<HTMLElement>(".tile[aria-current=true]")?.focus();
        };
      if (!mine) return;
      if (key === " ") return () => event.repeat || flip(mine);
      if (key === "Delete" || key === "Backspace") return () => event.repeat || remove(mine);
      if (key === "Enter") return () => open(mine);
    };
    const run = go();
    if (!run) return;
    event.preventDefault();
    run();
  };
  addEventListener("keydown", press);
  onCleanup(() => removeEventListener("keydown", press));
}

/** How a block is moved, until somebody did it. */
const way = () =>
  !live() &&
  !known() &&
  !quiet() &&
  (mouse() ? "Drag to move, right click for more" : "Hold a block to move or remove it");

export function Board() {
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next, before = []) => {
        if (place() >= 0) return;
        const was = before.indexOf(chosen() ?? -1);
        // a block that got another file is a new one in the same place
        const same =
          was >= 0 && next.length === before.length && next.filter((id) => !before.includes(id)).length === 1;
        if (!same) setEditing(false);
        setChosen(next[limit(was, 0, next.length - 1)]);
      },
    ),
  );
  // what is to be replaced may come back as another one, which is replaced then
  createEffect(
    on(
      () => chain.map((block) => block.id),
      (next, before = []) => {
        const now = picking();
        if (!now?.replace || next.includes(now.replace.id)) return;
        const [came, more] = next.filter((id) => !before.includes(id));
        const replace = next.length === before.length && !more && chain.find(({ id }) => id === came);
        setPicking(replace ? { ...now, replace } : undefined);
      },
    ),
  );
  // the pictures of all presets, those beside this one first: none of them comes late
  createEffect(() => {
    const all = library()?.gear ?? [];
    const far = (place: number) => Math.min(...[-1, 1].map((by) => Math.abs(place - (near(by as 1 | -1) ?? 0))));
    const places = untrack(() => [...all.keys()].sort((one, other) => far(one) - far(other)));
    const timer = setInterval(() => {
      const place = places.shift();
      if (place === undefined) clearInterval(timer);
      else faces(all[place]).forEach(ready);
    }, 20);
    onCleanup(() => clearInterval(timer));
  });
  createEffect(() => {
    for (const block of chain) if (block.kind === speakerCabinet) prepare(box(block));
  });
  // the last one stays while its page leaves
  const block = createMemo<Block>((last) => chain[place()] ?? last, create(BlockSchema));

  const choose = (block: Block) => {
    if (live()) return flip(block);
    setChosen(block.id);
    setEditing(!wide());
  };
  let last: Promise<unknown> = Promise.resolve();
  /** Puts something in place of the block that is about to be replaced, once the one before has come. */
  const attempt = (...[kind, file, box]: [kind: string, file?: string, box?: number]) => {
    last = last.then(async () => {
      const replace = picking()?.replace?.id;
      if (replace === undefined) return;
      const block = await add(kind, { replace }, file, box);
      if (block) setPicking((now) => now && { ...now, replace: block });
    });
  };
  keyboard((block) => {
    choose(block);
    document.querySelector<HTMLElement>(".panel [role=slider], .panel .sound button")?.focus();
  });
  return (
    <>
      <section class="page board" classList={{ loading: loading() !== undefined }}>
        <Show when={live()}>
          <Playing />
        </Show>
        <Show
          when={rigState()}
          fallback={
            <>
              <Away />
              <Show when={live()}>
                <Dock />
              </Show>
            </>
          }
        >
          <Show when={live()} fallback={<Head />}>
            <Live />
          </Show>
          <Show when={chain.length || coming()} fallback={<Empty />}>
            <Grid
              choose={choose}
              menu={blockMenu}
              hint={way()}
              feet={
                (severalScenes() || (afoot() && !live()) || (wide() && !live() && quiet())) && (
                  <>
                    <Show when={way() && !severalScenes()}>
                      <span class="way">{way()}</span>
                    </Show>
                    <Show when={severalScenes() || (afoot() && !live())}>
                      <Scenes plain={live()} />
                    </Show>
                    <Show when={wide() && !live()}>
                      <Silence inline />
                    </Show>
                  </>
                )
              }
            />
          </Show>
          <Dock />
          <Show when={wide() && !live() && place() >= 0}>
            <Panel block={block()} there={reach} still={next() !== undefined} />
          </Show>
        </Show>
      </section>
      <Show when={editing() && !wide() && place() >= 0}>
        <Editor block={block()} close={() => setEditing(false)} choose={setChosen} />
      </Show>
      <Show when={picking()}>
        {(picking) => (
          <Picker
            replace={picking().replace}
            show={picking().show}
            close={() => setPicking()}
            choose={(kind, file, box) => {
              const { replace, place } = picking();
              // where it lies beside the board it stays, to try one after the other
              if (replace && wide()) return attempt(kind, file, box);
              setPicking();
              add(kind, { replace: replace?.id, place }, file, box);
            }}
            explore={(gears, query) => {
              const { replace, place } = picking();
              setPicking();
              find({ replace: replace?.id, place }, gears, query);
            }}
          />
        )}
      </Show>
      <Show when={open() === "tempo"}>
        <Tempo />
      </Show>
      <Show when={open() === "levels"}>
        <PedalSheet title="Levels" close={() => setOpen()}>
          <Levels />
        </PedalSheet>
      </Show>
    </>
  );
}

function Head() {
  /** The one that is on its way has its name here at once. */
  const at = () => next() ?? playing();
  const busy = () => power() > 0.7;
  /** What there is to say, and what of it matters most where not all of it has room. */
  const state = () => {
    if (loading() !== undefined) return ["Loading…"];
    if (rigState()?.late && chain.length) return [tooMuch, "Turn a block off"];
    const place = at();
    const saved = place < 0 ? "Not saved yet" : `Preset ${place + 1}`;
    const edited = next() === undefined && place >= 0 && rigState()?.changed;
    const full = busy() && `power ${Math.round(100 * power())}%`;
    const all = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(", ");
    return [all(saved, edited && "edited", full), all(edited ? "Edited" : saved, full), edited ? "Edited" : saved];
  };
  return (
    <header>
      {/* with room for the presets beside the board, it leads nowhere */}
      <Dynamic
        component={broad() ? "div" : "button"}
        type={broad() ? undefined : "button"}
        class="preset-name"
        aria-expanded={broad() || !wide() ? undefined : tab() === "presets"}
        onClick={() => broad() || setTab(tab() === "board" ? "presets" : "board")}
      >
        <Whole text={presetName(at())} />
        <Told of={state()} classes={{ full: busy(), late: !!rigState()?.late && !!chain.length }} />
      </Dynamic>
      <Undo />
      <button type="button" class="tool undo" aria-label="Redo" disabled={!repeatable()} onClick={stepAgain}>
        <Icon name="redo" />
      </button>
      <button
        type="button"
        class="pill save"
        classList={{ lit: next() === undefined && rigState()?.changed && !!chain.length }}
        disabled={!chain.length || next() !== undefined}
        onClick={() => save()}
      >
        Save
      </button>
    </header>
  );
}

const sizes = ["", "long", "longer", "longest"];
/** The name of a preset, as large as it can be and still be read to its end. */
function Whole(properties: { text: string }) {
  let name!: HTMLHeadingElement;
  const fit = () => {
    for (const size of sizes) {
      name.className = `short ${size}`;
      if (name.scrollHeight < name.clientHeight + 4 && name.scrollWidth < name.clientWidth + 1) return;
    }
  };
  onMount(() => {
    createEffect(on(() => properties.text, fit));
    const watch = new ResizeObserver(fit);
    watch.observe(name.parentElement as HTMLElement);
    onCleanup(() => watch.disconnect());
    document.fonts.ready.then(fit);
  });
  return <h1 ref={name}>{properties.text}</h1>;
}

/** The first of these that has room on one line. */
function Told(properties: { of: string[]; classes: Record<string, boolean> }) {
  let line!: HTMLElement;
  const fit = () => {
    for (const text of properties.of) {
      line.textContent = text;
      if (line.scrollWidth <= line.clientWidth) return;
    }
  };
  onMount(() => {
    createEffect(on(() => [properties.of.join(), ...Object.values(properties.classes)].join(), fit));
    const watch = new ResizeObserver(fit);
    watch.observe(line.parentElement as HTMLElement);
    onCleanup(() => watch.disconnect());
    document.fonts.ready.then(fit);
  });
  return <small classList={properties.classes} ref={line} />;
}

/** What holds while the feet play, also when the pedal is away. */
function Playing() {
  stayAwake();
  layer(() => setLive(false));
  return null;
}

/** The preset, to read from afar while the feet play. */
function Live() {
  const tooLate = () => rigState()?.late && chain.length > 0;
  const [fit, setFit] = createSignal(1);
  /** As large as the room allows, on one line. */
  const Name = () => {
    let name!: HTMLHeadingElement;
    let sample!: HTMLSpanElement;
    onMount(() => {
      const measure = () => setFit(Math.min(1, name.clientWidth / (sample.offsetWidth + 1)));
      createEffect(on(() => presetName(playing()), measure));
      const watch = new ResizeObserver(() => requestAnimationFrame(measure));
      watch.observe(name);
      watch.observe(sample);
      onCleanup(() => watch.disconnect());
    });
    return (
      <>
        <h1 class="short" ref={name}>
          {presetName(playing())}
        </h1>
        <span class="whole" ref={sample} aria-hidden="true">
          {presetName(playing())}
        </span>
      </>
    );
  };
  return (
    // always as high, so that nothing moves under the foot
    <header class="live" aria-live="polite">
      <div class="played" style={{ "--fit": fit() }}>
        <Show when={playing() >= 0}>
          <b>{playing() + 1}</b>
        </Show>
        <div>
          <Name />
          <small
            classList={{
              saved:
                next() === undefined
                  ? playing() >= 0
                    ? !rigState()?.changed
                    : !chain.length
                  : loading() === undefined,
            }}
          >
            {loading() !== undefined ? "Loading…" : playing() >= 0 ? "Edited" : "Not saved yet"}
          </small>
        </div>
      </div>
      <Show
        when={soundState()?.bypass}
        fallback={
          <Show when={tooLate()}>
            <p class="pill late">
              <For each={tooMuch.split(/(?<=:) /)}>{(part) => <span>{part} </span>}</For>
            </p>
          </Show>
        }
      >
        <Bypassed />
      </Show>
    </header>
  );
}

const Steps = () => (
  <span class="steps">
    <For each={[-1, 1] as const}>
      {(by) => (
        <button
          type="button"
          aria-label={by < 0 ? "Previous preset" : "Next preset"}
          disabled={near(by) === undefined}
          onClick={() => step(by, live())}
        >
          <Icon name={by < 0 ? "back" : "next"} />
          <Show when={live()}>
            <small class="short">{presetName(near(by))}</small>
          </Show>
        </button>
      )}
    </For>
    <Show when={!live()}>
      <small aria-hidden="true">Preset</small>
    </Show>
  </span>
);

const beat = (tempo: number) => ({ "animation-duration": `${60 / tempo}s` });

/** Tells the styles how far a part reaches up, from the bottom of the page. */
function reach(part: HTMLElement) {
  const watch = new ResizeObserver(() =>
    document.body.style.setProperty("--dock", `${innerHeight - part.getBoundingClientRect().top}px`),
  );
  watch.observe(part);
  onCleanup(() => watch.disconnect());
}

/** What the thumb reaches for. */
function Dock() {
  soundState.hold();
  const level = (of: "input" | "output") => describe(levels[of], soundState()?.settings?.[of] ?? 0)[0];
  const Word = (properties: { icon: string; title: string; class?: string; off?: boolean; press: () => void }) => (
    <button
      type="button"
      class={`word ${properties.class ?? ""}`}
      disabled={properties.off}
      onClick={() => properties.press()}
    >
      <Icon name={properties.icon} />
      <small>{properties.title}</small>
    </button>
  );
  const Tune = () => <Word icon="tuner" title="Tuner" off={!rigState()} press={() => setTuning(true)} />;
  const tap = () => act(() => rig.tap({}));
  /** While the feet play, a finger taps the tempo at once. */
  const hand = () =>
    live()
      ? {
          onPointerDown: tap,
          onContextMenu: (event: Event) => event.preventDefault(),
          onKeyDown: (event: KeyboardEvent) => event.key === "Enter" && tap(),
        }
      : { onClick: () => setOpen("tempo") };
  let dock!: HTMLDivElement;
  // a message lies right above it
  onMount(() => {
    createEffect(() => (live() || !wide()) && reach(dock));
  });
  return (
    <div class="dock" classList={{ live: live() }} ref={dock}>
      <Show when={live() && near(1) !== undefined}>
        <Steps />
      </Show>
      <Show when={!live()}>
        <button
          type="button"
          class="pill level"
          classList={{ alarm: soundState()?.bypass }}
          aria-label="Levels"
          onClick={() => setOpen("levels")}
        >
          <Icon name="levels" />
          <Switch
            fallback={
              <>
                <span>In {level("input")}</span>
                <span>Out {level("output")}</span>
              </>
            }
          >
            <Match when={soundState()?.bypass}>Bypassed</Match>
            <Match when={softly()}>
              <div>
                {softly()} <small class="unit">by foot</small>
              </div>
            </Match>
          </Switch>
        </button>
      </Show>
      <button
        type="button"
        class="pill tempo"
        aria-label={live() ? "Tap the tempo" : "Tempo"}
        disabled={!rigState()}
        {...hand()}
      >
        <i style={beat(rigState()?.tempo || 120)} />
        {(rigState()?.tempo ?? 120).toFixed(0)}
        <small class="unit">{live() ? "Tap" : "BPM"}</small>
      </button>
      <Show
        when={!live()}
        fallback={
          <>
            <Tune />
            <Word icon="check" title="Done" class="done" press={() => setLive(false)} />
          </>
        }
      >
        <Steps />
        <Tune />
        <Word icon="live" title="Live" press={() => setLive(true)} />
        <Word icon="plus" title="Add" class="add" off={next() !== undefined} press={() => setPicking({})} />
      </Show>
    </div>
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
};

function Tempo() {
  const [mine, setMine] = createSignal<number>();
  createEffect(on(rigState, () => setMine(), { defer: true }));
  const send = throttle(
    (tempo) => rig.setTempo({ tempo }),
    () => setMine(),
  );
  const hold: Hold = {
    range: beats,
    value: () => mine() ?? rigState()?.tempo ?? 120,
    set: (to) => {
      const tempo = limit(Math.round(to), beats.min, beats.max);
      setMine(tempo);
      send(tempo);
    },
  };
  return (
    <PedalSheet title="Tempo" close={() => setOpen()}>
      <Stepper hold={hold} />
      <button type="button" class="beat-pad" onPointerDown={() => act(() => rig.tap({}))}>
        <i style={beat(hold.value())} />
        Tap
      </button>
    </PedalSheet>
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
      <h2>Nothing on the board</h2>
      <p>The guitar goes straight through.{live() ? "" : " Add something, or start with one of these."}</p>
      <Show when={!live() && copied()}>
        {(copied) => (
          <button type="button" class="pill" onClick={() => paste(0)}>
            Paste “{copied().title}”
          </button>
        )}
      </Show>
      <Show when={!live()}>
        <div class="starters">
          <For each={starters}>
            {({ title, kinds }) => (
              <button type="button" disabled={busy()} onClick={() => start(kinds)}>
                <b>{title}</b>
                <Strip gear={kinds.map((kind) => ({ kind, look: cased(kind, firstBox()) }))} />
              </button>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}
