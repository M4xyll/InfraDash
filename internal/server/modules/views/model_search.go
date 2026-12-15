package views

// Search result types (docs/api.md §9 SearchResult.type).
const (
	resultAsset        = "asset"
	resultLocation     = "location"
	resultSubnet       = "subnet"
	resultIP           = "ip"
	resultBackupTarget = "backup_target"
	resultMonitor      = "monitor"
)

// SearchResult is one hit of GET /search.
type SearchResult struct {
	Type     string  `json:"type"`
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Sublabel string  `json:"sublabel"`
	Status   *string `json:"status"`
	URL      string  `json:"url"` // SPA path (docs/api.md §10)
}

// Match ranks: lower is better.
const (
	rankExact    = 0
	rankPrefix   = 1
	rankContains = 2
)

// searchHit is a result with its match rank, before the global merge.
type searchHit struct {
	Result SearchResult
	Rank   int
}

// Search limits.
const (
	searchMinQuery     = 2
	searchDefaultLimit = 10
	searchMaxLimit     = 25
)

// searchScope says which categories the caller may read, and whether asset
// pages may be linked from IP results.
type searchScope struct {
	Assets        bool // assets + locations (assets:read)
	IPAM          bool // subnets + IP addresses (ipam:read)
	BackupTargets bool // storage:read
	Monitors      bool // monitoring:read
}

func (s searchScope) empty() bool { return !s.Assets && !s.IPAM && !s.BackupTargets && !s.Monitors }

// searchQuery is a validated search request.
type searchQuery struct {
	Term     string // lower-cased query
	Prefix   string // LIKE pattern: term%
	Contains string // LIKE pattern: %term%
	Limit    int
	Scope    searchScope
}
