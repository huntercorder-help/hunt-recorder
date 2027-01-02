export type Hit = { t: number; loss: number };
export type Faint = { t: number; from: number };
export type Outcome = "clear" | "failed" | "gaveup" | "unfinished" | "review";
export type Hunt = {
  id: string; outcome: Outcome; quest?: string; weapon?: string; clearMs?: number; suggestedMs?: number; start: number; end: number;
  results?: number; done?: number; stop?: number; exact: boolean; conf?: number; stars?: number; faints: number; party: number;
  hits: Hit[]; down?: Faint[]; healthSeen: number; note?: string; edited?: boolean; manual?: boolean; guessed?: boolean; namePic?: string; readName?: string;
};
export type Mark = { t: number; label: string; save?: boolean };
export type Clip = { file: string; name: string; start: number; end: number; made: string; size: number; part?: boolean; old?: boolean };
export type Session = {
  recovery?: "pending" | "repaired" | "interrupted";
  capture?: { limit: number; sound: boolean; mic: boolean; offsetMs: number; totals?: { frames: number; dropped: number; duplicated: number } };
  timing?: { frames: number; fps: number; huntFps?: number; gaps: number; huntGaps: number; longestMs: number; longestAt: number; p95Ms: number };
  audio?: "missing" | "track" | "present" | "quiet";
  id: string; game: string; gameName: string; source: "recorded" | "imported"; file: string; began: string; duration: number;
  width: number; height: number; size: number; state: "recording" | "analysing" | "ready" | "failed"; error?: string;
  pipeline?: string; marks: Mark[]; hunts: Hunt[]; clips: Clip[]; warnings?: string[]; analysed?: boolean; keep?: boolean; videoGone?: boolean;
};
export type Quest = { id: string; name: string; monster: string; rank: "" | "tempered" | "arch"; stars: number; named: boolean };
export type Monster = { id: string; en: string; tc: string; ja: string };
export type Settings = {
  auto: boolean; folder: string; quality: "compact" | "balanced" | "high"; fps: number; height: number;
  gameOnly: boolean; updateRepo: string; autoUpdate: boolean; testVersions: boolean; skipVersion: string; method: "auto" | "window" | "screen"; sound: boolean; soundOffsetMs: number; manualSoundSync?: boolean; syncReminder?: boolean; soundDevice: string; mic: boolean; micDevice: string; micGain: number;
  cursor: boolean; analyse: boolean; language: string; weapon: string; hotRecord: string; hotMark: string; hotSave: string; popup: boolean; uiLanguage: string; notify: boolean; minFreeGB: number; keepDays: number;
  extraGames: string[]; setupDone: boolean;
};
export type TestResult = { otherPipeline?: string; otherFps?: number; automatic?: boolean; verified?: boolean; verificationFailed?: boolean; encoder?: string; soundLeadMs?: number; soundCalibrated?: boolean; ok: boolean; pipeline: string; width: number; height: number; fps: number; peak: number; error: string; made: number };
export type Setup = { comparing?: boolean; automatic?: boolean; verifying?: boolean; busy: "" | "downloading" | "checking" | "testing"; done: number; total: number; error: string; test: TestResult | null };
export type Status = {
  mode: "recording" | "starting" | "hidden" | "game" | "waiting" | "paused" | "setup"; game: string; session: string; elapsed: number; fps: number; noFrames?: boolean; driveFree?: number;
  bytes: number; level: number; marks: number; problem: string; paused: boolean; skipped: boolean;
  jobs: { id: string; stage: string; frac: number; active: boolean }[]; pipeline: string; promptSync?: boolean; setup: Setup;
};
export type ChallengeGoal = {
  kind: "time" | "faintless" | "clear" | "streak"; quest: string; weapon: string; solo: boolean;
  timeMs: number; target: number; limit: number;
};
export type ChallengeResult = ChallengeGoal & {
  started: string; ended: string; successes: number; attempts: number; manual: number;
};
export type Challenge = ChallengeGoal & {
  started: string; revision: number; successes: number; resets?: string[];
  attempts: { at: string; session?: string; hunt?: string; outcome: Outcome | "reset"; clearMs?: number; faints: number; met: boolean }[];
};
export type State = {
  challenge: Challenge | null;
  challengeHistory?: ChallengeResult[];
  version: string; status: Status; settings: Settings; sessions: Session[]; quests: Quest[];
  tools: { ready: boolean; version: string; window: boolean; error: string };
  ocr: { checked: boolean; engine: string; ready: boolean; message: string };
  update: { checked: boolean; version: string; url: string; error: string; need: "" | "tool" | "login"; busy: boolean; looking: boolean; wait: "" | "build" | "busy"; failed: string; test: boolean; back: string }; freeBytes: number; folder: string; autoStart: "off" | "on" | "blocked"; monsters: Monster[]; lang: string; languages: [string, string][]; encoderLabels: string[];
};
export type Timeline = { t: number[]; health: number[]; motion: number[]; loud: number[] };
export type Device = { id: string; name: string; default: boolean };
