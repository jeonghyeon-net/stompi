import { Code, ConnectError, createClient } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { createSignal, For, Show } from "solid-js";
import { render } from "solid-js/web";
import { type DebugResponse, Pedal, type State } from "./gen/pedal_pb";
import { Sound } from "./gen/sound_pb";
import { Update } from "./gen/update_pb";
import { Wifi } from "./gen/wifi_pb";

const transport = createConnectTransport({
  baseUrl: location.origin,
  useBinaryFormat: true,
});
const pedal = createClient(Pedal, transport);
const sound = createClient(Sound, transport);
const wifi = createClient(Wifi, transport);
const update = createClient(Update, transport);
const piece = 64 * 1024;
const app = (window as { pick?: { postMessage(m: string): void } }).pick;

function App() {
  const [state, setState] = createSignal<State>();
  const [unknown, setUnknown] = createSignal(false);
  const [busy, setBusy] = createSignal("");
  const [error, setError] = createSignal("");
  const [debug, setDebug] = createSignal<DebugResponse>();
  const [networks, setNetworks] = createSignal<string[]>([]);
  const scan = () =>
    wifi.scan({}).then(
      (r) => setNetworks(r.names),
      () => {},
    );

  const watch = async () => {
    for (;;) {
      try {
        for await (const next of pedal.watch({})) setState(next);
      } catch (e) {
        setUnknown(ConnectError.from(e).code === Code.Unauthenticated);
      }
      setState();
      await new Promise((r) => setTimeout(r, 1000));
    }
  };
  watch();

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

  (window as { picked?: () => void }).picked = async () =>
    upload(await (await fetch("/file")).blob());

  return (
    <Show
      when={state()}
      fallback={
        <p>
          {unknown()
            ? "Hold the button on the pedal until its light blinks."
            : "Looking for the pedal…"}
        </p>
      }
    >
      {(s) => (
        <>
          <button
            class="bypass"
            classList={{ on: !s().sound?.bypass }}
            onClick={() =>
              run("", () => sound.setBypass({ bypass: !s().sound?.bypass }))
            }
          >
            {s().sound?.bypass ? "Bypass" : "On"}
          </button>
          <p class="error">{error()}</p>
          <p>{busy()}</p>
          <form onSubmit={join}>
            <h2>Wi-Fi {s().wifi?.name}</h2>
            <input
              name="name"
              list="networks"
              placeholder="Network"
              autocapitalize="off"
              required
              onFocus={scan}
            />
            <datalist id="networks">
              <For each={networks()}>{(n) => <option value={n} />}</For>
            </datalist>
            <input name="password" placeholder="Password" type="password" />
            <button disabled={!!busy()}>Join</button>
          </form>
          <section>
            <h2>Version {s().update?.version}</h2>
            <Show when={s().update?.ready}>
              <button
                onClick={() => run("Restarting…", () => pedal.restart({}))}
              >
                Restart to update
              </button>
            </Show>
            <button
              disabled={!!busy() || !s().wifi?.name}
              onClick={() => run("Downloading…", () => update.download({}))}
            >
              Update over Wi-Fi
            </button>
            {app ? (
              <button disabled={!!busy()} onClick={() => app.postMessage("")}>
                Send a file
              </button>
            ) : (
              <input
                type="file"
                disabled={!!busy()}
                onChange={(e) => upload(e.currentTarget.files?.[0])}
              />
            )}
          </section>
          <section>
            <button
              onClick={() =>
                run("", async () => setDebug(await pedal.debug({})))
              }
            >
              Debug
            </button>
            <Show when={debug()}>
              {(d) => (
                <pre>
                  {d().temperature.toFixed(1)} °C, {String(d().dropouts)}{" "}
                  dropouts{"\n"}
                  {d().log}
                </pre>
              )}
            </Show>
          </section>
        </>
      )}
    </Show>
  );
}

render(() => <App />, document.body);
