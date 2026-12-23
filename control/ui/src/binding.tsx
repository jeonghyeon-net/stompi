import { createEffect, createSignal, For, onCleanup, Show, untrack } from "solid-js";
import { Bar, Choice, Knob } from "./controls";
import {
  type Aim,
  actions,
  aim,
  bereft,
  binding,
  blockOf,
  brief,
  change,
  type Deed,
  deed,
  doing,
  first,
  general,
  hasLooper,
  have,
  holds,
  inShort,
  knobOf,
  listing,
  mostTargets,
  pedals,
  putting,
  reseat,
  type Slot,
  said,
  scenes,
  setBinding,
  setListing,
  setPutting,
  setWiring,
  severalScenes,
  slotName,
  stage,
  switches,
  taught,
  told,
  waits,
  wiring,
} from "./feet";
import { Mode, Target_Action } from "./gen/controllers_pb";
import type { Block } from "./gen/rig_pb";
import { lastStep, quietly } from "./history";
import { Icon } from "./icons";
import { called, Look, silent } from "./look";
import { looper } from "./names";
import { ask, name, PedalSheet, Row, Switch } from "./parts";
import { kind, say, told as tell } from "./state";
import { chain, type Hold, said as spell, turn, value } from "./turn";
import "./binding.css";

/** Says what else a change did. It can only be taken back there for as long as nothing was done after it. */
const announce = (moved: string[]) => moved.length && tell(moved.join(" "), lastStep(), lastStep);

const Ring = (properties: { slot: Slot }) => (
  <Show when={!properties.slot.pedal} fallback={<Icon name="treadle" />}>
    <b class="ring">{properties.slot.number + 1}</b>
  </Show>
);

/** What a switch or a pedal does now, and where that was said. */
const about = (slot: Slot) => {
  const { what, where } = doing(slot);
  const [title, does] = [what?.name, inShort(slot, what)];
  const source = { here: "", everywhere: "In every preset", usual: "" }[where];
  return {
    title: title || does,
    line: [title && does, what?.momentary && "While held", source].filter(Boolean).join(" · "),
  };
};

const Slots = (properties: {
  of: Slot[];
  open: (slot: Slot) => void;
  has?: (slot: Slot) => boolean;
  after?: (slot: Slot) => string | false; // what follows if it is chosen
}) => (
  <div class="box slots">
    <For each={properties.of}>
      {(slot) => (
        <Row
          picture={<Ring slot={slot} />}
          title={about(slot).title}
          lines={[
            [slot.pedal && slotName(slot), about(slot).line, properties.after?.(slot)].filter(Boolean).join(" · "),
          ]}
          current={properties.has?.(slot)}
          end={
            <>
              <span class="joined">{properties.has?.(slot) && "Here now"}</span>
              <Icon name="next" />
            </>
          }
          open={() => properties.open(slot)}
        />
      )}
    </For>
  </div>
);

/** Where a switch is while the feet play: it stays in sight beside what is about it. */
const padOf = ({ pedal, number }: Slot) => (pedal ? undefined : `.pad[data-switch="${number}"]`);

/** All switches and pedals, and what each does. */
function Listing() {
  return (
    <PedalSheet title="What each switch does" close={() => setListing(false)} side full>
      <h3>Switches, in the mode Stomps</h3>
      <Slots of={switches()} open={setBinding} />
      <h3>Expression pedals</h3>
      <Slots of={pedals()} open={setBinding} />
      <p class="dim">In the modes Presets and Scenes the switches have the presets and the scenes in their order.</p>
      <Show when={!wiring()}>
        <div class="box">
          <Row
            picture={<Icon name="controller" />}
            title="Controllers"
            end={<Icon name="next" />}
            open={() => {
              setListing(false);
              setWiring(true);
            }}
          />
        </div>
      </Show>
    </PedalSheet>
  );
}

const percent = { unit: "%", min: 0, max: 100, defaultValue: 100, log: false, choices: [] };
/** What the two ends of a target are a value of. */
const ranged = (one: Aim) => (one.action === Target_Action.VOLUME ? { ...percent, title: "Volume" } : knobOf(one));
const scale = (one: Aim) => (one.action === Target_Action.VOLUME ? 100 : 1);

/** One switch or pedal: what it does, and how. */
function Binding(properties: { slot: Slot }) {
  const { slot } = properties;
  const [adding, setAdding] = createSignal<"too" | "instead">();
  const now = () => doing(slot);
  const what = () => now().what ?? deed([]);
  const set = (next: Partial<Deed>, turned = "") => {
    const all = { ...what(), ...next };
    if (all.targets.length) return have(slot, all, turned);
    return change(
      slot,
      now().where === "everywhere" ? { ...said(slot), everywhere: undefined } : { ...said(slot), here: undefined },
    );
  };
  /** The same, where that may give other blocks another switch. */
  const arrange = (next: Partial<Deed>) => {
    const moved = reseat(slot, () => set(next));
    announce(moved);
  };
  const place = (index: number, next: Partial<Aim>, turned = "") =>
    set({ targets: what().targets.with(index, { ...what().targets[index], ...next }) }, turned);

  /** The knobs as they were before one end was tried out. */
  const before = new Map<string, () => void>();
  onCleanup(() => {
    for (const back of before.values()) back();
  });
  /** What is heard follows the end that is turned. */
  const hear = (one: Aim, to: number) => {
    const block = blockOf(one);
    if (!block) return;
    const [was, id] = [value(block, one.knob), block.id];
    const go = (to: number) => quietly(() => turn({ id }, one.knob, to));
    const key = `${id} ${one.knob}`;
    if (!before.has(key)) before.set(key, () => chain.some((block) => block.id === id) && go(was));
    go(to);
  };
  const end = (index: number, side: "from" | "to"): Hold => {
    const one = () => what().targets[index] ?? aim(Target_Action.NOTHING);
    const mine = untrack(one);
    const range = ranged(mine);
    return {
      range: {
        ...percent,
        ...range,
        title: slot.pedal ? { from: "Heel", to: "Toe" }[side] : { from: "Off", to: "On" }[side],
      },
      value: () => one()[side] * scale(mine),
      set: (to) => {
        place(index, { [side]: to / scale(mine) }, `${index} ${side}`);
        hear(mine, to);
      },
    };
  };

  const Target = (target: { index: number }) => {
    const { index } = target;
    const one = () => what().targets[index] ?? aim(Target_Action.NOTHING);
    const ends = () => !!ranged(one());
    const live = () => {
      const [block, range] = [blockOf(one()), knobOf(one())];
      return block && range && `Now ${spell(range, value(block, one().knob))}`;
    };
    return (
      <div class="target">
        <Row
          picture={
            <Show when={told(one()).block} fallback={<Icon name={told(one()).icon} />}>
              {(block) => <Look block={block() as Block} />}
            </Show>
          }
          title={brief(one(), slot.pedal)}
          lines={[live() || told(one()).line]}
        >
          <Show when={now().where !== "usual"}>
            <button
              type="button"
              class="tool"
              aria-label={`Without ${brief(one(), slot.pedal)}`}
              onClick={() => arrange({ targets: what().targets.toSpliced(index, 1) })}
            >
              <Icon name="close" />
            </button>
          </Show>
        </Row>
        <Show when={ends()}>
          <div class="ends">
            <For each={["from", "to"] as const}>{(side) => <End hold={end(index, side)} />}</For>
          </div>
        </Show>
        <Show when={one().action === Target_Action.BLOCK && (slot.pedal || what().targets.length > 1)}>
          <Choice
            hold={{
              range: {
                ...percent,
                title: slot.pedal ? "At the toe" : "With the switch",
                max: 1,
                choices: ["goes off", "goes on"],
              },
              value: () => one().to,
              set: (to) => place(index, { from: 1 - to, to }),
            }}
          />
        </Show>
      </div>
    );
  };

  const curve: Hold = {
    range: { ...percent, title: "Curve", max: 2, choices: ["Slow start", "Straight", "Fast start"] },
    value: () => 1 - Math.sign(what().curve),
    set: (to) => set({ curve: 1 - to }),
  };
  const smoothing: Hold = {
    range: { ...percent, title: "Smoothing", unit: "ms", min: 25, max: 500, defaultValue: 25, log: true },
    value: () => what().smoothing || 25,
    set: (to) => set({ smoothing: Math.round(to) }, "smoothing"),
  };
  return (
    <>
      <PedalSheet title={slotName(slot)} close={() => setBinding()} clear={padOf(slot)} side full>
        <p class="dim">
          {now().where === "usual"
            ? what().targets.length
              ? "It does this by itself until you change it."
              : "It does nothing yet."
            : now().where === "everywhere"
              ? "The same in every preset that says nothing else."
              : "In this preset."}
          {!slot.pedal && stage()?.mode !== Mode.STOMP ? " It works in the mode Stomps." : ""}
        </p>
        <Show when={waits(slot)}>
          <p class="last">Move the expression pedal to the toe once. Then it is the volume.</p>
        </Show>
        <div class="targets gears">
          {/* by their number, so that a knob stays under the hand */}
          <For each={what().targets.map((one) => `${one.action} ${one.block} ${one.knob} ${one.number}`)}>
            {(_, index) => <Target index={index()} />}
          </For>
        </div>
        <Show when={what().targets.length < mostTargets}>
          <Show
            when={what().targets.length}
            fallback={
              <button type="button" class="wide strong" onClick={() => setAdding("instead")}>
                Choose what it does
              </button>
            }
          >
            <div class="both">
              <Show when={what().targets.length === 1}>
                <button type="button" class="wide" onClick={() => setAdding("instead")}>
                  Something else
                </button>
              </Show>
              <button type="button" class="wide" onClick={() => setAdding("too")}>
                Add something
              </button>
            </div>
          </Show>
        </Show>
        <Show when={what().targets.length}>
          <Show when={slot.pedal} fallback={<Pressed />}>
            <div class="controls">
              <Choice hold={curve} />
              <Bar hold={smoothing} />
            </div>
          </Show>
          <Show when={general(what())}>
            <div class="box">
              <Row title="In every preset" lines={["Unless one says something else"]}>
                <Switch
                  title="In every preset"
                  on={now().where === "everywhere"}
                  set={(on) => change(slot, on ? { everywhere: what() } : { here: what() })}
                />
              </Row>
            </div>
          </Show>
        </Show>
        <Show when={now().where !== "usual"}>
          <button type="button" class="wide" onClick={() => arrange({ targets: [] })}>
            Back to{" "}
            {now().where === "here" && said(slot).everywhere
              ? "what it does in every preset"
              : "what it does by itself"}
          </button>
        </Show>
      </PedalSheet>
      <Show when={adding()}>
        <Choosing
          slot={slot}
          close={() => setAdding()}
          choose={(one) => {
            const all = adding() === "too" ? what().targets : [];
            setAdding();
            if (!all.some((other) => alike(one, other))) arrange(all.length ? { targets: [...all, one] } : deed([one]));
          }}
        />
      </Show>
    </>
  );

  function Pressed() {
    return (
      <div class="box">
        <Row
          title="Name"
          end={<span class="dim end short">{what().name || told(what().targets[0]).title}</span>}
          open={() =>
            name("Name the switch", what().name || told(what().targets[0]).title, "Keep", async (text) =>
              set({ name: text === told(what().targets[0]).title ? "" : text }),
            )
          }
        />
        <Show when={(!taught(slot) || holds(slot)) && what().targets.some(({ action }) => lasting.includes(action))}>
          <Row
            title="Only while the foot is on it"
            lines={[!taught(slot) && "Where the controller tells when the foot goes"]}
          >
            <Switch
              title="Only while the foot is on it"
              on={what().momentary}
              set={(momentary) => set({ momentary })}
            />
          </Row>
        </Show>
      </div>
    );
  }
}

const alike = (one: Aim, other: Aim) =>
  one.action === other.action && one.block === other.block && one.knob === other.knob && one.number === other.number;

const End = (properties: { hold: Hold }) => (
  <Show when={properties.hold.range.choices.length} fallback={<Knob hold={properties.hold} />}>
    <Choice hold={properties.hold} />
  </Show>
);

const common = [
  Target_Action.VOLUME,
  Target_Action.TAP,
  Target_Action.TUNER,
  Target_Action.BYPASS,
  Target_Action.PREVIOUS_PRESET,
  Target_Action.NEXT_PRESET,
  Target_Action.NEXT_MODE,
];
/** What is one way or the other, so that it can be so for as long as the foot is there. */
const lasting = [
  Target_Action.BLOCK,
  Target_Action.KNOB,
  Target_Action.VOLUME,
  Target_Action.CHOOSE_SCENE,
  Target_Action.TUNER,
  Target_Action.BYPASS,
];
const loops = [Target_Action.LOOP_RECORD, Target_Action.LOOP_PLAY, Target_Action.LOOP_UNDO, Target_Action.LOOP_CLEAR];
const more = [Target_Action.LOOP_ONCE, Target_Action.LOOP_HALF, Target_Action.LOOP_REVERSE];

/** What a switch or a pedal could do: a block, one of its knobs, a scene, or something of the whole pedal. */
function Choosing(properties: { slot: Slot; close: () => void; choose: (one: Aim) => void }) {
  const { slot } = properties;
  const [inside, setInside] = createSignal<Block>();
  const turnable = (block: Block) =>
    (kind(block.kind)?.params ?? []).flatMap((range, knob) =>
      range.heavy || range.live || block.idle.includes(knob) ? [] : [{ range, knob }],
    );
  const Do = (one: { action: Target_Action }) => (
    <Row
      picture={<Icon name={actions[one.action]?.[2] ?? ""} />}
      title={actions[one.action]?.[0]}
      lines={[actions[one.action]?.[1]]}
      open={() =>
        properties.choose(
          aim(one.action, one.action === Target_Action.VOLUME ? { from: slot.pedal ? 0 : 0.5, to: 1 } : {}),
        )
      }
    />
  );
  return (
    <PedalSheet
      title={inside() ? called(inside()) : slot.pedal ? "What shall it move?" : "What shall it do?"}
      close={properties.close}
      clear={padOf(slot)}
      side
      full
    >
      <Show
        when={inside()}
        fallback={
          <>
            <Show when={slot.pedal}>
              <div class="box gears">
                <Do action={Target_Action.VOLUME} />
              </div>
            </Show>
            <Show when={chain.length}>
              <h3>On the board</h3>
              <div class="box gears">
                <For each={chain.filter((block) => !silent(block))}>
                  {(block) => (
                    <Row
                      picture={<Look block={block} />}
                      title={called(block)}
                      lines={[slot.pedal ? "Its knobs" : "On and off"]}
                      end={slot.pedal && <Icon name="next" />}
                      open={() => (slot.pedal ? setInside(block) : properties.choose(first({ block }, slot)))}
                    >
                      <Show when={!slot.pedal && turnable(block).length}>
                        <button type="button" class="pill" onClick={() => setInside(block)}>
                          Knobs
                        </button>
                      </Show>
                    </Row>
                  )}
                </For>
              </div>
            </Show>
            <Show when={!slot.pedal}>
              <Show when={severalScenes()}>
                <h3>Scenes</h3>
                <div class="box gears">
                  <For each={scenes()}>
                    {(title, number) => (
                      <Row
                        picture={<Icon name="scene" />}
                        title={title}
                        lines={["A second press goes back"]}
                        open={() => properties.choose(aim(Target_Action.CHOOSE_SCENE, { number: number() }))}
                      />
                    )}
                  </For>
                  <Do action={Target_Action.PREVIOUS_SCENE} />
                  <Do action={Target_Action.NEXT_SCENE} />
                </div>
              </Show>
              <Show when={hasLooper() || chain.some((block) => block.kind === looper)}>
                <h3>Looper</h3>
                <div class="box gears">
                  <For each={hasLooper() ? [Target_Action.LOOP, ...loops, ...more] : loops}>
                    {(action) => <Do action={action} />}
                  </For>
                </div>
              </Show>
              <h3>Everything else</h3>
              <div class="box gears">
                <For each={common}>{(action) => <Do action={action} />}</For>
              </div>
            </Show>
          </>
        }
      >
        {(block) => (
          <>
            <button type="button" class="pill home" onClick={() => setInside()}>
              <Icon name="back" />
              The whole board
            </button>
            <div class="box">
              <For each={turnable(block())}>
                {({ range, knob }) => (
                  <Row
                    title={range.title}
                    end={<span class="dim end">{spell(range, value(block(), knob))}</span>}
                    open={() => properties.choose(first({ block: block(), knob }, slot))}
                  />
                )}
              </For>
            </div>
          </>
        )}
      </Show>
    </PedalSheet>
  );
}

/** Which switch or expression pedal gets a block or a knob. */
function Putting(properties: { block: Block; knob?: number }) {
  const { knob } = properties;
  const block = () => properties.block;
  const title = () =>
    brief(aim(knob === undefined ? Target_Action.BLOCK : Target_Action.KNOB, { block: block().id, knob }), true);
  const put = (slot: Slot, more: boolean) => {
    const { what } = doing(slot);
    const one = first({ block: block(), knob }, slot);
    const volume = !more && what?.targets.some(({ action }) => action === Target_Action.VOLUME);
    setPutting();
    const moved = reseat(slot, () =>
      have(slot, more && what ? { ...what, targets: [...what.targets, one] } : deed([one])),
    );
    if (knob !== undefined) setBinding(slot);
    else
      moved.unshift(
        `${title()} is on ${slotName(slot).toLowerCase()}${stage()?.mode === Mode.STOMP ? "" : " in Stomps"}.`,
      );
    if (volume) moved.push(`${slotName(slot)} is not the volume any more.`);
    announce(moved);
  };
  const has = (slot: Slot) =>
    !!doing(slot).what?.targets.some(
      (one) =>
        one.block === block().id &&
        one.action === (knob === undefined ? Target_Action.BLOCK : Target_Action.KNOB) &&
        (knob === undefined || one.knob === knob),
    );
  const choose = (slot: Slot) => {
    const { what, where } = doing(slot);
    if (has(slot)) {
      setPutting();
      return setBinding(slot);
    }
    // the volume and the blocks on the switches are nothing that the player chose, a wah was put on the board
    const mine = where !== "usual" || what?.targets.some(({ action }) => action === Target_Action.KNOB);
    if (!what || !mine) return put(slot, false);
    if (what.targets.length >= mostTargets) return say(`${slotName(slot)} does as much as it can.`);
    ask(`${slotName(slot)} does something already`, [
      { label: "Add to it", icon: "plus", run: () => put(slot, true) },
      { label: `Instead of ${inShort(slot, what)}`, icon: "swap", run: () => put(slot, false) },
    ]);
  };
  /** Says before what would have no switch any more. */
  const after = (slot: Slot) => {
    if (has(slot) || doing(slot).where !== "usual") return false;
    const without = bereft(slot, deed([first({ block: block(), knob }, slot)]));
    return without && `${without} then has no switch`;
  };
  return (
    <PedalSheet
      title={knob === undefined ? `A switch for ${title()}` : `${title()} by foot`}
      close={() => setPutting()}
      side
      full
    >
      <Show when={knob !== undefined}>
        <h3>Expression pedals</h3>
        <Slots of={pedals()} open={choose} has={has} />
        <h3>Switches, between two values</h3>
      </Show>
      <Slots of={switches()} open={choose} has={has} after={after} />
    </PedalSheet>
  );
}

/** What lies over the pages about the switches. */
export function Bindings() {
  createEffect(() => {
    const one = putting()?.block;
    if (one && !chain.includes(one)) setPutting();
  });
  return (
    <>
      <Show when={listing()}>
        <Listing />
      </Show>
      <Show when={putting()} keyed>
        {({ block, knob }) => <Putting block={block} knob={knob} />}
      </Show>
      <Show when={binding()} keyed>
        {(slot) => <Binding slot={slot} />}
      </Show>
    </>
  );
}
