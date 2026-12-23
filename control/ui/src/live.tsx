import { For, onCleanup, onMount, Show } from "solid-js";
import {
  blockOf,
  doing,
  known,
  modes,
  type Slot,
  scenes,
  setBinding,
  setListing,
  setMode,
  severalScenes,
  stage,
  switches,
  tread,
} from "./feet";
import { createRank, Fitted } from "./fitted";
import { Mode, Target_Action } from "./gen/controllers_pb";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { layer, setLive, setTuning, stayAwake } from "./layers";
import { called, Look } from "./look";
import { Away } from "./parts";
import { Bypassed } from "./pedal";
import { tooMuch } from "./power";
import { leap, near, playing, save, step } from "./presets";
import { add, room, playing as scene } from "./scenes";
import { act, library, presetName, rig, rigState, soundState } from "./state";
import { chain } from "./turn";
import { Down, quiet, softly } from "./volume";
import { fromBelow } from "./wiring";
import "./live.css";

const mode = () => stage()?.mode ?? Mode.PRESET;
const count = () => switches().length;

/** The first and the last preset of the bank before or after, of those that have any. */
function bank(by: 1 | -1) {
  const names = library()?.presets ?? [];
  const all = Math.ceil(names.length / count());
  const now = stage()?.bank ?? 0;
  for (let far = 1; far < all; far++) {
    const at = ((now + by * far + all * far) % all) * count();
    if (names.slice(at, at + count()).some(Boolean)) return `Presets ${at + 1}\u00a0to\u00a0${at + count()}`;
  }
}
/** What the switches for previous and next lead to: as in firmware/internal/rig/presses.go. */
const beside = (by: 1 | -1) => {
  if (mode() === Mode.PRESET) return bank(by);
  if (mode() === Mode.STOMP) return near(by) === undefined ? undefined : presetName(near(by));
  return severalScenes() ? scenes().at((scene() + by) % scenes().length) : undefined;
};

/** What a switch has to show. The pedal says it, only tones and cabinets have a name here as on the board. */
const face = (slot: Slot) => {
  const { name = "", on = false, target } = stage()?.switches[slot.number] ?? {};
  const mine = mode() === Mode.STOMP ? doing(slot).what : undefined;
  const block = target && blockOf(target);
  const plain = !mine?.name && block && target?.action === Target_Action.BLOCK;
  return {
    name: plain ? called(block) : name,
    on,
    block,
    line: target?.action === Target_Action.KNOB && called(block),
    held: !!mine?.momentary,
  };
};

/** One switch of the controller. A finger does with it what the foot does. */
function Pad(properties: { slot: Slot; rank: ReturnType<typeof createRank> }) {
  const { slot } = properties;
  const now = () => face(slot);
  const place = () => (stage()?.bank ?? 0) * count() + slot.number;
  const stomp = () => mode() === Mode.STOMP;
  /** One of several is filled, what is on has its lamp. */
  const chosen = () => {
    if (stomp() || !now().name) return false;
    return mode() === Mode.SCENE ? slot.number === scene() : place() === playing();
  };
  /** What a free one leads to: something to do for a switch, or the next scene. */
  const free = () => {
    if (now().name) return;
    if (stomp()) return { title: "", go: () => setBinding(slot) };
    if (mode() === Mode.SCENE && slot.number === scenes().length && room()) return { title: "Add a scene", go: add };
  };
  let down = false;
  const press = () => {
    if (!now().name) return free()?.go();
    if (mode() === Mode.PRESET) return leap(place());
    down = stomp() && !!doing(slot).what?.momentary;
    tread({ action: Target_Action.SWITCH, number: slot.number });
  };
  const leave = () => {
    if (down) tread({ action: Target_Action.SWITCH, number: slot.number });
    down = false;
  };
  onCleanup(leave);
  return (
    <button
      type="button"
      class="pad"
      classList={{ chosen: chosen(), stomp: stomp(), on: stomp() && now().on, free: !now().name }}
      aria-label={now().name || free()?.title || `Switch ${slot.number + 1}: nothing`}
      aria-pressed={stomp() ? now().on : chosen()}
      disabled={!now().name && !free()}
      onPointerDown={(event) => {
        if (event.button) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        press();
      }}
      onPointerUp={leave}
      onPointerCancel={leave}
      onContextMenu={(event) => {
        event.preventDefault();
        if (stomp()) setBinding(slot);
      }}
      onKeyDown={(event) => {
        if (event.repeat || !["Enter", " "].includes(event.key)) return;
        event.preventDefault();
        press();
      }}
      onKeyUp={leave}
    >
      <span class="head">
        <b>{slot.number + 1}</b>
        <Show when={mode() === Mode.PRESET && now().name}>
          <small>Preset {place() + 1}</small>
        </Show>
        <Show when={stomp() && now().name}>
          <Show when={now().held}>
            <small class="held">While held</small>
          </Show>
          <i class="lamp" classList={{ out: !now().on }} />
        </Show>
      </span>
      <Show when={stomp() && now().block}>
        {(block) => (
          <span class="picture">
            <Look block={block() as Block} />
          </span>
        )}
      </Show>
      <Fitted
        text={now().name}
        rank={properties.rank}
        sizes={[128, 112, 96, 84, 72, 64, 56, 50, 46, 42, 38, 35, 32, 29, 26, 24, 22, 20, 18, 17, 16, 15, 14]}
      />
      <Show when={now().line}>
        <small class="short">{now().line}</small>
      </Show>
      <Show when={free()}>
        {(free) => (
          <span class="add">
            <Icon name="plus" />
            {free().title}
          </span>
        )}
      </Show>
    </button>
  );
}

/** The page for the stage: the switches as the controller has them, to be read from afar. */
export function Floor() {
  stayAwake();
  soundState.hold();
  layer(() => setLive(false));
  return (
    <section class="page floor">
      <Show when={rigState()} fallback={<Away />}>
        <Playing />
      </Show>
      <Below />
    </section>
  );
}

/** Tells the styles where a part is: a message lies on its middle. */
function middle(part: HTMLElement) {
  onMount(() => {
    const watch = new ResizeObserver(() => {
      const { top, height, left, right } = part.getBoundingClientRect();
      const { style } = document.body;
      style.setProperty("--middle", `${top + height / 2}px`);
      style.setProperty("--from", `${left}px`);
      style.setProperty("--to", `${innerWidth - right}px`);
    });
    for (const one of part.parentElement?.children ?? []) watch.observe(one);
    onCleanup(() => watch.disconnect());
  });
}

function Playing() {
  const gone = () => known().every(({ connected }) => !connected);
  /** In one row as far as that goes, and in two columns where the screen stands. */
  const across = () => (count() <= 5 ? count() : count() <= 8 ? Math.ceil(count() / 2) : 5);
  const order = () => {
    const all = switches();
    return fromBelow() && count() > 5 ? [...all.slice(across()), ...all.slice(0, across())] : all;
  };
  const rank = createRank();
  /** Nobody saved anything yet. */
  const bare = () => mode() === Mode.PRESET && !library()?.presets.some(Boolean);
  return (
    <>
      <header>
        <div class="plays">
          <h1>
            <Fitted
              text={presetName(playing())}
              before={playing() < 0 ? "" : `${playing() + 1}`}
              sizes={[104, 94, 84, 72, 64, 56, 50, 46, 42, 38, 35, 32, 29, 26, 24, 20, 17, 15]}
            />
          </h1>
          <p class="short">
            {[
              severalScenes() && scenes()[scene()],
              rigState()?.changed && "Edited",
              gone() && "The controller is not here now",
              !quiet() && softly() && `${softly()} by foot`,
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </div>
        <Show
          when={soundState()?.bypass}
          fallback={
            <Show
              when={quiet()}
              fallback={
                <Show when={rigState()?.late && chain.length}>
                  <p class="pill late">{tooMuch}</p>
                </Show>
              }
            >
              <Down />
            </Show>
          }
        >
          <Bypassed />
        </Show>
      </header>
      <div class="modes" role="radiogroup" aria-label="What the switches do">
        <For each={modes}>
          {([one, title]) => (
            // biome-ignore lint/a11y/useSemanticElements: a radio input cannot look like this
            <button
              type="button"
              class="option"
              role="radio"
              aria-checked={mode() === one}
              onClick={() => setMode(one)}
            >
              {title}
            </button>
          )}
        </For>
      </div>
      <div
        class="pads"
        style={{ "--across": across(), "--count": count() }}
        classList={{ few: count() < 4, many: count() > 6 }}
      >
        <For each={order()}>{(slot) => <Pad slot={slot} rank={rank} />}</For>
      </div>
      <div class="banks" ref={middle}>
        <Show
          when={!bare()}
          fallback={
            <>
              <p>Saved presets appear here, one on each switch.</p>
              <Show when={chain.length}>
                <button type="button" onClick={save}>
                  Save the board
                </button>
              </Show>
            </>
          }
        >
          <For each={[-1, 1] as const}>
            {(by) => (
              <button
                type="button"
                aria-label={`${by < 0 ? "Previous" : "Next"}: ${beside(by) ?? "nothing"}`}
                disabled={beside(by) === undefined}
                onClick={() => {
                  if (mode() === Mode.STOMP) return step(by, true);
                  tread({ action: by < 0 ? Target_Action.PREVIOUS : Target_Action.NEXT });
                }}
              >
                <Icon name={by < 0 ? "back" : "next"} />
                <span class="short">{beside(by) ?? `No other ${["bank", "preset", "scene"][mode()]}`}</span>
              </button>
            )}
          </For>
        </Show>
      </div>
    </>
  );
}

/** What a finger reaches for. It stays when the pedal is away. */
function Below() {
  const tap = () => act(() => rig.tap({}));
  return (
    <div class="below">
      <button
        type="button"
        class="tempo"
        aria-label="Tap the tempo"
        disabled={!rigState()}
        onPointerDown={tap}
        onKeyDown={(event) => event.key === "Enter" && tap()}
      >
        <i style={{ "animation-duration": `${60 / (rigState()?.tempo || 120)}s` }} />
        {(rigState()?.tempo ?? 120).toFixed(0)}
        <small>Tap</small>
      </button>
      <button type="button" disabled={!rigState()} onClick={() => setTuning(true)}>
        <Icon name="tuner" />
        <small>Tuner</small>
      </button>
      <button type="button" disabled={!rigState()} onClick={() => setListing(true)}>
        <Icon name="adjust" />
        <small>Set up</small>
      </button>
      <button type="button" class="done" onClick={() => setLive(false)}>
        <Icon name="check" />
        <small>Done</small>
      </button>
    </div>
  );
}
