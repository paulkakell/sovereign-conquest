ALTER TABLE corporations ADD COLUMN recruitment text NOT NULL DEFAULT 'OPEN'
    CHECK (recruitment IN ('OPEN', 'APPLICATION', 'INVITE'));
ALTER TABLE corp_members ADD CONSTRAINT corp_role_check
    CHECK (role IN ('LEADER', 'OFFICER', 'MEMBER'));
CREATE UNIQUE INDEX corp_one_leader ON corp_members(corp_id) WHERE role = 'LEADER';

CREATE TABLE corp_requests (
    corp_id text NOT NULL REFERENCES corporations(id) ON DELETE CASCADE,
    player_id text NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('INVITE', 'APPLICATION')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (corp_id, player_id, kind)
);
CREATE INDEX corp_requests_player ON corp_requests(player_id);

-- Keep historical IDs after a corporation dissolves or a season resets.
CREATE TABLE corp_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id integer NOT NULL,
    actor_player_id text NOT NULL,
    corp_id text NOT NULL,
    action text NOT NULL,
    subject text NOT NULL,
    detail text NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX corp_audit_corporation ON corp_audit(corp_id, id);

ALTER TABLE planets ADD COLUMN founder_player_id text;
-- Materialize the title mapping before modifying legacy dual-owned planets.
CREATE TABLE planet_title_mappings (
    planet_id bigint PRIMARY KEY,
    sector_id integer NOT NULL,
    prior_player_id text NOT NULL,
    prior_corp_id text NOT NULL,
    decision text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO planet_title_mappings(planet_id, sector_id, prior_player_id, prior_corp_id, decision)
    SELECT id, sector_id, owner_player_id, owner_corp_id, 'CORP'
    FROM planets WHERE owner_player_id IS NOT NULL AND owner_corp_id IS NOT NULL;

UPDATE planets SET founder_player_id=owner_player_id,
    owner_player_id=CASE WHEN owner_corp_id IS NULL THEN owner_player_id END
    WHERE owner_player_id IS NOT NULL;
ALTER TABLE planets ADD CONSTRAINT planet_single_title
    CHECK (owner_player_id IS NULL OR owner_corp_id IS NULL);
