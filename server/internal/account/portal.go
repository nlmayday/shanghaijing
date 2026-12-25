package account

import (
	"errors"
	"fmt"
	"sort"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
)

// Configuration tables of the pre-login reads (P2-B18; field names are
// drafts, ISS-341).
const (
	// AgreementTable holds the current registration agreement: exactly one
	// active row.
	AgreementTable = "compliance/user_agreement"
	// ServersTable is the login page's server list.
	ServersTable = "liveops/servers"
)

// AgreementRules is the current registration agreement. A registration
// must carry exactly Version (08_operations/03 §7, CN-PRIV-003).
type AgreementRules struct {
	Version     int
	DocumentKey string // copy key of the agreement text (ISS-341)
}

// Validate checks the agreement has a version and a document key.
func (a AgreementRules) Validate() error {
	if a.Version < 1 || a.DocumentKey == "" {
		return fmt.Errorf("account: no current registration agreement (%+v)", a)
	}
	return nil
}

// BindAgreement reads compliance/user_agreement.
func BindAgreement(src bind.Source) (AgreementRules, error) {
	row, err := oneActiveRow(src, AgreementTable)
	if err != nil {
		return AgreementRules{}, err
	}
	v, err := intField(row, "agreement_version")
	if err != nil {
		return AgreementRules{}, err
	}
	key, _ := row["document_key"].(string)
	a := AgreementRules{Version: v, DocumentKey: key}
	return a, a.Validate()
}

// Server statuses (liveops/servers server_status).
const (
	ServerNormal      = "NORMAL"
	ServerBusy        = "BUSY"
	ServerMaintenance = "MAINTENANCE"
	ServerNew         = "NEW"
)

var serverStatuses = map[string]bool{ServerNormal: true, ServerBusy: true, ServerMaintenance: true, ServerNew: true}

// ServerEntry is one configured server of the login page's list.
type ServerEntry struct {
	ID          string
	NameKey     string
	Status      string
	Recommended bool
	SortOrder   int
	// Current: the server this process serves; characters live here, so
	// the signed-in character count belongs to it.
	Current bool
}

// BindServers reads liveops/servers, ordered by sort_order then ID. Exactly
// one active row is the current server.
func BindServers(src bind.Source) ([]ServerEntry, error) {
	rows := src.ActiveRows(ServersTable)
	out := make([]ServerEntry, 0, len(rows))
	current := 0
	for _, row := range rows {
		e, err := serverEntry(row)
		if err != nil {
			return nil, err
		}
		if e.Current {
			current++
		}
		out = append(out, e)
	}
	if current != 1 {
		return nil, fmt.Errorf("account: %s has %d current servers among %d, want exactly 1", ServersTable, current, len(out))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func serverEntry(row map[string]any) (ServerEntry, error) {
	var e ServerEntry
	e.ID, _ = row["id"].(string)
	e.NameKey, _ = row["display_name_key"].(string)
	e.Status, _ = row["server_status"].(string)
	e.Recommended, _ = row["recommended"].(bool)
	e.Current, _ = row["current"].(bool)
	order, err := intField(row, "sort_order")
	if err != nil {
		return ServerEntry{}, err
	}
	e.SortOrder = order
	if e.ID == "" || e.NameKey == "" {
		return ServerEntry{}, errors.New("account: server row without id or display_name_key")
	}
	if !serverStatuses[e.Status] {
		return ServerEntry{}, fmt.Errorf("account: server %s has unknown status %q", e.ID, e.Status)
	}
	return e, nil
}

// Agreement is the current registration agreement (the pre-registration
// read, P2-B18).
func (s *Service) Agreement() AgreementRules { return s.cfg.Agreement }
