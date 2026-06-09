import { entity } from '../../wailsjs/go/models'
import {
  normalizeConnectionConfig,
  toSerializableConnection,
  type ConnectionConfig,
} from '../composables/useConnection'
import { defaultMigrationConfig, type MigrationConfig } from '../composables/useConfig'

export interface SerializedConnectionConfig {
  driver: string
  host: string
  port: number
  user: string
  database: string
}

export interface MigrationPlanFile {
  version: string
  origin: SerializedConnectionConfig
  target: SerializedConnectionConfig
  draftTargetSchema?: entity.TargetSchemaDraft
  tableMappings?: entity.TableMapping[]
  triggerMigrations?: entity.TriggerMigration[]
  config: MigrationConfig
  lastStep: number
}

export interface ParsedMigrationPlanFile {
  version: string
  origin: ConnectionConfig
  target: ConnectionConfig
  draftTargetSchema: entity.TargetSchemaDraft | null
  tableMappings: entity.TableMapping[]
  triggerMigrations: entity.TriggerMigration[]
  config: MigrationConfig
  lastStep: number
}

const CURRENT_PLAN_VERSION = '1.0'
const CURRENT_PLAN_MAJOR = 1

export function buildPlanFile(options: {
  origin: ConnectionConfig
  target: ConnectionConfig
  draftTargetSchema: entity.TargetSchemaDraft | null
  tableMappings: entity.TableMapping[]
  triggerMigrations: entity.TriggerMigration[]
  config: MigrationConfig
  lastStep: number
}): MigrationPlanFile {
  const payload: MigrationPlanFile = {
    version: CURRENT_PLAN_VERSION,
    origin: toSerializableConnection(options.origin),
    target: toSerializableConnection(options.target),
    config: new entity.MigrationConfig(options.config),
    lastStep: clampStep(options.lastStep),
  }

  if (options.draftTargetSchema) {
    payload.draftTargetSchema = new entity.TargetSchemaDraft(options.draftTargetSchema)
  }
  if (options.tableMappings.length > 0) {
    payload.tableMappings = normalizeTableMappings(options.tableMappings)
  }
  if (options.triggerMigrations.length > 0) {
    payload.triggerMigrations = normalizeTriggerMigrations(options.triggerMigrations)
  }

  return payload
}

export function parsePlanFile(contents: string): ParsedMigrationPlanFile {
  let parsed: unknown
  try {
    parsed = JSON.parse(contents)
  } catch {
    throw new Error('Plan file is not valid JSON.')
  }

  if (!parsed || typeof parsed !== 'object') {
    throw new Error('Plan file must contain an object payload.')
  }

  const raw = parsed as Record<string, unknown>
  const version = String(raw.version || '').trim()
  if (!version) {
    throw new Error('Plan file is missing a version.')
  }

  const major = parseVersionMajor(version)
  if (major === null) {
    throw new Error(`Unsupported plan version format: ${version}.`)
  }
  if (major > CURRENT_PLAN_MAJOR) {
    throw new Error(`Plan version ${version} is newer than this app supports.`)
  }

  return {
    version,
    origin: normalizeConnectionConfig(raw.origin as Partial<ConnectionConfig>),
    target: normalizeConnectionConfig(raw.target as Partial<ConnectionConfig>),
    draftTargetSchema: parseDraft(raw.draftTargetSchema),
    tableMappings: parseTableMappings(raw.tableMappings),
    triggerMigrations: parseTriggerMigrations(raw.triggerMigrations),
    config: parseConfig(raw.config),
    lastStep: clampStep(raw.lastStep),
  }
}

export function defaultPlanFilename(origin: ConnectionConfig, target: ConnectionConfig): string {
  const originName = sanitizeFilenameFragment(origin.database || origin.host || 'origin')
  const targetName = sanitizeFilenameFragment(target.database || target.host || 'target')
  return `${originName}-to-${targetName}.dbmplan.json`
}

function parseDraft(value: unknown): entity.TargetSchemaDraft | null {
  if (!value || typeof value !== 'object') return null
  const draft = new entity.TargetSchemaDraft(value)
  if (!Array.isArray(draft.tables)) {
    draft.tables = []
  }
  if (!Array.isArray(draft.enums)) {
    draft.enums = []
  }
  return draft
}

function parseTableMappings(value: unknown): entity.TableMapping[] {
  if (!Array.isArray(value)) return []
  return normalizeTableMappings(value.map(mapping => new entity.TableMapping(mapping)))
}

function parseTriggerMigrations(value: unknown): entity.TriggerMigration[] {
  if (!Array.isArray(value)) return []
  return normalizeTriggerMigrations(value.map(trigger => new entity.TriggerMigration(trigger)))
}

function parseConfig(value: unknown): MigrationConfig {
  const defaults = defaultMigrationConfig()
  if (!value || typeof value !== 'object') {
    return defaults
  }

  const raw = value as Partial<MigrationConfig>
  return new entity.MigrationConfig({
    wrapInTransaction: typeof raw.wrapInTransaction === 'boolean'
      ? raw.wrapInTransaction
      : defaults.wrapInTransaction,
    fetchBatchSize: positiveIntegerOrDefault(raw.fetchBatchSize, defaults.fetchBatchSize),
    insertBatchSize: positiveIntegerOrDefault(raw.insertBatchSize, defaults.insertBatchSize),
    preserveOriginIDs: typeof raw.preserveOriginIDs === 'boolean'
      ? raw.preserveOriginIDs
      : defaults.preserveOriginIDs,
  })
}

function normalizeTableMappings(mappings: entity.TableMapping[]): entity.TableMapping[] {
  const seenIDs = new Set<string>()
  let generatedIndex = 0

  return mappings.map(mapping => {
    let nextID = String(mapping.id || '').trim()
    if (!nextID || seenIDs.has(nextID)) {
      do {
        generatedIndex++
        nextID = `tm_imported_${generatedIndex}`
      } while (seenIDs.has(nextID))
    }
    seenIDs.add(nextID)

    return new entity.TableMapping({
      ...mapping,
      id: nextID,
      columnMappings: (mapping.columnMappings || []).map(column => new entity.ColumnMapping(column)),
      tupleResolutions: (mapping.tupleResolutions || []).map(rule => new entity.TupleResolutionRule(rule)),
    })
  })
}

function normalizeTriggerMigrations(triggers: entity.TriggerMigration[]): entity.TriggerMigration[] {
  return triggers.map(trigger => new entity.TriggerMigration({
    ...trigger,
    events: [...(trigger.events || [])],
    sql: trigger.sql || trigger.sourceSQL || '',
  }))
}

function clampStep(value: unknown): number {
  const numeric = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(numeric)) return 1
  return Math.max(1, Math.min(Math.trunc(numeric), 6))
}

function parseVersionMajor(version: string): number | null {
  const match = version.match(/^(\d+)(?:\.\d+)?$/)
  if (!match) return null
  return Number(match[1])
}

function positiveIntegerOrDefault(value: unknown, fallback: number): number {
  const numeric = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(numeric) || numeric < 1) return fallback
  return Math.trunc(numeric)
}

function sanitizeFilenameFragment(value: string): string {
  const sanitized = value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')

  return sanitized || 'migration-plan'
}
