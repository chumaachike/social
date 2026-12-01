ALTER TABLE users
ADD COLUMN role_id BIGINT REFERENCES roles(id);

UPDATE users
SET role_id = (
    SELECT id FROM roles WHERE name = 'user'
)
WHERE role_id IS NULL;

ALTER TABLE users
ALTER COLUMN role_id SET NOT NULL;