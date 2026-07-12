DROP TABLE IF EXISTS stock_movements;
DROP FUNCTION IF EXISTS prevent_stock_movements_mutation();
DROP TABLE IF EXISTS stock_balances;
DROP TABLE IF EXISTS stock_allocations;
DROP TABLE IF EXISTS stock_batches;
DROP TABLE IF EXISTS inventory_out_lines;
DROP TABLE IF EXISTS inventory_outs;
DROP TABLE IF EXISTS inventory_in_lines;
DROP TABLE IF EXISTS inventory_ins;
DROP TABLE IF EXISTS items;
DROP TABLE IF EXISTS warehouses;

DROP TYPE IF EXISTS stock_reference_type;
DROP TYPE IF EXISTS stock_movement_type;
DROP TYPE IF EXISTS doc_status;
