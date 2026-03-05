package crawler

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type CourseItem struct {
	Year       int    `json:"year"`
	Campus     string `json:"campus"`
	ResultPage string `json:"resultPage"`
	DetailURL  string `json:"detailUrl"`

	RowIndex int `json:"rowIndex"` // ✅ 추가: 페이지 내 row index (0~)

	Period     string `json:"period,omitempty"`
	Title      string `json:"title,omitempty"`
	Instructor string `json:"instructor,omitempty"`
	Credits    string `json:"credits,omitempty"`
	Faculty    string `json:"faculty,omitempty"`
	GradeClass string `json:"gradeClass,omitempty"`
}

var doPostBackRe = regexp.MustCompile(`__doPostBack\('([^']*)','([^']*)'\)`)
var shousaiIdxRe = regexp.MustCompile(`lnkShousai_(\d+)$`)

func ParseResultPage(year int, campus string, pageURL string, doc *goquery.Document) (items []CourseItem, nextTarget string) {
	table := doc.Find(`table[id*="gvw_kensaku"]`).First()
	if table.Length() == 0 {
		return nil, ""
	}

	table.Find(`a[id*="lnkShousai_"]`).Each(func(_ int, a *goquery.Selection) {
		id, _ := a.Attr("id")
		id = strings.TrimSpace(id)

		m := shousaiIdxRe.FindStringSubmatch(id)
		if len(m) != 2 {
			return
		}
		idxStr := m[1]
		idx, _ := strconv.Atoi(idxStr)

		href, _ := a.Attr("href")
		href = strings.TrimSpace(href)
		if href == "" {
			return
		}
		href = html.UnescapeString(href)
		detail := resolve(pageURL, href)

		jigen := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblJigen_%s`, idxStr)).Text())
		kamoku := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblKamoku_%s`, idxStr)).Text())
		kyouin := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblKyouin_%s`, idxStr)).Text())
		tani := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblTani_%s`, idxStr)).Text())
		kaikou := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblKaikou_%s`, idxStr)).Text())
		hyClass := strings.TrimSpace(doc.Find(fmt.Sprintf(`#CPH1_gvw_kensaku_lblHyoujiClass_%s`, idxStr)).Text())

		items = append(items, CourseItem{
			Year:       year,
			Campus:     campus,
			ResultPage: pageURL,
			DetailURL:  detail,

			RowIndex: idx,

			Period:     jigen,
			Title:      kamoku,
			Instructor: kyouin,
			Credits:    tani,
			Faculty:    kaikou,
			GradeClass: hyClass,
		})
	})

	// nextTarget (필요 시)
	var candidate string
	doc.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		href = strings.TrimSpace(href)
		if !strings.Contains(href, "__doPostBack(") {
			return true
		}
		m := doPostBackRe.FindStringSubmatch(href)
		if len(m) != 3 {
			return true
		}
		tgt := m[1]
		if !strings.Contains(tgt, "rptPager") {
			return true
		}
		low := strings.ToLower(tgt)
		if strings.Contains(low, "lnknext") {
			nextTarget = tgt
			return false
		}
		if candidate == "" && strings.Contains(low, "lnkpage") {
			candidate = tgt
		}
		return true
	})
	if nextTarget == "" {
		nextTarget = candidate
	}

	return items, nextTarget
}

func resolve(base, href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	if u.IsAbs() {
		return u.String()
	}
	b, err := url.Parse(base)
	if err != nil {
		return href
	}
	return b.ResolveReference(u).String()
}
