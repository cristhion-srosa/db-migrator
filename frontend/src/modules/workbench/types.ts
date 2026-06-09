import { entity } from '../../../wailsjs/go/models'

export type StepID = 'connect' | 'tables' | 'columns' | 'validation' | 'transforms' | 'triggers' | 'migrate'
export type RunState = 'idle' | 'running' | 'done' | 'error'

export interface ConnectionSlot {
  config: entity.ConnectionConfig
  connected: boolean
  busy: boolean
  error: string
  schema: entity.SchemaInfo | null
}

export interface Notice {
  kind: 'info' | 'success' | 'warning' | 'error'
  message: string
}
