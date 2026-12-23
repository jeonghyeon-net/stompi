import photograph from "./mock-photograph.webp";
import { mode, sleep, states } from "./mock-states";

type Name = { id: number; name: string };
type Tone = {
  id: number;
  title: string;
  format: string;
  gear: string;
  images: string[] | null;
  sizes: string[] | null;
  makes: Name[] | null;
  tags: Name[] | null;
  models_count: number;
  a1_models_count: number;
  a2_models_count: number;
  custom_models_count: number;
  downloads_count: number;
  published_at: string | null;
  updated_at: string;
  is_favorite: boolean;
  user: { username: string; is_verified: boolean };
};

// Stands for TONE3000, and never asks it: too many requests from one network and it lets none in for a while.
const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });

const none = { a1_models_count: 0, a2_models_count: 0, custom_models_count: 0, irs_count: 0 };
const others: Record<number, object> = {
  1: { a2_models_count: 240, models_count: 240 },
  2: { a1_models_count: 4, custom_models_count: 4 },
  3: { images: null },
  4: { ...none, format: "aida-x" },
  6: { ...none, format: "proteus" },
  7: { ...none, format: "aa-snapshot" },
};
/** Whether the app begins signed in. */
export const session = mode("in")
  ? JSON.stringify({ access: "x", refresh: "y", until: Date.now() + 3.6e6 })
  : undefined;
const many = "Everything that this amplifier can do, with every knob in every position and both channels";

/** Made-up tones, by the gear that was captured. */
const titles = {
  amp: [
    "Bright Stage 40",
    "Old Tweed, both channels",
    "Black Panel, clean",
    "Class A Thirty",
    "Hot Rodded Fifty",
    "Bass Head 300",
  ],
  "amp-cab": ["Small Combo, near", "Garage Combo 15", "Jazz Combo", "Two by Twelve, loud", "Bass Combo", "Lead Stack"],
  pedal: ["Green Drive", "Orange Distortion", "Silicon Fuzz", "Treble Booster", "Gold Overdrive", "Bass Preamp"],
  cab: ["4x12 Closed", "2x12 Open", "1x12 Oval", "8x10 Bass", "1x15 Bass", "4x10 Tweed"],
  outboard: ["Tube Preamp", "Studio Channel", "Bus Compressor", "Tape Machine", "Passive Equalizer", "Console Channel"],
  space: ["Stone Church", "Wooden Room", "Steel Plate", "Long Hall", "Stairwell", "Small Spring"],
};
const looks: Record<string, string[]> = {
  amp: ["clean", "tweed", "black-panel", "chime", "lead", "flip-top"],
  "amp-cab": ["neutral-combo", "blues", "jazz", "solid", "bold", "modern"],
  pedal: ["overdrive", "distortion", "fuzz", "treble", "gold", "bass-driver"],
  cab: [
    "speaker-cabinet",
    "speaker-cabinet-3",
    "speaker-cabinet-5",
    "speaker-cabinet-10",
    "speaker-cabinet-11",
    "speaker-cabinet-2",
  ],
  outboard: ["tube", "studio-channel", "compressor", "tape", "parametric-equalizer", "neutral-studio"],
  space: ["church", "room", "plate", "reverb", "slap-room", "spring"],
};
const people: [username: string, name: string | null, bio: string | null][] = [
  ["north_light", "North Light Studio", "Amplifiers and cabinets, captured with four microphones."],
  ["six-strings", null, null],
  ["low_end", "Low End Works", "Everything for the bass."],
  ["a_player_with_a_rather_long_name", null, "I capture what I find."],
];
const day = (index: number) => new Date(Date.UTC(2026, 10, 1 + index)).toISOString();
const made = () =>
  Array.from({ length: 36 }, (_, index) => {
    const gears = Object.keys(titles) as (keyof typeof titles)[];
    const [gear, place] = [gears[index % gears.length], Math.floor(index / gears.length)];
    const [username, display_name, bio] = people[index % people.length];
    const response = gear === "cab" || gear === "space";
    const picture = index % 5 ? `/gear/${looks[gear][place]}.webp` : photograph;
    return {
      id: 1000 + index,
      title: titles[gear][place],
      description:
        "Captured at **noon** with every knob in the middle.\n\n* a cable of three metres\n* no pedals before it",
      gear,
      format: response ? "ir" : "nam",
      license: ["t3k", "cc-by", "cc-by-nc-sa", "cco"][index % 4],
      images: index % 3 ? [picture] : [picture, photograph, `/gear/${looks[gear][0]}.webp`],
      links: index % 4 ? [] : ["https://example.com/how-it-was-captured"],
      sizes: index === 2 ? ["standard", "nano"] : null,
      makes: [{ id: index, name: titles[gear][place] }],
      tags: ["clean", "crunch", "high-gain", "bass"]
        .slice(index % 3, (index % 3) + 2)
        .map((name) => ({ id: name.length, name })),
      ...none,
      [response ? "irs_count" : "a2_models_count"]: 4,
      models_count: 4,
      downloads_count: Math.round(90000 / (index + 1)),
      favorites_count: Math.round(4000 / (index + 1)),
      published_at: day((index * 7) % 36),
      updated_at: day(40),
      is_favorite: index % 6 === 1,
      is_public: index % 9 !== 4,
      url: `https://example.com/tones/${1000 + index}`,
      user: {
        username,
        display_name,
        is_verified: !!display_name,
        avatar_url: display_name && photograph,
        url: `https://example.com/${username}`,
        bio,
        links: null,
      },
    } as Tone;
  });
let tones: Tone[] | undefined;
const all = () => {
  const list = made();
  const own = Object.entries(kept).map(([id, { tone }]) => ({ ...list[0], ...none, ...tone, id: +id, images: null }));
  tones ??= [...list, ...own].map((tone, index) => {
    const next = { ...tone, ...others[index] };
    if (mode("plain")) next.images = null;
    if (mode("lost")) next.images = ["https://localhost:1/lost.webp"];
    if (mode("long")) next.title = `${tone.title}: ${many}`;
    return next;
  });
  return tones;
};
/** The tones of the files that the pedal has, and the number of their first model. One of the files is gone here. */
const kept: Record<number, { first: number; tone: Partial<Tone> }> = {
  16: { first: 16, tone: { title: "Bright Crunch 50", gear: "amp", models_count: 1, a2_models_count: 1 } },
  7: {
    first: 700,
    tone: {
      title: "Bass preamp with every knob in every position, all channels",
      gear: "pedal",
      models_count: 240,
      a2_models_count: 240,
    },
  },
};
const first = (tone: Tone) => kept[tone.id]?.first ?? tone.id * 1000;
const models = (tone: Tone, architecture: string | null) =>
  Array.from({ length: [1, 240].includes(tone.models_count) ? tone.models_count : 4 }, (_, index) => ({
    id: first(tone) + index,
    name: `${tone.title} ${["Clean", "Edge", "Crunch", "Lead"][index % 4]}${index > 3 ? ` Gain ${index >> 2}` : ""}`,
    size: tone.format === "nam" ? "standard" : null,
    tone_id: tone.id,
    model_url: `https://example.com/models/${first(tone) + index}/file.nam`,
    architecture_version: architecture,
    content_hash: null,
  }));

export const web: typeof fetch = async (request, options) => {
  const url = new URL(String(request));
  const [, , , what, id, more] = url.pathname.split("/");
  const of = (name: string) => url.searchParams.get(name) ?? "";
  const words = of("query").toLowerCase();
  const page = <Item>(data: Item[]) => {
    const [at, size] = [+(of("page") || 1), +(of("page_size") || 10)];
    const found = mode("nothing") ? [] : data;
    return answer({
      data: found.slice((at - 1) * size, at * size),
      page: at,
      total: found.length,
      total_pages: Math.ceil(found.length / size),
    });
  };
  await sleep(states.has("crowded") ? 4000 : 300);
  if (states.has("disconnected")) throw new TypeError("Load failed");
  if (states.has("unreachable")) return answer({}, 503);
  if (what === "oauth" && id === "device_authorization")
    return answer({
      device_code: "x",
      user_code: "ABCD-1234",
      verification_uri_complete: "https://example.com",
      expires_in: 600,
      interval: 3,
    });
  if (what === "oauth") return answer({ access_token: "x", refresh_token: "y", expires_in: 3600 });
  // where a recording goes: the "sound" of a model is a direction that its number gives
  if (url.pathname === "/recording") return answer({});
  if (what === "uploads") return answer({ upload_id: "x", url: "https://example.com/recording", headers: {} });
  if (what === "embeddings") return answer({ embedding: [1, 0] });
  if (more === "embedding") {
    const angle = (+id % 100) / 60;
    return answer({ embedding: [Math.cos(angle), Math.sin(angle)] });
  }
  if (id !== "trending" && !new Headers(options?.headers).has("Authorization")) return answer({}, 401);
  const list = all();
  if (id === "trending")
    return answer({
      data: mode("nothing") ? [] : list.filter(({ gear }) => [gear, ""].includes(of("gear"))).slice(0, 10),
    });
  if (id === "latest")
    return answer({
      data: list
        .toSorted((one, other) => (other.published_at ?? "").localeCompare(one.published_at ?? ""))
        .slice(0, 10),
    });
  const creators = [...new Map(list.map(({ user }) => [user.username, user])).values()].map((user) => ({
    ...user,
    tones_count: 12,
    models_count: 40,
    downloads_count: 51234,
    favorites_count: 1200,
  }));
  if (what === "user") return answer(creators[0]);
  if (what === "users") return page(creators.filter((creator) => creator.username.toLowerCase().includes(words)));
  if (what === "makes" || what === "tags")
    return page([
      ...new Map(
        list
          .flatMap((tone) => tone[what] ?? [])
          .filter(({ name }) => name.toLowerCase().includes(words))
          .map((name) => [name.id, name]),
      ).values(),
    ]);
  if (what === "models" && id === "similar")
    return answer({
      data: list
        .slice(0, 8)
        .map((tone, index) => ({ similarity: 0.95 - index / 20, model: models(tone, "2")[0], tone: tone })),
    });
  if (what === "models" && /^\d+$/.test(id) && !more) {
    const model = list.flatMap((tone) => models(tone, "2")).find((model) => String(model.id) === id);
    return model ? answer(model) : answer({}, 404);
  }
  if (what === "models" && !id) {
    const tone = list.find((tone) => String(tone.id) === of("tone_id"));
    return page(tone ? models(tone, tone.format === "nam" ? of("architecture") || "2" : null) : []);
  }
  if (more === "favorite") {
    const tone = list.find((tone) => String(tone.id) === id);
    if (tone) tone.is_favorite = options?.method === "PUT";
    return options?.method === "DELETE" ? new Response(null, { status: 204 }) : answer({});
  }
  if (/^\d+$/.test(id)) {
    const tone = list.find((tone) => String(tone.id) === id);
    return tone ? answer(tone) : answer({}, 404);
  }
  const titled = list.filter((tone) => tone.title.toLowerCase().includes(words));
  if (["favorited", "downloaded", "created"].includes(id)) {
    const mine = titled.filter(({ gear }) => [gear, ""].includes(of("gear")));
    if (id === "created") return page([]);
    return page(mine.filter((tone, index) => (id === "favorited" ? tone.is_favorite : index % 3 === 0)));
  }
  const any = (name: string, has: string[]) =>
    !of(name) ||
    of(name)
      .split("_")
      .some((one) => has.includes(one));
  const counts = { "1": "a1_models_count", "2": "a2_models_count", custom: "custom_models_count" } as const;
  const sorted: Record<string, (tone: Tone) => number> = {
    "downloads-all-time": (tone) => -tone.downloads_count,
    newest: (tone) => -Date.parse(tone.published_at ?? tone.updated_at),
    oldest: (tone) => Date.parse(tone.published_at ?? tone.updated_at),
  };
  const by = sorted[of("sort")] ?? (() => 0);
  return page(
    titled
      .filter(
        (tone) =>
          any("gears", [tone.gear]) &&
          any("sizes", tone.sizes ?? []) &&
          any(
            "makes",
            (tone.makes ?? []).map(({ name }) => name),
          ) &&
          any(
            "tags",
            (tone.tags ?? []).map(({ name }) => name),
          ) &&
          (!of("creators") || of("creators").split(",").includes(tone.user.username)) &&
          (!of("format") || tone.format === of("format")) &&
          (!of("verified") || tone.user.is_verified) &&
          (tone.format !== "nam" || tone[counts[(of("architecture") || "2") as "1"]] > 0),
      )
      .sort((one, other) => by(one) - by(other)),
  );
};
