-- Rotate each seed only on a successful job commit. A failed attempt can be
-- retried by another replica with the same draw, including the first run.
CREATE TABLE job_health (
    name text PRIMARY KEY,
    next_seed bigint NOT NULL DEFAULT hashtextextended(gen_random_uuid()::text,0),
    last_success_at timestamptz,
    last_failure_at timestamptz,
    consecutive_failures bigint NOT NULL DEFAULT 0
);
INSERT INTO job_health(name) VALUES
    ('port_regeneration'), ('planet_production'), ('event_generation'), ('protectorate_patrol');

CREATE TABLE job_runs (
    name text NOT NULL,
    deadline timestamptz NOT NULL,
    completed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    draw_seed bigint NOT NULL,
    outcome jsonb NOT NULL,
    PRIMARY KEY (name, deadline)
);
