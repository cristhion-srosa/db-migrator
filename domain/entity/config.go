package entity

type MigrationConfig struct {
	WrapInTransaction bool `json:"wrapInTransaction"`
	FetchBatchSize    int  `json:"fetchBatchSize"`
	InsertBatchSize   int  `json:"insertBatchSize"`
	PreserveOriginIDs bool `json:"preserveOriginIDs"`
}
