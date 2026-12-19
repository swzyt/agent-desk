package evaluation

import (
	"math"
	"slices"
)

// A nil judgment is pending review. Failed executions cannot produce a pass.
type Observation struct {
	Positive, Failed, Empty, Fallback bool
	Ranking                           Ranking
	Grounded, Consistent              *bool
	RetrievalMs                       *int64
}

type Ratio struct{ Passed, Total int }

func (r *Ratio) record(pass bool) {
	r.Total++
	if pass {
		r.Passed++
	}
}

type Summary struct {
	Recall3, Recall5, EffectiveRecall, NegativeEmptyCorrect, GateAccuracy, Consistency Ratio
	PositiveCount, Pending, Failures                                                   int
	MRR5, NDCG5                                                                        float64
	P50Ms, P95Ms, P99Ms                                                                *int64
}

func Summarize(observations []Observation) Summary {
	var s Summary
	var latency []int64
	for _, o := range observations {
		if o.RetrievalMs != nil {
			latency = append(latency, *o.RetrievalMs)
		}
		if o.Failed {
			s.Failures++
		}
		if o.Positive {
			s.PositiveCount++
			s.Recall3.record(!o.Failed && o.Ranking.HitAt3)
			s.Recall5.record(!o.Failed && o.Ranking.HitAt5)
			if !o.Failed {
				s.MRR5 += o.Ranking.ReciprocalRankAt5
				s.NDCG5 += o.Ranking.NDCGAt5
				if o.Ranking.HitAt5 {
					s.EffectiveRecall.record(o.Grounded != nil && *o.Grounded)
				}
			}
		} else {
			s.NegativeEmptyCorrect.record(!o.Failed && o.Empty)
		}
		s.GateAccuracy.record(!o.Failed && o.Fallback == o.Empty)
		s.Consistency.record(!o.Failed && o.Consistent != nil && *o.Consistent)
		if !o.Failed && (o.Consistent == nil || (o.Positive && o.Ranking.HitAt5 && o.Grounded == nil)) {
			s.Pending++
		}
	}
	if s.PositiveCount > 0 {
		s.MRR5 /= float64(s.PositiveCount)
		s.NDCG5 /= float64(s.PositiveCount)
	}
	if len(latency) > 0 {
		slices.Sort(latency)
		percentile := func(p float64) *int64 { return &latency[int(math.Ceil(p*float64(len(latency))))-1] }
		s.P50Ms, s.P95Ms, s.P99Ms = percentile(.50), percentile(.95), percentile(.99)
	}
	return s
}
