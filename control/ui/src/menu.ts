import type { Block } from "./gen/rig_pb";
import { heir, note, quietly } from "./history";
import { called } from "./look";
import { response, responseReverb } from "./names";
import type { Action } from "./parts";
import { kind, told } from "./state";
import { add, duplicate, kept, remove, setPicking } from "./store";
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
  { label: block.on ? "Turn off" : "Turn on", icon: "power", run: () => flip(block) },
  { label: "Replace", icon: "swap", run: () => setPicking({ replace: block }) },
  { label: "Duplicate", icon: "copy", run: () => duplicate(block) },
  ...beside(block),
  { label: "Remove", icon: "trash", danger: true, run: () => remove(block) },
];

function reset(block: Block) {
  const { values } = kept(block);
  quietly(() => kind(block.kind)?.params.forEach(({ defaultValue }, index) => void turn(block, index, defaultValue)));
  told(
    `${called(block)} is back to its first settings.`,
    note(() => values.forEach((value, index) => void turn({ id: heir(block.id) }, index, value))),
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
    ...beside(block),
    { label: "Back to the first settings", icon: "undo", run: () => reset(block) },
  ];
}
