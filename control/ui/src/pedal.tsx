import { createSignal, For, type JSX, onCleanup, Show } from "solid-js";
import { Bar } from "./controls";
import type { DebugReport } from "./gen/debug_pb";
import { ask, Icon, Link, Sheet, Switch, setTuning } from "./parts";
import {
  act,
  debug,
  rigState,
  say,
  sound,
  soundState,
  throttle,
  unknown,
  update,
  updateState,
  wifi,
  wifiState,
} from "./state";
import "./pedal.css";

const decibels = (title: string) => ({
  title,
  unit: "dB",
  min: -24,
  max: 24,
  defaultValue: 0,
  log: false,
  choices: [],
});
const half = (value: number) => Math.round(value * 10) / 10;

/** The levels of the pedal, the same for all presets. */
export function Levels() {
  soundState.hold();
  const [turned, setTurned] = createSignal<{ input: number; output: number; mono: boolean }>();
  const now = () => {
    const settings = turned() ?? soundState()?.settings;
    return { input: settings?.input ?? 0, output: settings?.output ?? 0, mono: settings?.mono ?? false };
  };
  const send = throttle(() => sound.set(now()));
  const set = (next: Partial<ReturnType<typeof now>>) => {
    setTurned({ ...now(), ...next });
    send(0);
  };
  return (
    <>
      <div class="controls">
        <Bar
          hold={{ range: decibels("Input"), value: () => now().input, set: (input) => set({ input: half(input) }) }}
        />
        <Bar
          hold={{
            range: decibels("Output"),
            value: () => now().output,
            set: (output) => set({ output: half(output) }),
          }}
        />
      </div>
      <div class="box">
        <div class="item">
          <Icon name="mono" />
          <span>
            Mono output
            <small>For one amp or one cable</small>
          </span>
          <Switch on={now().mono} title="Mono output" set={(mono) => set({ mono })} />
        </div>
        <div class="item">
          <Icon name="power" />
          <span>
            Bypass all
            <small>Only the clean sound passes</small>
          </span>
          <Switch
            on={soundState()?.bypass ?? false}
            title="Bypass all"
            set={(bypass) => act(() => sound.setBypass({ bypass }))}
          />
        </div>
      </div>
    </>
  );
}

const [sheet, setSheet] = createSignal<"wifi" | "update" | "health">();
const [report, setReport] = createSignal<DebugReport>();

export function Pedal() {
  soundState.hold();
  wifiState.hold();
  updateState.hold();
  const read = () => rigState() && debug.get({}).then(setReport, () => setReport());
  read();
  const timer = setInterval(read, 10_000);
  onCleanup(() => clearInterval(timer));

  const Entry = (properties: { icon: string; title: string; value?: JSX.Element; open: () => void }) => (
    <button type="button" class="item" onClick={properties.open}>
      <Icon name={properties.icon} />
      <span>{properties.title}</span>
      <span class="dim end">{properties.value}</span>
      <Icon name="next" />
    </button>
  );
  return (
    <section class="page">
      <header>
        <h1>Pedal</h1>
        <button type="button" class="tool" aria-label="Tuner" onClick={() => setTuning(true)}>
          <Icon name="tuner" />
        </button>
      </header>
      <main>
        <Device />
        <div class="state">
          <h2>{rigState() ? "StomPi" : unknown() ? "Not paired yet" : "Looking for the pedal…"}</h2>
          <Show
            when={rigState()}
            fallback={
              <p class="dim">
                {unknown()
                  ? "Hold the button on the pedal for a second to let this phone in."
                  : "Turn it on and keep the phone near it. The first time, hold its button for a second."}
              </p>
            }
          >
            <p>
              <i class="dot ok" /> Connected
              <span class="dim"> · {updateState()?.version || "…"}</span>
            </p>
          </Show>
        </div>
        <Show when={rigState()}>
          <button type="button" class="facts vitals" aria-label="Health" onClick={() => setSheet("health")}>
            <Vital title="Load" value={share(report()?.load)} />
            <Vital title="Peak" value={share(report()?.mostLoad)} bad={(report()?.mostLoad ?? 0) > 0.8} />
            <Vital
              title="Temperature"
              value={report()?.temperature.toFixed(0).concat(" °C")}
              bad={(report()?.temperature ?? 0) > 70}
            />
            <Vital title="Dropouts" value={report()?.dropouts.toString()} bad={(report()?.dropouts ?? 0n) > 0n} />
          </button>
          <Levels />
          <div class="box">
            <Entry icon="tuner" title="Tuner" open={() => setTuning(true)} />
            <Entry icon="wifi" title="Wi-Fi" value={wifiState()?.name || "Off"} open={() => setSheet("wifi")} />
            <Entry
              icon="update"
              title="Updates"
              value={updateState()?.ready ? <span class="new">Ready</span> : ""}
              open={() => setSheet("update")}
            />
            <Entry icon="chart" title="Health and log" open={() => setSheet("health")} />
            <Entry icon="wave" title="Measure the latency" open={measure} />
            <Entry icon="power" title="Restart" open={restart} />
          </div>
        </Show>
        <p class="dim center credit">
          StomPi Control · <Link to="https://github.com/jeonghyeon-net/stompi">Open source on GitHub</Link>
        </p>
      </main>
      <Show when={sheet() === "wifi"}>
        <Network />
      </Show>
      <Show when={sheet() === "update"}>
        <Updates />
      </Show>
      <Show when={sheet() === "health"}>
        <Health read={read} />
      </Show>
    </section>
  );
}

const share = (of?: number) => (of === undefined ? undefined : `${Math.round(of * 100)} %`);
const Vital = (properties: { title: string; value?: string; bad?: boolean }) => (
  <span>
    <b classList={{ danger: properties.bad }}>{properties.value ?? "–"}</b>
    <small>{properties.title}</small>
  </span>
);

const Device = () => (
  <div class="device" classList={{ away: !rigState() }}>
    <img src="parts/stompi.webp" alt="" draggable={false} />
  </div>
);

function Network() {
  const [busy, setBusy] = createSignal("");
  const [networks, setNetworks] = createSignal<string[]>([]);
  const [network, setNetwork] = createSignal("");
  const [password, setPassword] = createSignal("");
  const scan = async () => {
    setBusy("scan");
    await act(async () => setNetworks([...new Set((await wifi.scan({})).names)]));
    setBusy("");
  };
  scan();
  const join = async (event: SubmitEvent) => {
    event.preventDefault();
    setBusy("join");
    if (await act(() => wifi.join({ name: network(), password: password() }))) {
      say(`The pedal is in “${network()}”.`);
      setNetwork("");
      setPassword("");
    }
    setBusy("");
  };
  return (
    <Sheet title="Wi-Fi" close={() => setSheet()}>
      <p class="dim">The pedal gets tones and updates from the internet by itself.</p>
      <div class="box">
        <For each={[...new Set([wifiState()?.name ?? "", ...networks()])].filter(Boolean)}>
          {(name) => (
            <Show
              when={network() === name}
              fallback={
                <button type="button" class="item" onClick={() => setNetwork(name)}>
                  <Icon name="wifi" />
                  <span>{name}</span>
                  <Show when={wifiState()?.name === name} fallback={<Icon name="next" />}>
                    <span class="joined">Connected</span>
                  </Show>
                </button>
              }
            >
              <form class="ask join" onSubmit={join}>
                <h3>{name}</h3>
                <input
                  type="password"
                  placeholder="Password"
                  aria-label={`Password of ${name}`}
                  enterkeyhint="go"
                  ref={(input) => setTimeout(() => input.focus())}
                  onInput={(event) => setPassword(event.currentTarget.value)}
                />
                <button type="submit" class="wide strong" disabled={!!busy()}>
                  {busy() === "join" ? "Joining…" : "Join"}
                </button>
              </form>
            </Show>
          )}
        </For>
      </div>
      <button type="button" class="wide" disabled={!!busy()} onClick={scan}>
        {busy() === "scan" ? "Looking for networks…" : "Look again"}
      </button>
    </Sheet>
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
    "First connect the pedal's output to its input with a cable. The guitar is silent for two seconds.",
  );

function Updates() {
  const [busy, setBusy] = createSignal(false);
  const look = async () => {
    setBusy(true);
    const done = await act(() => update.download({ url: "" }));
    // the news that it is ready may come just after the answer
    setTimeout(() => {
      setBusy(false);
      if (done && !updateState()?.ready) say("The pedal has the newest version.");
    }, 500);
  };
  return (
    <Sheet title="Updates" close={() => setSheet()}>
      <div class="box">
        <div class="item">
          <span>Version</span>
          <span class="dim">{updateState()?.version || "–"}</span>
        </div>
      </div>
      <Show
        when={updateState()?.ready}
        fallback={
          <>
            <p class="dim">
              {wifiState()?.name
                ? "The pedal looks for a new version every day. You can also look now."
                : "The pedal needs Wi-Fi to look for a new version."}
            </p>
            <button type="button" class="wide strong" disabled={busy() || !wifiState()?.name} onClick={look}>
              {busy() ? "Looking…" : "Look for an update"}
            </button>
          </>
        }
      >
        <p class="dim">A new version is on the pedal. It starts with the next restart.</p>
        <button type="button" class="wide strong" onClick={restart}>
          Restart to update
        </button>
      </Show>
    </Sheet>
  );
}

function Health(properties: { read: () => void }) {
  return (
    <Sheet title="Health and log" close={() => setSheet()} full>
      <Show when={report()} fallback={<div class="spinner" />}>
        {(report) => (
          <>
            <div class="box">
              <For
                each={[
                  ["Temperature", `${report().temperature.toFixed(1)} °C`, report().temperature > 70],
                  ["Load", `${Math.round(report().load * 100)} %`, false],
                  ["Load at most", `${Math.round(report().mostLoad * 100)} %`, report().mostLoad > 0.8],
                  ["Dropouts since the start", String(report().dropouts), report().dropouts > 0n],
                  ["Loudest input", `${report().input.toFixed(0)} dBFS`, report().input > -1],
                  ["Faults since the start", String(report().faults), report().faults > 0n],
                ]}
              >
                {([title, value, bad]) => (
                  <div class="item">
                    <span>{title}</span>
                    <span class="dim" classList={{ danger: !!bad }}>
                      {value}
                    </span>
                  </div>
                )}
              </For>
            </div>
            <pre class="log">{report().log}</pre>
            <div class="pair">
              <button type="button" class="wide" onClick={properties.read}>
                Read again
              </button>
              <button
                type="button"
                class="wide"
                onClick={() =>
                  act(() => navigator.clipboard.writeText(report().log)).then((done) => done && say("Copied."))
                }
              >
                Copy the log
              </button>
            </div>
          </>
        )}
      </Show>
    </Sheet>
  );
}
