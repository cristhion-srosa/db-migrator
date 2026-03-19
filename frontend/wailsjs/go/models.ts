export namespace entity {
	
	export class ColumnInfo {
	    name: string;
	    dataType: string;
	    isNullable: boolean;
	    isPrimaryKey: boolean;
	    defaultValue?: string;
	    ordinalPosition: number;
	
	    static createFrom(source: any = {}) {
	        return new ColumnInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.dataType = source["dataType"];
	        this.isNullable = source["isNullable"];
	        this.isPrimaryKey = source["isPrimaryKey"];
	        this.defaultValue = source["defaultValue"];
	        this.ordinalPosition = source["ordinalPosition"];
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
	    columnName: string;
	    referencedTable: string;
	    referencedColumn: string;
	
	    static createFrom(source: any = {}) {
	        return new FKInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.constraintName = source["constraintName"];
	        this.columnName = source["columnName"];
	        this.referencedTable = source["referencedTable"];
	        this.referencedColumn = source["referencedColumn"];
	    }
	}
	export class MigrationConfig {
	    wrapInTransaction: boolean;
	    fetchBatchSize: number;
	    insertBatchSize: number;
	
	    static createFrom(source: any = {}) {
	        return new MigrationConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.wrapInTransaction = source["wrapInTransaction"];
	        this.fetchBatchSize = source["fetchBatchSize"];
	        this.insertBatchSize = source["insertBatchSize"];
	    }
	}
	export class TableMapping {
	    id: string;
	    originTable: string;
	    targetTable: string;
	    columnMappings: ColumnMapping[];
	    skipNullColumns?: string[];
	    skipDuplicateErrors?: boolean;
	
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
	export class MigrationStep {
	    order: number;
	    tableMapping: TableMapping;
	    originRowCount: number;
	    isLargest: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MigrationStep(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.order = source["order"];
	        this.tableMapping = this.convertValues(source["tableMapping"], TableMapping);
	        this.originRowCount = source["originRowCount"];
	        this.isLargest = source["isLargest"];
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
	
	    static createFrom(source: any = {}) {
	        return new MigrationPlan(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], MigrationStep);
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
	
	    static createFrom(source: any = {}) {
	        return new SchemaInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tables = this.convertValues(source["tables"], TableInfo);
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
	    originTable: string;
	    targetTable: string;
	    originColumn: string;
	    targetColumn: string;
	    issueType: string;
	    affectedRows: number;
	    resolution: string;
	    defaultValue: string;
	
	    static createFrom(source: any = {}) {
	        return new ValidationIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.originTable = source["originTable"];
	        this.targetTable = source["targetTable"];
	        this.originColumn = source["originColumn"];
	        this.targetColumn = source["targetColumn"];
	        this.issueType = source["issueType"];
	        this.affectedRows = source["affectedRows"];
	        this.resolution = source["resolution"];
	        this.defaultValue = source["defaultValue"];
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

