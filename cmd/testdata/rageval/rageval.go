package rageval

import (
	"agent-desk/cmd/testdata/seedlang"
	"agent-desk/internal/models"
	"agent-desk/internal/repositories"
	"encoding/json"
	"fmt"

	"github.com/mlogclub/simple/sqls"
)

// Init creates a small repeatable positive and negative evaluation set for the seeded FAQ base.
func Init(baseID int64, lang seedlang.Language) error {
	if baseID <= 0 {
		return fmt.Errorf("knowledge base ID is required")
	}
	var faq models.KnowledgeFAQ
	if err := sqls.DB().Where("knowledge_base_id = ?", baseID).Order("id").First(&faq).Error; err != nil {
		return err
	}
	var count int64
	if err := sqls.DB().Model(&models.RAGEvalCase{}).Where("knowledge_base_id = ?", baseID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	positive := sample{question: faq.Question, expected: faq.Answer, positive: true, faqIDs: []int64{faq.ID}}
	negative := sample{positive: false}
	if lang == seedlang.English {
		positive.question = "How can I get help with: " + faq.Question
		negative.question = "What is the weather on Mars tomorrow?"
	} else {
		positive.question = "请问" + faq.Question
		negative.question = "火星明天的天气怎么样？"
	}
	for _, s := range []sample{positive, negative} {
		ids, _ := json.Marshal(s.faqIDs)
		row := models.RAGEvalCase{KnowledgeBaseID: baseID, Question: s.question, ExpectedAnswer: s.expected, IsPositive: s.positive, PositiveFAQIDs: string(ids)}
		if err := repositories.InsertEvaluationCase(sqls.DB(), &row); err != nil {
			return err
		}
	}
	return nil
}

type sample struct {
	question, expected string
	positive           bool
	faqIDs             []int64
}
