package evaluation

import (
	"math"
	"slices"
)

// A nil judgment is pending review. Failed executions cannot produce a pass.
type Observation struct {
	ReviewStatus string  `json:"reviewStatus"`
	Positive     bool    `json:"positive"`
	Failed       bool    `json:"failed"`
	Empty        bool    `json:"empty"`
	Fallback     bool    `json:"fallback"`
	Ranking      Ranking `json:"ranking"`
	Grounded     *bool   `json:"grounded"`
	Consistent   *bool   `json:"consistent"`
	RetrievalMs  *int64  `json:"retrievalMs"`
}

type Ratio struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
}

func (r *Ratio) record(pass bool) {
	r.Total++
	if pass {
		r.Passed++
	}
}

type Summary struct {
	Recall3              Ratio   `json:"recall3"`
	Recall5              Ratio   `json:"recall5"`
	EffectiveRecall      Ratio   `json:"effectiveRecall"`
	NegativeEmptyCorrect Ratio   `json:"negativeEmptyCorrect"`
	GateAccuracy         Ratio   `json:"gateAccuracy"`
	Consistency          Ratio   `json:"consistency"`
	PositiveCount        int     `json:"positiveCount"`
	Pending              int     `json:"pending"`
	Failures             int     `json:"failures"`
	MRR5                 float64 `json:"mrr5"`
	NDCG5                float64 `json:"ndcg5"`
	P50Ms                *int64  `json:"p50Ms"`
	P95Ms                *int64  `json:"p95Ms"`
	P99Ms                *int64  `json:"p99Ms"`
}

func Summarize(observations []Observation) Summary {
	var s Summary
	var latency []int64
	for _, o := range observations {
		if o.Failed {
			s.Failures++
		}
		if o.ReviewStatus != "confirmed" {
			s.Pending++
			continue
		}
		if o.RetrievalMs != nil {
			latency = append(latency, *o.RetrievalMs)
		}

		if o.Positive {
			s.PositiveCount++
			s.EffectiveRecall.record(!o.Failed && o.Ranking.HitAt5 && o.Grounded != nil && *o.Grounded)
			s.Recall3.record(!o.Failed && o.Ranking.HitAt3)
			s.Recall5.record(!o.Failed && o.Ranking.HitAt5)
			if !o.Failed {
				s.MRR5 += o.Ranking.ReciprocalRankAt5
				s.NDCG5 += o.Ranking.NDCGAt5
			}
		} else {
			s.NegativeEmptyCorrect.record(!o.Failed && o.Empty)
		}
		s.GateAccuracy.record(!o.Failed && o.Fallback == o.Empty)
		s.Consistency.record(!o.Failed && o.Consistent != nil && *o.Consistent)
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
