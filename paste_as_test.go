package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	coreapp "go-clipboard/internal/app"
)

func TestPasteTextFormats(t *testing.T) {
	const raw = "{ \"a\": 9007199254740993, \"a\":1.20e-5 }"
	const link = "https://example.org:8080/a(b)?x=%2f&UTM_Source=1&x=a+b&fbclid=z#part"
	const html = `<h2>Title</h2><p>A <b>bold</b> <a href="https://x.test">link</a></p><script>hidden</script><ul><li>one</li><li>two</li></ul>`
	for _, tc := range []struct{ kind, input, format, want string }{
		{"application/json", raw, "pretty", "{\n  \"a\": 9007199254740993,\n  \"a\": 1.20e-5\n}"},
		{"text/plain", raw, "minify", `{"a":9007199254740993,"a":1.20e-5}`},
		{"text/plain", link, "clean", "https://example.org:8080/a(b)?x=%2f&x=a+b#part"},
		{"text/plain", link, "domain", "example.org"},
		{"text/plain", "https://x.test/a(b)", "link", "[x.test](https://x.test/a%28b%29)"},
		{"text/html", "<code>a`b</code>", "markdown", "``a`b``"},
		{"text/html", "<code>`x`</code>", "markdown", "`` `x` ``"},
		{"text/html", "<pre><code>a\n```\nb</code></pre>", "markdown", "````\na\n```\nb\n````"},
		{"text/html", html, "html", html},
		{"text/html", "<meta charset=windows-1252>caf\xe9", "html", utf8CharsetMeta + "café"},
		{"text/html", "a<strong> bold </strong>b", "markdown", "a **bold** b"},
		{"text/html", `<b><a href="/news">News</a></b>`, "markdown", "**[News](/news)**"},
		{"text/plain", "\u00a0{ }\u00a0", "minify", "{}"},
		{"text/html; charset=utf-8", html, "plain", "Title\n\nA bold link\n\none\ntwo"},
		{"text/html", html, "markdown", "## Title\n\nA **bold** [link](https://x.test)\n\n- one\n- two"},
		{"text/html", "<ol><li><em>one</em></li><li><code>x_y</code></li></ol>", "markdown", "1. *one*\n2. `x_y`"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			data := []byte(tc.input)
			got, err := convertPaste([]pasteSource{{tc.kind, data}}, tc.format)
			if err != nil || got.mime != "text/plain" || string(got.data) != tc.want || string(data) != tc.input {
				t.Fatalf("got %q (%v), want %q", got.data, err, tc.want)
			}
		})
	}
	result, err := convertPaste([]pasteSource{{"application/json", []byte(raw + "\n")}}, "escaped")
	var decoded string
	if err != nil || json.Unmarshal(result.data, &decoded) != nil || decoded != raw+"\n" {
		t.Fatalf("escaped: %s %v", result.data, err)
	}
}

func TestPasteBulk(t *testing.T) {
	input := []pasteSource{{"text/plain", []byte("two, \"x\"\nmore")}, {"text/html", []byte("<b>one</b>")}}
	for id, want := range map[string]string{"csv": "\"two, \"\"x\"\"\nmore\",one", "lines": "two, \"x\"\nmore\none", "bullets": "- two, \"x\"\n  more\n- one"} {
		got, err := convertPaste(input, id)
		if err != nil || string(got.data) != want {
			t.Errorf("%s: %q %v", id, got.data, err)
		}
	}
}

func TestPasteRejectsInvalid(t *testing.T) {
	for _, src := range [][]pasteSource{
		{{"application/json", []byte("[")}},
		{{"text/html", []byte{0xff}}},
		{{"text/plain", []byte("https://x.test another")}},
		{{"text/plain", []byte("a")}, {"image/png", nil}},
		{{"image/png", []byte("bad")}},
		{{"text/plain", []byte{0xff}}},
		{{"text/plain", make([]byte, pasteInputLimit+1)}},
	} {
		if _, err := pasteChoices(src); err == nil {
			t.Error("accepted invalid selection")
		}
	}
	deep := strings.Repeat("[", 5000) + strings.Repeat("]", 5000)
	if _, err := convertPaste([]pasteSource{{"application/json", []byte(deep)}}, "pretty"); !errors.Is(err, errPasteLarge) {
		t.Fatal(err)
	}
}

func TestPasteImages(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1024, 128))); err != nil {
		t.Fatal(err)
	}
	src := []pasteSource{{"image/png", buf.Bytes()}}
	for _, id := range []string{"original", "base64", "fit-512", "fit-1280", "jpeg"} {
		got, err := convertPaste(src, id)
		if err != nil {
			t.Fatal(err)
		}
		if id == "base64" {
			if got.clip().Mode != "text" || string(got.data) != base64.StdEncoding.EncodeToString(buf.Bytes()) {
				t.Fatal(id)
			}
			continue
		}
		if id == "original" && !bytes.Equal(got.data, buf.Bytes()) {
			t.Fatal(id)
		}
		img, kind, err := image.Decode(bytes.NewReader(got.data))
		if err != nil || got.mime != "image/"+kind {
			t.Fatal(id, err)
		}
		width := 1024
		if id == "fit-512" {
			width = 512
		}
		if img.Bounds() != image.Rect(0, 0, width, width/8) {
			t.Fatal(img.Bounds())
		}
		r, g, b, a := img.At(0, 0).RGBA()
		if id == "jpeg" {
			if kind != "jpeg" || min(r, g, b, a) < 65000 {
				t.Error("JPEG background is not white")
			}
		} else if a != 0 {
			t.Error("lost transparency")
		}
	}
}

func TestCopyAsSnapshot(t *testing.T) {
	s, r := testPicker(t)
	svc := NewClipboardService(s.app)
	db := s.app.DB()
	res, err := db.Exec("INSERT INTO clips(filename,content_type,data,content_hash) VALUES('other','text/plain',X'6869','other')")
	if err != nil {
		t.Fatal(err)
	}
	other, _ := res.LastInsertId()
	ids := []int64{r.ID, other}
	options, err := svc.CopyAsOptions(ids)
	if err != nil || len(options.Options) != 3 {
		t.Fatal(options, err)
	}
	if err = svc.CopyAs([]int64{other, r.ID}, options.Revision, "csv"); !errors.Is(err, errPasteChanged) {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE clips SET content_hash='changed' WHERE id=?", other); err != nil {
		t.Fatal(err)
	}
	if err = svc.CopyAs(ids, options.Revision, "csv"); !errors.Is(err, errPasteChanged) {
		t.Fatal(err)
	}
}

func TestQuickPasteAsDelivery(t *testing.T) {
	for _, scenario := range []string{"direct", "changed", "copy", "stale", "fallback", "unfocused"} {
		t.Run(scenario, func(t *testing.T) {
			s, r := testPicker(t)
			const raw = "https://example.org/?utm_source=test"
			if _, err := s.app.DB().Exec("UPDATE clips SET data=?,content_hash='url'", []byte(raw)); err != nil {
				t.Fatal(err)
			}
			r.Generation++
			r.Action = "search"
			if _, err := s.Request(r); err != nil {
				t.Fatal(err)
			}
			r.Action = "formats"
			out, err := s.Request(r)
			if err != nil || len(out.Options) != 3 {
				t.Fatal(err, out)
			}
			var writes, sends int
			s.write = func(clip coreapp.QuickPasteClip, data []byte, path string, direct bool) (uint64, error) {
				writes++
				if string(data) != "example.org" || clip.Mode != "text" || path != "" || direct != (scenario != "copy" && scenario != "fallback") {
					t.Error("bad delivery")
				}
				return 5, nil
			}
			if scenario != "fallback" {
				s.current.host.paste = &quickPasteTarget{revision: func() uint64 {
					if scenario == "changed" {
						return 7
					}
					return 5
				}, held: func() bool { return false }, send: func(uint64) bool { sends++; return true }, notice: func(string) {}}
			}
			r.Action = "choose"
			r.Format = "jpeg"
			if _, err := s.Request(r); err == nil || writes != 0 {
				t.Fatal("accepted invalid format")
			}
			if scenario == "stale" {
				if _, err = s.app.DB().Exec("UPDATE clips SET is_archived=1"); err != nil {
					t.Fatal(err)
				}
			}
			s.current.host.focused = func() bool { return scenario != "unfocused" }
			r.CopyOnly = scenario == "copy"
			r.Format = "domain"
			_, err = s.Request(r)
			blocked := scenario == "stale" || scenario == "unfocused"
			if (err != nil) != blocked || (writes == 1) == blocked || (sends == 1) != (scenario == "direct") {
				t.Fatalf("writes %d sends %d err %v", writes, sends, err)
			}
			var data string
			if err = s.app.DB().QueryRow("SELECT data FROM clips WHERE id=?", r.ID).Scan(&data); err != nil || data != raw {
				t.Error("source modified")
			}
		})
	}
}

func TestPastePhotoOrientation(t *testing.T) {
	var original bytes.Buffer
	if err := jpeg.Encode(&original, image.NewRGBA(image.Rect(0, 0, 600, 300)), nil); err != nil {
		t.Fatal(err)
	}
	// APP1 with a little-endian TIFF directory and orientation 6 (90° clockwise).
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	photo := append([]byte{0xff, 0xd8}, exif...)
	photo = append(photo, original.Bytes()[2:]...)
	for format, want := range map[string]image.Point{"fit-512": {256, 512}, "jpeg": {300, 600}} {
		out, err := convertPaste([]pasteSource{{"image/jpeg", photo}}, format)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(bytes.NewReader(out.data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != want {
			t.Errorf("%s: got %v, want %v", format, img.Bounds(), want)
		}
	}
}

func TestCopyAsSharesQuickPastePublicationLock(t *testing.T) {
	picker, _ := testPicker(t)
	clipboard := NewClipboardService(picker.app)
	quick := newQuickPasteService(clipboard, true)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	res, err := picker.app.DB().Exec("INSERT INTO clips(filename,content_type,data,content_hash) VALUES('photo','image/png',?,'photo')", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{id}
	options, err := clipboard.CopyAsOptions(ids)
	if err != nil {
		t.Fatal(err)
	}
	old := pngImageWriter
	defer func() { pngImageWriter = old }()
	called := false
	pngImageWriter = func([]byte) error {
		called = true
		quick.OpenQuickPaste()
		if quick.publishMu.TryLock() {
			quick.publishMu.Unlock()
			t.Error("Quick Paste could publish before the gallery writer finished")
		}
		return nil
	}
	if err := clipboard.CopyAs(ids, options.Revision, "original"); err != nil || !called {
		t.Fatal("gallery publication", err)
	}
	quick.stop()
}
