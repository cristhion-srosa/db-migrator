import { entity } from '../../../wailsjs/go/models'

export interface PlanFile {
  version: 1
  origin: Partial<entity.ConnectionConfig>
  target: Partial<entity.ConnectionConfig>
  draftTargetSchema: entity.TargetSchemaDraft | null
  tableMappings: entity.TableMapping[]
  triggerMigrations: entity.TriggerMigration[]
  config: entity.MigrationConfig
}

export function buildPlanFile(input: Omit<PlanFile, 'version'>): PlanFile {
  return {
    version: 1,
    origin: withoutPassword(input.origin),
    target: withoutPassword(input.target),
    draftTargetSchema: input.draftTargetSchema,
    tableMappings: input.tableMappings || [],
    triggerMigrations: input.triggerMigrations || [],
    config: input.config,
  }
}

export function parsePlanFile(contents: string): PlanFile {
  const raw = JSON.parse(contents)
  return {
    version: 1,
    origin: raw.origin || {},
    target: raw.target || {},
    draftTargetSchema: raw.draftTargetSchema ? new entity.TargetSchemaDraft(raw.draftTargetSchema) : null,
    tableMappings: Array.isArray(raw.tableMappings)
      ? raw.tableMappings.map((item: unknown) => new entity.TableMapping(item))
      : [],
    triggerMigrations: Array.isArray(raw.triggerMigrations)
      ? raw.triggerMigrations.map((item: unknown) => new entity.TriggerMigration(item))
      : [],
    config: new entity.MigrationConfig({
      wrapInTransaction: raw.config?.wrapInTransaction ?? true,
      preserveOriginIDs: raw.config?.preserveOriginIDs ?? false,
      fetchBatchSize: raw.config?.fetchBatchSize || 10000,
      insertBatchSize: raw.config?.insertBatchSize || 500,
    }),
  }
}

function withoutPassword(config: Partial<entity.ConnectionConfig>) {
  return {
    driver: config.driver,
    host: config.host,
    port: config.port,
    user: config.user,
    database: config.database,
  }
}
