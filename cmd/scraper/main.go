package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"sync"
	"time"

	"github.com/dev-universe/course-scrapper/internal/config"
	"github.com/dev-universe/course-scrapper/internal/crawler"
	"github.com/dev-universe/course-scrapper/internal/output"
)

type Job struct {
	Year   int
	Campus config.Campus
}

func main() {
	cfg, err := config.Load("config.json")
	if err != nil {
		log.Fatal(err)
	}

	cl, err := crawler.NewClient(cfg.RequestsPerSecond, cfg.Burst, cfg.UserAgent)
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()

	// job 큐: year x campus
	var jobs []Job
	for _, y := range cfg.Years {
		for _, c := range cfg.Campuses {
			jobs = append(jobs, Job{Year: y, Campus: c})
		}
	}

	fmt.Printf("Start scraping. years=%v, campuses=%d, rps=%.2f, jobWorkers=%d\n",
		cfg.Years, len(cfg.Campuses), cfg.RequestsPerSecond, cfg.JobsWorkers)

	q := make(chan Job, len(jobs))
	for _, j := range jobs {
		q <- j
	}
	close(q)

	workerN := cfg.JobsWorkers
	var wg sync.WaitGroup
	wg.Add(workerN)

	for i := 0; i < workerN; i++ {
		go func() {
			defer wg.Done()
			for job := range q {
				start := time.Now()

				yearDir := filepath.Join(cfg.OutputDir, fmt.Sprintf("%d", job.Year), job.Campus.Name)
				if err := crawler.EnsureDir(yearDir); err != nil {
					log.Printf("[YR=%d][%s] ensure dir error: %v", job.Year, job.Campus.Name, err)
					continue
				}

				opt := crawler.CrawlOptions{
					BaseURL:  cfg.BaseURL,
					BU:       cfg.BU,
					DL:       cfg.DL,
					Campus:   job.Campus.Name,
					CampusKV: job.Campus.Params,

					PageWorkers:        cfg.PageWorkers,
					ProgressEveryPages: cfg.ProgressEvery,
					ProgressBarWidth:   24,

					MaxPagesSafety: 5000,

					// reliability
					MaxRetries:        5,
					BaseBackoff:       300 * time.Millisecond,
					MaxBackoff:        6 * time.Second,
					SecondPassRetries: 2,
					FailedPagesPath:   filepath.Join(yearDir, "failed_pages.txt"),
					AdaptiveEnabled:   true,
					AdaptiveMinRPS:    3,
					AdaptiveMaxRPS:    cfg.RequestsPerSecond, // 현재 config 상한
					AdaptiveTick:      10 * time.Second,
					HighFailRate:      0.08,
					LowFailRate:       0.01,
					DecreaseFactor:    0.8,
					IncreaseFactor:    1.1,
					MinSamplesPerTick: 30,
				}

				items, crawlErr := crawler.CrawlYearCampus(ctx, cl, job.Year, opt)
				if crawlErr != nil {
					log.Printf("[YR=%d][%s] crawl error (will still save partial): %v", job.Year, job.Campus.Name, crawlErr)
				}

				outPath := filepath.Join(yearDir, "courses.jsonl")
				if err := output.WriteJSONL(outPath, items); err != nil {
					log.Printf("[YR=%d][%s] write jsonl error: %v", job.Year, job.Campus.Name, err)
					continue
				}

				fmt.Printf("[YR=%d][%s] saved %d items -> %s (%.1fs)\n",
					job.Year, job.Campus.Name, len(items), outPath, time.Since(start).Seconds())

				if crawlErr != nil {
					fmt.Printf("[YR=%d][%s] finished WITH ERROR (partial saved)\n", job.Year, job.Campus.Name)
				}
			}
		}()
	}

	wg.Wait()
	fmt.Println("Done.")
}
