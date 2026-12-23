import { Code, ConnectError } from "@connectrpc/connect";

/** What went wrong, in words for somebody who plays the guitar. */
export class Problem extends Error {}

/** What the pedal says when it refuses something, and how a player reads it. The rest is for whoever builds it. */
const refusals: [RegExp, string][] = [
  [/too much for the pedal/, "That is too much for the pedal. Remove a block, or choose a smaller model."],
  [/the model is too big/, "The pedal cannot play a model of this size. Choose a smaller one."],
  [/a chain has at most/, "The board is full. Remove a block first."],
  [/the card is full/, "The card of the pedal is full. Delete tones that you do not need."],
  [/the file is too big/, "This file is too big for the pedal. Choose a smaller one."],
  [/a file has that name already/, "Another tone has that name. Choose another one."],
  [/the name is too long/, "That name is too long. Choose a shorter one."],
  [/the name has a sign/, "The pedal cannot show a letter of that name. Choose another one."],
  [/a foot cannot turn it/, "A foot cannot turn this knob: the pedal needs a moment for it."],
  [/more than a switch or a pedal can do/, "That is too much for one switch. Take something away first."],
  [/the pedal is measuring already/, "The pedal is measuring already. Wait a moment."],
  [/nothing came back/, "Nothing came back. Connect the output to the input with a cable, and try again."],
  [/the password is wrong/, "The password is wrong."],
  [
    /does not find this network/,
    "The pedal does not find this network. Look at the name, or move the pedal nearer to it.",
  ],
  [/a passphrase has 8 to 63/, "The password of a network has 8 to 63 characters."],
  [/the network needs a passphrase/, "This network needs a password."],
  [/the network has no passphrase/, "This network has no password. Leave it empty."],
  [/a network name has 1 to 32/, "The name of a network has at most 32 characters."],
  [/no looper on the board/, "There is no looper on the board."],
  [/the Wi-Fi chip does not work/, "The Wi-Fi of the pedal does not work. Turn the pedal off and on again."],
  [/no Bluetooth now/, "The Bluetooth of the pedal does not work. Turn the pedal off and on again."],
  [/no board to bring back/, "That board cannot be brought back any more."],
  [
    /^(?!Get ).*(activation|layer|model(?!s\/)|channels|kernel)/,
    "The pedal cannot play this model. Choose another one.",
  ],
  // what TONE3000 answers when the pedal gets a tone
  [/sign in to TONE3000 again/, "Sign in to TONE3000 again. The pedal needs it for this tone."],
  [/too many requests to TONE3000/, "TONE3000 needs a rest. Try again in a few minutes."],
  [/may keep it private/, "The creator of this tone does not share it any more. Choose another one."],
  [/no longer on TONE3000/, "This tone is no longer on TONE3000."],
  [/the internet broke off/, "The internet broke off in the middle. Try again."],
  [/TONE3000 does not answer now/, "TONE3000 does not answer now. Try again in a few minutes."],
];

/** What to tell the player: never what the program says. Of what nobody foresaw, that it did not work. */
export function reason(problem: unknown, otherwise = "The pedal could not do that. Try again.") {
  if (problem instanceof Problem) return problem.message;
  const { code, rawMessage } = ConnectError.from(problem);
  if (code === Code.Unavailable) return "The pedal does not answer. Turn it on, and keep this device near it.";
  return refusals.find(([says]) => code === Code.FailedPrecondition && says.test(rawMessage))?.[1] ?? otherwise;
}
