-- +goose Up
ALTER TABLE treatment_records
  ADD COLUMN procedure_name VARCHAR(160) NOT NULL DEFAULT '' AFTER catalog_item_id;

UPDATE treatment_records tr
JOIN catalog_items ci
  ON ci.project_id=tr.project_id AND ci.catalog_item_id=tr.catalog_item_id
SET tr.procedure_name=ci.item_name
WHERE tr.procedure_name='';

-- +goose Down
ALTER TABLE treatment_records
  DROP COLUMN procedure_name;
