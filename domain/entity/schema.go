package entity

type SchemaInfo struct {
	Tables []TableInfo `json:"tables"`
}

type TableInfo struct {
	Name              string             `json:"name"`
	Columns           []ColumnInfo       `json:"columns"`
	PrimaryKey        []string           `json:"primaryKey"`
	ForeignKeys       []FKInfo           `json:"foreignKeys"`
	UniqueConstraints []UniqueConstraint `json:"uniqueConstraints"`
	RowCount          int64              `json:"rowCount"`
}

type ColumnInfo struct {
	Name         string  `json:"name"`
	DataType     string  `json:"dataType"`
	IsNullable   bool    `json:"isNullable"`
	IsPrimaryKey bool    `json:"isPrimaryKey"`
	DefaultValue *string `json:"defaultValue"`
	OrdinalPos   int     `json:"ordinalPosition"`
}

type UniqueConstraint struct {
	ConstraintName string   `json:"constraintName"`
	Columns        []string `json:"columns"`
}

type FKInfo struct {
	ConstraintName   string `json:"constraintName"`
	ColumnName       string `json:"columnName"`
	ReferencedTable  string `json:"referencedTable"`
	ReferencedColumn string `json:"referencedColumn"`
}
