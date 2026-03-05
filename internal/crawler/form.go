package crawler

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// ExtractFormValues collects current form fields from the page
// to mimic browser postback behavior (ASP.NET WebForms).
func ExtractFormValues(doc *goquery.Document) url.Values {
	form := url.Values{}

	// input
	doc.Find("input[name]").Each(func(_ int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}

		typ, _ := s.Attr("type")
		typ = strings.ToLower(strings.TrimSpace(typ))

		// ignore file inputs
		if typ == "file" {
			return
		}

		// checkbox/radio: include only if checked
		if typ == "checkbox" || typ == "radio" {
			if _, ok := s.Attr("checked"); !ok {
				return
			}
			val, _ := s.Attr("value")
			val = strings.TrimSpace(val)
			if val == "" {
				val = "on"
			}
			form.Set(name, val)
			return
		}

		// normal input
		val, _ := s.Attr("value")
		form.Set(name, val)
	})

	// textarea
	doc.Find("textarea[name]").Each(func(_ int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		form.Set(name, s.Text())
	})

	// select
	doc.Find("select[name]").Each(func(_ int, sel *goquery.Selection) {
		name, _ := sel.Attr("name")
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}

		// selected option 우선
		opt := sel.Find("option[selected]").First()
		if opt.Length() == 0 {
			opt = sel.Find("option").First()
		}
		val, _ := opt.Attr("value")
		form.Set(name, val)
	})

	return form
}
