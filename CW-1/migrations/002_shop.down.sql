BEGIN;
DROP TABLE cart_items, carts;
DROP SEQUENCE cart_versions;
ALTER TABLE orders DROP COLUMN checkout_id, DROP COLUMN owner_name;
DELETE FROM schema_migrations WHERE name = '002_shop.up.sql';
COMMIT;
