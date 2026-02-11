package rule

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeType(t *testing.T) {
	tests := []struct {
		name     string
		rawType  string
		expected string
	}{
		// MySQL string types
		{"mysql varchar", "varchar(255)", "string"},
		{"mysql char", "char(10)", "string"},
		{"mysql tinytext", "tinytext", "string"},
		{"mysql enum", "enum('a','b')", "string"},
		{"mysql set", "set('x','y')", "string"},
		{"mysql nchar", "nchar(10)", "string"},
		{"mysql nvarchar", "nvarchar(100)", "string"},

		// MySQL bool
		{"mysql tinyint bool", "tinyint(1)", "bool"},
		{"mysql boolean", "boolean", "bool"},

		// MySQL integer types
		{"mysql tinyint non-bool", "tinyint", "int"},
		{"mysql smallint", "smallint", "int"},
		{"mysql mediumint", "mediumint", "int"},
		{"mysql int", "int", "int"},
		{"mysql integer", "integer", "int"},
		{"mysql bigint", "bigint", "int"},
		{"mysql bigint unsigned", "bigint unsigned", "int"},
		{"mysql bit", "bit(8)", "int"},
		{"mysql year", "year", "int"},

		// MySQL float types
		{"mysql float", "float", "float"},
		{"mysql double", "double", "float"},
		{"mysql decimal", "decimal(10,2)", "float"},
		{"mysql numeric", "numeric(10,2)", "float"},
		{"mysql fixed", "fixed(10,2)", "float"},

		// MySQL date/time types
		{"mysql date", "date", "date"},
		{"mysql datetime", "datetime", "date"},
		{"mysql timestamp", "timestamp", "date"},
		{"mysql time", "time", "time"},

		// MySQL text types
		{"mysql text", "text", "text"},
		{"mysql mediumtext", "mediumtext", "text"},
		{"mysql longtext", "longtext", "text"},

		// MySQL blob types
		{"mysql blob", "blob", "blob"},
		{"mysql tinyblob", "tinyblob", "blob"},
		{"mysql mediumblob", "mediumblob", "blob"},
		{"mysql longblob", "longblob", "blob"},
		{"mysql binary", "binary(16)", "blob"},
		{"mysql varbinary", "varbinary(255)", "blob"},

		// MySQL spatial types
		{"mysql geometry", "geometry", "spatial"},
		{"mysql point", "point", "spatial"},
		{"mysql linestring", "linestring", "spatial"},
		{"mysql polygon", "polygon", "spatial"},

		// MySQL JSON
		{"mysql json", "json", "json"},

		// PostgreSQL string types
		{"pg varchar", "character varying(255)", "string"},
		{"pg char", "character(10)", "string"},
		{"pg name", "name", "string"},
		{"pg uuid", "uuid", "string"},
		{"pg inet", "inet", "string"},
		{"pg cidr", "cidr", "string"},
		{"pg macaddr", "macaddr", "string"},
		{"pg bit varying", "bit varying(10)", "string"},

		// PostgreSQL integer types
		{"pg integer", "integer", "int"},
		{"pg int4", "int4", "int"},
		{"pg int8", "int8", "int"},
		{"pg int2", "int2", "int"},
		{"pg serial", "serial", "int"},
		{"pg smallserial", "smallserial", "int"},
		{"pg bigserial", "bigserial", "int"},

		// PostgreSQL float types
		{"pg float4", "float4", "float"},
		{"pg float8", "float8", "float"},
		{"pg numeric", "numeric(10,2)", "float"},
		{"pg double precision", "double precision", "float"},
		{"pg real", "real", "float"},
		{"pg money", "money", "float"},

		// PostgreSQL boolean
		{"pg boolean", "boolean", "bool"},
		{"pg bool", "bool", "bool"},

		// PostgreSQL date/time types
		{"pg timestamp", "timestamp without time zone", "date"},
		{"pg timestamptz", "timestamp with time zone", "date"},
		{"pg date", "date", "date"},
		{"pg time", "time without time zone", "time"},
		{"pg timetz", "time with time zone", "time"},
		{"pg interval", "interval", "time"},

		// PostgreSQL text types
		{"pg text", "text", "text"},
		{"pg xml", "xml", "text"},
		{"pg tsvector", "tsvector", "text"},
		{"pg tsquery", "tsquery", "text"},

		// PostgreSQL binary
		{"pg bytea", "bytea", "blob"},

		// PostgreSQL JSON types
		{"pg jsonb", "jsonb", "json"},

		// PostgreSQL spatial types
		{"pg box", "box", "spatial"},
		{"pg circle", "circle", "spatial"},

		// PostgreSQL range types
		{"pg int4range", "int4range", "range"},
		{"pg tstzrange", "tstzrange", "range"},
		{"pg daterange", "daterange", "range"},

		// PostgreSQL array types
		{"pg integer array", "integer[]", "array"},
		{"pg text array", "text[]", "array"},
		{"pg varchar array", "character varying[]", "array"},

		// PostgreSQL hstore
		{"pg hstore", "hstore", "json"},

		// Case insensitive
		{"uppercase", "VARCHAR(100)", "string"},
		{"mixed case", "BigInt", "int"},

		// Unknown
		{"unknown type", "customtype", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeType(tt.rawType)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDetectMismatch(t *testing.T) {
	tests := []struct {
		name       string
		originType string
		targetType string
		expected   bool
	}{
		{"same category string", "varchar(255)", "character varying(100)", false},
		{"same category int", "int", "int4", false},
		{"same category float", "decimal(10,2)", "numeric(10,2)", false},
		{"same category bool", "tinyint(1)", "boolean", false},
		{"same category date", "datetime", "timestamp without time zone", false},
		{"same category json", "json", "jsonb", false},
		{"same category spatial", "geometry", "point", false},
		{"same category time", "time", "interval", false},
		{"mismatch string to bool", "varchar(10)", "boolean", true},
		{"mismatch int to string", "int", "varchar(255)", true},
		{"mismatch string to int", "varchar(100)", "integer", true},
		{"mismatch text to int", "text", "int4", true},
		{"mismatch json to int", "json", "int4", true},
		{"mismatch array to string", "integer[]", "varchar(255)", true},
		{"unknown origin", "customtype", "int", true},
		{"unknown target", "int", "customtype", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DetectMismatch(tt.originType, tt.targetType)
			assert.Equal(t, tt.expected, result)
		})
	}
}
