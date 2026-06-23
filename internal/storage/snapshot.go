package storage

type Snapshot struct {
	Tables map[string]TableSnapshot `json:"tables"`
}

type TableSnapshot struct {
	NextID  int64                     `json:"next_id"`
	Records map[string]map[string]any `json:"records"`
}

type Storage interface {
	Load() (*Snapshot, error)
	Save(*Snapshot) error
	Close() error
}
