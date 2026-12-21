import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createSignal, For, Show } from "solid-js";
import { render } from "solid-js/web";
import { Debug, type DebugReport } from "./gen/debug_pb";
import { Sound } from "./gen/sound_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";

const transport = createConnectTransport({
  baseUrl: location.origin,
  useBinaryFormat: true,
});
const sound = createClient(Sound, transport);
const wifi = createClient(Wifi, transport);
const update = createClient(Update, transport);
const debug = createClient(Debug, transport);
const piece = 64 * 1024;
const app = (window as { pick?: { postMessage(m: string): void } }).pick;

const [unknown, setUnknown] = createSignal(false);

/** The state of a service, while the pedal is there. */
function watch<T>(open: () => AsyncIterable<T>) {
  const [state, setState] = createSignal<T>();
  (async () => {
    for (;;) {
      try {
        for await (const next of open()) setState(() => next);
      } catch (e) {
        setUnknown(ConnectError.from(e).code === Code.Unauthenticated);
      }
      setState(undefined);
      await new Promise((r) => setTimeout(r, 1000));
    }
  })();
  return state;
}

function App() {
  const soundState = watch(() => sound.watch({}));
  const wifiState = watch(() => wifi.watch({}));
  const updateState = watch(() => update.watch({}));
  const [busy, setBusy] = createSignal("");
  const [error, setError] = createSignal("");
  const [report, setReport] = createSignal<DebugReport>();
  const [networks, setNetworks] = createSignal<string[]>([]);
  const scan = () =>
    wifi.scan({}).then(
      (r) => setNetworks(r.names),
      () => {},
    );

  const run = async (what: string, call: () => Promise<unknown>) => {
    setError("");
    setBusy(what);
    try {
      await call();
    } catch (e) {
      setError(ConnectError.from(e).rawMessage);
    }
    setBusy("");
  };

  const join = (e: SubmitEvent & { currentTarget: HTMLFormElement }) => {
    e.preventDefault();
    const form = new FormData(e.currentTarget);
    run("Joining…", () =>
      wifi.join({
        name: String(form.get("name")),
        password: String(form.get("password")),
      }),
    );
  };

  const upload = (file: Blob | undefined) =>
    file &&
    run("Sending…", async () => {
      const data = new Uint8Array(await file.arrayBuffer());
      for (let offset = 0; offset < data.length; offset += piece) {
        setBusy(`Sending… ${Math.floor((100 * offset) / data.length)} %`);
        const last = offset + piece >= data.length;
        await update.upload({
          offset,
          data: data.subarray(offset, offset + piece),
          last,
        });
      }
    });

  (window as { picked?: () => void }).picked = async () => upload(await (await fetch("/file")).blob());

  return (
    <Show
      when={soundState() && wifiState() && updateState()}
      fallback={<p>{unknown() ? "Hold the button on the pedal until its light blinks." : "Looking for the pedal…"}</p>}
    >
      <button
        type="button"
        class="bypass"
        classList={{ on: !soundState()?.bypass }}
        onClick={() => run("", () => sound.setBypass({ bypass: !soundState()?.bypass }))}
      >
        {soundState()?.bypass ? "Bypass" : "On"}
      </button>
      <p class="error">{error()}</p>
      <p>{busy()}</p>
      <form onSubmit={join}>
        <h2>Wi-Fi {wifiState()?.name}</h2>
        <input name="name" list="networks" placeholder="Network" autocapitalize="off" required onFocus={scan} />
        <datalist id="networks">
          <For each={networks()}>{(n) => <option value={n} />}</For>
        </datalist>
        <input name="password" placeholder="Password" type="password" />
        <button type="submit" disabled={!!busy()}>
          Join
        </button>
      </form>
      <section>
        <h2>Version {updateState()?.version}</h2>
        <Show when={updateState()?.ready}>
          <button type="button" onClick={() => run("Restarting…", () => update.restart({}))}>
            Restart to update
          </button>
        </Show>
        <button
          type="button"
          disabled={!!busy() || !wifiState()?.name}
          onClick={() => run("Downloading…", () => update.download({}))}
        >
          Update over Wi-Fi
        </button>
        {app ? (
          <button type="button" disabled={!!busy()} onClick={() => app.postMessage("")}>
            Send a file
          </button>
        ) : (
          <input type="file" disabled={!!busy()} onChange={(e) => upload(e.currentTarget.files?.[0])} />
        )}
      </section>
      <section>
        <button type="button" onClick={() => run("", async () => setReport(await debug.get({})))}>
          Debug
        </button>
        <Show when={report()}>
          {(d) => (
            <pre>
              {d().temperature.toFixed(1)} °C, {String(d().dropouts)} dropouts{"\n"}
              {d().log}
            </pre>
          )}
        </Show>
      </section>
    </Show>
  );
}

render(() => <App />, document.body);
