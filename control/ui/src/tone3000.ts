import { createSignal } from "solid-js";
import { mocked } from "./pedals";
import { Problem } from "./problems";

export type Creator = {
  username: string;
  display_name: string | null;
  is_verified: boolean;
  avatar_url: string | null;
  url: string;
  bio?: string | null;
  links?: string[] | null;
  downloads_count?: number;
  favorites_count?: number;
  models_count?: number;
  tones_count?: number;
};
export type Name = { id: number; name: string; tones_count?: number };
export type Tone = {
  id: number;
  user: Creator;
  title: string;
  description: string | null;
  published_at: string | null;
  updated_at: string;
  gear: string;
  format: string;
  license: string;
  images: string[] | null;
  links: string[] | null;
  sizes: string[] | null;
  makes: Name[] | null;
  tags: Name[] | null;
  models_count: number;
  a1_models_count: number;
  a2_models_count: number;
  custom_models_count: number;
  irs_count: number;
  downloads_count: number;
  favorites_count: number;
  is_favorite: boolean;
  is_public?: boolean | null;
  url: string;
};
export type Model = {
  id: number;
  name: string;
  size: string;
  tone_id: number;
  model_url: string;
  architecture_version: string | null;
  content_hash?: string | null;
  metadata?: Record<string, string | number | boolean | null> | null;
};
export type Similar = { similarity: number; model: Model; tone: Tone };
export type Page<Item> = {
  data: Item[];
  page: number;
  total: number;
  total_pages: number;
  /** Where each one belongs in a list that is made of several, and how far all of those are known by now. */
  order?: { of: (item: Item) => number; until: number };
};
export type Search = {
  query: string;
  sort: string;
  format: string;
  architecture: string;
  gears: string[];
  sizes: string[];
  makes: string[];
  tags: string[];
  creators: string[];
  calibrated: boolean;
  verified: boolean;
};
export type Code = { user_code: string; address: string };

type Session = { access: string; refresh: string; until: number };

const client = "t3k_pub_ytZr5Hi1XmVhsSD49Xd-F3pYsOdwhOri"; // public, says which app asks
const api = "https://www.tone3000.com/api/v1";
const mock = import.meta.env.DEV && mocked ? await import("./mock-tone3000") : undefined;
const resting = "TONE3000 does not answer now. Tones on the pedal still work.";
/** Of what nobody foresaw. */
export const lost = "This did not load. Try again.";
/** Why TONE3000 cannot be reached now. */
export const [silence, setSilence] = createSignal("");
/** Asks a server, and says it in words when none can be reached. */
const web: typeof fetch = async (...request) => {
  try {
    const answer = await (mock ? mock.web(...request) : fetch(...request));
    setSilence(answer.status >= 500 ? resting : "");
    return answer;
  } catch {
    // its firewall answers in a way that a page may not read
    setSilence(navigator.onLine ? resting : "No internet. Tones on the pedal still work.");
    throw new Problem(silence());
  }
};
/** What is in an answer, unless the page of a hotel network answers in its place. */
const read = (answer: Response) =>
  answer.json().catch(() => {
    throw new Problem(resting);
  });
/** Tries whether TONE3000 is there again. */
export const reach = () => call("/tones/trending").catch(() => undefined);
addEventListener("online", () => silence() && reach());

const kept = mock?.session ?? localStorage.getItem("tone3000");
const [session, setSession] = createSignal<Session | undefined>(kept ? JSON.parse(kept) : undefined);
const keep = (next?: Session) => {
  if (next) localStorage.setItem("tone3000", JSON.stringify(next));
  else localStorage.removeItem("tone3000");
  answers.clear();
  setSession(next);
};
export const signedIn = () => !!session();
export const signOut = () => keep();

export const sleep = (milliseconds: number) => new Promise((resolve) => setTimeout(resolve, milliseconds));
const form = (path: string, values: Record<string, string>) =>
  web(`${api}/oauth/${path}`, { method: "POST", body: new URLSearchParams({ client_id: client, ...values }) });
const accept = (session: { access_token: string; refresh_token: string; expires_in: number }) =>
  keep({ access: session.access_token, refresh: session.refresh_token, until: Date.now() + session.expires_in * 1000 });

/** Signs in: the user enters the code that show gets, in the phone's browser. */
export async function signIn(show: (code: Code) => void, signal: AbortSignal) {
  const answer = await form("device_authorization", {});
  if (!answer.ok) throw new Problem(resting);
  const code = await read(answer);
  show({ user_code: code.user_code, address: code.verification_uri_complete });
  let pause = code.interval ?? 5;
  for (const end = Date.now() + code.expires_in * 1000; Date.now() < end; ) {
    await sleep(pause * 1000);
    if (signal.aborted) return;
    const grant_type = "urn:ietf:params:oauth:grant-type:device_code";
    const next = await form("token", { grant_type, device_code: code.device_code }).catch(() => undefined);
    const body = await next?.json().catch(() => undefined);
    if (signal.aborted) return;
    if (next?.ok && body) return accept(body);
    if (body?.error === "slow_down") pause += 5;
    else if (body?.error === "access_denied") throw new Problem("TONE3000 did not let StomPi in. Try again.");
    else if (body?.error === "expired_token" || body?.error === "invalid_grant") break;
  }
  throw new Problem("The code is too old. Try again.");
}

let renewing: Promise<void> | undefined;
/** Gets another key. The account ends only when TONE3000 says so, not when it is out of reach. */
export function renew() {
  renewing ??= (async () => {
    const answer = await form("token", { grant_type: "refresh_token", refresh_token: session()?.refresh ?? "" });
    if (answer.ok) accept(await read(answer));
    else if (answer.status === 400 || answer.status === 401) keep();
    else throw new Problem(resting);
  })().finally(() => {
    renewing = undefined;
  });
  return renewing;
}
/** The key to TONE3000 for the next minutes. */
export async function token() {
  const last = session();
  if (last && last.until < Date.now() + 5 * 60_000)
    await renew().catch((problem) => {
      if (last.until < Date.now()) throw problem;
    });
  const now = session();
  if (!now) throw new Problem("Sign in to TONE3000 first.");
  return now.access;
}

async function call<Answer>(path: string, method = "GET", body?: unknown, last = false): Promise<Answer> {
  const headers: Record<string, string> = {};
  const key = session() && (await token());
  if (key) headers.Authorization = `Bearer ${key}`;
  if (body) headers["Content-Type"] = "application/json";
  const answer = await web(api + path, { method, headers, body: body ? JSON.stringify(body) : undefined });
  if (answer.status === 401) {
    if (key && !last) {
      if (session()?.access === key) await renew(); // unless another call did
      return call(path, method, body, true);
    }
    keep();
    throw new Problem("Sign in to TONE3000 first.");
  }
  if (answer.status === 429) throw new Problem("TONE3000 needs a rest. Wait a minute, and try again.");
  if (answer.status >= 500) throw new Problem(resting);
  const one = /^\/(tones|models)\/\d/.test(path);
  if (one && answer.status === 404) throw new Problem("This tone is no longer on TONE3000.");
  if (one && answer.status === 403) throw new Problem("This tone is private on TONE3000.");
  if (answer.status === 422) throw new Problem("There is nothing to hear in the recording. Choose another one.");
  if (!answer.ok) throw new Problem("TONE3000 could not do that. Try again later.");
  if (answer.status === 204) return undefined as Answer;
  return read(answer);
}

// The same question within five minutes gets the same answer, for the limits of the API.
const answers = new Map<string, { until: number; answer: Promise<unknown> }>();
function get<Answer>(path: string, query: Record<string, string | number | boolean | undefined> = {}) {
  const values = Object.entries(query).filter(([, value]) => value);
  const url =
    path + (values.length ? `?${new URLSearchParams(values.map(([key, value]) => [key, String(value)]))}` : "");
  const old = answers.get(url);
  if (old && old.until > Date.now()) return old.answer as Promise<Answer>;
  const answer = call<Answer>(url);
  answers.set(url, { until: Date.now() + 5 * 60_000, answer });
  answer.catch(() => answers.delete(url));
  return answer;
}

const found = (wanted: Search, page: number) =>
  get<Page<Tone>>("/tones/search", {
    ...wanted,
    gears: wanted.gears.join("_"),
    sizes: wanted.sizes.join("_"),
    makes: wanted.makes.join("_"),
    tags: wanted.tags.join("_"),
    creators: wanted.creators.join(","),
    page,
    page_size: 25,
  });

/** A page of several lists at once, in the order that is wanted, or the best of each first. */
async function together(
  of: string[],
  page: number,
  ask: (one: string, page: number) => Promise<Page<Tone>>,
  sort = "",
) {
  const pages = await Promise.all(
    of.map(async (one) => {
      const first = await ask(one, 1);
      return page === 1 ? first : page > first.total_pages ? { ...first, data: [] } : ask(one, page);
    }),
  );
  const orders: Record<string, (tone: Tone) => number> = {
    "downloads-all-time": (tone) => -tone.downloads_count,
    newest: (tone) => -Date.parse(tone.published_at ?? tone.updated_at),
    oldest: (tone) => Date.parse(tone.published_at ?? tone.updated_at),
  };
  const more = pages.filter(({ data, total_pages }) => data.length && page < total_pages);
  const last = orders[sort];
  const order = last && { of: last, until: Math.min(...more.map(({ data }) => last(data[data.length - 1]))) };
  const data = pages
    .flatMap((page) => page.data.map((tone, index) => ({ tone, index })))
    .sort((one, other) => one.index - other.index)
    .map(({ tone }) => tone);
  return { ...pages[0], data, order, total_pages: Math.max(...pages.map((page) => page.total_pages)) };
}

/** Searches all architectures, unless one is asked for: TONE3000 takes none to mean A2. */
export function search(wanted: Search, page: number): Promise<Page<Tone>> {
  if (wanted.format && wanted.format !== "nam") return found({ ...wanted, architecture: "" }, page);
  if (wanted.architecture) return found({ ...wanted, format: "nam" }, page); // nothing else has one
  return together(
    ["2", "1", "custom"],
    page,
    (architecture, page) => found({ ...wanted, architecture }, page),
    wanted.sort,
  );
}

/** Whether a tone is what is wanted, for the lists that TONE3000 does not narrow as far as its search. */
export function fits(tone: Tone, wanted: Search) {
  const some = (of: string[], has: string[] | null) => !of.length || of.some((one) => has?.includes(one));
  const named = (names: Name[] | null) => names?.map(({ name }) => name) ?? [];
  const counts = { "1": tone.a1_models_count, "2": tone.a2_models_count, custom: tone.custom_models_count };
  const words = [tone.title, tone.user.username, tone.user.display_name, ...named(tone.makes)].join(" ").toLowerCase();
  return (
    some(wanted.gears, [tone.gear]) &&
    some(wanted.sizes, tone.sizes) &&
    some(wanted.makes, named(tone.makes)) &&
    some(wanted.tags, named(tone.tags)) &&
    (!wanted.format || tone.format === wanted.format) &&
    (!wanted.architecture || counts[wanted.architecture as "1"] > 0) &&
    (!wanted.verified || tone.user.is_verified) &&
    wanted.query
      .toLowerCase()
      .split(/\s+/)
      .every((word) => words.includes(word))
  );
}

/** Lists that take one kind of gear at a time. */
const byGear = async (wanted: Search, page: number, ask: (gear: string, page: number) => Promise<Page<Tone>>) => {
  const all = await together(wanted.gears.length ? wanted.gears : [""], page, ask);
  return { ...all, data: all.data.filter((tone) => fits(tone, wanted)) };
};
/** A list of the ten best, which has no more pages. */
const ten = async (path: string, gear = "") => ({
  ...(await get<{ data: Tone[] }>(path, { gear })),
  page: 1,
  total: 10,
  total_pages: 1,
});
/** What everybody plays now, which needs no account. */
export const trending = (wanted: Search) => byGear(wanted, 1, (gear) => ten("/tones/trending", gear));
/** What was published last. */
export const latest = async (wanted: Search) => {
  const all = await ten("/tones/latest");
  return { ...all, data: all.data.filter((tone) => fits(tone, wanted)) };
};
export const mine = (list: string, wanted: Search, page: number) =>
  byGear(wanted, page, (gear, page) =>
    get<Page<Tone>>(`/tones/${list}`, { gear, query: wanted.query, page, page_size: 25 }),
  );
export const getTone = (id: number) => get<Tone>(`/tones/${id}`);
export const getModel = (id: number) => get<Model>(`/models/${id}`);
export const me = () => get<Creator>("/user");
export const creators = (query: string, sort: string, page: number) =>
  get<Page<Creator>>("/users", { query, sort, page, page_size: 10 });
export const names = (what: "makes" | "tags", query: string) => get<Page<Name>>(`/${what}`, { query, page_size: 25 });
export const same = (hash: string) => get<Page<Model>>("/models/lookup", { content_hash: hash, page_size: 25 });

/** Every model of a tone, of all architectures, the newest first. */
export async function models(tone: Tone) {
  const counts = [
    ["2", tone.a2_models_count],
    ["1", tone.a1_models_count],
    ["custom", tone.custom_models_count],
  ] as const;
  const kinds = tone.format === "nam" ? counts.flatMap(([of, count]) => (count === 0 ? [] : [of])) : [""];
  const all = async (architecture: string) => {
    const found: Model[] = [];
    for (let page = 1; ; page++) {
      const next = await get<Page<Model>>("/models", { tone_id: tone.id, architecture, page, page_size: 300 });
      found.push(...next.data);
      if (page >= next.total_pages) return found;
    }
  };
  return (await Promise.all(kinds.map(all))).flat();
}

/** How often what somebody likes and downloaded became another list. */
export const [turns, setTurns] = createSignal(0);
/** The list of what was downloaded is another one now. */
export const forgetDownloads = () => {
  for (const url of answers.keys()) if (url.startsWith("/tones/downloaded")) answers.delete(url);
  setTurns(turns() + 1);
};

export async function favorite(tone: Tone, on: boolean) {
  await call(`/tones/${tone.id}/favorite`, on ? "PUT" : "DELETE");
  answers.clear();
  setTurns(turns() + 1);
}

/** The tones that sound most like a model, or like a vector from embed. */
export const similar = (near: { model_id: number } | { embedding: number[] }, limit = 10, wanted?: Search) => {
  const { gears: gear, makes, tags, creators, verified } = wanted ?? {};
  const some = Object.entries({ gear, makes, tags, creators }).filter(([, names]) => names?.length);
  const only = { ...Object.fromEntries(some), ...(verified && { verified }) };
  return call<{ data: Similar[] }>("/models/similar", "POST", { ...near, limit, ...only });
};
export const embedding = (model: number) => get<{ embedding: number[] }>(`/models/${model}/embedding`);

/** Where a recording of a guitar is among the models: mono, 48 kHz, 24 bits. */
export async function embed(recording: Blob, clean?: Blob) {
  const upload = async (file: Blob) => {
    const place = await call<{ upload_id: string; url: string; headers: Record<string, string> }>("/uploads", "POST", {
      kind: "audio",
      filename: "recording.wav",
      size_bytes: file.size,
    });
    const put = await web(place.url, { method: "PUT", headers: place.headers, body: file });
    if (!put.ok) throw new Problem("The recording did not arrive. Try again.");
    return { upload_id: place.upload_id };
  };
  const [audio, direct] = await Promise.all([upload(recording), clean && upload(clean)]);
  return (await call<{ embedding: number[] }>("/embeddings", "POST", { audio, di: direct })).embedding;
}
