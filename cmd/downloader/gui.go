package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"bulkdownloader/internal/downloader"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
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

const emptyEpisodeMessage = "Enter a drama URL above, then click Fetch episodes."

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

func presentationVisible(description, thumbnail string) bool {
	return description != "" || thumbnail != ""
}

func runGUI() {
	a := app.NewWithID("downpour.downloader")
	w := a.NewWindow("Downpour | Native downloader")
	w.Resize(fyne.NewSize(980, 700))

	client := downloader.Client{}
	pause := downloader.NewPause()
	var page downloader.DramaPage
	var drama downloader.Drama
	var episodes []downloader.Episode
	checks := map[int]*widget.Check{}
	var stateMu sync.Mutex
	var queued []downloader.Episode
	var cancelQueue context.CancelFunc
	var paused bool

	urlEntry := widget.NewEntry()
	urlEntry.SetText(defaultDramaURL)
	urlEntry.SetPlaceHolder("https://domain.example/drama/title-slug")
	status := widget.NewLabel("Paste an HTTPS drama URL, then fetch episodes.")
	title := widget.NewLabelWithStyle("No drama loaded", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	meta := widget.NewLabel("")
	description := widget.NewLabel("")
	description.Wrapping = fyne.TextWrapWord
	poster := container.NewMax(widget.NewLabel("No thumbnail"))
	poster.Resize(fyne.NewSize(180, 250))
	description.Hide()
	poster.Hide()
	episodeList := container.NewVBox()
	episodeList.Add(widget.NewLabel(emptyEpisodeMessage))
	subtitle := widget.NewSelect([]string{"English (en)", "Indonesian (id)", "Malay (ms)", "Spanish (es)", "French (fr)"}, nil)
	subtitle.SetSelected("English (en)")
	output := widget.NewEntry()
	output.SetText(defaultOutput())
	connections := widget.NewEntry()
	connections.SetText("4")
	progress := widget.NewProgressBar()
	queue := widget.NewButton("Queue selected", nil)
	queue.Disable()
	startQueue := widget.NewButton("Start queue", nil)
	startQueue.Disable()
	stopQueue := widget.NewButton("Stop", nil)
	stopQueue.Disable()
	pauseBtn := widget.NewButton("Pause", nil)
	pauseBtn.Disable()
	pauseBtn.OnTapped = func() {
		if paused {
			pause.Resume()
			paused = false
			pauseBtn.SetText("Pause")
			status.SetText("Resumed")
		} else {
			pause.Pause()
			paused = true
			pauseBtn.SetText("Resume")
			status.SetText("Paused")
		}
	}
	var header *fyne.Container

	refreshSelection := func() {
		selected := 0
		for _, check := range checks {
			if check.Checked {
				selected++
			}
		}
		queue.SetText(fmt.Sprintf("Queue selected (%d)", selected))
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
		description.Hide()
		poster.Hide()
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
				if loaded.Description != "" {
					description.SetText(loaded.Description)
					description.Show()
				} else {
					description.Hide()
				}
				status.SetText(fmt.Sprintf("Loaded %d episodes from %s", len(loaded.Episodes), parsed.BaseURL))
				refreshSelection()
				if header != nil {
					header.Layout.Layout(header.Objects, header.Size())
					header.Refresh()
				}
			})
			if loaded.Thumbnail != "" {
				if image, err := fetchThumbnail(loaded.Thumbnail); err == nil {
					fyne.Do(func() {
						poster.RemoveAll()
						thumbnail := canvas.NewImageFromResource(image)
						thumbnail.FillMode = canvas.ImageFillContain
						poster.Add(thumbnail)
						poster.Show()
						poster.Refresh()
						if header != nil {
							header.Layout.Layout(header.Objects, header.Size())
							header.Refresh()
						}
					})
				}
			}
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
		queued = queued[:0]
		for _, episode := range episodes {
			if checks[episode.Number].Checked {
				queued = append(queued, episode)
			}
		}
		stateMu.Unlock()
		if len(queued) == 0 {
			return
		}
		startQueue.SetText(fmt.Sprintf("Start queue (%d)", len(queued)))
		startQueue.Enable()
		status.SetText(fmt.Sprintf("Queued %d episode(s)", len(queued)))
	}

	startQueue.OnTapped = func() {
		stateMu.Lock()
		items := append([]downloader.Episode(nil), queued...)
		loadedPage, loadedDrama := page, drama
		stateMu.Unlock()
		if len(items) == 0 {
			return
		}
		workerCount, err := strconv.Atoi(connections.Text)
		if err != nil || workerCount < 1 {
			status.SetText("connections must be a positive number")
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancelQueue = cancel
		startQueue.Disable()
		queue.Disable()
		stopQueue.Enable()
		pause.Resume()
		paused = false
		pauseBtn.SetText("Pause")
		pauseBtn.Enable()
		go func() {
			client.Context = ctx
			client.Pause = pause
			defer func() {
				client.Context = nil
				client.Pause = nil
				pause.Resume()
				cancelQueue = nil
				fyne.Do(func() {
					stopQueue.Disable()
					queue.Enable()
					pauseBtn.Disable()
					pauseBtn.SetText("Pause")
					paused = false
				})
			}()
			root := downloader.DramaFolder(output.Text, loadedDrama.Title)
			for _, episode := range items {
				episode := episode
				fyne.Do(func() { progress.SetValue(0); status.SetText(fmt.Sprintf("Resolving episode %02d...", episode.Number)) })
				client.Connections = workerCount
				client.Progress = func(done, total int64) {
					fyne.Do(func() {
						value := 0.0
						if total > 0 {
							value = float64(done) / float64(total)
						}
						progress.SetValue(value)
						status.SetText(fmt.Sprintf("Downloading episode %02d: %.0f%%", episode.Number, value*100))
					})
				}
				if err := client.DownloadEpisode(loadedPage, episode, selectedLanguage(subtitle.Selected), root); err != nil {
					fyne.Do(func() {
						if ctx.Err() != nil {
							status.SetText("Queue stopped")
						} else {
							status.SetText(err.Error())
						}
					})
					return
				}
			}
			fyne.Do(func() {
				progress.SetValue(1)
				status.SetText(fmt.Sprintf("Downloaded %d episode(s) to %s", len(items), root))
			})
		}()
	}

	stopQueue.OnTapped = func() {
		if cancelQueue != nil {
			cancelQueue()
			status.SetText("Stopping current download...")
		}
	}

	urlRow := container.NewBorder(nil, nil, widget.NewLabel("Drama URL"), fetch, urlEntry)
	tools := container.NewHBox(selectAll, clearAll)
	header = container.NewBorder(nil, nil, poster, nil, container.NewVBox(title, meta, description, tools))
	left := container.NewBorder(header, nil, nil, nil, container.NewVScroll(episodeList))
	folderControls := container.NewVBox(output, browse)
	options := container.NewVBox(
		widget.NewLabelWithStyle("Download options", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Subtitle language"), subtitle,
		widget.NewLabel("Download folder"), folderControls,
		widget.NewLabel("Connections per file"), connections,
		layout.NewSpacer(), container.NewHBox(queue, startQueue, pauseBtn, stopQueue),
	)
	progress.Resize(fyne.NewSize(260, progress.MinSize().Height))
	statusBar := container.NewBorder(nil, nil, status, progress, nil)
	content := container.NewBorder(urlRow, statusBar, nil, nil, container.NewHSplit(left, options))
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

func selectedLanguage(value string) string {
	if len(value) >= 2 {
		return value[len(value)-3 : len(value)-1]
	}
	return value
}

func fetchThumbnail(source string) (fyne.Resource, error) {
	response, err := http.Get(source)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("thumbnail request: %s", response.Status)
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	return fyne.NewStaticResource("thumbnail", data), nil
}
