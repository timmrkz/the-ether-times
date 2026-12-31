package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/browser"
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
	// GroupPublish holds the places the brief goes out to, each switched
	// on or off, with what each needs.
	GroupPublish = "publish"
	// GroupEditor holds the editorial brief and the house style the
	// language model reads, and how many drafts it writes.
	GroupEditor = "editor"
	// GroupLinks holds where the links of the app open.
	GroupLinks = "links"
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
	// ReaderKnows is the words the reader knows, which a draft never
	// explains.
	ReaderKnows = "reader_knows"
	// HouseWords is how the house writes words that are written more
	// than one way, one a line, see internal/stories.HouseWords.
	HouseWords = "house_words"
	// ResearchQuestions are the questions research serves on a story,
	// one a line, see internal/research.
	ResearchQuestions = "research_questions"
	// PublishGhost and PublishSubstack switch each place the brief goes
	// out to on or off, every place on at once, as Tim chose on 18
	// December 2026. Ghost takes the brief by its API, in Kit's place, as
	// Tim asked on 24 December 2026, off until its site is set up, and
	// GhostAddress is the host of that site's admin. GhostTestTo is the
	// address a test email goes to, a subscriber's, since a test goes out as
	// the brief does, "" for the one on the user's own profile there.
	// Substack has no way
	// for an app to post, so the brief is handed to it by the clipboard,
	// see internal/publish. SubstackAddress is the address of the
	// publication on Substack, its host alone. PublishX posts the brief
	// on X as a thread once its email went out, through Ghost or Substack,
	// or alone when neither is on, while X is connected in Settings, as
	// Tim asked on 19 December 2026.
	// PublishFarcaster casts it on Farcaster the same way, off until Tim
	// has the account, as he asked on 19 December 2026, its first cast
	// into the channel FarcasterChannel, see ChannelID.
	PublishGhost     = "publish_ghost"
	PublishSubstack  = "publish_substack"
	PublishX         = "publish_x"
	PublishFarcaster = "publish_farcaster"
	GhostAddress     = "ghost_address"
	GhostTestTo      = "ghost_test_to"
	SubstackAddress  = "substack_address"
	FarcasterChannel = "farcaster_channel"
	// CheckSpelling is whether the Mac checks the spelling and the grammar
	// of the words typed in the app, as Tim asked on 30 December 2026. The
	// window reads it, see frontend/src/lib/spelling.svelte.ts.
	CheckSpelling = "check_spelling"
	// LinksProfile is the Profile Path of the browser profile links open
	// in. It is kept as Data.LinksOpen, its browser and its folder.
	LinksProfile = "links_profile"
)

// DefaultEditorialBrief is the editorial brief until Tim writes their own.
// It explains the world in plain words to curious people who do not
// follow Ethereum every day, as Tim chose on 12 December 2026. The judge
// and the drafting both read it, so one line reaches both. Its last
// sentence names the subjects Tim asked the briefs to follow closely,
// prop AMMs on 13 December and the Ethereum Economic Zone on 16
// December 2026, since the judge knows of a subject only what this says.
const DefaultEditorialBrief = `The Ether Times is a daily email that explains what happened on Ethereum in the past 24 hours, in plain words, for curious people who do not follow it every day. It covers what changed in the protocol, in layer 2s, in DeFi and apps, in security and in governance, and the dates that matter next. It picks the news that changes something for people who hold, use or build on Ethereum, and leaves out prices, trading, hype and insider talk that changes nothing yet. It follows two subjects closely and ranks their real news among the day's stories: the Ethereum Economic Zone (EEZ), where rollups and Ethereum call each other in one transaction, and prop AMMs, where market makers quote their own prices onchain.`

// DefaultHouseStyle is the house style until Tim writes their own, from
// the spec of 9 December 2026.
const DefaultHouseStyle = `English. Own words. Short sentences. No semicolons. No hype words. Numbers and dates only as the items state them. No quote longer than 15 words. Every claim linked.`

// DefaultReaderKnows is the words a draft never explains until Tim
// writes his own. Told to explain every term, the drafts explained USDT
// and stablecoins to a reader Tim asked them to stop explaining to,
// 14 December 2026, and left the story's hard idea unsaid, issue 204.
// Tim added DEXs, AMMs, layer 2s, rollups and tokens on 19 December
// 2026. Words like TVL or staking stay off it, so they are still
// explained when a story turns on them.
const DefaultReaderKnows = `ETH, Ethereum, Bitcoin, crypto, blockchains, tokens, stablecoins like USDT and USDC, crypto exchanges, DEXs, AMMs, wallets, layer 2s (L2s), rollups`

// DefaultHouseWords is how the house writes a word until Tim writes his
// own list, one a line: the word alone, which every draft writes so
// however it was split, On-chain or on chain, or the word and after a
// colon the other ways it is written. Tim corrected on-chain to onchain
// by hand, "never split on-chain, its onchain", 19 December 2026, and
// writes L2s where drafts wrote layer 2s.
const DefaultHouseWords = "onchain\noffchain\nL2: layer 2, layer-2\nL1: layer 1, layer-1"

// DefaultResearchQuestions are the questions research serves until Tim
// writes his own, one a line, in the order they are served. Each was
// read from what his own rewrites of the first briefs said and the
// model's drafts did not, 15 December 2026, and the first is his. Why a
// story happened is none of them since 24 December 2026: "Why is it this
// way" named nothing, so any fact closed it, and a story whose news names
// something to ask why of has a question of its own for it, see Question.Reason.
const DefaultResearchQuestions = `What is actually new about this?
What exactly happened: who did it, with which numbers and on which date?
What does the key term or number mean, in plain words?
Compared to what?
What is the trade-off?
In what context and time does it unfold?
What does it change for someone who holds, uses or builds on Ethereum?`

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
	{XBudget, "40", "Dollars X may cost a month. A Collect spends at most an even share of what is left each day", GroupBudgets},
	{ExaBudget, "10", "Dollars Exa may cost a month. A Collect spends at most an even share of what is left each day", GroupBudgets},
	{SendTime, `"13:00"`, "The hour you send the brief at, Berlin time, like 13:00. Nothing goes out by itself", GroupBrief},
	{"story_count_min", "8", "The fewest stories a brief aims for", GroupBrief},
	{"story_count_max", "12", "The most stories a brief aims for", GroupBrief},
	{"reading_seconds", "90", "The longest the brief may take to read, in seconds", GroupBrief},
	{"blurb_words", "40", "How many words a blurb has, from 10 to 80. The language model writes to it and keeps every draft, a little shorter or longer. Your own edits are never held to it", GroupBrief},
	{CheckSpelling, "true", "The Mac puts a line under a misspelled word and a wrong sentence as you type, in drafts, in the email, in notes and wherever else you write. It never changes a word by itself, and a right click on the word offers others", GroupBrief},
	{PublishGhost, "false", "Publish puts the brief on your Ghost site and emails every subscriber. A test email goes out the same way to the one subscriber in Send tests to alone, with Test of before its subject, and the preview says whether it was delivered", GroupPublish},
	{GhostAddress, `""`, "The address of your Ghost Admin, like theethertimes.ghost.io. Type your own domain and the app finds the ghost.io address behind it", GroupPublish},
	{GhostTestTo, `""`, "The address a test email goes to. It has to subscribe to your site, since a test goes out as the brief does. Empty for the one on your own profile in Ghost", GroupPublish},
	{PublishSubstack, "false", "Substack lets no app post. Copy the subject and the email from the preview, with the pointer on either, paste them into a new post on Substack and send it there. Publish then marks the brief sent", GroupPublish},
	{PublishX, "true", "Once the brief went out, it is posted on X as a thread, a post for each story from the top of the brief down, with no links. It is posted right after the email, or once marked sent", GroupPublish},
	{PublishFarcaster, "false", "Once the brief went out, it is cast on Farcaster as a thread, a cast for each story from the top of the brief down, the first in the channel, with no links. It is cast right after the email, or once marked sent", GroupPublish},
	{FarcasterChannel, `"ethereum"`, "The channel the first cast of the thread goes into, like ethereum for /ethereum. Empty to cast it on the account's own feed", GroupPublish},
	{SubstackAddress, `""`, "The address of your publication on Substack, like theethertimes.substack.com or your own domain. Publish reads its feed to find the post you sent", GroupPublish},
	{"draft_variants", "4", "How many drafts the language model writes for each story", GroupEditor},
	{EditorialBrief, mustJSON(DefaultEditorialBrief), "What the newsletter covers and for whom. The language model reads it when it judges and writes a story", GroupEditor},
	{HouseStyle, mustJSON(DefaultHouseStyle), "How a blurb is written: its tone and its rules, not its length, which is Blurb words. The language model reads it with the last blurbs you published", GroupEditor},
	{ReaderKnows, mustJSON(DefaultReaderKnows), "Words the reader knows, which a draft never explains. A draft explains only the one new idea its story turns on. Empty to have every other term explained or left out", GroupEditor},
	{HouseWords, mustJSON(DefaultHouseWords), "How the house writes a word that is written more than one way, one a line. A word alone, like onchain, is written so however a draft split it. A word and a colon names the other ways, like L2: layer 2. Words inside quotes stay as written", GroupEditor},
	{ResearchQuestions, mustJSON(DefaultResearchQuestions), "The questions research answers on a story, one a line, the first served first. Each question adds about two pages to a run. Research also asks up to three of the story's own, and your note on a story first", GroupEditor},
	{"subject", mustJSON(DefaultSubject), "The subject line of the newsletter, what a reader sees in the inbox. {headline} is the first story's headline, {number} the brief's number, {day}, {weekday} and {date} the day it goes out and {minutes} its reading time. The subject field on Preview changes it for one brief", GroupBrief},
	{"masthead", mustJSON(DefaultMasthead), "The heading at the top of the newsletter. {weekday} is the day it goes out. The sender already names the newsletter. Empty for none", GroupBrief},
	{"dateline", mustJSON(DefaultDateline), "The small line under the heading. {weekday} and {date} are the day it goes out, {number} the brief's number and {minutes} its reading time. Empty for none", GroupBrief},
	{"footer", mustJSON(DefaultFooter), "The text at the foot of the newsletter, under a line. Markdown links work, like [Ethereum](https://ethereum.org)", GroupBrief},
	{LinksProfile, `""`, "The browser profile every link opens in, so you are logged in there. In that profile of Chrome, open chrome://version, copy the path beside Profile Path and paste it here. It works the same in Brave, Edge, Vivaldi and Chromium. Empty to open links where the Mac opens them", GroupLinks},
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
	// Kind is number, text or switch, so the window picks the field that
	// fits.
	Kind string `json:"kind"`
	// Group is the part of Settings it sits in, see Default.Group.
	Group string `json:"group"`
	// Min is the least a number setting takes, so the window's arrow
	// keys step no lower, and nil for any other kind.
	Min *int `json:"min,omitempty"`
	// Says is what the value stands for, in words under the setting's
	// name, for one whose value does not say it at a glance.
	Says string `json:"says,omitempty"`
}

// AllSettings lists every setting with its value now.
func (d *Data) AllSettings() []Setting {
	out := make([]Setting, 0, len(Defaults))
	for _, def := range Defaults {
		s := Setting{Key: def.Key, Value: json.RawMessage(def.Value), Description: def.Description, Kind: "text", Group: def.Group}
		switch kindOf(s.Value) {
		case "number":
			s.Kind = "number"
			least := 0
			s.Min = &least
		case "yes or no":
			s.Kind = "switch"
		}
		if v, ok := d.Settings[def.Key]; ok {
			s.Value, s.UpdatedAt = v.Value, v.UpdatedAt
		}
		if def.Key == LinksProfile {
			s.Value = json.RawMessage(mustJSON(browser.Path(d.LinksOpen.App, d.LinksOpen.Folder)))
			s.Says = "Links open where the Mac opens them"
			if d.LinksOpen.Folder != "" {
				s.Says = d.LinksOpen.App + " · " + d.LinksOpen.Folder
			}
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
// default: a number, with a comma or a full stop, a switch, true or
// false, or text as it is.
func SettingText(key, text string) (json.RawMessage, error) {
	def, ok := defaultOf(key)
	if !ok {
		return nil, fmt.Errorf("there is no setting %s", key)
	}
	switch kindOf(json.RawMessage(def.Value)) {
	case "yes or no":
		on, err := strconv.ParseBool(strings.TrimSpace(text))
		if err != nil {
			return nil, errors.New("this is on or off")
		}
		return json.RawMessage(strconv.FormatBool(on)), nil
	case "number":
	default:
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
	case EditorialBrief, HouseStyle, ResearchQuestions, "subject":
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
	case GhostAddress:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		host, err := GhostHost(text)
		if err != nil {
			return err
		}
		value = json.RawMessage(mustJSON(host))
	case GhostTestTo:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		to, err := EmailAddress(text)
		if err != nil {
			return err
		}
		value = json.RawMessage(mustJSON(to))
	case SubstackAddress:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		host, err := SubstackHost(text)
		if err != nil {
			return err
		}
		value = json.RawMessage(mustJSON(host))
	case FarcasterChannel:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		id, err := ChannelID(text)
		if err != nil {
			return err
		}
		value = json.RawMessage(mustJSON(id))
	case LinksProfile:
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			return err
		}
		app, folder, err := browser.Profile(text)
		if err != nil {
			return err
		}
		d.LinksOpen = Where{App: app, Folder: folder}
		return nil
	}
	if kindOf(value) == "number" {
		var n float64
		if err := json.Unmarshal(value, &n); err != nil || n < 0 {
			return fmt.Errorf("%s takes a number of 0 or more", key)
		}
		if n != math.Trunc(n) {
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

// SubstackHost is the host of a publication's address as it was typed,
// with or without https:// and a slash at its end, in lower case, ""
// for none. An address with a path, a port, a scheme other than https
// or no dot in its host is refused, since the app opens pages under it
// and reads its feed.
func SubstackHost(text string) (string, error) { return hostOf(text, "theethertimes.substack.com") }

// GhostHost is the host of a Ghost site's address as it was typed, or
// pasted from any page of its admin, held to what SubstackHost is, since
// the app sends its token's passes there.
func GhostHost(text string) (string, error) {
	site, _, _ := strings.Cut(strings.TrimSpace(text), "/ghost/")
	return hostOf(strings.TrimSuffix(site, "/ghost"), "theethertimes.ghost.io")
}

// EmailAddress is one email address as it was typed, alone, with no name
// and no second one beside it, "" for none. The refusal goes into the
// log, so it does not say what was typed.
func EmailAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	a, err := mail.ParseAddress(text)
	if err != nil || a.Address != text || !strings.Contains(text[strings.LastIndex(text, "@"):], ".") {
		return "", errors.New("this is no email address like editor@example.org")
	}
	return text, nil
}

// hostOf is the host of the address text, like is one that would do.
func hostOf(text, like string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	wrong := fmt.Errorf("%q is no address like %s", text, like)
	rest, ok := strings.CutPrefix(strings.ToLower(text), "https://")
	if !ok && strings.Contains(text, "://") {
		return "", wrong
	}
	host := strings.TrimSuffix(rest, "/")
	if host == "" || !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return "", wrong
	}
	for _, r := range host {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-') {
			return "", wrong
		}
	}
	return host, nil
}

// ChannelName is a channel's name on Farcaster, ethereum for /ethereum,
// the one rule the reader of casts, internal/sources/farcaster, and the
// channel the brief is cast into share.
var ChannelName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// ChannelID is a Farcaster channel's name as it was typed, ethereum or
// /ethereum, in lower case, "" for none. A link is refused, since
// Farcaster's pages go by more than one host, which internal/sources
// knows and the store does not.
func ChannelID(text string) (string, error) {
	id := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), "/")
	if id == "" {
		return "", nil
	}
	if !ChannelName.MatchString(id) {
		return "", fmt.Errorf("%q is no channel name. Type the name alone, like ethereum", text)
	}
	return id, nil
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

// On is a setting switched on or off, false for one that is no switch.
func (d *Data) On(key string) bool {
	s, _ := d.Setting(key)
	var on bool
	return json.Unmarshal(s.Value, &on) == nil && on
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
