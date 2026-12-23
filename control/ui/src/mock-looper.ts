/** The looper of the stand-in, as rig/looper.go and effect/looper_press.go of the firmware have it, without a sound. */
import { create } from "@bufbuild/protobuf";
import type { ServiceImpl } from "@connectrpc/connect";
import {
  type Looper,
  type LooperSettings,
  LooperSettings_Click,
  LooperSettings_Stop,
  LooperSettingsSchema,
  LooperState_Mode as Mode,
  LooperSettings_Start as Start,
} from "./gen/looper_pb";
import { states } from "./mock-states";

type Does = "one" | "record" | "play" | "stop" | "clear" | "undo" | "redo" | "undone" | "once" | "half" | "reverse";

export function standInLooper(tempo: () => number, changed: () => void) {
  let settings: LooperSettings = create(LooperSettingsSchema, {
    start: Start.COUNTED,
    count: 1,
    bars: 4,
    beats: 4,
    click: LooperSettings_Click.COUNT,
    clickLevel: -12,
    threshold: -40,
    fade: 3,
    feedback: 100,
  });
  let now = Mode.EMPTY;
  let since = 0; // seconds, when the position was 0
  let [length, beats, layers, undone] = [0, 0, 0, 0];
  let cleared: (() => void) | undefined;
  let [waits, stopping, once] = [false, false, false];
  let next: ReturnType<typeof setTimeout> | undefined;
  const time = () => performance.now() / 1000;
  const speed = () => (settings.half ? 0.5 : 1) * (settings.reverse ? -1 : 1);
  const beat = () => 60 / tempo();
  const bar = () => settings.beats * beat();
  const later = (seconds: number, go: () => void) => {
    clearTimeout(next);
    next = setTimeout(() => {
      go();
      changed();
    }, seconds * 1000);
  };
  const place = () => {
    const at = (time() - since) * speed();
    return length ? ((at % length) + length) % length : 0;
  };
  const rest = () => (length - place()) / Math.abs(speed());
  function to(mode: Mode) {
    clearTimeout(next);
    [now, waits, stopping, once] = [mode, false, false, false];
  }
  function record() {
    to(Mode.RECORDING);
    since = time();
    [length, layers, undone, cleared] = [settings.bars * bar(), 0, 0, undefined];
    if (length) later(length, close);
  }
  function close() {
    beats = length || settings.start === Start.COUNTED ? Math.max(1, Math.round((time() - since) / beat())) : 0;
    length = length && time() - since > length - 0.1 ? length : beats ? beats * beat() : time() - since;
    since = time();
    to(settings.overdubs ? Mode.OVERDUBBING : Mode.PLAYING);
    if (settings.overdubs) layers = 1;
  }
  function begin() {
    if (settings.start === Start.COUNTED) {
      const bars = settings.count * bar();
      to(Mode.COUNTING);
      since = time() + bars;
      later(bars, record);
    } else if (settings.start === Start.PLAYED) {
      to(Mode.ARMED);
      if (!states.has("quiet")) later(4, record);
    } else record();
  }
  function layer() {
    to(Mode.OVERDUBBING);
    [layers, undone] = [Math.min(8, layers + 1), 0];
  }
  function overdub() {
    if (settings.overdub === Start.AT_ONCE) return layer();
    if (now === Mode.STOPPED) play();
    waits = true;
    later(settings.overdub === Start.PLAYED ? 3 : rest(), layer);
  }
  function play() {
    if (now === Mode.STOPPED) since = time();
    to(Mode.PLAYING);
  }
  function stop() {
    if (now < Mode.RECORDING) return to(Mode.EMPTY);
    if (now === Mode.RECORDING) close();
    if (settings.stop === LooperSettings_Stop.NOW || stopping) return to(Mode.STOPPED);
    stopping = true;
    later(settings.stop === LooperSettings_Stop.FADE ? settings.fade : rest(), () => to(Mode.STOPPED));
  }
  function clear() {
    const kept = { length, beats, layers, undone };
    const full = now >= Mode.PLAYING;
    to(Mode.EMPTY);
    if (!full) return;
    [length, layers, undone] = [0, 0, 0];
    cleared = () => {
      ({ length, beats, layers, undone } = kept);
      cleared = undefined;
      to(Mode.STOPPED);
    };
  }
  function takeOff() {
    if (cleared) return cleared();
    if (now === Mode.OVERDUBBING) to(Mode.PLAYING);
    if (layers) [layers, undone] = [layers - 1, undone + 1];
  }
  function bringBack() {
    if (undone) [layers, undone] = [layers + 1, undone - 1];
  }
  const press = () => {
    if (now === Mode.EMPTY) begin();
    else if (now < Mode.RECORDING) to(Mode.EMPTY);
    else if (now === Mode.RECORDING) close();
    else if (now === Mode.PLAYING && !waits && !stopping) overdub();
    else play();
  };
  const does: Record<Does, () => unknown> = {
    one: press,
    record: () => (now === Mode.STOPPED ? overdub() : press()),
    play: () => (now === Mode.STOPPED ? play() : now === Mode.RECORDING ? close() : stop()),
    stop,
    clear,
    undo: takeOff,
    redo: bringBack,
    undone: () => (undone ? bringBack() : takeOff()),
    once: () => {
      if (now < Mode.PLAYING) return;
      since = time();
      to(Mode.PLAYING);
      once = true;
      later(rest(), () => to(Mode.STOPPED));
    },
    half: () => turn({ half: !settings.half }),
    reverse: () => turn({ reverse: !settings.reverse }),
  };
  function turn(next: Partial<LooperSettings>) {
    const at = place();
    settings = { ...settings, ...next };
    since = time() - at / speed();
  }
  const state = () => ({
    mode: now,
    position: now <= Mode.RECORDING ? (now % 2 ? time() - since : 0) : now === Mode.STOPPED ? 0 : place(),
    length,
    beat:
      now === Mode.COUNTING || (now === Mode.RECORDING && (length || settings.start))
        ? beat()
        : beats && length / beats,
    speed: speed(),
    ...{ layers, undone, cleared: !!cleared, stopping, waits, once, settings },
    guitar: states.has("quiet") ? -90 : -52 + 6 * Math.sin(time()),
  });
  return {
    /** Does what a foot asks for. */
    does: (what: Does) => does[what](),
    mode: () => now,
    lit: (what: Does) =>
      ({
        one: now !== Mode.EMPTY && now !== Mode.STOPPED,
        record: [Mode.COUNTING, Mode.ARMED, Mode.RECORDING, Mode.OVERDUBBING].includes(now) || waits,
        play: now === Mode.PLAYING || now === Mode.OVERDUBBING,
        undone: undone > 0,
        half: settings.half,
        reverse: settings.reverse,
        ...{ once, stop: false, clear: false, undo: false, redo: false },
      })[what],
    state,
    answers: {
      configure: (next: LooperSettings) => {
        turn(create(LooperSettingsSchema, next));
        changed();
        return {};
      },
    } satisfies Partial<ServiceImpl<typeof Looper>>,
  };
}
