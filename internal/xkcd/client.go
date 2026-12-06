package xkcd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var ErrNotFound = errors.New("xkcd comic not found")

type HTTPError struct {
	StatusCode int
	URL        string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("xkcd returned %d for %s", e.StatusCode, e.URL)
}

type Comic struct {
	Num         int
	Title       string
	SafeTitle   string
	Alt         string
	ImgURL      string
	ComicURL    string
	ExplainURL  string
	PublishedOn string
	Rankable    bool
	SkipReason  string
}

type rawComic struct {
	Month      string                     `json:"month"`
	Num        int                        `json:"num"`
	Link       string                     `json:"link"`
	Year       string                     `json:"year"`
	News       string                     `json:"news"`
	SafeTitle  string                     `json:"safe_title"`
	Transcript string                     `json:"transcript"`
	Alt        string                     `json:"alt"`
	Img        string                     `json:"img"`
	Title      string                     `json:"title"`
	Day        string                     `json:"day"`
	ExtraParts map[string]json.RawMessage `json:"extra_parts"`
}

type Client struct {
	baseURL string
	http    *http.Client
	ua      string
	maxBody int64
}

func NewClient(baseURL, userAgent string, timeout time.Duration, maxBody int64) *Client {
	if maxBody <= 0 {
		maxBody = 5 << 20
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout},
		ua:      userAgent,
		maxBody: maxBody,
	}
}

func (c *Client) Latest(ctx context.Context) (*Comic, error) {
	return c.fetch(ctx, c.baseURL+"/info.0.json")
}

func (c *Client) ByNumber(ctx context.Context, num int) (*Comic, error) {
	if num <= 0 {
		return nil, fmt.Errorf("invalid comic number %d", num)
	}
	return c.fetch(ctx, c.baseURL+"/"+strconv.Itoa(num)+"/info.0.json")
}

func (c *Client) fetch(ctx context.Context, url string) (*Comic, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &HTTPError{StatusCode: resp.StatusCode, URL: url}
	}

	var raw rawComic
	dec := json.NewDecoder(io.LimitReader(resp.Body, c.maxBody))
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode %s: %w", url, err)
	}
	if raw.Num <= 0 {
		return nil, fmt.Errorf("invalid comic number in %s", url)
	}

	comic := &Comic{
		Num:         raw.Num,
		Title:       raw.Title,
		SafeTitle:   raw.SafeTitle,
		Alt:         raw.Alt,
		ImgURL:      raw.Img,
		ComicURL:    fmt.Sprintf("https://xkcd.com/%d/", raw.Num),
		ExplainURL:  fmt.Sprintf("https://www.explainxkcd.com/wiki/index.php/%d", raw.Num),
		PublishedOn: publishedOn(raw.Year, raw.Month, raw.Day),
	}
	comic.Rankable, comic.SkipReason = classify(raw)
	return comic, nil
}

func classify(raw rawComic) (bool, string) {
	if raw.Num == 404 {
		return false, "comic 404 is a 404 page"
	}
	if strings.TrimSpace(raw.Img) == "" {
		return false, "missing image"
	}
	if strings.HasSuffix(raw.Img, "/") {
		return false, "interactive comic"
	}
	for key, value := range raw.ExtraParts {
		if rawValueIsNonEmpty(value) {
			return false, "interactive comic (" + key + ")"
		}
	}
	return true, ""
}

func rawValueIsNonEmpty(value json.RawMessage) bool {
	s := strings.TrimSpace(string(value))
	return s != "" && s != "null" && s != `""` && s != "{}" && s != "[]"
}

func publishedOn(year, month, day string) string {
	y, errY := strconv.Atoi(year)
	m, errM := strconv.Atoi(month)
	d, errD := strconv.Atoi(day)
	if errY != nil || errM != nil || errD != nil {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
}
