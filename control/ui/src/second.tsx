import { createSignal, Show } from "solid-js";
import type { Block } from "./gen/rig_pb";
import { Icon } from "./icons";
import { Narrow } from "./narrow";
import { type } from "./pack";
import { bare, lookUp, own, packs } from "./packs";
import { PedalSheet, Row } from "./parts";
import { chooseSecond } from "./store";
import "./second.css";

/** The response that plays beside the first one, as from another microphone. */
export function Second(properties: { block: Block; folder: string }) {
  const [listing, setListing] = createSignal(false);
  const file = () => properties.block.second;
  const known = () => lookUp(properties.folder, file());
  const called = (file: string) => {
    const one = lookUp(properties.folder, file);
    if (!one) return bare(file);
    const name = own(one.file);
    return name === one.pack.title ? name : `${one.pack.title}, ${name}`;
  };
  const all = () => packs().flatMap((pack) => (pack.folder === properties.folder ? pack.files : []));
  const choose = (name: string) => {
    setListing(false);
    if (name !== file()) chooseSecond(properties.block, name);
  };
  return (
    <>
      <button type="button" class="second" onClick={() => setListing(true)}>
        <span>Second response</span>
        <b class="short">{file() ? called(file()) : "None"}</b>
        <Show when={file() && !known()}>
          <small>It is not on the pedal any more.</small>
        </Show>
        <Icon name="list" />
      </button>
      <Show when={listing()}>
        <PedalSheet title="Second response" close={() => setListing(false)} full>
          <p class="dim">It plays beside the first one, as another microphone would.</p>
          <Show when={file()}>
            <div class="box">
              <Row picture={<Icon name="close" />} title="Play only the first" open={() => choose("")} />
            </div>
          </Show>
          <Narrow start={known()?.file} of={all()} name={(file) => called(file.name)} title="responses">
            {(one) => (
              <Row
                title={called(one.name)}
                lines={[[type(one), one.source?.creator].filter(Boolean).join(" · ")]}
                current={one.name === file()}
                end={
                  <Show when={one.name === file()}>
                    <Icon name="sound" />
                  </Show>
                }
                open={() => choose(one.name)}
              />
            )}
          </Narrow>
        </PedalSheet>
      </Show>
    </>
  );
}
