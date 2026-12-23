import { box, boxes, boxNamed } from "./boxes";
import { type Face, Gear } from "./gear";
import type { Block, Gear as Blocks } from "./gen/rig_pb";
import { speakerCabinet } from "./names";
import { bare, lookUp, type Pack } from "./packs";
import { kind, library } from "./state";
import { actual } from "./turn";

/** The file that a block plays, and its tone. */
export const plays = (block?: { kind: string; file: string }) =>
  lookUp(kind(block?.kind ?? "")?.files ?? "", block?.file ?? "");

type Thing = { kind: string; file: string; box?: number };
/** What people call something: its tone, or its kind. */
export const titled = ({ kind: name, file, box }: Thing) =>
  (box !== undefined && boxes().find((one) => one.box === box)?.title) ||
  plays({ kind: name, file })?.pack.title ||
  (file && bare(file)) ||
  kind(name)?.title ||
  name;
export const called = (block?: Block) => (block ? titled({ kind: block.kind, file: block.file, box: box(block) }) : "");

/** Whether it plays a file, and has none. */
export const silent = (block: Block) => !!kind(block.kind)?.files && !!library() && !plays(block);

/** A kind, and which of the cabinets it is. */
export const cased = (kind: string, box?: number) =>
  kind === speakerCabinet && box !== undefined ? `${kind}-${box}` : kind;

const neutral: Record<string, string> = {
  amp: "neutral-amplifier",
  "amp-cab": "neutral-combo",
  pedal: "neutral-pedal",
  outboard: "neutral-studio",
  space: "neutral-room",
};
/** The gear that stands for a tone without a photograph: what was captured, as far as anybody knows. */
export const standing = (gear: string, title: string) => (gear === "cab" ? boxNamed(title) : neutral[gear]);

const captures: Record<string, string> = { amplifier: "amp", cabinet: "cab", reverb: "space" };
export const pictured = ({ source, group, title }: Pack) => ({
  photo: source?.image,
  look: standing(source ? source.gear : captures[group], title),
});

const played = (of: { kind: string; file: string }) => {
  const pack = plays(of)?.pack;
  return pack && pictured(pack);
};

/** What something looks like: its tone, or its gear. */
export const appearance = ({ kind, file, box }: Thing): Face => ({
  kind,
  look: cased(kind, box),
  ...played({ kind, file }),
});
export const face = (block: Block): Face => ({
  ...appearance({ kind: block.kind, file: block.file, box: box(block) }),
  on: block.on && !silent(block),
});
export const Look = (properties: { block: Block }) => {
  const value = (name: string) => {
    const all = kind(properties.block.kind)?.params ?? [];
    return actual(
      properties.block,
      all,
      all.findIndex((parameter) => parameter.name === name),
    );
  };
  return <Gear {...face(properties.block)} value={value} />;
};

/** What the blocks of a preset look like. A pedal of before tells only their kinds. */
export const faces = (gear?: Blocks): Face[] =>
  (gear?.kinds ?? []).map((kind, index) => {
    const look = gear?.looks[index];
    return look ? { ...appearance({ kind, file: look.file, box: look.choice }), on: !look.off } : { kind };
  });
