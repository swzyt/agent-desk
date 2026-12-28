// Package bm25 provides an in-process lexical index for one knowledge base.
// Its owner serializes mutations with searches.
package bm25

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

type Document struct {
	ID             int64
	Title, Content string
}
type Hit struct {
	ID       int64
	Score    float64
	Keywords []string
}
type Index struct {
	postings map[string]map[int64]int
	lengths  map[int64]int
	terms    map[int64][]string
	total    int
}

func New() *Index {
	return &Index{postings: make(map[string]map[int64]int), lengths: make(map[int64]int), terms: make(map[int64][]string)}
}

// Tokens emits overlapping Han bigrams and case-folded alphanumeric words.
// Single Han characters also match inside compounds.
func Tokens(s string) []string {
	var words []string
	var latin strings.Builder
	var previous rune
	flush := func() {
		if latin.Len() > 0 {
			words = append(words, latin.String())
			latin.Reset()
		}
	}
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			flush()
			words = append(words, string(r))
			if previous != 0 {
				words = append(words, string([]rune{previous, r}))
			}
			previous = r
			continue
		}
		previous = 0
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			latin.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return words
}

func (idx *Index) Remove(id int64) {
	for _, word := range idx.terms[id] {
		postings := idx.postings[word]
		delete(postings, id)
		if len(postings) == 0 {
			delete(idx.postings, word)
		}
	}
	idx.total -= idx.lengths[id]
	delete(idx.lengths, id)
	delete(idx.terms, id)
}

func (idx *Index) Put(doc Document) {
	idx.Remove(doc.ID)
	tokens := append(Tokens(doc.Title), Tokens(doc.Content)...)
	idx.lengths[doc.ID] = len(tokens)
	idx.total += len(tokens)
	for _, word := range tokens {
		postings := idx.postings[word]
		if postings == nil {
			postings = make(map[int64]int)
			idx.postings[word] = postings
		}
		if postings[doc.ID] == 0 {
			idx.terms[doc.ID] = append(idx.terms[doc.ID], word)
		}
		postings[doc.ID]++
	}
}

func (idx *Index) Search(query string, synonyms map[string][]string, k1, b float64, limit int) []Hit {
	if idx.total == 0 || limit <= 0 {
		return nil
	}
	avg := float64(idx.total) / float64(len(idx.lengths))
	terms := Tokens(query)
	for _, term := range append([]string{query}, terms...) {
		for _, other := range synonyms[term] {
			terms = append(terms, Tokens(other)...)
		}
	}
	hits := make(map[int64]*Hit)
	seen := make(map[string]bool)
	for _, term := range terms {
		if seen[term] {
			continue
		}
		seen[term] = true
		postings := idx.postings[term]
		df := float64(len(postings))
		idf := math.Log1p((float64(len(idx.lengths)) - df + 0.5) / (df + 0.5))
		for id, freq := range postings {
			hit := hits[id]
			if hit == nil {
				hit = &Hit{ID: id}
				hits[id] = hit
			}
			tf := float64(freq)
			hit.Score += idf * tf * (k1 + 1) / (tf + k1*(1-b+b*float64(idx.lengths[id])/avg))
			hit.Keywords = append(hit.Keywords, term)
		}
	}
	results := make([]Hit, 0, len(hits))
	for _, hit := range hits {
		results = append(results, *hit)
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].ID < results[j].ID
		}
		return results[i].Score > results[j].Score
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}
