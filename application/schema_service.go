package application

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"db-migrator/domain/entity"
	"db-migrator/domain/port"
	"db-migrator/domain/rule"
)

type SchemaService struct{}

func NewSchemaService() *SchemaService {
	return &SchemaService{}
}

func (s *SchemaService) TargetColumnTypeOptions(targetDriver string) []entity.ColumnTypeOption {
	switch strings.ToLower(strings.TrimSpace(targetDriver)) {
	case "mysql":
		return []entity.ColumnTypeOption{
			{Value: "tinyint", Label: "tinyint", Detail: "integer"},
			{Value: "smallint", Label: "smallint", Detail: "integer"},
			{Value: "mediumint", Label: "mediumint", Detail: "integer"},
			{Value: "int", Label: "int", Detail: "integer"},
			{Value: "bigint", Label: "bigint", Detail: "integer"},
			{Value: "decimal(10,2)", Label: "decimal(10,2)", Detail: "numeric"},
			{Value: "float", Label: "float", Detail: "numeric"},
			{Value: "double", Label: "double", Detail: "numeric"},
			{Value: "bit(1)", Label: "bit(1)", Detail: "bit"},
			{Value: "boolean", Label: "boolean", Detail: "boolean alias"},
			{Value: "char(1)", Label: "char(1)", Detail: "string"},
			{Value: "varchar(255)", Label: "varchar(255)", Detail: "string"},
			{Value: "text", Label: "text", Detail: "text"},
			{Value: "mediumtext", Label: "mediumtext", Detail: "text"},
			{Value: "longtext", Label: "longtext", Detail: "text"},
			{Value: "date", Label: "date", Detail: "date/time"},
			{Value: "time", Label: "time", Detail: "date/time"},
			{Value: "datetime", Label: "datetime", Detail: "date/time"},
			{Value: "timestamp", Label: "timestamp", Detail: "date/time"},
			{Value: "year", Label: "year", Detail: "date/time"},
			{Value: "json", Label: "json", Detail: "json"},
			{Value: "binary(16)", Label: "binary(16)", Detail: "binary"},
			{Value: "varbinary(255)", Label: "varbinary(255)", Detail: "binary"},
			{Value: "blob", Label: "blob", Detail: "binary"},
			{Value: "mediumblob", Label: "mediumblob", Detail: "binary"},
			{Value: "longblob", Label: "longblob", Detail: "binary"},
		}
	case "postgres":
		return []entity.ColumnTypeOption{
			{Value: "smallint", Label: "smallint", Detail: "integer"},
			{Value: "integer", Label: "integer", Detail: "integer"},
			{Value: "bigint", Label: "bigint", Detail: "integer"},
			{Value: "smallserial", Label: "smallserial", Detail: "auto-increment"},
			{Value: "serial", Label: "serial", Detail: "auto-increment"},
			{Value: "bigserial", Label: "bigserial", Detail: "auto-increment"},
			{Value: "numeric(10,2)", Label: "numeric(10,2)", Detail: "numeric"},
			{Value: "real", Label: "real", Detail: "numeric"},
			{Value: "double precision", Label: "double precision", Detail: "numeric"},
			{Value: "boolean", Label: "boolean", Detail: "boolean"},
			{Value: "character(1)", Label: "character(1)", Detail: "string"},
			{Value: "character varying(255)", Label: "character varying(255)", Detail: "string"},
			{Value: "text", Label: "text", Detail: "text"},
			{Value: "date", Label: "date", Detail: "date/time"},
			{Value: "time", Label: "time", Detail: "date/time"},
			{Value: "timestamp", Label: "timestamp", Detail: "date/time"},
			{Value: "timestamp with time zone", Label: "timestamp with time zone", Detail: "date/time"},
			{Value: "interval", Label: "interval", Detail: "date/time"},
			{Value: "json", Label: "json", Detail: "json"},
			{Value: "jsonb", Label: "jsonb", Detail: "json"},
			{Value: "uuid", Label: "uuid", Detail: "identifier"},
			{Value: "bytea", Label: "bytea", Detail: "binary"},
			{Value: "inet", Label: "inet", Detail: "network"},
			{Value: "cidr", Label: "cidr", Detail: "network"},
		}
	default:
		return nil
	}
}

func (s *SchemaService) BuildTargetSchemaDraft(schema *entity.SchemaInfo) *entity.TargetSchemaDraft {
	if schema == nil {
		return &entity.TargetSchemaDraft{}
	}

	tables := make([]entity.TargetTableDraft, 0, len(schema.Tables))
	for _, table := range schema.Tables {
		draftTable := entity.TargetTableDraft{
			Name:               table.Name,
			LiveName:           table.Name,
			PrimaryKeyName:     table.PrimaryKeyName,
			LivePrimaryKeyName: table.PrimaryKeyName,
			PrimaryKey:         append([]string(nil), table.PrimaryKey...),
			RowCount:           table.RowCount,
		}

		for _, col := range table.Columns {
			draftTable.Columns = append(draftTable.Columns, entity.TargetColumnDraft{
				Name:               col.Name,
				LiveName:           col.Name,
				DataType:           col.DataType,
				EnumType:           col.EnumType,
				IsNullable:         col.IsNullable,
				IsPrimaryKey:       col.IsPrimaryKey,
				AutoIncrement:      col.IsAutoIncrement,
				GenerationStrategy: inferLiveGenerationStrategy(col),
				DefaultValue:       copyStringPtr(col.DefaultValue),
				OrdinalPos:         col.OrdinalPos,
			})
		}

		for _, uc := range table.UniqueConstraints {
			draftTable.UniqueConstraints = append(draftTable.UniqueConstraints, entity.TargetUniqueConstraintDraft{
				Name:     uc.ConstraintName,
				LiveName: uc.ConstraintName,
				Columns:  append([]string(nil), uc.Columns...),
			})
		}

		for _, fk := range table.ForeignKeys {
			draftTable.ForeignKeys = append(draftTable.ForeignKeys, targetFKDraftFromInfo(fk, fk.ConstraintName))
		}

		s.syncPrimaryKeyFlags(&draftTable)
		tables = append(tables, draftTable)
	}

	return &entity.TargetSchemaDraft{
		Tables: tables,
		Enums:  cloneEnumInfos(schema.Enums),
	}
}

func (s *SchemaService) DraftToSchemaInfo(draft entity.TargetSchemaDraft) *entity.SchemaInfo {
	schema := &entity.SchemaInfo{
		Tables: make([]entity.TableInfo, 0, len(draft.Tables)),
		Enums:  cloneEnumInfos(draft.Enums),
	}

	for _, table := range draft.Tables {
		info := entity.TableInfo{
			Name:           table.Name,
			PrimaryKeyName: table.PrimaryKeyName,
			PrimaryKey:     append([]string(nil), table.PrimaryKey...),
			RowCount:       table.RowCount,
		}

		for _, col := range table.Columns {
			info.Columns = append(info.Columns, entity.ColumnInfo{
				Name:         col.Name,
				DataType:     col.DataType,
				EnumType:     col.EnumType,
				IsNullable:   col.IsNullable,
				IsPrimaryKey: contains(table.PrimaryKey, col.Name),
				DefaultValue: copyStringPtr(col.DefaultValue),
				OrdinalPos:   col.OrdinalPos,
			})
		}

		for _, uc := range table.UniqueConstraints {
			info.UniqueConstraints = append(info.UniqueConstraints, entity.UniqueConstraint{
				ConstraintName: uc.Name,
				Columns:        append([]string(nil), uc.Columns...),
			})
		}

		for _, fk := range table.ForeignKeys {
			info.ForeignKeys = append(info.ForeignKeys, fkInfoFromDraft(fk))
		}

		schema.Tables = append(schema.Tables, info)
	}

	return schema
}

func (s *SchemaService) CreateTargetTableFromOrigin(
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	originTableName, originDriver, targetDriver string,
) (*entity.CloneOriginTableDraftResult, error) {
	originTable, ok := FindTable(originSchema, originTableName)
	if !ok {
		return nil, fmt.Errorf("origin table %s not found", originTableName)
	}

	targetTableName := nextAvailableTableName(draft, originTable.Name, targetDriver)
	cloned, createdEnums := s.cloneOriginTableWithContext(originTable, originSchema, draft, originDriver, targetDriver, targetTableName)

	nextDraft := cloneTargetSchemaDraft(draft)
	nextDraft.Tables = append(nextDraft.Tables, cloned)
	nextDraft.Enums = mergeEnumInfos(nextDraft.Enums, createdEnums)
	remapDraftForeignKeyReferences(&nextDraft)

	return &entity.CloneOriginTableDraftResult{
		Draft: nextDraft,
		Table: cloned,
	}, nil
}

func (s *SchemaService) AutoCreateSameNameTables(
	origin *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	existingMappings []entity.TableMapping,
	originDriver, targetDriver string,
) entity.AutoCreateSameNameTablesResult {
	result := entity.AutoCreateSameNameTablesResult{
		Draft: cloneTargetSchemaDraft(draft),
	}

	mappedOrigins := make(map[string]bool)
	for _, mapping := range existingMappings {
		mappedOrigins[mapping.OriginTable] = true
	}
	draftTables := make(map[string]bool)
	draftTablesByOrigin := make(map[string]bool)
	for _, table := range result.Draft.Tables {
		draftTables[table.Name] = true
		if table.OriginName != "" {
			draftTablesByOrigin[table.OriginName] = true
		}
	}

	for _, originTable := range origin.Tables {
		switch {
		case mappedOrigins[originTable.Name]:
			result.SkippedTables = append(result.SkippedTables, originTable.Name)
		case draftTables[originTable.Name], draftTablesByOrigin[originTable.Name]:
			result.SkippedTables = append(result.SkippedTables, originTable.Name)
		default:
			targetTableName := nextAvailableTableName(result.Draft, originTable.Name, targetDriver)
			cloned, createdEnums := s.cloneOriginTableWithContext(originTable, origin, result.Draft, originDriver, targetDriver, targetTableName)
			result.Draft.Tables = append(result.Draft.Tables, cloned)
			result.Draft.Enums = mergeEnumInfos(result.Draft.Enums, createdEnums)
			draftTables[cloned.Name] = true
			result.CreatedTables = append(result.CreatedTables, cloned.Name)
			result.CreatedMappings = append(result.CreatedMappings, entity.TableMapping{
				ID:             fmt.Sprintf("%s->%s", originTable.Name, cloned.Name),
				OriginTable:    originTable.Name,
				TargetTable:    cloned.Name,
				ColumnMappings: NewMappingService().AutoMapColumnsFromDraft(originTable, cloned),
			})
		}
	}

	remapDraftForeignKeyReferences(&result.Draft)
	return result
}

func (s *SchemaService) CloneOriginTable(origin entity.TableInfo, originDriver, targetDriver string) entity.TargetTableDraft {
	table, _ := s.cloneOriginTableWithContext(
		origin,
		nil,
		entity.TargetSchemaDraft{},
		originDriver,
		targetDriver,
		nextAvailableTableName(entity.TargetSchemaDraft{}, origin.Name, targetDriver),
	)
	return table
}

func (s *SchemaService) CloneOriginColumn(origin entity.ColumnInfo, originDriver, targetDriver string) entity.TargetColumnDraft {
	if isEnumColumn(origin) {
		return entity.TargetColumnDraft{
			Name:         origin.Name,
			OriginName:   origin.Name,
			DataType:     "enum",
			EnumType:     origin.EnumType,
			IsNullable:   origin.IsNullable,
			IsPrimaryKey: origin.IsPrimaryKey,
			DefaultValue: cloneDefaultValue(origin.DefaultValue, originDriver, targetDriver, "enum"),
			OrdinalPos:   origin.OrdinalPos,
		}
	}

	targetType, typeIssue := mapTypeForTarget(origin.DataType, originDriver, targetDriver)
	targetType = promoteAutoIncrementTargetType(origin, targetType, targetDriver)
	generationStrategy := ""
	if origin.IsPrimaryKey && isUUIDType(targetType) {
		generationStrategy = "uuidv7"
	}
	return entity.TargetColumnDraft{
		Name:               origin.Name,
		OriginName:         origin.Name,
		DataType:           targetType,
		EnumType:           "",
		IsNullable:         origin.IsNullable,
		IsPrimaryKey:       origin.IsPrimaryKey,
		AutoIncrement:      origin.IsAutoIncrement,
		GenerationStrategy: generationStrategy,
		DefaultValue:       cloneDefaultValue(origin.DefaultValue, originDriver, targetDriver, targetType),
		OrdinalPos:         origin.OrdinalPos,
		TypeIssue:          typeIssue,
	}
}

func promoteAutoIncrementTargetType(origin entity.ColumnInfo, targetType, targetDriver string) string {
	if !origin.IsPrimaryKey || !origin.IsAutoIncrement {
		return targetType
	}
	if strings.ToLower(strings.TrimSpace(targetDriver)) != "postgres" {
		return targetType
	}

	switch baseType(targetType) {
	case "smallint", "int2", "smallserial":
		return "smallserial"
	case "integer", "int4", "serial":
		return "serial"
	case "bigint", "int8", "bigserial":
		return "bigserial"
	default:
		return targetType
	}
}

func (s *SchemaService) cloneOriginTableWithContext(
	origin entity.TableInfo,
	originSchema *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	originDriver, targetDriver, targetTableName string,
) (entity.TargetTableDraft, []entity.EnumInfo) {
	table := entity.TargetTableDraft{
		Name:               clampTargetIdentifier(targetTableName, targetDriver),
		OriginName:         origin.Name,
		PrimaryKeyName:     generatePrimaryKeyName(targetDriver, targetTableName),
		LivePrimaryKeyName: "",
		PrimaryKey:         nil,
		RowCount:           origin.RowCount,
	}
	columnNames := make(map[string]bool)
	columnNameMap := make(map[string]string, len(origin.Columns))

	workingEnums := cloneEnumInfos(draft.Enums)
	var createdEnums []entity.EnumInfo

	for _, col := range origin.Columns {
		cloned, createdEnum := s.cloneOriginColumnWithContext(col, originSchema, workingEnums, originDriver, targetDriver, targetTableName)
		cloned.Name = nextAvailableTargetIdentifier(columnNames, cloned.Name, targetDriver)
		columnNames[cloned.Name] = true
		columnNameMap[col.Name] = cloned.Name
		table.Columns = append(table.Columns, cloned)
		if createdEnum != nil {
			workingEnums = mergeEnumInfos(workingEnums, []entity.EnumInfo{*createdEnum})
			if !enumExists(createdEnums, createdEnum.Name) {
				createdEnums = append(createdEnums, *createdEnum)
			}
		}
	}
	table.PrimaryKey = remapNames(origin.PrimaryKey, columnNameMap)

	for idx, uc := range origin.UniqueConstraints {
		table.UniqueConstraints = append(table.UniqueConstraints, entity.TargetUniqueConstraintDraft{
			Name:    generateUniqueConstraintName(targetDriver, targetTableName, uc.Columns, idx),
			Columns: remapNames(uc.Columns, columnNameMap),
		})
	}

	for idx, fk := range origin.ForeignKeys {
		localColumns := remapNames(fk.LocalColumns(), columnNameMap)
		remoteColumns := append([]string(nil), fk.RemoteColumns()...)
		table.ForeignKeys = append(table.ForeignKeys, entity.TargetFKDraft{
			Name:              generateForeignKeyName(targetDriver, targetTableName, firstOrEmpty(fk.LocalColumns()), fk.ReferencedTable, idx),
			Columns:           localColumns,
			ColumnName:        firstOrEmpty(localColumns),
			ReferencedTable:   fk.ReferencedTable,
			ReferencedColumns: remoteColumns,
			ReferencedColumn:  firstOrEmpty(remoteColumns),
		})
	}

	s.syncPrimaryKeyFlags(&table)
	return table, createdEnums
}

func (s *SchemaService) cloneOriginColumnWithContext(
	origin entity.ColumnInfo,
	originSchema *entity.SchemaInfo,
	existingEnums []entity.EnumInfo,
	originDriver, targetDriver, targetTableName string,
) (entity.TargetColumnDraft, *entity.EnumInfo) {
	if !isEnumColumn(origin) {
		return s.CloneOriginColumn(origin, originDriver, targetDriver), nil
	}

	originEnum, ok := findEnumDefinition(originSchema, origin)
	if !ok {
		return entity.TargetColumnDraft{
			Name:          origin.Name,
			OriginName:    origin.Name,
			DataType:      "",
			EnumType:      "",
			IsNullable:    origin.IsNullable,
			IsPrimaryKey:  origin.IsPrimaryKey,
			AutoIncrement: origin.IsAutoIncrement,
			DefaultValue:  cloneDefaultValue(origin.DefaultValue, originDriver, targetDriver, ""),
			OrdinalPos:    origin.OrdinalPos,
			TypeIssue:     fmt.Sprintf("missing enum metadata for %s", origin.Name),
		}, nil
	}

	targetEnumName, createdEnum := resolveTargetEnum(originEnum, existingEnums, originDriver, targetDriver, targetTableName, origin.Name)
	return entity.TargetColumnDraft{
		Name:          origin.Name,
		OriginName:    origin.Name,
		DataType:      "enum",
		EnumType:      targetEnumName,
		IsNullable:    origin.IsNullable,
		IsPrimaryKey:  origin.IsPrimaryKey,
		AutoIncrement: origin.IsAutoIncrement,
		DefaultValue:  cloneDefaultValue(origin.DefaultValue, originDriver, targetDriver, "enum"),
		OrdinalPos:    origin.OrdinalPos,
	}, createdEnum
}

func (s *SchemaService) tableDraftToTableInfo(table entity.TargetTableDraft) entity.TableInfo {
	info := entity.TableInfo{
		Name:           table.Name,
		PrimaryKeyName: table.PrimaryKeyName,
		PrimaryKey:     append([]string(nil), table.PrimaryKey...),
		RowCount:       table.RowCount,
	}
	for _, col := range table.Columns {
		info.Columns = append(info.Columns, entity.ColumnInfo{
			Name:            col.Name,
			DataType:        col.DataType,
			EnumType:        col.EnumType,
			IsNullable:      col.IsNullable,
			IsPrimaryKey:    contains(table.PrimaryKey, col.Name),
			IsAutoIncrement: col.AutoIncrement,
			DefaultValue:    copyStringPtr(col.DefaultValue),
			OrdinalPos:      col.OrdinalPos,
		})
	}
	return info
}

func (s *SchemaService) BuildChangePlan(
	ctx context.Context,
	live *entity.SchemaInfo,
	draft entity.TargetSchemaDraft,
	target port.DatabasePort,
) (*entity.SchemaChangePlan, error) {
	plan := &entity.SchemaChangePlan{}
	liveByName := make(map[string]entity.TableInfo)
	draftByName := make(map[string]entity.TargetTableDraft, len(draft.Tables))
	for _, table := range live.Tables {
		liveByName[table.Name] = table
	}
	for _, table := range draft.Tables {
		draftByName[table.Name] = table
	}
	liveToDraftTableNames := make(map[string]string)
	columnRenameMapsByLiveTable := make(map[string]map[string]string)
	for _, table := range draft.Tables {
		if table.LiveName != "" {
			liveToDraftTableNames[table.LiveName] = table.Name
			columnRenameMapsByLiveTable[table.LiveName] = buildColumnRenameMap(table)
		}
	}

	seenLiveTables := make(map[string]bool)
	rowCountCache := make(map[string]int64)

	getExactRowCount := func(table string) (int64, error) {
		if count, ok := rowCountCache[table]; ok {
			return count, nil
		}
		count, err := target.GetRowCount(ctx, table)
		if err != nil {
			return 0, err
		}
		rowCountCache[table] = count
		return count, nil
	}

	var renameTableOps []entity.SchemaOperation
	var createEnumOps []entity.SchemaOperation
	var createTableOps []entity.SchemaOperation
	var renameColumnOps []entity.SchemaOperation
	var addColumnOps []entity.SchemaOperation
	var alterColumnOps []entity.SchemaOperation
	var replacePKOps []entity.SchemaOperation
	var uniqueOps []entity.SchemaOperation
	var fkOps []entity.SchemaOperation

	if strings.EqualFold(target.Driver(), "postgres") {
		enumOps, enumWarnings := s.planEnumOperations(live, draft)
		createEnumOps = append(createEnumOps, enumOps...)
		plan.Warnings = append(plan.Warnings, enumWarnings...)
	}

	for _, draftTable := range draft.Tables {
		schemaForeignKeys, pseudoDerived := schemaForeignKeysForTable(draftTable, draftByName)

		for _, draftCol := range draftTable.Columns {
			strategy := effectiveGenerationStrategy(draftCol, draftTable.PrimaryKey)
			if strategy == "" {
				continue
			}
			plan.ColumnGeneration = append(plan.ColumnGeneration, entity.ColumnGenerationStrategy{
				Table:    draftTable.Name,
				Column:   draftCol.Name,
				Strategy: strategy,
			})
			if strategy == "database_default" && isBlankStringPtr(draftCol.DefaultValue) {
				plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
					Code:     "missing_uuid_database_default",
					Level:    "error",
					Table:    draftTable.Name,
					Column:   draftCol.Name,
					Message:  fmt.Sprintf("column %s.%s uses database default UUID generation but has no default expression", draftTable.Name, draftCol.Name),
					Blocking: true,
				})
			}
		}

		if invalidCols := invalidTypeColumns(draftTable, draft.Enums); len(invalidCols) > 0 {
			for _, col := range invalidCols {
				plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
					Code:     "unsupported_target_type",
					Level:    "error",
					Table:    draftTable.Name,
					Column:   col.Name,
					Message:  fmt.Sprintf("column %s.%s requires a supported target type before schema changes can be applied", draftTable.Name, col.Name),
					Blocking: true,
				})
			}
		}

		if draftTable.LiveName == "" {
			createTableOps = append(createTableOps, entity.SchemaOperation{
				Type:    "create_table",
				Table:   draftTable.Name,
				Details: fmt.Sprintf("Create table %s with %d columns", draftTable.Name, len(draftTable.Columns)),
			})
			for _, fk := range schemaForeignKeys {
				details := fmt.Sprintf("Add foreign key %s on %s", fk.Name, draftTable.Name)
				if pseudoDerived[fk.Name] {
					details = fmt.Sprintf("Add foreign key %s on %s (derived from pseudo foreign key)", fk.Name, draftTable.Name)
				}
				fkOps = append(fkOps, entity.SchemaOperation{
					Type:           "add_foreign_key",
					Table:          draftTable.Name,
					ConstraintName: fk.Name,
					Column:         firstOrEmpty(fk.LocalColumns()),
					Details:        details,
				})
			}
			continue
		}

		liveTable, ok := liveByName[draftTable.LiveName]
		if !ok {
			plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
				Code:     "missing_live_table",
				Level:    "error",
				Table:    draftTable.Name,
				Message:  fmt.Sprintf("live target table %s is no longer available", draftTable.LiveName),
				Blocking: true,
			})
			continue
		}
		seenLiveTables[draftTable.LiveName] = true

		if draftTable.Name != draftTable.LiveName {
			renameTableOps = append(renameTableOps, entity.SchemaOperation{
				Type:      "rename_table",
				Table:     draftTable.Name,
				LiveTable: draftTable.LiveName,
				Details:   fmt.Sprintf("Rename table %s to %s", draftTable.LiveName, draftTable.Name),
			})
		}

		liveColumnsByName := make(map[string]entity.ColumnInfo)
		for _, col := range liveTable.Columns {
			liveColumnsByName[col.Name] = col
		}
		columnRenameMap := buildColumnRenameMap(draftTable)
		seenLiveColumns := make(map[string]bool)

		for _, draftCol := range draftTable.Columns {
			if draftCol.LiveName == "" {
				addColumnOps = append(addColumnOps, entity.SchemaOperation{
					Type:    "add_column",
					Table:   draftTable.Name,
					Column:  draftCol.Name,
					Details: fmt.Sprintf("Add column %s.%s", draftTable.Name, draftCol.Name),
				})
				continue
			}

			liveCol, ok := liveColumnsByName[draftCol.LiveName]
			if !ok {
				plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
					Code:     "missing_live_column",
					Level:    "error",
					Table:    draftTable.Name,
					Column:   draftCol.Name,
					Message:  fmt.Sprintf("live target column %s.%s is no longer available", draftTable.LiveName, draftCol.LiveName),
					Blocking: true,
				})
				continue
			}
			seenLiveColumns[draftCol.LiveName] = true

			if draftCol.Name != draftCol.LiveName {
				renameColumnOps = append(renameColumnOps, entity.SchemaOperation{
					Type:       "rename_column",
					Table:      draftTable.Name,
					LiveTable:  draftTable.LiveName,
					Column:     draftCol.Name,
					LiveColumn: draftCol.LiveName,
					Details:    fmt.Sprintf("Rename column %s.%s to %s", draftTable.Name, draftCol.LiveName, draftCol.Name),
				})
			}

			if columnAlterRequired(liveCol, draftCol, draftTable.PrimaryKey) {
				if risky, reason := riskyColumnChange(liveCol, draftCol, draftTable.PrimaryKey); risky {
					count, err := getExactRowCount(draftTable.LiveName)
					if err != nil {
						return nil, err
					}
					if count > 0 {
						plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
							Code:     "risky_column_change",
							Level:    "error",
							Table:    draftTable.Name,
							Column:   draftCol.Name,
							Message:  fmt.Sprintf("cannot apply %s on non-empty target table %s (%d rows)", reason, draftTable.LiveName, count),
							Blocking: true,
						})
					}
				}

				alterColumnOps = append(alterColumnOps, entity.SchemaOperation{
					Type:       "alter_column",
					Table:      draftTable.Name,
					LiveTable:  draftTable.LiveName,
					Column:     draftCol.Name,
					LiveColumn: draftCol.LiveName,
					Details:    fmt.Sprintf("Alter column %s.%s", draftTable.Name, draftCol.Name),
				})
			}
		}

		for _, liveCol := range liveTable.Columns {
			if !seenLiveColumns[liveCol.Name] {
				plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
					Code:     "drop_column_not_supported",
					Level:    "error",
					Table:    draftTable.Name,
					Column:   liveCol.Name,
					Message:  fmt.Sprintf("dropping existing target column %s.%s is not supported", draftTable.Name, liveCol.Name),
					Blocking: true,
				})
			}
		}

		normalizedLivePK := normalizeNames(liveTable.PrimaryKey, columnRenameMap)
		if !equalStrings(normalizedLivePK, draftTable.PrimaryKey) {
			if len(draftTable.PrimaryKey) == 0 {
				plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
					Code:     "drop_primary_key_not_supported",
					Level:    "error",
					Table:    draftTable.Name,
					Message:  fmt.Sprintf("removing the primary key from %s is not supported", draftTable.Name),
					Blocking: true,
				})
			} else {
				count, err := getExactRowCount(draftTable.LiveName)
				if err != nil {
					return nil, err
				}
				if count > 0 {
					plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
						Code:     "risky_primary_key_change",
						Level:    "error",
						Table:    draftTable.Name,
						Message:  fmt.Sprintf("cannot change the primary key on non-empty target table %s (%d rows)", draftTable.LiveName, count),
						Blocking: true,
					})
				}
				replacePKOps = append(replacePKOps, entity.SchemaOperation{
					Type:               "replace_primary_key",
					Table:              draftTable.Name,
					LiveTable:          draftTable.LiveName,
					ConstraintName:     draftTable.PrimaryKeyName,
					LiveConstraintName: liveTable.PrimaryKeyName,
					Columns:            append([]string(nil), draftTable.PrimaryKey...),
					Details:            fmt.Sprintf("Update primary key on %s", draftTable.Name),
				})
			}
		}

		uniqueChanges, uniqueWarnings, err := s.diffUniqueConstraints(getExactRowCount, liveTable, draftTable, columnRenameMap)
		if err != nil {
			return nil, err
		}
		uniqueOps = append(uniqueOps, uniqueChanges...)
		plan.Warnings = append(plan.Warnings, uniqueWarnings...)

		schemaDraftTable := draftTable
		schemaDraftTable.ForeignKeys = schemaForeignKeys
		fkChanges, fkWarnings, err := s.diffForeignKeys(getExactRowCount, liveTable, schemaDraftTable, columnRenameMap, liveToDraftTableNames, columnRenameMapsByLiveTable)
		if err != nil {
			return nil, err
		}
		for index := range fkChanges {
			if pseudoDerived[fkChanges[index].ConstraintName] {
				fkChanges[index].Details = fmt.Sprintf("%s (derived from pseudo foreign key)", fkChanges[index].Details)
			}
		}
		fkOps = append(fkOps, fkChanges...)
		plan.Warnings = append(plan.Warnings, fkWarnings...)
	}

	for _, liveTable := range live.Tables {
		if !seenLiveTables[liveTable.Name] {
			plan.Warnings = append(plan.Warnings, entity.SchemaWarning{
				Code:     "drop_table_not_supported",
				Level:    "error",
				Table:    liveTable.Name,
				Message:  fmt.Sprintf("dropping existing target table %s is not supported", liveTable.Name),
				Blocking: true,
			})
		}
	}

	plan.Operations = append(plan.Operations, renameTableOps...)
	plan.Operations = append(plan.Operations, createEnumOps...)
	plan.Operations = append(plan.Operations, createTableOps...)
	plan.Operations = append(plan.Operations, renameColumnOps...)
	plan.Operations = append(plan.Operations, addColumnOps...)
	plan.Operations = append(plan.Operations, alterColumnOps...)
	plan.Operations = append(plan.Operations, replacePKOps...)
	plan.Operations = append(plan.Operations, uniqueOps...)
	plan.Operations = append(plan.Operations, fkOps...)

	for _, warning := range plan.Warnings {
		if warning.Blocking {
			plan.Blocked = true
		}
	}

	if plan.Blocked {
		return plan, nil
	}

	rendered, err := target.RenderSchemaPlan(live, draft, *plan)
	if err != nil {
		return nil, err
	}
	return &rendered, nil
}

func (s *SchemaService) diffUniqueConstraints(
	getExactRowCount func(string) (int64, error),
	liveTable entity.TableInfo,
	draftTable entity.TargetTableDraft,
	columnRenameMap map[string]string,
) ([]entity.SchemaOperation, []entity.SchemaWarning, error) {
	var ops []entity.SchemaOperation
	var warnings []entity.SchemaWarning

	liveByName := make(map[string]entity.UniqueConstraint)
	for _, uc := range liveTable.UniqueConstraints {
		liveByName[uc.ConstraintName] = uc
	}
	seen := make(map[string]bool)

	for _, uc := range draftTable.UniqueConstraints {
		if uc.LiveName == "" {
			count, err := getExactRowCount(draftTable.LiveName)
			if err != nil {
				return nil, nil, err
			}
			if count > 0 {
				warnings = append(warnings, entity.SchemaWarning{
					Code:     "risky_unique_change",
					Level:    "error",
					Table:    draftTable.Name,
					Message:  fmt.Sprintf("cannot add unique constraint %s on non-empty target table %s (%d rows)", uc.Name, draftTable.LiveName, count),
					Blocking: true,
				})
			}
			ops = append(ops, entity.SchemaOperation{
				Type:           "add_unique_constraint",
				Table:          draftTable.Name,
				LiveTable:      draftTable.LiveName,
				ConstraintName: uc.Name,
				Columns:        append([]string(nil), uc.Columns...),
				Details:        fmt.Sprintf("Add unique constraint %s on %s", uc.Name, draftTable.Name),
			})
			continue
		}

		liveUC, ok := liveByName[uc.LiveName]
		if !ok {
			warnings = append(warnings, entity.SchemaWarning{
				Code:     "missing_live_unique",
				Level:    "error",
				Table:    draftTable.Name,
				Message:  fmt.Sprintf("live unique constraint %s on %s is no longer available", uc.LiveName, draftTable.Name),
				Blocking: true,
			})
			continue
		}
		seen[uc.LiveName] = true

		normalizedLiveColumns := normalizeNames(liveUC.Columns, columnRenameMap)
		if !equalStrings(normalizedLiveColumns, uc.Columns) {
			count, err := getExactRowCount(draftTable.LiveName)
			if err != nil {
				return nil, nil, err
			}
			if count > 0 {
				warnings = append(warnings, entity.SchemaWarning{
					Code:     "risky_unique_change",
					Level:    "error",
					Table:    draftTable.Name,
					Message:  fmt.Sprintf("cannot change unique constraint %s on non-empty target table %s (%d rows)", uc.LiveName, draftTable.LiveName, count),
					Blocking: true,
				})
			}
			ops = append(ops, entity.SchemaOperation{
				Type:               "replace_unique_constraint",
				Table:              draftTable.Name,
				LiveTable:          draftTable.LiveName,
				ConstraintName:     uc.Name,
				LiveConstraintName: uc.LiveName,
				Columns:            append([]string(nil), uc.Columns...),
				Details:            fmt.Sprintf("Update unique constraint %s on %s", uc.LiveName, draftTable.Name),
			})
		}
	}

	for _, liveUC := range liveTable.UniqueConstraints {
		if !seen[liveUC.ConstraintName] {
			warnings = append(warnings, entity.SchemaWarning{
				Code:     "drop_unique_not_supported",
				Level:    "error",
				Table:    draftTable.Name,
				Message:  fmt.Sprintf("dropping unique constraint %s on %s is not supported", liveUC.ConstraintName, draftTable.Name),
				Blocking: true,
			})
		}
	}

	return ops, warnings, nil
}

func (s *SchemaService) diffForeignKeys(
	getExactRowCount func(string) (int64, error),
	liveTable entity.TableInfo,
	draftTable entity.TargetTableDraft,
	columnRenameMap map[string]string,
	tableRenameMap map[string]string,
	referencedColumnRenameMaps map[string]map[string]string,
) ([]entity.SchemaOperation, []entity.SchemaWarning, error) {
	var ops []entity.SchemaOperation
	var warnings []entity.SchemaWarning

	liveByName := make(map[string]entity.FKInfo)
	for _, fk := range liveTable.ForeignKeys {
		liveByName[fk.ConstraintName] = fk
	}
	seen := make(map[string]bool)

	for _, fk := range draftTable.ForeignKeys {
		if fk.LiveName == "" {
			count, err := getExactRowCount(draftTable.LiveName)
			if err != nil {
				return nil, nil, err
			}
			if count > 0 {
				warnings = append(warnings, entity.SchemaWarning{
					Code:     "risky_foreign_key_change",
					Level:    "error",
					Table:    draftTable.Name,
					Message:  fmt.Sprintf("cannot add foreign key %s on non-empty target table %s (%d rows)", fk.Name, draftTable.LiveName, count),
					Blocking: true,
				})
			}
			ops = append(ops, entity.SchemaOperation{
				Type:           "add_foreign_key",
				Table:          draftTable.Name,
				LiveTable:      draftTable.LiveName,
				ConstraintName: fk.Name,
				Column:         firstOrEmpty(fk.LocalColumns()),
				Details:        fmt.Sprintf("Add foreign key %s on %s", fk.Name, draftTable.Name),
			})
			continue
		}

		liveFK, ok := liveByName[fk.LiveName]
		if !ok {
			warnings = append(warnings, entity.SchemaWarning{
				Code:     "missing_live_foreign_key",
				Level:    "error",
				Table:    draftTable.Name,
				Message:  fmt.Sprintf("live foreign key %s on %s is no longer available", fk.LiveName, draftTable.Name),
				Blocking: true,
			})
			continue
		}
		seen[fk.LiveName] = true

		normalizedLiveColumns := remapNames(liveFK.LocalColumns(), columnRenameMap)
		normalizedLiveRefTable := remapName(liveFK.ReferencedTable, tableRenameMap)
		normalizedLiveRefColumns := liveFK.RemoteColumns()
		if refColumnMap, ok := referencedColumnRenameMaps[liveFK.ReferencedTable]; ok {
			normalizedLiveRefColumns = remapNames(liveFK.RemoteColumns(), refColumnMap)
		}
		if !equalOrderedStrings(normalizedLiveColumns, fk.LocalColumns()) ||
			normalizedLiveRefTable != fk.ReferencedTable ||
			!equalOrderedStrings(normalizedLiveRefColumns, fk.RemoteColumns()) {
			count, err := getExactRowCount(draftTable.LiveName)
			if err != nil {
				return nil, nil, err
			}
			if count > 0 {
				warnings = append(warnings, entity.SchemaWarning{
					Code:     "risky_foreign_key_change",
					Level:    "error",
					Table:    draftTable.Name,
					Message:  fmt.Sprintf("cannot change foreign key %s on non-empty target table %s (%d rows)", fk.LiveName, draftTable.LiveName, count),
					Blocking: true,
				})
			}
			ops = append(ops, entity.SchemaOperation{
				Type:               "replace_foreign_key",
				Table:              draftTable.Name,
				LiveTable:          draftTable.LiveName,
				ConstraintName:     fk.Name,
				LiveConstraintName: fk.LiveName,
				Column:             firstOrEmpty(fk.LocalColumns()),
				Details:            fmt.Sprintf("Update foreign key %s on %s", fk.LiveName, draftTable.Name),
			})
		}
	}

	for _, liveFK := range liveTable.ForeignKeys {
		if !seen[liveFK.ConstraintName] {
			warnings = append(warnings, entity.SchemaWarning{
				Code:     "drop_foreign_key_not_supported",
				Level:    "error",
				Table:    draftTable.Name,
				Message:  fmt.Sprintf("dropping foreign key %s on %s is not supported", liveFK.ConstraintName, draftTable.Name),
				Blocking: true,
			})
		}
	}

	return ops, warnings, nil
}

func (s *SchemaService) syncPrimaryKeyFlags(table *entity.TargetTableDraft) {
	for i := range table.Columns {
		table.Columns[i].IsPrimaryKey = contains(table.PrimaryKey, table.Columns[i].Name)
		table.Columns[i].GenerationStrategy = effectiveGenerationStrategy(table.Columns[i], table.PrimaryKey)
	}
}

func (s *SchemaService) planEnumOperations(live *entity.SchemaInfo, draft entity.TargetSchemaDraft) ([]entity.SchemaOperation, []entity.SchemaWarning) {
	liveEnums := make(map[string]entity.EnumInfo)
	for _, enumInfo := range live.Enums {
		liveEnums[enumInfo.Name] = enumInfo
	}

	usedEnums := make(map[string]bool)
	for _, table := range draft.Tables {
		for _, col := range table.Columns {
			if isEnumDraftColumn(col) {
				usedEnums[col.EnumType] = true
			}
		}
	}

	var ops []entity.SchemaOperation
	var warnings []entity.SchemaWarning
	for _, enumInfo := range draft.Enums {
		if !usedEnums[enumInfo.Name] {
			continue
		}
		if liveEnum, ok := liveEnums[enumInfo.Name]; ok {
			if !equalStrings(liveEnum.Labels, enumInfo.Labels) {
				warnings = append(warnings, entity.SchemaWarning{
					Code:     "enum_conflict",
					Level:    "error",
					Message:  fmt.Sprintf("enum %s already exists on the target with different labels", enumInfo.Name),
					Blocking: true,
				})
			}
			continue
		}
		ops = append(ops, entity.SchemaOperation{
			Type:     "create_enum",
			EnumName: enumInfo.Name,
			Details:  fmt.Sprintf("Create enum %s", enumInfo.Name),
		})
	}

	return ops, warnings
}

func invalidTypeColumns(table entity.TargetTableDraft, enums []entity.EnumInfo) []entity.TargetColumnDraft {
	var cols []entity.TargetColumnDraft
	for _, col := range table.Columns {
		if strings.TrimSpace(col.DataType) == "" || strings.TrimSpace(col.TypeIssue) != "" {
			cols = append(cols, col)
			continue
		}
		if isEnumDraftColumn(col) && !enumExists(enums, col.EnumType) {
			cols = append(cols, col)
		}
	}
	return cols
}

func inferLiveGenerationStrategy(column entity.ColumnInfo) string {
	if !column.IsPrimaryKey || !isUUIDType(column.DataType) {
		return ""
	}
	if !isBlankStringPtr(column.DefaultValue) {
		return "database_default"
	}
	return "uuidv7"
}

func effectiveGenerationStrategy(column entity.TargetColumnDraft, primaryKey []string) string {
	if !contains(primaryKey, column.Name) || !isUUIDType(column.DataType) {
		return ""
	}

	strategy := strings.ToLower(strings.TrimSpace(column.GenerationStrategy))
	switch strategy {
	case "database_default", "uuidv4", "uuidv7":
		return strategy
	}

	if !isBlankStringPtr(column.DefaultValue) {
		return "database_default"
	}
	return "uuidv7"
}

func isUUIDType(dataType string) bool {
	return baseType(dataType) == "uuid"
}

func isBlankStringPtr(value *string) bool {
	return value == nil || strings.TrimSpace(*value) == ""
}

func columnAlterRequired(live entity.ColumnInfo, draft entity.TargetColumnDraft, primaryKey []string) bool {
	return !equalFoldTrimmed(live.DataType, draft.DataType) ||
		!equalFoldTrimmed(live.EnumType, draft.EnumType) ||
		live.IsNullable != draft.IsNullable ||
		!equalStringPtr(live.DefaultValue, draft.DefaultValue) ||
		live.IsPrimaryKey != contains(primaryKey, draft.Name)
}

func riskyColumnChange(live entity.ColumnInfo, draft entity.TargetColumnDraft, primaryKey []string) (bool, string) {
	switch {
	case !equalFoldTrimmed(live.DataType, draft.DataType) || !equalFoldTrimmed(live.EnumType, draft.EnumType):
		return true, "a type change"
	case live.IsNullable && !draft.IsNullable:
		return true, "a NOT NULL change"
	case live.IsPrimaryKey != contains(primaryKey, draft.Name):
		return true, "a primary-key membership change"
	default:
		return false, ""
	}
}

func mapTypeForTarget(originType, originDriver, targetDriver string) (string, string) {
	if originDriver == "" || targetDriver == "" || originDriver == targetDriver {
		return originType, ""
	}

	raw := strings.TrimSpace(originType)
	lower := strings.ToLower(raw)
	base := baseType(lower)
	suffix := typeSuffix(raw)

	switch {
	case originDriver == "mysql" && targetDriver == "postgres":
		switch {
		case lower == "tinyint(1)" || base == "boolean" || base == "bool":
			return "boolean", ""
		case base == "tinyint" || base == "smallint":
			return "smallint", ""
		case base == "mediumint" || base == "int" || base == "integer":
			return "integer", ""
		case base == "bigint":
			return "bigint", ""
		case base == "varchar":
			return "character varying" + fallbackTypeSuffix(suffix), ""
		case base == "char":
			return "character" + fallbackTypeSuffix(suffix), ""
		case strings.HasSuffix(base, "text") || base == "text":
			return "text", ""
		case base == "decimal" || base == "numeric" || base == "fixed":
			return "numeric" + fallbackTypeSuffix(suffix), ""
		case base == "float" || base == "double":
			return "double precision", ""
		case base == "date":
			return "date", ""
		case base == "datetime" || base == "timestamp":
			return "timestamp", ""
		case base == "time":
			return "time", ""
		case base == "json":
			return "jsonb", ""
		case base == "blob" || strings.HasSuffix(base, "blob") || base == "binary" || base == "varbinary":
			return "bytea", ""
		}
	case originDriver == "postgres" && targetDriver == "mysql":
		switch {
		case base == "boolean" || base == "bool":
			return "tinyint(1)", ""
		case base == "smallint" || base == "int2" || base == "smallserial":
			return "smallint", ""
		case base == "integer" || base == "int4" || base == "serial" || base == "oid":
			return "int", ""
		case base == "bigint" || base == "int8" || base == "bigserial":
			return "bigint", ""
		case base == "character varying":
			if suffix == "" {
				return "text", ""
			}
			return "varchar" + suffix, ""
		case base == "character":
			if suffix == "" {
				return "char(1)", ""
			}
			return "char" + suffix, ""
		case base == "text" || base == "citext" || base == "xml" || base == "name" || base == "inet" || base == "cidr" || base == "macaddr" || base == "macaddr8":
			return "text", ""
		case base == "uuid":
			return "varchar(36)", ""
		case base == "numeric" || base == "decimal":
			if suffix == "" {
				return "decimal(10,2)", ""
			}
			return "decimal" + suffix, ""
		case base == "money":
			return "decimal(19,4)", ""
		case base == "real" || base == "float4" || base == "double precision" || base == "float8":
			return "double", ""
		case base == "date":
			return "date", ""
		case base == "timestamp" || base == "timestamp without time zone" || base == "timestamp with time zone" || base == "timestamptz":
			return "datetime", ""
		case base == "time" || base == "time without time zone" || base == "time with time zone" || base == "timetz":
			return "time", ""
		case base == "json" || base == "jsonb" || base == "hstore":
			return "json", ""
		case base == "bytea":
			return "blob", ""
		}
	}

	return "", fmt.Sprintf("unsupported cross-driver type mapping for %q", originType)
}

func cloneDefaultValue(value *string, originDriver, targetDriver, targetType string) *string {
	if value == nil {
		return nil
	}
	if originDriver == "" || targetDriver == "" || originDriver == targetDriver {
		return copyStringPtr(value)
	}

	trimmed := strings.TrimSpace(*value)
	lower := strings.ToLower(trimmed)

	if rule.NormalizeType(targetType) == "bool" {
		if normalized, ok := rule.NormalizeBooleanDefaultLiteral(trimmed); ok {
			return &normalized
		}
	}

	switch {
	case isQuotedLiteral(trimmed):
		return copyStringPtr(value)
	case literalNumberRE.MatchString(trimmed):
		return copyStringPtr(value)
	case lower == "current_timestamp" || lower == "current_timestamp()" || lower == "now()":
		result := "CURRENT_TIMESTAMP"
		return &result
	default:
		return nil
	}
}

func generatePrimaryKeyName(driver, table string) string {
	if driver == "mysql" {
		return "PRIMARY"
	}
	return clampIdentifier(fmt.Sprintf("%s_pkey", sanitizeIdentifier(table)))
}

func generateUniqueConstraintName(driver, table string, columns []string, idx int) string {
	base := fmt.Sprintf("%s_%s_key", sanitizeIdentifier(table), sanitizeIdentifier(strings.Join(columns, "_")))
	if idx > 0 {
		base = fmt.Sprintf("%s_%d", base, idx+1)
	}
	return clampIdentifier(base)
}

func generateForeignKeyName(driver, table, column, refTable string, idx int) string {
	base := fmt.Sprintf("%s_%s_%s_fkey", sanitizeIdentifier(table), sanitizeIdentifier(column), sanitizeIdentifier(refTable))
	if idx > 0 {
		base = fmt.Sprintf("%s_%d", base, idx+1)
	}
	return clampIdentifier(base)
}

func generateEnumTypeName(table, column string) string {
	return clampIdentifier(fmt.Sprintf("%s_%s_enum", sanitizeIdentifier(table), sanitizeIdentifier(column)))
}

var (
	typeSuffixRE    = regexp.MustCompile(`\s*(\([^)]*\))`)
	literalNumberRE = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
)

func baseType(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	lower = strings.TrimSuffix(lower, " unsigned")
	if idx := strings.Index(lower, "("); idx >= 0 {
		return strings.TrimSpace(lower[:idx])
	}
	return lower
}

func typeSuffix(raw string) string {
	matches := typeSuffixRE.FindStringSubmatch(raw)
	if len(matches) < 2 {
		return ""
	}
	return matches[1]
}

func fallbackTypeSuffix(suffix string) string {
	if suffix == "" {
		return ""
	}
	return suffix
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func buildColumnRenameMap(table entity.TargetTableDraft) map[string]string {
	renames := make(map[string]string)
	for _, col := range table.Columns {
		if col.LiveName != "" {
			renames[col.LiveName] = col.Name
		}
	}
	return renames
}

func normalizeNames(names []string, renames map[string]string) []string {
	normalized := make([]string, len(names))
	for i, name := range names {
		normalized[i] = remapName(name, renames)
	}
	return normalized
}

func remapName(name string, renames map[string]string) string {
	if renamed, ok := renames[name]; ok {
		return renamed
	}
	return name
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func equalFoldTrimmed(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func equalStringPtr(a, b *string) bool {
	switch {
	case a == nil && b == nil:
		return true
	case a == nil || b == nil:
		return false
	default:
		return strings.TrimSpace(*a) == strings.TrimSpace(*b)
	}
}

func copyStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}

func sanitizeIdentifier(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for i := 0; i < len(lower); i++ {
		ch := lower[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteByte(ch)
			continue
		}
		b.WriteByte('_')
	}
	return strings.Trim(b.String(), "_")
}

func clampIdentifier(value string) string {
	if len(value) <= 60 {
		return value
	}
	return value[:60]
}

func targetIdentifierLimit(driver string) int {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "postgres":
		return 63
	case "mysql":
		return 64
	default:
		return 0
	}
}

func clampTargetIdentifier(value, driver string) string {
	return clampIdentifierToLimit(value, targetIdentifierLimit(driver))
}

func clampIdentifierToLimit(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func clampIdentifierWithSuffix(value, suffix string, limit int) string {
	if limit <= 0 {
		return value + suffix
	}
	if len(suffix) >= limit {
		return suffix[:limit]
	}
	if len(value)+len(suffix) <= limit {
		return value + suffix
	}
	return value[:limit-len(suffix)] + suffix
}

func nextAvailableTargetIdentifier(existing map[string]bool, baseName, targetDriver string) string {
	limit := targetIdentifierLimit(targetDriver)
	candidate := clampIdentifierToLimit(baseName, limit)
	if !existing[candidate] {
		return candidate
	}
	for suffix := 1; ; suffix++ {
		candidate = clampIdentifierWithSuffix(baseName, fmt.Sprintf("_%d", suffix), limit)
		if !existing[candidate] {
			return candidate
		}
	}
}

func cloneEnumInfos(enums []entity.EnumInfo) []entity.EnumInfo {
	cloned := make([]entity.EnumInfo, 0, len(enums))
	for _, enumInfo := range enums {
		cloned = append(cloned, entity.EnumInfo{
			Name:   enumInfo.Name,
			Labels: append([]string(nil), enumInfo.Labels...),
		})
	}
	return cloned
}

func targetFKDraftFromInfo(fk entity.FKInfo, liveName string) entity.TargetFKDraft {
	localColumns := fk.LocalColumns()
	remoteColumns := fk.RemoteColumns()
	return entity.TargetFKDraft{
		Name:              fk.ConstraintName,
		LiveName:          liveName,
		Columns:           append([]string(nil), localColumns...),
		ColumnName:        firstOrEmpty(localColumns),
		ReferencedTable:   fk.ReferencedTable,
		ReferencedColumns: append([]string(nil), remoteColumns...),
		ReferencedColumn:  firstOrEmpty(remoteColumns),
	}
}

func schemaForeignKeysForTable(
	table entity.TargetTableDraft,
	draftByName map[string]entity.TargetTableDraft,
) ([]entity.TargetFKDraft, map[string]bool) {
	foreignKeys := make([]entity.TargetFKDraft, 0, len(table.ForeignKeys)+len(table.PseudoForeignKeys))
	foreignKeys = append(foreignKeys, table.ForeignKeys...)
	pseudoDerived := make(map[string]bool)

	for _, pseudo := range table.PseudoForeignKeys {
		if !pseudo.CreateRealConstraint {
			continue
		}
		referencedTable, ok := draftByName[pseudo.ReferencedTable]
		if !ok || len(referencedTable.PrimaryKey) == 0 {
			continue
		}
		foreignKeys = append(foreignKeys, entity.TargetFKDraft{
			Name:              pseudo.Name,
			Columns:           append([]string(nil), pseudo.Columns...),
			ColumnName:        firstOrEmpty(pseudo.Columns),
			ReferencedTable:   pseudo.ReferencedTable,
			ReferencedColumns: append([]string(nil), referencedTable.PrimaryKey...),
			ReferencedColumn:  firstOrEmpty(referencedTable.PrimaryKey),
		})
		pseudoDerived[pseudo.Name] = true
	}

	return foreignKeys, pseudoDerived
}

func fkInfoFromDraft(fk entity.TargetFKDraft) entity.FKInfo {
	localColumns := fk.LocalColumns()
	remoteColumns := fk.RemoteColumns()
	return entity.FKInfo{
		ConstraintName:    fk.Name,
		Columns:           append([]string(nil), localColumns...),
		ColumnName:        firstOrEmpty(localColumns),
		ReferencedTable:   fk.ReferencedTable,
		ReferencedColumns: append([]string(nil), remoteColumns...),
		ReferencedColumn:  firstOrEmpty(remoteColumns),
	}
}

func remapNames(names []string, renameMap map[string]string) []string {
	if len(names) == 0 {
		return nil
	}
	remapped := make([]string, len(names))
	for i, name := range names {
		remapped[i] = remapName(name, renameMap)
	}
	return remapped
}

func equalOrderedStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func cloneTargetSchemaDraft(draft entity.TargetSchemaDraft) entity.TargetSchemaDraft {
	cloned := entity.TargetSchemaDraft{
		Enums: cloneEnumInfos(draft.Enums),
	}
	for _, table := range draft.Tables {
		nextTable := entity.TargetTableDraft{
			Name:               table.Name,
			LiveName:           table.LiveName,
			OriginName:         table.OriginName,
			PrimaryKeyName:     table.PrimaryKeyName,
			LivePrimaryKeyName: table.LivePrimaryKeyName,
			PrimaryKey:         append([]string(nil), table.PrimaryKey...),
			RowCount:           table.RowCount,
		}
		for _, col := range table.Columns {
			nextTable.Columns = append(nextTable.Columns, entity.TargetColumnDraft{
				Name:               col.Name,
				LiveName:           col.LiveName,
				OriginName:         col.OriginName,
				DataType:           col.DataType,
				EnumType:           col.EnumType,
				IsNullable:         col.IsNullable,
				IsPrimaryKey:       col.IsPrimaryKey,
				AutoIncrement:      col.AutoIncrement,
				GenerationStrategy: col.GenerationStrategy,
				DefaultValue:       copyStringPtr(col.DefaultValue),
				OrdinalPos:         col.OrdinalPos,
				TypeIssue:          col.TypeIssue,
			})
		}
		for _, uc := range table.UniqueConstraints {
			nextTable.UniqueConstraints = append(nextTable.UniqueConstraints, entity.TargetUniqueConstraintDraft{
				Name:     uc.Name,
				LiveName: uc.LiveName,
				Columns:  append([]string(nil), uc.Columns...),
			})
		}
		for _, fk := range table.ForeignKeys {
			nextTable.ForeignKeys = append(nextTable.ForeignKeys, entity.TargetFKDraft{
				Name:              fk.Name,
				LiveName:          fk.LiveName,
				Columns:           append([]string(nil), fk.LocalColumns()...),
				ColumnName:        firstOrEmpty(fk.LocalColumns()),
				ReferencedTable:   fk.ReferencedTable,
				ReferencedColumns: append([]string(nil), fk.RemoteColumns()...),
				ReferencedColumn:  firstOrEmpty(fk.RemoteColumns()),
			})
		}
		for _, pseudo := range table.PseudoForeignKeys {
			nextTable.PseudoForeignKeys = append(nextTable.PseudoForeignKeys, entity.TargetPseudoFKDraft{
				Name:                 pseudo.Name,
				Columns:              append([]string(nil), pseudo.Columns...),
				ReferencedTable:      pseudo.ReferencedTable,
				OnMissingAction:      pseudo.OnMissingAction,
				CreateRealConstraint: pseudo.CreateRealConstraint,
			})
		}
		cloned.Tables = append(cloned.Tables, nextTable)
	}
	return cloned
}

func remapDraftForeignKeyReferences(draft *entity.TargetSchemaDraft) {
	if draft == nil {
		return
	}

	tableNames := make(map[string]bool, len(draft.Tables))
	tableNamesByOrigin := make(map[string]string, len(draft.Tables))
	for _, table := range draft.Tables {
		tableNames[table.Name] = true
		if table.OriginName != "" {
			tableNamesByOrigin[table.OriginName] = table.Name
		}
	}

	for tableIndex := range draft.Tables {
		for fkIndex := range draft.Tables[tableIndex].ForeignKeys {
			referencedTable := draft.Tables[tableIndex].ForeignKeys[fkIndex].ReferencedTable
			if tableNames[referencedTable] {
				continue
			}
			if remapped, ok := tableNamesByOrigin[referencedTable]; ok {
				draft.Tables[tableIndex].ForeignKeys[fkIndex].ReferencedTable = remapped
			}
		}
		for pseudoIndex := range draft.Tables[tableIndex].PseudoForeignKeys {
			referencedTable := draft.Tables[tableIndex].PseudoForeignKeys[pseudoIndex].ReferencedTable
			if tableNames[referencedTable] {
				continue
			}
			if remapped, ok := tableNamesByOrigin[referencedTable]; ok {
				draft.Tables[tableIndex].PseudoForeignKeys[pseudoIndex].ReferencedTable = remapped
			}
		}
	}
}

func mergeEnumInfos(existing []entity.EnumInfo, incoming []entity.EnumInfo) []entity.EnumInfo {
	merged := cloneEnumInfos(existing)
	for _, enumInfo := range incoming {
		index := indexOfEnum(merged, enumInfo.Name)
		if index == -1 {
			merged = append(merged, entity.EnumInfo{
				Name:   enumInfo.Name,
				Labels: append([]string(nil), enumInfo.Labels...),
			})
			continue
		}
		if len(merged[index].Labels) == 0 {
			merged[index].Labels = append([]string(nil), enumInfo.Labels...)
		}
	}
	return merged
}

func indexOfEnum(enums []entity.EnumInfo, name string) int {
	for index, enumInfo := range enums {
		if enumInfo.Name == name {
			return index
		}
	}
	return -1
}

func enumExists(enums []entity.EnumInfo, name string) bool {
	return indexOfEnum(enums, name) >= 0
}

func findEnumByName(enums []entity.EnumInfo, name string) (entity.EnumInfo, bool) {
	for _, enumInfo := range enums {
		if enumInfo.Name == name {
			return enumInfo, true
		}
	}
	return entity.EnumInfo{}, false
}

func isEnumColumn(column entity.ColumnInfo) bool {
	return baseType(column.DataType) == "enum" || strings.TrimSpace(column.EnumType) != ""
}

func isEnumDraftColumn(column entity.TargetColumnDraft) bool {
	return baseType(column.DataType) == "enum" || strings.TrimSpace(column.EnumType) != ""
}

func findEnumDefinition(schema *entity.SchemaInfo, column entity.ColumnInfo) (entity.EnumInfo, bool) {
	if schema != nil && column.EnumType != "" {
		if enumInfo, ok := findEnumByName(schema.Enums, column.EnumType); ok {
			return enumInfo, true
		}
	}
	if labels, ok := parseInlineEnumLabels(column.DataType); ok {
		return entity.EnumInfo{
			Name:   column.EnumType,
			Labels: labels,
		}, true
	}
	return entity.EnumInfo{}, false
}

func parseInlineEnumLabels(dataType string) ([]string, bool) {
	lower := strings.ToLower(strings.TrimSpace(dataType))
	if !strings.HasPrefix(lower, "enum(") {
		return nil, false
	}
	raw := strings.TrimSpace(dataType)
	openIndex := strings.Index(raw, "(")
	closeIndex := strings.LastIndex(raw, ")")
	if openIndex == -1 || closeIndex <= openIndex {
		return nil, false
	}
	body := raw[openIndex+1 : closeIndex]
	if body == "" {
		return []string{}, true
	}

	var labels []string
	var current strings.Builder
	inString := false
	escaped := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case escaped:
			current.WriteByte(ch)
			escaped = false
		case ch == '\\':
			escaped = true
		case ch == '\'':
			if inString {
				labels = append(labels, current.String())
				current.Reset()
			}
			inString = !inString
		case inString:
			current.WriteByte(ch)
		}
	}

	return labels, true
}

func resolveTargetEnum(
	originEnum entity.EnumInfo,
	existingEnums []entity.EnumInfo,
	originDriver, targetDriver, tableName, columnName string,
) (string, *entity.EnumInfo) {
	preferredName := originEnum.Name
	if preferredName == "" || originDriver != "postgres" || targetDriver != "postgres" {
		preferredName = generateEnumTypeName(tableName, columnName)
	}

	if preferredName == "" {
		preferredName = generateEnumTypeName(tableName, columnName)
	}

	if existing, ok := findEnumByName(existingEnums, preferredName); ok {
		if equalStrings(existing.Labels, originEnum.Labels) {
			return preferredName, nil
		}
	}

	name := preferredName
	if existing, ok := findEnumByName(existingEnums, name); ok && !equalStrings(existing.Labels, originEnum.Labels) {
		suffix := 2
		for {
			candidate := clampIdentifier(fmt.Sprintf("%s_%d", preferredName, suffix))
			if existing, exists := findEnumByName(existingEnums, candidate); !exists {
				name = candidate
				break
			} else if equalStrings(existing.Labels, originEnum.Labels) {
				return candidate, nil
			}
			suffix++
		}
	}

	return name, &entity.EnumInfo{
		Name:   name,
		Labels: append([]string(nil), originEnum.Labels...),
	}
}

func nextAvailableTableName(draft entity.TargetSchemaDraft, baseName, targetDriver string) string {
	existing := make(map[string]bool)
	for _, table := range draft.Tables {
		existing[table.Name] = true
	}
	return nextAvailableTargetIdentifier(existing, baseName, targetDriver)
}

func FindTable(schema *entity.SchemaInfo, tableName string) (entity.TableInfo, bool) {
	if schema == nil {
		return entity.TableInfo{}, false
	}
	for _, table := range schema.Tables {
		if table.Name == tableName {
			return table, true
		}
	}
	return entity.TableInfo{}, false
}

func isQuotedLiteral(value string) bool {
	if len(value) < 2 {
		return false
	}
	return (value[0] == '\'' && value[len(value)-1] == '\'') ||
		(value[0] == '"' && value[len(value)-1] == '"')
}
