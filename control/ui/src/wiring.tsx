import { create } from "@bufbuild/protobuf";
import { createEffect, createMemo, createSignal, For, Index, type JSX, onCleanup, Show } from "solid-js";
import {
  type Aim,
  afoot,
  aim,
  count,
  doing,
  inShort,
  known,
  pedals,
  type Slot,
  setBinding,
  setListing,
  setWiring,
  slotName,
  stage,
  switches,
  told,
  treads,
  waits,
  wiring,
} from "./feet";
import {
  type Control,
  type Controls,
  type Found,
  Controller_Input as Input,
  type Learning,
  Mode,
  Control_Press as Press,
  Learning_Step as Step,
  Target_Action,
  TargetSchema,
  Trigger_Sort,
} from "./gen/controllers_pb";
import { Icon } from "./icons";
import { setLive, setTab } from "./layers";
import { ask, PedalSheet, Row, Switch } from "./parts";
import { memorize, recall } from "./pedals";
import { act, controllers, rigState } from "./state";
import { setAsked } from "./turn";
import "./wiring.css";

const settings = () => rigState()?.controls;
const configure = (next: Partial<Pick<Controls, "switches" | "channel" | "hold" | "controls">>) => {
  const { switches = 0, channel = 0, hold = false, controls = [] } = settings() ?? {};
  return act(() => controllers.configure({ switches, channel, hold, controls, ...next }));
};

const layout = "switches from below";
/** Whether the first switch of two rows is at the bottom, where it is on some controllers. */
const [below, setBelow] = createSignal(recall(layout) === "yes");
export const fromBelow = below;

/** Follows a stream of the pedal for as long as the page is in sight, and perhaps again when it is back. */
function follow<Item>(
  open: (signal: AbortSignal) => AsyncIterable<Item>,
  got: (item: Item) => void,
  over: () => void,
  resumes = false,
) {
  let stop: AbortController | undefined;
  const start = async () => {
    stop?.abort();
    const mine = new AbortController();
    stop = mine;
    try {
      for await (const item of open(mine.signal)) if (!mine.signal.aborted) got(item);
    } catch {
      // the pedal went, or cannot do it: over() says what to do then
    }
    if (!mine.signal.aborted) over();
  };
  const hidden = () => {
    if (!document.hidden) return resumes && start();
    stop?.abort();
    if (!resumes) over();
  };
  start();
  document.addEventListener("visibilitychange", hidden);
  onCleanup(() => {
    stop?.abort();
    document.removeEventListener("visibilitychange", hidden);
  });
  return start;
}

const ways: Record<Input, string> = {
  [Input.BLUETOOTH]: "Bluetooth",
  [Input.USB]: "USB",
  [Input.DIN]: "MIDI input",
};
const [coming, setComing] = createSignal(""); // the one that was chosen, until it is connected

/** The Bluetooth controllers around that the pedal does not know yet. */
function Nearby() {
  const [found, setFound] = createSignal<Found[]>([]);
  const [over, setOver] = createSignal(false);
  const again = follow(
    (signal) => controllers.find({}, { signal }),
    // each keeps its place and new ones come last, so that none slips under the finger
    ({ found }) =>
      setFound((before) => {
        const at = (one: Found) => before.findIndex(({ controller }) => controller?.id === one.controller?.id) >>> 0;
        return found.toSorted((one, other) => at(one) - at(other));
      }),
    () => setOver(true),
    true,
  );
  const fresh = () => found().filter(({ controller }) => !known().some(({ id }) => id === controller?.id));
  const near = (strength: number) => (strength > -60 ? "Right here" : strength > -80 ? "Near" : "Far away");
  return (
    <>
      <h3>{known().length ? "Others nearby" : "Bluetooth controllers nearby"}</h3>
      <div class="box">
        <Index each={fresh()}>
          {(one) => (
            <Row
              picture={<Icon name="controller" />}
              title={one().controller?.name || "A controller without a name"}
              lines={[near(one().strength)]}
              end={<span class="connect">Connect</span>}
              open={() => {
                const { id = "", name = "" } = one().controller ?? {};
                setComing(id);
                act(() => controllers.keep({ id, name })).then((done) => done || setComing(""));
              }}
            />
          )}
        </Index>
        <Show when={!fresh().length}>
          <p class="dim quiet">
            {over() ? "The search is over." : "Turn the controller on. It shows up here within some seconds."}
          </p>
        </Show>
      </div>
      <Show when={over()}>
        <button
          type="button"
          class="wide"
          onClick={() => {
            setOver(false);
            again();
          }}
        >
          Look again
        </button>
      </Show>
    </>
  );
}

/** What comes from the feet, whatever it does: to see that they are heard. */
function Arrivals() {
  const all = () => stage()?.presses ?? 0;
  const before = all();
  const times = () => all() - before;
  const pressed = () => (times() ? stage()?.pressed : undefined);
  const isSwitch = () => pressed()?.action === Target_Action.SWITCH;
  const said = () => {
    const now = pressed();
    if (!now) return `${treads().length ? "No switch" : "Nothing"} has arrived yet.`;
    const more = times() > 1 ? ` ${times()} presses in all.` : "";
    const { action, number } = now;
    return `${isSwitch() ? slotName({ pedal: false, number }) : told(aim(action, { number })).title} arrived.${more}`;
  };
  /** It is a way to try the switches, and still plays. */
  const careful = {
    [Mode.PRESET]: "Careful: a switch also loads its preset now.",
    [Mode.STOMP]: "Careful: a switch also turns its effect on or off now.",
    [Mode.SCENE]: "Careful: a switch also changes the scene now.",
    [Mode.LOOPER]: "Careful: a switch also works the looper now.",
  };
  return (
    <>
      {/* a pedal with an older program does not tell what arrives */}
      <Show when={stage()?.presses !== undefined} fallback={<p>Press a switch: it does its work at once.</p>}>
        <p>Press each switch once: it is marked here when it arrives.</p>
        <div class="heard" aria-hidden="true">
          <For each={switches()}>
            {({ number }) => (
              <b class="ring" classList={{ latest: isSwitch() && pressed()?.number === number }}>
                {number + 1}
              </b>
            )}
          </For>
        </div>
        <p role="status" class="news" classList={{ dim: !times() }}>
          {said()}
        </p>
      </Show>
      <For each={treads().map(({ number }) => number)}>
        {(number) => {
          const slot = { pedal: true, number };
          const at = () => Math.round(100 * (treads().find((one) => one.number === number)?.position ?? 0));
          return (
            <div class="position">
              <Icon name="treadle" />
              <span>
                <b>{slotName(slot)}</b>{" "}
                {waits(slot)
                  ? "is not the volume yet: move it to the toe once"
                  : `moves ${inShort(slot, doing(slot).what)}`}
              </span>
              <b>{at()}%</b>
              <i>
                <i style={{ width: `${at()}%` }} />
              </i>
            </div>
          );
        }}
      </For>
      <Show when={!treads().length && stage()?.presses !== undefined}>
        <p class="dim position">An expression pedal shows up here as soon as it moves.</p>
      </Show>
      <p class="dim">{careful[stage()?.mode ?? Mode.PRESET]}</p>
    </>
  );
}

export function Controllers() {
  const [more, setMore] = createSignal(false);
  const [teaching, setTeaching] = createSignal(false);
  const [helping, setHelping] = createSignal(false);
  createEffect(() => known().some(({ id, connected }) => connected && id === coming()) && setComing(""));
  const there = () => known().some(({ connected }) => connected);
  const Step = (properties: { by: 1 | -1 }) => (
    <button
      type="button"
      class="tool"
      aria-label={properties.by < 0 ? "Fewer switches" : "More switches"}
      disabled={count() + properties.by < 1 || count() + properties.by > 10}
      onClick={() => configure({ switches: count() + properties.by })}
    >
      <Icon name={properties.by < 0 ? "minus" : "plus"} />
    </button>
  );
  const Entry = (properties: { icon: string; title: string; line?: string; value?: string; open: () => void }) => (
    <Row
      picture={<Icon name={properties.icon} />}
      title={properties.title}
      lines={[properties.line ?? false]}
      end={
        <>
          <span class="dim end">{properties.value}</span>
          <Icon name="next" />
        </>
      }
      open={properties.open}
    />
  );
  return (
    <>
      <PedalSheet title="Controllers" close={() => setWiring(false)} side full>
        <Show when={known().length}>
          <div class="box">
            <Index each={known()}>
              {(one) => (
                <Row
                  picture={<Icon name="controller" />}
                  title={one().name || ways[one().input]}
                  lines={[
                    <>
                      {/* one without a name is called so already */}
                      {one().name && one().name !== ways[one().input] && `${ways[one().input]} · `}
                      <span classList={{ joined: one().connected }}>
                        {one().connected ? "Connected" : one().id === coming() ? "Connecting…" : "Not here now"}
                      </span>
                    </>,
                  ]}
                >
                  <Show when={one().input === Input.BLUETOOTH}>
                    <button
                      type="button"
                      class="tool"
                      aria-label={`Forget ${one().name}`}
                      onClick={() =>
                        ask(
                          `Forget “${one().name}”?`,
                          [
                            {
                              label: "Forget",
                              danger: true,
                              run: () => act(() => controllers.forget({ id: one().id, name: one().name })),
                            },
                          ],
                          "What the switches do stays. The controller can be connected again.",
                        )
                      }
                    >
                      <Icon name="trash" />
                    </button>
                  </Show>
                </Row>
              )}
            </Index>
          </div>
        </Show>
        <Show when={there()}>
          <div class="box arrived">
            <Arrivals />
            <button
              type="button"
              class="wide strong"
              onClick={() => {
                setWiring(false);
                setTab("board");
                setLive(true);
              }}
            >
              Play
            </button>
          </div>
        </Show>
        <Show
          when={!known().length || more()}
          fallback={
            <button type="button" class="wide" onClick={() => setMore(true)}>
              Connect another one
            </button>
          }
        >
          <Nearby />
          <p class="dim">
            One with a cable needs nothing: plug it into the USB port or the MIDI input, and press a switch once.
          </p>
        </Show>
        <Show when={afoot()}>
          <h3>All controllers</h3>
          <div class="box">
            <Entry
              icon="adjust"
              title="What each switch does"
              line="And the expression pedals"
              open={() => setListing(true)}
            />
            <Row picture={<Icon name="switch" />} title="Switches" lines={["As many as the controller has"]}>
              <Step by={-1} />
              <b class="count">{count()}</b>
              <Step by={1} />
            </Row>
            <Show when={count() > 5}>
              <Row
                picture={<Icon name="controller" />}
                title="Switch 1 is in the lower row"
                lines={["For the picture of the switches"]}
              >
                <Switch
                  title="Switch 1 is in the lower row"
                  on={below()}
                  set={(on) => {
                    memorize(layout, on ? "yes" : "no");
                    setBelow(on);
                  }}
                />
              </Row>
            </Show>
            <Row
              picture={<Icon name="timer" />}
              title="Long presses"
              lines={[
                <span class="whole">
                  Hold the first switch for the tuner, the last for the next mode. The first two together are previous,
                  the last two next. Switches then act when the foot comes up.
                </span>,
              ]}
            >
              <Switch title="Long presses" on={settings()?.hold ?? false} set={(hold) => configure({ hold })} />
            </Row>
          </div>
          <h3>If it does not do what it should</h3>
          <div class="box">
            <Entry
              icon="edit"
              title="Teach a switch or expression pedal"
              line="For an unusual controller"
              value={settings()?.controls.length ? `${settings()?.controls.length} taught` : ""}
              open={() => setTeaching(true)}
            />
            <Entry
              icon="mono"
              title="MIDI channel"
              value={settings()?.channel ? `${settings()?.channel}` : "All"}
              open={() =>
                setAsked({
                  range: {
                    ...{ title: "MIDI channel", unit: "", min: 0, max: 16, defaultValue: 0, log: false },
                    choices: ["All", ...Array.from({ length: 16 }, (_, number) => `${number + 1}`)],
                  },
                  value: () => settings()?.channel ?? 0,
                  set: (channel) => void configure({ channel }),
                })
              }
            />
            <Entry icon="search" title="Something does not work?" open={() => setHelping(true)} />
          </div>
        </Show>
        <Show when={!afoot()}>
          <div class="box">
            <Entry icon="search" title="It does not show up?" open={() => setHelping(true)} />
          </div>
        </Show>
      </PedalSheet>
      <Show when={teaching()}>
        <Teaching close={() => setTeaching(false)} />
      </Show>
      <Show when={helping()}>
        <Help
          close={() => setHelping(false)}
          teach={() => {
            setHelping(false);
            setTeaching(true);
          }}
        />
      </Show>
    </>
  );
}

const troubles: [sees: string, helps: string, teach?: boolean][] = [
  ["It does not show up", "Turn it on, near the pedal, and close other apps that are connected to it."],
  ["Nothing arrives by USB", "Has the controller a switch U – O – H? U is for USB, H is for Bluetooth."],
  ["A switch works only every second time", "The controller turns on and off by itself. Teach this switch.", true],
  ["A switch does something else", "It sends another number than most do. Teach this switch.", true],
  [
    "An expression pedal in the controller does nothing",
    "Set the jack to expression in the controller’s own app. Then teach the expression pedal.",
    true,
  ],
  [
    "The first movement of an expression pedal changes something else",
    "It sends the number of a usual switch. Teach this expression pedal.",
    true,
  ],
  [
    "Nothing is heard",
    "The expression pedal for the volume is at the heel: move it forward. If the controller is gone, the volume comes back after ten seconds.",
  ],
  ["The expression pedal does not move the volume", "Move it to the toe once. Then it is the volume."],
  [
    "The expression pedal does not move the wah",
    "On the page of the wah, choose the mode Pedal. In the other modes the wah moves by itself, and the pedal is the volume.",
  ],
];
const Help = (properties: { close: () => void; teach: () => void }) => (
  <PedalSheet title="Something does not work?" close={properties.close} side full>
    <div class="box troubles">
      <For each={troubles}>
        {([sees, helps, teach]) => (
          <div>
            <b>{sees}</b>
            <p>{helps}</p>
            <Show when={teach && afoot()}>
              <button type="button" class="pill" onClick={properties.teach}>
                Teach it
              </button>
            </Show>
          </div>
        )}
      </For>
    </div>
  </PedalSheet>
);

const slotAim = ({ pedal, number }: Slot) => aim(pedal ? Target_Action.EXPRESSION : Target_Action.SWITCH, { number });
/** What somebody teaches, by its name. */
const titled = (one: Aim) => {
  if (one.action === Target_Action.SWITCH || one.action === Target_Action.EXPRESSION)
    return slotName({ pedal: one.action === Target_Action.EXPRESSION, number: one.number });
  return told(one).title;
};
const atOnce = [
  Target_Action.TAP,
  Target_Action.TUNER,
  Target_Action.BYPASS,
  Target_Action.PREVIOUS,
  Target_Action.NEXT,
  Target_Action.NEXT_MODE,
];
const presses: [Press, string][] = [
  [Press.HOLDS, "It tells when the foot comes and goes"],
  [Press.TURNS, "It sends another value at every press"],
  [Press.REPEATS, "It sends the same at every press"],
];
const messages: Record<Trigger_Sort, string> = {
  [Trigger_Sort.CONTROL_CHANGE]: "control change",
  [Trigger_Sort.PROGRAM_CHANGE]: "program",
  [Trigger_Sort.NOTE]: "note",
};

/** Tells the pedal which message is which switch. */
function Teaching(properties: { close: () => void }) {
  const [wanted, setWanted] = createSignal<Aim>();
  const learned = () => settings()?.controls ?? [];
  const mine = (one: Aim) =>
    learned().findLast(({ target }) => target?.action === one.action && target.number === one.number);
  const Choice = (choice: { one: Aim }) => (
    <Row
      title={titled(choice.one)}
      end={
        <>
          <span class="joined">{mine(choice.one) && "Taught"}</span>
          <Icon name="next" />
        </>
      }
      open={() => setWanted(choice.one)}
    />
  );
  const next = (one: Aim) => {
    const number = one.number + 1;
    return one.action === Target_Action.SWITCH && number < count() ? slotAim({ pedal: false, number }) : undefined;
  };
  const edit = (control: Control) => {
    const others = () => learned().filter((one) => one !== control);
    ask(titled(aim(control.target?.action ?? 0, { number: control.target?.number })), [
      ...(control.press === Press.MOVES
        ? []
        : presses.map(([press, label]) => ({
            label,
            icon: control.press === press ? "check" : "",
            run: () => configure({ controls: learned().map((one) => (one === control ? { ...one, press } : one)) }),
          }))),
      {
        label: "Forget what was taught",
        icon: "trash",
        danger: true,
        run: () => configure({ controls: others() }),
      },
    ]);
  };
  return (
    <PedalSheet
      title={wanted() ? titled(wanted() as Aim) : "What shall StomPi learn?"}
      close={() => (wanted() ? setWanted() : properties.close())}
      side
      full
    >
      <Show
        when={wanted()}
        keyed
        fallback={
          <>
            <h3>Switches</h3>
            <div class="box">
              <For each={switches()}>{(slot) => <Choice one={slotAim(slot)} />}</For>
            </div>
            <h3>Expression pedals</h3>
            <div class="box">
              <For each={pedals().slice(0, 2)}>{(slot) => <Choice one={slotAim(slot)} />}</For>
            </div>
            <h3>In every mode the same</h3>
            <div class="box">
              <For each={atOnce}>{(action) => <Choice one={aim(action)} />}</For>
            </div>
            <Show when={learned().length}>
              <h3>What was taught</h3>
              <div class="box">
                <Index each={learned()}>
                  {(control) => (
                    <Row
                      title={titled(aim(control().target?.action ?? 0, { number: control().target?.number }))}
                      lines={[
                        `${messages[control().triggers[0]?.sort ?? 0]} ${control().triggers[0]?.number}, channel ${control().triggers[0]?.channel || "any"}`,
                      ]}
                      end={<Icon name="more" />}
                      open={() => edit(control())}
                    />
                  )}
                </Index>
              </div>
            </Show>
          </>
        }
      >
        {(one) => (
          <Lesson
            one={one}
            was={(control) =>
              learned().find(({ triggers: [other] }) => {
                const [trigger] = control.triggers;
                return (
                  other?.sort === trigger?.sort &&
                  other?.channel === trigger?.channel &&
                  other?.number === trigger?.number
                );
              })
            }
            keep={(control) => configure({ controls: [...learned(), control] })}
            next={next(one) && (() => setWanted(next(one)))}
            done={() => setWanted()}
          />
        )}
      </Show>
    </PedalSheet>
  );
}

/** Listens until the pedal knows a switch, and says what the foot has to do. */
function Lesson(properties: {
  one: Aim;
  was: (control: Control) => Control | undefined;
  keep: (control: Control) => Promise<boolean>;
  next?: () => void;
  done: () => void;
}) {
  const { one } = properties;
  const treadle = one.action === Target_Action.EXPRESSION;
  const slot = { pedal: treadle, number: one.number };
  const [state, setState] = createSignal<Learning>();
  const [end, setEnd] = createSignal<"" | "kept" | "pedal" | "switch" | "over">("");
  const [replaced, setReplaced] = createSignal("");
  const [waited, setWaited] = createSignal(false);
  const again = follow(
    (signal) => controllers.learn({}, { signal }),
    async (learning) => {
      setState(learning);
      const { control } = learning;
      if (learning.step !== Step.DONE || !control) return;
      const moves = control.press === Press.MOVES;
      if (moves !== treadle) return setEnd(moves ? "pedal" : "switch");
      const before = properties.was(control)?.target;
      const other = before && (before.action !== one.action || before.number !== one.number);
      setReplaced(other ? titled(aim(before.action, { number: before.number })) : "");
      const kept = await properties.keep({
        ...control,
        target: create(TargetSchema, { action: one.action, number: one.number }),
      });
      setEnd(kept ? "kept" : "over");
    },
    () => state()?.step !== Step.DONE && setEnd((now) => now || "over"),
  );
  createEffect(() => {
    if (state()?.last || end()) return setWaited(false);
    const timer = setTimeout(() => setWaited(true), 10_000);
    onCleanup(() => clearTimeout(timer));
  });
  const words = createMemo((): [string, string?] => {
    if (end() === "kept")
      return ["StomPi knows it now.", replaced() && `Until now this was ${replaced().toLowerCase()}.`];
    if (end() === "pedal") return ["That was an expression pedal.", "Here a switch is wanted."];
    if (end() === "switch")
      return ["That was a switch.", "Here an expression pedal is wanted: move it from heel to toe."];
    if (end() === "over") return ["Nothing was learned.", "StomPi listens again when you want."];
    if (state()?.step === Step.AGAIN) return ["Once more."];
    if (state()?.step === Step.HEEL_TO_TOE) return ["Heel down, then all the way to the toe."];
    return [treadle ? "Move the expression pedal." : "Press the switch once."];
  });
  const heard = () => {
    const { last, controller } = state() ?? {};
    return last && !end() ? `${controller}: ${messages[last.sort]} ${last.number}, value ${last.value}` : "";
  };
  const Button = (button: { strong?: boolean; press: () => void; children: JSX.Element }) => (
    <button type="button" class="wide" classList={{ strong: button.strong }} onClick={() => button.press()}>
      {button.children}
    </button>
  );
  return (
    <div class="lesson">
      <Icon name={treadle ? "treadle" : "switch"} />
      <div role="status">
        <h2>{words()[0]}</h2>
        <Show when={end() === "kept" && treadle}>
          <p>It moves {inShort(slot, doing(slot).what)}.</p>
        </Show>
        <p class="dim">
          {words()[1] || heard() || (waited() ? "Nothing arrives. Is the controller in a MIDI mode?" : "")}
        </p>
      </div>
      <Show when={end() && end() !== "kept"}>
        <Button
          strong
          press={() => {
            setState();
            setEnd("");
            again();
          }}
        >
          Try again
        </Button>
      </Show>
      <Show when={end() === "kept" && properties.next}>
        {(next) => (
          <Button strong press={next()}>
            Teach the next switch
          </Button>
        )}
      </Show>
      <Show when={end() === "kept" && treadle}>
        <Button press={() => setBinding(slot)}>Change what it moves</Button>
      </Show>
      <Button strong={end() === "kept" && !properties.next} press={properties.done}>
        {end() ? "Done" : "Cancel"}
      </Button>
    </div>
  );
}

export const Wiring = () => (
  <Show when={wiring()}>
    <Controllers />
  </Show>
);
