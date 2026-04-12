CREATE TABLE IF NOT EXISTS products (
    id              VARCHAR(10)     PRIMARY KEY,
    name            VARCHAR(255)    NOT NULL,
    category        VARCHAR(100)    NOT NULL,
    price           NUMERIC(10, 2)  NOT NULL CHECK (price >= 0),
    image_thumbnail VARCHAR(500)    NOT NULL DEFAULT '',
    image_mobile    VARCHAR(500)    NOT NULL DEFAULT '',
    image_tablet    VARCHAR(500)    NOT NULL DEFAULT '',
    image_desktop   VARCHAR(500)    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS orders (
    id          UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    coupon_code VARCHAR(10),
    subtotal    NUMERIC(10, 2)  NOT NULL CHECK (subtotal >= 0),
    discount    NUMERIC(10, 2)  NOT NULL DEFAULT 0 CHECK (discount >= 0),
    total       NUMERIC(10, 2)  NOT NULL CHECK (total >= 0),
    created_at  TIMESTAMPTZ     NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS order_items (
    id          BIGSERIAL       PRIMARY KEY,
    order_id    UUID            NOT NULL REFERENCES orders(id),
    product_id  VARCHAR(10)     NOT NULL,
    quantity    INTEGER         NOT NULL CHECK (quantity > 0)
);

CREATE INDEX IF NOT EXISTS idx_order_items_order_id ON order_items(order_id);
