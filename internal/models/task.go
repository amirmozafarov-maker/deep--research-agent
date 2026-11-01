package models

// ResearchPlan представляет результат декомпозиции задачи моделью.
type ResearchPlan struct {
	OriginalQuery string        `json:"original_query"`
	Queries       []SearchQuery `json:"queries"`
}

// SearchQuery содержит подзапрос и цель поиска.
type SearchQuery struct {
	Query  string `json:"query"`  // Текст для поисковика
	Target string `json:"target"` // Цель поиска
}

// SearchResult представляет найденный источник в вебе.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
	Content string `json:"content"`
}

// QueryResearchResult связывает подзапрос с найденными по нему результатами.
type QueryResearchResult struct {
	Query   SearchQuery
	Results []SearchResult
}
