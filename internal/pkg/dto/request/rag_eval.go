package request

type RetrievalSample struct {
	Question       string  `json:"question"`
	ExpectedAnswer string  `json:"expectedAnswer"`
	Positive       bool    `json:"positive"`
	ChunkIDs       []int64 `json:"chunkIds"`
	DocumentIDs    []int64 `json:"documentIds"`
	FAQIDs         []int64 `json:"faqIds"`
}

type EvaluationReview struct {
	CaseID       int64  `json:"caseId"`
	ReviewStatus string `json:"reviewStatus"`
	Grounded     *bool  `json:"grounded"`
	Consistent   *bool  `json:"consistent"`
}
