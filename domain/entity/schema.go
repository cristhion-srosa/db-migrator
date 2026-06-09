package entity

type SchemaInfo struct {
	Tables   []TableInfo   `json:"tables"`
	Enums    []EnumInfo    `json:"enums"`
	Triggers []TriggerInfo `json:"triggers"`
}

type EnumInfo struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels"`
}

type TriggerInfo struct {
	Name                  string   `json:"name"`
	Table                 string   `json:"table"`
	Timing                string   `json:"timing"`
	Events                []string `json:"events"`
	Level                 string   `json:"level"`
	EnabledMode           string   `json:"enabledMode,omitempty"`
	DefinitionSQL         string   `json:"definitionSQL"`
	FunctionDefinitionSQL string   `json:"functionDefinitionSQL,omitempty"`
	FunctionSchema        string   `json:"functionSchema,omitempty"`
	FunctionName          string   `json:"functionName,omitempty"`
	Definer               string   `json:"definer,omitempty"`
	ActionOrder           *int     `json:"actionOrder,omitempty"`
}

type TableInfo struct {
	Name              string             `json:"name"`
	Columns           []ColumnInfo       `json:"columns"`
	PrimaryKeyName    string             `json:"primaryKeyName,omitempty"`
	PrimaryKey        []string           `json:"primaryKey"`
	ForeignKeys       []FKInfo           `json:"foreignKeys"`
	UniqueConstraints []UniqueConstraint `json:"uniqueConstraints"`
	RowCount          int64              `json:"rowCount"`
}

type ColumnInfo struct {
	Name            string  `json:"name"`
	DataType        string  `json:"dataType"`
	EnumType        string  `json:"enumType,omitempty"`
	IsNullable      bool    `json:"isNullable"`
	IsPrimaryKey    bool    `json:"isPrimaryKey"`
	IsAutoIncrement bool    `json:"isAutoIncrement,omitempty"`
	DefaultValue    *string `json:"defaultValue"`
	OrdinalPos      int     `json:"ordinalPosition"`
}

type UniqueConstraint struct {
	ConstraintName string   `json:"constraintName"`
	Columns        []string `json:"columns"`
}

type FKInfo struct {
	ConstraintName    string   `json:"constraintName"`
	Columns           []string `json:"columns,omitempty"`
	ColumnName        string   `json:"columnName"`
	ReferencedTable   string   `json:"referencedTable"`
	ReferencedColumns []string `json:"referencedColumns,omitempty"`
	ReferencedColumn  string   `json:"referencedColumn"`
}

func (f FKInfo) LocalColumns() []string {
	if len(f.Columns) > 0 {
		return append([]string(nil), f.Columns...)
	}
	if f.ColumnName == "" {
		return nil
	}
	return []string{f.ColumnName}
}

func (f FKInfo) RemoteColumns() []string {
	if len(f.ReferencedColumns) > 0 {
		return append([]string(nil), f.ReferencedColumns...)
	}
	if f.ReferencedColumn == "" {
		return nil
	}
	return []string{f.ReferencedColumn}
}
