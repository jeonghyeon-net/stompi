import { createSignal, For, Show } from "solid-js";
import type { DebugReport } from "./gen/debug_pb";
import { ask, Dial, Icon, Switch } from "./parts";
import {
  act,
  debug,
  rigState,
  sound,
  soundState,
  throttle,
  unknown,
  update,
  updateState,
  wifi,
  wifiState,
} from "./state";

export const connection = () => (rigState() ? "Connected" : unknown() ? "Not paired" : "Looking for the pedal…");

const level = { unit: "dB", min: -24, max: 24, defaultValue: 0, log: false, choices: [] };

/** The levels of the pedal, the same for all presets. */
export function Levels() {
  soundState.hold();
  const [turned, setTurned] = createSignal<{ input: number; output: number; mono: boolean }>();
  const now = () => {
    const s = turned() ?? soundState()?.settings;
    return { input: s?.input ?? 0, output: s?.output ?? 0, mono: s?.mono ?? false };
  };
  const send = throttle(() => sound.set(now()));
  const set = (next: Partial<ReturnType<typeof now>>) => {
    setTurned({ ...now(), ...next });
    send(0);
  };
  const round = (dB: number) => Math.round(dB * 2) / 2;
  return (
    <Show when={soundState()}>
      <h3>Levels</h3>
      <Dial
        look="slider"
        range={{ ...level, title: "Input" }}
        value={now().input}
        set={(to) => set({ input: round(to) })}
      />
      <Dial
        look="slider"
        range={{ ...level, title: "Output" }}
        value={now().output}
        set={(to) => set({ output: round(to) })}
      />
      <div class="box">
        <div class="item">
          <span>
            Mono output
            <small class="dim">Turn it on with one amp or one cable.</small>
          </span>
          <Switch on={now().mono} title="Mono output" set={(mono) => set({ mono })} />
        </div>
      </div>
    </Show>
  );
}

export function Pedal() {
  soundState.hold();
  wifiState.hold();
  updateState.hold();
  const [busy, setBusy] = createSignal("");
  const [networks, setNetworks] = createSignal<string[]>();
  const [network, setNetwork] = createSignal("");
  const [password, setPassword] = createSignal("");
  const [report, setReport] = createSignal<DebugReport>();
  const run = async (what: string, call: () => Promise<unknown>) => {
    setBusy(what);
    await act(call);
    setBusy("");
  };
  const scan = () => run("scan", async () => setNetworks((await wifi.scan({})).names));
  const join = () =>
    run("join", async () => {
      await wifi.join({ name: network(), password: password() });
      setNetwork("");
      setPassword("");
    });
  const restart = () =>
    ask(
      "Restart the pedal?",
      [{ label: "Restart", danger: true, run: () => act(() => update.restart({})) }],
      "The sound stops for a few seconds.",
    );

  return (
    <>
      <header>
        <div class="name">Pedal</div>
      </header>
      <main>
        <h3>Connection</h3>
        <div class="box">
          <div class="item">
            <span>Bluetooth</span>
            <span class="dim">
              <i class="dot" classList={{ ok: !!rigState(), bad: unknown() }} /> {connection()}
            </span>
          </div>
          <Show when={!rigState()}>
            <p class="item dim">Keep the phone near the pedal. To pair, hold the pedal's button for a second.</p>
          </Show>
          <Show when={soundState()}>
            {(s) => (
              <div class="item">
                <span>Bypass all</span>
                <Switch on={s().bypass} title="Bypass all" set={(bypass) => act(() => sound.setBypass({ bypass }))} />
              </div>
            )}
          </Show>
        </div>

        <Levels />

        <h3>Wi-Fi</h3>
        <div class="box">
          <div class="item">
            <span>Network</span>
            <span class="dim">{wifiState()?.name || "None"}</span>
          </div>
          <For each={networks()}>
            {(name) => (
              <button type="button" class="item" onClick={() => setNetwork(name)}>
                {name}
                <Icon name="next" />
              </button>
            )}
          </For>
          <Show when={network()}>
            <form
              class="item"
              onSubmit={(e) => {
                e.preventDefault();
                join();
              }}
            >
              <input
                type="password"
                placeholder={`Password of ${network()}`}
                value={password()}
                onInput={(e) => setPassword(e.currentTarget.value)}
              />
              <button type="submit" class="pill" disabled={!!busy()}>
                {busy() === "join" ? "Joining…" : "Join"}
              </button>
            </form>
          </Show>
          <button type="button" class="item accent" disabled={!!busy() || !rigState()} onClick={scan}>
            {busy() === "scan" ? "Looking…" : "Look for networks"}
          </button>
        </div>

        <h3>Updates</h3>
        <div class="box">
          <div class="item">
            <span>Version</span>
            <span class="dim">{updateState()?.version || "—"}</span>
          </div>
          <Show when={updateState()?.ready}>
            <button type="button" class="item accent" onClick={() => act(() => update.restart({}))}>
              Restart to update
            </button>
          </Show>
          <button
            type="button"
            class="item accent"
            disabled={!!busy() || !wifiState()?.name}
            onClick={() => run("download", () => update.download({ url: "" }))}
          >
            {busy() === "download" ? "Checking…" : wifiState()?.name ? "Check GitHub" : "Check GitHub (needs Wi-Fi)"}
          </button>
          <button type="button" class="item danger" disabled={!rigState()} onClick={restart}>
            Restart the pedal
          </button>
        </div>

        <h3>Debug</h3>
        <div class="box">
          <button
            type="button"
            class="item accent"
            disabled={!rigState()}
            onClick={() => run("debug", async () => setReport(await debug.get({})))}
          >
            {report() ? "Read again" : "Read the pedal's log"}
          </button>
          <Show when={report()}>
            {(r) => (
              <>
                <div class="tiles">
                  <div classList={{ warm: r().temperature > 70 }}>
                    <b>{r().temperature.toFixed(1)} °C</b>
                    <small>temperature</small>
                  </div>
                  <div classList={{ warm: r().mostLoad > 0.8 }}>
                    <b>{Math.round(r().load * 100)} %</b>
                    <small>load, at most {Math.round(r().mostLoad * 100)} %</small>
                  </div>
                  <div classList={{ warm: r().dropouts > 0n }}>
                    <b>{String(r().dropouts)}</b>
                    <small>dropouts since start</small>
                  </div>
                  <div classList={{ warm: r().input > -1 }}>
                    <b>{r().input.toFixed(0)} dBFS</b>
                    <small>loudest input</small>
                  </div>
                  <div classList={{ warm: r().faults > 0n }}>
                    <b>{String(r().faults)}</b>
                    <small>faults since start</small>
                  </div>
                </div>
                <pre class="log">{r().log}</pre>
                <button type="button" class="item accent" onClick={() => navigator.clipboard.writeText(r().log)}>
                  Copy the log
                </button>
              </>
            )}
          </Show>
        </div>

        <h3>About</h3>
        <div class="box">
          <div class="item">
            <span>StomPi Control</span>
            <span class="dim">jeonghyeon-net/stompi</span>
          </div>
        </div>
      </main>
    </>
  );
}
