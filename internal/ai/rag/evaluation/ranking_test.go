package evaluation

import "testing"

func TestChunkOverridesDocument(t *testing.T) {
	targets := Targets{ChunkIDs: []int64{9}, DocumentIDs: []int64{12}}
	hits := []Hit{{DocumentID: 12}, {}, {}, {ChunkID: 9, DocumentID: 12}, {ChunkID: 9}}
	score := Score(targets, hits)
	if score.HitAt3 || !score.HitAt5 || score.ReciprocalRankAt5 != 0.25 || score.NDCGAt5 >= 0.5 {
		t.Fatal(score)
	}
}

func TestDocumentAndFaqAreSeparateTargets(t *testing.T) {
	score := Score(Targets{DocumentIDs: []int64{4}, FaqIDs: []int64{4}}, []Hit{{DocumentID: 4}, {FaqID: 4}})
	if !score.HitAt3 || score.NDCGAt5 != 1 {
		t.Fatal(score)
	}
}

func TestFailedCasesAndPendingReview(t *testing.T) {
	got := Summarize([]Observation{{Positive: true}, {ReviewStatus: "confirmed", Positive: true, Ranking: Ranking{HitAt3: true, HitAt5: true, ReciprocalRankAt5: 1, NDCGAt5: 1}}, {ReviewStatus: "confirmed", Positive: true, Failed: true}, {ReviewStatus: "confirmed", Failed: true, Empty: true, Fallback: true}})
	if got.Recall5 != (Ratio{1, 2}) || got.MRR5 != .5 || got.NegativeEmptyCorrect != (Ratio{0, 1}) || got.Pending != 1 {
		t.Fatal(got)
	}
}
