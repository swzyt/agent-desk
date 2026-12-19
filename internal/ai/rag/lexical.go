package rag

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"agent-desk/internal/ai/rag/bm25"
	"agent-desk/internal/models"
	"agent-desk/internal/pkg/enums"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

type lexicalSource struct {
	ID        int64
	UpdatedAt time.Time
}
type lexicalCorpus struct {
	sync.Mutex
	index    *bm25.Index
	rows     map[int64]RetrieveResult
	chunks   map[int64][]int64
	versions map[int64]time.Time
	next     int64
}

var lexicalBases sync.Map

func lexicalMode() bool {
	return os.Getenv("KNOWLEDGE_RETRIEVAL_MODE") == "bm25"
}

func refreshLexical(ctx context.Context, base models.KnowledgeBase) error {
	_, err := searchLexical(ctx, RetrieveRequest{}, []models.KnowledgeBase{base})
	return err
}

func searchLexical(ctx context.Context, req RetrieveRequest, bases []models.KnowledgeBase) ([]RetrieveResult, error) {
	var results []RetrieveResult
	k1, err := strconv.ParseFloat(os.Getenv("BM25_K1"), 64)
	if err != nil || !(k1 > 0 && k1 <= 10) {
		k1 = 1.2
	}
	b, err := strconv.ParseFloat(os.Getenv("BM25_B"), 64)
	if err != nil || !(b >= 0 && b <= 1) {
		b = .75
	}
	var synonyms map[string][]string
	if raw := os.Getenv("BM25_SYNONYMS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &synonyms); err != nil {
			return nil, err
		}
	}
	for _, base := range bases {
		value, _ := lexicalBases.LoadOrStore(base.ID, &lexicalCorpus{})
		corpus := value.(*lexicalCorpus)
		corpus.Lock()
		hits, err := corpus.search(ctx, req, base, synonyms, k1, b)
		corpus.Unlock()
		if err != nil {
			return nil, err
		}
		results = append(results, hits...)
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	return results, nil
}

func (c *lexicalCorpus) search(ctx context.Context, req RetrieveRequest, base models.KnowledgeBase, synonyms map[string][]string, k1, b float64) ([]RetrieveResult, error) {
	if c.index == nil {
		c.index = bm25.New()
		c.rows = map[int64]RetrieveResult{}
		c.chunks = map[int64][]int64{}
		c.versions = map[int64]time.Time{}
	}
	faq := base.KnowledgeType == string(enums.KnowledgeBaseTypeFAQ)
	var model any = &models.KnowledgeDocument{}
	if faq {
		model = &models.KnowledgeFAQ{}
	}
	db := sqls.DB().WithContext(ctx)
	published := func() *gorm.DB {
		return db.Model(model).Where("knowledge_base_id = ? AND status = ? AND (expires_at IS NULL OR expires_at > ?)", base.ID, enums.StatusOk, time.Now())
	}
	var manifest []lexicalSource
	if err := published().Select("id, updated_at").Order("id").Find(&manifest).Error; err != nil {
		return nil, err
	}
	live := make(map[int64]bool, len(manifest))
	var changed []int64
	for _, item := range manifest {
		live[item.ID] = true
		if !c.versions[item.ID].Equal(item.UpdatedAt) {
			changed = append(changed, item.ID)
		}
	}
	for id := range c.versions {
		if !live[id] {
			c.remove(id)
		}
	}
	for len(changed) > 0 {
		n := min(500, len(changed))
		batch := changed[:n]
		changed = changed[n:]
		if faq {
			var items []models.KnowledgeFAQ
			if err := published().Where("id IN ?", batch).Order("id").Find(&items).Error; err != nil {
				return nil, err
			}
			for _, item := range items {
				c.remove(item.ID)
				c.put(item.ID, RetrieveResult{KnowledgeBaseID: base.ID, FaqID: item.ID, FaqQuestion: item.Question, Title: item.Question, Content: item.Answer, ChunkType: "faq", SourceTime: item.UpdatedAt.Format(time.RFC3339)})
				c.versions[item.ID] = item.UpdatedAt
			}
		} else {
			var items []models.KnowledgeDocument
			if err := published().Where("id IN ?", batch).Order("id").Find(&items).Error; err != nil {
				return nil, err
			}
			for _, item := range items {
				parts, err := Index.buildDocumentChunks(ctx, item, base)
				if err != nil {
					return nil, err
				}
				c.remove(item.ID)
				for _, part := range parts {
					c.put(item.ID, RetrieveResult{KnowledgeBaseID: base.ID, DocumentID: item.ID, DocumentTitle: item.Title, Title: part.Title, Content: part.Content, SectionPath: part.SectionPath, ChunkNo: part.ChunkNo, ChunkType: string(part.ChunkType), SourceTime: item.UpdatedAt.Format(time.RFC3339)})
				}
				c.versions[item.ID] = item.UpdatedAt
			}
		}
	}
	limit, _ := resolveKnowledgeBaseSearchOptions(req, &base)
	hits := c.index.Search(req.Query, synonyms, k1, b, limit)
	results := make([]RetrieveResult, 0, len(hits))
	for _, hit := range hits {
		row := c.rows[hit.ID]
		row.Score = float32(hit.Score)
		row.Keywords = hit.Keywords
		results = append(results, row)
	}
	return results, nil
}

func (c *lexicalCorpus) remove(id int64) {
	for _, chunk := range c.chunks[id] {
		c.index.Remove(chunk)
		delete(c.rows, chunk)
	}
	delete(c.versions, id)
	delete(c.chunks, id)
}

func (c *lexicalCorpus) put(source int64, row RetrieveResult) {
	c.next++
	c.chunks[source] = append(c.chunks[source], c.next)
	c.rows[c.next] = row
	c.index.Put(bm25.Document{ID: c.next, Title: row.Title + " " + row.DocumentTitle, Content: row.Content})
}
