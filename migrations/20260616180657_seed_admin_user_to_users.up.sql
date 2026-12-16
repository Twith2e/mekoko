-- NOTE: 20260616022803_seed_admin_user already inserts this admin. Kept
-- because it may already be recorded in other environments; ON CONFLICT
-- makes a fresh replay a no-op instead of failing on the unique email.
INSERT INTO users (public_id, first_name, last_name, email, password_hash, role)
VALUES (
    gen_random_uuid(),
    'Mekoko',
    'Admin',
    'hellomekoko@gmail.com',
    '$2a$10$hognf5T7kh5WDohK1w1vROX16ouTzioLNL2XJ7QkQeE5HiJ4VGgIq',
    'admin'
)
ON CONFLICT (email) DO NOTHING;
