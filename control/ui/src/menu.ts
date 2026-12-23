import { afoot, toSwitch } from "./feet";
import type { Block } from "./gen/rig_pb";
import { heir, note, quietly } from "./history";
import { called, silent } from "./look";
import { response, responseReverb } from "./names";
import type { Action } from "./parts";
import { kind, told } from "./state";
import { add, copied, copy, duplicate, kept, paste, remove, setPicking } from "./store";
import { chain, flip, turn } from "./turn";

/** Where another block can be put beside one. */
const beside = (block: Block): Action[] =>
  [0, 1].map((after) => ({
    label: after ? "Add after" : "Add before",
    icon: "plus",
    run: () => setPicking({ place: chain.indexOf(block) + after }),
  }));

/** What the board offers for a block. */
export const blockMenu = (block: Block): Action[] => [
  ...(silent(block) ? [] : [{ label: block.on ? "Turn off" : "Turn on", icon: "power", run: () => flip(block) }]),
  ...(afoot() && !silent(block) ? [toSwitch(block)] : []),
  { label: "Replace", icon: "swap", run: () => setPicking({ replace: block }) },
  { label: "Duplicate", icon: "copy", run: () => duplicate(block) },
  { label: "Copy", icon: "copy", run: () => copy(block) },
  ...(copied()
    ? [{ label: `Paste “${copied()?.title}” after`, icon: "download", run: () => paste(chain.indexOf(block) + 1) }]
    : []),
  ...beside(block),
  { label: "Remove", icon: "trash", danger: true, run: () => remove(block) },
];

function reset(block: Block) {
  const { values } = kept(block);
  const first = () =>
    kind(block.kind)?.params.forEach(({ defaultValue }, index) => {
      if (chain.some(({ id }) => id === heir(block.id))) turn({ id: heir(block.id) }, index, defaultValue);
    });
  quietly(first);
  told(
    `${called(block)} is back to its first settings.`,
    note(() => values.forEach((value, index) => void turn({ id: heir(block.id) }, index, value)), first),
  );
}

/** What the controls of a block offer besides the buttons that stand there. */
export function moreMenu(block: Block): Action[] {
  const other = { [response]: responseReverb, [responseReverb]: response }[block.kind];
  return [
    ...(other && block.file
      ? [
          {
            label: other === response ? "Play it as a cabinet" : "Play it as a reverb",
            icon: "swap",
            run: () => add(other, { replace: block.id }, block.file),
          },
        ]
      : []),
    ...(afoot() && !silent(block) ? [toSwitch(block)] : []),
    ...beside(block),
    { label: "Back to the first settings", icon: "undo", run: () => reset(block) },
  ];
}
