-- The association shop: items an association offers to members at a very
-- low price, which works like a donation to it. Paying in the app is not
-- built yet (docs/payments.md). See docs/database.md.

-- migrate:up
CREATE TYPE shop_listing_status AS ENUM ('active', 'withdrawn');

CREATE TABLE listings (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  association_id uuid NOT NULL REFERENCES associations(id) ON DELETE CASCADE,
  created_by     uuid REFERENCES users(id) ON DELETE SET NULL,
  category_id    uuid NOT NULL REFERENCES categories(id),
  title          text NOT NULL,
  description    text,
  species        pet_species NOT NULL DEFAULT 'any',
  size           item_size,
  condition      item_condition NOT NULL,
  -- In stock. At 0 the listing is sold out and hidden from members.
  quantity       integer NOT NULL CHECK (quantity >= 0),
  -- A symbolic price in the currency's smallest unit (centavos). 0 is free.
  price_cents    integer NOT NULL CHECK (price_cents >= 0 AND price_cents <= 100000),
  currency       char(3) NOT NULL DEFAULT 'MXN',
  status         shop_listing_status NOT NULL DEFAULT 'active',
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX listings_association_id ON listings (association_id, created_at);
CREATE INDEX listings_in_stock_by_category ON listings (category_id)
  WHERE status = 'active' AND quantity > 0;

CREATE TRIGGER listings_set_updated_at BEFORE UPDATE ON listings
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- migrate:down
DROP TABLE IF EXISTS listings;
DROP TYPE IF EXISTS shop_listing_status;
