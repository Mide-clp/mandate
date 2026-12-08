package sharecard

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
)

// Serve writes the card as image/png at its fixed address, for example GET /r/{code}/card.png?size=wide.
// The address does not change, but the image follows the data.
// The ETag is the content hash.
// Thus a client or a link-preview crawler gets 304 until the card changes.
// For a link that the owner removed, send 404 before you call Serve.
func (r *Renderer) Serve(w http.ResponseWriter, req *http.Request, c Card, s Size) {
	b, key, err := r.png(c, s)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, ErrAddress) {
			status = http.StatusForbidden
		} else if errors.Is(err, ErrNote) {
			status = http.StatusUnprocessableEntity
		}
		http.Error(w, "The share image could not be drawn.", status)
		return
	}
	etag := `"` + key[:32] + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "public, max-age=300")
	h.Set("Content-Type", "image/png")
	h.Set("X-Content-Type-Options", "nosniff")
	if match(req.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(b)))
	if req.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(b)
}

func match(header, etag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "W/"))
		if t == etag || t == "*" {
			return true
		}
	}
	return false
}

// Meta is the preview of a share link in a post or a chat.
// The preview shows the page title, one line, and the card as its image.
// ImageURL and PageURL must be absolute (https://...), because crawlers do not resolve relative URLs.
type Meta struct {
	SiteName    string // the app name
	Title       string
	Description string
	PageURL     string // the share link itself (og:url)
	ImageURL    string // the fixed address of the wide card
	ImageAlt    string // Card.Alt
	Size        Size   // the image size; Wide if not set
}

// Tags renders the Open Graph and Twitter tags, one on each line. It escapes each value.
func (m Meta) Tags() string {
	s := m.Size
	if s == "" {
		s = Wide
	}
	w, h := s.Dims()
	card := "summary_large_image"
	if s == Square {
		card = "summary"
	}
	var b strings.Builder
	tag := func(attr, name, v string) {
		if v != "" {
			fmt.Fprintf(&b, "<meta %s=\"%s\" content=\"%s\">\n", attr, name, html.EscapeString(v))
		}
	}
	tag("property", "og:type", "website")
	tag("property", "og:site_name", m.SiteName)
	tag("property", "og:title", m.Title)
	tag("property", "og:description", m.Description)
	tag("property", "og:url", m.PageURL)
	if m.ImageURL != "" {
		tag("property", "og:image", m.ImageURL)
		if strings.HasPrefix(m.ImageURL, "https://") {
			tag("property", "og:image:secure_url", m.ImageURL)
		}
		tag("property", "og:image:type", "image/png")
		tag("property", "og:image:width", strconv.Itoa(w))
		tag("property", "og:image:height", strconv.Itoa(h))
		tag("property", "og:image:alt", m.ImageAlt)
	}
	tag("name", "twitter:card", card)
	tag("name", "twitter:title", m.Title)
	tag("name", "twitter:description", m.Description)
	tag("name", "twitter:image", m.ImageURL)
	tag("name", "twitter:image:alt", m.ImageAlt)
	return b.String()
}

// InjectMeta puts the tags into the app's built index.html, immediately before </head>.
// It also sets <title> to m.Title.
// Thus the page of a share link has its own preview without a server-rendered framework.
// It first removes tags with the same names from the page.
func InjectMeta(page []byte, m Meta) []byte {
	out := dropTags(page)
	if m.Title != "" {
		t := []byte("<title>" + html.EscapeString(m.Title) + "</title>")
		if i, j := bytes.Index(out, []byte("<title>")), bytes.Index(out, []byte("</title>")); i >= 0 && j > i {
			out = append(append(append([]byte{}, out[:i]...), t...), out[j+len("</title>"):]...)
		}
	}
	i := bytes.Index(bytes.ToLower(out), []byte("</head>"))
	if i < 0 {
		return out
	}
	return append(append(append([]byte{}, out[:i]...), []byte(m.Tags())...), out[i:]...)
}

// dropTags removes the <meta property="og:..."> and <meta name="twitter:..."> lines in the app page.
func dropTags(page []byte) []byte {
	var out []byte
	rest := page
	for {
		i := bytes.Index(rest, []byte("<meta "))
		if i < 0 {
			return append(out, rest...)
		}
		j := bytes.IndexByte(rest[i:], '>')
		if j < 0 {
			return append(out, rest...)
		}
		tag := rest[i : i+j+1]
		out = append(out, rest[:i]...)
		if !bytes.Contains(tag, []byte(`property="og:`)) && !bytes.Contains(tag, []byte(`name="twitter:`)) {
			out = append(out, tag...)
		} else if k := i + j + 1; k < len(rest) && rest[k] == '\n' {
			rest = rest[k+1:]
			continue
		}
		rest = rest[i+j+1:]
	}
}
