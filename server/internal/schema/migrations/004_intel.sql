CREATE TABLE turn_rules (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    base_turns integer NOT NULL CHECK (base_turns BETWEEN 100 AND 720),
    revision bigint NOT NULL DEFAULT 1,
    changed_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO turn_rules(base_turns) VALUES (100);

-- Existing snapshots are private and keep their original timestamps.
ALTER TABLE player_sector_intel ADD COLUMN season_id integer REFERENCES seasons(id);
ALTER TABLE player_sector_intel ADD COLUMN risk text NOT NULL DEFAULT 'unverified';
UPDATE player_sector_intel AS i SET season_id=p.season_id FROM players p WHERE p.id=i.player_id;
ALTER TABLE player_sector_intel ALTER COLUMN season_id SET NOT NULL;

-- Keep old insert statements valid during a rollback.
CREATE FUNCTION sc_intel_season() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    SELECT season_id INTO NEW.season_id FROM players WHERE id=NEW.player_id;
    RETURN NEW;
END $$;
CREATE TRIGGER sc_intel_season BEFORE INSERT ON player_sector_intel
    FOR EACH ROW WHEN (NEW.season_id IS NULL) EXECUTE FUNCTION sc_intel_season();

-- A share contains the selected observation at its original time. A later
-- private scan must never overwrite it. Departure withdraws all source shares.
CREATE TABLE intel_shares (
    corp_id text NOT NULL,
    player_id text NOT NULL,
    sector_id integer NOT NULL,
    snapshot jsonb NOT NULL,
    shared_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, sector_id),
    FOREIGN KEY (player_id, sector_id) REFERENCES player_sector_intel(player_id, sector_id) ON DELETE CASCADE,
    FOREIGN KEY (corp_id, player_id) REFERENCES corp_members(corp_id, player_id) ON DELETE CASCADE
);
CREATE INDEX intel_shares_by_corporation ON intel_shares(corp_id, sector_id);
