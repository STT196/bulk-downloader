package downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Client struct {
	HTTP        *http.Client
	Connections int
	Progress    func(done, total int64)
	Context     context.Context
	Pause       *Pause
}

// Pause blocks active writes until Resume is called. Connections are kept open,
// so very long pauses may let the server drop them.
type Pause struct {
	mu      sync.Mutex
	blocked chan struct{}
}

func NewPause() *Pause { return &Pause{} }

func (p *Pause) Pause() {
	p.mu.Lock()
	if p.blocked == nil {
		p.blocked = make(chan struct{})
	}
	p.mu.Unlock()
}

func (p *Pause) Resume() {
	p.mu.Lock()
	if p.blocked != nil {
		close(p.blocked)
		p.blocked = nil
	}
	p.mu.Unlock()
}

func (p *Pause) wait(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	blocked := p.blocked
	p.mu.Unlock()
	if blocked == nil {
		return nil
	}
	select {
	case <-blocked:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type DramaPage struct {
	BaseURL string
	Slug    string
	Referer string
}

type Drama struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Thumbnail   string    `json:"thumbnail"`
	Episodes    []Episode `json:"episodes"`
}

type Episode struct {
	ID     string `json:"id"`
	Number int    `json:"number"`
	Title  string `json:"title"`
}

type episodeResponse struct {
	Episode struct {
		ID         string  `json:"id"`
		Number     int     `json:"number"`
		VideoURL   string  `json:"video_url"`
		MainSubURL string  `json:"main_sub_url"`
		Tracks     []Track `json:"tracks"`
	} `json:"episode"`
}

type Track struct {
	File    string `json:"file"`
	SRCLang string `json:"srclang"`
}

func ParseDramaURL(raw string) (DramaPage, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return DramaPage{}, errors.New("an HTTPS drama URL is required")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "drama" || parts[1] == "" {
		return DramaPage{}, errors.New("URL must look like https://domain.example/drama/title-slug")
	}
	return DramaPage{BaseURL: u.Scheme + "://" + u.Host, Slug: parts[1], Referer: strings.TrimSpace(raw)}, nil
}

func (c Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c Client) context() context.Context {
	if c.Context != nil {
		return c.Context
	}
	return context.Background()
}

func (c Client) getJSON(endpoint string, target any) error {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req = req.WithContext(c.context())
	req.Header.Set("User-Agent", "downpour/0.1")
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GET %s: %s", endpoint, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(target)
}

func (c Client) FetchDrama(page DramaPage) (Drama, error) {
	var drama Drama
	err := c.getJSON(page.BaseURL+"/api/frontend/content/"+url.PathEscape(page.Slug), &drama)
	return drama, err
}

func (c Client) FetchEpisode(page DramaPage, episode Episode) (episodeResponse, error) {
	var result episodeResponse
	err := c.getJSON(fmt.Sprintf("%s/api/frontend/content/%s/episodes/%s", page.BaseURL, url.PathEscape(page.Slug), url.PathEscape(episode.ID)), &result)
	return result, err
}

func SelectEpisodes(episodes []Episode, numbers []int) ([]Episode, error) {
	if len(numbers) == 0 {
		return append([]Episode(nil), episodes...), nil
	}
	wanted := map[int]bool{}
	for _, n := range numbers {
		wanted[n] = true
	}
	selected := make([]Episode, 0, len(wanted))
	for _, episode := range episodes {
		if wanted[episode.Number] {
			selected = append(selected, episode)
			delete(wanted, episode.Number)
		}
	}
	if len(wanted) > 0 {
		return nil, fmt.Errorf("episode not available: %d", firstNumber(wanted))
	}
	sort.Slice(selected, func(i, j int) bool { return selected[i].Number < selected[j].Number })
	return selected, nil
}

func DramaFolder(root, title string) string {
	invalid := regexp.MustCompile(`[<>:"/\\|?*]`)
	clean := strings.TrimSpace(invalid.ReplaceAllString(title, ""))
	clean = strings.TrimRight(clean, ". ")
	if clean == "" {
		clean = "Drama"
	}
	return filepath.Join(root, clean)
}

func (c Client) DownloadEpisode(page DramaPage, episode Episode, subtitle, root string) error {
	resolved, err := c.FetchEpisode(page, episode)
	if err != nil {
		return err
	}
	if resolved.Episode.VideoURL == "" {
		return fmt.Errorf("episode %d has no direct video URL", episode.Number)
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return err
	}
	prefix := filepath.Join(root, fmt.Sprintf("S01E%02d", episode.Number))
	if err := downloadFile(c.client(), resolved.Episode.VideoURL, prefix+".mp4", c.connections(), page.Referer, c.Progress, c.context(), c.Pause); err != nil {
		return err
	}
	subtitleURL := resolved.Episode.MainSubURL
	for _, track := range resolved.Episode.Tracks {
		if track.SRCLang == subtitle {
			subtitleURL = track.File
			break
		}
	}
	if subtitleURL == "" {
		return nil
	}
	return downloadFile(c.client(), subtitleURL, prefix+"."+subtitle+".vtt", c.connections(), page.Referer, c.Progress, c.context(), c.Pause)
}

func (c Client) connections() int {
	if c.Connections < 1 {
		return 4
	}
	return c.Connections
}

func downloadFile(client *http.Client, source, destination string, connections int, referer string, progress func(done, total int64), ctx context.Context, pause *Pause) error {
	if connections < 2 {
		return downloadSingle(client, source, destination, referer, progress, ctx, pause)
	}
	headRequest, err := newMediaRequest(http.MethodHead, source, referer, ctx)
	if err != nil {
		return err
	}
	head, err := client.Do(headRequest)
	if err != nil {
		return err
	}
	head.Body.Close()
	size := head.ContentLength
	if head.StatusCode < 200 || head.StatusCode >= 300 || size <= 0 || strings.ToLower(head.Header.Get("Accept-Ranges")) != "bytes" {
		return downloadSingle(client, source, destination, referer, progress, ctx, pause)
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := file.Truncate(size); err != nil {
		return err
	}
	if int64(connections) > size {
		connections = int(size)
	}
	chunk := (size + int64(connections) - 1) / int64(connections)
	errs := make(chan error, connections)
	state := &progressState{total: size, progress: progress, pause: pause, ctx: ctx}
	var wait sync.WaitGroup
	for start := int64(0); start < size; start += chunk {
		end := start + chunk - 1
		if end >= size {
			end = size - 1
		}
		wait.Add(1)
		go func(start, end int64) {
			defer wait.Done()
			req, err := newMediaRequest(http.MethodGet, source, referer, ctx)
			if err != nil {
				errs <- err
				return
			}
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
			resp, err := client.Do(req)
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusPartialContent {
				errs <- fmt.Errorf("range GET %s: %s", source, resp.Status)
				return
			}
			_, err = io.Copy(state.writer(io.NewOffsetWriter(file, start)), resp.Body)
			if err != nil {
				errs <- err
			}
		}(start, end)
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func downloadSingle(client *http.Client, source, destination, referer string, progress func(done, total int64), ctx context.Context, pause *Pause) error {
	req, err := newMediaRequest(http.MethodGet, source, referer, ctx)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GET %s: %s", source, resp.Status)
	}
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	defer file.Close()
	state := &progressState{total: resp.ContentLength, progress: progress, pause: pause, ctx: ctx}
	_, err = io.Copy(state.writer(file), resp.Body)
	return err
}

type progressState struct {
	total    int64
	done     int64
	progress func(done, total int64)
	pause    *Pause
	ctx      context.Context
	mu       sync.Mutex
	last     time.Time
}

func (s *progressState) writer(writer io.Writer) io.Writer {
	return &progressWriter{writer: writer, state: s, pause: s.pause, ctx: s.ctx}
}

func (s *progressState) report(done int64) {
	if s.progress == nil {
		return
	}
	s.mu.Lock()
	if done < s.total && time.Since(s.last) < 100*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.last = time.Now()
	s.mu.Unlock()
	s.progress(done, s.total)
}

type progressWriter struct {
	writer   io.Writer
	state    *progressState
	total    int64
	progress func(done, total int64)
	pause    *Pause
	ctx      context.Context
}

func (w *progressWriter) Write(data []byte) (int, error) {
	if err := w.pause.wait(w.ctx); err != nil {
		return 0, err
	}
	n, err := w.writer.Write(data)
	if n == 0 {
		return n, err
	}
	if w.state != nil {
		done := atomic.AddInt64(&w.state.done, int64(n))
		w.state.report(done)
	} else if w.progress != nil {
		w.progress(int64(n), w.total)
	}
	return n, err
}

func newMediaRequest(method, source, referer string, ctx context.Context) (*http.Request, error) {
	req, err := http.NewRequest(method, source, nil)
	if err != nil {
		return nil, err
	}
	if ctx != nil {
		req = req.WithContext(ctx)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131 Safari/537.36")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	return req, nil
}

func firstNumber(values map[int]bool) int {
	result := 0
	for number := range values {
		if result == 0 || number < result {
			result = number
		}
	}
	return result
}
