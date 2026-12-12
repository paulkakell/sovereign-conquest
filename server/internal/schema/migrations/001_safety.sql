-- Validate legacy installations before applying constraints. Avoid automatic
-- balance, identity or inventory repairs that could destroy earned assets.
DO $$
BEGIN
    IF (SELECT count(*) FROM seasons WHERE active) <> 1 THEN
        RAISE EXCEPTION 'Expected exactly one active season. Review seasons before migration.';
    END IF;
    IF EXISTS (SELECT user_id FROM players GROUP BY user_id HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'Multiple pilots share an account. Review players.user_id before migration.';
    END IF;
    IF EXISTS (SELECT FROM players WHERE credits < 0 OR LEAST(cargo_ore, cargo_organics, cargo_equipment, turns) < 0
            OR cargo_ore::bigint + cargo_organics + cargo_equipment > cargo_max OR turns > turns_max
            OR ship_type NOT IN ('SCOUT','TRADER','FREIGHTER','INTERCEPTOR')
            OR ship_cargo_upgrades NOT BETWEEN 0 AND 20 OR ship_turn_upgrades NOT BETWEEN 0 AND 10)
        OR EXISTS (SELECT FROM corporations WHERE credits < 0) THEN
        RAISE EXCEPTION 'Review negative balances, ship types, upgrades, and cargo or turn limits before migration.';
    END IF;
    IF EXISTS (SELECT FROM corp_members WHERE role NOT IN ('LEADER','OFFICER','MEMBER')) THEN
        RAISE EXCEPTION 'Review unknown corporation roles before migration.';
    END IF;
END $$;
CREATE UNIQUE INDEX one_active_season ON seasons (active) WHERE active;
CREATE UNIQUE INDEX one_player_per_account ON players(user_id);
CREATE TABLE universe_generation (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    seed bigint,
    sector_count integer NOT NULL CHECK (sector_count > 0),
    warp_count bigint NOT NULL,
    port_count integer NOT NULL,
    planet_count integer NOT NULL,
    completed_at timestamptz NOT NULL DEFAULT now()
);
