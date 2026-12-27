BEGIN;
DROP TABLE order_history, order_items, orders;
DELETE FROM schema_migrations WHERE name = '001_orders.up.sql';
COMMIT;
