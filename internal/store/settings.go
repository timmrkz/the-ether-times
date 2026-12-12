package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Default is a setting with its value until Tim changes it.
type Default struct {
	Key         string
	Value       string
	Description string
	// Group is the part of Settings it sits in, one of the Group
	// constants.
	Group string
}

// The parts of Settings a setting sits in, see Default.Group.
const (
	// GroupBudgets holds what each paid API may spend in a month.
	GroupBudgets = "budgets"
	// GroupBrief holds when the brief goes out and how long it is.
	GroupBrief = "brief"
	// GroupEditor holds the editorial brief and the house style the
	// language model reads.
	GroupEditor = "editor"
	// GroupSimulations holds how the simulated editors pick.
	GroupSimulations = "simulations"
)

// Keys of the settings other code reads.
const (
	// XBudget is X's monthly budget, in dollars.
	XBudget = "x_monthly_budget_usd"
	// ExaBudget is Exa's monthly budget, in dollars.
	ExaBudget = "exa_monthly_budget_usd"
	// SendTime is when the brief goes out, as hours and minutes in
	// Berlin.
	SendTime = "send_time"
	// EditorialBrief says what the newsletter covers and for whom.
	EditorialBrief = "editorial_brief"
	// HouseStyle says how a blurb is written.
	HouseStyle = "house_style"
)

// DefaultEditorialBrief is the editorial brief until Tim writes their own.
// It explains the world in plain words to curious people who do not
// follow Ethereum every day, as Tim chose on 12 December 2026. The judge,
// the simulations and the drafting all read it, so one line reaches all
// three.
const DefaultEditorialBrief = `The Ether Times is a daily email that explains what happened on Ethereum in the past 24 hours, in plain words, for curious people who do not follow it every day. It covers what changed in the protocol, in layer 2s, in DeFi and apps, in security and in governance, and the dates that matter next. It picks the news that changes something for people who hold, use or build on Ethereum, and leaves out prices, trading, hype and insider talk that changes nothing yet.`

// DefaultLenses are the simulated editors until Tim edits them, one a
// line, from the spec's Simulations. The one named Tim reads his own
// recent decisions too.
const DefaultLenses = `Protocol researcher: cares about consensus, execution, forks, EIPs and research that changes how Ethereum works
App developer: cares about tools, clients, standards and the changes that affect what developers build and ship
DeFi user: cares about lending, exchanges, stablecoins and what changes for the people who use them
Security: cares about hacks, exploits, audits and the risks people need to know about today
Newcomer: cares about what someone new to Ethereum needs to understand today
Tim: the editorial brief and his own recent decisions`

// Temperature is the temperature the simulations sample at, the one
// number setting that is not whole.
const Temperature = "simulation_temperature"

// Lenses is the simulated editors, one a line, see DefaultLenses.
const Lenses = "lenses"

// DefaultHouseStyle is the house style until Tim writes their own, from
// the spec of 9 December 2026.
const DefaultHouseStyle = `English. Own words. Short sentences. No semicolons. No hype words. Numbers and dates only as the items state them. No quote longer than 15 words. Every claim linked.`

// DefaultFooter is the line at the foot of every brief until Tim writes
// his own.
const DefaultFooter = `Reply to this email with a tip or a correction.`

// The newsletter's subject, heading and the line under it until Tim
// writes his own. The sender is the newsletter's name, so the email names
// itself nowhere else, as Tim found the name three times over in his
// inbox, 11 December 2026. The subject says it is the day's brief, and
// the email starts with the lead story, so a phone's notification reads
// the sender, the day's brief and the news, with nothing twice. No
// banner stands over it, since Gmail cannot swap a picture between a
// light and a dark theme, as Tim chose the same night.
const (
	DefaultSubject  = "{weekday}'s brief · No. {number} · {day}"
	DefaultMasthead = ""
	DefaultDateline = ""
)

// Defaults are every setting there is, in the order Settings shows them.
var Defaults = []Default{
	{XBudget, "40", "Dollars X may cost a month. Collections stop asking X once it is spent", GroupBudgets},
	{ExaBudget, "10", "Dollars Exa may cost a month. Collections stop asking Exa once it is spent", GroupBudgets},
	{SendTime, `"13:00"`, "When the brief goes out, Berlin time, like 13:00", GroupBrief},
	{"story_count_min", "8", "The fewest stories a brief aims for", GroupBrief},
	{"story_count_max", "12", "The most stories a brief aims for", GroupBrief},
	{"reading_seconds", "90", "The longest the brief may take to read, in seconds", GroupBrief},
	{"blurb_words", "40", "How many words a blurb has, from 10 to 80. The language model writes to it, and a draft more than a tenth off is written again. If the model misses again, the closest within a fifth takes its place. Your own edits are never held to it", GroupBrief},
	{"kit_test_tag", `"Test"`, "The tag in Kit that a test email goes to. Give your own address that tag in Kit", GroupBrief},
	{"simulations", "8", "How many simulated editors pick the brief, from 1 to 32", GroupSimulations},
	{Temperature, "0.8", "How freely the simulated editors pick, from 0 for always the same to 2", GroupSimulations},
	{Lenses, mustJSON(DefaultLenses), "The simulated editors, one a line: a name, a colon and what they care about. They pick in turn", GroupSimulations},
	{"draft_variants", "4", "How many drafts the language model writes for each picked story", GroupSimulations},
	{EditorialBrief, mustJSON(DefaultEditorialBrief), "What the newsletter covers and for whom. The language model reads it when it judges, picks and drafts a story", GroupEditor},
	{HouseStyle, mustJSON(DefaultHouseStyle), "How a blurb is written: its tone and its rules, not its length, which is Blurb words. The language model reads it with the last blurbs you published", GroupEditor},
	{"subject", mustJSON(DefaultSubject), "The subject line of the newsletter, what a reader sees in the inbox. {headline} is the first story's headline, {number} the brief's number, {day}, {weekday} and {date} the day it goes out and {minutes} its reading time. The subject field on Preview changes it for one brief", GroupBrief},
	{"masthead", mustJSON(DefaultMasthead), "The heading at the top of the newsletter. {weekday} is the day it goes out. The sender already names the newsletter. Empty for none", GroupBrief},
	{"dateline", mustJSON(DefaultDateline), "The small line under the heading. {weekday} and {date} are the day it goes out, {number} the brief's number and {minutes} its reading time. Empty for none", GroupBrief},
	{"footer", mustJSON(DefaultFooter), "The text at the foot of the newsletter, under a line. Markdown links work, like [Kit](https://kit.com)", GroupBrief},
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func defaultOf(key string) (Default, bool) {
	for _, d := range Defaults {
		if d.Key == key {
			return d, true
		}
	}
	return Default{}, false
}

// Setting is one setting as Settings shows it.
type Setting struct {
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
	Description string          `json:"description"`
	UpdatedAt   time.Time       `json:"updated_at,omitzero"`
	// Kind is number or text, so the window picks the field that fits.
	Kind string `json:"kind"`
	// Group is the part of Settings it sits in, see Default.Group.
	Group string `json:"group"`
	// Min is the least a number setting takes, so the window's arrow
	// keys step no lower, and nil for any other kind.
	Min *int `json:"min,omitempty"`
}

// AllSettings lists every setting with its value now.
func (d *Data) AllSettings() []Setting {
	out := make([]Setting, 0, len(Defaults))
	for _, def := range Defaults {
		s := Setting{Key: def.Key, Value: json.RawMessage(def.Value), Description: def.Description, Kind: "text", Group: def.Group}
		if kindOf(s.Value) == "number" {
			s.Kind = "number"
			least := 0
			s.Min = &least
		}
		if v, ok := d.Settings[def.Key]; ok {
			s.Value, s.UpdatedAt = v.Value, v.UpdatedAt
		}
		out = append(out, s)
	}
	return out
}

// Setting gives one setting.
func (d *Data) Setting(key string) (Setting, bool) {
	for _, s := range d.AllSettings() {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

// SettingText is a setting as Tim typed it, read by the kind of its
// default: a number, with a comma or a full stop, or text as it is.
func SettingText(key, text string) (json.RawMessage, error) {
	def, ok := defaultOf(key)
	if !ok {
		return nil, fmt.Errorf("there is no setting %s", key)
	}
	if kindOf(json.RawMessage(def.Value)) != "number" {
		return json.RawMessage(mustJSON(text)), nil
	}
	n, err := strconv.ParseFloat(strings.Replace(strings.TrimSpace(text), ",", ".", 1), 64)
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
		return nil, errors.New("this takes a number")
	}
	return json.RawMessage(strconv.FormatFloat(n, 'f', -1, 64)), nil
}

// SetSetting changes a setting. The value must be of the same kind as its
// default, a whole number of 0 or more where the default is a number, and
// a value equal to the default takes the change back.
func (d *Data) SetSetting(key string, value json.RawMessage, at time.Time) error {
	def, ok := defaultOf(key)
	if !ok {
		return fmt.Errorf("there is no setting %s", key)
	}
	if kindOf(value) != kindOf(json.RawMessage(def.Value)) {
		return fmt.Errorf("%s takes a %s", key, kindOf(json.RawMessage(def.Value)))
	}
	switch key {
	case EditorialBrief, HouseStyle, "subject":
		var text string
		if err := json.Unmarshal(value, &text); err != nil || strings.TrimSpace(text) == "" {
			return errors.New("it needs some words")
		}
	case SendTime:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		at, err := time.Parse("15:04", strings.TrimSpace(text))
		if err != nil {
			return fmt.Errorf("%q is no time of day like 13:00", text)
		}
		value = json.RawMessage(mustJSON(at.Format("15:04")))
	case "simulations":
		var n float64
		if json.Unmarshal(value, &n) == nil && (n < 1 || n > 32) {
			return errors.New("simulations takes a number from 1 to 32")
		}
	case Temperature:
		var n float64
		if json.Unmarshal(value, &n) == nil && (n < 0 || n > 2) {
			return errors.New("the temperature takes a number from 0 to 2")
		}
	case Lenses:
		var text string
		if err := json.Unmarshal(value, &text); err != nil || strings.TrimSpace(text) == "" {
			return errors.New("it needs one editor at least")
		}
	}
	if kindOf(value) == "number" {
		var n float64
		if err := json.Unmarshal(value, &n); err != nil || n < 0 {
			return fmt.Errorf("%s takes a number of 0 or more", key)
		}
		if n != math.Trunc(n) && key != Temperature {
			return fmt.Errorf("%s takes a whole number", key)
		}
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, value); err != nil {
		return err
	}
	if compact.String() == def.Value {
		delete(d.Settings, key)
		return nil
	}
	d.Settings[key] = SettingValue{Value: compact.Bytes(), UpdatedAt: at}
	return nil
}

func kindOf(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return "nothing"
	}
	switch v.(type) {
	case float64:
		return "number"
	case bool:
		return "yes or no"
	case string:
		return "text"
	case []any:
		return "list"
	case map[string]any:
		return "set of values"
	}
	return "nothing"
}

// Int gives a setting as a whole number, at most math.MaxInt32, since a
// larger number would not turn into an int the same way everywhere.
func (d *Data) Int(key string) int {
	s, _ := d.Setting(key)
	var f float64
	if json.Unmarshal(s.Value, &f) != nil {
		return 0
	}
	return int(min(f, math.MaxInt32))
}

// Float gives a setting as a number.
func (d *Data) Float(key string) float64 {
	s, _ := d.Setting(key)
	var f float64
	if json.Unmarshal(s.Value, &f) != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0
	}
	return f
}

// Text gives a setting that is text.
func (d *Data) Text(key string) string {
	s, _ := d.Setting(key)
	var t string
	if json.Unmarshal(s.Value, &t) != nil {
		return ""
	}
	return t
}
