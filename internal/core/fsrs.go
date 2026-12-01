package core

import "math"

// This file is a port of the inference part of fsrs-rs 6.6.1, the FSRS
// version that Anki 26.08 uses. Like fsrs-rs, it calculates in float32.

// MemoryState is the FSRS memory state of a card.
type MemoryState struct {
	Stability  float64 `json:"s"`
	Difficulty float64 `json:"d"`
}

// FSRSItemState is the memory state and interval after one answer.
type FSRSItemState struct {
	Memory   MemoryState
	Interval float32
}

// FSRSNextStates holds the result for each answer button.
type FSRSNextStates struct {
	Again, Hard, Good, Easy FSRSItemState
}

const (
	fsrs5DefaultDecay float32 = 0.5
	fsrs6DefaultDecay float32 = 0.1542
	sMin              float32 = 0.001
	sMax              float32 = 36500
	dMin              float32 = 1
	dMax              float32 = 10
	initSMax          float32 = 100
)

var fsrsDefaultParams = [21]float32{
	0.212, 1.2931, 2.3065, 8.2956, 6.4133, 0.8334, 3.0194, 0.001, 1.8722, 0.1666, 0.796,
	1.4835, 0.0614, 0.2629, 1.6483, 0.6014, 1.8729, 0.5425, 0.0912, 0.0658, fsrs6DefaultDecay,
}

// FSRS is a model with checked and clipped parameters.
type FSRS struct {
	w [21]float32
}

// NewFSRS makes a model from preset parameters. It accepts 0 (defaults), 17,
// 19 or 21 parameters, like fsrs-rs. Other lengths give the defaults.
func NewFSRS(params []float64) *FSRS {
	w := make([]float32, len(params))
	for i, p := range params {
		w[i] = float32(p)
	}
	switch len(w) {
	case 17:
		w[4] = w[5]*2 + w[4]
		w[5] = f32ln(w[5]*3+1) / 3
		w[6] += 0.5
		w = append(w, 0, 0, 0, fsrs5DefaultDecay)
	case 19:
		w = append(w, 0, fsrs5DefaultDecay)
	case 21:
	default:
		w = fsrsDefaultParams[:]
	}
	for _, v := range w {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			w = fsrsDefaultParams[:]
			break
		}
	}
	f := &FSRS{}
	copy(f.w[:], w)
	clipParameters(&f.w)
	return f
}

// DecayFromParams returns the decay that Anki stores in card data.
func DecayFromParams(params []float64) float64 {
	switch {
	case len(params) == 0:
		return float64(fsrs6DefaultDecay)
	case len(params) < 21:
		return float64(fsrs5DefaultDecay)
	default:
		return params[20]
	}
}

func clipParameters(w *[21]float32) {
	// one relearning step, short-term disabled, as Anki calls FSRS::new
	const ceiling float32 = 2.0
	clamps := [21][2]float32{
		{sMin, initSMax}, {sMin, initSMax}, {sMin, initSMax}, {sMin, initSMax},
		{dMin, dMax}, {0.001, 4.0}, {0.001, 4.0}, {0.001, 0.75}, {0.0, 4.5}, {0.0, 0.8},
		{0.001, 3.5}, {0.001, 5.0}, {0.001, 0.25}, {0.001, 0.9}, {0.0, 4.0}, {0.0, 1.0},
		{1.0, 6.0}, {0.0, ceiling}, {0.0, ceiling}, {0.0, 0.8}, {0.1, 0.8},
	}
	for i := range w {
		w[i] = clamp32(w[i], clamps[i][0], clamps[i][1])
	}
}

func clamp32(v, lo, hi float32) float32 {
	return float32(math.Max(float64(lo), math.Min(float64(hi), float64(v))))
}

func f32exp(v float32) float32    { return float32(math.Exp(float64(v))) }
func f32ln(v float32) float32     { return float32(math.Log(float64(v))) }
func f32pow(a, b float32) float32 { return float32(math.Pow(float64(a), float64(b))) }

func (f *FSRS) forgettingFactor() (decay, factor float32) {
	decay = -f.w[20]
	factor = f32exp(f32ln(0.9)/decay) - 1
	return
}

// Retrievability is the recall probability after t days.
func (f *FSRS) Retrievability(t, s float32) float32 {
	decay, factor := f.forgettingFactor()
	return f32pow(t/s*factor+1, decay)
}

// NextInterval returns the interval in days for the desired retention.
func (f *FSRS) NextInterval(stability, desiredRetention float32) float32 {
	decay, factor := f.forgettingFactor()
	return stability / factor * (f32pow(desiredRetention, 1/decay) - 1)
}

func (f *FSRS) initStability(rating int) float32 {
	i := rating - 1
	if i < 0 {
		i = 0
	}
	if i > 3 {
		i = 3
	}
	return f.w[i]
}

func (f *FSRS) initDifficulty(rating int) float32 {
	r := rating - 1
	if r < 0 {
		r = 0
	}
	return f.w[4] - f32exp(f.w[5]*float32(r)) + 1
}

func (f *FSRS) step(deltaT float32, rating float32, state MemoryState, nth int) MemoryState {
	w := &f.w
	stateS, stateD := float32(state.Stability), float32(state.Difficulty)
	lastS := clamp32(stateS, sMin, sMax)
	lastD := clamp32(stateD, dMin, dMax)

	r := f.Retrievability(deltaT, lastS)

	hardPenalty, easyBonus := float32(1), float32(1)
	if rating == 2 {
		hardPenalty = w[15]
	}
	if rating == 4 {
		easyBonus = w[16]
	}
	afterSuccess := lastS * (f32exp(w[8])*(11-lastD)*f32pow(lastS, -w[9])*(f32exp((1-r)*w[10])-1)*hardPenalty*easyBonus + 1)

	afterFailure := w[11] * f32pow(lastD, -w[12]) * (f32pow(lastS+1, w[13]) - 1) * f32exp((1-r)*w[14])
	if m := lastS / f32exp(w[17]*w[18]); m < afterFailure {
		afterFailure = m
	}

	sinc := f32exp(w[17]*(rating-3+w[18])) * f32pow(lastS, -w[19])
	if rating >= 2 && sinc < 1 {
		sinc = 1
	}
	shortTerm := lastS * sinc

	newS := afterSuccess
	if rating == 1 {
		newS = afterFailure
	}
	if deltaT == 0 {
		newS = shortTerm
	}

	deltaD := -w[6] * (rating - 3)
	newD := lastD + (10-lastD)*deltaD/9
	newD = w[7]*(f.initDifficulty(4)-newD) + newD
	newD = clamp32(newD, dMin, dMax)

	if nth == 0 && stateS == 0 {
		ir := int(rating)
		newS = f.initStability(ir)
		newD = clamp32(f.initDifficulty(ir), dMin, dMax)
	}

	return MemoryState{Stability: float64(clamp32(newS, sMin, sMax)), Difficulty: float64(newD)}
}

// NextStates returns the memory state and interval for each rating.
func (f *FSRS) NextStates(current *MemoryState, desiredRetention float32, daysElapsed int) FSRSNextStates {
	state, nth := MemoryState{}, 0
	if current != nil {
		state, nth = *current, 1
	}
	get := func(rating int) FSRSItemState {
		m := f.step(float32(daysElapsed), float32(rating), state, nth)
		return FSRSItemState{Memory: m, Interval: f.NextInterval(float32(m.Stability), desiredRetention)}
	}
	return FSRSNextStates{Again: get(1), Hard: get(2), Good: get(3), Easy: get(4)}
}
