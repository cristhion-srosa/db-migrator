package entity

type TargetSchemaDraft struct {
	Tables []TargetTableDraft `json:"tables"`
	Enums  []EnumInfo         `json:"enums"`
}

type ColumnTypeOption struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

type ColumnGenerationStrategy struct {
	Table    string `json:"table"`
	Column   string `json:"column"`
	Strategy string `json:"strategy"`
}

type TargetTableDraft struct {
	Name               string                        `json:"name"`
	LiveName           string                        `json:"liveName,omitempty"`
	OriginName         string                        `json:"originName,omitempty"`
	Columns            []TargetColumnDraft           `json:"columns"`
	PrimaryKeyName     string                        `json:"primaryKeyName,omitempty"`
	LivePrimaryKeyName string                        `json:"livePrimaryKeyName,omitempty"`
	PrimaryKey         []string                      `json:"primaryKey"`
	ForeignKeys        []TargetFKDraft               `json:"foreignKeys"`
	PseudoForeignKeys  []TargetPseudoFKDraft         `json:"pseudoForeignKeys,omitempty"`
	UniqueConstraints  []TargetUniqueConstraintDraft `json:"uniqueConstraints"`
	RowCount           int64                         `json:"rowCount,omitempty"`
}

type TargetColumnDraft struct {
	Name               string  `json:"name"`
	LiveName           string  `json:"liveName,omitempty"`
	OriginName         string  `json:"originName,omitempty"`
	DataType           string  `json:"dataType"`
	EnumType           string  `json:"enumType,omitempty"`
	IsNullable         bool    `json:"isNullable"`
	IsPrimaryKey       bool    `json:"isPrimaryKey"`
	AutoIncrement      bool    `json:"autoIncrement,omitempty"`
	GenerationStrategy string  `json:"generationStrategy,omitempty"`
	DefaultValue       *string `json:"defaultValue"`
	OrdinalPos         int     `json:"ordinalPosition"`
	TypeIssue          string  `json:"typeIssue,omitempty"`
}

type TargetUniqueConstraintDraft struct {
	Name     string   `json:"name"`
	LiveName string   `json:"liveName,omitempty"`
	Columns  []string `json:"columns"`
}

type TargetFKDraft struct {
	Name              string   `json:"name"`
	LiveName          string   `json:"liveName,omitempty"`
	Columns           []string `json:"columns,omitempty"`
	ColumnName        string   `json:"columnName"`
	ReferencedTable   string   `json:"referencedTable"`
	ReferencedColumns []string `json:"referencedColumns,omitempty"`
	ReferencedColumn  string   `json:"referencedColumn"`
}

func (f TargetFKDraft) LocalColumns() []string {
	if len(f.Columns) > 0 {
		return append([]string(nil), f.Columns...)
	}
	if f.ColumnName == "" {
		return nil
	}
	return []string{f.ColumnName}
}

func (f TargetFKDraft) RemoteColumns() []string {
	if len(f.ReferencedColumns) > 0 {
		return append([]string(nil), f.ReferencedColumns...)
	}
	if f.ReferencedColumn == "" {
		return nil
	}
	return []string{f.ReferencedColumn}
}

type SchemaChangePlan struct {
	Operations       []SchemaOperation          `json:"operations"`
	Warnings         []SchemaWarning            `json:"warnings"`
	ColumnGeneration []ColumnGenerationStrategy `json:"columnGeneration"`
	ForwardSQL       []string                   `json:"forwardSQL"`
	RollbackSQL      []string                   `json:"rollbackSQL"`
	Blocked          bool                       `json:"blocked"`
}

type SchemaOperation struct {
	Type               string   `json:"type"`
	Table              string   `json:"table"`
	LiveTable          string   `json:"liveTable,omitempty"`
	Column             string   `json:"column,omitempty"`
	LiveColumn         string   `json:"liveColumn,omitempty"`
	EnumName           string   `json:"enumName,omitempty"`
	ConstraintName     string   `json:"constraintName,omitempty"`
	LiveConstraintName string   `json:"liveConstraintName,omitempty"`
	Details            string   `json:"details,omitempty"`
	Columns            []string `json:"columns,omitempty"`
	ForwardSQL         []string `json:"forwardSQL,omitempty"`
	RollbackSQL        []string `json:"rollbackSQL,omitempty"`
}

type CloneOriginTableDraftResult struct {
	Draft TargetSchemaDraft `json:"draft"`
	Table TargetTableDraft  `json:"table"`
}

type AutoCreateSameNameTablesResult struct {
	Draft           TargetSchemaDraft `json:"draft"`
	CreatedMappings []TableMapping    `json:"createdMappings"`
	CreatedTables   []string          `json:"createdTables"`
	SkippedTables   []string          `json:"skippedTables"`
}

type SchemaWarning struct {
	Code     string `json:"code"`
	Level    string `json:"level"`
	Table    string `json:"table,omitempty"`
	Column   string `json:"column,omitempty"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}
