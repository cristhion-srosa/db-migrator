export namespace entity {
	
	export class TupleResolutionRule {
	    issueId: string;
	    originColumns?: string[];
	    targetColumns?: string[];
	    resolution: string;
	
	    static createFrom(source: any = {}) {
	        return new TupleResolutionRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issueId = source["issueId"];
	        this.originColumns = source["originColumns"];
	        this.targetColumns = source["targetColumns"];
	        this.resolution = source["resolution"];
	    }
	}
	export class TransformRule {
	    matchType: string;
	    originValue: string;
	    targetValue: string;
	
	    static createFrom(source: any = {}) {
	        return new TransformRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matchType = source["matchType"];
	        this.originValue = source["originValue"];
	        this.targetValue = source["targetValue"];
	    }
	}
	export class ColumnMapping {
	    originColumn: string;
	    targetColumn: string;
	    originType: string;
	    targetType: string;
	    hasMismatch: boolean;
	    transformsEnabled?: boolean;
	    transformExpression?: string;
	    transformRules?: TransformRule[];
	
	    static createFrom(source: any = {}) {
	        return new ColumnMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originColumn = source["originColumn"];
	        this.targetColumn = source["targetColumn"];
	        this.originType = source["originType"];
	        this.targetType = source["targetType"];
	        this.hasMismatch = source["hasMismatch"];
	        this.transformsEnabled = source["transformsEnabled"];
	        this.transformExpression = source["transformExpression"];
	        this.transformRules = this.convertValues(source["transformRules"], TransformRule);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TableMapping {
	    id: string;
	    originTable: string;
	    targetTable: string;
	    columnMappings: ColumnMapping[];
	    skipNullColumns?: string[];
	    skipDuplicateErrors?: boolean;
	    tupleResolutions?: TupleResolutionRule[];
	
	    static createFrom(source: any = {}) {
	        return new TableMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.originTable = source["originTable"];
	        this.targetTable = source["targetTable"];
	        this.columnMappings = this.convertValues(source["columnMappings"], ColumnMapping);
	        this.skipNullColumns = source["skipNullColumns"];
	        this.skipDuplicateErrors = source["skipDuplicateErrors"];
	        this.tupleResolutions = this.convertValues(source["tupleResolutions"], TupleResolutionRule);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class EnumInfo {
	    name: string;
	    labels: string[];
	
	    static createFrom(source: any = {}) {
	        return new EnumInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.labels = source["labels"];
	    }
	}
	export class TargetUniqueConstraintDraft {
	    name: string;
	    liveName?: string;
	    columns: string[];
	
	    static createFrom(source: any = {}) {
	        return new TargetUniqueConstraintDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.liveName = source["liveName"];
	        this.columns = source["columns"];
	    }
	}
	export class TargetPseudoFKDraft {
	    name: string;
	    columns: string[];
	    referencedTable: string;
	    onMissingAction: string;
	    createRealConstraint?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TargetPseudoFKDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.columns = source["columns"];
	        this.referencedTable = source["referencedTable"];
	        this.onMissingAction = source["onMissingAction"];
	        this.createRealConstraint = source["createRealConstraint"];
	    }
	}
	export class TargetFKDraft {
	    name: string;
	    liveName?: string;
	    columns?: string[];
	    columnName: string;
	    referencedTable: string;
	    referencedColumns?: string[];
	    referencedColumn: string;
	
	    static createFrom(source: any = {}) {
	        return new TargetFKDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.liveName = source["liveName"];
	        this.columns = source["columns"];
	        this.columnName = source["columnName"];
	        this.referencedTable = source["referencedTable"];
	        this.referencedColumns = source["referencedColumns"];
	        this.referencedColumn = source["referencedColumn"];
	    }
	}
	export class TargetColumnDraft {
	    name: string;
	    liveName?: string;
	    originName?: string;
	    dataType: string;
	    enumType?: string;
	    isNullable: boolean;
	    isPrimaryKey: boolean;
	    autoIncrement?: boolean;
	    generationStrategy?: string;
	    defaultValue?: string;
	    ordinalPosition: number;
	    typeIssue?: string;
	
	    static createFrom(source: any = {}) {
	        return new TargetColumnDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.liveName = source["liveName"];
	        this.originName = source["originName"];
	        this.dataType = source["dataType"];
	        this.enumType = source["enumType"];
	        this.isNullable = source["isNullable"];
	        this.isPrimaryKey = source["isPrimaryKey"];
	        this.autoIncrement = source["autoIncrement"];
	        this.generationStrategy = source["generationStrategy"];
	        this.defaultValue = source["defaultValue"];
	        this.ordinalPosition = source["ordinalPosition"];
	        this.typeIssue = source["typeIssue"];
	    }
	}
	export class TargetTableDraft {
	    name: string;
	    liveName?: string;
	    originName?: string;
	    columns: TargetColumnDraft[];
	    primaryKeyName?: string;
	    livePrimaryKeyName?: string;
	    primaryKey: string[];
	    foreignKeys: TargetFKDraft[];
	    pseudoForeignKeys?: TargetPseudoFKDraft[];
	    uniqueConstraints: TargetUniqueConstraintDraft[];
	    rowCount?: number;
	
	    static createFrom(source: any = {}) {
	        return new TargetTableDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.liveName = source["liveName"];
	        this.originName = source["originName"];
	        this.columns = this.convertValues(source["columns"], TargetColumnDraft);
	        this.primaryKeyName = source["primaryKeyName"];
	        this.livePrimaryKeyName = source["livePrimaryKeyName"];
	        this.primaryKey = source["primaryKey"];
	        this.foreignKeys = this.convertValues(source["foreignKeys"], TargetFKDraft);
	        this.pseudoForeignKeys = this.convertValues(source["pseudoForeignKeys"], TargetPseudoFKDraft);
	        this.uniqueConstraints = this.convertValues(source["uniqueConstraints"], TargetUniqueConstraintDraft);
	        this.rowCount = source["rowCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TargetSchemaDraft {
	    tables: TargetTableDraft[];
	    enums: EnumInfo[];
	
	    static createFrom(source: any = {}) {
	        return new TargetSchemaDraft(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = this.convertValues(source["tables"], TargetTableDraft);
	        this.enums = this.convertValues(source["enums"], EnumInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AutoCreateSameNameTablesResult {
	    draft: TargetSchemaDraft;
	    createdMappings: TableMapping[];
	    createdTables: string[];
	    skippedTables: string[];
	
	    static createFrom(source: any = {}) {
	        return new AutoCreateSameNameTablesResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.draft = this.convertValues(source["draft"], TargetSchemaDraft);
	        this.createdMappings = this.convertValues(source["createdMappings"], TableMapping);
	        this.createdTables = source["createdTables"];
	        this.skippedTables = source["skippedTables"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class CloneOriginTableDraftResult {
	    draft: TargetSchemaDraft;
	    table: TargetTableDraft;
	
	    static createFrom(source: any = {}) {
	        return new CloneOriginTableDraftResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.draft = this.convertValues(source["draft"], TargetSchemaDraft);
	        this.table = this.convertValues(source["table"], TargetTableDraft);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ColumnGenerationStrategy {
	    table: string;
	    column: string;
	    strategy: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnGenerationStrategy(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.table = source["table"];
	        this.column = source["column"];
	        this.strategy = source["strategy"];
	    }
	}
	export class ColumnInfo {
	    name: string;
	    dataType: string;
	    enumType?: string;
	    isNullable: boolean;
	    isPrimaryKey: boolean;
	    isAutoIncrement?: boolean;
	    defaultValue?: string;
	    ordinalPosition: number;
	
	    static createFrom(source: any = {}) {
	        return new ColumnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.enumType = source["enumType"];
	        this.isNullable = source["isNullable"];
	        this.isPrimaryKey = source["isPrimaryKey"];
	        this.isAutoIncrement = source["isAutoIncrement"];
	        this.defaultValue = source["defaultValue"];
	        this.ordinalPosition = source["ordinalPosition"];
	    }
	}
	
	export class ColumnTypeOption {
	    value: string;
	    label: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ColumnTypeOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.label = source["label"];
	        this.detail = source["detail"];
	    }
	}
	export class PseudoFKOriginLookup {
	    originTable: string;
	    localOriginColumns: string[];
	
	    static createFrom(source: any = {}) {
	        return new PseudoFKOriginLookup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originTable = source["originTable"];
	        this.localOriginColumns = source["localOriginColumns"];
	    }
	}
	export class CompiledPseudoFKPlan {
	    issueId: string;
	    name: string;
	    targetTable: string;
	    localTargetColumns: string[];
	    localOriginColumns: string[];
	    referencedTargetTable: string;
	    referencedTargetPk: string[];
	    referencedOriginTables?: string[];
	    referencedOriginLookups?: PseudoFKOriginLookup[];
	    onMissingAction: string;
	    createRealConstraint?: boolean;
	    partialNullResolution?: string;
	
	    static createFrom(source: any = {}) {
	        return new CompiledPseudoFKPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issueId = source["issueId"];
	        this.name = source["name"];
	        this.targetTable = source["targetTable"];
	        this.localTargetColumns = source["localTargetColumns"];
	        this.localOriginColumns = source["localOriginColumns"];
	        this.referencedTargetTable = source["referencedTargetTable"];
	        this.referencedTargetPk = source["referencedTargetPk"];
	        this.referencedOriginTables = source["referencedOriginTables"];
	        this.referencedOriginLookups = this.convertValues(source["referencedOriginLookups"], PseudoFKOriginLookup);
	        this.onMissingAction = source["onMissingAction"];
	        this.createRealConstraint = source["createRealConstraint"];
	        this.partialNullResolution = source["partialNullResolution"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ConnectionConfig {
	    host: string;
	    port: number;
	    user: string;
	    password: string;
	    database: string;
	    driver: string;
	
	    static createFrom(source: any = {}) {
	        return new ConnectionConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.database = source["database"];
	        this.driver = source["driver"];
	    }
	}
	
	export class FKInfo {
	    constraintName: string;
	    columns?: string[];
	    columnName: string;
	    referencedTable: string;
	    referencedColumns?: string[];
	    referencedColumn: string;
	
	    static createFrom(source: any = {}) {
	        return new FKInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.constraintName = source["constraintName"];
	        this.columns = source["columns"];
	        this.columnName = source["columnName"];
	        this.referencedTable = source["referencedTable"];
	        this.referencedColumns = source["referencedColumns"];
	        this.referencedColumn = source["referencedColumn"];
	    }
	}
	export class MigrationConfig {
	    wrapInTransaction: boolean;
	    fetchBatchSize: number;
	    insertBatchSize: number;
	    preserveOriginIDs: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MigrationConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.wrapInTransaction = source["wrapInTransaction"];
	        this.fetchBatchSize = source["fetchBatchSize"];
	        this.insertBatchSize = source["insertBatchSize"];
	        this.preserveOriginIDs = source["preserveOriginIDs"];
	    }
	}
	export class TriggerMigration {
	    id: string;
	    name: string;
	    originTable: string;
	    targetTable?: string;
	    timing: string;
	    events: string[];
	    level: string;
	    enabledMode?: string;
	    sourceSQL: string;
	    sql: string;
	    keep: boolean;
	    functionSchema?: string;
	    functionName?: string;
	    definer?: string;
	    actionOrder?: number;
	
	    static createFrom(source: any = {}) {
	        return new TriggerMigration(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.originTable = source["originTable"];
	        this.targetTable = source["targetTable"];
	        this.timing = source["timing"];
	        this.events = source["events"];
	        this.level = source["level"];
	        this.enabledMode = source["enabledMode"];
	        this.sourceSQL = source["sourceSQL"];
	        this.sql = source["sql"];
	        this.keep = source["keep"];
	        this.functionSchema = source["functionSchema"];
	        this.functionName = source["functionName"];
	        this.definer = source["definer"];
	        this.actionOrder = source["actionOrder"];
	    }
	}
	export class MigrationStep {
	    order: number;
	    tableMapping: TableMapping;
	    originRowCount: number;
	    isLargest: boolean;
	    pseudoForeignKeys?: CompiledPseudoFKPlan[];
	
	    static createFrom(source: any = {}) {
	        return new MigrationStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.order = source["order"];
	        this.tableMapping = this.convertValues(source["tableMapping"], TableMapping);
	        this.originRowCount = source["originRowCount"];
	        this.isLargest = source["isLargest"];
	        this.pseudoForeignKeys = this.convertValues(source["pseudoForeignKeys"], CompiledPseudoFKPlan);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MigrationPlan {
	    steps: MigrationStep[];
	    triggers?: TriggerMigration[];
	
	    static createFrom(source: any = {}) {
	        return new MigrationPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], MigrationStep);
	        this.triggers = this.convertValues(source["triggers"], TriggerMigration);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class SchemaWarning {
	    code: string;
	    level: string;
	    table?: string;
	    column?: string;
	    message: string;
	    blocking: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SchemaWarning(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.level = source["level"];
	        this.table = source["table"];
	        this.column = source["column"];
	        this.message = source["message"];
	        this.blocking = source["blocking"];
	    }
	}
	export class SchemaOperation {
	    type: string;
	    table: string;
	    liveTable?: string;
	    column?: string;
	    liveColumn?: string;
	    enumName?: string;
	    constraintName?: string;
	    liveConstraintName?: string;
	    details?: string;
	    columns?: string[];
	    forwardSQL?: string[];
	    rollbackSQL?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SchemaOperation(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.table = source["table"];
	        this.liveTable = source["liveTable"];
	        this.column = source["column"];
	        this.liveColumn = source["liveColumn"];
	        this.enumName = source["enumName"];
	        this.constraintName = source["constraintName"];
	        this.liveConstraintName = source["liveConstraintName"];
	        this.details = source["details"];
	        this.columns = source["columns"];
	        this.forwardSQL = source["forwardSQL"];
	        this.rollbackSQL = source["rollbackSQL"];
	    }
	}
	export class SchemaChangePlan {
	    operations: SchemaOperation[];
	    warnings: SchemaWarning[];
	    columnGeneration: ColumnGenerationStrategy[];
	    forwardSQL: string[];
	    rollbackSQL: string[];
	    blocked: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SchemaChangePlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.operations = this.convertValues(source["operations"], SchemaOperation);
	        this.warnings = this.convertValues(source["warnings"], SchemaWarning);
	        this.columnGeneration = this.convertValues(source["columnGeneration"], ColumnGenerationStrategy);
	        this.forwardSQL = source["forwardSQL"];
	        this.rollbackSQL = source["rollbackSQL"];
	        this.blocked = source["blocked"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TriggerInfo {
	    name: string;
	    table: string;
	    timing: string;
	    events: string[];
	    level: string;
	    enabledMode?: string;
	    definitionSQL: string;
	    functionDefinitionSQL?: string;
	    functionSchema?: string;
	    functionName?: string;
	    definer?: string;
	    actionOrder?: number;
	
	    static createFrom(source: any = {}) {
	        return new TriggerInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.table = source["table"];
	        this.timing = source["timing"];
	        this.events = source["events"];
	        this.level = source["level"];
	        this.enabledMode = source["enabledMode"];
	        this.definitionSQL = source["definitionSQL"];
	        this.functionDefinitionSQL = source["functionDefinitionSQL"];
	        this.functionSchema = source["functionSchema"];
	        this.functionName = source["functionName"];
	        this.definer = source["definer"];
	        this.actionOrder = source["actionOrder"];
	    }
	}
	export class UniqueConstraint {
	    constraintName: string;
	    columns: string[];
	
	    static createFrom(source: any = {}) {
	        return new UniqueConstraint(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.constraintName = source["constraintName"];
	        this.columns = source["columns"];
	    }
	}
	export class TableInfo {
	    name: string;
	    columns: ColumnInfo[];
	    primaryKeyName?: string;
	    primaryKey: string[];
	    foreignKeys: FKInfo[];
	    uniqueConstraints: UniqueConstraint[];
	    rowCount: number;
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.columns = this.convertValues(source["columns"], ColumnInfo);
	        this.primaryKeyName = source["primaryKeyName"];
	        this.primaryKey = source["primaryKey"];
	        this.foreignKeys = this.convertValues(source["foreignKeys"], FKInfo);
	        this.uniqueConstraints = this.convertValues(source["uniqueConstraints"], UniqueConstraint);
	        this.rowCount = source["rowCount"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class SchemaInfo {
	    tables: TableInfo[];
	    enums: EnumInfo[];
	    triggers: TriggerInfo[];
	
	    static createFrom(source: any = {}) {
	        return new SchemaInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = this.convertValues(source["tables"], TableInfo);
	        this.enums = this.convertValues(source["enums"], EnumInfo);
	        this.triggers = this.convertValues(source["triggers"], TriggerInfo);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	
	
	
	
	
	
	
	
	
	
	
	export class TriggerReviewIssue {
	    code: string;
	    severity: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new TriggerReviewIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.severity = source["severity"];
	        this.message = source["message"];
	    }
	}
	export class TriggerReview {
	    triggerId: string;
	    name: string;
	    originTable: string;
	    targetTable?: string;
	    keep: boolean;
	    compatible: boolean;
	    blocking: boolean;
	    proofStatus: string;
	    proofMessage?: string;
	    issues?: TriggerReviewIssue[];
	
	    static createFrom(source: any = {}) {
	        return new TriggerReview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.triggerId = source["triggerId"];
	        this.name = source["name"];
	        this.originTable = source["originTable"];
	        this.targetTable = source["targetTable"];
	        this.keep = source["keep"];
	        this.compatible = source["compatible"];
	        this.blocking = source["blocking"];
	        this.proofStatus = source["proofStatus"];
	        this.proofMessage = source["proofMessage"];
	        this.issues = this.convertValues(source["issues"], TriggerReviewIssue);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class TriggerReviewResult {
	    reviews: TriggerReview[];
	
	    static createFrom(source: any = {}) {
	        return new TriggerReviewResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reviews = this.convertValues(source["reviews"], TriggerReview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class ValidationIssue {
	    issueId: string;
	    originTable: string;
	    targetTable: string;
	    originColumn?: string;
	    targetColumn?: string;
	    originColumns?: string[];
	    targetColumns?: string[];
	    issueType: string;
	    message?: string;
	    affectedRows: number;
	    allowedResolutions?: string[];
	    blocking?: boolean;
	    resolution: string;
	    defaultValue: string;
	    sampleValues?: string[];
	    suggestedTransformExpression?: string;
	    suggestedTransformRules?: TransformRule[];
	
	    static createFrom(source: any = {}) {
	        return new ValidationIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issueId = source["issueId"];
	        this.originTable = source["originTable"];
	        this.targetTable = source["targetTable"];
	        this.originColumn = source["originColumn"];
	        this.targetColumn = source["targetColumn"];
	        this.originColumns = source["originColumns"];
	        this.targetColumns = source["targetColumns"];
	        this.issueType = source["issueType"];
	        this.message = source["message"];
	        this.affectedRows = source["affectedRows"];
	        this.allowedResolutions = source["allowedResolutions"];
	        this.blocking = source["blocking"];
	        this.resolution = source["resolution"];
	        this.defaultValue = source["defaultValue"];
	        this.sampleValues = source["sampleValues"];
	        this.suggestedTransformExpression = source["suggestedTransformExpression"];
	        this.suggestedTransformRules = this.convertValues(source["suggestedTransformRules"], TransformRule);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ValidationOptions {
	    disabledSteps?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ValidationOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.disabledSteps = source["disabledSteps"];
	    }
	}
	export class ValidationResult {
	    issues: ValidationIssue[];
	
	    static createFrom(source: any = {}) {
	        return new ValidationResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issues = this.convertValues(source["issues"], ValidationIssue);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

