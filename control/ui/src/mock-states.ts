/**
 * The states of the stand-ins for the pedal and for TONE3000, for looking at every page in all of them. Several at
 * once: ?mock=failing,48. While the page runs, stand.set("offline") and stand.clear("offline") change them,
 * and stand.board("fuzz", "crunch") puts any of stand.kinds on the board.
 *
 * A number: as many blocks on the board. empty: nothing saved. full: all 128 presets. long: long names.
 * offline: no pedal. new: the pedal does not know the phone. slow: three seconds for each answer. failing: every
 * request fails. late: too much for the pedal. bypass. ready: an update waits. quiet, flat: what the tuner hears.
 * in: signed in to TONE3000. alone: the pedal is in no network. disconnected: no internet. unreachable: TONE3000 fails. crowded: slow TONE3000. plain: tones without pictures.
 * lost: pictures that do not load. before: a pedal with an older program. nothing: TONE3000 finds nothing. throwing: a page breaks.
 * picky: the pedal refuses a chorus. clock: it gets no tone, and says so in the words of its program. forbidden: TONE3000 gives it none.
 * several: more pedals than one. With offline none of them is connected, and one has to be chosen. mute: no Bluetooth.
 * used: another phone uses the pedal, with offline. strayed: the player chose another pedal last, which is off.
 * stomp, scene, looper: what the switches of the controller do. feet: eight scenes, ten switches and every kind of binding.
 * barefoot: no controller is known, and none is nearby. treadle: a pedal moves while the app learns, not a switch.
 * silent: a foot turned the volume down to nothing.
 * stand.press(2) and stand.release(2) are a foot on the third switch, and stand.tread(0.5) is one on the pedal.
 * stereo: two sides come to every block. behind: the state comes some time after the answer.
 */
const now = new Set((new URLSearchParams(location.search).get("mock") ?? "").split(",").filter(Boolean));
let leave = () => {};
const wait = () =>
  new Promise<undefined>((resolve) => {
    leave = () => resolve(undefined);
  });
let gone = wait();
export const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));
export const mode = (name: string) => now.has(name);
export const states = {
  has: mode,
  set: (name: string) => {
    now.add(name);
    if (name !== "offline") return;
    leave();
    gone = wait();
  },
  clear: (name: string) => now.delete(name),
  /** Ends when the pedal goes away. */
  gone: () => gone,
};
const count = [...now].find((name) => /^\d+$/.test(name));
export const much = count === undefined ? undefined : Math.min(48, +count);
Object.assign(window, { stand: states });
if (mode("throwing"))
  Element.prototype.scrollTo = () => {
    throw new Error("Something in the page broke.");
  };
