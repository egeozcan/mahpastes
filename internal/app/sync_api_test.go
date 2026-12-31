package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestSyncRoutesScopeAndRoleEnforcement(t *testing.T) {
	h := newShareAPIHarness(t)
	public := h.tag("public")
	work := h.tag("work")

	adminKey := h.key("admin", 0)
	viewerKey := h.key("viewer", 0)
	editorKey := h.key("editor", 0)
	scopedAdmin := h.key("admin", public)
	scopedViewer := h.key("viewer", public)

	// Admin starts two-way sync via REST API.
	rec := h.do(http.MethodPost, "/api/v1/sync/start", adminKey, fmt.Sprintf(`{"tag_id":%d}`, work))
	if rec.Code != http.StatusCreated {
		t.Fatalf("admin POST /api/v1/sync/start: code=%d body=%q", rec.Code, rec.Body.String())
	}
	var created SyncInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode SyncInfo: %v", err)
	}
	if !strings.HasPrefix(created.InviteString, SyncStringPrefix) {
		t.Fatalf("expected mp-sync:v1: invite string, got %q", created.InviteString)
	}

	// Admin GET /api/v1/share sees syncs with invite_string intact.
	rec = h.do(http.MethodGet, "/api/v1/share", adminKey, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), SyncStringPrefix) {
		t.Fatalf("admin GET /api/v1/share: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Viewer and editor see syncs with invite_string redacted.
	for name, k := range map[string]string{"viewer": viewerKey, "editor": editorKey} {
		rec = h.do(http.MethodGet, "/api/v1/share", k, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s GET /api/v1/share: code=%d", name, rec.Code)
		}
		if strings.Contains(rec.Body.String(), SyncStringPrefix) {
			t.Errorf("%s GET /api/v1/share leaked invite_string: %q", name, rec.Body.String())
		}
		var status struct {
			Syncs []SyncInfo `json:"syncs"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil || len(status.Syncs) != 1 {
			t.Fatalf("%s expected 1 sync in status, got %q", name, rec.Body.String())
		}
		if status.Syncs[0].InviteString != "" {
			t.Errorf("%s expected empty invite_string, got %q", name, status.Syncs[0].InviteString)
		}
	}

	// Viewer can read sync logs, cannot mutate.
	rec = h.do(http.MethodGet, fmt.Sprintf("/api/v1/sync/%d/logs", created.ID), viewerKey, "")
	if rec.Code != http.StatusOK {
		t.Errorf("viewer GET sync logs: code=%d", rec.Code)
	}
	for _, r := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/sync/start", fmt.Sprintf(`{"tag_id":%d}`, public)},
		{http.MethodPost, "/api/v1/sync/join", `{"invite_string":"mp-sync:v1:AAAA","local_tag_name":"x"}`},
		{http.MethodPost, "/api/v1/sync/join-direct", `{"invite_string":"mp-sync:v1:AAAA","local_tag_name":"x"}`},
		{http.MethodPost, "/api/v1/sync/test-join", `{"invite_string":"mp-sync:v1:AAAA"}`},
		{http.MethodPut, fmt.Sprintf("/api/v1/sync/%d/pause", created.ID), "{}"},
		{http.MethodDelete, fmt.Sprintf("/api/v1/sync/%d/pause", created.ID), ""},
		{http.MethodPost, fmt.Sprintf("/api/v1/sync/%d/reconnect", created.ID), "{}"},
		{http.MethodDelete, fmt.Sprintf("/api/v1/sync/%d", created.ID), ""},
	} {
		for kname, k := range map[string]string{"editor": editorKey, "scopedAdmin": scopedAdmin, "scopedViewer": scopedViewer} {
			rr := h.do(r.method, r.path, k, r.body)
			if rr.Code != http.StatusForbidden {
				t.Errorf("%s %s %s: code=%d want 403 (body=%q)", kname, r.method, r.path, rr.Code, rr.Body.String())
			}
		}
	}

	// Scoped viewer/admin cannot read sync logs either.
	for _, k := range []string{scopedViewer, scopedAdmin} {
		rr := h.do(http.MethodGet, fmt.Sprintf("/api/v1/sync/%d/logs", created.ID), k, "")
		if rr.Code != http.StatusForbidden {
			t.Errorf("scoped GET sync logs: code=%d want 403", rr.Code)
		}
	}

	// Admin pause / resume / reconnect / stop succeed.
	for _, r := range []struct{ method, path, body string }{
		{http.MethodPut, fmt.Sprintf("/api/v1/sync/%d/pause", created.ID), "{}"},
		{http.MethodDelete, fmt.Sprintf("/api/v1/sync/%d/pause", created.ID), ""},
		{http.MethodPost, fmt.Sprintf("/api/v1/sync/%d/reconnect", created.ID), "{}"},
		{http.MethodDelete, fmt.Sprintf("/api/v1/sync/%d", created.ID), ""},
	} {
		rr := h.do(r.method, r.path, adminKey, r.body)
		if rr.Code != http.StatusNoContent {
			t.Errorf("admin %s %s: code=%d body=%q", r.method, r.path, rr.Code, rr.Body.String())
		}
	}
}
