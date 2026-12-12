package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const pasteInputLimit = 16 << 20
const pasteOutputLimit = 32 << 20

var errPasteLarge = errors.New("Too much data to convert. Try a smaller clip or selection.")

type pasteChoice struct {
	PasteOption
	render func() (pasteSource, error)
}
type pasteFormats []pasteChoice

func (c pasteFormats) options() []PasteOption {
	var out []PasteOption
	for _, item := range c {
		out = append(out, item.PasteOption)
	}
	return out
}

func (c *pasteFormats) text(id, label, detail string, render func() string) {
	*c = append(*c, pasteChoice{PasteOption{id, label, detail}, func() (pasteSource, error) {
		text := render()
		if len(text) > pasteOutputLimit {
			return pasteSource{}, errPasteLarge
		}
		return pasteSource{"text/plain", []byte(text)}, nil
	}})
}

func convertPaste(sources []pasteSource, format string) (pasteSource, error) {
	list, err := pasteChoices(sources)
	if err != nil {
		return pasteSource{}, err
	}
	for _, item := range list {
		if item.ID != format {
			continue
		}
		out, err := item.render()
		if err != nil {
			return pasteSource{}, err
		}
		if len(out.data) > pasteOutputLimit {
			return pasteSource{}, errPasteLarge
		}
		if len(out.data) == 0 || (out.mime == "text/plain" && bytes.Contains(out.data, []byte{0})) {
			return pasteSource{}, errors.New("No usable output. Choose another format.")
		}
		return out, nil
	}
	return pasteSource{}, errors.New("This format is unavailable for the selection.")
}

func pasteChoices(sources []pasteSource) (pasteFormats, error) {
	var texts []string
	remaining := pasteInputLimit
	for _, src := range sources {
		remaining -= len(src.data)
		if remaining < 0 {
			return nil, errPasteLarge
		}
		mime, _, _ := strings.Cut(src.mime, ";")
		mime = strings.ToLower(strings.TrimSpace(mime))
		if len(sources) == 1 && strings.HasPrefix(mime, "image/") {
			return imageChoices(pasteSource{mime, src.data})
		}
		if !strings.HasPrefix(mime, "text/") && mime != "application/json" {
			return nil, errors.New("Choose a supported image or select only text clips.")
		}
		if isHTMLContentType(src.mime) {
			doc := decodeHTMLClip(src.data)
			if !utf8.ValidString(doc) {
				return nil, errors.New("Cannot determine the HTML text encoding.")
			}
			if len(sources) == 1 {
				var list pasteFormats
				list.text("plain", "Plain text", "Rendered text without formatting", func() string { return htmlPlainText(doc) })
				list.text("markdown", "Markdown", "Common formatting, lists and links", func() string { return htmlMarkdown(doc) })
				list.text("html", "HTML source", "Markup as UTF-8 text", func() string { return normalizeHTMLCharset(doc, false) })
				return list, nil
			}
			texts = append(texts, htmlPlainText(doc))
		} else {
			if !utf8.Valid(src.data) || bytes.IndexByte(src.data, 0) >= 0 {
				return nil, errors.New("Choose UTF-8 text without null characters.")
			}
			texts = append(texts, string(src.data))
		}
	}
	if len(texts) > 1 {
		return bulkChoices(texts), nil
	}
	if len(texts) == 1 {
		raw := strings.TrimSpace(texts[0])
		if json.Valid([]byte(raw)) {
			return jsonChoices(texts[0]), nil
		}
		if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && strings.IndexFunc(raw, unicode.IsSpace) < 0 {
			return urlChoices(raw, u), nil
		}
	}
	return nil, errors.New("Choose HTML, JSON, a web URL, an image or multiple text clips.")
}

func bulkChoices(texts []string) pasteFormats {
	var list pasteFormats
	order := fmt.Sprintf("%d clips in selection order", len(texts))
	list.text("lines", "Joined lines", order+" · one newline between clips", func() string { return strings.Join(texts, "\n") })
	list.text("csv", "CSV", order+" · one row, one field per clip", func() string {
		var buf strings.Builder
		w := csv.NewWriter(&buf)
		_ = w.Write(texts)
		w.Flush()
		return strings.TrimSuffix(buf.String(), "\n")
	})
	list.text("bullets", "Bulleted list", order+" · indent continuation lines", func() string {
		var lines []string
		for _, s := range texts {
			lines = append(lines, "- "+strings.NewReplacer("\r\n", "\n  ", "\n", "\n  ", "\r", "\n  ").Replace(s))
		}
		return strings.Join(lines, "\n")
	})
	return list
}

func jsonChoices(raw string) pasteFormats {
	var list pasteFormats
	list = append(list, pasteChoice{PasteOption{"pretty", "Pretty JSON", "Two-space indentation"}, func() (pasteSource, error) {
		var buf bytes.Buffer
		src := []byte(strings.TrimSpace(raw))
		if !indentFits(src) {
			return pasteSource{}, errPasteLarge
		}
		err := json.Indent(&buf, src, "", "  ")
		return pasteSource{"text/plain", buf.Bytes()}, err
	}})
	list.text("minify", "Minified JSON", "Remove insignificant whitespace", func() string {
		var buf bytes.Buffer
		_ = json.Compact(&buf, []byte(strings.TrimSpace(raw)))
		return buf.String()
	})
	list.text("escaped", "Escaped string", "Original JSON inside double quotes", func() string {
		var buf bytes.Buffer
		encoder := json.NewEncoder(&buf)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(raw)
		return strings.TrimSuffix(buf.String(), "\n")
	})
	return list
}

// json.Indent grows its buffer without a limit. Bound added whitespace
// before formatting validated input, ignoring delimiters inside strings.
func indentFits(src []byte) bool {
	depth, budget := 0, pasteOutputLimit-len(src)
	quoted := false
	for i := 0; i < len(src); i++ {
		ch := src[i]
		if quoted && ch == '\\' {
			i++
			continue
		}
		if ch == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch ch {
		case '[', '{':
			depth++
			budget -= 1 + 2*depth
		case ']', '}':
			depth--
			budget -= 1 + 2*depth
		case ',':
			budget -= 1 + 2*depth
		case ':':
			budget--
		}
		if budget < 0 {
			return false
		}
	}
	return true
}

func urlChoices(raw string, u *url.URL) pasteFormats {
	var list pasteFormats
	list.text("clean", "Clean URL", "Remove utm_*, gclid, fbclid and msclkid", func() string {
		before, fragment, hasFragment := strings.Cut(raw, "#")
		base, query, ok := strings.Cut(before, "?")
		if !ok {
			return raw
		}
		var kept strings.Builder
		first := true
		for field := range strings.SplitSeq(query, "&") {
			name, _, _ := strings.Cut(field, "=")
			key, _ := url.QueryUnescape(name)
			key = strings.ToLower(key)
			if !strings.HasPrefix(key, "utm_") && key != "gclid" && key != "fbclid" && key != "msclkid" {
				if !first {
					kept.WriteByte('&')
				}
				first = false
				kept.WriteString(field)
			}
		}
		if !first {
			base += "?" + kept.String()
		}
		if hasFragment {
			base += "#" + fragment
		}
		return base
	})
	list.text("link", "Markdown link", "Hostname linked to the original URL", func() string { return "[" + u.Hostname() + markdownDestination(raw) })
	list.text("domain", "Domain", "Hostname without port or path", u.Hostname)
	return list
}

var markdownURLEscape = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20", "<", "%3C", ">", "%3E", "\\", "%5C", "\n", "%0A", "\r", "%0D")

func markdownDestination(href string) string {
	return "](" + markdownURLEscape.Replace(href) + ")"
}
