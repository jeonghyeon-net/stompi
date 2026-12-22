import type { Block } from "./gen/rig_pb";
import { parameters, speakerCabinet } from "./names";
import { kind } from "./state";
import { value } from "./turn";

const place = () => kind(speakerCabinet)?.params.findIndex(({ name }) => name === parameters.speakers) ?? -1;
const capital = (text: string) => text.replace(/(^| )\p{L}/gu, (letter) => letter.toUpperCase());

/** The built-in cabinets by name, which are one kind of block for the pedal. */
export const boxes = () => kind(speakerCabinet)?.params[place()]?.choices.map(capital) ?? [];

/** Which cabinet a block is. */
export const box = (block?: Block) =>
  block?.kind === speakerCabinet && place() >= 0 ? Math.round(value(block, place())) : undefined;

export const boxPlace = place;
