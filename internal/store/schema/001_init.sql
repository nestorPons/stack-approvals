-- Esquema inicial de stack-approvals.
-- Reglas:
--   * Los payloads se guardan tal cual se aprobaron; el hash permite detectar
--     cualquier sustitución posterior.
--   * audit_events es append-only y encadenado por hash.
--   * Los tokens se guardan hasheados (sha256 con prefijo de dominio).

CREATE TABLE IF NOT EXISTS proposals (
    id             TEXT PRIMARY KEY,
    created_at     TEXT NOT NULL,
    expires_at     TEXT NOT NULL,
    agent          TEXT NOT NULL,
    run_id         TEXT NOT NULL DEFAULT '',
    action         TEXT NOT NULL,
    target         TEXT NOT NULL DEFAULT '',
    summary        TEXT NOT NULL,
    payload_json   TEXT NOT NULL,
    payload_hash   TEXT NOT NULL,
    preview        TEXT NOT NULL DEFAULT '',
    risk           TEXT NOT NULL,
    cost_cents     INTEGER NOT NULL DEFAULT 0,
    status         TEXT NOT NULL,
    metadata_json  TEXT NOT NULL DEFAULT '{}'
);

CREATE INDEX IF NOT EXISTS proposals_status_created
    ON proposals (status, created_at);

CREATE INDEX IF NOT EXISTS proposals_run
    ON proposals (run_id);

CREATE TABLE IF NOT EXISTS decisions (
    id          TEXT PRIMARY KEY,
    proposal_id TEXT NOT NULL REFERENCES proposals (id),
    approver    TEXT NOT NULL,
    decision    TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    channel     TEXT NOT NULL,
    created_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS decisions_proposal
    ON decisions (proposal_id);

CREATE TABLE IF NOT EXISTS tokens (
    id           TEXT PRIMARY KEY,
    proposal_id  TEXT NOT NULL UNIQUE REFERENCES proposals (id),
    payload_hash TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    issued_at    TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    used_at      TEXT
);

CREATE TABLE IF NOT EXISTS executions (
    id          TEXT PRIMARY KEY,
    proposal_id TEXT NOT NULL REFERENCES proposals (id),
    token_id    TEXT NOT NULL REFERENCES tokens (id),
    started_at  TEXT NOT NULL,
    finished_at TEXT,
    outcome     TEXT NOT NULL DEFAULT '',
    detail      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS audit_events (
    seq          INTEGER PRIMARY KEY AUTOINCREMENT,
    at           TEXT NOT NULL,
    kind         TEXT NOT NULL,
    actor        TEXT NOT NULL,
    proposal_id  TEXT NOT NULL DEFAULT '',
    payload_hash TEXT NOT NULL DEFAULT '',
    prev_hash    TEXT NOT NULL,
    hash         TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS audit_events_proposal
    ON audit_events (proposal_id);
