// Package core holds the collection model and the scheduling logic.
//
// The package has no I/O. The server uses it with data from the Anki SQLite
// database, and the browser uses the same code compiled to WebAssembly with
// data from IndexedDB. So both sides compute the same scheduling result.
package core

import (
	"encoding/json"
	"strings"
)

// Card types, as stored in cards.type.
const (
	CardTypeNew     = 0
	CardTypeLearn   = 1
	CardTypeReview  = 2
	CardTypeRelearn = 3
)

// Card queues, as stored in cards.queue.
const (
	QueueUserBuried  = -3
	QueueSchedBuried = -2
	QueueSuspended   = -1
	QueueNew         = 0
	QueueLearn       = 1
	QueueReview      = 2
	QueueDayLearn    = 3
	QueuePreview     = 4
)

// Revlog review kinds, as stored in revlog.type.
const (
	RevlogLearning   = 0
	RevlogReview     = 1
	RevlogRelearning = 2
	RevlogFiltered   = 3
)

// Collection is the part of an Anki collection that studying needs.
type Collection struct {
	Meta        Meta          `json:"meta"`
	Decks       []*Deck       `json:"decks"`
	DeckConfigs []*DeckConfig `json:"deckConfigs"`
	Notetypes   []*Notetype   `json:"notetypes"`
	Notes       []*Note       `json:"notes"`
	Cards       []*Card       `json:"cards"`

	idx *index
}

// Meta holds collection-wide settings.
type Meta struct {
	// Crt is the collection creation time in seconds.
	Crt int64 `json:"crt"`
	// CreationOffset is the UTC offset at creation, in minutes west of UTC.
	CreationOffset *int `json:"creationOffset,omitempty"`
	// Rollover is the hour when a new day starts.
	Rollover *int `json:"rollover,omitempty"`
	// LearnAheadSecs lets learning cards be shown early when nothing else is due.
	LearnAheadSecs            int  `json:"learnAheadSecs"`
	FSRS                      bool `json:"fsrs"`
	FSRSShortTermWithSteps    bool `json:"fsrsShortTermWithSteps"`
	NewCardsIgnoreReviewLimit bool `json:"newCardsIgnoreReviewLimit"`
	ApplyAllParentLimits      bool `json:"applyAllParentLimits"`
	LastUnburied              int  `json:"lastUnburied"`
}

// Deck is a normal or filtered deck. Name uses "::" between levels.
type Deck struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Mtime    int64  `json:"mtime"`
	Filtered bool   `json:"filtered,omitempty"`
	ConfigID int64  `json:"configId,omitempty"`

	LastDayStudied int `json:"lastDayStudied"`
	NewStudied     int `json:"newStudied"`
	ReviewStudied  int `json:"reviewStudied"`
	MillisStudied  int `json:"millisStudied"`

	NewLimit         *int      `json:"newLimit,omitempty"`
	ReviewLimit      *int      `json:"reviewLimit,omitempty"`
	NewLimitToday    *DayLimit `json:"newLimitToday,omitempty"`
	ReviewLimitToday *DayLimit `json:"reviewLimitToday,omitempty"`
	DesiredRetention *float64  `json:"desiredRetention,omitempty"`
}

// DayLimit is a limit that applies to one day only.
type DayLimit struct {
	Limit int `json:"limit"`
	Today int `json:"today"`
}

// DeckConfig is a deck options preset.
type DeckConfig struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Mtime int64  `json:"mtime"`

	LearnSteps   []float64 `json:"learnSteps"`
	RelearnSteps []float64 `json:"relearnSteps"`
	// FSRSParams are the parameters in use (FSRS-6, else FSRS-5, else FSRS-4).
	FSRSParams []float64 `json:"fsrsParams"`

	NewPerDay     int `json:"newPerDay"`
	ReviewsPerDay int `json:"reviewsPerDay"`

	InitialEase        float64 `json:"initialEase"`
	EasyMultiplier     float64 `json:"easyMultiplier"`
	HardMultiplier     float64 `json:"hardMultiplier"`
	LapseMultiplier    float64 `json:"lapseMultiplier"`
	IntervalMultiplier float64 `json:"intervalMultiplier"`

	MaximumReviewInterval  int `json:"maximumReviewInterval"`
	MinimumLapseInterval   int `json:"minimumLapseInterval"`
	GraduatingIntervalGood int `json:"graduatingIntervalGood"`
	GraduatingIntervalEasy int `json:"graduatingIntervalEasy"`

	// LeechAction is 0 to suspend, 1 to tag only.
	LeechAction    int `json:"leechAction"`
	LeechThreshold int `json:"leechThreshold"`

	DisableAutoplay      bool `json:"disableAutoplay"`
	CapAnswerTimeToSecs  int  `json:"capAnswerTimeToSecs"`
	BuryNew              bool `json:"buryNew"`
	BuryReviews          bool `json:"buryReviews"`
	BuryInterdayLearning bool `json:"buryInterdayLearning"`

	// NewMix and InterdayLearningMix: 0 mixes with reviews, 1 shows after
	// reviews, 2 shows before reviews.
	NewMix              int `json:"newMix"`
	InterdayLearningMix int `json:"interdayLearningMix"`

	DesiredRetention float64 `json:"desiredRetention"`
}

// Notetype holds the fields, templates and styling of notes.
type Notetype struct {
	ID        int64       `json:"id"`
	Name      string      `json:"name"`
	Mtime     int64       `json:"mtime"`
	Cloze     bool        `json:"cloze,omitempty"`
	CSS       string      `json:"css"`
	Fields    []string    `json:"fields"`
	Templates []*Template `json:"templates"`
}

// Template is a card template of a notetype.
type Template struct {
	Ord  int    `json:"ord"`
	Name string `json:"name"`
	QFmt string `json:"qfmt"`
	AFmt string `json:"afmt"`
}

// Note is a note with its field values.
type Note struct {
	ID     int64    `json:"id"`
	Mid    int64    `json:"mid"`
	Mod    int64    `json:"mod"`
	Fields []string `json:"fields"`
	Tags   []string `json:"tags"`
}

// HasTag reports whether the note has the tag, ignoring case like Anki.
func (n *Note) HasTag(tag string) bool {
	for _, t := range n.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// Card mirrors a row of the cards table.
type Card struct {
	ID     int64  `json:"id"`
	Nid    int64  `json:"nid"`
	Did    int64  `json:"did"`
	Ord    int    `json:"ord"`
	Mod    int64  `json:"mod"`
	Type   int    `json:"type"`
	Queue  int    `json:"queue"`
	Due    int64  `json:"due"`
	Ivl    int    `json:"ivl"`
	Factor int    `json:"factor"`
	Reps   int    `json:"reps"`
	Lapses int    `json:"lapses"`
	Left   int    `json:"left"`
	Odue   int64  `json:"odue"`
	Odid   int64  `json:"odid"`
	Flags  int    `json:"flags"`
	Data   string `json:"data"`
}

// CardData is the JSON in cards.data.
type CardData struct {
	OriginalPosition *uint32  `json:"pos,omitempty"`
	Stability        *float64 `json:"s,omitempty"`
	Difficulty       *float64 `json:"d,omitempty"`
	DesiredRetention *float64 `json:"dr,omitempty"`
	Decay            *float64 `json:"decay,omitempty"`
	LastReviewTime   *int64   `json:"lrt,omitempty"`
	CustomData       string   `json:"cd,omitempty"`
}

// ParseCardData reads cards.data. Invalid data gives empty values, as in Anki.
func ParseCardData(s string) CardData {
	var d CardData
	if s == "" {
		return d
	}
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		return CardData{}
	}
	return d
}

// String serializes the data like Anki, with rounded floats.
func (d CardData) String() string {
	round := func(p *float64, places float64) *float64 {
		if p == nil {
			return nil
		}
		v := roundTo(*p, places)
		return &v
	}
	d.Stability = round(d.Stability, 4)
	d.Difficulty = round(d.Difficulty, 3)
	d.DesiredRetention = round(d.DesiredRetention, 2)
	d.Decay = round(d.Decay, 3)
	b, _ := json.Marshal(d)
	if string(b) == "{}" {
		return ""
	}
	return string(b)
}

// MemoryState returns the FSRS memory state, if the card has one.
func (d CardData) MemoryState() *MemoryState {
	if d.Stability == nil || d.Difficulty == nil {
		return nil
	}
	return &MemoryState{Stability: *d.Stability, Difficulty: *d.Difficulty}
}

// Revlog mirrors a row of the revlog table.
type Revlog struct {
	ID      int64 `json:"id"`
	Cid     int64 `json:"cid"`
	Ease    int   `json:"ease"`
	Ivl     int   `json:"ivl"`
	LastIvl int   `json:"lastIvl"`
	Factor  int   `json:"factor"`
	Time    int   `json:"time"`
	Type    int   `json:"type"`
}

type index struct {
	decks     map[int64]*Deck
	deckNames map[string]*Deck
	configs   map[int64]*DeckConfig
	notetypes map[int64]*Notetype
	notes     map[int64]*Note
	cards     map[int64]*Card
	siblings  map[int64][]*Card
}

// Reindex rebuilds the lookup maps. Call it after the slices change.
func (c *Collection) Reindex() {
	ix := &index{
		decks:     make(map[int64]*Deck, len(c.Decks)),
		deckNames: make(map[string]*Deck, len(c.Decks)),
		configs:   make(map[int64]*DeckConfig, len(c.DeckConfigs)),
		notetypes: make(map[int64]*Notetype, len(c.Notetypes)),
		notes:     make(map[int64]*Note, len(c.Notes)),
		cards:     make(map[int64]*Card, len(c.Cards)),
		siblings:  make(map[int64][]*Card, len(c.Notes)),
	}
	for _, d := range c.Decks {
		ix.decks[d.ID] = d
		ix.deckNames[strings.ToLower(d.Name)] = d
	}
	for _, dc := range c.DeckConfigs {
		ix.configs[dc.ID] = dc
	}
	for _, nt := range c.Notetypes {
		ix.notetypes[nt.ID] = nt
	}
	for _, n := range c.Notes {
		ix.notes[n.ID] = n
	}
	for _, card := range c.Cards {
		ix.cards[card.ID] = card
		ix.siblings[card.Nid] = append(ix.siblings[card.Nid], card)
	}
	c.idx = ix
}

func (c *Collection) ix() *index {
	if c.idx == nil {
		c.Reindex()
	}
	return c.idx
}

// Card returns the card with the id, or nil.
func (c *Collection) Card(id int64) *Card { return c.ix().cards[id] }

// Note returns the note with the id, or nil.
func (c *Collection) Note(id int64) *Note { return c.ix().notes[id] }

// Deck returns the deck with the id, or nil.
func (c *Collection) Deck(id int64) *Deck { return c.ix().decks[id] }

// Notetype returns the notetype with the id, or nil.
func (c *Collection) Notetype(id int64) *Notetype { return c.ix().notetypes[id] }

// DeckConfigFor returns the options preset of a normal deck.
// A missing preset falls back to the default one (id 1), then to defaults.
func (c *Collection) DeckConfigFor(d *Deck) *DeckConfig {
	if dc := c.ix().configs[d.ConfigID]; dc != nil {
		return dc
	}
	if dc := c.ix().configs[1]; dc != nil {
		return dc
	}
	return DefaultDeckConfig()
}

// ParentDecks returns the ancestors of the deck, nearest first.
func (c *Collection) ParentDecks(d *Deck) []*Deck {
	var parents []*Deck
	name := d.Name
	for {
		i := strings.LastIndex(name, "::")
		if i < 0 {
			return parents
		}
		name = name[:i]
		if p := c.ix().deckNames[strings.ToLower(name)]; p != nil {
			parents = append(parents, p)
		}
	}
}

// DefaultDeckConfig returns Anki's default options.
func DefaultDeckConfig() *DeckConfig {
	return &DeckConfig{
		ID:                     1,
		Name:                   "Default",
		LearnSteps:             []float64{1, 10},
		RelearnSteps:           []float64{10},
		NewPerDay:              20,
		ReviewsPerDay:          200,
		InitialEase:            2.5,
		EasyMultiplier:         1.3,
		HardMultiplier:         1.2,
		LapseMultiplier:        0,
		IntervalMultiplier:     1,
		MaximumReviewInterval:  36500,
		MinimumLapseInterval:   1,
		GraduatingIntervalGood: 1,
		GraduatingIntervalEasy: 4,
		LeechAction:            1,
		LeechThreshold:         8,
		CapAnswerTimeToSecs:    60,
		DesiredRetention:       0.9,
	}
}
