package database

import (
	"fmt"
	"strings"

	"db-migrator/domain/port"
)

func buildFetchQuery(
	table string,
	req port.FetchRowsRequest,
	quote func(string) string,
	placeholder func(int) string,
) (string, []interface{}, error) {
	if len(req.Columns) == 0 {
		return "", nil, fmt.Errorf("fetch rows requires at least one column")
	}
	if len(req.After) > 0 && len(req.OrderBy) == 0 {
		return "", nil, fmt.Errorf("fetch rows cursor requires orderBy columns")
	}
	if len(req.After) > 0 && len(req.After) != len(req.OrderBy) {
		return "", nil, fmt.Errorf("fetch rows cursor values do not match orderBy columns")
	}

	quotedCols := make([]string, len(req.Columns))
	for i, c := range req.Columns {
		quotedCols[i] = quote(c)
	}

	orderBy := "1"
	if len(req.OrderBy) > 0 {
		quotedOrder := make([]string, len(req.OrderBy))
		for i, c := range req.OrderBy {
			quotedOrder[i] = quote(c)
		}
		orderBy = strings.Join(quotedOrder, ", ")
	}

	var sb strings.Builder
	sb.WriteString("SELECT ")
	sb.WriteString(strings.Join(quotedCols, ", "))
	sb.WriteString(" FROM ")
	sb.WriteString(quote(table))

	args := make([]interface{}, 0, len(req.After)*(len(req.After)+1)/2+2)
	if len(req.After) > 0 {
		predicate, predicateArgs := buildKeysetPredicate(req.OrderBy, req.After, quote, placeholder, len(args)+1)
		sb.WriteString(" WHERE ")
		sb.WriteString(predicate)
		args = append(args, predicateArgs...)
	}

	sb.WriteString(" ORDER BY ")
	sb.WriteString(orderBy)
	sb.WriteString(" LIMIT ")
	sb.WriteString(placeholder(len(args) + 1))
	args = append(args, req.Limit)

	if len(req.OrderBy) == 0 {
		sb.WriteString(" OFFSET ")
		sb.WriteString(placeholder(len(args) + 1))
		args = append(args, req.Offset)
	}

	return sb.String(), args, nil
}

func buildKeysetPredicate(
	orderBy []string,
	after []interface{},
	quote func(string) string,
	placeholder func(int) string,
	startIndex int,
) (string, []interface{}) {
	clauses := make([]string, 0, len(orderBy))
	args := make([]interface{}, 0, len(after)*(len(after)+1)/2)
	paramIndex := startIndex

	for i := range orderBy {
		parts := make([]string, 0, i+1)
		for j := 0; j < i; j++ {
			parts = append(parts, fmt.Sprintf("%s = %s", quote(orderBy[j]), placeholder(paramIndex)))
			args = append(args, after[j])
			paramIndex++
		}
		parts = append(parts, fmt.Sprintf("%s > %s", quote(orderBy[i]), placeholder(paramIndex)))
		args = append(args, after[i])
		paramIndex++
		clauses = append(clauses, "("+strings.Join(parts, " AND ")+")")
	}

	return strings.Join(clauses, " OR "), args
}
