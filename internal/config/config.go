package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

type Campus struct {
	Name   string            `json:"name"`
	Params map[string]string `json:"params"`
}

type Config struct {
	BaseURL           string   `json:"base_url"`
	Years             []int    `json:"years"`
	BU                string   `json:"bu"`
	DL                string   `json:"dl"`
	RequestsPerSecond float64  `json:"requests_per_second"`
	Burst             int      `json:"burst"`
	JobsWorkers       int      `json:"jobs_workers"`
	PageWorkers       int      `json:"page_workers"`
	OutputDir         string   `json:"output_dir"`
	UserAgent         string   `json:"user_agent"`
	ProgressEvery     int      `json:"progress_every_pages"`
	Campuses          []Campus `json:"campuses"`

	// total_pages_override[yearStr][campusName] = totalPages
	TotalPagesOverride map[string]map[string]int `json:"total_pages_override"`
}

func (c Config) TotalPagesFor(year int, campusName string) (int, bool) {
	if c.TotalPagesOverride == nil {
		return 0, false
	}
	ys := strconv.Itoa(year)
	m, ok := c.TotalPagesOverride[ys]
	if !ok || m == nil {
		return 0, false
	}
	n, ok := m[campusName]
	if !ok || n <= 0 {
		return 0, false
	}
	return n, true
}

func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	// defaults
	if c.BaseURL == "" {
		c.BaseURL = "https://syllabus.aoyama.ac.jp/"
	}
	if c.BU == "" {
		c.BU = "BU1"
	}
	if c.DL == "" {
		c.DL = "ja"
	}
	if c.RequestsPerSecond <= 0 {
		c.RequestsPerSecond = 5.0
	}
	if c.Burst <= 0 {
		c.Burst = 10
	}
	if c.JobsWorkers <= 0 {
		c.JobsWorkers = 1
	}
	if c.PageWorkers <= 0 {
		c.PageWorkers = 10
	}
	if c.OutputDir == "" {
		c.OutputDir = "data"
	}
	if c.UserAgent == "" {
		c.UserAgent = "Mozilla/5.0 (compatible; aoyama-course-scraper/1.0)"
	}
	if c.ProgressEvery <= 0 {
		c.ProgressEvery = 25
	}
	if len(c.Campuses) == 0 {
		c.Campuses = []Campus{{Name: "both", Params: map[string]string{"CP1": "on", "CP4": "on"}}}
	}

	return c, nil
}
