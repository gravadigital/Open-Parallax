package vote

import (
	"fmt"
	"math"
	"strings"
)

// QualityLevel is how demanding an event is with its evaluators (#779, DEC-61): how high an
// evaluator's quality Q must be for her proposal to move up, and how low for it to move down.
type QualityLevel string

const (
	// QualityFlexible rewards more evaluators and punishes only those far from the consensus.
	QualityFlexible QualityLevel = "flexible"
	// QualityBalanced is the recommended level and the default one.
	QualityBalanced QualityLevel = "balanced"
	// QualityStrict rewards only those close to the consensus and punishes more.
	QualityStrict QualityLevel = "strict"
)

// QualityLevelOrder lists the levels from the least to the most demanding.
var QualityLevelOrder = []QualityLevel{QualityFlexible, QualityBalanced, QualityStrict}

// QualityThresholds is the pair of thresholds of a level: Q at or above Good moves the
// evaluator's proposal up, Q at or below Bad moves it down (RES-04).
type QualityThresholds struct {
	Good float64
	Bad  float64
}

// QualityLevels holds the thresholds of each level, as the deploy configures them (DEC-63).
type QualityLevels struct {
	Flexible QualityThresholds
	Balanced QualityThresholds
	Strict   QualityThresholds
}

// DefaultQualityLevels are the thresholds of each level when the deploy does not set them
// (DEC-62): balanced is the one calibrated in DEC-37, and the other two move 0.1 to each side
// keeping 0.25 between good and bad.
func DefaultQualityLevels() QualityLevels {
	return QualityLevels{
		Flexible: QualityThresholds{Good: 0.6, Bad: 0.35},
		Balanced: QualityThresholds{Good: DefaultQualityGoodThreshold, Bad: DefaultQualityBadThreshold},
		Strict:   QualityThresholds{Good: 0.8, Bad: 0.55},
	}
}

// For returns the thresholds of level; false when level is not one of the three.
func (l QualityLevels) For(level QualityLevel) (QualityThresholds, bool) {
	switch level {
	case QualityFlexible:
		return l.Flexible, true
	case QualityBalanced:
		return l.Balanced, true
	case QualityStrict:
		return l.Strict, true
	}
	return QualityThresholds{}, false
}

// QualityThresholdRef names one threshold of one level: Which is "good" or "bad".
type QualityThresholdRef struct {
	Level QualityLevel
	Which string
}

// InvalidQualityLevelsError says which thresholds break VOT-04 and why.
type InvalidQualityLevelsError struct {
	Thresholds []QualityThresholdRef
	Reason     string
}

func (e *InvalidQualityLevelsError) Error() string {
	names := make([]string, len(e.Thresholds))
	for i, t := range e.Thresholds {
		names[i] = string(t.Level) + " " + t.Which
	}
	return fmt.Sprintf("invalid quality thresholds (%s): %s", strings.Join(names, ", "), e.Reason)
}

func cents(v float64) int { return int(math.Round(v * 100)) }

// Validate checks the levels against VOT-04: every threshold from 0 to 1, the good one above the
// bad one by at least 0.1, and from flexible to balanced to strict neither of the two goes down.
// The thresholds are compared in hundredths, the precision of the column (decimal(3,2)).
func (l QualityLevels) Validate() error {
	for _, level := range QualityLevelOrder {
		t, _ := l.For(level)
		for _, th := range []struct {
			which string
			value float64
		}{{"good", t.Good}, {"bad", t.Bad}} {
			if math.IsNaN(th.value) || th.value < 0 || th.value > 1 {
				return &InvalidQualityLevelsError{
					Thresholds: []QualityThresholdRef{{level, th.which}},
					Reason:     fmt.Sprintf("%v is not between 0 and 1", th.value),
				}
			}
		}
		if cents(t.Good)-cents(t.Bad) < minThresholdGapCents {
			return &InvalidQualityLevelsError{
				Thresholds: []QualityThresholdRef{{level, "good"}, {level, "bad"}},
				Reason:     fmt.Sprintf("the good threshold %v must exceed the bad one %v by at least 0.1", t.Good, t.Bad),
			}
		}
	}
	for i := 1; i < len(QualityLevelOrder); i++ {
		prevLevel, level := QualityLevelOrder[i-1], QualityLevelOrder[i]
		prev, _ := l.For(prevLevel)
		cur, _ := l.For(level)
		if cents(cur.Good) < cents(prev.Good) {
			return &InvalidQualityLevelsError{
				Thresholds: []QualityThresholdRef{{prevLevel, "good"}, {level, "good"}},
				Reason:     fmt.Sprintf("the %s good threshold %v is below the %s one %v", level, cur.Good, prevLevel, prev.Good),
			}
		}
		if cents(cur.Bad) < cents(prev.Bad) {
			return &InvalidQualityLevelsError{
				Thresholds: []QualityThresholdRef{{prevLevel, "bad"}, {level, "bad"}},
				Reason:     fmt.Sprintf("the %s bad threshold %v is below the %s one %v", level, cur.Bad, prevLevel, prev.Bad),
			}
		}
	}
	return nil
}
