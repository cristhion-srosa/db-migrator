package rule

import "strings"

// Organized by category rather than by database to avoid duplicate keys,
// since MySQL and PostgreSQL share many type names.
var typeCategories = map[string]string{
	// string
	"varchar":          "string",
	"char":             "string",
	"tinytext":         "string",
	"enum":             "string",
	"set":              "string",
	"nchar":            "string",
	"nvarchar":         "string",
	"national char":    "string",
	"national varchar": "string",
	"character varying": "string",
	"character":         "string",
	"name":              "string",
	"citext":            "string",
	"uuid":              "string",
	"inet":              "string",
	"cidr":              "string",
	"macaddr":           "string",
	"macaddr8":          "string",
	"bit varying":       "string",
	"varbit":            "string",

	// bool (tinyint(1) is MySQL's boolean convention)
	"tinyint(1)": "bool",
	"boolean":    "bool",
	"bool":       "bool",

	// int
	"tinyint":     "int",
	"smallint":    "int",
	"mediumint":   "int",
	"int":         "int",
	"integer":     "int",
	"bigint":      "int",
	"bit":         "int",
	"year":        "int",
	"int2":        "int",
	"int4":        "int",
	"int8":        "int",
	"serial":      "int",
	"smallserial": "int",
	"bigserial":   "int",
	"oid":         "int",

	// float
	"float":            "float",
	"double":           "float",
	"decimal":          "float",
	"numeric":          "float",
	"fixed":            "float",
	"float4":           "float",
	"float8":           "float",
	"double precision": "float",
	"real":             "float",
	"money":            "float",

	// date
	"date":                        "date",
	"datetime":                    "date",
	"timestamp":                   "date",
	"timestamptz":                 "date",
	"timestamp without time zone": "date",
	"timestamp with time zone":    "date",

	// time
	"time":                     "time",
	"time without time zone":   "time",
	"time with time zone":      "time",
	"timetz":                   "time",
	"interval":                 "time",

	// text
	"text":       "text",
	"mediumtext": "text",
	"longtext":   "text",
	"xml":        "text",
	"tsvector":   "text",
	"tsquery":    "text",

	// blob
	"blob":       "blob",
	"tinyblob":   "blob",
	"mediumblob": "blob",
	"longblob":   "blob",
	"binary":     "blob",
	"varbinary":  "blob",
	"bytea":      "blob",

	// json
	"json":    "json",
	"jsonb":   "json",
	"hstore":  "json",

	// spatial (shared names between MySQL and PostgreSQL)
	"geometry":           "spatial",
	"point":              "spatial",
	"linestring":         "spatial",
	"polygon":            "spatial",
	"multipoint":         "spatial",
	"multilinestring":    "spatial",
	"multipolygon":       "spatial",
	"geometrycollection": "spatial",
	"box":                "spatial",
	"circle":             "spatial",
	"line":               "spatial",
	"lseg":               "spatial",
	"path":               "spatial",

	// range (PostgreSQL only)
	"int4range":       "range",
	"int8range":       "range",
	"numrange":        "range",
	"tsrange":         "range",
	"tstzrange":       "range",
	"daterange":       "range",
	"int4multirange":  "range",
	"int8multirange":  "range",
	"nummultirange":   "range",
	"tsmultirange":    "range",
	"tstzmultirange":  "range",
	"datemultirange":  "range",

	// array
	"array": "array",
}

// Strips length/precision suffixes (e.g. varchar(255) -> varchar) and
// normalizes "unsigned" variants before looking up the category.
func NormalizeType(rawType string) string {
	lower := strings.ToLower(strings.TrimSpace(rawType))

	if cat, ok := typeCategories[lower]; ok {
		return cat
	}

	if idx := strings.Index(lower, "("); idx != -1 {
		base := lower[:idx]
		if cat, ok := typeCategories[base]; ok {
			return cat
		}
	}

	// PostgreSQL array types like "integer[]" or "text[]"
	if strings.HasSuffix(lower, "[]") {
		return "array"
	}

	base := strings.TrimSuffix(lower, " unsigned")
	if cat, ok := typeCategories[base]; ok {
		return cat
	}

	if idx := strings.Index(base, "("); idx != -1 {
		base = base[:idx]
		if cat, ok := typeCategories[base]; ok {
			return cat
		}
	}

	return "unknown"
}

// Unknown types are always treated as mismatches to force explicit handling.
func DetectMismatch(originType, targetType string) bool {
	originCat := NormalizeType(originType)
	targetCat := NormalizeType(targetType)

	if originCat == "unknown" || targetCat == "unknown" {
		return true
	}

	return originCat != targetCat
}
