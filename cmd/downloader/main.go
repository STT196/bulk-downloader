package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"bulkdownloader/internal/downloader"
)

func main() {
	args := os.Args[1:]
	client := downloader.Client{}
	switch modeForArgs(args) {
	case "gui":
		runGUI()
	case "list":
		if err := list(client, args[1:]); err != nil {
			fatal(err)
		}
	case "download":
		if err := download(client, args[1:]); err != nil {
			fatal(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func modeForArgs(args []string) string {
	if len(args) == 0 {
		return "gui"
	}
	return args[0]
}

func list(client downloader.Client, args []string) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	urlFlag := flags.String("url", "", "drama URL")
	if err := flags.Parse(args); err != nil {
		return err
	}
	page, drama, err := fetchDrama(client, *urlFlag)
	if err != nil {
		return err
	}
	fmt.Printf("%s (%d episodes)\n", drama.Title, len(drama.Episodes))
	for _, episode := range drama.Episodes {
		fmt.Printf("%02d\t%s\t%s\n", episode.Number, episode.ID, episode.Title)
	}
	_ = page
	return nil
}

func download(client downloader.Client, args []string) error {
	flags := flag.NewFlagSet("download", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	urlFlag := flags.String("url", "", "drama URL")
	episodesFlag := flags.String("episodes", "", "comma-separated episode numbers; empty means all")
	allFlag := flags.Bool("all", false, "download all available episodes")
	subtitleFlag := flags.String("subtitle", "en", "subtitle language code")
	outputFlag := flags.String("output", ".", "download root folder")
	connectionsFlag := flags.Int("connections", 4, "HTTP connections per file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	page, drama, err := fetchDrama(client, *urlFlag)
	if err != nil {
		return err
	}
	if *connectionsFlag < 1 {
		return fmt.Errorf("connections must be at least 1")
	}
	client.Connections = *connectionsFlag
	numbers, err := parseNumbers(*episodesFlag)
	if err != nil {
		return err
	}
	if *allFlag && len(numbers) > 0 {
		return fmt.Errorf("use --all or --episodes, not both")
	}
	selected, err := downloader.SelectEpisodes(drama.Episodes, numbers)
	if err != nil {
		return err
	}
	folder := downloader.DramaFolder(*outputFlag, drama.Title)
	fmt.Printf("Downloading %d episode(s) to %s\n", len(selected), folder)
	for _, episode := range selected {
		fmt.Printf("Episode %02d...\n", episode.Number)
		if err := client.DownloadEpisode(page, episode, *subtitleFlag, folder); err != nil {
			return fmt.Errorf("episode %d: %w", episode.Number, err)
		}
	}
	return nil
}

func fetchDrama(client downloader.Client, rawURL string) (downloader.DramaPage, downloader.Drama, error) {
	if rawURL == "" {
		return downloader.DramaPage{}, downloader.Drama{}, fmt.Errorf("--url is required")
	}
	page, err := downloader.ParseDramaURL(rawURL)
	if err != nil {
		return downloader.DramaPage{}, downloader.Drama{}, err
	}
	drama, err := client.FetchDrama(page)
	return page, drama, err
}

func parseNumbers(raw string) ([]int, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	result := make([]int, 0, len(parts))
	for _, part := range parts {
		number, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || number < 1 {
			return nil, fmt.Errorf("invalid episode number %q", part)
		}
		result = append(result, number)
	}
	return result, nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: downloader list --url URL")
	fmt.Fprintln(os.Stderr, "       downloader download --url URL [--all | --episodes 1,3] [--subtitle en] [--output DIR] [--connections 4]")
	fmt.Fprintln(os.Stderr, "       downloader gui")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
