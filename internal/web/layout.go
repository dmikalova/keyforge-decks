package web

import "github.com/a-h/templ"

// langAttrs are the data attributes of the language choice in the Display
// dialog: ui.js reads them from the closest dialog of a language button.
func langAttrs(c Chrome) templ.Attributes {
	s := c.Lang.Setting
	if s == nil || len(s.Languages) < 2 {
		return nil
	}

	a := templ.Attributes{
		"data-mk-cookie":  s.CookieName(),
		"data-mk-param":   s.ParamName(),
		"data-mk-default": s.DefaultCode(),
	}
	if s.Domain != "" {
		a["data-mk-domain"] = s.Domain
	}

	return a
}
