package bm25

import (
	"fmt"
	"sort"
	"testing"
	"time"
)

func TestReplacement(t *testing.T) {
	idx := New()
	idx.Put(Document{1, "发票", "invoice"})
	idx.Put(Document{1, "退款", "refund"})
	if len(idx.Search("invoice", nil, 1.2, .75, 5)) != 0 {
		t.Fatal("stale term after replacement")
	}
	hits := idx.Search("reimburse", map[string][]string{"reimburse": {"退款"}}, 1.2, .75, 5)
	if len(hits) != 1 || hits[0].ID != 1 {
		t.Fatal(hits)
	}
	idx.Remove(1)
	if len(idx.Search("退款", nil, 1.2, .75, 5)) != 0 {
		t.Fatal("deleted result")
	}
}

func TestSyntheticCorpus(t *testing.T) {
	idx := New()
	start := time.Now()
	for i := range 10000 {
		idx.Put(Document{int64(i), fmt.Sprintf("订单售后 SKU%d", i), "查询订单退款进度与发票。Contact support."})
	}
	build := time.Since(start)
	queries := []string{"订单", "退款", "SKU175", "invoice", "SUPPORT"}
	var elapsed []time.Duration
	for i := range 205 {
		start = time.Now()
		idx.Search(queries[i%len(queries)], nil, 1.2, .75, 8)
		if i >= 5 {
			elapsed = append(elapsed, time.Since(start))
		}
	}
	sort.Slice(elapsed, func(i, j int) bool { return elapsed[i] < elapsed[j] })
	t.Logf("10000 rows, core build=%s, 200 sequential queries core P95=%s", build, elapsed[189])
}
