package account

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
)

// rowsSource is a bind.Source over fixed rows.
type rowsSource struct{ rows map[string][]map[string]any }

func (s rowsSource) Hash() string { return "h" }
func (s rowsSource) Tables() []string {
	var out []string
	for t := range s.rows {
		out = append(out, t)
	}
	return out
}
func (s rowsSource) ActiveRows(t string) []map[string]any      { return s.rows[t] }
func (s rowsSource) ParamSet(string) (gamedata.ParamSet, bool) { return gamedata.ParamSet{}, false }

func serverRow(id, status string, rec bool, order int64, current bool) map[string]any {
	return map[string]any{"id": id, "display_name_key": "loc.server." + id + ".name", "server_status": status,
		"recommended": rec, "sort_order": order, "current": current}
}

// BindServers lists the configured servers by sort_order (then ID); the
// status and recommendation come from the rows; exactly one row is the
// current server.
func TestBindServersOrderAndFields(t *testing.T) {
	src := rowsSource{rows: map[string][]map[string]any{ServersTable: {
		serverRow("b", "BUSY", false, 2, false), serverRow("a", "MAINTENANCE", false, 2, false),
		serverRow("c", "NORMAL", true, 1, true),
	}}}
	got, err := BindServers(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []ServerEntry{
		{ID: "c", NameKey: "loc.server.c.name", Status: ServerNormal, Recommended: true, SortOrder: 1, Current: true},
		{ID: "a", NameKey: "loc.server.a.name", Status: ServerMaintenance, SortOrder: 2},
		{ID: "b", NameKey: "loc.server.b.name", Status: ServerBusy, SortOrder: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("servers %+v", got)
	}
}

func TestBindServersRefusesBadTables(t *testing.T) {
	cases := map[string][]map[string]any{
		"empty":          nil,
		"no current":     {serverRow("a", "NORMAL", true, 1, false)},
		"two current":    {serverRow("a", "NORMAL", true, 1, true), serverRow("b", "NEW", false, 2, true)},
		"unknown status": {serverRow("a", "FULL", true, 1, true)},
	}
	for name, rows := range cases {
		if _, err := BindServers(rowsSource{rows: map[string][]map[string]any{ServersTable: rows}}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestBindAgreementNeedsOneRow(t *testing.T) {
	row := map[string]any{"id": "v2", "agreement_version": int64(2), "document_key": "loc.agreement.v2.body"}
	got, err := BindAgreement(rowsSource{rows: map[string][]map[string]any{AgreementTable: {row}}})
	if err != nil || got != (AgreementRules{Version: 2, DocumentKey: "loc.agreement.v2.body"}) {
		t.Errorf("agreement %+v %v", got, err)
	}
	_, err = BindAgreement(rowsSource{rows: map[string][]map[string]any{AgreementTable: {row, row}}})
	if err == nil || !strings.Contains(err.Error(), "active rows") {
		t.Errorf("two rows: %v", err)
	}
}
