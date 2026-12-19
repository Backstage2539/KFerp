-- Run with search_path set to the ERP schema. This changes the report only.
BEGIN ISOLATION LEVEL SERIALIZABLE;
DO $repair$
DECLARE
    card job_cards%ROWTYPE;
    completion production_operation_events%ROWTYPE;
    issued_g numeric;
    allocated_g numeric;
    received_g numeric;
BEGIN
    SELECT * INTO STRICT card FROM job_cards WHERE id=184 AND work_order_id=158 AND status='completed' FOR UPDATE;
    SELECT * INTO STRICT completion FROM production_operation_events
      WHERE id=421 AND job_card_id=card.id AND kind='complete' AND status='posted' FOR UPDATE;
    IF NOT EXISTS (SELECT 1 FROM work_orders WHERE id=158 AND production_plan_id=37 AND work_order_no='WO-PP-0000000037-0000000221')
       OR (SELECT count(*) FROM production_operation_events WHERE job_card_id=184) <> 2
       OR (SELECT count(*) FROM stock_entries WHERE work_order_id=158) <> 2
       OR (SELECT count(*) FROM production_started_inputs WHERE job_card_id=184) <> 1
       OR EXISTS (SELECT 1 FROM production_execution_batches WHERE job_card_id=184)
       OR EXISTS (SELECT 1 FROM production_started_input_returns r JOIN production_started_input_components c ON c.id=r.component_id JOIN production_started_inputs b ON b.id=c.input_id WHERE b.job_card_id=184)
    THEN RAISE EXCEPTION '单据或批次发生变化，须重新核实'; END IF;

    SELECT sum(i.qty_g) INTO issued_g FROM stock_entries s JOIN stock_entry_items i ON i.stock_entry_id=s.id
      JOIN production_started_inputs b ON b.stock_entry_id=s.id
      WHERE s.id=455 AND s.entry_no='SE-0000000455' AND s.status='submitted' AND s.job_card_id=184 AND b.event_id=420 AND b.job_card_id=184 AND i.from_warehouse='wip';
    SELECT sum(a.qty) INTO allocated_g FROM production_started_input_component_allocations a
      JOIN production_started_input_components c ON c.id=a.component_id JOIN production_started_inputs b ON b.id=c.input_id
      WHERE b.job_card_id=184 AND b.stock_entry_id=455 AND a.event_id=421 AND c.unit='g' AND c.remaining_qty=0;
    SELECT sum(i.qty_g) INTO received_g FROM stock_entries s JOIN stock_entry_items i ON i.stock_entry_id=s.id
      WHERE s.id=456 AND s.entry_no='SE-0000000456' AND s.status='submitted' AND s.job_card_id=184 AND i.to_warehouse='finished_goods';
    IF issued_g IS DISTINCT FROM 180000 OR allocated_g IS DISTINCT FROM issued_g OR received_g IS DISTINCT FROM issued_g
       OR completion.input_unit <> 'kg' OR completion.output_unit <> 'kg' OR completion.output_qty <> 180 OR card.actual_output_qty <> 180
    THEN RAISE EXCEPTION '领料、结转或成品入库核对失败'; END IF;
    IF card.actual_input_qty=180 AND completion.input_qty=180 AND EXISTS (
       SELECT 1 FROM audit_logs WHERE entity_type='job_card' AND entity_id=184 AND meta->>'repair'='PR-801-card184')
    THEN RETURN; END IF;
    IF card.actual_input_qty IS DISTINCT FROM 0.1 OR completion.input_qty IS DISTINCT FROM 0.1 OR (completion.payload->>'ActualInputQty')::numeric IS DISTINCT FROM 0.1
    THEN RAISE EXCEPTION '原报工值发生变化'; END IF;

    UPDATE production_operation_events SET input_qty=allocated_g/1000, payload=jsonb_set(payload,'{ActualInputQty}',to_jsonb(allocated_g/1000)) WHERE id=421;
    UPDATE job_cards SET actual_input_qty=allocated_g/1000 WHERE id=184;
    INSERT INTO audit_logs(actor,entity_type,entity_id,action,field,old_value,new_value,meta)
    VALUES ('Codex（Van 授权）','job_card',184,'correct','actual_input_qty','0.1','180',
            jsonb_build_object('repair','PR-801-card184','unit','kg','event_id',421,'work_order_no','WO-PP-0000000037-0000000221','issue','SE-0000000455','receipt','SE-0000000456','allocated_g',allocated_g));
END
$repair$;
-- Project the audited correction into the card details, also on a safe replay.
UPDATE job_cards c SET metrics_json=jsonb_set(c.metrics_json,'{input_correction}',jsonb_build_object(
    'old',a.old_value,'new',a.new_value,'unit',a.meta->>'unit','issue',a.meta->>'issue','receipt',a.meta->>'receipt',
    'actor',a.actor,'time',a.ts,'audit_id',a.id))
FROM audit_logs a WHERE c.id=184 AND a.entity_id=c.id AND a.entity_type='job_card'
    AND a.meta->>'repair'='PR-801-card184' AND c.actual_input_qty=180 AND NOT (c.metrics_json ? 'input_correction');
COMMIT;
