package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"bulkdownloader/internal/downloader"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

type downloadRequest struct {
	Page        downloader.DramaPage
	Drama       downloader.Drama
	Episodes    []downloader.Episode
	Subtitle    string
	Output      string
	Connections int
}

const defaultDramaURL = ""

func (r downloadRequest) validate() error {
	if len(r.Episodes) == 0 {
		return errors.New("select at least one episode")
	}
	if r.Output == "" {
		return errors.New("choose a download folder")
	}
	if r.Connections < 1 {
		return errors.New("connections must be at least 1")
	}
	return nil
}

func runGUI() {
	a := app.NewWithID("downpour.downloader")
	w := a.NewWindow("Downpour | Native downloader")
	w.Resize(fyne.NewSize(980, 700))

	client := downloader.Client{}
	var page downloader.DramaPage
	var drama downloader.Drama
	var episodes []downloader.Episode
	checks := map[int]*widget.Check{}
	var stateMu sync.Mutex

	urlEntry := widget.NewEntry()
	urlEntry.SetText(defaultDramaURL)
	urlEntry.SetPlaceHolder("https://domain.example/drama/title-slug")
	status := widget.NewLabel("Paste an HTTPS drama URL, then fetch episodes.")
	title := widget.NewLabelWithStyle("No drama loaded", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	meta := widget.NewLabel("")
	episodeList := container.NewVBox()
	subtitle := widget.NewSelect([]string{"English (en)", "Indonesian (id)", "Malay (ms)", "Spanish (es)", "French (fr)"}, nil)
	subtitle.SetSelected("English (en)")
	output := widget.NewEntry()
	output.SetText(defaultOutput())
	connections := widget.NewEntry()
	connections.SetText("4")
	queue := widget.NewButton("Download selected", nil)
	queue.Disable()

	refreshSelection := func() {
		selected := 0
		for _, check := range checks {
			if check.Checked {
				selected++
			}
		}
		queue.SetText(fmt.Sprintf("Download selected (%d)", selected))
		if selected == 0 {
			queue.Disable()
		} else {
			queue.Enable()
		}
	}

	fetch := widget.NewButton("Fetch episodes", func() {
		parsed, err := downloader.ParseDramaURL(urlEntry.Text)
		if err != nil {
			status.SetText(err.Error())
			return
		}
		status.SetText("Fetching episode list...")
		go func() {
			loaded, err := client.FetchDrama(parsed)
			if err != nil {
				fyne.Do(func() { status.SetText(err.Error()) })
				return
			}
			fyne.Do(func() {
				stateMu.Lock()
				page, drama, episodes = parsed, loaded, loaded.Episodes
				stateMu.Unlock()
				checks = map[int]*widget.Check{}
				episodeList.RemoveAll()
				for _, episode := range episodes {
					episode := episode
					check := widget.NewCheck(fmt.Sprintf("Episode %02d  %s", episode.Number, episode.Title), func(bool) { refreshSelection() })
					check.SetChecked(true)
					checks[episode.Number] = check
					episodeList.Add(check)
				}
				episodeList.Refresh()
				title.SetText(loaded.Title)
				meta.SetText(fmt.Sprintf("%d available episodes", len(loaded.Episodes)))
				status.SetText(fmt.Sprintf("Loaded %d episodes from %s", len(loaded.Episodes), parsed.BaseURL))
				refreshSelection()
			})
		}()
	})

	selectAll := widget.NewButton("Select all", func() {
		for _, check := range checks {
			check.SetChecked(true)
		}
		refreshSelection()
	})
	clearAll := widget.NewButton("Clear", func() {
		for _, check := range checks {
			check.SetChecked(false)
		}
		refreshSelection()
	})
	browse := widget.NewButton("Choose folder", func() {
		dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
			if err == nil && uri != nil {
				output.SetText(uri.Path())
			}
		}, w)
	})

	queue.OnTapped = func() {
		stateMu.Lock()
		selected := make([]downloader.Episode, 0, len(checks))
		for _, episode := range episodes {
			if checks[episode.Number].Checked {
				selected = append(selected, episode)
			}
		}
		loadedPage, loadedDrama := page, drama
		stateMu.Unlock()
		workerCount, err := strconv.Atoi(connections.Text)
		if err != nil {
			status.SetText("connections must be a number")
			return
		}
		language := subtitle.Selected
		if len(language) >= 2 {
			language = language[len(language)-3 : len(language)-1]
		}
		request := downloadRequest{Page: loadedPage, Drama: loadedDrama, Episodes: selected, Subtitle: language, Output: output.Text, Connections: workerCount}
		if err := request.validate(); err != nil {
			status.SetText(err.Error())
			return
		}
		queue.Disable()
		go func() {
			root := downloader.DramaFolder(request.Output, request.Drama.Title)
			for _, episode := range request.Episodes {
				episode := episode
				fyne.Do(func() { status.SetText(fmt.Sprintf("Downloading episode %02d...", episode.Number)) })
				client.Connections = request.Connections
				if err := client.DownloadEpisode(request.Page, episode, request.Subtitle, root); err != nil {
					fyne.Do(func() { status.SetText(err.Error()); queue.Enable() })
					return
				}
			}
			fyne.Do(func() {
				status.SetText(fmt.Sprintf("Downloaded %d episode(s) to %s", len(request.Episodes), root))
				queue.Enable()
			})
		}()
	}

	urlRow := container.NewBorder(nil, nil, widget.NewLabel("Drama URL"), fetch, urlEntry)
	tools := container.NewHBox(selectAll, clearAll)
	left := container.NewBorder(container.NewVBox(title, meta, tools), nil, nil, nil, container.NewVScroll(episodeList))
	options := container.NewVBox(
		widget.NewLabelWithStyle("Download options", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Subtitle language"), subtitle,
		widget.NewLabel("Download folder"), container.NewBorder(nil, nil, nil, browse, output),
		widget.NewLabel("Connections per file"), connections,
		layout.NewSpacer(), queue,
	)
	content := container.NewBorder(urlRow, container.NewVBox(status), nil, nil, container.NewHSplit(left, options))
	w.SetContent(content)
	w.ShowAndRun()
}

func defaultOutput() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Downloads", "Dramas")
}
