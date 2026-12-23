import { createEffect, createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { Bar } from "./controls";
import { afoot, known, setWiring, stage } from "./feet";
import type { DebugReport } from "./gen/debug_pb";
import { Icon } from "./icons";
import { joining, setJoining } from "./layers";
import { Away, ask, Link, Missing, PedalSheet, Row, Switch } from "./parts";
import { power } from "./power";
import { Problem } from "./problems";
import { Name, others, Strayed } from "./several";
import {
  act,
  ahead,
  debug,
  identityState,
  reason,
  rigState,
  say,
  sound,
  soundState,
  time,
  update,
  updateState,
  wifi,
  wifiState,
} from "./state";
import { quiet, softly, turnUp, volume } from "./volume";
import "./pedal.css";

const decibels = { unit: "dB", min: -24, max: 24, defaultValue: 0, log: false, choices: [] };
export const levels = { input: { ...decibels, title: "Input" }, output: { ...decibels, title: "Output" } };

/** The levels of the pedal, the same for all presets. */
export function Levels() {
  soundState.hold();
  const settings = ahead(
    () => {
      const known = soundState()?.settings;
      return { input: known?.input ?? 0, output: known?.output ?? 0, mono: known?.mono ?? false };
    },
    (next) => sound.set(next),
  );
  return (
    <>
      <Turned />
      <div class="controls">
        <For each={["input", "output"] as const}>
          {(name) => (
            <Bar
              hold={{
                range: levels[name],
                value: () => settings.now()[name],
                set: (to) => settings.set({ [name]: Math.round(to * 10) / 10 }),
              }}
            />
          )}
        </For>
      </div>
      <div class="box">
        <Row picture={<Icon name="mono" />} title="Mono output" lines={["For one amp or one cable"]}>
          <Switch on={settings.now().mono} title="Mono output" set={(mono) => settings.set({ mono })} />
        </Row>
        <Row picture={<Icon name="bypass" />} title="Bypass all" lines={["Only the clean sound passes"]}>
          <Switch
            on={soundState()?.bypass ?? false}
            title="Bypass all"
            set={(bypass) => act(() => sound.setBypass({ bypass }))}
          />
        </Row>
      </div>
    </>
  );
}

/** Says that nothing of the board is heard, and ends that. */
export const Bypassed = () => (
  <button type="button" class="pill bypassed" onClick={() => act(() => sound.setBypass({ bypass: false }))}>
    <Icon name="bypass" />
    <span>
      Bypassed. <span>Tap to end it</span>
    </span>
  </button>
);

const [sheet, setSheet] = createSignal<"update" | "log">();
const [report, setReport] = createSignal<DebugReport>();

export function Pedal() {
  soundState.hold();
  wifiState.hold();
  updateState.hold();
  identityState.hold();
  const read = () => rigState() && debug.get({}).then(setReport, () => setReport());
  read();
  const timer = setInterval(read, 10_000);
  onCleanup(() => clearInterval(timer));

  const Entry = (properties: { icon: string; title: string; value?: JSX.Element; open: () => void }) => (
    <Row
      picture={<Icon name={properties.icon} />}
      title={properties.title}
      end={
        <>
          <span class="dim end short">{properties.value}</span>
          <Icon name="next" />
        </>
      }
      open={properties.open}
    />
  );
  return (
    <section class="page pedal" classList={{ alone: !rigState() }}>
      <header>
        <h1>Pedal</h1>
      </header>
      <main>
        <Device />
        <Show when={rigState()} fallback={<Away plain />}>
          <div class="state">
            <Name />
            <p>
              <i class="dot ok" /> Connected
            </p>
            <Strayed />
          </div>
        </Show>
        <Show when={rigState()}>
          <dl class="numbers vitals">
            <Vital
              title="Power"
              good={power() > 0.85 ? "Fine up to 85%" : "Fine while at most 80% is used"}
              value={`${percent(power())} reserved`}
              more={report() && `At most ${percent(report()?.mostLoad ?? 0)} used so far`}
              bad={power() > 0.85 || (report()?.mostLoad ?? 0) > 0.8}
            />
            <Vital
              title="Temperature"
              good="Fine up to 70 °C"
              value={report()?.temperature.toFixed(0).concat(" °C")}
              bad={(report()?.temperature ?? 0) > 70}
            />
            <Vital
              title="Loudest input"
              good="Distorts at 0 dB"
              value={report() && `${Math.round(report()?.input ?? 0)} dB`.replace("-", "−")}
              bad={(report()?.input ?? -99) > -1}
            />
            <Vital
              title="Gaps in the sound"
              good="Since it was started"
              value={report()?.dropouts.toString()}
              bad={(report()?.dropouts ?? 0n) > 0n}
            />
            <Vital
              title="Errors in an effect"
              good="The log tells more"
              value={report()?.faults.toString()}
              bad={(report()?.faults ?? 0n) > 0n}
            />
          </dl>
          <Turned silent />
          <div class="box">
            <Show when={stage()}>
              <Entry
                icon="controller"
                title="Controllers"
                value={
                  known()
                    .map(({ name }) => name)
                    .join(", ") || "Foot switches"
                }
                open={() => setWiring(true)}
              />
            </Show>
            <Entry icon="pedal" title="Other StomPi pedals" open={others} />
            <Entry
              icon="wifi"
              title="Wi-Fi"
              value={wifiState() && (wifiState()?.name || "Off")}
              open={() => setJoining({})}
            />
            <Show when={!updateState()?.ready}>
              <Entry icon="update" title="Updates" value={updateState()?.version} open={() => setSheet("update")} />
            </Show>
            <Entry icon="timer" title="Measure the latency" open={measure} />
            <Entry icon="log" title="Log" open={() => setSheet("log")} />
            <Entry
              icon="restart"
              title={updateState()?.ready ? "Restart to update" : "Restart"}
              value={updateState()?.ready && <span class="new">New version</span>}
              open={restart}
            />
          </div>
        </Show>
        <p class="dim center credit">
          StomPi Control · <Link to="https://github.com/jeonghyeon-net/stompi">Open source on GitHub</Link>
        </p>
      </main>
      <Show when={sheet() === "update"}>
        <Updates />
      </Show>
      <Show when={sheet() === "log"}>
        <Log report={report()} read={read} />
      </Show>
    </section>
  );
}

/**
 * What a foot did to the volume, and the way back. It has its place for as long as there is a controller, so that
 * nothing moves when a foot does. Where a line over the page says already that all is silent, that has the button.
 */
const Turned = (properties: { silent?: boolean }) => (
  <Show when={afoot() || softly()}>
    <div class="box turned">
      <Row picture={<Icon name="sound" />} title="Volume by foot" lines={[<span>{percent(volume())}</span>]}>
        <button type="button" class="pill" inert={!softly() || (properties.silent && quiet())} onClick={turnUp}>
          Full volume
        </button>
      </Row>
    </div>
  </Show>
);

const percent = (share: number) => `${Math.round(100 * share)}%`;

const Vital = (properties: { title: string; good: string; value?: string; more?: string; bad?: boolean }) => (
  <div>
    <Show when={properties.bad}>
      <dd class="good">{properties.good}</dd>
    </Show>
    <Show when={properties.more}>
      <dd class="good">{properties.more}</dd>
    </Show>
    <dd classList={{ danger: properties.bad }}>{properties.value || "–"}</dd>
    <dt>{properties.title}</dt>
  </div>
);

const Device = () => (
  <div class="device" classList={{ away: !rigState() }}>
    <img src="parts/stompi.webp" alt="" draggable={false} />
  </div>
);

/** The networks around the pedal. Where something waits for one, it goes on as soon as the pedal is in it. */
export const Network = () => (
  <Show when={joining()} keyed>
    {({ done }) => <Networks done={done} />}
  </Show>
);

function Networks(properties: { done?: (joined: boolean) => void }) {
  wifiState.hold();
  createEffect(() => properties.done && wifiState()?.name && setJoining());
  onCleanup(() => properties.done?.(!!wifiState()?.name));
  const [busy, setBusy] = createSignal("");
  const [networks, setNetworks] = createSignal<string[]>([]);
  const [network, setNetwork] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [refused, setRefused] = createSignal("");
  const [hidden, setHidden] = createSignal(false);
  const scan = async () => {
    setBusy("scan");
    await act(
      async () => setNetworks([...new Set((await wifi.scan({})).names)]),
      "The pedal could not look for networks. Try again.",
    );
    setBusy("");
  };
  scan();
  const join = async (event: SubmitEvent) => {
    event.preventDefault();
    setBusy("join");
    setRefused("");
    try {
      await wifi.join({ name: network(), password: password() });
      say(`The pedal is in “${network()}”.`);
      setNetwork("");
      setPassword("");
      setHidden(false);
    } catch (error) {
      setRefused(reason(error));
    }
    setBusy("");
  };
  const choose = (name: string, unseen = false) => {
    setRefused("");
    setPassword("");
    setNetwork(name);
    setHidden(unseen);
  };
  const forget = () => {
    choose("");
    act(() => wifi.forget({}));
  };
  /** Asks for the password, and without a name for that too. */
  const Ask = (asked: { name?: string }) => (
    <form class="ask join" onSubmit={join}>
      <Show
        when={asked.name}
        fallback={
          <input
            placeholder="Name of the network"
            aria-label="Name of the network"
            autocapitalize="off"
            value={network()}
            ref={(input) => setTimeout(() => input.focus())}
            onInput={(event) => setNetwork(event.currentTarget.value)}
          />
        }
      >
        <h3>{asked.name}</h3>
      </Show>
      <input
        type="password"
        placeholder="Password"
        aria-label={`Password of ${asked.name ?? "the network"}`}
        enterkeyhint="go"
        value={password()}
        ref={(input) => asked.name && setTimeout(() => input.focus())}
        onInput={(event) => setPassword(event.currentTarget.value)}
      />
      <Show when={refused()}>
        <p class="danger" role="alert">
          {refused()}
        </p>
      </Show>
      <button type="submit" class="wide strong" disabled={!!busy() || !network()}>
        {busy() === "join" ? "Joining…" : "Join"}
      </button>
      <Show when={asked.name && asked.name === wifiState()?.known}>
        <button type="button" class="wide danger" disabled={!!busy()} onClick={forget}>
          Forget this network
        </button>
      </Show>
    </form>
  );
  const known = () => [...new Set([wifiState()?.name ?? "", wifiState()?.known ?? "", ...networks()])].filter(Boolean);
  return (
    <PedalSheet title={properties.done ? "The pedal needs Wi-Fi" : "Wi-Fi"} close={() => setJoining()} side>
      <p class="dim">
        {properties.done
          ? "It gets the tone from the internet by itself, as soon as it is in a network."
          : "The pedal gets tones and updates from the internet by itself."}
      </p>
      <Show when={!busy() && !known().length}>
        <Missing icon="wifi" title="No networks found" text="Move the pedal closer to the router." />
      </Show>
      <div class="box">
        <For each={known()}>
          {(name) => (
            <Show
              when={!hidden() && network() === name}
              fallback={
                <Row
                  picture={<Icon name="wifi" />}
                  title={name}
                  lines={[wifiState()?.name === name && <span class="joined">Connected</span>]}
                  end={<Icon name="next" />}
                  open={() => {
                    choose(name);
                  }}
                />
              }
            >
              <Ask name={name} />
            </Show>
          )}
        </For>
        <Show
          when={hidden()}
          fallback={
            <Row
              picture={<Icon name="plus" />}
              title="Another network"
              lines={["One that hides its name"]}
              open={() => choose("", true)}
            />
          }
        >
          <Ask />
        </Show>
      </div>
      <button type="button" class="wide" disabled={!!busy()} onClick={scan}>
        {busy() === "scan" ? "Looking for networks…" : "Look again"}
      </button>
    </PedalSheet>
  );
}

const restart = () =>
  ask(
    "Restart the pedal?",
    [{ label: "Restart", danger: true, run: () => act(() => update.restart({})) }],
    "The sound stops for a few seconds.",
  );

const measure = () =>
  ask(
    "Measure the latency",
    [
      {
        label: "Measure",
        run: () =>
          act(async () => {
            const { milliseconds } = await sound.measureLatency({});
            say(`${milliseconds.toFixed(2)} ms from the input to the output`);
          }),
      },
    ],
    "First connect the pedal’s output to its input with a cable. The guitar is silent for two seconds.",
  );

function Updates() {
  const [busy, setBusy] = createSignal(false);
  const look = async () => {
    setBusy(true);
    const done = await act(() =>
      update.download({ time: time() }).catch(() => {
        throw new Problem("The pedal could not look for a new version. Check its Wi-Fi and try again.");
      }),
    );
    // the news that it is ready may come just after the answer
    setTimeout(() => {
      setBusy(false);
      if (updateState()?.ready) setSheet();
      if (done) say(updateState()?.ready ? "A new version is there: restart the pedal." : "The pedal is up to date.");
    }, 500);
  };
  return (
    <PedalSheet title="Updates" close={() => setSheet()}>
      <p class="dim">
        {wifiState()?.name
          ? "The pedal looks for a new version every day. You can also look now."
          : "The pedal needs Wi-Fi to look for a new version."}
      </p>
      <button type="button" class="wide strong" disabled={busy() || !wifiState()?.name} onClick={look}>
        {busy() ? "Looking…" : "Look for an update"}
      </button>
    </PedalSheet>
  );
}

function Log(properties: { report?: DebugReport; read: () => void }) {
  const text = () => properties.report?.log ?? "";
  const copy = async () =>
    (await act(() => navigator.clipboard.writeText(text()), "This device cannot copy it.")) && say("Copied.");
  return (
    <PedalSheet title="Log" close={() => setSheet()} side full={text().split("\n").length > 20}>
      <Show when={properties.report} fallback={<p class="waiting">Reading the log…</p>}>
        <pre class="log">{text() || "Nothing happened yet."}</pre>
        <div class="pair">
          <button type="button" class="wide" onClick={properties.read}>
            Read again
          </button>
          <button type="button" class="wide" onClick={copy}>
            Copy
          </button>
        </div>
      </Show>
    </PedalSheet>
  );
}
