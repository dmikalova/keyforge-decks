package server

import (
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

func TestToggleFacet(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct{ src, term, want string }{
		{"", "set:WoE", "set:windsofexchange"},
		{"set:woe", "set:WoE", ""},
		{"set:windsofexchange house:mars", "-set:WoE", "house:mars and -set:windsofexchange"},
		{"-set:woe", "-set:WoE", ""},
		{"-set:woe", "set:WoE", ""},
		{"house:Mars", "house:mars", ""},
		{`house:"Star Alliance"`, "house:staralliance", ""},
		{"", "-is:maverick", "-is:maverick"},
		{"is:maverick", "is:maverick", ""},
		{"house:mars or house:brobnar", "house:mars", "house:brobnar"},
		{
			"(house:mars or house:brobnar or house:ekwidon) set:woe",
			"house:brobnar",
			"(house:mars or house:ekwidon) and set:windsofexchange",
		},
		{"house:mars,brobnar", "house:brobnar", "house:mars"},
		{
			"(house:mars or set:woe)",
			"house:mars",
			"(house:mars or set:windsofexchange) and house:mars",
		},
		// The canonical form has an explicit "and".
		{"set:windsofexchange and house:mars", "set:WoE", "house:mars"},
		{"house:mars and set:windsofexchange", "set:WoE", "house:mars"},
		{"name:ooze and set:woe and big", "set:WoE", "name:ooze and big"},
		{"name:ooze set:woe big", "set:WoE", "name:ooze and big"},
		{"hous:x", "set:WoE", "hous:x set:WoE"},
		{"house:mars", "nocolon", "house:mars"},
	}

	for _, c := range cases {
		if got := toggleFacet(x, c.src, c.term); got != c.want {
			t.Errorf("toggleFacet(%q, %q) = %q, want %q", c.src, c.term, got, c.want)
		}
	}
}

func TestEdits(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	check := func(label, got, want string) {
		t.Helper()

		if got != want {
			t.Errorf("%s = %q, want %q", label, got, want)
		}
	}

	check(
		"name",
		setName(x, `name:ooze house:mars -name:x`, ` the "big" one `),
		`house:mars and name:"the big one"`,
	)
	check("name off", setName(x, `name:ooze house:mars`, ""), "house:mars")
	check("name of an error", setName(x, "hous:x", "a"), "hous:x")

	check(
		"range",
		setRange(x, "power>=3 power<9 house:mars", "power", "", "50", "70"),
		"house:mars and power:50..70",
	)
	check("range lo", setRange(x, "", "type", "creature", "12", ""), "type:creature>=12")
	check("range hi", setRange(x, "type:creature>=12", "type", "creature", "", "x"), "")
	check("range hi only", setRange(x, "", "amber", "", "", "9"), "amber<=9")
	check(
		"flag range",
		setRange(x, "is:maverick", "is", "maverick", "", "3"),
		"card(is:maverick)<=3",
	)
	check("flag range lo", setRange(x, "", "is", "maverick", "2", ""), "card(is:maverick)>=2")
	check("flag range one", setRange(x, "", "is", "maverick", "1", "4"),
		"is:maverick and card(is:maverick)<=4")
	check(
		"flag range again",
		setRange(x, "card(is:maverick)>=2 house:mars", "is", "maverick", "3", ""),
		"house:mars and card(is:maverick)>=3",
	)

	q, err := x.Parse("is:maverick house:mars")
	if err != nil {
		t.Fatal(err)
	}

	if lo, hi := rangeOf(q, "is", "maverick"); lo != "1" || hi != "" {
		t.Errorf("rangeOf(is:maverick) = %q, %q, want 1 and none", lo, hi)
	}

	for src, want := range map[string][2]string{
		"is:maverick and card(is:maverick)<=4": {"1", "4"},
		"card(is:maverick)>2":                  {"3", ""},
		"-is:maverick":                         {"", "0"},
		"card(is:maverick house:mars)>=2":      {"", ""},
	} {
		q, err := x.Parse(src)
		if err != nil {
			t.Fatal(err)
		}

		if lo, hi := rangeOf(q, "is", "maverick"); lo != want[0] || hi != want[1] {
			t.Errorf("rangeOf(%s) = %q, %q, want %q", src, lo, hi, want)
		}
	}
	check("range of another field", setRange(x, "", "name", "", "1", "2"), "")
	check("range of an error", setRange(x, "hous:x", "power", "", "1", "2"), "hous:x")

	check("card", addCard(x, "house:mars", ` "Bumpsy" `, 2), `house:mars and card("Bumpsy")>=2`)
	check("card once", addCard(x, "", "bumpsy", 1), `card("bumpsy")`)
	check("card empty", addCard(x, "house:mars", " ", 1), "house:mars")
	check("drop", dropTerm(x, `card("bumpsy")>=2 house:mars`, `cards("bumpsy")>=2`), "house:mars")
	check("drop of an error", dropTerm(x, "hous:x", "a"), "hous:x")

	check("order", withOrder(x, "sort:name order:asc", "desc"), "sort:name order:desc")
	check("order default", withOrder(x, "sort:name order:asc", ""), "sort:name")
	check("order of an error", withOrder(x, "hous:x", "asc"), "hous:x")

	for src, want := range map[string]string{
		"power:50..70":      "50-70",
		"power>=5 power<=9": "5-9",
		"power>4 power<10":  "5-9",
		"power=7":           "7-7",
		"house:mars":        "-",
	} {
		q, err := x.Parse(src)
		if err != nil {
			t.Fatal(err)
		}

		lo, hi := rangeOf(q, "power", "")
		if got := lo + "-" + hi; got != want {
			t.Errorf("rangeOf(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestControls(t *testing.T) {
	e := newEnv(t, Options{})

	src := `name:ooze -set:dt house:mars is:enhanced card("bumpsy")>=2 power:50..70 sort:name order:asc`
	body := e.get("/?q=" + url.QueryEscape(src)).Body.String()

	expectContains(t, "controls", body,
		`id="c-name" type="search" value="ooze"`,
		`class="excluded"`, `data-term="set:DT"`,
		`card(&#34;bumpsy&#34;)&gt;=2`,
		`data-field="power"`, `value="50"`, `value="70"`,
		`<span class="mk-facet-mode" data-mode="alpha" aria-hidden="true"></span>`,
	)

	if n := strings.Count(body, `class="active"`); n != 3 {
		t.Errorf("%d active values, want house:mars, is:enhanced and the Name sort", n)
	}

	expectContains(
		t,
		"error",
		e.get("/?q=hous:x").Body.String(),
		"Fix the query to use the filters",
	)
}

func TestLiveControls(t *testing.T) {
	e := newEnv(t, Options{})

	cases := map[string]string{
		"/results?op=toggle&term=" + url.QueryEscape("-house:mars"):  `"q":"-house:mars"`,
		"/results?op=name&value=ooze":                                `"q":"name:ooze"`,
		"/results?op=range&field=power&min=50&max=":                  `"q":"power\u003e=50"`,
		"/results?op=card&name=bumpsy&copies=2":                      `"q":"card(\"bumpsy\")\u003e=2"`,
		"/results?op=drop&term=" + url.QueryEscape(`card("bumpsy")`): `"q":""`,
		"/results?op=sort&key=seen":                                  `"q":"order:asc"`,
	}

	for target, want := range cases {
		src := ""
		if strings.Contains(target, "op=drop") {
			src = `card("bumpsy")`
		}

		expectContains(t, target, e.live(target, src), want)
	}
}
