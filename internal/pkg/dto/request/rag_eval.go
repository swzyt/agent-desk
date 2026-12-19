package request

type RetrievalSample struct {
	Question       string  `json:"question"`
	ExpectedAnswer string  `json:"expectedAnswer"`
	Positive       bool    `json:"positive"`
	ChunkIDs       []int64 `json:"chunkIds"`
	DocumentIDs    []int64 `json:"documentIds"`
	FAQIDs         []int64 `json:"faqIds"`
}
