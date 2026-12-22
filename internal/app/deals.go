package app

import (
	"errors"
	"os"
	"sort"
	"strings"

	"preferans/internal/game"
	"preferans/locales"
)

type commandOrigin struct {
	Source string
	Model  string
	Why    string
	Search *game.SearchStats
}

type DealInfo struct {
	ID         string   `json:"id"`
	Table      string   `json:"table,omitempty"`
	TableName  string   `json:"tableName,omitempty"`
	Round      int      `json:"round"`
	Names      []string `json:"names"`
	CreatedAt  int64    `json:"createdAt,omitempty"`  // milliseconds
	FinishedAt int64    `json:"finishedAt,omitempty"` // milliseconds
	Complete   bool     `json:"complete"`
	Events     int      `json:"events"`
	Code       string   `json:"code,omitempty"`
	Remote     bool     `json:"remote,omitempty"`
}

// dealTableName returns the human name of the table a deal was played at:
// in both local and room tables it is the host's name in seat 0. The table ID
// stays in Table only as an internal pool key and is never shown to the user.
func dealTableName(rec *game.DealRecord) string {
	if rec == nil {
		return ""
	}
	for _, p := range rec.Players {
		if p.Seat == 0 {
			if name := strings.TrimSpace(p.Name); name != "" {
				return name
			}
		}
	}
	if len(rec.Players) > 0 {
		if name := strings.TrimSpace(rec.Players[0].Name); name != "" {
			return name
		}
	}
	if rec.Start.State != nil && len(rec.Start.State.Players) > 0 {
		return strings.TrimSpace(rec.Start.State.Players[0].Name)
	}
	return ""
}

func dealInfo(rec *game.DealRecord) DealInfo {
	info := DealInfo{ID: rec.ID, Table: rec.Table, TableName: dealTableName(rec), Round: rec.Round, CreatedAt: rec.CreatedAt, FinishedAt: rec.FinishedAt, Complete: rec.Complete, Events: len(rec.Events)}
	for _, p := range rec.Players {
		info.Names = append(info.Names, p.Name)
	}
	return info
}

func (a *App) dealInfoLocked(rec *game.DealRecord) DealInfo {
	info := dealInfo(rec)
	info.Code = a.dealCodes[rec.ID]
	return info
}

func (a *App) dealSaveMode() string {
	if a.appearance.DealSaveMode == "" {
		return "all"
	}
	return a.appearance.DealSaveMode
}

func (a *App) dealLimit() int {
	if a.appearance.DealLimit <= 0 {
		return 500
	}
	return a.appearance.DealLimit
}

func (a *App) saveDealLocked(rec *game.DealRecord) error {
	if rec == nil {
		return locales.Errorf("go.internal.app.deals.text001")
	}
	if err := a.deals.Save(rec.ID, rec); err != nil {
		return err
	}
	a.trimDealsLocked()
	return nil
}

func (a *App) trimDealsLocked() {
	limit := a.dealLimit()
	ids, err := a.deals.IDs()
	if err != nil || len(ids) <= limit {
		return
	}
	records := make([]*game.DealRecord, 0, len(ids))
	for _, id := range ids {
		var rec game.DealRecord
		if a.deals.Load(id, &rec) != nil {
			continue
		}
		records = append(records, &rec)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].FinishedAt != records[j].FinishedAt {
			return records[i].FinishedAt < records[j].FinishedAt
		}
		if records[i].CreatedAt != records[j].CreatedAt {
			return records[i].CreatedAt < records[j].CreatedAt
		}
		return records[i].ID < records[j].ID
	})
	remove := len(records) - limit
	for _, rec := range records {
		if remove <= 0 {
			break
		}
		if a.deals.Delete(rec.ID) == nil {
			remove--
		}
	}
}

// DealSave stores the last finished deal of the current party locally. In
// manual mode it is called by the summary-screen button; in all mode the same
// store is written automatically when the deal finishes.
func (a *App) DealSave() (*DealInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.saved.Deal
	if rec == nil || !rec.Complete {
		return nil, locales.Errorf("go.internal.app.deals.text001")
	}
	if err := a.saveDealLocked(rec); err != nil {
		return nil, err
	}
	a.maybeAutoUploadLocked(rec)
	info := a.dealInfoLocked(rec)
	return &info, nil
}

func (a *App) DealList() ([]DealInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ids, err := a.deals.IDs()
	if err != nil {
		return nil, err
	}
	out := make([]DealInfo, 0, len(ids))
	for _, id := range ids {
		var rec game.DealRecord
		if a.deals.Load(id, &rec) != nil {
			continue
		}
		out = append(out, a.dealInfoLocked(&rec))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FinishedAt != out[j].FinishedAt {
			return out[i].FinishedAt > out[j].FinishedAt
		}
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (a *App) DealGet(id string) (*game.DealRecord, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var rec game.DealRecord
	if err := a.deals.Load(id, &rec); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, locales.Errorf("go.internal.app.deals.text002")
		}
		return nil, err
	}
	if rec.Version != game.DealVersion || rec.Start.State == nil {
		return nil, locales.Errorf("go.internal.app.deals.text002")
	}
	return &rec, nil
}

func (a *App) DealDelete(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.deals.Delete(id)
}
