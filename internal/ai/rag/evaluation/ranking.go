// Package evaluation scores ranked retrieval results before context truncation.
package evaluation

import "math"

type Targets struct {
	ChunkIDs    []int64 `json:"chunkIDs"`
	DocumentIDs []int64 `json:"documentIDs"`
	FaqIDs      []int64 `json:"faqIDs"`
}

type Hit struct {
	ChunkID    int64 `json:"chunkID"`
	DocumentID int64 `json:"documentID"`
	FaqID      int64 `json:"faqID"`
}

type Ranking struct {
	HitAt3            bool    `json:"hitAt3"`
	HitAt5            bool    `json:"hitAt5"`
	ReciprocalRankAt5 float64 `json:"reciprocalRankAt5"`
	NDCGAt5           float64 `json:"ndcgAt5"`
}

// Score uses distinct labeled targets for binary gains. When chunks are
// explicitly labeled, sibling chunks of the same document earn no credit.
func Score(targets Targets, hits []Hit) Ranking {
	relevant := make(map[Hit]bool)
	for _, id := range targets.ChunkIDs {
		if id > 0 {
			relevant[Hit{ChunkID: id}] = true
		}
	}
	if len(relevant) == 0 {
		for _, id := range targets.DocumentIDs {
			if id > 0 {
				relevant[Hit{DocumentID: id}] = true
			}
		}
	}
	for _, id := range targets.FaqIDs {
		if id > 0 {
			relevant[Hit{FaqID: id}] = true
		}
	}
	var result Ranking
	var ideal float64
	for i := range min(5, len(relevant)) {
		ideal += 1 / math.Log2(float64(i+2))
	}
	for i, hit := range hits[:min(5, len(hits))] {
		for _, target := range []Hit{{ChunkID: hit.ChunkID}, {FaqID: hit.FaqID}, {DocumentID: hit.DocumentID}} {
			if !relevant[target] {
				continue
			}
			delete(relevant, target)
			if !result.HitAt5 {
				result.HitAt5 = true
				result.HitAt3 = i < 3
				result.ReciprocalRankAt5 = 1 / float64(i+1)
			}
			result.NDCGAt5 += 1 / math.Log2(float64(i+2)) / ideal
			break
		}
	}
	return result
}
