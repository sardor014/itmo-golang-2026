ALTER TABLE orders ADD COLUMN owner_name text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN checkout_id bigint;
CREATE INDEX orders_by_owner ON orders (owner_name, id);
CREATE UNIQUE INDEX orders_checkout ON orders (owner_name, checkout_id);

CREATE SEQUENCE cart_versions;
CREATE TABLE carts (
    owner_name text PRIMARY KEY CHECK (owner_name <> ''),
    version bigint NOT NULL DEFAULT nextval('cart_versions')
);
CREATE TABLE cart_items (
    owner_name text NOT NULL REFERENCES carts(owner_name) ON DELETE CASCADE,
    product_id bigint NOT NULL,
    quantity bigint NOT NULL CHECK (quantity BETWEEN 1 AND 1000000),
    PRIMARY KEY (owner_name, product_id)
);
