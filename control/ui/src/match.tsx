import { createSignal, For, Show } from "solid-js";
import { SignIn } from "./account";
import { chosen } from "./filters";
import type { File as Saved } from "./gen/rig_pb";
import { Icon } from "./icons";
import { Sheet } from "./layers";
import { pictured } from "./look";
import { Files } from "./pack";
import { lookUp, own as named, type Pack, player } from "./packs";
import { Chosen, Photo, Row } from "./parts";
import { Problem, reason } from "./problems";
import { filter } from "./search";
import { library, say } from "./state";
import { open, play, waiting } from "./store";
import { alike, Near, Use } from "./tone";
import { embed, embedding, type Similar, signedIn, similar } from "./tone3000";

/** A sound file as TONE3000 wants it: mono, 48 kHz, 24 bits, up to a minute. */
async function recording(file: Blob) {
  const rate = 48000;
  const sound = await new OfflineAudioContext(1, 1, rate).decodeAudioData(await file.arrayBuffer());
  const count = Math.min(sound.length, 60 * rate);
  if (count < 2 * rate) throw new Problem("The recording must be at least two seconds long.");
  const mono = new Float32Array(count);
  for (let channel = 0; channel < sound.numberOfChannels; channel++) {
    const from = sound.getChannelData(channel);
    for (let index = 0; index < count; index++) mono[index] += from[index] / sound.numberOfChannels;
  }
  const wav = new DataView(new ArrayBuffer(44 + 3 * count));
  const write = (at: number, words: string) => {
    for (let index = 0; index < words.length; index++) wav.setUint8(at + index, words.charCodeAt(index));
  };
  write(0, "RIFF");
  wav.setUint32(4, 36 + 3 * count, true);
  write(8, "WAVEfmt ");
  wav.setUint32(16, 16, true);
  wav.setUint16(20, 1, true);
  wav.setUint16(22, 1, true);
  wav.setUint32(24, rate, true);
  wav.setUint32(28, 3 * rate, true);
  wav.setUint16(32, 3, true);
  wav.setUint16(34, 24, true);
  write(36, "data");
  wav.setUint32(40, 3 * count, true);
  for (let index = 0; index < count; index++) {
    const value = Math.round(Math.max(-1, Math.min(1, mono[index])) * 0x7fffff);
    wav.setInt16(44 + 3 * index, value & 0xffff, true);
    wav.setInt8(46 + 3 * index, value >> 16);
  }
  return new Blob([wav], { type: "audio/wav" });
}

/** Finds the models that sound most like a recording. */
export function Match(properties: { close: () => void }) {
  const [sound, setSound] = createSignal<File>();
  const [direct, setDirect] = createSignal<File>();
  const [busy, setBusy] = createSignal(false);
  const [found, setFound] = createSignal<Similar[]>();
  const [own, setOwn] = createSignal<{ file: Saved; pack: Pack; share: number }[]>([]);
  const [opened, setOpened] = createSignal<Pack>();
  const look = async () => {
    const [file, clean] = [sound(), direct()];
    if (!file) return;
    setBusy(true);
    try {
      const vector = await embed(await recording(file), clean && (await recording(clean)));
      setFound((await similar({ embedding: vector }, 25, filter())).data);
      const { gears } = filter();
      const wanted = ({ source }: Saved) => !gears.length || gears.includes(source?.gear ?? "");
      const saved = (library()?.files ?? []).filter((file) => file.source?.architecture === "2" && wanted(file));
      const near = [];
      // one after the other, and not all of a big library: TONE3000 answers only so many in a minute
      let misses = 0;
      for (const file of saved.slice(0, 50)) {
        const other = (await embedding(file.source?.model ?? 0).catch(() => void misses++))?.embedding ?? [];
        if (misses > 2) break;
        const share = other.reduce((sum, value, index) => sum + value * vector[index], 0);
        near.push({ file, share, pack: lookUp(file.folder, file.name)?.pack });
      }
      setOwn(
        near
          .flatMap(({ pack, ...more }) => (pack && more.share > 0.5 ? [{ pack, ...more }] : []))
          .sort((one, other) => other.share - one.share)
          .filter(({ pack }, place, all) => all.findIndex((other) => other.pack === pack) === place) // its best
          .slice(0, 5),
      );
    } catch (thrown) {
      say(reason(thrown, "This recording cannot be read. Choose another file."));
    }
    setBusy(false);
  };
  const Pick = (pick: { title: string; file?: File; set: (file?: File) => void }) => (
    <Row
      label
      picture={<Icon name={pick.file ? "check" : "wave"} />}
      title={pick.title}
      lines={[
        <>
          {pick.file?.name ?? "Choose a sound file"}
          <input type="file" accept="audio/*" hidden onChange={(event) => pick.set(event.currentTarget.files?.[0])} />
        </>,
      ]}
      end={<Icon name="next" />}
    />
  );
  return (
    <Sheet title="Find by recording" close={properties.close} full={!!found()} side>
      <p class="dim">
        Choose a recording of one instrument alone, 2 to 60 seconds long. It goes to TONE3000, which keeps it and finds
        the A2 models that sound most like it.
      </p>
      <div class="box">
        <Pick title="Recording" file={sound()} set={setSound} />
        <Pick title="The same, without effects (optional)" file={direct()} set={setDirect} />
      </div>
      <Chosen of={chosen().filter(({ by }) => ["gears", "makes", "tags", "verified"].includes(by))} />
      <Show when={signedIn()} fallback={<SignIn title="Sign in to find tones" />}>
        <button type="button" class="wide strong" disabled={!sound() || busy()} onClick={look}>
          {busy() ? "Listening…" : "Find tones"}
        </button>
      </Show>
      <Show when={busy()}>
        <p class="waiting">Listening to the recording…</p>
      </Show>
      <Show when={own().length}>
        <h3>On the pedal</h3>
        <div class="box">
          <For each={own()}>
            {({ file, pack, share }) => (
              <Row
                picture={<Photo kind={player(file)} {...pictured(pack)} />}
                title={pack.title}
                lines={[alike(share, pack.title, named(file))]}
                end={<Show when={waiting()} fallback={<Icon name="next" />} children={<Use />} />}
                open={() => {
                  if (!waiting()) return setOpened(pack);
                  properties.close();
                  play(file);
                }}
              />
            )}
          </For>
        </div>
      </Show>
      <Show when={found()}>
        <h3>On TONE3000</h3>
        <div class="grid">
          <For each={found()} fallback={<p class="dim">Nothing sounds like it.</p>}>
            {(match) => (
              <Near
                of={match}
                open={() => {
                  properties.close();
                  open(match.tone.id, match.tone);
                }}
              />
            )}
          </For>
        </div>
      </Show>
      <Show when={opened()}>
        {(pack) => <Files pack={pack()} close={() => setOpened()} leave={properties.close} />}
      </Show>
    </Sheet>
  );
}
