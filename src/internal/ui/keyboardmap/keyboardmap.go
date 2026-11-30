// Package keyboardmap renders the hotkeys as an HTML picture of a 104-key US QWERTY
// keyboard without the numeric keypad. Every key shows its character, then what it does
// with shift, alone and with ctrl.
package keyboardmap

import (
	"fmt"
	"html"
	"slices"
	"strings"
)

// Binding is an action and the keys that trigger it, as written in the hotkey config
type Binding struct {
	Keys        []string
	Description string
}

type modifier int

const (
	modShift modifier = iota
	modPlain
	modCtrl
	modCount
)

type keyDef struct {
	id      string
	label   string
	width   float64
	spacerW float64
}

// spacer is an empty gap between groups of keys
func spacer(w float64) keyDef { return keyDef{spacerW: w} }

func k(id, label string, width float64) keyDef { return keyDef{id: id, label: label, width: width} }

const (
	rowCount = 6
	keyPgDn  = "pgdn"
)

var shiftedSymbols = map[rune]rune{ //nolint:gochecknoglobals // constant table
	'~': '`', '!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8',
	'(': '9', ')': '0', '_': '-', '+': '=', '{': '[', '}': ']', '|': '\\', ':': ';', '"': '\'',
	'<': ',', '>': '.', '?': '/',
}

var keyAliases = map[string]string{ //nolint:gochecknoglobals // constant table
	"pgdown": keyPgDn, "pagedown": keyPgDn, "pageup": "pgup", "del": "delete", "ins": "insert",
	"escape": "esc", " ": "space", "return": "enter",
}

// symbolKeys are the keys that have a shifted character
var symbolKeys = [][2]string{ //nolint:gochecknoglobals // constant table
	{"`", "~"}, {"1", "!"}, {"2", "@"}, {"3", "#"}, {"4", "$"}, {"5", "%"}, {"6", "^"}, {"7", "&"},
	{"8", "*"}, {"9", "("}, {"0", ")"}, {"-", "_"}, {"=", "+"}, {"[", "{"}, {"]", "}"}, {"\\", "|"},
	{";", ":"}, {"'", "\""}, {",", "<"}, {".", ">"}, {"/", "?"},
}

func symbolLabel(base string) string {
	for _, s := range symbolKeys {
		if s[0] == base {
			return base + " " + s[1]
		}
	}
	return strings.ToUpper(base)
}

//nolint:mnd // key widths are in units of a key
func layout() [rowCount][]keyDef {
	var rows [rowCount][]keyDef
	rows[0] = []keyDef{k("esc", "Esc", 1), spacer(1)}
	for i := 1; i <= 12; i++ {
		rows[0] = append(rows[0], k(fmt.Sprintf("f%d", i), fmt.Sprintf("F%d", i), 1))
		if i%4 == 0 && i < 12 {
			rows[0] = append(rows[0], spacer(0.5))
		}
	}
	rows[0] = append(rows[0], spacer(0.5), k("prtsc", "PrtSc", 1), k("scrlk", "ScrLk", 1), k("pause", "Pause", 1))

	rows[1] = []keyDef{}
	for _, b := range []string{"`", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "-", "="} {
		rows[1] = append(rows[1], k(b, symbolLabel(b), 1))
	}
	rows[1] = append(rows[1], k("backspace", "Backspace", 2), spacer(0.5),
		k("insert", "Ins", 1), k("home", "Home", 1), k("pgup", "PgUp", 1))

	rows[2] = []keyDef{k("tab", "Tab", 1.5)}
	for _, c := range "qwertyuiop" {
		rows[2] = append(rows[2], k(string(c), strings.ToUpper(string(c)), 1))
	}
	rows[2] = append(rows[2], k("[", symbolLabel("["), 1), k("]", symbolLabel("]"), 1), k("\\", symbolLabel("\\"), 1.5),
		spacer(0.5), k("delete", "Del", 1), k("end", "End", 1), k(keyPgDn, "PgDn", 1))

	rows[3] = []keyDef{k("caps", "Caps", 1.75)}
	for _, c := range "asdfghjkl" {
		rows[3] = append(rows[3], k(string(c), strings.ToUpper(string(c)), 1))
	}
	rows[3] = append(rows[3], k(";", symbolLabel(";"), 1), k("'", symbolLabel("'"), 1), k("enter", "Enter", 2.25))

	rows[4] = []keyDef{k("lshift", "Shift", 2.25)}
	for _, c := range "zxcvbnm" {
		rows[4] = append(rows[4], k(string(c), strings.ToUpper(string(c)), 1))
	}
	rows[4] = append(rows[4], k(",", symbolLabel(","), 1), k(".", symbolLabel("."), 1), k("/", symbolLabel("/"), 1),
		k("rshift", "Shift", 2.75), spacer(1.5), k("up", "Up", 1))

	rows[5] = []keyDef{
		k("lctrl", "Ctrl", 1.25), k("lwin", "Win", 1.25), k("lalt", "Alt", 1.25), k("space", "Space", 6.25),
		k("ralt", "Alt", 1.25), k("rwin", "Win", 1.25), k("menu", "Menu", 1.25), k("rctrl", "Ctrl", 1.25),
		spacer(0.5), k("left", "Left", 1), k("down", "Down", 1), k("right", "Right", 1),
	}
	return rows
}

// parseKey splits a key from the hotkey config, like "ctrl+n", "E" or ":", into the id of the
// physical key and the modifier. ok is false for combinations that have no place on the picture.
func parseKey(s string) (string, modifier, bool) {
	mod := modPlain
	for {
		prefix, rest, found := strings.Cut(s, "+")
		if !found || rest == "" {
			break
		}
		var ok bool
		if mod, ok = addModifier(mod, prefix); !ok {
			return "", 0, false
		}
		s = rest
	}
	runes := []rune(s)
	if len(runes) != 1 {
		id := strings.ToLower(s)
		if alias, ok := keyAliases[id]; ok {
			id = alias
		}
		return id, mod, id != ""
	}
	r := runes[0]
	switch {
	case r >= 'A' && r <= 'Z':
		r += 'a' - 'A'
		mod, _ = addModifier(mod, "shift")
	case shiftedSymbols[r] != 0:
		r = shiftedSymbols[r]
		mod, _ = addModifier(mod, "shift")
	}
	// A shifted character with another modifier has no place on the picture
	shifted := runes[0] != r
	return string(r), mod, !shifted || mod == modShift
}

// addModifier applies a modifier name to mod. ok is false for unknown modifiers and for combinations.
func addModifier(mod modifier, name string) (modifier, bool) {
	if mod != modPlain {
		return mod, false
	}
	switch strings.ToLower(name) {
	case "ctrl":
		return modCtrl, true
	case "shift":
		return modShift, true
	}
	return mod, false
}

// Render returns the HTML of the keyboard, to be put into a page
func Render(bindings []Binding) string {
	actions := map[string][modCount][]string{}
	for _, b := range bindings {
		for _, key := range b.Keys {
			id, mod, ok := parseKey(key)
			if !ok {
				continue
			}
			a := actions[id]
			if !slices.Contains(a[mod], b.Description) {
				a[mod] = append(a[mod], b.Description)
			}
			actions[id] = a
		}
	}

	rows := layout()
	total := 0.0
	for _, row := range rows {
		total = max(total, rowWidth(row))
	}

	var sb strings.Builder
	sb.WriteString("<style>" + css + "</style><div id=\"kbw\">")
	sb.WriteString("<div class=\"legend\">A dot on a key means it has an action: " +
		"<span class=\"s\">&#9679;</span> with Shift, <span class=\"p\">&#9679;</span> alone, " +
		"<span class=\"c\">&#9679;</span> with Ctrl. Hover a key to magnify it.</div><div id=\"kb\">")
	for _, row := range rows {
		sb.WriteString("<div class=\"kr\">")
		x := 0.0
		for _, key := range row {
			if key.id == "" {
				fmt.Fprintf(&sb, "<div style=\"width:calc(var(--u)*%g)\"></div>", key.spacerW)
				x += key.spacerW
				continue
			}
			// Keys near the edges open their popup inwards, so that it stays on screen
			side := ""
			switch {
			case x < popupEdge:
				side = " pl"
			case x+key.width > total-popupEdge:
				side = " pr"
			}
			sb.WriteString(renderKey(key, actions[key.id], side))
			x += key.width
		}
		sb.WriteString("</div>")
	}
	sb.WriteString("</div></div>")
	return sb.String()
}

func rowWidth(row []keyDef) float64 {
	w := 0.0
	for _, key := range row {
		w += key.width + key.spacerW
	}
	return w
}

func renderKey(key keyDef, a [modCount][]string, side string) string {
	classes := [modCount]string{"s", "p", "c"}
	names := [modCount]string{"Shift+", "", "Ctrl+"}
	var dots, pop strings.Builder
	for mod := range modCount {
		if len(a[mod]) == 0 {
			continue
		}
		fmt.Fprintf(&dots, "<i class=\"%s\">&#9679;</i>", classes[mod])
		fmt.Fprintf(&pop, "<div class=\"%s r\"><b>%s</b><span>%s</span></div>", classes[mod],
			html.EscapeString(names[mod]+key.label), html.EscapeString(strings.Join(a[mod], " / ")))
	}
	label := html.EscapeString(key.label)
	var sb strings.Builder
	fmt.Fprintf(&sb, "<div class=\"k%s\" style=\"width:calc(var(--u)*%g - 4px)\">", side, key.width)
	fmt.Fprintf(&sb, "<div class=\"l\">%s</div><div class=\"d\">%s</div>", label, dots.String())
	if pop.Len() > 0 {
		fmt.Fprintf(&sb, "<div class=\"pop\"><div class=\"pt\">%s</div>%s</div>", label, pop.String())
	}
	sb.WriteString("</div>")
	return sb.String()
}

const popupEdge = 3

const css = `#kbw{display:flex;flex-direction:column;justify-content:center}
#kb{--u:48px;width:max-content;margin:0 auto}
.kr{display:flex;margin-bottom:4px}
.k{position:relative;box-sizing:border-box;margin:0 2px;height:46px;padding:3px 4px;background:#161b22;border:1px solid #30363d;border-radius:4px}
.k:hover{border-color:#58a6ff;z-index:10}
.k .l{font-weight:bold;font-size:10px;height:14px;color:#c9d1d9;white-space:nowrap;overflow:hidden}
.k .d{font-size:10px;line-height:10px}
.k .d i{font-style:normal;margin-right:2px}
.s{color:#ff6b6b}.p{color:#7ee787}.c{color:#79c0ff}
.k .pop{display:none;position:absolute;top:100%;left:50%;transform:translateX(-50%);margin-top:4px;width:max-content;max-width:360px;min-width:140px;padding:10px 12px;background:#0d1117;border:1px solid #58a6ff;border-radius:6px;box-shadow:0 6px 24px #000a;font-size:14px;line-height:1.4;white-space:normal}
.k.pl .pop{left:0;transform:none}
.k.pr .pop{left:auto;right:0;transform:none}
.k:hover .pop{display:block}
.pop .pt{font-size:22px;font-weight:bold;color:#fff;margin-bottom:4px}
.pop>div{margin:3px 0}
.pop .r{display:flex;margin:0}
.pop .r b{flex:none;min-width:80px;padding:3px 10px 3px 0;border-right:1px solid #888}
.pop .r span{padding:3px 0 3px 10px}
.legend{text-align:center;margin-bottom:12px;font-size:13px}`
