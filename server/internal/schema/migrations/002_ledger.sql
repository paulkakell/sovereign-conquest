-- A command, its economic effects and its receipt commit as a unit.
CREATE TABLE domain_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id integer NOT NULL,
    actor_id text NOT NULL,
    kind text NOT NULL,
    object_type text NOT NULL,
    object_id text NOT NULL,
    visibility text NOT NULL DEFAULT 'PRIVATE' CHECK (visibility = 'PRIVATE'),
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX event_history ON domain_events (season_id, actor_id, id);

CREATE TABLE command_receipts (
    season_id integer NOT NULL,
    player_id text NOT NULL,
    request_id text NOT NULL CHECK (request_id ~ '^[A-Za-z0-9_-]{1,96}$'),
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    access_scope text NOT NULL,
    result jsonb NOT NULL,
    event_id bigint REFERENCES domain_events(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (season_id, player_id, request_id)
);

-- Entries retain the account key even if the source row is later deleted.
CREATE TABLE economic_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id integer NOT NULL,
    event_id bigint REFERENCES domain_events(id),
    account_type text NOT NULL,
    account_id text NOT NULL,
    asset text NOT NULL,
    entry_kind text NOT NULL CHECK (entry_kind IN ('OPENING','FAUCET','SINK','TRANSFER')),
    delta bigint NOT NULL CHECK (delta <> 0),
    balance bigint NOT NULL CHECK (balance >= 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX economic_event ON economic_entries (event_id) WHERE event_id IS NOT NULL;
CREATE INDEX economic_account ON economic_entries (account_type, account_id, asset, id);

-- Use one projection for opening balances, later writes and reconciliation.
-- Hull swaps debit the old hull and credit the new one even if no cash changes.
CREATE FUNCTION economic_assets(kind text, item jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT CASE kind
        WHEN 'players' THEN jsonb_build_object(
            'CREDITS',item->'credits', 'ORE',item->'cargo_ore', 'ORGANICS',item->'cargo_organics',
            'EQUIPMENT',item->'cargo_equipment', 'SHIP_' || (item->>'ship_type'),1,
            'UPGRADE_CARGO',item->'ship_cargo_upgrades', 'UPGRADE_TURNS',item->'ship_turn_upgrades')
        WHEN 'corporations' THEN jsonb_build_object('CREDITS',item->'credits')
        WHEN 'ports' THEN jsonb_build_object('ORE',item->'ore_qty','ORGANICS',item->'organics_qty','EQUIPMENT',item->'equipment_qty')
        WHEN 'planets' THEN jsonb_build_object('ORE',item->'storage_ore','ORGANICS',item->'storage_organics',
            'EQUIPMENT',item->'storage_equipment','CITADEL',item->'citadel_level')
        WHEN 'mines' THEN jsonb_build_object('MINES',item->'qty')
    END
$$;

CREATE VIEW economic_balances AS
SELECT account_type, account_id, key AS asset, value::bigint AS balance
FROM (
    SELECT 'players' AS account_type, p.id AS account_id, to_jsonb(p) AS item FROM players p
    UNION ALL SELECT 'corporations', c.id, to_jsonb(c) FROM corporations c
    UNION ALL SELECT 'ports', t.sector_id::text, to_jsonb(t) FROM ports t
    UNION ALL SELECT 'planets', l.id::text, to_jsonb(l) FROM planets l
    UNION ALL SELECT 'mines', m.sector_id::text || ':' || m.owner_player_id, to_jsonb(m) FROM mines m
) accounts, LATERAL jsonb_each_text(economic_assets(account_type, item))
WHERE value::bigint <> 0;

-- Prior transactions are unknown. Record each nonzero holding once.
INSERT INTO economic_entries(season_id, account_type, account_id, asset, entry_kind, delta, balance)
SELECT (SELECT id FROM seasons WHERE active), account_type, account_id, asset, 'OPENING', balance, balance
FROM economic_balances;

CREATE VIEW economic_discrepancies AS
SELECT account_type, account_id, asset, coalesce(balance,0) AS actual, coalesce(expected,0) AS journal
FROM economic_balances FULL JOIN (
    SELECT account_type, account_id, asset, sum(delta) AS expected
    FROM economic_entries GROUP BY account_type, account_id, asset
) j USING (account_type, account_id, asset)
WHERE coalesce(balance,0) <> coalesce(expected,0);

CREATE FUNCTION journal_economic_change() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    before_assets jsonb := '{}';
    after_assets jsonb := '{}';
    item jsonb;
    account text;
    season integer;
    event bigint;
    transfer text;
BEGIN
    IF TG_OP <> 'INSERT' THEN
        item := to_jsonb(OLD);
        before_assets := economic_assets(TG_TABLE_NAME, item);
    END IF;
    IF TG_OP <> 'DELETE' THEN
        item := to_jsonb(NEW);
        after_assets := economic_assets(TG_TABLE_NAME, item);
    END IF;
    IF before_assets = after_assets THEN RETURN NULL; END IF;

    account := CASE TG_TABLE_NAME
        WHEN 'ports' THEN item->>'sector_id'
        WHEN 'mines' THEN (item->>'sector_id') || ':' || (item->>'owner_player_id')
        ELSE item->>'id' END;
    -- A transaction-local cache also covers background jobs and bulk resets.
    season := nullif(current_setting('sc.journal_season', true),'')::integer;
    IF season IS NULL THEN
        SELECT id INTO STRICT season FROM seasons WHERE active;
        PERFORM set_config('sc.journal_season',season::text,true);
    END IF;
    event := nullif(current_setting('sc.event_id',true),'')::bigint;
    transfer := current_setting('sc.transfer_asset',true);

    INSERT INTO economic_entries(season_id,event_id,account_type,account_id,asset,entry_kind,delta,balance)
    SELECT season, event, TG_TABLE_NAME, account, key,
        CASE WHEN key = transfer THEN 'TRANSFER'
             WHEN balance > previous THEN 'FAUCET' ELSE 'SINK' END,
        balance - previous, balance
    FROM (
        SELECT key, coalesce((before_assets->>key)::bigint,0) AS previous,
            coalesce((after_assets->>key)::bigint,0) AS balance
        FROM jsonb_object_keys(before_assets || after_assets) AS key
    ) changes WHERE balance <> previous;
    RETURN NULL;
END $$;

-- Skip row serialization for updates to unrelated fields and no-op ticks.
CREATE TRIGGER player_journal AFTER INSERT OR DELETE ON players FOR EACH ROW EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER player_change_journal AFTER UPDATE ON players FOR EACH ROW WHEN (
    (OLD.credits,OLD.cargo_ore,OLD.cargo_organics,OLD.cargo_equipment,OLD.ship_type,OLD.ship_cargo_upgrades,OLD.ship_turn_upgrades)
    IS DISTINCT FROM
    (NEW.credits,NEW.cargo_ore,NEW.cargo_organics,NEW.cargo_equipment,NEW.ship_type,NEW.ship_cargo_upgrades,NEW.ship_turn_upgrades)
) EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER corporation_journal AFTER INSERT OR UPDATE OF credits OR DELETE ON corporations FOR EACH ROW EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER mine_journal AFTER INSERT OR UPDATE OF qty OR DELETE ON mines FOR EACH ROW EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER port_journal AFTER INSERT OR DELETE ON ports FOR EACH ROW EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER port_change_journal AFTER UPDATE ON ports FOR EACH ROW WHEN (
    (OLD.ore_qty,OLD.organics_qty,OLD.equipment_qty) IS DISTINCT FROM (NEW.ore_qty,NEW.organics_qty,NEW.equipment_qty)
) EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER planet_journal AFTER INSERT OR DELETE ON planets FOR EACH ROW EXECUTE FUNCTION journal_economic_change();
CREATE TRIGGER planet_change_journal AFTER UPDATE ON planets FOR EACH ROW WHEN (
    (OLD.storage_ore,OLD.storage_organics,OLD.storage_equipment,OLD.citadel_level)
    IS DISTINCT FROM (NEW.storage_ore,NEW.storage_organics,NEW.storage_equipment,NEW.citadel_level)
) EXECUTE FUNCTION journal_economic_change();

-- Detect departures, rejoining the same organization and role changes.
CREATE FUNCTION receipt_scope(pilot text) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT jsonb_build_array(u.is_admin,u.session_version,m.corp_id,m.role,extract(epoch FROM m.joined_at))::text
    FROM players p JOIN users u ON u.id=p.user_id
    LEFT JOIN corp_members m ON m.player_id=p.id WHERE p.id=pilot
$$;
