package manufacturing

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

func EnsureSchema(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	q := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %[1]s.industry_field_templates (
	id BIGSERIAL PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	industry_key TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS industry_field_templates_status_idx
	ON %[1]s.industry_field_templates(status, updated_at DESC);

CREATE TABLE IF NOT EXISTS %[1]s.industry_field_definitions (
	id BIGSERIAL PRIMARY KEY,
	template_id BIGINT NOT NULL,
	field_key TEXT NOT NULL DEFAULT '',
	label TEXT NOT NULL DEFAULT '',
	field_type TEXT NOT NULL DEFAULT 'text',
	unit TEXT NOT NULL DEFAULT '',
	required BOOLEAN NOT NULL DEFAULT false,
	options_json JSONB NOT NULL DEFAULT '[]'::jsonb,
	sort_order INT NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS industry_field_definitions_template_key_uq
	ON %[1]s.industry_field_definitions(template_id, field_key);
CREATE INDEX IF NOT EXISTS industry_field_definitions_template_idx
	ON %[1]s.industry_field_definitions(template_id, sort_order, id);

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_operations (
	id BIGSERIAL PRIMARY KEY,
	code TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	default_minutes INT NOT NULL DEFAULT 0,
	standard_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE %[1]s.manufacturing_operations ADD COLUMN IF NOT EXISTS standard_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_operation_employees (
 operation_id BIGINT NOT NULL REFERENCES %[1]s.manufacturing_operations(id),
 employee_id BIGINT NOT NULL,
 default_role TEXT NOT NULL DEFAULT '' CHECK(default_role IN ('','lead','collaborator')),
 PRIMARY KEY(operation_id,employee_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS manufacturing_operation_employees_lead_uq ON %[1]s.manufacturing_operation_employees(operation_id) WHERE default_role='lead';
CREATE UNIQUE INDEX IF NOT EXISTS manufacturing_operations_code_uq
	ON %[1]s.manufacturing_operations(code)
	WHERE code <> '';
CREATE INDEX IF NOT EXISTS manufacturing_operations_status_idx
	ON %[1]s.manufacturing_operations(status, updated_at DESC);

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_workstations (
	id BIGSERIAL PRIMARY KEY,
	code TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	default_minutes INT NOT NULL DEFAULT 0,
	machine_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	labor_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	overhead_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN IF NOT EXISTS minimum_rules JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN IF NOT EXISTS workstation_revision BIGINT NOT NULL DEFAULT 1;
ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN IF NOT EXISTS machine_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN IF NOT EXISTS labor_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.manufacturing_workstations ADD COLUMN IF NOT EXISTS overhead_hourly_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX IF NOT EXISTS manufacturing_workstations_code_uq
	ON %[1]s.manufacturing_workstations(code)
	WHERE code <> '';
CREATE INDEX IF NOT EXISTS manufacturing_workstations_status_idx
	ON %[1]s.manufacturing_workstations(status, updated_at DESC);

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_workstation_employees (
	workstation_id BIGINT NOT NULL REFERENCES %[1]s.manufacturing_workstations(id) ON DELETE CASCADE,
	employee_id BIGINT NOT NULL,
	staff_role TEXT NOT NULL CHECK(staff_role IN ('primary','backup')),
	sort_order INT NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY(workstation_id, employee_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS manufacturing_workstation_employees_primary_uq
	ON %[1]s.manufacturing_workstation_employees(workstation_id) WHERE staff_role='primary';
CREATE INDEX IF NOT EXISTS manufacturing_workstation_employees_backup_idx
	ON %[1]s.manufacturing_workstation_employees(workstation_id, staff_role, sort_order, employee_id);

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_workstation_operations (
	workstation_id BIGINT NOT NULL,
	operation_id BIGINT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY(workstation_id, operation_id)
);
CREATE INDEX IF NOT EXISTS manufacturing_workstation_operations_workstation_idx
	ON %[1]s.manufacturing_workstation_operations(workstation_id);
CREATE INDEX IF NOT EXISTS manufacturing_workstation_operations_operation_idx
	ON %[1]s.manufacturing_workstation_operations(operation_id);

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_workstation_capacities (
	id BIGSERIAL PRIMARY KEY,
	workstation_id BIGINT NOT NULL DEFAULT 0,
	code TEXT NOT NULL DEFAULT '',
	name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	batch_size_qty NUMERIC(14,4) NOT NULL DEFAULT 0,
	batch_size_unit TEXT NOT NULL DEFAULT '',
	standard_minutes INT NOT NULL DEFAULT 0,
	hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	cost_method TEXT NOT NULL DEFAULT 'time',
	piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	production_capacity INT NOT NULL DEFAULT 1,
	sort_order INT NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS manufacturing_workstation_capacities_code_uq
	ON %[1]s.manufacturing_workstation_capacities(code)
	WHERE code <> '';
CREATE INDEX IF NOT EXISTS manufacturing_workstation_capacities_workstation_idx
	ON %[1]s.manufacturing_workstation_capacities(workstation_id, status, sort_order, id);
ALTER TABLE %[1]s.manufacturing_workstation_capacities ADD COLUMN IF NOT EXISTS scheduling_mode TEXT NOT NULL DEFAULT 'batch';
ALTER TABLE %[1]s.manufacturing_workstation_capacities ADD COLUMN IF NOT EXISTS throughput_per_hour NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.manufacturing_workstation_capacities ADD COLUMN IF NOT EXISTS cost_method TEXT NOT NULL DEFAULT 'time';
ALTER TABLE %[1]s.manufacturing_workstation_capacities ADD COLUMN IF NOT EXISTS piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS %[1]s.manufacturing_workstation_capacity_operations (
	capacity_id BIGINT NOT NULL,
	operation_id BIGINT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY(capacity_id, operation_id)
);
CREATE INDEX IF NOT EXISTS manufacturing_workstation_capacity_operations_capacity_idx
	ON %[1]s.manufacturing_workstation_capacity_operations(capacity_id);
CREATE INDEX IF NOT EXISTS manufacturing_workstation_capacity_operations_operation_idx
	ON %[1]s.manufacturing_workstation_capacity_operations(operation_id);
INSERT INTO %[1]s.manufacturing_workstation_operations(workstation_id, operation_id, created_at)
SELECT DISTINCT c.workstation_id, co.operation_id, now()
FROM %[1]s.manufacturing_workstation_capacity_operations co
JOIN %[1]s.manufacturing_workstation_capacities c ON c.id=co.capacity_id
WHERE c.workstation_id > 0 AND co.operation_id > 0
ON CONFLICT (workstation_id, operation_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS %[1]s.process_templates (
	id BIGSERIAL PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	product_id BIGINT NOT NULL DEFAULT 0,
	bom_version_id BIGINT NOT NULL DEFAULT 0,
	industry_template_id BIGINT NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'draft',
	default_equipment TEXT NOT NULL DEFAULT '',
	default_minutes INT NOT NULL DEFAULT 0,
	key_params_json JSONB NOT NULL DEFAULT '{}'::jsonb,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS process_templates_product_status_idx
	ON %[1]s.process_templates(product_id, status, updated_at DESC);
CREATE INDEX IF NOT EXISTS process_templates_bom_version_idx
	ON %[1]s.process_templates(bom_version_id);
CREATE INDEX IF NOT EXISTS process_templates_industry_template_idx
	ON %[1]s.process_templates(industry_template_id);

CREATE TABLE IF NOT EXISTS %[1]s.process_template_operations (
	id BIGSERIAL PRIMARY KEY,
	template_id BIGINT NOT NULL,
	seq INT NOT NULL DEFAULT 0,
	operation TEXT NOT NULL DEFAULT '',
	workstation TEXT NOT NULL DEFAULT '',
	workstation_capacity_id BIGINT NOT NULL DEFAULT 0,
	standard_cost_capacity_id BIGINT NOT NULL DEFAULT 0,
	workstation_capacity_name TEXT NOT NULL DEFAULT '',
	default_equipment TEXT NOT NULL DEFAULT '',
	default_minutes INT NOT NULL DEFAULT 0,
	batch_size_qty NUMERIC(14,4) NOT NULL DEFAULT 0,
	batch_size_unit TEXT NOT NULL DEFAULT '',
	standard_minutes INT NOT NULL DEFAULT 0,
	hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	cost_method TEXT NOT NULL DEFAULT 'time',
	piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	planned_batch_count INT NOT NULL DEFAULT 0,
	planned_minutes INT NOT NULL DEFAULT 0,
	planned_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	records_loss BOOLEAN NOT NULL DEFAULT false,
	parameter_schema_json JSONB NOT NULL DEFAULT '{}'::jsonb,
	quality_checklist_json JSONB NOT NULL DEFAULT '[]'::jsonb,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS process_template_operations_template_seq_uq
	ON %[1]s.process_template_operations(template_id, seq);
CREATE INDEX IF NOT EXISTS process_template_operations_template_idx
	ON %[1]s.process_template_operations(template_id, seq, id);
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS operation_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS workstation_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS workstation_capacity_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS workstation_capacity_name TEXT NOT NULL DEFAULT '';
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS batch_size_qty NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS batch_size_unit TEXT NOT NULL DEFAULT '';
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS standard_minutes INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS cost_method TEXT NOT NULL DEFAULT 'time';
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS planned_batch_count INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS planned_minutes INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_template_operations ADD COLUMN IF NOT EXISTS planned_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS process_template_operations_operation_idx
	ON %[1]s.process_template_operations(operation_id, workstation_id);

CREATE TABLE IF NOT EXISTS %[1]s.process_routes (
	id BIGSERIAL PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'draft',
	default_equipment TEXT NOT NULL DEFAULT '',
	default_minutes INT NOT NULL DEFAULT 0,
	note TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS process_routes_status_idx
	ON %[1]s.process_routes(status, updated_at DESC);

CREATE TABLE IF NOT EXISTS %[1]s.process_route_operations (
	id BIGSERIAL PRIMARY KEY,
	route_id BIGINT NOT NULL,
	seq INT NOT NULL DEFAULT 0,
	operation TEXT NOT NULL DEFAULT '',
	workstation TEXT NOT NULL DEFAULT '',
	workstation_capacity_id BIGINT NOT NULL DEFAULT 0,
	workstation_capacity_name TEXT NOT NULL DEFAULT '',
	default_equipment TEXT NOT NULL DEFAULT '',
	default_minutes INT NOT NULL DEFAULT 0,
	batch_size_qty NUMERIC(14,4) NOT NULL DEFAULT 0,
	batch_size_unit TEXT NOT NULL DEFAULT '',
	standard_minutes INT NOT NULL DEFAULT 0,
	hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	cost_method TEXT NOT NULL DEFAULT 'time',
	piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0,
	planned_batch_count INT NOT NULL DEFAULT 0,
	planned_minutes INT NOT NULL DEFAULT 0,
	planned_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0,
	records_loss BOOLEAN NOT NULL DEFAULT false,
	quality_checklist_json JSONB NOT NULL DEFAULT '[]'::jsonb,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS process_route_operations_route_seq_uq
	ON %[1]s.process_route_operations(route_id, seq);
CREATE INDEX IF NOT EXISTS process_route_operations_route_idx
	ON %[1]s.process_route_operations(route_id, seq, id);
DO $operation_execution$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='%[1]s' AND table_name='process_route_operations' AND column_name='execution_json') THEN
  ALTER TABLE %[1]s.process_route_operations ADD COLUMN execution_json JSONB NOT NULL DEFAULT '{}'::jsonb;
  UPDATE %[1]s.process_route_operations op SET execution_json=jsonb_build_object('version',1,'node_key','route-'||op.route_id||'-step-'||op.seq,'receipt_enabled',op.seq=(SELECT MAX(x.seq) FROM %[1]s.process_route_operations x WHERE x.route_id=op.route_id),'source_warehouse','wip','receipt_warehouse','','output_unit',CASE WHEN op.seq=(SELECT MAX(x.seq) FROM %[1]s.process_route_operations x WHERE x.route_id=op.route_id) THEN '' ELSE 'g' END);
 END IF;
END $operation_execution$;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS operation_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS workstation_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS workstation_capacity_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS standard_cost_capacity_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS workstation_capacity_name TEXT NOT NULL DEFAULT '';
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS batch_size_qty NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS batch_size_unit TEXT NOT NULL DEFAULT '';
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS standard_minutes INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS hourly_rate NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS cost_method TEXT NOT NULL DEFAULT 'time';
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS piece_rate NUMERIC(14,4) NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS planned_batch_count INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS planned_minutes INT NOT NULL DEFAULT 0;
ALTER TABLE %[1]s.process_route_operations ADD COLUMN IF NOT EXISTS planned_operation_cost NUMERIC(14,4) NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS process_route_operations_operation_idx
	ON %[1]s.process_route_operations(operation_id, workstation_id);
`, schema)
	_, err := pool.Exec(ctx, q)
	return err
}
