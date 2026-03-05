package crawler

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type CrawlOptions struct {
	BaseURL  string
	BU       string
	DL       string
	Campus   string
	CampusKV map[string]string

	PageWorkers int

	ProgressEveryPages int
	ProgressBarWidth   int

	MaxPagesSafety int

	// Reliability
	MaxRetries        int
	BaseBackoff       time.Duration
	MaxBackoff        time.Duration
	SecondPassRetries int
	FailedPagesPath   string

	// ✅ Adaptive throttle
	AdaptiveEnabled   bool
	AdaptiveMinRPS    float64       // e.g. 3
	AdaptiveMaxRPS    float64       // e.g. 20 (보통 config rps 근처)
	AdaptiveTick      time.Duration // e.g. 10s
	HighFailRate      float64       // e.g. 0.08 (8% 넘으면 내림)
	LowFailRate       float64       // e.g. 0.01 (1% 미만이면 올림)
	DecreaseFactor    float64       // e.g. 0.8
	IncreaseFactor    float64       // e.g. 1.1
	MinSamplesPerTick int           // e.g. 30 (샘플 적으면 조절 안 함)
}

func startRoot(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/"
}

func firstPageURL(baseURL string, year int, bu, dl string, campusKV map[string]string) string {
	u, _ := url.Parse(startRoot(baseURL))
	q := u.Query()

	q.Set("__EVENTTARGET", "")
	q.Set("__EVENTARGUMENT", "")
	q.Set("__VIEWSTATEGENERATOR", "309A73F1")

	q.Set("YR", fmt.Sprintf("%d", year))
	q.Set("BU", bu)
	q.Set("DL", dl)

	q.Set("KW", "")
	q.Set("KM", "")
	q.Set("KI", "")
	q.Set("GB1B_0", "")
	q.Set("GKB", "")
	q.Set("ST", "")

	for k, v := range campusKV {
		q.Set(k, v)
	}

	q.Set("ctl00$CPH1$btnKensaku", "検索/Search")
	q.Set("PG", "1")
	q.Set("PC", "")
	q.Set("PI", "0")

	u.RawQuery = q.Encode()
	return u.String()
}

func buildPageURL(baseURL string, year int, bu, dl string, campusKV map[string]string, pg int, pc int) string {
	u, _ := url.Parse(startRoot(baseURL))
	q := u.Query()

	q.Set("__EVENTTARGET", "ctl00$CPH1$rptPagerB$ctl02$lnkPage")
	q.Set("__EVENTARGUMENT", "")
	q.Set("__VIEWSTATEGENERATOR", "309A73F1")

	q.Set("YR", fmt.Sprintf("%d", year))
	q.Set("BU", bu)
	q.Set("DL", dl)

	q.Set("KW", "")
	q.Set("KM", "")
	q.Set("KI", "")
	q.Set("GB1B_0", "")
	q.Set("GKB", "")
	q.Set("ST", "")

	for k, v := range campusKV {
		q.Set(k, v)
	}

	q.Set("PG", strconv.Itoa(pg))
	q.Set("PC", strconv.Itoa(pc))
	q.Set("PI", "0")

	u.RawQuery = q.Encode()
	return u.String()
}

var pageInfoRe = regexp.MustCompile(`検索結果：\s*\d+\s*件\s*\d+\s*／\s*(\d+)\s*ページ`)

func detectTotalPagesFromText(doc *goquery.Document) int {
	txt := strings.Join(strings.Fields(doc.Text()), " ")
	m := pageInfoRe.FindStringSubmatch(txt)
	if len(m) != 2 {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}

type pageResult struct {
	pg    int
	items []CourseItem
	err   error
}

func formatDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d.Seconds())
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func renderBar(width int, done int, total int) string {
	if width <= 0 {
		width = 24
	}
	if total <= 0 {
		return "[" + strings.Repeat("░", width) + "]"
	}
	if done < 0 {
		done = 0
	}
	if done > total {
		done = total
	}
	filled := int(float64(width) * (float64(done) / float64(total)))
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func printProgress(year int, campus string, done int, total int, uniqueItems int, delta int, errs int64, started time.Time, barWidth int) {
	elapsed := time.Since(started)

	pagesPerSec := 0.0
	itemsPerSec := 0.0
	if elapsed.Seconds() > 0 {
		pagesPerSec = float64(done) / elapsed.Seconds()
		itemsPerSec = float64(uniqueItems) / elapsed.Seconds()
	}

	var eta time.Duration
	if done > 0 && total > 0 && pagesPerSec > 0 {
		remain := float64(total-done) / pagesPerSec
		eta = time.Duration(remain * float64(time.Second))
	}

	pct := 0
	if total > 0 {
		pct = int(float64(done) / float64(total) * 100.0)
		if pct > 100 {
			pct = 100
		}
	}

	bar := renderBar(barWidth, done, total)

	fmt.Printf("%d %s  %s  %d/%d (%d%%)  items=%d (+%d)  err=%d  %.2f p/s  %.1f it/s  elapsed=%s  eta=%s\n",
		year, campus, bar, done, total, pct,
		uniqueItems, delta, errs,
		pagesPerSec, itemsPerSec,
		formatDur(elapsed), formatDur(eta),
	)
}

func courseKey(it CourseItem) string {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.TrimSpace(s)), " ") }
	return strings.Join([]string{
		norm(it.DetailURL),
		strconv.Itoa(it.RowIndex),
		norm(it.Period),
		norm(it.Title),
		norm(it.Instructor),
		norm(it.Credits),
		norm(it.Faculty),
		norm(it.GradeClass),
	}, "|")
}

func backoff(attempt int, base, max time.Duration) time.Duration {
	d := base * time.Duration(1<<attempt)
	if d > max {
		return max
	}
	return d
}

func ensureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

func filepathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i <= 0 {
		return "."
	}
	return p[:i]
}

func writeFailedPages(path string, pages []int) error {
	if path == "" {
		return nil
	}
	if err := ensureDir(filepathDir(path)); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := bufio.NewWriter(f)
	for _, pg := range pages {
		fmt.Fprintf(w, "%d\n", pg)
	}
	return w.Flush()
}

func expectedCount(pg int, totalPages int) (min int, max int) {
	if pg == totalPages {
		return 1, 20
	}
	return 20, 20
}

func validatePage(pg int, totalPages int, doc *goquery.Document, items []CourseItem) error {
	if doc.Find(`table[id*="gvw_kensaku"]`).Length() == 0 {
		return fmt.Errorf("no result table on pg=%d", pg)
	}
	min, max := expectedCount(pg, totalPages)
	n := len(items)
	if n < min || n > max {
		return fmt.Errorf("unexpected item count on pg=%d: got=%d expected=%d..%d", pg, n, min, max)
	}
	return nil
}

// ----- adaptive throttle stats -----
type statEvent struct {
	ok bool
}

func startAdaptiveController(cl *Client, opt CrawlOptions, stats <-chan statEvent) func() {
	if !opt.AdaptiveEnabled {
		return func() {}
	}

	minR := opt.AdaptiveMinRPS
	maxR := opt.AdaptiveMaxRPS
	if minR <= 0 {
		minR = 3
	}
	if maxR <= 0 {
		maxR = minR
	}
	tick := opt.AdaptiveTick
	if tick <= 0 {
		tick = 10 * time.Second
	}
	hi := opt.HighFailRate
	lo := opt.LowFailRate
	if hi <= 0 {
		hi = 0.08
	}
	if lo <= 0 {
		lo = 0.01
	}
	dec := opt.DecreaseFactor
	inc := opt.IncreaseFactor
	if dec <= 0 || dec >= 1 {
		dec = 0.8
	}
	if inc <= 1 {
		inc = 1.1
	}
	minSamples := opt.MinSamplesPerTick
	if minSamples <= 0 {
		minSamples = 30
	}

	stop := make(chan struct{})

	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()

		var total int
		var fails int

		for {
			select {
			case <-stop:
				return
			case ev := <-stats:
				total++
				if !ev.ok {
					fails++
				}
			case <-t.C:
				if total < minSamples {
					// 샘플 너무 적으면 조절 안 함
					total, fails = 0, 0
					continue
				}

				failRate := float64(fails) / float64(total)
				curR, curB := cl.GetRate()
				newR := curR

				if failRate >= hi {
					newR = curR * dec
					if newR < minR {
						newR = minR
					}
				} else if failRate <= lo {
					newR = curR * inc
					if newR > maxR {
						newR = maxR
					}
				}

				// burst도 rps에 비례해 적당히 맞춤
				newB := curB
				if newB < int(newR*2) {
					newB = int(newR * 2)
				}
				if newB < 1 {
					newB = 1
				}

				if newR != curR {
					cl.SetRate(newR, newB)
					fmt.Printf("[adaptive] failRate=%.1f%% sample=%d rps %.1f -> %.1f (burst=%d)\n",
						failRate*100, total, curR, newR, newB)
				}

				total, fails = 0, 0
			}
		}
	}()

	return func() { close(stop) }
}

func CrawlYearCampus(ctx context.Context, cl *Client, year int, opt CrawlOptions) ([]CourseItem, error) {
	if opt.PageWorkers <= 0 {
		opt.PageWorkers = 10
	}
	if opt.ProgressBarWidth <= 0 {
		opt.ProgressBarWidth = 24
	}
	if opt.MaxRetries <= 0 {
		opt.MaxRetries = 5
	}
	if opt.BaseBackoff <= 0 {
		opt.BaseBackoff = 300 * time.Millisecond
	}
	if opt.MaxBackoff <= 0 {
		opt.MaxBackoff = 6 * time.Second
	}
	if opt.SecondPassRetries < 0 {
		opt.SecondPassRetries = 0
	}
	if opt.MaxPagesSafety <= 0 {
		opt.MaxPagesSafety = 5000
	}

	// adaptive defaults based on current client rate (max)
	if opt.AdaptiveEnabled && opt.AdaptiveMaxRPS <= 0 {
		r, _ := cl.GetRate()
		opt.AdaptiveMaxRPS = r
	}

	started := time.Now()

	statsCh := make(chan statEvent, 1000)
	stopAdaptive := startAdaptiveController(cl, opt, statsCh)
	defer stopAdaptive()

	if opt.ProgressEveryPages > 0 {
		fmt.Printf("%d %s  fetching first page...\n", year, opt.Campus)
	}

	u1 := firstPageURL(opt.BaseURL, year, opt.BU, opt.DL, opt.CampusKV)
	resp, err := cl.Get(ctx, u1)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}

	if doc.Find(`table[id*="gvw_kensaku"]`).Length() == 0 {
		return nil, fmt.Errorf("first page has no result table (gvw_kensaku). URL=%s", u1)
	}

	totalPages := detectTotalPagesFromText(doc)
	if totalPages <= 0 {
		return nil, fmt.Errorf("failed to detect total pages from text (検索結果...ページ). URL=%s", u1)
	}
	if totalPages > opt.MaxPagesSafety {
		return nil, fmt.Errorf("totalPages=%d exceeds MaxPagesSafety=%d", totalPages, opt.MaxPagesSafety)
	}

	page1Items, _ := ParseResultPage(year, opt.Campus, u1, doc)
	if err := validatePage(1, totalPages, doc, page1Items); err != nil {
		return nil, fmt.Errorf("first page invalid: %v (URL=%s)", err, u1)
	}

	seen := make(map[string]struct{}, totalPages*25)
	out := make([]CourseItem, 0, totalPages*20)

	addItems := func(items []CourseItem) int {
		added := 0
		for _, it := range items {
			if strings.TrimSpace(it.DetailURL) == "" && strings.TrimSpace(it.Title) == "" {
				continue
			}
			k := courseKey(it)
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, it)
			added++
		}
		return added
	}

	delta1 := addItems(page1Items)

	var donePages int64 = 1
	var errCount int64 = 0
	lastReportedPages := int64(0)
	lastReportedItems := 0

	if opt.ProgressEveryPages > 0 {
		printProgress(year, opt.Campus, int(donePages), totalPages, len(out), delta1, errCount, started, opt.ProgressBarWidth)
		lastReportedPages = donePages
		lastReportedItems = len(out)
	}

	runPass := func(pages []int, retries int) (failed []int) {
		jobs := make(chan int, 200)
		results := make(chan pageResult, 200)

		var wg sync.WaitGroup
		wg.Add(opt.PageWorkers)

		worker := func() {
			defer wg.Done()
			for pg := range jobs {
				var lastErr error
				var finalItems []CourseItem

				for attempt := 0; attempt <= retries; attempt++ {
					urlp := buildPageURL(opt.BaseURL, year, opt.BU, opt.DL, opt.CampusKV, pg, totalPages)

					r, err := cl.Get(ctx, urlp)
					if err != nil {
						lastErr = err
					} else {
						d, derr := goquery.NewDocumentFromReader(r.Body)
						r.Body.Close()
						if derr != nil {
							lastErr = derr
						} else {
							items, _ := ParseResultPage(year, opt.Campus, urlp, d)
							if vErr := validatePage(pg, totalPages, d, items); vErr != nil {
								lastErr = vErr
							} else {
								finalItems = items
								lastErr = nil
								break
							}
						}
					}

					sleep := backoff(attempt, opt.BaseBackoff, opt.MaxBackoff)
					sleep += time.Duration((pg%17)+(attempt%7)) * 30 * time.Millisecond
					time.Sleep(sleep)
				}

				if lastErr != nil {
					results <- pageResult{pg: pg, err: lastErr}
				} else {
					results <- pageResult{pg: pg, items: finalItems}
				}
			}
		}

		for i := 0; i < opt.PageWorkers; i++ {
			go worker()
		}

		go func() {
			for _, pg := range pages {
				jobs <- pg
			}
			close(jobs)
			wg.Wait()
			close(results)
		}()

		for res := range results {
			if res.err != nil {
				atomic.AddInt64(&errCount, 1)
				failed = append(failed, res.pg)
				statsCh <- statEvent{ok: false}
			} else {
				addItems(res.items)
				statsCh <- statEvent{ok: true}
			}

			cur := atomic.AddInt64(&donePages, 1)
			if opt.ProgressEveryPages > 0 {
				if (cur-lastReportedPages) >= int64(opt.ProgressEveryPages) || cur == int64(totalPages) {
					delta := len(out) - lastReportedItems
					printProgress(year, opt.Campus, int(cur), totalPages, len(out), delta, atomic.LoadInt64(&errCount), started, opt.ProgressBarWidth)
					lastReportedPages = cur
					lastReportedItems = len(out)
				}
			}
		}

		sort.Ints(failed)
		return failed
	}

	pass1Pages := make([]int, 0, totalPages-1)
	for pg := 2; pg <= totalPages; pg++ {
		pass1Pages = append(pass1Pages, pg)
	}

	failed1 := runPass(pass1Pages, opt.MaxRetries)

	failedFinal := failed1
	if len(failed1) > 0 && opt.SecondPassRetries > 0 {
		failedFinal = runPass(failed1, opt.SecondPassRetries)
	}

	_ = writeFailedPages(opt.FailedPagesPath, failedFinal)

	sort.Slice(out, func(i, j int) bool {
		if out[i].Period != out[j].Period {
			return out[i].Period < out[j].Period
		}
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		if out[i].Instructor != out[j].Instructor {
			return out[i].Instructor < out[j].Instructor
		}
		return out[i].RowIndex < out[j].RowIndex
	})

	if len(failedFinal) > 0 {
		return out, fmt.Errorf("completed with %d failed pages (see %s)", len(failedFinal), opt.FailedPagesPath)
	}
	return out, nil
}
