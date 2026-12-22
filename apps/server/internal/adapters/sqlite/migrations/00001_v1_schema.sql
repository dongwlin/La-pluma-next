-- +goose Up
PRAGMA foreign_keys = ON;

CREATE TABLE profiles (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  connection_json TEXT NOT NULL,
  instance_options_json TEXT NOT NULL,
  task_flow_json TEXT NOT NULL DEFAULT '[]',
  active INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0, 1)),
  created_at_ms INTEGER NOT NULL,
  updated_at_ms INTEGER NOT NULL
);

CREATE UNIQUE INDEX profiles_single_active ON profiles(active) WHERE active = 1;

CREATE TABLE plans (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  failure_policy TEXT NOT NULL DEFAULT 'stop' CHECK (failure_policy IN ('stop', 'continue')),
  timezone_profile_id TEXT REFERENCES profiles(id) ON DELETE SET NULL,
  created_at_ms INTEGER NOT NULL,
  updated_at_ms INTEGER NOT NULL
);

CREATE TABLE plan_profiles (
  plan_id TEXT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
  profile_id TEXT NOT NULL REFERENCES profiles(id) ON DELETE RESTRICT,
  position INTEGER NOT NULL,
  PRIMARY KEY (plan_id, position),
  UNIQUE (plan_id, profile_id)
);

CREATE TABLE plan_schedules (
  plan_id TEXT PRIMARY KEY REFERENCES plans(id) ON DELETE CASCADE,
  enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
  times_json TEXT NOT NULL DEFAULT '[]',
  paused_times_json TEXT NOT NULL DEFAULT '[]',
  registered_at_ms INTEGER,
  last_error TEXT
);

CREATE TABLE runs (
  id TEXT PRIMARY KEY,
  operation_id TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'paused', 'stopping', 'succeeded', 'failed', 'stopped', 'interrupted')),
  device_key TEXT NOT NULL,
  profile_id TEXT REFERENCES profiles(id) ON DELETE SET NULL,
  plan_id TEXT REFERENCES plans(id) ON DELETE SET NULL,
  input_json TEXT NOT NULL,
  input_hash TEXT NOT NULL,
  result_json TEXT,
  result_ref TEXT,
  error_json TEXT,
  progress_json TEXT,
  sequence INTEGER NOT NULL UNIQUE,
  terminal_sequence INTEGER,
  created_at_ms INTEGER NOT NULL,
  started_at_ms INTEGER,
  updated_at_ms INTEGER,
  finished_at_ms INTEGER,
  revision INTEGER NOT NULL DEFAULT 1,
  start_intent INTEGER NOT NULL DEFAULT 0 CHECK (start_intent IN (0, 1)),
  stop_intent TEXT CHECK (stop_intent IS NULL OR stop_intent IN ('now', 'afterCombat')),
  recovery_json TEXT,
  trigger_json TEXT
);

CREATE UNIQUE INDEX runs_terminal_sequence ON runs(terminal_sequence) WHERE terminal_sequence IS NOT NULL;
CREATE INDEX runs_state_sequence ON runs(state, sequence);
CREATE INDEX runs_profile_sequence ON runs(profile_id, sequence);
CREATE INDEX runs_plan_sequence ON runs(plan_id, sequence);

CREATE TABLE run_events (
  run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  at_ms INTEGER NOT NULL,
  type TEXT NOT NULL,
  payload_json TEXT,
  PRIMARY KEY (run_id, seq)
);

CREATE TABLE idempotency (
  scope TEXT NOT NULL,
  key TEXT NOT NULL,
  run_id TEXT NOT NULL,
  input_hash TEXT NOT NULL,
  created_at_ms INTEGER NOT NULL,
  PRIMARY KEY (scope, key)
);

CREATE TABLE settings (
  namespace TEXT PRIMARY KEY,
  revision INTEGER NOT NULL DEFAULT 1,
  document_json TEXT NOT NULL,
  updated_at_ms INTEGER NOT NULL
);

CREATE TABLE drop_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  profile_id TEXT NOT NULL,
  business_date TEXT NOT NULL,
  occurred_at_ms INTEGER NOT NULL,
  stage TEXT NOT NULL,
  times INTEGER NOT NULL,
  sanity INTEGER,
  sanity_before INTEGER,
  max_sanity INTEGER,
  medicine INTEGER NOT NULL,
  stone INTEGER NOT NULL,
  source TEXT,
  mode TEXT,
  items_json TEXT NOT NULL,
  record_key TEXT,
  UNIQUE (profile_id, business_date, record_key)
);

CREATE INDEX drop_records_profile_date ON drop_records(profile_id, business_date);
CREATE INDEX drop_records_occurred ON drop_records(profile_id, occurred_at_ms);

CREATE TABLE recognition_snapshots (
  profile_id TEXT NOT NULL,
  kind TEXT NOT NULL,
  captured_at_ms INTEGER NOT NULL,
  payload_json TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  PRIMARY KEY (profile_id, kind)
);

CREATE TABLE copilot_progress (
  profile_id TEXT NOT NULL,
  set_id TEXT NOT NULL,
  entry_key TEXT NOT NULL,
  completed_at_ms INTEGER NOT NULL,
  PRIMARY KEY (profile_id, set_id, entry_key)
);
