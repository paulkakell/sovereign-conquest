package api

import (
	"net/http"
	"sovereignconquest/internal/game"
	"strconv"
	"time"
)

type mapSector struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Protected bool   `json:"is_protectorate"`
	Warps     []int  `json:"warps"`
	Port      bool   `json:"has_port"`
	Planet    bool   `json:"has_planet"`
}

func (s *Server) handlePlayerMap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "private, no-store")
	pid := mustPlayerID(ctx)
	var after int64
	var err error
	params := r.URL.Query()
	if params.Has("after") {
		after, err = strconv.ParseInt(params.Get("after"), 10, 32)
	}
	if err != nil || after < 0 || len(params) > 1 || (len(params) == 1 && !params.Has("after")) || len(params["after"]) > 1 {
		writeError(w, 400, "expected a single nonnegative after cursor")
		return
	}
	// Only previously discovered sectors and links between them belong on the map.
	// An administrator using this route sees their own discoveries too.
	rows, err := s.Pool.Query(ctx, `
 WITH pilot AS (SELECT sector_id FROM players WHERE id=$1),
 known AS (
  SELECT sector_id FROM player_discoveries WHERE player_id=$1
  UNION SELECT sector_id FROM pilot
 ), page AS (
  SELECT s.id,s.name,s.is_protectorate FROM sectors s JOIN known k ON k.sector_id=s.id
  WHERE s.id>$2 ORDER BY s.id LIMIT 501
 )
 SELECT p.sector_id,m.id,m.name,m.is_protectorate,
  ARRAY(SELECT w.to_sector FROM warps w JOIN known k ON k.sector_id=w.to_sector
        WHERE w.from_sector=m.id ORDER BY w.to_sector),
  EXISTS(SELECT FROM ports WHERE sector_id=m.id),
  EXISTS(SELECT FROM planets WHERE sector_id=m.id)
 FROM pilot p LEFT JOIN page m ON true ORDER BY m.id`, pid, after)
	if err != nil {
		writeError(w, 500, "map unavailable")
		return
	}
	defer rows.Close()
	resp := struct {
		OK      bool        `json:"ok"`
		Current int         `json:"current_sector"`
		Sectors []mapSector `json:"sectors"`
		Next    int         `json:"next_after,omitempty"`
	}{OK: true, Sectors: []mapSector{}}
	for rows.Next() {
		var x mapSector
		var id *int
		var name *string
		var prot *bool
		if err = rows.Scan(&resp.Current, &id, &name, &prot, &x.Warps, &x.Port, &x.Planet); err != nil {
			writeError(w, 500, "map unavailable")
			return
		}
		if id == nil {
			continue
		}
		if len(resp.Sectors) == 500 {
			resp.Next = resp.Sectors[499].ID
			continue
		}
		x.ID, x.Name, x.Protected = *id, *name, *prot
		resp.Sectors = append(resp.Sectors, x)
	}
	if rows.Err() != nil || resp.Current == 0 {
		writeError(w, 500, "map unavailable")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var cmd game.CommandRequest
	if !decodeAdminJSON(w, r, &cmd) {
		return
	}
	result, err := game.PreviewCommand(r.Context(), s.Pool, mustPlayerID(r.Context()), cmd, s.Cfg.TurnRegenSeconds)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "preview unavailable")
		return
	}
	if !result.OK {
		writeJSON(w, http.StatusBadRequest, result)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type jobStatus struct {
	Name        string     `json:"name"`
	Interval    int        `json:"interval_seconds"`
	Enabled     bool       `json:"enabled"`
	Next        *time.Time `json:"next_due_at,omitempty"`
	Last        *time.Time `json:"last_success_at,omitempty"`
	Lag         int64      `json:"lag_seconds"`
	Failures    int64      `json:"consecutive_failures"`
	LastFailure *time.Time `json:"last_failure_at,omitempty"`
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	rows, err := s.Pool.Query(r.Context(), `
 WITH desired(name, seconds, minimum) AS (VALUES
 ('port_regeneration',$1::bigint,5),('planet_production',$2::bigint,5),
 ('event_generation',$3::bigint,10),('protectorate_patrol',$4::bigint,10))
 SELECT d.name,CASE WHEN seconds>0 THEN greatest(minimum,seconds) ELSE 0 END,seconds>0,
 j.next_due_at,h.last_success_at,CASE WHEN seconds>0 THEN greatest(0,floor(extract(epoch from clock_timestamp()-j.next_due_at)))::bigint ELSE 0 END,
 coalesce(h.consecutive_failures,0),h.last_failure_at
 FROM desired d LEFT JOIN scheduled_jobs j ON j.name=d.name LEFT JOIN job_health h ON h.name=d.name ORDER BY d.name`,
		s.Cfg.PortTickSeconds, s.Cfg.PlanetTickSeconds, s.Cfg.EventTickSeconds, s.Cfg.ProtectorateTickSeconds)
	if err != nil {
		writeError(w, 500, "job information unavailable")
		return
	}
	defer rows.Close()
	jobs := make([]jobStatus, 0, 4)
	for rows.Next() {
		var j jobStatus
		if err = rows.Scan(&j.Name, &j.Interval, &j.Enabled, &j.Next, &j.Last, &j.Lag, &j.Failures, &j.LastFailure); err != nil {
			writeError(w, 500, "job information unavailable")
			return
		}
		jobs = append(jobs, j)
	}
	if rows.Err() != nil {
		writeError(w, 500, "job information unavailable")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "jobs": jobs})
}
