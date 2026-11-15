package downloader

import (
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
)

type Client struct {
	HTTP        *http.Client
	Connections int
}

type DramaPage struct {
	BaseURL string
	Slug    string
}

type Drama struct {
	Title    string    `json:"title"`
	Episodes []Episode `json:"episodes"`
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
	return DramaPage{BaseURL: u.Scheme + "://" + u.Host, Slug: parts[1]}, nil
}

func (c Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c Client) getJSON(endpoint string, target any) error {
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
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
	if err := downloadFile(c.client(), resolved.Episode.VideoURL, prefix+".mp4", c.connections()); err != nil {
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
	return downloadFile(c.client(), subtitleURL, prefix+"."+subtitle+".vtt", c.connections())
}

func (c Client) connections() int {
	if c.Connections < 1 {
		return 4
	}
	return c.Connections
}

func downloadFile(client *http.Client, source, destination string, connections int) error {
	if connections < 2 {
		return downloadSingle(client, source, destination)
	}
	head, err := client.Head(source)
	if err != nil {
		return err
	}
	head.Body.Close()
	size := head.ContentLength
	if head.StatusCode < 200 || head.StatusCode >= 300 || size <= 0 || strings.ToLower(head.Header.Get("Accept-Ranges")) != "bytes" {
		return downloadSingle(client, source, destination)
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
	var wait sync.WaitGroup
	for start := int64(0); start < size; start += chunk {
		end := start + chunk - 1
		if end >= size {
			end = size - 1
		}
		wait.Add(1)
		go func(start, end int64) {
			defer wait.Done()
			req, err := http.NewRequest(http.MethodGet, source, nil)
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
			_, err = io.Copy(io.NewOffsetWriter(file, start), resp.Body)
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

func downloadSingle(client *http.Client, source, destination string) error {
	resp, err := client.Get(source)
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
	_, err = io.Copy(file, resp.Body)
	return err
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
