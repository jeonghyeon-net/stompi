import { box, boxes } from "./boxes";
import { type Face, Gear, type Turned } from "./gear";
import type { Block, Gear as Blocks } from "./gen/rig_pb";
import { speakerCabinet } from "./names";
import { bare, lookUp } from "./packs";
import { kind, position } from "./state";
import { value } from "./turn";

/** The file that a block plays, and its tone. */
export const plays = (block?: { kind: string; file: string }) =>
  lookUp(kind(block?.kind ?? "")?.files ?? "", block?.file ?? "");

/** Where the knobs of a kind stand: as they are set on a block, or as they are on a new one. */
export const turned =
  (name: string, block?: Block): Turned =>
  (knob) => {
    const all = kind(name)?.params ?? [];
    const index = all.findIndex((parameter) => parameter.name === knob);
    return index < 0 ? undefined : position(all[index], block ? value(block, index) : all[index].defaultValue);
  };

/** What people call a block: its tone, or its kind. */
export function called(block?: Block) {
  return (
    boxes().find((one) => one.box === box(block))?.title ||
    plays(block)?.pack.title ||
    (block?.file && bare(block.file)) ||
    kind(block?.kind ?? "")?.title ||
    block?.kind ||
    ""
  );
}

/** A kind, and which of the cabinets it is. */
export const cased = (kind: string, box?: number) =>
  kind === speakerCabinet && box !== undefined ? `${kind}-${box}` : kind;

/** What a block looks like: its tone, or its gear. */
export const face = (block: Block): Face => ({
  kind: cased(block.kind, box(block)),
  on: block.on,
  photo: plays(block)?.pack.source?.image,
});
export const Look = (properties: { block: Block }) => (
  <Gear {...face(properties.block)} turned={turned(properties.block.kind, properties.block)} />
);

/** What the blocks of a preset look like. A pedal of before tells only their kinds. */
export const faces = (gear?: Blocks): Face[] =>
  (gear?.kinds ?? []).map((kind, index) => {
    const look = gear?.looks[index];
    if (!look) return { kind };
    return {
      kind: cased(kind, look.choice),
      on: !look.off,
      photo: plays({ kind, file: look.file })?.pack.source?.image,
    };
  });
