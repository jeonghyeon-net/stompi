import { createSignal } from "solid-js";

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
};
export type Similar = { similarity: number; model: Model; tone: Tone };
export type Page<T> = { data: T[]; page: number; total: number; total_pages: number };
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
const mock = import.meta.env.DEV && location.search === "?mock" ? await import("./mock-tone3000") : undefined;
const web: typeof fetch = mock ? mock.web : (...request) => fetch(...request);

const kept = localStorage.getItem("tone3000");
const [session, setSession] = createSignal<Session | undefined>(kept ? JSON.parse(kept) : undefined);
const keep = (next?: Session) => {
  if (next) localStorage.setItem("tone3000", JSON.stringify(next));
  else localStorage.removeItem("tone3000");
  answers.clear();
  setSession(next);
};
export const signedIn = () => !!session();
export const signOut = () => keep();

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
const form = (path: string, values: Record<string, string>) =>
  web(`${api}/oauth/${path}`, { method: "POST", body: new URLSearchParams({ client_id: client, ...values }) });
const accept = (s: { access_token: string; refresh_token: string; expires_in: number }) =>
  keep({ access: s.access_token, refresh: s.refresh_token, until: Date.now() + s.expires_in * 1000 });

/** Signs in: the user enters the code that show gets, in the phone's browser. */
export async function signIn(show: (code: Code) => void, signal: AbortSignal) {
  const answer = await form("device_authorization", {});
  if (!answer.ok) throw new Error("TONE3000 does not answer.");
  const code = await answer.json();
  show({ user_code: code.user_code, address: code.verification_uri_complete });
  let pause = code.interval ?? 5;
  for (const end = Date.now() + code.expires_in * 1000; Date.now() < end; ) {
    await sleep(pause * 1000);
    if (signal.aborted) return;
    const grant_type = "urn:ietf:params:oauth:grant-type:device_code";
    const next = await form("token", { grant_type, device_code: code.device_code }).catch(() => undefined);
    const body = await next?.json().catch(() => undefined);
    if (signal.aborted) return;
    if (next?.ok) return accept(body);
    if (body?.error === "slow_down") pause += 5;
    else if (body?.error === "access_denied") throw new Error("TONE3000 did not let StomPi in.");
    else if (body?.error === "expired_token") break;
  }
  throw new Error("The code is too old. Try again.");
}

let renewing: Promise<void> | undefined;
/** The key to TONE3000 for the next minutes. */
export async function token() {
  const s = session();
  if (s && s.until < Date.now() + 5 * 60_000) {
    renewing ??= (async () => {
      const answer = await form("token", { grant_type: "refresh_token", refresh_token: s.refresh });
      if (answer.ok) accept(await answer.json());
      else if (answer.status < 500 && answer.status !== 429) keep();
    })().finally(() => {
      renewing = undefined;
    });
    await renewing;
  }
  const now = session();
  if (!now) throw new Error("Sign in to TONE3000 first.");
  return now.access;
}

async function call<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (session()) headers.Authorization = `Bearer ${await token()}`;
  if (body) headers["Content-Type"] = "application/json";
  const answer = await web(api + path, { method, headers, body: body ? JSON.stringify(body) : undefined });
  if (answer.status === 401) {
    keep();
    throw new Error("Sign in to TONE3000 first.");
  }
  if (answer.status === 429) throw new Error("Too many requests to TONE3000: wait a minute.");
  if (!answer.ok) {
    const problem = await answer.json().catch(() => undefined);
    throw new Error(problem?.message ?? problem?.error ?? `TONE3000 answers ${answer.status}.`);
  }
  return answer.status === 204 ? (undefined as T) : answer.json();
}

// The same question within five minutes gets the same answer, for the limits of the API.
const answers = new Map<string, { until: number; answer: Promise<unknown> }>();
function get<T>(path: string, query: Record<string, string | number | boolean | undefined> = {}) {
  const values = Object.entries(query).filter(([, value]) => value);
  const url = path + (values.length ? `?${new URLSearchParams(values.map(([k, v]) => [k, String(v)]))}` : "");
  const old = answers.get(url);
  if (old && old.until > Date.now()) return old.answer as Promise<T>;
  const answer = call<T>(url);
  answers.set(url, { until: Date.now() + 5 * 60_000, answer });
  answer.catch(() => answers.delete(url));
  return answer;
}

export const search = (s: Search, page: number) =>
  get<Page<Tone>>("/tones/search", {
    ...s,
    gears: s.gears.join("_"),
    sizes: s.sizes.join("_"),
    makes: s.makes.join("_"),
    tags: s.tags.join("_"),
    creators: s.creators.join(","),
    architecture: s.format === "ir" ? "" : s.architecture,
    page,
    page_size: 25,
  });
export const trending = (gear: string) => get<{ data: Tone[] }>("/tones/trending", { gear });
export const latest = () => get<{ data: Tone[] }>("/tones/latest");
export const mine = (list: "favorited" | "downloaded" | "created", gear: string, query: string, page: number) =>
  get<Page<Tone>>(`/tones/${list}`, { gear, query, page, page_size: 25 });
export const tone = (id: number) => get<Tone>(`/tones/${id}`);
export const model = (id: number) => get<Model>(`/models/${id}`);
export const me = () => get<Creator>("/user");
export const creators = (query: string, sort: string, page: number) =>
  get<Page<Creator>>("/users", { query, sort, page, page_size: 10 });
export const names = (what: "makes" | "tags", query: string) => get<Page<Name>>(`/${what}`, { query, page_size: 25 });
export const same = (hash: string) => get<Page<Model>>("/models/lookup", { content_hash: hash, page_size: 25 });

/** Every model of a tone, of all architectures. */
export async function models(t: Tone) {
  const kinds =
    t.format === "ir"
      ? [""]
      : [t.a2_models_count && "2", t.a1_models_count && "1", t.custom_models_count && "custom"].filter((a) => a !== 0);
  const all = async (architecture: string | number) => {
    const found: Model[] = [];
    for (let page = 1; ; page++) {
      const next = await get<Page<Model>>("/models", { tone_id: t.id, architecture, page, page_size: 300 });
      found.push(...next.data);
      if (page >= next.total_pages) return found;
    }
  };
  return (await Promise.all(kinds.map(all))).flat();
}

export async function favorite(t: Tone, on: boolean) {
  await call(`/tones/${t.id}/favorite`, on ? "PUT" : "DELETE");
  answers.clear();
}

/** The tones that sound most like a model, or like a vector from embed. */
export const similar = (near: { model_id: number } | { embedding: number[] }, limit = 10) =>
  call<{ data: Similar[] }>("/models/similar", "POST", { ...near, limit });
export const embedding = (model: number) => get<{ embedding: number[] }>(`/models/${model}/embedding`);

/** Where a recording of a guitar is among the models: mono, 48 kHz, 24 bits. */
export async function embed(recording: Blob, di?: Blob) {
  const upload = async (file: Blob) => {
    const place = await call<{ upload_id: string; url: string; headers: Record<string, string> }>("/uploads", "POST", {
      kind: "audio",
      filename: "recording.wav",
      size_bytes: file.size,
    });
    const put = await web(place.url, { method: "PUT", headers: place.headers, body: file });
    if (!put.ok) throw new Error("The recording did not arrive.");
    return { upload_id: place.upload_id };
  };
  const [audio, clean] = await Promise.all([upload(recording), di && upload(di)]);
  return (await call<{ embedding: number[] }>("/embeddings", "POST", { audio, di: clean })).embedding;
}
