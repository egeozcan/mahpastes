package mobilecore

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func apiReq(t *testing.T, res StartResult, method, path string, body io.Reader, contentType string) (*http.Response, []byte) {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d%s", res.Port, path)
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, path, err)
	}
	req.Header.Set("Authorization", "Bearer "+res.Token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body %s %s: %v", method, path, err)
	}
	return resp, data
}

func uploadTextClip(t *testing.T, res StartResult, filename, text string) int64 {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	h.Set("Content-Type", "text/plain; charset=utf-8")
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("create multipart part: %v", err)
	}
	_, _ = part.Write([]byte(text))
	_ = mw.Close()

	resp, data := apiReq(t, res, http.MethodPost, "/api/v1/clips", &buf, mw.FormDataContentType())
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("upload clip status=%d body=%s", resp.StatusCode, string(data))
	}
	var clip struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(data, &clip); err != nil {
		t.Fatalf("unmarshal clip: %v", err)
	}
	return clip.ID
}

func TestEngineLifecycleAndClipPreview(t *testing.T) {
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")

	eng := NewEngine()
	res, err := eng.Start(t.TempDir())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	if res.Port <= 0 || res.Token == "" || res.PeerID == "" {
		t.Fatalf("unexpected StartResult: %+v", res)
	}

	// Idempotent start returns same result.
	res2, err := eng.Start(res.DataDir)
	if err != nil {
		t.Fatalf("second Start: %v", err)
	}
	if res2.Port != res.Port || res2.Token != res.Token {
		t.Fatalf("expected idempotent StartResult, got %+v vs %+v", res2, res)
	}

	// Create tag and upload clip.
	resp, data := apiReq(t, res, http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"mobile/notes"}`), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create tag status=%d body=%s", resp.StatusCode, string(data))
	}
	var tag struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(data, &tag)

	clipID := uploadTextClip(t, res, "hello.txt", "hello from android core")

	resp, data = apiReq(t, res, http.MethodPut, fmt.Sprintf("/api/v1/clips/%d/tags/%d", clipID, tag.ID), nil, "")
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("add tag status=%d body=%s", resp.StatusCode, string(data))
	}

	// List clips with sort param to ensure Preview is populated for mobile cards.
	resp, data = apiReq(t, res, http.MethodGet, "/api/v1/clips?sort=created_at&dir=desc&limit=50", nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list clips status=%d body=%s", resp.StatusCode, string(data))
	}
	var list struct {
		Clips []struct {
			ID       int64  `json:"id"`
			Filename string `json:"filename"`
			Preview  string `json:"preview"`
			Tags     []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"clips"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("unmarshal clip list: %v", err)
	}
	if len(list.Clips) != 1 {
		t.Fatalf("expected 1 clip, got %d", len(list.Clips))
	}
	if list.Clips[0].Preview != "hello from android core" {
		t.Fatalf("expected preview text, got %q", list.Clips[0].Preview)
	}
	if len(list.Clips[0].Tags) != 1 || list.Clips[0].Tags[0].Name != "mobile/notes" {
		t.Fatalf("expected tag mobile/notes, got %+v", list.Clips[0].Tags)
	}

	// NotifyNetworkChanged must be safe to call when no syncs are active.
	eng.NotifyNetworkChanged()
}

func TestEngineTwoWaySyncBetweenPeers(t *testing.T) {
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")

	desktop := NewEngine()
	dRes, err := desktop.Start(t.TempDir())
	if err != nil {
		t.Fatalf("start desktop: %v", err)
	}
	defer func() { _ = desktop.Stop() }()

	android := NewEngine()
	aRes, err := android.Start(t.TempDir())
	if err != nil {
		t.Fatalf("start android: %v", err)
	}
	defer func() { _ = android.Stop() }()

	// Desktop creates a tag, adds a paste, and starts two-way sync.
	resp, data := apiReq(t, dRes, http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"shared"}`), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("desktop create tag: %d %s", resp.StatusCode, string(data))
	}
	var dTag struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(data, &dTag)

	dClipID := uploadTextClip(t, dRes, "from-desktop.txt", "paste created on desktop")
	resp, data = apiReq(t, dRes, http.MethodPut, fmt.Sprintf("/api/v1/clips/%d/tags/%d", dClipID, dTag.ID), nil, "")
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop tag clip: %d %s", resp.StatusCode, string(data))
	}

	resp, data = apiReq(t, dRes, http.MethodPost, "/api/v1/sync/start", bytes.NewBufferString(fmt.Sprintf(`{"tag_id":%d}`, dTag.ID)), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("desktop start sync: %d %s", resp.StatusCode, string(data))
	}
	var syncInfo struct {
		InviteString string `json:"invite_string"`
	}
	_ = json.Unmarshal(data, &syncInfo)
	if syncInfo.InviteString == "" {
		t.Fatalf("empty invite_string")
	}

	// Android joins via invite string (like scanning desktop's QR code) into local tag "phone-sync".
	joinBody, _ := json.Marshal(map[string]string{
		"invite_string":  syncInfo.InviteString,
		"local_tag_name": "phone-sync",
	})
	resp, data = apiReq(t, aRes, http.MethodPost, "/api/v1/sync/join-direct", bytes.NewReader(joinBody), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("android join sync: %d %s", resp.StatusCode, string(data))
	}

	// Poll until Android receives Desktop's clip (over local mDNS).
	waitForClip := func(target StartResult, wantFilename string) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			r, b := apiReq(t, target, http.MethodGet, "/api/v1/clips?sort=created_at&dir=desc&limit=50", nil, "")
			if r.StatusCode == http.StatusOK {
				var list struct {
					Clips []struct {
						Filename string `json:"filename"`
					} `json:"clips"`
				}
				_ = json.Unmarshal(b, &list)
				for _, c := range list.Clips {
					if c.Filename == wantFilename {
						return
					}
				}
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for clip %q", wantFilename)
	}

	waitForClip(aRes, "from-desktop.txt")

	// Android saves a new paste and tags it with "phone-sync" -> syncs back to Desktop!
	resp, data = apiReq(t, aRes, http.MethodGet, "/api/v1/tags", nil, "")
	var aTags []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	_ = json.Unmarshal(data, &aTags)
	var phoneSyncTagID int64
	for _, tg := range aTags {
		if tg.Name == "phone-sync" {
			phoneSyncTagID = tg.ID
		}
	}
	if phoneSyncTagID == 0 {
		t.Fatalf("android phone-sync tag not found: %+v", aTags)
	}

	aClipID := uploadTextClip(t, aRes, "from-android.txt", "paste created on android")
	resp, data = apiReq(t, aRes, http.MethodPut, fmt.Sprintf("/api/v1/clips/%d/tags/%d", aClipID, phoneSyncTagID), nil, "")
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("android tag clip: %d %s", resp.StatusCode, string(data))
	}

	waitForClip(dRes, "from-android.txt")
}

func TestEngineTextEndpointAndOptimisticConflict(t *testing.T) {
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")

	eng := NewEngine()
	res, err := eng.Start(t.TempDir())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	if !res.P2PEnabled {
		t.Fatalf("expected P2PEnabled=true")
	}

	clipID := uploadTextClip(t, res, "unicode.txt", "hello 🌍 日本語")

	// GET /api/v1/clips/{id}/text returns JSON with base64 data + content_hash.
	resp, data := apiReq(t, res, http.MethodGet, fmt.Sprintf("/api/v1/clips/%d/text", clipID), nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get text status=%d body=%s", resp.StatusCode, string(data))
	}
	var textResp struct {
		Data         string `json:"data"`
		ValidUTF8    bool   `json:"valid_utf8"`
		DataEncoding string `json:"data_encoding"`
		ContentHash  string `json:"content_hash"`
	}
	if err := json.Unmarshal(data, &textResp); err != nil {
		t.Fatalf("unmarshal text response: %v", err)
	}
	if !textResp.ValidUTF8 || textResp.DataEncoding != "base64" || textResp.ContentHash == "" {
		t.Fatalf("unexpected text metadata: %+v", textResp)
	}
	decoded, err := base64.StdEncoding.DecodeString(textResp.Data)
	if err != nil || string(decoded) != "hello 🌍 日本語" {
		t.Fatalf("decoded=%q err=%v", string(decoded), err)
	}

	// Rename the clip concurrently, then do a content-only update (empty filename)
	// with matching expected_content_hash: the concurrent rename must be preserved!
	resp, data = apiReq(t, res, http.MethodPatch, fmt.Sprintf("/api/v1/clips/%d", clipID), bytes.NewBufferString(`{"filename":"renamed-remotely.txt"}`), "application/json")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("rename status=%d body=%s", resp.StatusCode, string(data))
	}

	updateBody, _ := json.Marshal(map[string]string{
		"content_type":          "text/plain",
		"data":                  base64.StdEncoding.EncodeToString([]byte("updated v2")),
		"filename":              "",
		"expected_content_hash": textResp.ContentHash,
	})
	resp, data = apiReq(t, res, http.MethodPut, fmt.Sprintf("/api/v1/clips/%d/data", clipID), bytes.NewReader(updateBody), "application/json")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on matching hash, got %d %s", resp.StatusCode, string(data))
	}
	resp, data = apiReq(t, res, http.MethodGet, fmt.Sprintf("/api/v1/clips/%d", clipID), nil, "")
	var updatedClip struct {
		Filename string `json:"filename"`
	}
	_ = json.Unmarshal(data, &updatedClip)
	if updatedClip.Filename != "renamed-remotely.txt" {
		t.Fatalf("expected concurrent rename preserved, got %q", updatedClip.Filename)
	}

	// Stale update with old hash fails with 409 Conflict instead of clobbering.
	staleBody, _ := json.Marshal(map[string]string{
		"content_type":          "text/plain",
		"data":                  base64.StdEncoding.EncodeToString([]byte("stale overwrite")),
		"filename":              "unicode.txt",
		"expected_content_hash": textResp.ContentHash,
	})
	resp, data = apiReq(t, res, http.MethodPut, fmt.Sprintf("/api/v1/clips/%d/data", clipID), bytes.NewReader(staleBody), "application/json")
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on stale hash, got %d %s", resp.StatusCode, string(data))
	}
}

func TestEngineConcurrentStopStartAndNetworkChange(t *testing.T) {
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")

	dir := t.TempDir()
	eng := NewEngine()
	if _, err := eng.Start(dir); err != nil {
		t.Fatalf("initial Start: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		eng.NotifyNetworkChanged()
	}()
	go func() {
		defer wg.Done()
		_ = eng.Stop()
	}()
	go func() {
		defer wg.Done()
		_, _ = eng.Start(dir)
	}()
	wg.Wait()

	// Ensure we can cleanly start and stop afterward.
	res, err := eng.Start(dir)
	if err != nil {
		t.Fatalf("post-race Start: %v", err)
	}
	if res.Port <= 0 {
		t.Fatalf("expected valid port, got %+v", res)
	}
	if err := eng.Stop(); err != nil {
		t.Fatalf("final Stop: %v", err)
	}
}

func TestEngineLazyNetworkStartupAndSQLiteTempDir(t *testing.T) {
	// Do NOT disable WAN bootstrap here: a fresh launch with zero shares/syncs
	// must NOT bootstrap DHT or connect to any public peers at all.
	dir := t.TempDir()
	eng := NewEngine()
	res, err := eng.Start(dir)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() { _ = eng.Stop() }()

	sm := eng.app.ShareManager()
	if sm == nil {
		t.Fatalf("expected ShareManager")
	}
	if sm.NetworkStarted() {
		t.Fatalf("expected libp2p network NOT to start on fresh launch with no syncs/shares")
	}
	if peers := sm.Host().Network().Peers(); len(peers) != 0 {
		t.Fatalf("expected 0 connected peers on fresh launch, got %d", len(peers))
	}
	// Foregrounding / network-change callbacks with no active syncs must stay offline.
	eng.NotifyNetworkChanged()
	if sm.NetworkStarted() {
		t.Fatalf("expected NotifyNetworkChanged with no active work to keep network idle")
	}

	// Verify SQLite temp_store_directory points to <dataDir>/tmp and handles temp tables + VACUUM.
	expectedTmp := filepath.Join(res.DataDir, "tmp")
	if info, err := os.Stat(expectedTmp); err != nil || !info.IsDir() {
		t.Fatalf("expected sqlite tmp dir %q to exist: %v", expectedTmp, err)
	}
	var actualTmp string
	if err := eng.db.QueryRow("PRAGMA temp_store_directory").Scan(&actualTmp); err != nil {
		t.Fatalf("PRAGMA temp_store_directory: %v", err)
	}
	if actualTmp != expectedTmp {
		t.Fatalf("expected temp_store_directory=%q, got %q", expectedTmp, actualTmp)
	}
	if _, err := eng.db.Exec("CREATE TEMP TABLE tmp_check (payload BLOB); INSERT INTO tmp_check VALUES (zeroblob(1024*1024)); DELETE FROM tmp_check; DROP TABLE tmp_check; VACUUM;"); err != nil {
		t.Fatalf("sqlite temp table + VACUUM failed: %v", err)
	}

	// Now create a tag and start a two-way sync -> network starts lazily.
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")
	resp, data := apiReq(t, res, http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"lazy-sync"}`), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create tag: %d %s", resp.StatusCode, string(data))
	}
	var tag struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(data, &tag)

	resp, data = apiReq(t, res, http.MethodPost, "/api/v1/sync/start", bytes.NewBufferString(fmt.Sprintf(`{"tag_id":%d}`, tag.ID)), "application/json")
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("start sync: %d %s", resp.StatusCode, string(data))
	}
	if !sm.NetworkStarted() {
		t.Fatalf("expected libp2p network to start lazily once a sync is created")
	}
}

func TestEngineFirstInviteCheckSucceedsAfterLazyStart(t *testing.T) {
	t.Setenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP", "1")

	desktop := NewEngine()
	dRes, err := desktop.Start(t.TempDir())
	if err != nil {
		t.Fatalf("start desktop: %v", err)
	}
	defer func() { _ = desktop.Stop() }()

	android := NewEngine()
	aRes, err := android.Start(t.TempDir())
	if err != nil {
		t.Fatalf("start android: %v", err)
	}
	defer func() { _ = android.Stop() }()

	// Desktop creates a tag and starts two-way sync (starts desktop's mDNS).
	resp, data := apiReq(t, dRes, http.MethodPost, "/api/v1/tags", bytes.NewBufferString(`{"name":"first-try"}`), "application/json")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("desktop create tag: %d %s", resp.StatusCode, string(data))
	}
	var tag struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(data, &tag)

	resp, data = apiReq(t, dRes, http.MethodPost, "/api/v1/sync/start", bytes.NewBufferString(fmt.Sprintf(`{"tag_id":%d}`, tag.ID)), "application/json")
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("desktop start sync: %d %s", resp.StatusCode, string(data))
	}
	var started struct {
		InviteString string `json:"invite_string"`
	}
	_ = json.Unmarshal(data, &started)
	if started.InviteString == "" {
		t.Fatalf("expected invite_string, got %s", string(data))
	}

	// Android is fresh: network has NOT started yet and peerstore has no desktop addrs.
	if android.app.ShareManager().NetworkStarted() {
		t.Fatalf("expected android network to still be idle before first invite check")
	}

	// First test-join call must wait for lazy mDNS/DHT warmup and succeed on the very first attempt.
	body, _ := json.Marshal(map[string]string{"invite_string": started.InviteString})
	resp, data = apiReq(t, aRes, http.MethodPost, "/api/v1/sync/test-join", bytes.NewReader(body), "application/json")
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		t.Fatalf("first test-join failed (status=%d body=%s)", resp.StatusCode, string(data))
	}
}
