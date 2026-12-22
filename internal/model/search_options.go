package model

const (
	DefaultPageSize = 40
	DefaultPage     = 1
	MaxPageSize     = 40000
)

type Searcher interface {
	GetPage() int32
	GetSize() int32
	GetQ() string
	GetSort() string
	GetFields() []string
}

type SearchOptions struct {
	Page   int    `json:"page,omitempty"`
	Size   int    `json:"size,omitempty"`
	Search string `json:"q,omitempty"`

	Sort   string   `json:"sort,omitempty"`
	Fields []string `json:"fields,omitempty"`
}

func (s *SearchOptions) GetSize() int { return s.Size }
