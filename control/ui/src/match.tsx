import { createSignal, For, Show } from "solid-js";
import { Sheet } from "./parts";
import { library, say } from "./state";
import { open, use } from "./store";
import { Row } from "./tone";
import { embed, embedding, type Similar, similar } from "./tone3000";

/** A sound file as TONE3000 wants it: mono, 48 kHz, 24 bits, up to a minute. */
async function recording(file: Blob) {
  const rate = 48000;
  const sound = await new OfflineAudioContext(1, 1, rate).decodeAudioData(await file.arrayBuffer());
  const count = Math.min(sound.length, 60 * rate);
  if (count < 2 * rate) throw new Error("The recording must be at least two seconds long.");
  const mono = new Float32Array(count);
  for (let c = 0; c < sound.numberOfChannels; c++) {
    const from = sound.getChannelData(c);
    for (let i = 0; i < count; i++) mono[i] += from[i] / sound.numberOfChannels;
  }
  const wav = new DataView(new ArrayBuffer(44 + 3 * count));
  const text = (at: number, s: string) => {
    for (let i = 0; i < s.length; i++) wav.setUint8(at + i, s.charCodeAt(i));
  };
  text(0, "RIFF");
  wav.setUint32(4, 36 + 3 * count, true);
  text(8, "WAVEfmt ");
  wav.setUint32(16, 16, true);
  wav.setUint16(20, 1, true);
  wav.setUint16(22, 1, true);
  wav.setUint32(24, rate, true);
  wav.setUint32(28, 3 * rate, true);
  wav.setUint16(32, 3, true);
  wav.setUint16(34, 24, true);
  text(36, "data");
  wav.setUint32(40, 3 * count, true);
  for (let i = 0; i < count; i++) {
    const v = Math.round(Math.max(-1, Math.min(1, mono[i])) * 0x7fffff);
    wav.setInt16(44 + 3 * i, v & 0xffff, true);
    wav.setInt8(46 + 3 * i, v >> 16);
  }
  return new Blob([wav], { type: "audio/wav" });
}

/** Finds the models that sound most like a recording of a guitar. */
export function Match(props: { close: () => void }) {
  const [sound, setSound] = createSignal<File>();
  const [di, setDi] = createSignal<File>();
  const [busy, setBusy] = createSignal(false);
  const [found, setFound] = createSignal<Similar[]>();
  const [own, setOwn] = createSignal<{ name: string; folder: string; alike: number }[]>([]);
  const look = async () => {
    const [file, clean] = [sound(), di()];
    if (!file) return;
    setBusy(true);
    try {
      const vector = await embed(await recording(file), clean && (await recording(clean)));
      setFound((await similar({ embedding: vector }, 25)).data);
      const saved = (library()?.files ?? []).filter((f) => f.source?.architecture === "2");
      const near = await Promise.all(
        saved.map(async (f) => {
          const other = (await embedding(f.source?.model ?? 0).catch(() => undefined))?.embedding ?? [];
          return { name: f.name, folder: f.folder, alike: other.reduce((sum, v, i) => sum + v * vector[i], 0) };
        }),
      );
      setOwn(
        near
          .filter((f) => f.alike > 0.5)
          .sort((a, b) => b.alike - a.alike)
          .slice(0, 5),
      );
    } catch (e) {
      say((e as Error).message);
    }
    setBusy(false);
  };
  const Pick = (p: { title: string; file?: File; set: (f?: File) => void }) => (
    <label class="item">
      <span>{p.title}</span>
      <span class="dim">{p.file?.name ?? "Choose"}</span>
      <input type="file" accept="audio/*" hidden onChange={(e) => p.set(e.currentTarget.files?.[0])} />
    </label>
  );
  return (
    <Sheet title="Match a recording" close={props.close} full>
      <p class="dim">
        Choose a recording of a guitar or bass alone, 2 to 60 seconds long. It goes to TONE3000, which keeps it and
        finds the A2 models that sound most like it.
      </p>
      <div class="box">
        <Pick title="Recording" file={sound()} set={setSound} />
        <Pick title="Its clean DI, if there is one" file={di()} set={setDi} />
      </div>
      <button type="button" class="wide accent" disabled={!sound() || busy()} onClick={look}>
        {busy() ? "Listening…" : "Find tones"}
      </button>
      <Show when={own().length}>
        <h3>On the pedal</h3>
        <div class="box">
          <For each={own()}>
            {(f) => (
              <button type="button" class="item" onClick={() => use(f)}>
                {f.name}
                <span class="dim">{Math.round(f.alike * 100)} %</span>
              </button>
            )}
          </For>
        </div>
      </Show>
      <Show when={found()}>
        <h3>On TONE3000</h3>
        <div class="list">
          <For each={found()} fallback={<p class="dim center">Nothing sounds like it.</p>}>
            {(s) => (
              <Row
                tone={s.tone}
                note={`${Math.round(s.similarity * 100)} % alike · ${s.model.name}`}
                open={() => {
                  props.close();
                  open(s.tone.id);
                }}
              />
            )}
          </For>
        </div>
      </Show>
      <Show when={busy()}>
        <div class="spinner" />
      </Show>
    </Sheet>
  );
}
