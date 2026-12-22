import { box, boxes } from "./boxes";
import { Gear } from "./gear";
import type { Block, Gear as Blocks } from "./gen/rig_pb";
import { speakerCabinet } from "./names";
import { bare, lookUp } from "./packs";
import { kind } from "./state";

/** The file that a block plays, and its tone. */
export const plays = (block?: { kind: string; file: string }) =>
  lookUp(kind(block?.kind ?? "")?.files ?? "", block?.file ?? "");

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

export type Face = { kind: string; on?: boolean; photo?: string };

/** A kind, and which of the cabinets it is. */
export const cased = (kind: string, box?: number) =>
  kind === speakerCabinet && box !== undefined ? `${kind}-${box}` : kind;

/** What a block looks like: its tone, or its gear. */
export const face = (block: Block): Face => ({
  kind: cased(block.kind, box(block)),
  on: block.on,
  photo: plays(block)?.pack.source?.image,
});
export const Look = (properties: { block: Block }) => <Gear {...face(properties.block)} />;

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
