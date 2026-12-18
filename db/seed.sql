-- Development seed data. Run after db/migrations/001_init.sql.
-- Coordinates use ST_MakePoint(longitude, latitude).

BEGIN;

INSERT INTO categories (slug, name) VALUES
  ('collars',   'Collars'),
  ('leashes',   'Leashes'),
  ('harnesses', 'Harnesses'),
  ('beds',      'Beds'),
  ('bowls',     'Bowls'),
  ('toys',      'Toys'),
  ('carriers',  'Carriers'),
  ('crates',    'Crates'),
  ('clothing',  'Clothing'),
  ('grooming',  'Grooming'),
  ('litter',    'Litter & trays'),
  ('other',     'Other');

INSERT INTO users (id, email, display_name, role) VALUES
  ('00000000-0000-0000-0000-000000000001', 'owner@example.com',  'Sample Owner', 'owner'),
  ('00000000-0000-0000-0000-000000000002', 'staff@example.com',  'Refuge Staff', 'refuge_staff');

INSERT INTO refuges (id, name, city, country, location, verified_at) VALUES
  ('00000000-0000-0000-0000-0000000000a1', 'Sample Refuge', 'Madrid', 'ES',
   ST_SetSRID(ST_MakePoint(-3.7038, 40.4168), 4326)::geography, now());

INSERT INTO refuge_members (refuge_id, user_id, member_role) VALUES
  ('00000000-0000-0000-0000-0000000000a1', '00000000-0000-0000-0000-000000000002', 'admin');

-- About 3 km from the refuge.
INSERT INTO owner_locations (id, user_id, label, location, city, is_default) VALUES
  ('00000000-0000-0000-0000-0000000000b1', '00000000-0000-0000-0000-000000000001', 'Home',
   ST_SetSRID(ST_MakePoint(-3.6883, 40.4410), 4326)::geography, 'Madrid', true);

INSERT INTO items (owner_id, pickup_location_id, category_id, title, species, size, condition, location)
SELECT '00000000-0000-0000-0000-000000000001', ol.id, c.id,
       'Medium dog bed, washable cover', 'dog', 'm', 'good', ol.location
FROM owner_locations ol, categories c
WHERE ol.id = '00000000-0000-0000-0000-0000000000b1' AND c.slug = 'beds';

INSERT INTO needs (refuge_id, created_by, category_id, title, species, quantity_requested, urgency)
SELECT '00000000-0000-0000-0000-0000000000a1', '00000000-0000-0000-0000-000000000002', c.id,
       'Dog beds for winter', 'dog', 5, 'high'
FROM categories c WHERE c.slug = 'beds';

COMMIT;
